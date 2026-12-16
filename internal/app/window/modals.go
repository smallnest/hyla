package window

import (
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

// modalState groups the modal overlay and confirmation states owned by the main window.
type modalState struct {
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

func (m *modalState) anyOpen() bool {
	return m.Pal.Open || m.Picker.Open || (m.Confirm != nil && m.Confirm.Open) ||
		m.WtAsk != nil || m.SshAsk != nil || m.K8sAsk != nil ||
		m.ArenaAsk != nil || m.MQAsk != nil || m.CheckpointAsk != nil ||
		m.HandoffAsk != nil || m.ReplayAsk != nil
}

// hasModalOpen reports whether any modal overlay, prompt dialog, or inline
// confirmation is active in the main window.
func (a *App) hasModalOpen() bool {
	return a.modalState.anyOpen() || a.Side.Changes.Deny != nil
}
