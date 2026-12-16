//go:build darwin && !ios

package winrec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"hyla/internal/sck"
)

const (
	formatAAC int64 = 0x61616320 // 'aac '

	avAuthNotDetermined int = 0
	avAuthAuthorized    int = 3

	writerStatusWriting int = 1
	writerStatusDone    int = 2
	writerStatusFailed  int = 3
)

var (
	sckOnce sync.Once
	sckErr  error

	delegateOnce sync.Once
	delegateErr  error
	delegateCls  objc.Class

	msgStartSession       func(obj objc.ID, s objc.SEL, t sck.CMTime)
	msgAppendSampleBuffer func(obj objc.ID, s objc.SEL, sb uintptr) bool
	msgAuthStatus         func(cls objc.ID, s objc.SEL, mediaType objc.ID) int
	msgRequestAuth        func(cls objc.ID, s objc.SEL, mediaType objc.ID, block objc.Block)

	avKeys          = map[string]uintptr{}
	activeDelegates sync.Map // objc.ID -> *Recorder
)

func loadSCK() error {
	sckOnce.Do(func() {
		if err := sck.Load(); err != nil {
			sckErr = fmt.Errorf("winrec: %w", err)
			return
		}
		defer func() {
			if v := recover(); v != nil {
				sckErr = fmt.Errorf("winrec: AVFoundation init failed: %v", v)
			}
		}()
		av, err := sck.OpenLib("/System/Library/Frameworks/AVFoundation.framework/AVFoundation")
		if err != nil {
			panic(err)
		}

		msgSend := sck.MsgSend()
		purego.RegisterFunc(&msgStartSession, msgSend)
		purego.RegisterFunc(&msgAppendSampleBuffer, msgSend)
		purego.RegisterFunc(&msgAuthStatus, msgSend)
		purego.RegisterFunc(&msgRequestAuth, msgSend)

		for _, name := range []string{
			"AVFileTypeMPEG4", "AVMediaTypeVideo", "AVMediaTypeAudio",
			"AVVideoCodecKey", "AVVideoCodecTypeH264", "AVVideoWidthKey", "AVVideoHeightKey",
			"AVVideoCompressionPropertiesKey", "AVVideoAverageBitRateKey",
			"AVVideoExpectedSourceFrameRateKey", "AVVideoMaxKeyFrameIntervalKey",
			"AVVideoProfileLevelKey", "AVVideoProfileLevelH264HighAutoLevel",
			"AVVideoColorPropertiesKey", "AVVideoColorPrimariesKey", "AVVideoColorPrimaries_ITU_R_709_2",
			"AVVideoTransferFunctionKey", "AVVideoTransferFunction_ITU_R_709_2",
			"AVVideoYCbCrMatrixKey", "AVVideoYCbCrMatrix_ITU_R_709_2",
			"AVFormatIDKey", "AVSampleRateKey", "AVNumberOfChannelsKey", "AVEncoderBitRateKey",
		} {
			p, err := sck.LoadSymbolPtr(av, name)
			if err != nil {
				panic(err)
			}
			avKeys[name] = p
		}

		for _, cls := range []string{"AVAssetWriter", "AVAssetWriterInput"} {
			if sck.Class(cls) == 0 {
				panic("missing class " + cls)
			}
		}
	})
	return sckErr
}

func loadDelegateClass() error {
	delegateOnce.Do(func() {
		cls, err := sck.RegisterDelegateClass(
			"HylaSCStreamOutput",
			func(self objc.ID, sb uintptr, outputType int64) {
				if v, ok := activeDelegates.Load(self); ok {
					v.(*Recorder).handleSample(sb, outputType)
				}
			},
			func(self objc.ID, nserr objc.ID) {
				if v, ok := activeDelegates.Load(self); ok {
					v.(*Recorder).handleStreamStopped(nserr)
				}
			},
		)
		if err != nil {
			delegateErr = fmt.Errorf("winrec: register delegate class: %w", err)
			return
		}
		delegateCls = cls
	})
	return delegateErr
}

func key(name string) objc.ID { return objc.ID(avKeys[name]) }

func supported() bool     { return loadSCK() == nil }
func hasPermission() bool { return loadSCK() == nil && sck.HasScreenPermission() }
func requestPermission() bool {
	return loadSCK() == nil && sck.RequestPermission()
}

func windowInfo(handle uintptr) (uint32, float64, error) {
	if err := loadSCK(); err != nil {
		return 0, 0, err
	}
	if handle == 0 {
		return 0, 0, errors.New("winrec: window handle is nil")
	}
	nsWin := objc.ID(handle)
	winNum := sck.MsgInt(nsWin, sck.Sel("windowNumber"))
	if winNum <= 0 {
		return 0, 0, fmt.Errorf("winrec: invalid window number %d", winNum)
	}
	scale := sck.MsgFloat64(nsWin, sck.Sel("backingScaleFactor"))
	if scale <= 0 {
		scale = 2.0
	}
	return uint32(winNum), scale, nil
}

func ensureMicAuthorized() bool {
	cls := sck.Class("AVCaptureDevice")
	if cls == 0 {
		return false
	}
	mediaAudio := key("AVMediaTypeAudio")
	status := msgAuthStatus(cls, sck.Sel("authorizationStatusForMediaType:"), mediaAudio)
	if status == avAuthAuthorized {
		return true
	}
	if status != avAuthNotDetermined {
		return false
	}
	ch := make(chan bool, 1)
	blk := objc.NewBlock(func(_ objc.Block, granted bool) {
		ch <- granted
	})
	defer blk.Release()
	msgRequestAuth(cls, sck.Sel("requestAccessForMediaType:completionHandler:"), mediaAudio, blk)
	select {
	case ok := <-ch:
		return ok
	case <-time.After(30 * time.Second):
		return false
	}
}

// Recorder captures a single macOS window via ScreenCaptureKit to an MP4 file.
type Recorder struct {
	mu sync.Mutex

	outPath   string
	startedAt time.Time
	onStop    func(error)

	stream     objc.ID
	delegate   objc.ID
	queue      uintptr
	writer     objc.ID
	videoInput objc.ID
	audioInput objc.ID

	hasVideoStream bool
	hasAudioStream bool
	audioType      int64
	hasMicActive   bool

	sessionStarted bool
	firstPTS       sck.CMTime
	lastVideoPTS   sck.CMTime
	stopping       bool
	closed         bool

	stopOnce sync.Once
	stopPath string
	stopErr  error
}

func start(opts Options) (*Recorder, error) {
	if err := loadSCK(); err != nil {
		return nil, err
	}
	if err := loadDelegateClass(); err != nil {
		return nil, err
	}

	windowID := opts.WindowID
	scale := opts.Scale
	if windowID == 0 {
		if opts.WindowHandle == 0 {
			return nil, errors.New("winrec: window handle or ID is required")
		}
		var err error
		windowID, scale, err = windowInfo(opts.WindowHandle)
		if err != nil {
			return nil, err
		}
	}
	if scale <= 0 {
		scale = 2.0
	}

	if !hasPermission() {
		return nil, errors.New("winrec: screen recording permission is required")
	}

	outPath := opts.OutputPath
	if outPath == "" {
		outPath = DefaultOutputPath(time.Now())
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return nil, fmt.Errorf("winrec: create output directory: %w", err)
	}
	_ = os.Remove(outPath)

	fps := opts.FPS
	if fps <= 0 {
		fps = 30
	}

	defer sck.EnterAutoreleasePool()()

	scWin, frame, err := findSCWindow(windowID)
	if err != nil {
		return nil, err
	}
	defer sck.Send(scWin, "release")

	width, height := videoDimensions(frame.Size.Width, frame.Size.Height, scale)
	bitrate := videoBitrate(width, height, fps)

	filter := sck.Send(sck.Send(sck.Class("SCContentFilter"), "alloc"), "initWithDesktopIndependentWindow:", scWin)
	if filter == 0 {
		return nil, errors.New("winrec: failed to create SCContentFilter")
	}
	defer sck.Send(filter, "release")

	cfg := sck.Send(sck.Send(sck.Class("SCStreamConfiguration"), "alloc"), "init")
	if cfg == 0 {
		return nil, errors.New("winrec: failed to create SCStreamConfiguration")
	}
	defer sck.Send(cfg, "release")

	sck.MsgSetUint(cfg, sck.Sel("setWidth:"), uint(width))
	sck.MsgSetUint(cfg, sck.Sel("setHeight:"), uint(height))
	sck.MsgSetCMTime(cfg, sck.Sel("setMinimumFrameInterval:"), sck.CMTime{Value: 1, Timescale: int32(fps), Flags: sck.CMTimeValid})
	sck.MsgSetU32(cfg, sck.Sel("setPixelFormat:"), sck.PixelFormatBGRA)
	sck.MsgSetInt(cfg, sck.Sel("setQueueDepth:"), 6)
	sck.MsgSetBool(cfg, sck.Sel("setShowsCursor:"), opts.ShowCursor)
	sck.MsgSetBool(cfg, sck.Sel("setScalesToFit:"), true)

	for _, selName := range []string{"setPreservesAspectRatio:", "setIgnoreShadowsSingleWindow:", "setIncludeChildWindows:"} {
		if sck.MsgResponds(cfg, sck.Sel("respondsToSelector:"), sck.Sel(selName)) {
			sck.MsgSetBool(cfg, sck.Sel(selName), true)
		}
	}

	useMic := false
	useAppAudio := false
	if opts.WithMic && sck.MsgResponds(cfg, sck.Sel("respondsToSelector:"), sck.Sel("setCaptureMicrophone:")) {
		if ensureMicAuthorized() {
			sck.MsgSetBool(cfg, sck.Sel("setCaptureMicrophone:"), true)
			useMic = true
		}
	}
	if !useMic && opts.WithAudio && sck.MsgResponds(cfg, sck.Sel("respondsToSelector:"), sck.Sel("setCapturesAudio:")) {
		sck.MsgSetBool(cfg, sck.Sel("setCapturesAudio:"), true)
		sck.MsgSetInt(cfg, sck.Sel("setSampleRate:"), 48000)
		sck.MsgSetInt(cfg, sck.Sel("setChannelCount:"), 2)
		sck.MsgSetBool(cfg, sck.Sel("setExcludesCurrentProcessAudio:"), false)
		useAppAudio = true
	}

	url := sck.Send(sck.Class("NSURL"), "fileURLWithPath:", sck.NSString(outPath))
	var nserr objc.ID
	writer := sck.Send(sck.Send(sck.Class("AVAssetWriter"), "alloc"), "initWithURL:fileType:error:",
		url, key("AVFileTypeMPEG4"), unsafe.Pointer(&nserr))
	if writer == 0 {
		return nil, fmt.Errorf("winrec: AVAssetWriter init: %s", sck.DescribeNSError(nserr))
	}
	sck.MsgSetBool(writer, sck.Sel("setShouldOptimizeForNetworkUse:"), true)

	videoSettings := sck.NSDict(
		key("AVVideoCodecKey"), key("AVVideoCodecTypeH264"),
		key("AVVideoWidthKey"), sck.NSInt(int64(width)),
		key("AVVideoHeightKey"), sck.NSInt(int64(height)),
		key("AVVideoColorPropertiesKey"), sck.NSDict(
			key("AVVideoColorPrimariesKey"), key("AVVideoColorPrimaries_ITU_R_709_2"),
			key("AVVideoTransferFunctionKey"), key("AVVideoTransferFunction_ITU_R_709_2"),
			key("AVVideoYCbCrMatrixKey"), key("AVVideoYCbCrMatrix_ITU_R_709_2"),
		),
		key("AVVideoCompressionPropertiesKey"), sck.NSDict(
			key("AVVideoAverageBitRateKey"), sck.NSInt(int64(bitrate)),
			key("AVVideoExpectedSourceFrameRateKey"), sck.NSInt(int64(fps)),
			key("AVVideoMaxKeyFrameIntervalKey"), sck.NSInt(int64(fps*2)),
			key("AVVideoProfileLevelKey"), key("AVVideoProfileLevelH264HighAutoLevel"),
		),
	)
	videoInput := sck.Send(sck.Class("AVAssetWriterInput"), "assetWriterInputWithMediaType:outputSettings:",
		key("AVMediaTypeVideo"), videoSettings)
	if videoInput == 0 {
		sck.Send(writer, "release")
		return nil, errors.New("winrec: failed to create video AVAssetWriterInput")
	}
	sck.Send(videoInput, "retain")
	sck.MsgSetBool(videoInput, sck.Sel("setExpectsMediaDataInRealTime:"), true)
	if !sck.MsgBoolWithArg(writer, sck.Sel("canAddInput:"), videoInput) {
		sck.Send(videoInput, "release")
		sck.Send(writer, "release")
		return nil, errors.New("winrec: cannot add video input to AVAssetWriter")
	}
	sck.Send(writer, "addInput:", videoInput)

	var audioInput objc.ID
	if useMic || useAppAudio {
		audioSettings := sck.NSDict(
			key("AVFormatIDKey"), sck.NSInt(formatAAC),
			key("AVSampleRateKey"), sck.NSInt(48000),
			key("AVNumberOfChannelsKey"), sck.NSInt(2),
			key("AVEncoderBitRateKey"), sck.NSInt(128000),
		)
		audioInput = sck.Send(sck.Class("AVAssetWriterInput"), "assetWriterInputWithMediaType:outputSettings:",
			key("AVMediaTypeAudio"), audioSettings)
		if audioInput != 0 {
			sck.Send(audioInput, "retain")
			sck.MsgSetBool(audioInput, sck.Sel("setExpectsMediaDataInRealTime:"), true)
			if sck.MsgBoolWithArg(writer, sck.Sel("canAddInput:"), audioInput) {
				sck.Send(writer, "addInput:", audioInput)
			} else {
				sck.Send(audioInput, "release")
				audioInput = 0
				useMic = false
				useAppAudio = false
			}
		} else {
			useMic = false
			useAppAudio = false
		}
	}

	if !sck.MsgBool(writer, sck.Sel("startWriting")) {
		errMsg := sck.DescribeNSError(sck.Send(writer, "error"))
		if audioInput != 0 {
			sck.Send(audioInput, "release")
		}
		sck.Send(videoInput, "release")
		sck.Send(writer, "release")
		return nil, fmt.Errorf("winrec: startWriting failed: %s", errMsg)
	}

	r := &Recorder{
		outPath:      outPath,
		startedAt:    time.Now(),
		onStop:       opts.OnStop,
		writer:       writer,
		videoInput:   videoInput,
		audioInput:   audioInput,
		hasMicActive: useMic,
	}

	r.queue = sck.DispatchQueueCreate("sh.hyla.winrec", 0)
	r.delegate = sck.Send(sck.Send(objc.ID(delegateCls), "alloc"), "init")
	activeDelegates.Store(r.delegate, r)

	r.stream = sck.Send(sck.Send(sck.Class("SCStream"), "alloc"), "initWithFilter:configuration:delegate:",
		filter, cfg, r.delegate)
	if r.stream == 0 {
		r.cleanupUnlocked()
		_ = os.Remove(outPath)
		return nil, errors.New("winrec: failed to create SCStream")
	}

	var addErr objc.ID
	if !sck.MsgAddStreamOutput(r.stream, sck.Sel("addStreamOutput:type:sampleHandlerQueue:error:"),
		r.delegate, sck.OutputTypeScreen, r.queue, unsafe.Pointer(&addErr)) {
		msg := sck.DescribeNSError(addErr)
		r.cleanupUnlocked()
		_ = os.Remove(outPath)
		return nil, fmt.Errorf("winrec: add screen output: %s", msg)
	}
	r.hasVideoStream = true

	if audioInput != 0 {
		aType := sck.OutputTypeAudio
		if useMic {
			aType = sck.OutputTypeMicrophone
		}
		var aErr objc.ID
		if sck.MsgAddStreamOutput(r.stream, sck.Sel("addStreamOutput:type:sampleHandlerQueue:error:"),
			r.delegate, aType, r.queue, unsafe.Pointer(&aErr)) {
			r.hasAudioStream = true
			r.audioType = aType
		}
	}

	if err := sck.StartStream(r.stream, 10*time.Second); err != nil {
		r.cleanupUnlocked()
		_ = os.Remove(outPath)
		return nil, fmt.Errorf("winrec: startCapture: %w", err)
	}

	r.startedAt = time.Now()
	return r, nil
}

func findSCWindow(windowID uint32) (objc.ID, sck.CGRect, error) {
	content, err := sck.FetchShareableContent(true, false, 10*time.Second)
	if err != nil {
		return 0, sck.CGRect{}, fmt.Errorf("winrec: %w", err)
	}
	defer sck.Send(content, "release")

	windows := sck.Send(content, "windows")
	count := sck.MsgUint(windows, sck.Sel("count"))
	for i := range count {
		w := sck.Send(windows, "objectAtIndex:", i)
		if uint32(sck.MsgUint(w, sck.Sel("windowID"))) == windowID {
			sck.Send(w, "retain")
			frame := sck.MsgRect(w, sck.Sel("frame"))
			return w, frame, nil
		}
	}
	return 0, sck.CGRect{}, fmt.Errorf("winrec: window %d not found in shareable content", windowID)
}

func (r *Recorder) handleSample(sb uintptr, outputType int64) {
	if sb == 0 || !sck.SampleBufferIsValid(sb) || !sck.SampleBufferDataIsReady(sb) {
		return
	}
	defer sck.EnterAutoreleasePool()()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping || r.closed || r.writer == 0 {
		return
	}

	switch outputType {
	case sck.OutputTypeScreen:
		if r.videoInput == 0 || sck.SampleBufferGetImageBuf(sb) == 0 {
			return
		}
		if status, ok := sck.SampleFrameStatus(sb); ok && status != sck.FrameStatusComplete {
			return
		}
		pts := sck.SampleBufferGetPTS(sb)
		if pts.Flags&sck.CMTimeValid == 0 {
			return
		}
		if !r.sessionStarted {
			msgStartSession(r.writer, sck.Sel("startSessionAtSourceTime:"), pts)
			r.sessionStarted = true
			r.firstPTS = pts
			r.lastVideoPTS = pts
		} else if sck.CMTimeCompare(pts, r.lastVideoPTS) <= 0 {
			return
		}
		if sck.MsgBool(r.videoInput, sck.Sel("isReadyForMoreMediaData")) {
			if msgAppendSampleBuffer(r.videoInput, sck.Sel("appendSampleBuffer:"), sb) {
				r.lastVideoPTS = pts
			}
		}

	case sck.OutputTypeAudio, sck.OutputTypeMicrophone:
		if r.audioInput == 0 || !r.sessionStarted {
			return
		}
		pts := sck.SampleBufferGetPTS(sb)
		if pts.Flags&sck.CMTimeValid == 0 || sck.CMTimeCompare(pts, r.firstPTS) < 0 {
			return
		}
		if sck.MsgBool(r.audioInput, sck.Sel("isReadyForMoreMediaData")) {
			_ = msgAppendSampleBuffer(r.audioInput, sck.Sel("appendSampleBuffer:"), sb)
		}
	}
}

func (r *Recorder) handleStreamStopped(nserr objc.ID) {
	var err error
	if nserr != 0 {
		err = errors.New(sck.DescribeNSError(nserr))
	}
	r.mu.Lock()
	alreadyStopping := r.stopping || r.closed
	onStop := r.onStop
	r.mu.Unlock()
	if alreadyStopping {
		return
	}
	go func() {
		_, stopErr := r.Stop()
		if onStop != nil {
			if err != nil {
				onStop(err)
			} else {
				onStop(stopErr)
			}
		}
	}()
}

func (r *Recorder) stop() (string, error) {
	r.stopOnce.Do(func() {
		defer sck.EnterAutoreleasePool()()

		r.mu.Lock()
		r.stopping = true
		stream := r.stream
		delegate := r.delegate
		hasVideo := r.hasVideoStream
		hasAudio := r.hasAudioStream
		audioType := r.audioType
		r.mu.Unlock()

		if stream != 0 {
			sck.StopStream(stream, 5*time.Second)

			if delegate != 0 {
				var rmErr objc.ID
				if hasVideo {
					_ = sck.MsgRemoveStreamOutput(stream, sck.Sel("removeStreamOutput:type:error:"), delegate, sck.OutputTypeScreen, unsafe.Pointer(&rmErr))
				}
				if hasAudio {
					_ = sck.MsgRemoveStreamOutput(stream, sck.Sel("removeStreamOutput:type:error:"), delegate, audioType, unsafe.Pointer(&rmErr))
				}
			}
		}

		r.mu.Lock()
		defer r.mu.Unlock()
		r.closed = true
		if delegate != 0 {
			activeDelegates.Delete(delegate)
		}

		var finishErr error
		if r.writer != 0 {
			if r.sessionStarted {
				if r.videoInput != 0 {
					sck.Send(r.videoInput, "markAsFinished")
				}
				if r.audioInput != 0 {
					sck.Send(r.audioInput, "markAsFinished")
				}
				doneCh := make(chan struct{})
				finBlk := objc.NewBlock(func(_ objc.Block) {
					close(doneCh)
				})
				sck.Send(r.writer, "finishWritingWithCompletionHandler:", finBlk)
				select {
				case <-doneCh:
				case <-time.After(10 * time.Second):
					finishErr = errors.New("winrec: timed out finalizing MP4")
				}
				finBlk.Release()
				if finishErr == nil && sck.MsgInt(r.writer, sck.Sel("status")) != writerStatusDone {
					finishErr = fmt.Errorf("winrec: finishWriting: %s", sck.DescribeNSError(sck.Send(r.writer, "error")))
				}
			} else {
				if sck.MsgInt(r.writer, sck.Sel("status")) == writerStatusWriting {
					sck.Send(r.writer, "cancelWriting")
				}
				_ = os.Remove(r.outPath)
				finishErr = errors.New("winrec: no video frames captured")
			}
		}

		r.releaseObjCLocked()
		r.stopPath = r.outPath
		r.stopErr = finishErr
	})
	return r.stopPath, r.stopErr
}

func (r *Recorder) cleanupUnlocked() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopping = true
	r.closed = true
	if r.delegate != 0 {
		activeDelegates.Delete(r.delegate)
	}
	if r.writer != 0 && sck.MsgInt(r.writer, sck.Sel("status")) == writerStatusWriting {
		sck.Send(r.writer, "cancelWriting")
	}
	r.releaseObjCLocked()
}

func (r *Recorder) releaseObjCLocked() {
	for _, o := range []*objc.ID{&r.stream, &r.delegate, &r.audioInput, &r.videoInput, &r.writer} {
		if *o != 0 {
			sck.Send(*o, "release")
			*o = 0
		}
	}
	if r.queue != 0 {
		sck.DispatchRelease(r.queue)
		r.queue = 0
	}
}

func (r *Recorder) outputPath() string     { return r.outPath }
func (r *Recorder) elapsed() time.Duration { return time.Since(r.startedAt) }
func (r *Recorder) hasMic() bool           { return r.hasMicActive }
