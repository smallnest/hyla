package proto

import "testing"

func TestPluginPaneMethods(t *testing.T) {
	p := &Pane{
		ID:          "p1",
		Plugin:      "org.example.aider",
		PluginView:  "panel",
		PluginTitle: "Aider Graph",
	}
	if !p.PluginPane() || !p.Shown() {
		t.Fatal("expected PluginPane and Shown to be true")
	}
	if p.PaneName() != "Aider Graph" {
		t.Fatalf("PaneName() = %q, want Aider Graph", p.PaneName())
	}
	p.PluginTitle = ""
	if p.PaneName() != "panel" {
		t.Fatalf("PaneName() fallback = %q, want panel", p.PaneName())
	}
	p.FeishuAnswer = "/tmp/old"
	if p.ChannelAnswerDir() != "/tmp/old" {
		t.Fatalf("ChannelAnswerDir legacy = %q", p.ChannelAnswerDir())
	}
	p.AnswerDir = "/tmp/new"
	if p.ChannelAnswerDir() != "/tmp/new" {
		t.Fatalf("ChannelAnswerDir answerDir = %q", p.ChannelAnswerDir())
	}

}
