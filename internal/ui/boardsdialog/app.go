package boardsdialog

import "hyla/internal/app/host"

// App is what the Dream and Swarm boards ask of the app window.
type App interface {
	SelectedHost() *host.Host
	BoardsAskNow() *State
	SetBoardsAsk(d *State)
	SelectSession(id string)
	Toast(msg string)
	Main(fn func())
	FocusTerminal()
}
