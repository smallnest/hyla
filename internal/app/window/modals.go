package window

// hasModalOpen reports whether a modal overlay, prompt dialog, or inline
// confirmation owns the main window.
func (a *App) hasModalOpen() bool {
	return a.Stack.HasModalOpen(a.Side.Changes.Deny != nil)
}
