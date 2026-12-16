package pluginview

import "testing"

func TestParsePluginTabID(t *testing.T) {
	for _, tc := range []struct {
		in, pluginID, slotID string
		ok                   bool
	}{
		{"plugin:com.example.panel:inspector", "com.example.panel", "inspector", true},
		{"plugin:com.example:slot:extra", "com.example", "slot:extra", true},
		{"plain", "", "", false},
		{"plugin:onlyone", "", "", false},
		{"plugin::slot", "", "", false},
		{"plugin:com:", "", "", false},
	} {
		pid, sid, ok := parsePluginTabID(tc.in)
		if pid != tc.pluginID || sid != tc.slotID || ok != tc.ok {
			t.Errorf("parsePluginTabID(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, pid, sid, ok, tc.pluginID, tc.slotID, tc.ok)
		}
	}
}
