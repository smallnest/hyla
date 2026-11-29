package handoffdialog

import (
	"hyla/internal/app/host"
	"hyla/internal/proto"
)

// App is what the Handoff dialog asks of the app window.
type App interface {
	SelectedHost() *host.Host
	SelectedSession() *proto.Session
	FocusOf(s *proto.Session) string
	HandoffAskNow() *Ask
	SetHandoffAsk(d *Ask)
	SelectSession(id string)
	SetFocus(s *proto.Session, pane string)
	Toast(msg string)
	Main(fn func())
	FocusTerminal()
}
