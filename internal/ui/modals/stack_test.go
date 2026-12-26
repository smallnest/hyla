package modals

import (
	"reflect"
	"testing"

	"hyla/internal/ui/aiworkspace"
	"hyla/internal/ui/arenadialog"
	"hyla/internal/ui/boardsdialog"
	"hyla/internal/ui/changesview"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/handoffdialog"
	"hyla/internal/ui/k8sdialog"
	"hyla/internal/ui/mqdialog"
	"hyla/internal/ui/picker"
	"hyla/internal/ui/sshdialog"
	"hyla/internal/ui/webpane"
	"hyla/internal/ui/worktree"
)

func TestHasModalOpenCoversEveryDialog(t *testing.T) {
	openers := []struct {
		name string
		set  func(*Stack)
	}{
		{"palette", func(s *Stack) { s.Pal.Open = true }},
		{"picker", func(s *Stack) { s.Picker = picker.State{Open: true} }},
		{"confirm", func(s *Stack) { s.Confirm = &confirm.Ask{Open: true} }},
		{"worktree", func(s *Stack) { s.WtAsk = &worktree.Ask{Open: true} }},
		{"ssh", func(s *Stack) { s.SshAsk = &sshdialog.Ask{Open: true} }},
		{"k8s", func(s *Stack) { s.K8sAsk = &k8sdialog.Ask{Open: true} }},
		{"arena", func(s *Stack) { s.ArenaAsk = &arenadialog.Ask{Open: true} }},
		{"mq", func(s *Stack) { s.MQAsk = &mqdialog.Ask{Open: true} }},
		{"workspace", func(s *Stack) { s.Workspace = aiworkspace.State{Open: true} }},
		{"boards", func(s *Stack) { s.BoardsAsk = &boardsdialog.State{Open: true} }},
		{"handoff", func(s *Stack) { s.HandoffAsk = &handoffdialog.Ask{Open: true} }},
		{"replay", func(s *Stack) { s.ReplayAsk = &webpane.ReplayAsk{Open: true} }},
	}
	if n := reflect.TypeOf(Stack{}).NumField(); len(openers) != n {
		t.Fatalf("openers covers %d Stack fields, Stack has %d — update AnyOpen and this test", len(openers), n)
	}
	for _, tc := range openers {
		t.Run(tc.name, func(t *testing.T) {
			var s Stack
			if s.HasModalOpen(false) {
				t.Fatal("fresh stack reports open")
			}
			tc.set(&s)
			if !s.HasModalOpen(false) {
				t.Fatal("dialog not reported open")
			}
		})
	}
	var s Stack
	if !s.HasModalOpen(true) {
		t.Fatal("deny confirmation not reported")
	}
	_ = changesview.DenyAsk{}
}
