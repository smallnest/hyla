package settings

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Recordings spell out modifiers even on systems that use menu symbols.
func TestKeyCombo(t *testing.T) {
	tests := []struct {
		name            string
		mods            ui.Modifiers
		key             ui.Key
		mac, everywhere string
	}{
		{"terminal control key", ui.Ctrl, ui.KeyB, "Ctrl+B", "Ctrl+B"},
		{"command", ui.Cmd, ui.KeyL, "Command+L", "Ctrl+L"},
		{"the shortcut modifier and shift", ui.Cmd | ui.Shift, ui.KeyP, "Shift+Command+P", "Ctrl+Shift+P"},
		{"control and alt", ui.Ctrl | ui.Alt, ui.KeyK, "Ctrl+Option+K", "Ctrl+Alt+K"},
		{"a function key with a modifier", ui.Cmd, ui.KeyF5, "Command+F5", "Ctrl+F5"},
		{"a function key alone", 0, ui.KeyF5, "", ""},
		{"a key typed alone", 0, ui.KeyA, "", ""},
		{"a letter with shift alone", ui.Shift, ui.KeyA, "", ""},
		{"a key no shortcut names", ui.Cmd, ui.KeyUnknown, "", ""},
	}
	mac := runtime.GOOS == "darwin"
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.everywhere
			if mac {
				want = tc.mac
			}
			if got := KeyCombo(tc.mods, tc.key); got != want {
				t.Fatalf("KeyCombo(%v, %v) = %q, want %q", tc.mods, tc.key, got, want)
			}
		})
	}
}
