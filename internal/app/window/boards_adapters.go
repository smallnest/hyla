package window

import "hyla/internal/ui/boardsdialog"

var _ boardsdialog.App = (*App)(nil)

func (a *App) BoardsAskNow() *boardsdialog.State { return a.BoardsAsk }

func (a *App) SetBoardsAsk(d *boardsdialog.State) { a.BoardsAsk = d }
