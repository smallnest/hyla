package agents

import "testing"

func TestRegistryAndTimeline(t *testing.T) {
	t.Cleanup(ClearPlugin)
	if DisplayName("claude") != "Claude Code" {
		t.Fatalf("built-in display name = %q", DisplayName("claude"))
	}
	if !StartsTimeline("claude") || !StartsTimeline("agy") || StartsTimeline("aider") {
		t.Fatal("unexpected built-in StartsTimeline behavior")
	}
	if !ListsSessions("claude") || !ListsSessions("pigo") || ListsSessions("pi") {
		t.Fatal("unexpected built-in ListsSessions behavior")
	}
	if !CanFork("pigo") || !CanFork("claude") {
		t.Fatal("unexpected built-in CanFork behavior")
	}
	SetPlugin("org.example.aider", []Meta{{ID: "aider", Name: "Aider", Timeline: true, Chat: true}})
	if got := DisplayName("aider"); got != "Aider" {
		t.Fatalf("DisplayName(aider) = %q", got)
	}
	if !StartsTimeline("aider") {
		t.Fatal("plugin agent should start timeline")
	}
	if m, ok := Provider("aider"); !ok || m.PluginID != "org.example.aider" || !m.Chat {
		t.Fatalf("Provider(aider) = %+v, %v", m, ok)
	}
	if names := AllNames(); names["aider"] != "Aider" || names["claude"] != "Claude Code" {
		t.Fatalf("AllNames missing entries: %+v", names)
	}
	if got := MatchProcess("aider-worker"); got != "" {
		// Processes empty: only exact ID matches.
		if got != "aider" {
			t.Fatalf("MatchProcess = %q", got)
		}
	}
	RemovePlugin("org.example.aider")
	if StartsTimeline("aider") {
		t.Fatal("aider should be gone after RemovePlugin")
	}
}
