package window

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/handoffdialog"
	"hyla/internal/ui/info"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

const contextRefreshTick = 4 * time.Second

type contextBoardViewState struct {
	Board        proto.ContextBoard
	Loaded       bool
	Loading      bool
	FetchedAt    time.Time
	Busy         bool
	Err          string
	KeyInput     string
	ContentInput string
}

func (a *App) contextState(sid string) *contextBoardViewState {
	if a.ContextBoards == nil {
		a.ContextBoards = map[string]*contextBoardViewState{}
	}
	st := a.ContextBoards[sid]
	if st == nil {
		st = &contextBoardViewState{}
		a.ContextBoards[sid] = st
	}
	return st
}

func (a *App) refreshContextBoard(h *host.Host, sid string, st *contextBoardViewState) {
	if h == nil || h.Client == nil || st.Loading {
		return
	}
	cl := h.Client
	st.Loading = true
	go func() {
		var board proto.ContextBoard
		err := cl.Call("context.list", proto.ContextListParams{Session: sid}, &board)
		a.Main(func() {
			cur := a.contextState(sid)
			if cur != st {
				return
			}
			st.Loading = false
			st.Loaded = true
			st.FetchedAt = time.Now()
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Err = ""
			st.Board = board
		})
	}()
}

func (a *App) infoContext(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	if s == nil || p == nil || p.Shown() {
		return
	}
	h := a.hostOf(p.ID)
	if h == nil || h.Client == nil {
		return
	}
	st := a.contextState(s.ID)
	if !st.Loaded || (!st.Loading && time.Since(st.FetchedAt) > contextRefreshTick) {
		a.refreshContextBoard(h, s.ID, st)
	}

	aside := ""
	if n := len(st.Board.Entries); n > 0 {
		aside = fmt.Sprintf("%d", n)
	}

	info.Card(c, a, pal, "context", glyph.Sync, locales.ContextTitle(), aside, func() {
		ui.Row(c.Key("ctx-bar")).Gap(6).AlignItems(ui.Center).Children(func() {
			if style.SizedButton(c, "ctx-auto", locales.ContextAutoSync(), "", st.Board.AutoSync, 22, 6, pal) && !st.Busy {
				toggleContextAuto(a, h, s.ID, st)
			}
			if style.SizedButton(c, "ctx-handoff", locales.ContextHandoff(), "", false, 22, 6, pal) {
				handoffdialog.Open(a)
			}
			ui.Spacer(c)
			if len(st.Board.Entries) > 0 && style.SizedButton(c, "ctx-clear", locales.ContextClear(), "", false, 22, 6, pal) && !st.Busy {
				clearContextBoardUI(a, h, s.ID, st)
			}
		})

		ui.Column(c.Key("ctx-form")).Gap(6).Children(func() {
			controls.TextField(c, "ctx-key", &st.KeyInput, locales.ContextKeyPlaceholder(), 0, pal)
			ui.Row(c.Key("ctx-content-row")).Gap(6).AlignItems(ui.Center).Children(func() {
				f := controls.TextField(c, "ctx-content", &st.ContentInput, locales.ContextContentPlaceholder(), 0, pal)
				submit := f.Submitted()
				if (style.SizedButton(c, "ctx-add", locales.ContextAdd(), "", true, 26, 6, pal) || submit) && !st.Busy && strings.TrimSpace(st.ContentInput) != "" {
					addContextEntryUI(a, h, s.ID, p.ID, st)
				}
			})
		})

		if st.Err != "" {
			ui.Text(c, st.Err).FontSize(11).TextColor(pal.Danger)
		}

		if len(st.Board.Entries) == 0 {
			ui.Text(c, locales.ContextEmpty()).FontSize(11.5).TextColor(pal.TextMuted).LineHeight(1.35)
			return
		}

		ui.Column(c.Key("ctx-entries")).Gap(6).Children(func() {
			for i := range st.Board.Entries {
				e := st.Board.Entries[i]
				ui.Column(c.Key("ctx-e-"+e.Key)).Padding(7, 8).Gap(3).Radius(8).Background(pal.Card).Children(func() {
					ui.Row(c.Key("head")).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, e.Key).FontSize(11.5).FontWeight(650).TextColor(pal.Text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
						meta := e.AuthorAgent
						if meta == "" {
							meta = e.AuthorPane
						}
						if meta != "" {
							ui.Text(c, meta).FontSize(10.5).TextColor(pal.TextFaint).SingleLine()
						}
						if e.Auto {
							ui.Box(c.Key("auto")).Padding(1, 5).Radius(4).Background(pal.Accent.Alpha(0.14)).Children(func() {
								ui.Text(c, locales.ContextAutoBadge()).FontSize(10).TextColor(pal.Accent).SingleLine()
							})
						}
						ui.Spacer(c)
						if style.SizedButton(c, "rm-"+e.Key, "×", "", false, 18, 4, pal) && !st.Busy {
							removeContextEntryUI(a, h, s.ID, e.Key, st)
						}
					})
					ui.Text(c, e.Content).FontSize(11.5).TextColor(pal.TextMuted).LineHeight(1.35)
					if len(e.Files) > 0 {
						ui.Text(c, strings.Join(e.Files, ", ")).FontSize(10.5).TextColor(pal.TextFaint).SingleLine().Ellipsis("…")
					}
				})
			}
		})
	})
}

func toggleContextAuto(a *App, h *host.Host, sid string, st *contextBoardViewState) {
	cl := h.Client
	next := !st.Board.AutoSync
	st.Busy = true
	go func() {
		var board proto.ContextBoard
		err := cl.Call("context.config", proto.ContextConfigParams{Session: sid, AutoSync: next}, &board)
		a.Main(func() {
			st.Busy = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Err = ""
			st.Board = board
			st.FetchedAt = time.Now()
		})
	}()
}

func addContextEntryUI(a *App, h *host.Host, sid, pid string, st *contextBoardViewState) {
	cl := h.Client
	key := strings.TrimSpace(st.KeyInput)
	content := strings.TrimSpace(st.ContentInput)
	if content == "" {
		return
	}
	st.Busy = true
	go func() {
		var entry proto.ContextEntry
		err := cl.Call("context.set", proto.ContextSetParams{
			Session: sid,
			Pane:    pid,
			Key:     key,
			Content: content,
		}, &entry)
		a.Main(func() {
			st.Busy = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Err = ""
			st.KeyInput = ""
			st.ContentInput = ""
			a.refreshContextBoard(h, sid, st)
		})
	}()
}

func removeContextEntryUI(a *App, h *host.Host, sid, key string, st *contextBoardViewState) {
	cl := h.Client
	st.Busy = true
	go func() {
		err := cl.Call("context.remove", proto.ContextRemoveParams{Session: sid, Key: key}, nil)
		a.Main(func() {
			st.Busy = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Err = ""
			a.refreshContextBoard(h, sid, st)
		})
	}()
}

func clearContextBoardUI(a *App, h *host.Host, sid string, st *contextBoardViewState) {
	cl := h.Client
	st.Busy = true
	go func() {
		err := cl.Call("context.clear", proto.ContextClearParams{Session: sid}, nil)
		a.Main(func() {
			st.Busy = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			st.Err = ""
			a.refreshContextBoard(h, sid, st)
		})
	}()
}
