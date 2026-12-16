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
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"hyla/internal/sck"
)

const (
	codecTypeH264      uint32 = 0x61766331 // 'avc1'
	cvLockReadOnly     uint64 = 1
	cfNumberSInt32Type int64  = 3
)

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

	rdCFBooleanGetValue         func(b uintptr) bool
	rdCFNumberCreate            func(alloc uintptr, typ int64, valPtr unsafe.Pointer) uintptr
	rdCGDisplayBounds           func(displayID uint32) sck.CGRect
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
	rdVTEncodeFrame    func(session, imageBuf uintptr, pts, dur sck.CMTime, frameProps, srcRefCon uintptr, infoFlagsOut *uint32) int32
	rdVTCompleteFrames func(session uintptr, untilPTS sck.CMTime) int32
	rdVTInvalidate     func(session uintptr)

	rdSyms       = map[string]uintptr{}
	rdDelegates  sync.Map // objc.ID -> *Session
	rdVTSessions sync.Map // uintptr(id) -> *Session
	rdVTNextID   atomic.Uintptr
	rdVTCBOnce   sync.Once
	rdVTCBPtr    uintptr
)

func loadCaptureLibs() error {
	rdLibOnce.Do(func() {
		if err := sck.Load(); err != nil {
			rdLibErr = fmt.Errorf("remotedesktop: %w", err)
			return
		}
		defer func() {
			if v := recover(); v != nil {
				rdLibErr = fmt.Errorf("remotedesktop: macOS framework init failed: %v", v)
			}
		}()
		mustOpen := func(path string) uintptr {
			h, err := sck.OpenLib(path)
			if err != nil {
				panic(err)
			}
			return h
		}
		cf := sck.LibCF()
		cg := sck.LibCG()
		cm := sck.LibCM()
		cv := mustOpen("/System/Library/Frameworks/CoreVideo.framework/CoreVideo")
		vt := mustOpen("/System/Library/Frameworks/VideoToolbox.framework/VideoToolbox")

		purego.RegisterLibFunc(&rdCFBooleanGetValue, cf, "CFBooleanGetValue")
		purego.RegisterLibFunc(&rdCFNumberCreate, cf, "CFNumberCreate")
		purego.RegisterLibFunc(&rdCGDisplayBounds, cg, "CGDisplayBounds")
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
			cf: {"kCFBooleanTrue", "kCFBooleanFalse"},
			cm: {"kCMSampleAttachmentKey_NotSync"},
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
				if p, err := sck.LoadSymbolPtr(lib, name); err == nil {
					rdSyms[name] = p
				}
			}
		}
	})
	return rdLibErr
}

func loadRDDelegateClass() error {
	rdDelegateOnce.Do(func() {
		cls, err := sck.RegisterDelegateClass(
			"HylaRDStreamOutput",
			func(self objc.ID, sb uintptr, outputType int64) {
				if v, ok := rdDelegates.Load(self); ok {
					v.(*Session).handleSample(sb, outputType)
				}
			},
			func(self objc.ID, nserr objc.ID) {
				if v, ok := rdDelegates.Load(self); ok {
					v.(*Session).handleStopped(nserr)
				}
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

// HasScreenPermission reports whether macOS Screen Recording permission is granted.
func HasScreenPermission() bool {
	return loadCaptureLibs() == nil && sck.HasScreenPermission()
}

// ListDisplays returns available macOS displays via ScreenCaptureKit.
func ListDisplays() ([]DisplayInfo, error) {
	if err := loadCaptureLibs(); err != nil {
		return nil, err
	}
	if !HasScreenPermission() {
		return nil, errors.New("remotedesktop: macOS Screen Recording permission is required")
	}
	defer sck.EnterAutoreleasePool()()

	content, err := sck.FetchShareableContent(false, true, 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("remotedesktop: %w", err)
	}
	defer sck.Send(content, "release")

	return readDisplays(sck.Send(content, "displays")), nil
}

func readDisplays(displaysObj objc.ID) []DisplayInfo {
	count := sck.MsgUint(displaysObj, sck.Sel("count"))
	out := make([]DisplayInfo, 0, count)
	for i := range count {
		d := sck.Send(displaysObj, "objectAtIndex:", i)
		did := uint32(sck.MsgUint(d, sck.Sel("displayID")))
		w := sck.MsgInt(d, sck.Sel("width"))
		h := sck.MsgInt(d, sck.Sel("height"))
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
	return out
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

	defer sck.EnterAutoreleasePool()()

	content, err := sck.FetchShareableContent(false, true, 10*time.Second)
	if err != nil {
		return nil, HelloPayload{}, fmt.Errorf("remotedesktop: %w", err)
	}
	defer sck.Send(content, "release")

	displaysObj := sck.Send(content, "displays")
	dispList := readDisplays(displaysObj)
	if len(dispList) == 0 {
		return nil, HelloPayload{}, errors.New("remotedesktop: no displays available")
	}
	dispIdx := cfg.DisplayIndex
	if dispIdx < 0 || dispIdx >= len(dispList) {
		dispIdx = 0
	}
	chosenObj := sck.Send(displaysObj, "objectAtIndex:", uint(dispIdx))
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

	emptyArr := sck.Send(sck.Class("NSArray"), "array")
	filter := sck.Send(sck.Send(sck.Class("SCContentFilter"), "alloc"), "initWithDisplay:excludingWindows:", chosenObj, emptyArr)
	if filter == 0 {
		return nil, HelloPayload{}, errors.New("remotedesktop: failed to create SCContentFilter")
	}
	defer sck.Send(filter, "release")

	scCfg := sck.Send(sck.Send(sck.Class("SCStreamConfiguration"), "alloc"), "init")
	if scCfg == 0 {
		return nil, HelloPayload{}, errors.New("remotedesktop: failed to create SCStreamConfiguration")
	}
	defer sck.Send(scCfg, "release")

	sck.MsgSetUint(scCfg, sck.Sel("setWidth:"), uint(capW))
	sck.MsgSetUint(scCfg, sck.Sel("setHeight:"), uint(capH))
	sck.MsgSetCMTime(scCfg, sck.Sel("setMinimumFrameInterval:"), sck.CMTime{Value: 1, Timescale: int32(fps), Flags: sck.CMTimeValid})
	sck.MsgSetU32(scCfg, sck.Sel("setPixelFormat:"), sck.PixelFormatBGRA)
	sck.MsgSetInt(scCfg, sck.Sel("setQueueDepth:"), 3)
	sck.MsgSetBool(scCfg, sck.Sel("setShowsCursor:"), true)
	sck.MsgSetBool(scCfg, sck.Sel("setScalesToFit:"), true)
	if sck.MsgResponds(scCfg, sck.Sel("respondsToSelector:"), sck.Sel("setPreservesAspectRatio:")) {
		sck.MsgSetBool(scCfg, sck.Sel("setPreservesAspectRatio:"), true)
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

	s.queue = sck.DispatchQueueCreate("sh.hyla.remotedesktop", 0)
	s.delegate = sck.Send(sck.Send(objc.ID(rdDelegateCls), "alloc"), "init")
	rdDelegates.Store(s.delegate, s)

	s.stream = sck.Send(sck.Send(sck.Class("SCStream"), "alloc"), "initWithFilter:configuration:delegate:", filter, scCfg, s.delegate)
	if s.stream == 0 {
		s.Close()
		return nil, HelloPayload{}, errors.New("remotedesktop: failed to create SCStream")
	}

	var addErr objc.ID
	if !sck.MsgAddStreamOutput(s.stream, sck.Sel("addStreamOutput:type:sampleHandlerQueue:error:"),
		s.delegate, sck.OutputTypeScreen, s.queue, unsafe.Pointer(&addErr)) {
		msg := sck.DescribeNSError(addErr)
		s.Close()
		return nil, HelloPayload{}, fmt.Errorf("remotedesktop: addStreamOutput: %s", msg)
	}

	if err := sck.StartStream(s.stream, 10*time.Second); err != nil {
		s.Close()
		return nil, HelloPayload{}, fmt.Errorf("remotedesktop: startCapture: %w", err)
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
			sck.CFRelease(num)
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
	if outputType != sck.OutputTypeScreen || sb == 0 || !sck.SampleBufferIsValid(sb) || !sck.SampleBufferDataIsReady(sb) {
		return
	}
	defer sck.EnterAutoreleasePool()()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	pb := sck.SampleBufferGetImageBuf(sb)
	if pb == 0 {
		s.mu.Unlock()
		return
	}
	if status, ok := sck.SampleFrameStatus(sb); ok && status != sck.FrameStatusComplete {
		s.mu.Unlock()
		return
	}

	if s.codec == "h264" && s.vtSession != 0 {
		vt := s.vtSession
		pts := sck.SampleBufferGetPTS(sb)
		if pts.Flags&sck.CMTimeValid == 0 {
			pts = sck.CMTime{Value: time.Since(s.startTime).Microseconds(), Timescale: 1_000_000, Flags: sck.CMTimeValid}
		}
		var frameProps uintptr
		if s.forceKF.Swap(false) {
			if k, v := rdSyms["kVTEncodeFrameOptionKey_ForceKeyFrame"], rdSyms["kCFBooleanTrue"]; k != 0 && v != 0 {
				d := sck.NSDict(objc.ID(k), objc.ID(v))
				frameProps = uintptr(d)
			}
		}
		var infoFlags uint32
		_ = rdVTEncodeFrame(vt, pb, pts, sck.CMTime{Value: 1, Timescale: int32(s.fps), Flags: sck.CMTimeValid}, frameProps, 0, &infoFlags)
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
	pts := sck.SampleBufferGetPTS(sb)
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
	raw := unsafe.Slice((*byte)(sck.CPtr(dataPtr)), totalLen)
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
	arr := sck.SampleBufferAttachments(sb, false)
	if arr == 0 || sck.CFArrayGetCount(arr) == 0 {
		return true
	}
	dict := sck.CFArrayGetValueAtIndex(arr, 0)
	if dict == 0 {
		return true
	}
	notSyncKey := rdSyms["kCMSampleAttachmentKey_NotSync"]
	if notSyncKey == 0 {
		return true
	}
	val := sck.CFDictionaryGetValue(dict, notSyncKey)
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
		out = append(out, unsafe.Slice((*byte)(sck.CPtr(ptr)), sz)...)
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

	src := unsafe.Slice((*byte)(sck.CPtr(base)), bpr*h)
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

func (s *Session) handleStopped(nserr objc.ID) {
	var err error
	if nserr != 0 {
		err = errors.New(sck.DescribeNSError(nserr))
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
		defer sck.EnterAutoreleasePool()()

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
			sck.StopStream(stream, 3*time.Second)
			if delegate != 0 {
				var rmErr objc.ID
				_ = sck.MsgRemoveStreamOutput(stream, sck.Sel("removeStreamOutput:type:error:"), delegate, sck.OutputTypeScreen, unsafe.Pointer(&rmErr))
			}
			sck.Send(stream, "release")
		}
		if delegate != 0 {
			rdDelegates.Delete(delegate)
			sck.Send(delegate, "release")
		}
		if vt != 0 {
			rdVTSessions.Delete(refID)
			rdVTInvalidate(vt)
			sck.CFRelease(vt)
		}
		if queue != 0 {
			sck.DispatchRelease(queue)
		}
	})
}
