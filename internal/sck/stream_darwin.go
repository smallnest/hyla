//go:build darwin && !ios

package sck

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// StreamTarget receives a ScreenCaptureKit stream's callbacks.
type StreamTarget interface {
	StreamSample(sb uintptr, outputType int64)
	StreamStopped(nserr objc.ID)
}

type delegateClass struct {
	once    sync.Once
	cls     objc.Class
	err     error
	targets sync.Map // objc.ID -> StreamTarget
}

var (
	delegateClassesMu sync.Mutex
	delegateClasses   = map[string]*delegateClass{}
)

func delegateClassFor(name string) *delegateClass {
	delegateClassesMu.Lock()
	defer delegateClassesMu.Unlock()
	if dc := delegateClasses[name]; dc != nil {
		return dc
	}
	dc := &delegateClass{}
	dc.once.Do(func() {
		dc.cls, dc.err = RegisterDelegateClass(
			name,
			func(self objc.ID, sb uintptr, outputType int64) {
				if v, ok := dc.targets.Load(self); ok {
					v.(StreamTarget).StreamSample(sb, outputType)
				}
			},
			func(self objc.ID, nserr objc.ID) {
				if v, ok := dc.targets.Load(self); ok {
					v.(StreamTarget).StreamStopped(nserr)
				}
			},
		)
	})
	delegateClasses[name] = dc
	return dc
}

// StreamConfig is the shared ScreenCaptureKit stream configuration both
// window recording and remote desktop use.
type StreamConfig struct {
	Width      int
	Height     int
	FPS        int
	QueueDepth int
	ShowCursor bool
}

// NewStreamConfiguration creates an SCStreamConfiguration configured with
// the shared pixel format, timing and scaling defaults.
func NewStreamConfiguration(cfg StreamConfig) (objc.ID, error) {
	sc := Send(Send(Class("SCStreamConfiguration"), "alloc"), "init")
	if sc == 0 {
		return 0, fmt.Errorf("failed to create SCStreamConfiguration")
	}
	MsgSetUint(sc, Sel("setWidth:"), uint(cfg.Width))
	MsgSetUint(sc, Sel("setHeight:"), uint(cfg.Height))
	MsgSetCMTime(sc, Sel("setMinimumFrameInterval:"), CMTime{Value: 1, Timescale: int32(max(cfg.FPS, 1)), Flags: CMTimeValid})
	MsgSetU32(sc, Sel("setPixelFormat:"), PixelFormatBGRA)
	MsgSetInt(sc, Sel("setQueueDepth:"), max(cfg.QueueDepth, 1))
	MsgSetBool(sc, Sel("setShowsCursor:"), cfg.ShowCursor)
	MsgSetBool(sc, Sel("setScalesToFit:"), true)
	for _, name := range []string{"setPreservesAspectRatio:", "setIgnoreShadowsSingleWindow:", "setIncludeChildWindows:"} {
		if MsgResponds(sc, Sel("respondsToSelector:"), Sel(name)) {
			MsgSetBool(sc, Sel(name), true)
		}
	}
	return sc, nil
}

// Stream owns a ScreenCaptureKit stream, its delegate and dispatch queue.
// Callers only add outputs, start it, and close it.
type Stream struct {
	ID       objc.ID
	Delegate objc.ID
	Queue    uintptr

	dc      *delegateClass
	outputs []int64
	started bool
}

// NewStream creates an SCStream with a delegate receiving callbacks for
// target. The delegate class is registered once per name.
func NewStream(filter, config objc.ID, delegateName, queueName string, target StreamTarget) (*Stream, error) {
	if err := Load(); err != nil {
		return nil, err
	}
	dc := delegateClassFor(delegateName)
	if dc.err != nil {
		return nil, dc.err
	}
	delegate := Send(Send(objc.ID(dc.cls), "alloc"), "init")
	if delegate == 0 {
		return nil, fmt.Errorf("failed to create stream delegate")
	}
	dc.targets.Store(delegate, target)
	s := &Stream{
		Delegate: delegate,
		Queue:    DispatchQueueCreate(queueName, 0),
		dc:       dc,
	}
	s.ID = Send(Send(Class("SCStream"), "alloc"), "initWithFilter:configuration:delegate:", filter, config, delegate)
	if s.ID == 0 {
		s.Close()
		return nil, fmt.Errorf("failed to create SCStream")
	}
	return s, nil
}

// AddOutput adds a screen, audio or microphone output to the stream.
func (s *Stream) AddOutput(typ int64) error {
	var errOut objc.ID
	if !MsgAddStreamOutput(s.ID, Sel("addStreamOutput:type:sampleHandlerQueue:error:"), s.Delegate, typ, s.Queue, unsafe.Pointer(&errOut)) {
		return fmt.Errorf("addStreamOutput: %s", DescribeNSError(errOut))
	}
	s.outputs = append(s.outputs, typ)
	return nil
}

// Start starts capturing frames.
func (s *Stream) Start(timeout time.Duration) error {
	if err := StartStream(s.ID, timeout); err != nil {
		return err
	}
	s.started = true
	return nil
}

// Close stops capture (if started), removes outputs and releases the
// delegate and queue. It is safe to call more than once.
func (s *Stream) Close() {
	if s == nil {
		return
	}
	if s.ID != 0 {
		if s.started {
			StopStream(s.ID, 5*time.Second)
		}
		for _, typ := range s.outputs {
			var rmErr objc.ID
			_ = MsgRemoveStreamOutput(s.ID, Sel("removeStreamOutput:type:error:"), s.Delegate, typ, unsafe.Pointer(&rmErr))
		}
		Send(s.ID, "release")
		s.ID = 0
	}
	if s.Delegate != 0 {
		s.dc.targets.Delete(s.Delegate)
		Send(s.Delegate, "release")
		s.Delegate = 0
	}
	if s.Queue != 0 {
		DispatchRelease(s.Queue)
		s.Queue = 0
	}
	s.outputs = nil
	s.started = false
}
