//go:build darwin && !ios

package remotedesktop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"runtime"
	"structs"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	scOutputTypeScreen    int64  = 0
	scFrameStatusComplete int    = 0
	pixelFormatBGRA       uint32 = 0x42475241 // 'BGRA'
	codecTypeH264         uint32 = 0x61766331 // 'avc1'
	cmTimeValid           uint32 = 1
	cvLockReadOnly        uint64 = 1
	cfNumberSInt32Type    int64  = 3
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

// CaptureConfig configures a native screen capture session.
type CaptureConfig struct {
	DisplayIndex int
	FPS          int
	Bitrate      int
	JPEGQuality  int
	MaxWidth     int
	Codec        string // "h264" or "jpeg"
	OnFrame      func(typ byte, ptsUs uint64, data []byte)
	OnConfig     func(spsPPS []byte)
	OnError      func(err error)
}

var (
	rdLibOnce sync.Once
	rdLibErr  error

	rdDelegateOnce sync.Once
	rdDelegateErr  error
	rdDelegateCls  objc.Class

	rdMsgBool               func(obj objc.ID, s objc.SEL) bool
	rdMsgInt                func(obj objc.ID, s objc.SEL) int
	rdMsgUint               func(obj objc.ID, s objc.SEL) uint
	rdMsgSetBool            func(obj objc.ID, s objc.SEL, v bool)
	rdMsgSetInt             func(obj objc.ID, s objc.SEL, v int)
	rdMsgSetUint            func(obj objc.ID, s objc.SEL, v uint)
	rdMsgSetU32             func(obj objc.ID, s objc.SEL, v uint32)
	rdMsgRect               func(obj objc.ID, s objc.SEL) cgRect
	rdMsgSetCMTime          func(obj objc.ID, s objc.SEL, t cmTime)
	rdMsgResponds           func(obj objc.ID, s objc.SEL, target objc.SEL) bool
	rdMsgGetShareable       func(cls objc.ID, s objc.SEL, exclDesktop, onScreenOnly bool, block objc.Block)
	rdMsgAddStreamOutput    func(obj objc.ID, s objc.SEL, output objc.ID, typ int64, queue uintptr, errOut unsafe.Pointer) bool
	rdMsgRemoveStreamOutput func(obj objc.ID, s objc.SEL, output objc.ID, typ int64, errOut unsafe.Pointer) bool

	rdPoolPush                  func() uintptr
	rdPoolPop                   func(pool uintptr)
	rdDispatchQueueCreate       func(label string, attr uintptr) uintptr
	rdDispatchRelease           func(obj uintptr)
	rdCFRelease                 func(obj uintptr)
	rdCFArrayGetCount           func(arr uintptr) int
	rdCFArrayGetValueAtIndex    func(arr uintptr, idx int) uintptr
	rdCFDictionaryGetValue      func(dict, key uintptr) uintptr
	rdCFBooleanGetValue         func(b uintptr) bool
	rdCFNumberCreate            func(alloc uintptr, typ int64, valPtr unsafe.Pointer) uintptr
	rdCGPreflightScreenCapture  func() bool
	rdCGDisplayBounds           func(displayID uint32) cgRect
	rdCMSampleBufferIsValid     func(sb uintptr) bool
	rdCMSampleBufferDataIsReady func(sb uintptr) bool
	rdCMSampleBufferGetPTS      func(sb uintptr) cmTime
	rdCMSampleBufferAttachments func(sb uintptr, createIfNecessary bool) uintptr
	rdCMSampleBufferGetImageBuf func(sb uintptr) uintptr
	rdCMSampleBufferGetFmtDesc  func(sb uintptr) uintptr
	rdCMSampleBufferGetDataBuf  func(sb uintptr) uintptr
	rdCMBlockBufferGetDataPtr   func(bb uintptr, offset uint, lenAtOffsetOut, totalLenOut *uint, dataPtrOut *uintptr) int32
	rdCMVideoFmtGetH264ParamSet func(fmtDesc uintptr, idx uint, ptrOut *uintptr, sizeOut *uint, countOut *uint, nalLenOut *int32) int32
	rdCVPixelBufferLock         func(pb uintptr, flags uint64) int32
	rdCVPixelBufferUnlock       func(pb uintptr, flags uint64) int32
	rdCVPixelBufferGetBaseAddr  func(pb uintptr) uintptr
	rdCVPixelBufferGetBPR       func(pb uintptr) uint
	rdCVPixelBufferGetWidth     func(pb uintptr) uint
	rdCVPixelBufferGetHeight    func(pb uintptr) uint

	rdVTCreateSession  func(alloc uintptr, width, height int32, codecType uint32, encSpec, srcAttrs, dataAlloc uintptr, cb uintptr, refCon uintptr, out *uintptr) int32
	rdVTSetProperty    func(session, key, val uintptr) int32
	rdVTPrepare        func(session uintptr) int32
	rdVTEncodeFrame    func(session, imageBuf uintptr, pts, dur cmTime, frameProps, srcRefCon uintptr, infoFlagsOut *uint32) int32
	rdVTCompleteFrames func(session uintptr, untilPTS cmTime) int32
	rdVTInvalidate     func(session uintptr)

	rdSyms      = map[string]uintptr{}
	rdSels      sync.Map
	rdDelegates sync.Map // objc.ID -> *Session
	rdVTSessions sync.Map // uintptr(id) -> *Session
	rdVTNextID  atomic.Uintptr
	rdVTCBOnce  sync.Once
	rdVTCBPtr   uintptr
)

func loadCaptureLibs() error {
	rdLibOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				rdLibErr = fmt.Errorf("remotedesktop: macOS framework init failed: %v", v)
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
		cv := open("/System/Library/Frameworks/CoreVideo.framework/CoreVideo")
		vt := open("/System/Library/Frameworks/VideoToolbox.framework/VideoToolbox")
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

		purego.RegisterFunc(&rdMsgBool, msgSend)
		purego.RegisterFunc(&rdMsgInt, msgSend)
		purego.RegisterFunc(&rdMsgUint, msgSend)
		purego.RegisterFunc(&rdMsgSetBool, msgSend)
		purego.RegisterFunc(&rdMsgSetInt, msgSend)
		purego.RegisterFunc(&rdMsgSetUint, msgSend)
		purego.RegisterFunc(&rdMsgSetU32, msgSend)
		purego.RegisterFunc(&rdMsgRect, msgSendStret)
		purego.RegisterFunc(&rdMsgSetCMTime, msgSend)
		purego.RegisterFunc(&rdMsgResponds, msgSend)
		purego.RegisterFunc(&rdMsgGetShareable, msgSend)
		purego.RegisterFunc(&rdMsgAddStreamOutput, msgSend)
		purego.RegisterFunc(&rdMsgRemoveStreamOutput, msgSend)

		purego.RegisterLibFunc(&rdPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&rdPoolPop, objcLib, "objc_autoreleasePoolPop")
		purego.RegisterLibFunc(&rdDispatchQueueCreate, sysLib, "dispatch_queue_create")
		purego.RegisterLibFunc(&rdDispatchRelease, sysLib, "dispatch_release")
		purego.RegisterLibFunc(&rdCFRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&rdCFArrayGetCount, cf, "CFArrayGetCount")
		purego.RegisterLibFunc(&rdCFArrayGetValueAtIndex, cf, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&rdCFDictionaryGetValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&rdCFBooleanGetValue, cf, "CFBooleanGetValue")
		purego.RegisterLibFunc(&rdCFNumberCreate, cf, "CFNumberCreate")
		purego.RegisterLibFunc(&rdCGPreflightScreenCapture, cg, "CGPreflightScreenCaptureAccess")
		purego.RegisterLibFunc(&rdCGDisplayBounds, cg, "CGDisplayBounds")
		purego.RegisterLibFunc(&rdCMSampleBufferIsValid, cm, "CMSampleBufferIsValid")
		purego.RegisterLibFunc(&rdCMSampleBufferDataIsReady, cm, "CMSampleBufferDataIsReady")
		purego.RegisterLibFunc(&rdCMSampleBufferGetPTS, cm, "CMSampleBufferGetPresentationTimeStamp")
		purego.RegisterLibFunc(&rdCMSampleBufferAttachments, cm, "CMSampleBufferGetSampleAttachmentsArray")
		purego.RegisterLibFunc(&rdCMSampleBufferGetImageBuf, cm, "CMSampleBufferGetImageBuffer")
		purego.RegisterLibFunc(&rdCMSampleBufferGetFmtDesc, cm, "CMSampleBufferGetFormatDescription")
		purego.RegisterLibFunc(&rdCMSampleBufferGetDataBuf, cm, "CMSampleBufferGetDataBuffer")
		purego.RegisterLibFunc(&rdCMBlockBufferGetDataPtr, cm, "CMBlockBufferGetDataPointer")
		purego.RegisterLibFunc(&rdCMVideoFmtGetH264ParamSet, cm, "CMVideoFormatDescriptionGetH264ParameterSetAtIndex")
		purego.RegisterLibFunc(&rdCVPixelBufferLock, cv, "CVPixelBufferLockBaseAddress")
		purego.RegisterLibFunc(&rdCVPixelBufferUnlock, cv, "CVPixelBufferUnlockBaseAddress")
		purego.RegisterLibFunc(&rdCVPixelBufferGetBaseAddr, cv, "CVPixelBufferGetBaseAddress")
		purego.RegisterLibFunc(&rdCVPixelBufferGetBPR, cv, "CVPixelBufferGetBytesPerRow")
		purego.RegisterLibFunc(&rdCVPixelBufferGetWidth, cv, "CVPixelBufferGetWidth")
		purego.RegisterLibFunc(&rdCVPixelBufferGetHeight, cv, "CVPixelBufferGetHeight")

		purego.RegisterLibFunc(&rdVTCreateSession, vt, "VTCompressionSessionCreate")
		purego.RegisterLibFunc(&rdVTSetProperty, vt, "VTSessionSetProperty")
		purego.RegisterLibFunc(&rdVTPrepare, vt, "VTCompressionSessionPrepareToEncodeFrames")
		purego.RegisterLibFunc(&rdVTEncodeFrame, vt, "VTCompressionSessionEncodeFrame")
		purego.RegisterLibFunc(&rdVTCompleteFrames, vt, "VTCompressionSessionCompleteFrames")
		purego.RegisterLibFunc(&rdVTInvalidate, vt, "VTCompressionSessionInvalidate")

		for lib, names := range map[uintptr][]string{
			cf:  {"kCFBooleanTrue", "kCFBooleanFalse"},
			cm:  {"kCMSampleAttachmentKey_NotSync"},
			sck: {"SCStreamFrameInfoStatus"},
			vt: {
				"kVTCompressionPropertyKey_RealTime",
				"kVTCompressionPropertyKey_AllowFrameReordering",
				"kVTCompressionPropertyKey_AverageBitRate",
				"kVTCompressionPropertyKey_MaxKeyFrameInterval",
				"kVTCompressionPropertyKey_ExpectedFrameRate",
				"kVTCompressionPropertyKey_ProfileLevel",
				"kVTProfileLevel_H264_Main_AutoLevel",
				"kVTEncodeFrameOptionKey_ForceKeyFrame",
			},
		} {
			for _, name := range names {
				p, err := purego.Dlsym(lib, name)
				if err != nil || p == 0 {
					continue
				}
				rdSyms[name] = *(*uintptr)(rdCPtr(p))
			}
		}

		for _, cls := range []string{"SCShareableContent", "SCContentFilter", "SCStreamConfiguration", "SCStream"} {
			if rdClass(cls) == 0 {
				panic("missing class " + cls)
			}
		}
	})
	return rdLibErr
}

func loadRDDelegateClass() error {
	rdDelegateOnce.Do(func() {
		var protos []*objc.Protocol
		for _, name := range []string{"SCStreamOutput", "SCStreamDelegate"} {
			if p := objc.GetProtocol(name); p != nil {
				protos = append(protos, p)
			}
		}
		cls, err := objc.RegisterClass(
			"HylaRDStreamOutput",
			objc.GetClass("NSObject"),
			protos,
			nil,
			[]objc.MethodDef{
				{
					Cmd: rdSel("stream:didOutputSampleBuffer:ofType:"),
					Fn: func(self objc.ID, _cmd objc.SEL, stream objc.ID, sb uintptr, outputType int64) {
						if v, ok := rdDelegates.Load(self); ok {
							v.(*Session).handleSample(sb, outputType)
						}
					},
				},
				{
					Cmd: rdSel("stream:didStopWithError:"),
					Fn: func(self objc.ID, _cmd objc.SEL, stream objc.ID, nserr objc.ID) {
						if v, ok := rdDelegates.Load(self); ok {
							v.(*Session).handleStopped(nserr)
						}
					},
				},
			},
		)
		if err != nil {
			rdDelegateErr = fmt.Errorf("remotedesktop: register delegate: %w", err)
			return
		}
		rdDelegateCls = cls
	})
	return rdDelegateErr
}

func vtOutputCallbackPtr() uintptr {
	rdVTCBOnce.Do(func() {
		rdVTCBPtr = purego.NewCallback(func(refCon, srcRefCon uintptr, status int32, infoFlags uint32, sb uintptr) uintptr {
			if status != 0 || sb == 0 {
				return 0
			}
			if v, ok := rdVTSessions.Load(refCon); ok {
				v.(*Session).handleEncodedH264(sb)
			}
			return 0
		})
	})
	return rdVTCBPtr
}

func rdSel(name string) objc.SEL {
	if s, ok := rdSels.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	rdSels.Store(name, s)
	return s
}

func rdSend(obj objc.ID, name string, args ...any) objc.ID { return obj.Send(rdSel(name), args...) }
func rdClass(name string) objc.ID                          { return objc.ID(objc.GetClass(name)) }
func rdCPtr(a uintptr) unsafe.Pointer                      { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func rdEnterPool() func() {
	runtime.LockOSThread()
	pool := rdPoolPush()
	return func() {
		defer runtime.UnlockOSThread()
		rdPoolPop(pool)
	}
}

func rdGoString(str objc.ID) string {
	if str == 0 {
		return ""
	}
	p := uintptr(rdSend(str, "UTF8String"))
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(rdCPtr(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(rdCPtr(p)), n))
}

func rdDescribeNSError(nserr objc.ID) string {
	if nserr == 0 {
		return "unknown error"
	}
	return rdGoString(rdSend(nserr, "localizedDescription"))
}

// HasScreenPermission reports whether macOS Screen Recording permission is granted.
func HasScreenPermission() bool {
	if loadCaptureLibs() != nil || rdCGPreflightScreenCapture == nil {
		return false
	}
	return rdCGPreflightScreenCapture()
}

// ListDisplays returns available macOS displays via ScreenCaptureKit.
func ListDisplays() ([]DisplayInfo, error) {
	if err := loadCaptureLibs(); err != nil {
		return nil, err
	}
	if !HasScreenPermission() {
		return nil, errors.New("remotedesktop: macOS Screen Recording permission is required")
	}
	defer rdEnterPool()()

	content, err := fetchShareableContent()
	if err != nil {
		return nil, err
	}
	defer rdSend(content, "release")

	displays := rdSend(content, "displays")
	count := rdMsgUint(displays, rdSel("count"))
	out := make([]DisplayInfo, 0, count)
	for i := range count {
		d := rdSend(displays, "objectAtIndex:", i)
		did := uint32(rdMsgUint(d, rdSel("displayID")))
		w := rdMsgInt(d, rdSel("width"))
		h := rdMsgInt(d, rdSel("height"))
		bounds := rdCGDisplayBounds(did)
		scale := 1.0
		if bounds.Size.Width > 0 && w > 0 {
			scale = float64(w) / bounds.Size.Width
			if scale < 1.0 {
				scale = 1.0
			}
		}
		out = append(out, DisplayInfo{
			Index:  int(i),
			ID:     did,
			Width:  w,
			Height: h,
			Scale:  scale,
		})
	}
	return out, nil
}

func fetchShareableContent() (objc.ID, error) {
	type res struct {
		content objc.ID
		nserr   objc.ID
	}
	ch := make(chan res, 1)
	blk := objc.NewBlock(func(_ objc.Block, content, nserr objc.ID) {
		if content != 0 {
			rdSend(content, "retain")
		}
		if nserr != 0 {
			rdSend(nserr, "retain")
		}
		ch <- res{content: content, nserr: nserr}
	})
	defer blk.Release()

	rdMsgGetShareable(rdClass("SCShareableContent"),
		rdSel("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"),
		false, true, blk)

	var r res
	select {
	case r = <-ch:
	case <-time.After(10 * time.Second):
		return 0, errors.New("remotedesktop: timed out querying displays")
	}
	if r.nserr != 0 {
		defer rdSend(r.nserr, "release")
		if r.content != 0 {
			rdSend(r.content, "release")
		}
		return 0, fmt.Errorf("remotedesktop: SCShareableContent: %s", rdDescribeNSError(r.nserr))
	}
	if r.content == 0 {
		return 0, errors.New("remotedesktop: empty SCShareableContent")
	}
	return r.content, nil
}

// Session represents an active macOS screen capture and encoding session.
type Session struct {
	mu       sync.Mutex
	cfg      CaptureConfig
	codec    string
	width    int
	height   int
	fps      int
	display  DisplayInfo
	stream   objc.ID
	delegate objc.ID
	queue    uintptr

	vtSession uintptr
	vtRefID   uintptr
	forceKF   atomic.Bool
	sentCfg   atomic.Bool
	startTime time.Time
	closed    bool
	closeOnce sync.Once

	jpegBuf bytes.Buffer
}

// StartCapture begins capturing the requested display and encoding frames.
func StartCapture(cfg CaptureConfig) (*Session, HelloPayload, error) {
	if err := loadCaptureLibs(); err != nil {
		return nil, HelloPayload{}, err
	}
	if err := loadRDDelegateClass(); err != nil {
		return nil, HelloPayload{}, err
	}
	if !HasScreenPermission() {
		return nil, HelloPayload{}, errors.New("remotedesktop: macOS Screen Recording permission is required (System Settings > Privacy & Security > Screen Recording)")
	}

	fps := cfg.FPS
	if fps <= 0 || fps > 60 {
		fps = 30
	}
	jpegQuality := cfg.JPEGQuality
	if jpegQuality < 20 || jpegQuality > 95 {
		jpegQuality = 72
	}
	cfg.FPS = fps
	cfg.JPEGQuality = jpegQuality

	defer rdEnterPool()()

	content, err := fetchShareableContent()
	if err != nil {
		return nil, HelloPayload{}, err
	}
	defer rdSend(content, "release")

	displaysObj := rdSend(content, "displays")
	count := rdMsgUint(displaysObj, rdSel("count"))
	if count == 0 {
		return nil, HelloPayload{}, errors.New("remotedesktop: no displays available")
	}
	dispList := make([]DisplayInfo, 0, count)
	for i := range count {
		d := rdSend(displaysObj, "objectAtIndex:", i)
		did := uint32(rdMsgUint(d, rdSel("displayID")))
		w := rdMsgInt(d, rdSel("width"))
		h := rdMsgInt(d, rdSel("height"))
		bounds := rdCGDisplayBounds(did)
		scale := 1.0
		if bounds.Size.Width > 0 && w > 0 {
			scale = float64(w) / bounds.Size.Width
			if scale < 1.0 {
				scale = 1.0
			}
		}
		dispList = append(dispList, DisplayInfo{
			Index:  int(i),
			ID:     did,
			Width:  w,
			Height: h,
			Scale:  scale,
		})
	}
	dispIdx := cfg.DisplayIndex
	if dispIdx < 0 || dispIdx >= len(dispList) {
		dispIdx = 0
	}
	chosenObj := rdSend(displaysObj, "objectAtIndex:", uint(dispIdx))
	chosen := dispList[dispIdx]

	// Determine capture dimensions (even numbers required for H.264).
	capW, capH := chosen.Width, chosen.Height
	maxW := cfg.MaxWidth
	if maxW <= 0 {
		maxW = 1920
	}
	if capW > maxW && capW > 0 {
		capH = int(float64(capH) * (float64(maxW) / float64(capW)))
		capW = maxW
	}
	capW = (capW / 2) * 2
	capH = (capH / 2) * 2
	if capW < 64 {
		capW = 640
	}
	if capH < 64 {
		capH = 360
	}

	emptyArr := rdSend(rdClass("NSArray"), "array")
	filter := rdSend(rdSend(rdClass("SCContentFilter"), "alloc"), "initWithDisplay:excludingWindows:", chosenObj, emptyArr)
	if filter == 0 {
		return nil, HelloPayload{}, errors.New("remotedesktop: failed to create SCContentFilter")
	}
	defer rdSend(filter, "release")

	scCfg := rdSend(rdSend(rdClass("SCStreamConfiguration"), "alloc"), "init")
	if scCfg == 0 {
		return nil, HelloPayload{}, errors.New("remotedesktop: failed to create SCStreamConfiguration")
	}
	defer rdSend(scCfg, "release")

	rdMsgSetUint(scCfg, rdSel("setWidth:"), uint(capW))
	rdMsgSetUint(scCfg, rdSel("setHeight:"), uint(capH))
	rdMsgSetCMTime(scCfg, rdSel("setMinimumFrameInterval:"), cmTime{Value: 1, Timescale: int32(fps), Flags: cmTimeValid})
	rdMsgSetU32(scCfg, rdSel("setPixelFormat:"), pixelFormatBGRA)
	rdMsgSetInt(scCfg, rdSel("setQueueDepth:"), 3)
	rdMsgSetBool(scCfg, rdSel("setShowsCursor:"), true)
	rdMsgSetBool(scCfg, rdSel("setScalesToFit:"), true)
	if rdMsgResponds(scCfg, rdSel("respondsToSelector:"), rdSel("setPreservesAspectRatio:")) {
		rdMsgSetBool(scCfg, rdSel("setPreservesAspectRatio:"), true)
	}

	codec := cfg.Codec
	if codec == "" {
		codec = "h264"
	}

	s := &Session{
		cfg:       cfg,
		codec:     codec,
		width:     capW,
		height:    capH,
		fps:       fps,
		display:   chosen,
		startTime: time.Now(),
	}
	s.forceKF.Store(true)

	if codec == "h264" {
		if err := s.initVideoToolbox(capW, capH, fps, cfg.Bitrate); err != nil {
			// Fall back seamlessly to JPEG if VideoToolbox fails.
			s.codec = "jpeg"
		}
	}

	s.queue = rdDispatchQueueCreate("sh.hyla.remotedesktop", 0)
	s.delegate = rdSend(rdSend(objc.ID(rdDelegateCls), "alloc"), "init")
	rdDelegates.Store(s.delegate, s)

	s.stream = rdSend(rdSend(rdClass("SCStream"), "alloc"), "initWithFilter:configuration:delegate:", filter, scCfg, s.delegate)
	if s.stream == 0 {
		s.Close()
		return nil, HelloPayload{}, errors.New("remotedesktop: failed to create SCStream")
	}

	var addErr objc.ID
	if !rdMsgAddStreamOutput(s.stream, rdSel("addStreamOutput:type:sampleHandlerQueue:error:"),
		s.delegate, scOutputTypeScreen, s.queue, unsafe.Pointer(&addErr)) {
		msg := rdDescribeNSError(addErr)
		s.Close()
		return nil, HelloPayload{}, fmt.Errorf("remotedesktop: addStreamOutput: %s", msg)
	}

	startCh := make(chan error, 1)
	startBlk := objc.NewBlock(func(_ objc.Block, capErr objc.ID) {
		if capErr != 0 {
			startCh <- errors.New(rdDescribeNSError(capErr))
			return
		}
		startCh <- nil
	})
	defer startBlk.Release()

	rdSend(s.stream, "startCaptureWithCompletionHandler:", startBlk)
	select {
	case err := <-startCh:
		if err != nil {
			s.Close()
			return nil, HelloPayload{}, fmt.Errorf("remotedesktop: startCapture: %w", err)
		}
	case <-time.After(10 * time.Second):
		s.Close()
		return nil, HelloPayload{}, errors.New("remotedesktop: timed out starting capture")
	}

	host, _ := os.Hostname()
	hello := HelloPayload{
		Hostname:      host,
		OS:            runtime.GOOS,
		Width:         capW,
		Height:        capH,
		Scale:         chosen.Scale,
		FPS:           fps,
		Codec:         s.codec,
		DisplayIndex:  dispIdx,
		Displays:      dispList,
		HasScreenPerm: true,
		HasInputPerm:  HasInputPermission(),
	}
	return s, hello, nil
}

func (s *Session) initVideoToolbox(width, height, fps, bitrate int) error {
	if bitrate <= 0 {
		bitrate = 4_000_000
		if width >= 1600 {
			bitrate = 6_000_000
		}
	}
	refID := rdVTNextID.Add(1)
	rdVTSessions.Store(refID, s)
	var vt uintptr
	st := rdVTCreateSession(0, int32(width), int32(height), codecTypeH264, 0, 0, 0, vtOutputCallbackPtr(), refID, &vt)
	if st != 0 || vt == 0 {
		rdVTSessions.Delete(refID)
		return fmt.Errorf("VTCompressionSessionCreate status %d", st)
	}
	s.vtSession = vt
	s.vtRefID = refID

	setBoolProp := func(name string, v bool) {
		key := rdSyms[name]
		if key == 0 {
			return
		}
		val := rdSyms["kCFBooleanFalse"]
		if v {
			val = rdSyms["kCFBooleanTrue"]
		}
		if val != 0 {
			_ = rdVTSetProperty(vt, key, val)
		}
	}
	setIntProp := func(name string, v int32) {
		key := rdSyms[name]
		if key == 0 {
			return
		}
		num := rdCFNumberCreate(0, cfNumberSInt32Type, unsafe.Pointer(&v))
		if num != 0 {
			_ = rdVTSetProperty(vt, key, num)
			rdCFRelease(num)
		}
	}

	setBoolProp("kVTCompressionPropertyKey_RealTime", true)
	setBoolProp("kVTCompressionPropertyKey_AllowFrameReordering", false)
	setIntProp("kVTCompressionPropertyKey_AverageBitRate", int32(bitrate))
	setIntProp("kVTCompressionPropertyKey_MaxKeyFrameInterval", int32(fps*2))
	setIntProp("kVTCompressionPropertyKey_ExpectedFrameRate", int32(fps))
	if k, v := rdSyms["kVTCompressionPropertyKey_ProfileLevel"], rdSyms["kVTProfileLevel_H264_Main_AutoLevel"]; k != 0 && v != 0 {
		_ = rdVTSetProperty(vt, k, v)
	}
	_ = rdVTPrepare(vt)
	return nil
}

// RequestKeyFrame asks the encoder to emit an IDR keyframe on the next captured frame.
func (s *Session) RequestKeyFrame() {
	if s != nil {
		s.forceKF.Store(true)
	}
}

func (s *Session) handleSample(sb uintptr, outputType int64) {
	if outputType != scOutputTypeScreen || sb == 0 || !rdCMSampleBufferIsValid(sb) || !rdCMSampleBufferDataIsReady(sb) {
		return
	}
	defer rdEnterPool()()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	pb := rdCMSampleBufferGetImageBuf(sb)
	if pb == 0 {
		s.mu.Unlock()
		return
	}
	if status, ok := rdSampleStatus(sb); ok && status != scFrameStatusComplete {
		s.mu.Unlock()
		return
	}

	if s.codec == "h264" && s.vtSession != 0 {
		vt := s.vtSession
		pts := rdCMSampleBufferGetPTS(sb)
		if pts.Flags&cmTimeValid == 0 {
			pts = cmTime{Value: time.Since(s.startTime).Microseconds(), Timescale: 1_000_000, Flags: cmTimeValid}
		}
		var frameProps uintptr
		if s.forceKF.Swap(false) {
			if k, v := rdSyms["kVTEncodeFrameOptionKey_ForceKeyFrame"], rdSyms["kCFBooleanTrue"]; k != 0 && v != 0 {
				d := rdNSDict(objc.ID(k), objc.ID(v))
				frameProps = uintptr(d)
			}
		}
		var infoFlags uint32
		_ = rdVTEncodeFrame(vt, pb, pts, cmTime{Value: 1, Timescale: int32(s.fps), Flags: cmTimeValid}, frameProps, 0, &infoFlags)
		s.mu.Unlock()
		return
	}

	// JPEG fallback path.
	data := s.encodeJPEGFromPixelBuffer(pb)
	cb := s.cfg.OnFrame
	ptsUs := uint64(time.Since(s.startTime).Microseconds())
	s.mu.Unlock()

	if len(data) > 0 && cb != nil {
		cb(FrameVideoJPEG, ptsUs, data)
	}
}

func (s *Session) handleEncodedH264(sb uintptr) {
	isKey := isH264Keyframe(sb)
	pts := rdCMSampleBufferGetPTS(sb)
	var ptsUs uint64
	if pts.Timescale > 0 && pts.Value >= 0 {
		ptsUs = uint64((pts.Value * 1_000_000) / int64(pts.Timescale))
	} else {
		ptsUs = uint64(time.Since(s.startTime).Microseconds())
	}

	var spsPPS []byte
	if isKey || !s.sentCfg.Load() {
		if fmtDesc := rdCMSampleBufferGetFmtDesc(sb); fmtDesc != 0 {
			spsPPS = extractH264AnnexBParamSets(fmtDesc)
		}
	}

	bb := rdCMSampleBufferGetDataBuf(sb)
	if bb == 0 {
		return
	}
	var lenAtOff, totalLen uint
	var dataPtr uintptr
	if rdCMBlockBufferGetDataPtr(bb, 0, &lenAtOff, &totalLen, &dataPtr) != 0 || dataPtr == 0 || totalLen == 0 {
		return
	}
	raw := unsafe.Slice((*byte)(rdCPtr(dataPtr)), totalLen)
	annexB := avccToAnnexB(raw, spsPPS)
	if len(annexB) == 0 {
		return
	}

	if len(spsPPS) > 0 && s.cfg.OnConfig != nil && (isKey || !s.sentCfg.Swap(true)) {
		s.sentCfg.Store(true)
		s.cfg.OnConfig(spsPPS)
	}
	if s.cfg.OnFrame != nil {
		typ := FrameVideoDelta
		if isKey {
			typ = FrameVideoKeyframe
		}
		s.cfg.OnFrame(typ, ptsUs, annexB)
	}
}

func isH264Keyframe(sb uintptr) bool {
	arr := rdCMSampleBufferAttachments(sb, false)
	if arr == 0 || rdCFArrayGetCount(arr) == 0 {
		return true
	}
	dict := rdCFArrayGetValueAtIndex(arr, 0)
	if dict == 0 {
		return true
	}
	notSyncKey := rdSyms["kCMSampleAttachmentKey_NotSync"]
	if notSyncKey == 0 {
		return true
	}
	val := rdCFDictionaryGetValue(dict, notSyncKey)
	if val == 0 {
		return true
	}
	return !rdCFBooleanGetValue(val)
}

func extractH264AnnexBParamSets(fmtDesc uintptr) []byte {
	var count uint
	var nalLen int32
	if rdCMVideoFmtGetH264ParamSet(fmtDesc, 0, nil, nil, &count, &nalLen) != 0 || count == 0 {
		return nil
	}
	var out []byte
	for i := range count {
		var ptr uintptr
		var sz uint
		if rdCMVideoFmtGetH264ParamSet(fmtDesc, i, &ptr, &sz, nil, nil) != 0 || ptr == 0 || sz == 0 {
			continue
		}
		out = append(out, 0, 0, 0, 1)
		out = append(out, unsafe.Slice((*byte)(rdCPtr(ptr)), sz)...)
	}
	return out
}

func avccToAnnexB(avcc, prefix []byte) []byte {
	out := make([]byte, 0, len(prefix)+len(avcc)+16)
	if len(prefix) > 0 {
		out = append(out, prefix...)
	}
	i := 0
	for i+4 <= len(avcc) {
		n := int(binary.BigEndian.Uint32(avcc[i : i+4]))
		i += 4
		if n <= 0 || i+n > len(avcc) {
			break
		}
		out = append(out, 0, 0, 0, 1)
		out = append(out, avcc[i:i+n]...)
		i += n
	}
	return out
}

func (s *Session) encodeJPEGFromPixelBuffer(pb uintptr) []byte {
	if rdCVPixelBufferLock(pb, cvLockReadOnly) != 0 {
		return nil
	}
	defer rdCVPixelBufferUnlock(pb, cvLockReadOnly)

	base := rdCVPixelBufferGetBaseAddr(pb)
	if base == 0 {
		return nil
	}
	w := int(rdCVPixelBufferGetWidth(pb))
	h := int(rdCVPixelBufferGetHeight(pb))
	bpr := int(rdCVPixelBufferGetBPR(pb))
	if w <= 0 || h <= 0 || bpr < w*4 {
		return nil
	}

	src := unsafe.Slice((*byte)(rdCPtr(base)), bpr*h)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sRow := src[y*bpr : y*bpr+w*4]
		dRow := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w*4; x += 4 {
			dRow[x] = sRow[x+2]   // R
			dRow[x+1] = sRow[x+1] // G
			dRow[x+2] = sRow[x]   // B
			dRow[x+3] = 255       // A
		}
	}
	s.jpegBuf.Reset()
	if err := jpeg.Encode(&s.jpegBuf, img, &jpeg.Options{Quality: s.cfg.JPEGQuality}); err != nil {
		return nil
	}
	out := make([]byte, s.jpegBuf.Len())
	copy(out, s.jpegBuf.Bytes())
	return out
}

func rdSampleStatus(sb uintptr) (int, bool) {
	arr := rdCMSampleBufferAttachments(sb, false)
	if arr == 0 || rdCFArrayGetCount(arr) == 0 {
		return 0, false
	}
	dict := rdCFArrayGetValueAtIndex(arr, 0)
	if dict == 0 {
		return 0, false
	}
	val := rdCFDictionaryGetValue(dict, rdSyms["SCStreamFrameInfoStatus"])
	if val == 0 {
		return 0, false
	}
	return rdMsgInt(objc.ID(val), rdSel("integerValue")), true
}

func rdNSDict(kv ...objc.ID) objc.ID {
	n := len(kv) / 2
	keys, values := make([]objc.ID, n), make([]objc.ID, n)
	for i := range n {
		keys[i], values[i] = kv[2*i], kv[2*i+1]
	}
	return rdSend(rdClass("NSDictionary"), "dictionaryWithObjects:forKeys:count:",
		unsafe.Pointer(&values[0]), unsafe.Pointer(&keys[0]), uint(n))
}

func (s *Session) handleStopped(nserr objc.ID) {
	var err error
	if nserr != 0 {
		err = errors.New(rdDescribeNSError(nserr))
	}
	s.mu.Lock()
	closed := s.closed
	onErr := s.cfg.OnError
	s.mu.Unlock()
	if !closed && err != nil && onErr != nil {
		onErr(err)
	}
}

// Close stops screen capture and frees VideoToolbox and ScreenCaptureKit resources.
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		defer rdEnterPool()()

		s.mu.Lock()
		s.closed = true
		stream := s.stream
		delegate := s.delegate
		vt := s.vtSession
		refID := s.vtRefID
		queue := s.queue
		s.stream = 0
		s.delegate = 0
		s.vtSession = 0
		s.queue = 0
		s.mu.Unlock()

		if stream != 0 {
			stopCh := make(chan struct{})
			blk := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
				close(stopCh)
			})
			rdSend(stream, "stopCaptureWithCompletionHandler:", blk)
			select {
			case <-stopCh:
			case <-time.After(3 * time.Second):
			}
			blk.Release()
			if delegate != 0 {
				var rmErr objc.ID
				_ = rdMsgRemoveStreamOutput(stream, rdSel("removeStreamOutput:type:error:"), delegate, scOutputTypeScreen, unsafe.Pointer(&rmErr))
			}
			rdSend(stream, "release")
		}
		if delegate != 0 {
			rdDelegates.Delete(delegate)
			rdSend(delegate, "release")
		}
		if vt != 0 {
			rdVTSessions.Delete(refID)
			rdVTInvalidate(vt)
			rdCFRelease(vt)
		}
		if queue != 0 {
			rdDispatchRelease(queue)
		}
	})
}
