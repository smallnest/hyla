//go:build darwin && !ios

package remotedesktop

import (
	"os/exec"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cgEventLeftMouseDown      uint32 = 1
	cgEventLeftMouseUp        uint32 = 2
	cgEventRightMouseDown     uint32 = 3
	cgEventRightMouseUp       uint32 = 4
	cgEventMouseMoved         uint32 = 5
	cgEventLeftMouseDragged   uint32 = 6
	cgEventRightMouseDragged  uint32 = 7
	cgEventOtherMouseDown     uint32 = 25
	cgEventOtherMouseUp       uint32 = 26
	cgEventOtherMouseDragged  uint32 = 27
	cgMouseButtonLeft         uint32 = 0
	cgMouseButtonRight        uint32 = 1
	cgMouseButtonCenter       uint32 = 2
	cgScrollEventUnitPixel    uint32 = 0
	cgHIDEventTap             uint32 = 0
	cgMouseEventClickState    uint32 = 1
	cgEventFlagMaskShift      uint64 = 1 << 17
	cgEventFlagMaskControl    uint64 = 1 << 18
	cgEventFlagMaskAlternate  uint64 = 1 << 19
	cgEventFlagMaskCommand    uint64 = 1 << 20
)

var (
	inputLibOnce sync.Once
	inputLibErr  error

	cgEventCreateMouse       func(src uintptr, typ uint32, pos cgPoint, button uint32) uintptr
	cgEventCreateScrollWheel func(src uintptr, units uint32, wheelCount uint32, wheel1 int32, wheel2 int32) uintptr
	cgEventCreateKeyboard    func(src uintptr, keyCode uint16, keyDown bool) uintptr
	cgEventSetFlags          func(ev uintptr, flags uint64)
	cgEventSetIntField       func(ev uintptr, field uint32, val int64)
	cgEventKeySetUnicode     func(ev uintptr, strLen uint, strPtr unsafe.Pointer)
	cgEventPost              func(tap uint32, ev uintptr)
	axIsProcessTrusted       func() bool
	inputCFRelease           func(obj uintptr)
	inputCGDisplayBounds     func(displayID uint32) cgRect

	mouseStateMu  sync.Mutex
	leftDown      bool
	rightDown     bool
	middleDown    bool
)

func loadInputLibs() error {
	inputLibOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				inputLibErr = ErrUnsupportedPlatform
			}
		}()
		open := func(p string) uintptr {
			h, err := purego.Dlopen(p, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				panic(err)
			}
			return h
		}
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cg := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
		as := open("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices")

		purego.RegisterLibFunc(&inputCFRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&inputCGDisplayBounds, cg, "CGDisplayBounds")
		purego.RegisterLibFunc(&cgEventCreateMouse, cg, "CGEventCreateMouseEvent")
		purego.RegisterLibFunc(&cgEventCreateScrollWheel, cg, "CGEventCreateScrollWheelEvent")
		purego.RegisterLibFunc(&cgEventCreateKeyboard, cg, "CGEventCreateKeyboardEvent")
		purego.RegisterLibFunc(&cgEventSetFlags, cg, "CGEventSetFlags")
		purego.RegisterLibFunc(&cgEventSetIntField, cg, "CGEventSetIntegerValueField")
		purego.RegisterLibFunc(&cgEventKeySetUnicode, cg, "CGEventKeyboardSetUnicodeString")
		purego.RegisterLibFunc(&cgEventPost, cg, "CGEventPost")
		purego.RegisterLibFunc(&axIsProcessTrusted, as, "AXIsProcessTrusted")
	})
	return inputLibErr
}

// HasInputPermission reports whether macOS Accessibility permission is granted.
func HasInputPermission() bool {
	if loadInputLibs() != nil || axIsProcessTrusted == nil {
		return false
	}
	return axIsProcessTrusted()
}

func displayPoint(d DisplayInfo, nx, ny float64) cgPoint {
	if nx < 0 {
		nx = 0
	} else if nx > 1 {
		nx = 1
	}
	if ny < 0 {
		ny = 0
	} else if ny > 1 {
		ny = 1
	}
	bounds := inputCGDisplayBounds(d.ID)
	return cgPoint{
		X: bounds.Origin.X + nx*bounds.Size.Width,
		Y: bounds.Origin.Y + ny*bounds.Size.Height,
	}
}

// InjectMouseMove moves or drags the cursor on macOS.
func InjectMouseMove(display DisplayInfo, m MouseMove) {
	if loadInputLibs() != nil {
		return
	}
	pt := displayPoint(display, m.X, m.Y)
	mouseStateMu.Lock()
	evType, btn := cgEventMouseMoved, cgMouseButtonLeft
	switch {
	case leftDown:
		evType, btn = cgEventLeftMouseDragged, cgMouseButtonLeft
	case rightDown:
		evType, btn = cgEventRightMouseDragged, cgMouseButtonRight
	case middleDown:
		evType, btn = cgEventOtherMouseDragged, cgMouseButtonCenter
	}
	mouseStateMu.Unlock()

	ev := cgEventCreateMouse(0, evType, pt, btn)
	if ev != 0 {
		cgEventPost(cgHIDEventTap, ev)
		inputCFRelease(ev)
	}
}

// InjectMouseButton presses or releases a mouse button on macOS.
func InjectMouseButton(display DisplayInfo, b MouseButton) {
	if loadInputLibs() != nil {
		return
	}
	pt := displayPoint(display, b.X, b.Y)
	var evType, btn uint32
	mouseStateMu.Lock()
	switch b.Button {
	case 2:
		rightDown = b.Down
		btn = cgMouseButtonRight
		if b.Down {
			evType = cgEventRightMouseDown
		} else {
			evType = cgEventRightMouseUp
		}
	case 1:
		middleDown = b.Down
		btn = cgMouseButtonCenter
		if b.Down {
			evType = cgEventOtherMouseDown
		} else {
			evType = cgEventOtherMouseUp
		}
	default:
		leftDown = b.Down
		btn = cgMouseButtonLeft
		if b.Down {
			evType = cgEventLeftMouseDown
		} else {
			evType = cgEventLeftMouseUp
		}
	}
	mouseStateMu.Unlock()

	ev := cgEventCreateMouse(0, evType, pt, btn)
	if ev != 0 {
		if b.Clicks > 1 {
			cgEventSetIntField(ev, cgMouseEventClickState, int64(b.Clicks))
		}
		cgEventPost(cgHIDEventTap, ev)
		inputCFRelease(ev)
	}
}

// InjectMouseWheel posts a smooth pixel scroll event on macOS.
func InjectMouseWheel(display DisplayInfo, w MouseWheel) {
	if loadInputLibs() != nil {
		return
	}
	// Invert deltaY so browser wheel direction matches macOS scrolling.
	dy := int32(-w.DY)
	dx := int32(-w.DX)
	ev := cgEventCreateScrollWheel(0, cgScrollEventUnitPixel, 2, dy, dx)
	if ev != 0 {
		cgEventPost(cgHIDEventTap, ev)
		inputCFRelease(ev)
	}
}

// InjectKey posts a keyboard event mapped from browser KeyboardEvent.code.
func InjectKey(k KeyEvent) {
	if loadInputLibs() != nil {
		return
	}
	kc, ok := domCodeToMacKeyCode[k.Code]
	if !ok {
		if k.Down && len(k.Key) == 1 && !k.Ctrl && !k.Meta && !k.Alt {
			InjectText(k.Key)
		}
		return
	}
	var flags uint64
	if k.Shift {
		flags |= cgEventFlagMaskShift
	}
	if k.Ctrl {
		flags |= cgEventFlagMaskControl
	}
	if k.Alt {
		flags |= cgEventFlagMaskAlternate
	}
	if k.Meta {
		flags |= cgEventFlagMaskCommand
	}
	ev := cgEventCreateKeyboard(0, kc, k.Down)
	if ev != 0 {
		cgEventSetFlags(ev, flags)
		cgEventPost(cgHIDEventTap, ev)
		inputCFRelease(ev)
	}
}

// InjectText types a UTF-8 string using synthetic Unicode keyboard events.
func InjectText(text string) {
	if loadInputLibs() != nil || text == "" {
		return
	}
	u16 := utf16.Encode([]rune(text))
	const chunk = 16
	for i := 0; i < len(u16); i += chunk {
		end := min(i+chunk, len(u16))
		part := u16[i:end]
		down := cgEventCreateKeyboard(0, 0, true)
		if down != 0 {
			cgEventKeySetUnicode(down, uint(len(part)), unsafe.Pointer(&part[0]))
			cgEventPost(cgHIDEventTap, down)
			inputCFRelease(down)
		}
		up := cgEventCreateKeyboard(0, 0, false)
		if up != 0 {
			cgEventKeySetUnicode(up, uint(len(part)), unsafe.Pointer(&part[0]))
			cgEventPost(cgHIDEventTap, up)
			inputCFRelease(up)
		}
	}
}

// ReadClipboard reads UTF-8 text from the macOS clipboard.
func ReadClipboard() string {
	out, err := exec.Command("/usr/bin/pbpaste").Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// WriteClipboard writes UTF-8 text to the macOS clipboard.
func WriteClipboard(text string) {
	cmd := exec.Command("/usr/bin/pbcopy")
	cmd.Stdin = strings.NewReader(text)
	_ = cmd.Run()
}

// domCodeToMacKeyCode maps W3C KeyboardEvent.code values to macOS CGKeyCode values.
var domCodeToMacKeyCode = map[string]uint16{
	"KeyA": 0x00, "KeyS": 0x01, "KeyD": 0x02, "KeyF": 0x03, "KeyH": 0x04, "KeyG": 0x05,
	"KeyZ": 0x06, "KeyX": 0x07, "KeyC": 0x08, "KeyV": 0x09, "KeyB": 0x0B, "KeyQ": 0x0C,
	"KeyW": 0x0D, "KeyE": 0x0E, "KeyR": 0x0F, "KeyY": 0x10, "KeyT": 0x11,
	"Digit1": 0x12, "Digit2": 0x13, "Digit3": 0x14, "Digit4": 0x15, "Digit6": 0x16,
	"Digit5": 0x17, "Equal": 0x18, "Digit9": 0x19, "Digit7": 0x1A, "Minus": 0x1B,
	"Digit8": 0x1C, "Digit0": 0x1D, "BracketRight": 0x1E, "KeyO": 0x1F, "KeyU": 0x20,
	"BracketLeft": 0x21, "KeyI": 0x22, "KeyP": 0x23, "Enter": 0x24, "KeyL": 0x25,
	"KeyJ": 0x26, "Quote": 0x27, "KeyK": 0x28, "Semicolon": 0x29, "Backslash": 0x2A,
	"Comma": 0x2B, "Slash": 0x2C, "KeyN": 0x2D, "KeyM": 0x2E, "Period": 0x2F,
	"Tab": 0x30, "Space": 0x31, "Backquote": 0x32, "Backspace": 0x33, "Escape": 0x35,
	"MetaRight": 0x36, "MetaLeft": 0x37, "ShiftLeft": 0x38, "CapsLock": 0x39,
	"AltLeft": 0x3A, "ControlLeft": 0x3B, "ShiftRight": 0x3C, "AltRight": 0x3D,
	"ControlRight": 0x3E,
	"F1": 0x7A, "F2": 0x78, "F3": 0x63, "F4": 0x76, "F5": 0x60, "F6": 0x61,
	"F7": 0x62, "F8": 0x64, "F9": 0x65, "F10": 0x6D, "F11": 0x67, "F12": 0x6F,
	"Delete": 0x75, "Home": 0x73, "End": 0x77, "PageUp": 0x74, "PageDown": 0x79,
	"ArrowLeft": 0x7B, "ArrowRight": 0x7C, "ArrowDown": 0x7D, "ArrowUp": 0x7E,
	"NumpadEnter": 0x4C, "Numpad0": 0x52, "Numpad1": 0x53, "Numpad2": 0x54,
	"Numpad3": 0x55, "Numpad4": 0x56, "Numpad5": 0x57, "Numpad6": 0x58,
	"Numpad7": 0x59, "Numpad8": 0x5B, "Numpad9": 0x5C,
}
