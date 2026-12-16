//go:build darwin && !ios

package sck

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	loadOnce sync.Once
	loadErr  error

	objcLib      uintptr
	sysLib       uintptr
	cfLib        uintptr
	cgLib        uintptr
	cmLib        uintptr
	sckLib       uintptr
	msgSendPtr   uintptr
	msgSendStret uintptr

	MsgBool               func(obj objc.ID, s objc.SEL) bool
	MsgSetBool            func(obj objc.ID, s objc.SEL, v bool)
	MsgInt                func(obj objc.ID, s objc.SEL) int
	MsgSetInt             func(obj objc.ID, s objc.SEL, v int)
	MsgUint               func(obj objc.ID, s objc.SEL) uint
	MsgSetUint            func(obj objc.ID, s objc.SEL, v uint)
	MsgSetU32             func(obj objc.ID, s objc.SEL, v uint32)
	MsgFloat64            func(obj objc.ID, s objc.SEL) float64
	MsgRect               func(obj objc.ID, s objc.SEL) CGRect
	MsgSetCMTime          func(obj objc.ID, s objc.SEL, t CMTime)
	MsgResponds           func(obj objc.ID, s objc.SEL, target objc.SEL) bool
	MsgGetShareable       func(cls objc.ID, s objc.SEL, exclDesktop, onScreenOnly bool, block objc.Block)
	MsgAddStreamOutput    func(obj objc.ID, s objc.SEL, output objc.ID, typ int64, queue uintptr, errOut unsafe.Pointer) bool
	MsgRemoveStreamOutput func(obj objc.ID, s objc.SEL, output objc.ID, typ int64, errOut unsafe.Pointer) bool

	poolPush                  func() uintptr
	poolPop                   func(pool uintptr)
	DispatchQueueCreate       func(label string, attr uintptr) uintptr
	DispatchRelease           func(obj uintptr)
	CFRelease                 func(obj uintptr)
	CFRetain                  func(obj uintptr) uintptr
	CFArrayGetCount           func(arr uintptr) int
	CFArrayGetValueAtIndex    func(arr uintptr, idx int) uintptr
	CFDictionaryGetValue      func(dict, key uintptr) uintptr
	PreflightScreenCapture    func() bool
	RequestScreenCapture      func() bool
	SampleBufferIsValid       func(sb uintptr) bool
	SampleBufferDataIsReady   func(sb uintptr) bool
	SampleBufferGetPTS        func(sb uintptr) CMTime
	SampleBufferAttachments   func(sb uintptr, createIfNecessary bool) uintptr
	SampleBufferGetImageBuf   func(sb uintptr) uintptr
	CMTimeCompare             func(t1, t2 CMTime) int32

	scFrameInfoStatusSym uintptr
	selCache             sync.Map
)

// Load initializes the shared macOS ScreenCaptureKit, CoreMedia, CoreGraphics,
// CoreFoundation, and Objective-C bindings once.
func Load() error {
	loadOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				loadErr = fmt.Errorf("ScreenCaptureKit init failed: %v", v)
			}
		}()
		mustOpen := func(path string) uintptr {
			h, err := OpenLib(path)
			if err != nil {
				panic(err)
			}
			return h
		}
		objcLib = mustOpen("/usr/lib/libobjc.A.dylib")
		sysLib = mustOpen("/usr/lib/libSystem.B.dylib")
		mustOpen("/System/Library/Frameworks/Foundation.framework/Foundation")
		cfLib = mustOpen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cgLib = mustOpen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
		cmLib = mustOpen("/System/Library/Frameworks/CoreMedia.framework/CoreMedia")
		sckLib = mustOpen("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit")

		var err error
		msgSendPtr, err = purego.Dlsym(objcLib, "objc_msgSend")
		if err != nil {
			panic(err)
		}
		msgSendStret = msgSendPtr
		if runtime.GOARCH == "amd64" {
			msgSendStret, err = purego.Dlsym(objcLib, "objc_msgSend_stret")
			if err != nil {
				panic(err)
			}
		}

		purego.RegisterFunc(&MsgBool, msgSendPtr)
		purego.RegisterFunc(&MsgSetBool, msgSendPtr)
		purego.RegisterFunc(&MsgInt, msgSendPtr)
		purego.RegisterFunc(&MsgSetInt, msgSendPtr)
		purego.RegisterFunc(&MsgUint, msgSendPtr)
		purego.RegisterFunc(&MsgSetUint, msgSendPtr)
		purego.RegisterFunc(&MsgSetU32, msgSendPtr)
		purego.RegisterFunc(&MsgFloat64, msgSendPtr)
		purego.RegisterFunc(&MsgRect, msgSendStret)
		purego.RegisterFunc(&MsgSetCMTime, msgSendPtr)
		purego.RegisterFunc(&MsgResponds, msgSendPtr)
		purego.RegisterFunc(&MsgGetShareable, msgSendPtr)
		purego.RegisterFunc(&MsgAddStreamOutput, msgSendPtr)
		purego.RegisterFunc(&MsgRemoveStreamOutput, msgSendPtr)

		purego.RegisterLibFunc(&poolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&poolPop, objcLib, "objc_autoreleasePoolPop")
		purego.RegisterLibFunc(&DispatchQueueCreate, sysLib, "dispatch_queue_create")
		purego.RegisterLibFunc(&DispatchRelease, sysLib, "dispatch_release")
		purego.RegisterLibFunc(&CFRelease, cfLib, "CFRelease")
		purego.RegisterLibFunc(&CFRetain, cfLib, "CFRetain")
		purego.RegisterLibFunc(&CFArrayGetCount, cfLib, "CFArrayGetCount")
		purego.RegisterLibFunc(&CFArrayGetValueAtIndex, cfLib, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&CFDictionaryGetValue, cfLib, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&PreflightScreenCapture, cgLib, "CGPreflightScreenCaptureAccess")
		purego.RegisterLibFunc(&RequestScreenCapture, cgLib, "CGRequestScreenCaptureAccess")
		purego.RegisterLibFunc(&SampleBufferIsValid, cmLib, "CMSampleBufferIsValid")
		purego.RegisterLibFunc(&SampleBufferDataIsReady, cmLib, "CMSampleBufferDataIsReady")
		purego.RegisterLibFunc(&SampleBufferGetPTS, cmLib, "CMSampleBufferGetPresentationTimeStamp")
		purego.RegisterLibFunc(&SampleBufferAttachments, cmLib, "CMSampleBufferGetSampleAttachmentsArray")
		purego.RegisterLibFunc(&SampleBufferGetImageBuf, cmLib, "CMSampleBufferGetImageBuffer")
		purego.RegisterLibFunc(&CMTimeCompare, cmLib, "CMTimeCompare")

		p, err := LoadSymbolPtr(sckLib, "SCStreamFrameInfoStatus")
		if err != nil {
			panic(err)
		}
		scFrameInfoStatusSym = p

		for _, cls := range []string{"SCShareableContent", "SCContentFilter", "SCStreamConfiguration", "SCStream"} {
			if Class(cls) == 0 {
				panic("missing class " + cls)
			}
		}
	})
	return loadErr
}

// OpenLib loads a macOS framework or dynamic library globally.
func OpenLib(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
}

// LoadSymbolPtr resolves a pointer-valued exported symbol (such as an NSString
// or CFString constant) from a loaded framework handle.
func LoadSymbolPtr(lib uintptr, name string) (uintptr, error) {
	p, err := purego.Dlsym(lib, name)
	if err != nil || p == 0 {
		return 0, fmt.Errorf("missing symbol %s", name)
	}
	return *(*uintptr)(CPtr(p)), nil
}

// MsgSend returns the resolved objc_msgSend symbol address.
func MsgSend() uintptr { return msgSendPtr }

// LibCF returns the loaded CoreFoundation framework handle.
func LibCF() uintptr { return cfLib }

// LibCG returns the loaded CoreGraphics framework handle.
func LibCG() uintptr { return cgLib }

// LibCM returns the loaded CoreMedia framework handle.
func LibCM() uintptr { return cmLib }

// LibSCK returns the loaded ScreenCaptureKit framework handle.
func LibSCK() uintptr { return sckLib }

// Sel returns a cached Objective-C selector for name.
func Sel(name string) objc.SEL {
	if s, ok := selCache.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selCache.Store(name, s)
	return s
}

// Send dispatches an Objective-C message on obj.
func Send(obj objc.ID, name string, args ...any) objc.ID { return obj.Send(Sel(name), args...) }

// Class looks up an Objective-C class by name.
func Class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// CPtr converts a raw C address into an unsafe.Pointer.
func CPtr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

// NSString allocates an autoreleased NSString from s.
func NSString(s string) objc.ID { return Send(Class("NSString"), "stringWithUTF8String:", s) }

// NSInt allocates an autoreleased NSNumber holding n.
func NSInt(n int64) objc.ID { return Send(Class("NSNumber"), "numberWithLongLong:", n) }

// NSDict creates an autoreleased NSDictionary from alternating key, value IDs.
func NSDict(kv ...objc.ID) objc.ID {
	n := len(kv) / 2
	if n == 0 {
		return Send(Class("NSDictionary"), "dictionary")
	}
	keys, values := make([]objc.ID, n), make([]objc.ID, n)
	for i := range n {
		keys[i], values[i] = kv[2*i], kv[2*i+1]
	}
	return Send(Class("NSDictionary"), "dictionaryWithObjects:forKeys:count:",
		unsafe.Pointer(&values[0]), unsafe.Pointer(&keys[0]), uint(n))
}

// MsgBoolWithArg invokes a one-argument boolean-returning Objective-C method.
func MsgBoolWithArg(obj objc.ID, s objc.SEL, arg objc.ID) bool {
	return byte(obj.Send(s, arg)) != 0
}

// EnterAutoreleasePool locks the goroutine to its OS thread and pushes an
// Objective-C autorelease pool. Defer the returned closure so poolPop runs on
// the same OS thread before UnlockOSThread.
func EnterAutoreleasePool() func() {
	runtime.LockOSThread()
	pool := poolPush()
	return func() {
		defer runtime.UnlockOSThread()
		poolPop(pool)
	}
}

// GoString copies a null-terminated NSString into a Go string.
func GoString(str objc.ID) string {
	if str == 0 {
		return ""
	}
	p := uintptr(Send(str, "UTF8String"))
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(CPtr(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(CPtr(p)), n))
}

// DescribeNSError formats an NSError's description and optional failure reason.
func DescribeNSError(nserr objc.ID) string {
	if nserr == 0 {
		return "unknown error"
	}
	msg := GoString(Send(nserr, "localizedDescription"))
	if reason := GoString(Send(nserr, "localizedFailureReason")); reason != "" {
		msg += ": " + reason
	}
	return msg
}

// HasScreenPermission reports whether macOS Screen Recording permission is granted.
func HasScreenPermission() bool {
	if Load() != nil || PreflightScreenCapture == nil {
		return false
	}
	return PreflightScreenCapture()
}

// RequestPermission prompts for macOS Screen Recording permission when needed.
func RequestPermission() bool {
	if Load() != nil || RequestScreenCapture == nil {
		return false
	}
	return RequestScreenCapture()
}

// SampleFrameStatus reads SCStreamFrameInfoStatus from a CMSampleBuffer's attachments.
func SampleFrameStatus(sb uintptr) (int, bool) {
	if scFrameInfoStatusSym == 0 {
		return 0, false
	}
	arr := SampleBufferAttachments(sb, false)
	if arr == 0 || CFArrayGetCount(arr) == 0 {
		return 0, false
	}
	dict := CFArrayGetValueAtIndex(arr, 0)
	if dict == 0 {
		return 0, false
	}
	val := CFDictionaryGetValue(dict, scFrameInfoStatusSym)
	if val == 0 {
		return 0, false
	}
	return MsgInt(objc.ID(val), Sel("integerValue")), true
}

// RegisterDelegateClass registers an NSObject subclass implementing SCStreamOutput
// and SCStreamDelegate callbacks.
func RegisterDelegateClass(
	name string,
	onSample func(self objc.ID, sb uintptr, outputType int64),
	onStop func(self objc.ID, nserr objc.ID),
) (objc.Class, error) {
	var protos []*objc.Protocol
	for _, pname := range []string{"SCStreamOutput", "SCStreamDelegate"} {
		if p := objc.GetProtocol(pname); p != nil {
			protos = append(protos, p)
		}
	}
	return objc.RegisterClass(
		name,
		objc.GetClass("NSObject"),
		protos,
		nil,
		[]objc.MethodDef{
			{
				Cmd: Sel("stream:didOutputSampleBuffer:ofType:"),
				Fn: func(self objc.ID, _cmd objc.SEL, stream objc.ID, sb uintptr, outputType int64) {
					onSample(self, sb, outputType)
				},
			},
			{
				Cmd: Sel("stream:didStopWithError:"),
				Fn: func(self objc.ID, _cmd objc.SEL, stream objc.ID, nserr objc.ID) {
					onStop(self, nserr)
				},
			},
		},
	)
}

// FetchShareableContent queries SCShareableContent asynchronously and returns a
// retained SCShareableContent object that the caller must release.
func FetchShareableContent(exclDesktop, onScreenOnly bool, timeout time.Duration) (objc.ID, error) {
	type res struct {
		content objc.ID
		nserr   objc.ID
	}
	ch := make(chan res, 1)
	blk := objc.NewBlock(func(_ objc.Block, content, nserr objc.ID) {
		if content != 0 {
			Send(content, "retain")
		}
		if nserr != 0 {
			Send(nserr, "retain")
		}
		ch <- res{content: content, nserr: nserr}
	})
	defer blk.Release()

	MsgGetShareable(Class("SCShareableContent"),
		Sel("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"),
		exclDesktop, onScreenOnly, blk)

	var r res
	select {
	case r = <-ch:
	case <-time.After(timeout):
		return 0, errors.New("timed out querying SCShareableContent")
	}
	if r.nserr != 0 {
		defer Send(r.nserr, "release")
		if r.content != 0 {
			Send(r.content, "release")
		}
		return 0, fmt.Errorf("SCShareableContent: %s", DescribeNSError(r.nserr))
	}
	if r.content == 0 {
		return 0, errors.New("empty SCShareableContent")
	}
	return r.content, nil
}

// StartStream calls startCaptureWithCompletionHandler: on an SCStream and waits up to timeout.
func StartStream(stream objc.ID, timeout time.Duration) error {
	startCh := make(chan error, 1)
	blk := objc.NewBlock(func(_ objc.Block, capErr objc.ID) {
		if capErr != 0 {
			startCh <- errors.New(DescribeNSError(capErr))
			return
		}
		startCh <- nil
	})
	defer blk.Release()

	Send(stream, "startCaptureWithCompletionHandler:", blk)
	select {
	case err := <-startCh:
		return err
	case <-time.After(timeout):
		return errors.New("timed out starting capture")
	}
}

// StopStream calls stopCaptureWithCompletionHandler: on an SCStream and waits up to timeout.
func StopStream(stream objc.ID, timeout time.Duration) {
	stopCh := make(chan struct{})
	blk := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
		close(stopCh)
	})
	defer blk.Release()

	Send(stream, "stopCaptureWithCompletionHandler:", blk)
	select {
	case <-stopCh:
	case <-time.After(timeout):
	}
}
