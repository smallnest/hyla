// Package modals holds the modal overlays and dialogs owned by the main
// window, and reports whether one owns the window.
package modals

import (
	"hyla/internal/ui/aiworkspace"
	"hyla/internal/ui/arenadialog"
	"hyla/internal/ui/boardsdialog"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/handoffdialog"
	"hyla/internal/ui/k8sdialog"
	"hyla/internal/ui/mqdialog"
	"hyla/internal/ui/palette"
	"hyla/internal/ui/picker"
	"hyla/internal/ui/sshdialog"
	"hyla/internal/ui/webpane"
	"hyla/internal/ui/worktree"
)

// Stack is the modal state of the main window. Its fields are the dialogs'
// own states; nil pointer or Open false means closed.
type Stack struct {
	Pal        palette.State
	Picker     picker.State // the folders of a host, to open a project in
	Confirm    *confirm.Ask
	WtAsk      *worktree.Ask    // the new session's branch, while asked
	SshAsk     *sshdialog.Ask   // the sidebar's add-a-host-over-SSH dialog
	K8sAsk     *k8sdialog.Ask   // the sidebar's add-a-kubectl-exec-pod dialog
	ArenaAsk   *arenadialog.Ask // the Multi-Agent Arena dialog
	MQAsk      *mqdialog.Ask    // the Local Merge Queue dialog
	Workspace  aiworkspace.State
	BoardsAsk  *boardsdialog.State // the Dream and Swarm boards
	HandoffAsk *handoffdialog.Ask
	ReplayAsk  *webpane.ReplayAsk
}

// AnyOpen reports whether any modal overlay or dialog in the stack is open.
func (s *Stack) AnyOpen() bool {
	return s.Pal.Open ||
		s.Picker.Open ||
		(s.Confirm != nil && s.Confirm.Open) ||
		(s.WtAsk != nil && s.WtAsk.Open) ||
		(s.SshAsk != nil && s.SshAsk.Open) ||
		(s.K8sAsk != nil && s.K8sAsk.Open) ||
		(s.ArenaAsk != nil && s.ArenaAsk.Open) ||
		(s.MQAsk != nil && s.MQAsk.Open) ||
		s.Workspace.Open ||
		(s.BoardsAsk != nil && s.BoardsAsk.Open) ||
		(s.HandoffAsk != nil && s.HandoffAsk.Open) ||
		(s.ReplayAsk != nil && s.ReplayAsk.Open)
}

// HasModalOpen reports whether a modal or inline confirmation owns the window.
// deny is the changes panel's inline confirmation, which lives beside the
// panel rather than in the stack.
func (s *Stack) HasModalOpen(deny bool) bool { return s.AnyOpen() || deny }
