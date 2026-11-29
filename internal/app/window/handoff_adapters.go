package window

import "hyla/internal/ui/handoffdialog"

var _ handoffdialog.App = (*App)(nil)

func (a *App) HandoffAskNow() *handoffdialog.Ask { return a.HandoffAsk }

func (a *App) SetHandoffAsk(d *handoffdialog.Ask) { a.HandoffAsk = d }
