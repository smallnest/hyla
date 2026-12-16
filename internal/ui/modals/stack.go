// Package modals holds the modal overlays and dialogs owned by the main
// window, and reports whether one owns the window.
package modals

import (
	"reflect"

	"hyla/internal/ui/arenadialog"
	"hyla/internal/ui/checkpointdialog"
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
	Pal           palette.State
	Picker        picker.State // the folders of a host, to open a project in
	Confirm       *confirm.Ask
	WtAsk         *worktree.Ask    // the new session's branch, while asked
	SshAsk        *sshdialog.Ask   // the sidebar's add-a-host-over-SSH dialog
	K8sAsk        *k8sdialog.Ask   // the sidebar's add-a-kubectl-exec-pod dialog
	ArenaAsk      *arenadialog.Ask // the Multi-Agent Arena dialog
	MQAsk         *mqdialog.Ask    // the Local Merge Queue dialog
	CheckpointAsk *checkpointdialog.Ask
	HandoffAsk    *handoffdialog.Ask
	ReplayAsk     *webpane.ReplayAsk
}

// AnyOpen reports whether any modal overlay or dialog in the stack is open.
//
// A value-typed dialog with an Open bool is open when that bool is true; a
// pointer-typed dialog with an Open bool is open when non-nil and Open is
// true; any other non-nil pointer (a dialog whose presence is its state) is
// open. New modal fields are therefore covered without editing this switch.
func (s *Stack) AnyOpen() bool {
	v := reflect.ValueOf(s).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() == reflect.Pointer {
			if f.IsNil() {
				continue
			}
			if op := f.Elem().FieldByName("Open"); op.IsValid() && op.Kind() == reflect.Bool {
				if op.Bool() {
					return true
				}
				continue
			}
			return true
		}
		if op := f.FieldByName("Open"); op.IsValid() && op.Kind() == reflect.Bool && op.Bool() {
			return true
		}
	}
	return false
}

// HasModalOpen reports whether a modal or inline confirmation owns the window.
// deny is the changes panel's inline confirmation, which lives beside the
// panel rather than in the stack.
func (s *Stack) HasModalOpen(deny bool) bool { return s.AnyOpen() || deny }
