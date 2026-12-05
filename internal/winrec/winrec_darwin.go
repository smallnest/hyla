//go:build darwin && !ios

package winrec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"structs"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	scOutputTypeScreen     int64 = 0
	scOutputTypeAudio      int64 = 1
	scOutputTypeMicrophone int64 = 2

	scFrameStatusComplete int = 0

	pixelFormatBGRA uint32 = 0x42475241 // kCVPixelFormatType_32BGRA
	formatAAC       int64  = 0x61616320 // 'aac '

	avAuthNotDetermined int = 0
	avAuthAuthorized    int = 3

	writerStatusWriting int = 1
	writerStatusDone    int = 2
	writerStatusFailed  int = 3

	cmTimeValid uint32 = 1
)

type cmTime struct {
	_         structs.HostLayout
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

type cgPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cgSize struct {
	_             structs.HostLayout
	Width, Height float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

var (
	sckOnce sync.Once
	sckErr  error

	delegateOnce sync.Once
	delegateErr  error
	delegateCls  objc.Class

	msgBool               func(obj objc.ID, s objc.SEL) bool
	msgSetBool            func(obj objc.ID, s objc.SEL, v bool)
	msgInt                func(obj objc.ID, s objc.SEL) int
	msgUint               func(obj objc.ID, s objc.SEL) uint
	msgSetUint            func(obj objc.ID, s objc.SEL, v uint)
	msgSetInt             func(obj objc.ID, s objc.SEL, v int)
	msgSetU32             func(obj objc.ID, s objc.SEL, v uint32)
	msgFloat64            func(obj objc.ID, s objc.SEL) float64
	msgRect               func(obj objc.ID, s objc.SEL) cgRect
	msgSetCMTime          func(obj objc.ID, s objc.SEL, t cmTime)
	msgStartSession       func(obj objc.ID, s objc.SEL, t cmTime)
	msgResponds           func(obj objc.ID, s objc.SEL, target objc.SEL) bool
	msgGetShareable       func(cls objc.ID, s objc.SEL, exclDesktop, onScreenOnly bool, block objc.Block)
	msgAddStreamOutput    func(obj objc.ID, s objc.SEL, output objc.ID, typ int64, queue uintptr, errOut unsafe.Pointer) bool
	msgRemoveStreamOutput func(obj objc.ID, s objc.SEL, output objc.ID, typ int64, errOut unsafe.Pointer) bool
	msgAppendSampleBuffer func(obj objc.ID, s objc.SEL, sb uintptr) bool
	msgAuthStatus         func(cls objc.ID, s objc.SEL, mediaType objc.ID) int
	msgRequestAuth        func(cls objc.ID, s objc.SEL, mediaType objc.ID, block objc.Block)

	poolPush                  func() uintptr
	poolPop                   func(pool uintptr)
	dispatchQueueCreate       func(label string, attr uintptr) uintptr
	dispatchRelease           func(obj uintptr)
	cfRelease                 func(obj uintptr)
	cfRetain                  func(obj uintptr) uintptr
	cfArrayGetCount           func(arr uintptr) int
	cfArrayGetValueAtIndex    func(arr uintptr, idx int) uintptr
	cfDictionaryGetValue      func(dict, key uintptr) uintptr
	cgPreflightScreenCapture  func() bool
	cgRequestScreenCapture    func() bool
	cmSampleBufferIsValid     func(sb uintptr) bool
	cmSampleBufferDataIsReady func(sb uintptr) bool
	cmSampleBufferGetPTS      func(sb uintptr) cmTime
	cmSampleBufferAttachments func(sb uintptr, createIfNecessary bool) uintptr
	cmSampleBufferGetImageBuf func(sb uintptr) uintptr
	cmTimeCompare             func(t1, t2 cmTime) int32

	sckKeys = map[string]uintptr{}
	sckSels sync.Map

	activeDelegates sync.Map // objc.ID -> *Recorder
)

func loadSCK() error {
	sckOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				sckErr = fmt.Errorf("winrec: ScreenCaptureKit init failed: %v", v)
			}
		}()
		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				panic(err)
			}
			return h
		}
		objcLib := open("/usr/lib/libobjc.A.dylib")
		sysLib := open("/usr/lib/libSystem.B.dylib")
		open("/System/Library/Frameworks/Foundation.framework/Foundation")
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cg := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
		cm := open("/System/Library/Frameworks/CoreMedia.framework/CoreMedia")
		av := open("/System/Library/Frameworks/AVFoundation.framework/AVFoundation")
		sck := open("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit")

		msgSend, err := purego.Dlsym(objcLib, "objc_msgSend")
		if err != nil {
			panic(err)
		}
		msgSendStret := msgSend
		if runtime.GOARCH == "amd64" {
			msgSendStret, err = purego.Dlsym(objcLib, "objc_msgSend_stret")
			if err != nil {
				panic(err)
			}
		}

		purego.RegisterFunc(&msgBool, msgSend)
		purego.RegisterFunc(&msgSetBool, msgSend)
		purego.RegisterFunc(&msgInt, msgSend)
		purego.RegisterFunc(&msgUint, msgSend)
		purego.RegisterFunc(&msgSetUint, msgSend)
		purego.RegisterFunc(&msgSetInt, msgSend)
		purego.RegisterFunc(&msgSetU32, msgSend)
		purego.RegisterFunc(&msgFloat64, msgSend)
		purego.RegisterFunc(&msgRect, msgSendStret)
		purego.RegisterFunc(&msgSetCMTime, msgSend)
		purego.RegisterFunc(&msgStartSession, msgSend)
		purego.RegisterFunc(&msgResponds, msgSend)
		purego.RegisterFunc(&msgGetShareable, msgSend)
		purego.RegisterFunc(&msgAddStreamOutput, msgSend)
		purego.RegisterFunc(&msgRemoveStreamOutput, msgSend)
		purego.RegisterFunc(&msgAppendSampleBuffer, msgSend)
		purego.RegisterFunc(&msgAuthStatus, msgSend)
		purego.RegisterFunc(&msgRequestAuth, msgSend)

		purego.RegisterLibFunc(&poolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&poolPop, objcLib, "objc_autoreleasePoolPop")
		purego.RegisterLibFunc(&dispatchQueueCreate, sysLib, "dispatch_queue_create")
		purego.RegisterLibFunc(&dispatchRelease, sysLib, "dispatch_release")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&cfRetain, cf, "CFRetain")
		purego.RegisterLibFunc(&cfArrayGetCount, cf, "CFArrayGetCount")
		purego.RegisterLibFunc(&cfArrayGetValueAtIndex, cf, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&cfDictionaryGetValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&cgPreflightScreenCapture, cg, "CGPreflightScreenCaptureAccess")
		purego.RegisterLibFunc(&cgRequestScreenCapture, cg, "CGRequestScreenCaptureAccess")
		purego.RegisterLibFunc(&cmSampleBufferIsValid, cm, "CMSampleBufferIsValid")
		purego.RegisterLibFunc(&cmSampleBufferDataIsReady, cm, "CMSampleBufferDataIsReady")
		purego.RegisterLibFunc(&cmSampleBufferGetPTS, cm, "CMSampleBufferGetPresentationTimeStamp")
		purego.RegisterLibFunc(&cmSampleBufferAttachments, cm, "CMSampleBufferGetSampleAttachmentsArray")
		purego.RegisterLibFunc(&cmSampleBufferGetImageBuf, cm, "CMSampleBufferGetImageBuffer")
		purego.RegisterLibFunc(&cmTimeCompare, cm, "CMTimeCompare")

		for lib, names := range map[uintptr][]string{
			av: {
				"AVFileTypeMPEG4", "AVMediaTypeVideo", "AVMediaTypeAudio",
				"AVVideoCodecKey", "AVVideoCodecTypeH264", "AVVideoWidthKey", "AVVideoHeightKey",
				"AVVideoCompressionPropertiesKey", "AVVideoAverageBitRateKey",
				"AVVideoExpectedSourceFrameRateKey", "AVVideoMaxKeyFrameIntervalKey",
				"AVVideoProfileLevelKey", "AVVideoProfileLevelH264HighAutoLevel",
				"AVVideoColorPropertiesKey", "AVVideoColorPrimariesKey", "AVVideoColorPrimaries_ITU_R_709_2",
				"AVVideoTransferFunctionKey", "AVVideoTransferFunction_ITU_R_709_2",
				"AVVideoYCbCrMatrixKey", "AVVideoYCbCrMatrix_ITU_R_709_2",
				"AVFormatIDKey", "AVSampleRateKey", "AVNumberOfChannelsKey", "AVEncoderBitRateKey",
			},
			sck: {"SCStreamFrameInfoStatus"},
		} {
			for _, name := range names {
				p, err := purego.Dlsym(lib, name)
				if err != nil || p == 0 {
					panic("missing symbol " + name)
				}
				sckKeys[name] = *(*uintptr)(cptr(p))
			}
		}

		for _, cls := range []string{"SCShareableContent", "SCContentFilter", "SCStreamConfiguration", "SCStream", "AVAssetWriter", "AVAssetWriterInput"} {
			if class(cls) == 0 {
				panic("missing class " + cls)
			}
		}
	})
	return sckErr
}

func loadDelegateClass() error {
	delegateOnce.Do(func() {
		var protos []*objc.Protocol
		for _, name := range []string{"SCStreamOutput", "SCStreamDelegate"} {
			if p := objc.GetProtocol(name); p != nil {
				protos = append(protos, p)
			}
		}
		cls, err := objc.RegisterClass(
			"HylaSCStreamOutput",
			objc.GetClass("NSObject"),
			protos,
			nil,
			[]objc.MethodDef{
				{
					Cmd: sel("stream:didOutputSampleBuffer:ofType:"),
					Fn: func(self objc.ID, _cmd objc.SEL, stream objc.ID, sb uintptr, outputType int64) {
						if v, ok := activeDelegates.Load(self); ok {
							v.(*Recorder).handleSample(sb, outputType)
						}
					},
				},
				{
					Cmd: sel("stream:didStopWithError:"),
					Fn: func(self objc.ID, _cmd objc.SEL, stream objc.ID, nserr objc.ID) {
						if v, ok := activeDelegates.Load(self); ok {
							v.(*Recorder).handleStreamStopped(nserr)
						}
					},
				},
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

func sel(name string) objc.SEL {
	if s, ok := sckSels.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	sckSels.Store(name, s)
	return s
}

// enterAutoreleasePool locks the goroutine to its OS thread and pushes an
// Objective-C autorelease pool. Defer the returned closure so poolPop always
// runs on the same OS thread before UnlockOSThread, even if the goroutine
// parks on channels in between.
func enterAutoreleasePool() func() {
	runtime.LockOSThread()
	pool := poolPush()
	return func() {
		defer runtime.UnlockOSThread()
		poolPop(pool)
	}
}

func send(obj objc.ID, name string, args ...any) objc.ID { return obj.Send(sel(name), args...) }
func class(name string) objc.ID                          { return objc.ID(objc.GetClass(name)) }
func key(name string) objc.ID                            { return objc.ID(sckKeys[name]) }
func nsString(s string) objc.ID                          { return send(class("NSString"), "stringWithUTF8String:", s) }
func nsInt(n int64) objc.ID                              { return send(class("NSNumber"), "numberWithLongLong:", n) }
func cptr(a uintptr) unsafe.Pointer                      { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func nsDict(kv ...objc.ID) objc.ID {
	n := len(kv) / 2
	keys, values := make([]objc.ID, n), make([]objc.ID, n)
	for i := range n {
		keys[i], values[i] = kv[2*i], kv[2*i+1]
	}
	return send(class("NSDictionary"), "dictionaryWithObjects:forKeys:count:",
		unsafe.Pointer(&values[0]), unsafe.Pointer(&keys[0]), uint(n))
}

func goString(str objc.ID) string {
	if str == 0 {
		return ""
	}
	p := uintptr(send(str, "UTF8String"))
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(cptr(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(cptr(p)), n))
}

func describeNSError(nserr objc.ID) string {
	if nserr == 0 {
		return "unknown error"
	}
	msg := goString(send(nserr, "localizedDescription"))
	if reason := goString(send(nserr, "localizedFailureReason")); reason != "" {
		msg += ": " + reason
	}
	return msg
}

func supported() bool {
	return loadSCK() == nil
}

func hasPermission() bool {
	if loadSCK() != nil || cgPreflightScreenCapture == nil {
		return false
	}
	return cgPreflightScreenCapture()
}

func requestPermission() bool {
	if loadSCK() != nil || cgRequestScreenCapture == nil {
		return false
	}
	return cgRequestScreenCapture()
}

func windowInfo(handle uintptr) (uint32, float64, error) {
	if err := loadSCK(); err != nil {
		return 0, 0, err
	}
	if handle == 0 {
		return 0, 0, errors.New("winrec: window handle is nil")
	}
	nsWin := objc.ID(handle)
	winNum := msgInt(nsWin, sel("windowNumber"))
	if winNum <= 0 {
		return 0, 0, fmt.Errorf("winrec: invalid window number %d", winNum)
	}
	scale := msgFloat64(nsWin, sel("backingScaleFactor"))
	if scale <= 0 {
		scale = 2.0
	}
	return uint32(winNum), scale, nil
}

func ensureMicAuthorized() bool {
	cls := class("AVCaptureDevice")
	if cls == 0 {
		return false
	}
	mediaAudio := key("AVMediaTypeAudio")
	status := msgAuthStatus(cls, sel("authorizationStatusForMediaType:"), mediaAudio)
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
	msgRequestAuth(cls, sel("requestAccessForMediaType:completionHandler:"), mediaAudio, blk)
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
	firstPTS       cmTime
	lastVideoPTS   cmTime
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

	defer enterAutoreleasePool()()

	scWin, frame, err := findSCWindow(windowID)
	if err != nil {
		return nil, err
	}
	defer send(scWin, "release")

	width, height := videoDimensions(frame.Size.Width, frame.Size.Height, scale)
	bitrate := videoBitrate(width, height, fps)

	filter := send(send(class("SCContentFilter"), "alloc"), "initWithDesktopIndependentWindow:", scWin)
	if filter == 0 {
		return nil, errors.New("winrec: failed to create SCContentFilter")
	}
	defer send(filter, "release")

	cfg := send(send(class("SCStreamConfiguration"), "alloc"), "init")
	if cfg == 0 {
		return nil, errors.New("winrec: failed to create SCStreamConfiguration")
	}
	defer send(cfg, "release")

	msgSetUint(cfg, sel("setWidth:"), uint(width))
	msgSetUint(cfg, sel("setHeight:"), uint(height))
	msgSetCMTime(cfg, sel("setMinimumFrameInterval:"), cmTime{Value: 1, Timescale: int32(fps), Flags: cmTimeValid})
	msgSetU32(cfg, sel("setPixelFormat:"), pixelFormatBGRA)
	msgSetInt(cfg, sel("setQueueDepth:"), 6)
	msgSetBool(cfg, sel("setShowsCursor:"), opts.ShowCursor)
	msgSetBool(cfg, sel("setScalesToFit:"), true)

	if msgResponds(cfg, sel("respondsToSelector:"), sel("setPreservesAspectRatio:")) {
		msgSetBool(cfg, sel("setPreservesAspectRatio:"), true)
	}
	if msgResponds(cfg, sel("respondsToSelector:"), sel("setIgnoreShadowsSingleWindow:")) {
		msgSetBool(cfg, sel("setIgnoreShadowsSingleWindow:"), true)
	}
	if msgResponds(cfg, sel("respondsToSelector:"), sel("setIncludeChildWindows:")) {
		msgSetBool(cfg, sel("setIncludeChildWindows:"), true)
	}

	useMic := false
	useAppAudio := false
	if opts.WithMic && msgResponds(cfg, sel("respondsToSelector:"), sel("setCaptureMicrophone:")) {
		if ensureMicAuthorized() {
			msgSetBool(cfg, sel("setCaptureMicrophone:"), true)
			useMic = true
		}
	}
	if !useMic && opts.WithAudio && msgResponds(cfg, sel("respondsToSelector:"), sel("setCapturesAudio:")) {
		msgSetBool(cfg, sel("setCapturesAudio:"), true)
		msgSetInt(cfg, sel("setSampleRate:"), 48000)
		msgSetInt(cfg, sel("setChannelCount:"), 2)
		msgSetBool(cfg, sel("setExcludesCurrentProcessAudio:"), false)
		useAppAudio = true
	}

	url := send(class("NSURL"), "fileURLWithPath:", nsString(outPath))
	var nserr objc.ID
	writer := send(send(class("AVAssetWriter"), "alloc"), "initWithURL:fileType:error:",
		url, key("AVFileTypeMPEG4"), unsafe.Pointer(&nserr))
	if writer == 0 {
		return nil, fmt.Errorf("winrec: AVAssetWriter init: %s", describeNSError(nserr))
	}
	msgSetBool(writer, sel("setShouldOptimizeForNetworkUse:"), true)

	videoSettings := nsDict(
		key("AVVideoCodecKey"), key("AVVideoCodecTypeH264"),
		key("AVVideoWidthKey"), nsInt(int64(width)),
		key("AVVideoHeightKey"), nsInt(int64(height)),
		key("AVVideoColorPropertiesKey"), nsDict(
			key("AVVideoColorPrimariesKey"), key("AVVideoColorPrimaries_ITU_R_709_2"),
			key("AVVideoTransferFunctionKey"), key("AVVideoTransferFunction_ITU_R_709_2"),
			key("AVVideoYCbCrMatrixKey"), key("AVVideoYCbCrMatrix_ITU_R_709_2"),
		),
		key("AVVideoCompressionPropertiesKey"), nsDict(
			key("AVVideoAverageBitRateKey"), nsInt(int64(bitrate)),
			key("AVVideoExpectedSourceFrameRateKey"), nsInt(int64(fps)),
			key("AVVideoMaxKeyFrameIntervalKey"), nsInt(int64(fps*2)),
			key("AVVideoProfileLevelKey"), key("AVVideoProfileLevelH264HighAutoLevel"),
		),
	)
	videoInput := send(class("AVAssetWriterInput"), "assetWriterInputWithMediaType:outputSettings:",
		key("AVMediaTypeVideo"), videoSettings)
	if videoInput == 0 {
		send(writer, "release")
		return nil, errors.New("winrec: failed to create video AVAssetWriterInput")
	}
	send(videoInput, "retain")
	msgSetBool(videoInput, sel("setExpectsMediaDataInRealTime:"), true)
	if !msgBoolWithArg(writer, sel("canAddInput:"), videoInput) {
		send(videoInput, "release")
		send(writer, "release")
		return nil, errors.New("winrec: cannot add video input to AVAssetWriter")
	}
	send(writer, "addInput:", videoInput)

	var audioInput objc.ID
	if useMic || useAppAudio {
		audioSettings := nsDict(
			key("AVFormatIDKey"), nsInt(formatAAC),
			key("AVSampleRateKey"), nsInt(48000),
			key("AVNumberOfChannelsKey"), nsInt(2),
			key("AVEncoderBitRateKey"), nsInt(128000),
		)
		audioInput = send(class("AVAssetWriterInput"), "assetWriterInputWithMediaType:outputSettings:",
			key("AVMediaTypeAudio"), audioSettings)
		if audioInput != 0 {
			send(audioInput, "retain")
			msgSetBool(audioInput, sel("setExpectsMediaDataInRealTime:"), true)
			if msgBoolWithArg(writer, sel("canAddInput:"), audioInput) {
				send(writer, "addInput:", audioInput)
			} else {
				send(audioInput, "release")
				audioInput = 0
				useMic = false
				useAppAudio = false
			}
		} else {
			useMic = false
			useAppAudio = false
		}
	}

	if !msgBool(writer, sel("startWriting")) {
		errMsg := describeNSError(send(writer, "error"))
		if audioInput != 0 {
			send(audioInput, "release")
		}
		send(videoInput, "release")
		send(writer, "release")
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

	r.queue = dispatchQueueCreate("sh.hyla.winrec", 0)
	r.delegate = send(send(objc.ID(delegateCls), "alloc"), "init")
	activeDelegates.Store(r.delegate, r)

	r.stream = send(send(class("SCStream"), "alloc"), "initWithFilter:configuration:delegate:",
		filter, cfg, r.delegate)
	if r.stream == 0 {
		r.cleanupUnlocked()
		_ = os.Remove(outPath)
		return nil, errors.New("winrec: failed to create SCStream")
	}

	var addErr objc.ID
	if !msgAddStreamOutput(r.stream, sel("addStreamOutput:type:sampleHandlerQueue:error:"),
		r.delegate, scOutputTypeScreen, r.queue, unsafe.Pointer(&addErr)) {
		msg := describeNSError(addErr)
		r.cleanupUnlocked()
		_ = os.Remove(outPath)
		return nil, fmt.Errorf("winrec: add screen output: %s", msg)
	}
	r.hasVideoStream = true

	if audioInput != 0 {
		aType := scOutputTypeAudio
		if useMic {
			aType = scOutputTypeMicrophone
		}
		var aErr objc.ID
		if msgAddStreamOutput(r.stream, sel("addStreamOutput:type:sampleHandlerQueue:error:"),
			r.delegate, aType, r.queue, unsafe.Pointer(&aErr)) {
			r.hasAudioStream = true
			r.audioType = aType
		}
	}

	startCh := make(chan error, 1)
	startBlk := objc.NewBlock(func(_ objc.Block, capErr objc.ID) {
		if capErr != 0 {
			startCh <- errors.New(describeNSError(capErr))
			return
		}
		startCh <- nil
	})
	defer startBlk.Release()

	send(r.stream, "startCaptureWithCompletionHandler:", startBlk)
	select {
	case err := <-startCh:
		if err != nil {
			r.cleanupUnlocked()
			_ = os.Remove(outPath)
			return nil, fmt.Errorf("winrec: startCapture: %w", err)
		}
	case <-time.After(10 * time.Second):
		r.cleanupUnlocked()
		_ = os.Remove(outPath)
		return nil, errors.New("winrec: timed out starting capture")
	}

	r.startedAt = time.Now()
	return r, nil
}

func msgBoolWithArg(obj objc.ID, s objc.SEL, arg objc.ID) bool {
	return byte(obj.Send(s, arg)) != 0
}

func findSCWindow(windowID uint32) (objc.ID, cgRect, error) {
	type res struct {
		content objc.ID
		nserr   objc.ID
	}
	ch := make(chan res, 1)
	blk := objc.NewBlock(func(_ objc.Block, content, nserr objc.ID) {
		if content != 0 {
			send(content, "retain")
		}
		if nserr != 0 {
			send(nserr, "retain")
		}
		ch <- res{content: content, nserr: nserr}
	})
	defer blk.Release()

	msgGetShareable(class("SCShareableContent"),
		sel("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"),
		true, false, blk)

	var r res
	select {
	case r = <-ch:
	case <-time.After(10 * time.Second):
		return 0, cgRect{}, errors.New("winrec: timed out querying shareable windows")
	}
	if r.content != 0 {
		defer send(r.content, "release")
	}
	if r.nserr != 0 {
		defer send(r.nserr, "release")
	}
	if r.nserr != 0 || r.content == 0 {
		return 0, cgRect{}, fmt.Errorf("winrec: SCShareableContent: %s", describeNSError(r.nserr))
	}

	windows := send(r.content, "windows")
	count := msgUint(windows, sel("count"))
	for i := range count {
		w := send(windows, "objectAtIndex:", i)
		if uint32(msgUint(w, sel("windowID"))) == windowID {
			send(w, "retain")
			frame := msgRect(w, sel("frame"))
			return w, frame, nil
		}
	}
	return 0, cgRect{}, fmt.Errorf("winrec: window %d not found in shareable content", windowID)
}

func (r *Recorder) handleSample(sb uintptr, outputType int64) {
	if sb == 0 || !cmSampleBufferIsValid(sb) || !cmSampleBufferDataIsReady(sb) {
		return
	}
	defer enterAutoreleasePool()()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping || r.closed || r.writer == 0 {
		return
	}

	switch outputType {
	case scOutputTypeScreen:
		if r.videoInput == 0 || cmSampleBufferGetImageBuf(sb) == 0 {
			return
		}
		if status, ok := sampleFrameStatus(sb); ok && status != scFrameStatusComplete {
			return
		}
		pts := cmSampleBufferGetPTS(sb)
		if pts.Flags&cmTimeValid == 0 {
			return
		}
		if !r.sessionStarted {
			msgStartSession(r.writer, sel("startSessionAtSourceTime:"), pts)
			r.sessionStarted = true
			r.firstPTS = pts
			r.lastVideoPTS = pts
		} else if cmTimeCompare(pts, r.lastVideoPTS) <= 0 {
			return
		}
		if msgBool(r.videoInput, sel("isReadyForMoreMediaData")) {
			if msgAppendSampleBuffer(r.videoInput, sel("appendSampleBuffer:"), sb) {
				r.lastVideoPTS = pts
			}
		}

	case scOutputTypeAudio, scOutputTypeMicrophone:
		if r.audioInput == 0 || !r.sessionStarted {
			return
		}
		pts := cmSampleBufferGetPTS(sb)
		if pts.Flags&cmTimeValid == 0 || cmTimeCompare(pts, r.firstPTS) < 0 {
			return
		}
		if msgBool(r.audioInput, sel("isReadyForMoreMediaData")) {
			_ = msgAppendSampleBuffer(r.audioInput, sel("appendSampleBuffer:"), sb)
		}
	}
}

func sampleFrameStatus(sb uintptr) (int, bool) {
	arr := cmSampleBufferAttachments(sb, false)
	if arr == 0 || cfArrayGetCount(arr) == 0 {
		return 0, false
	}
	dict := cfArrayGetValueAtIndex(arr, 0)
	if dict == 0 {
		return 0, false
	}
	val := cfDictionaryGetValue(dict, sckKeys["SCStreamFrameInfoStatus"])
	if val == 0 {
		return 0, false
	}
	return msgInt(objc.ID(val), sel("integerValue")), true
}

func (r *Recorder) handleStreamStopped(nserr objc.ID) {
	var err error
	if nserr != 0 {
		err = errors.New(describeNSError(nserr))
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
		defer enterAutoreleasePool()()

		r.mu.Lock()
		r.stopping = true
		stream := r.stream
		delegate := r.delegate
		hasVideo := r.hasVideoStream
		hasAudio := r.hasAudioStream
		audioType := r.audioType
		r.mu.Unlock()

		if stream != 0 {
			stopCh := make(chan struct{})
			blk := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
				close(stopCh)
			})
			send(stream, "stopCaptureWithCompletionHandler:", blk)
			select {
			case <-stopCh:
			case <-time.After(5 * time.Second):
			}
			blk.Release()

			if delegate != 0 {
				var rmErr objc.ID
				if hasVideo {
					_ = msgRemoveStreamOutput(stream, sel("removeStreamOutput:type:error:"), delegate, scOutputTypeScreen, unsafe.Pointer(&rmErr))
				}
				if hasAudio {
					_ = msgRemoveStreamOutput(stream, sel("removeStreamOutput:type:error:"), delegate, audioType, unsafe.Pointer(&rmErr))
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
					send(r.videoInput, "markAsFinished")
				}
				if r.audioInput != 0 {
					send(r.audioInput, "markAsFinished")
				}
				doneCh := make(chan struct{})
				finBlk := objc.NewBlock(func(_ objc.Block) {
					close(doneCh)
				})
				send(r.writer, "finishWritingWithCompletionHandler:", finBlk)
				select {
				case <-doneCh:
				case <-time.After(10 * time.Second):
					finishErr = errors.New("winrec: timed out finalizing MP4")
				}
				finBlk.Release()
				if finishErr == nil && msgInt(r.writer, sel("status")) != writerStatusDone {
					finishErr = fmt.Errorf("winrec: finishWriting: %s", describeNSError(send(r.writer, "error")))
				}
			} else {
				if msgInt(r.writer, sel("status")) == writerStatusWriting {
					send(r.writer, "cancelWriting")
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
	if r.writer != 0 && msgInt(r.writer, sel("status")) == writerStatusWriting {
		send(r.writer, "cancelWriting")
	}
	r.releaseObjCLocked()
}

func (r *Recorder) releaseObjCLocked() {
	for _, o := range []*objc.ID{&r.stream, &r.delegate, &r.audioInput, &r.videoInput, &r.writer} {
		if *o != 0 {
			send(*o, "release")
			*o = 0
		}
	}
	if r.queue != 0 {
		dispatchRelease(r.queue)
		r.queue = 0
	}
}

func (r *Recorder) outputPath() string { return r.outPath }
func (r *Recorder) elapsed() time.Duration {
	return time.Since(r.startedAt)
}
func (r *Recorder) hasMic() bool { return r.hasMicActive }
