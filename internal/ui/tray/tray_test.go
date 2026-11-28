package tray

import (
	"sync"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"hyla/internal/settings"
	"hyla/locales"
)

var useUpdaterOnce sync.Once

type stubTrayApp struct {
	st        settings.Settings
	tray      *mygo.Tray
	updated   int
	restarted int
}

func (s *stubTrayApp) Settings() *settings.Settings { return &s.st }
func (s *stubTrayApp) Update(fn func())             { s.updated++; fn() }
func (s *stubTrayApp) ShowWindow()                  {}
func (s *stubTrayApp) Title(id string) string       { return id }
func (s *stubTrayApp) OpenSettingsAt()              {}
func (s *stubTrayApp) ShowQuick()                   {}
func (s *stubTrayApp) RestartDaemon()               { s.restarted++ }
func (s *stubTrayApp) TrayNow() *mygo.Tray          { return s.tray }
func (s *stubTrayApp) SetTray(t *mygo.Tray)         { s.tray = t }

func TestMenuIncludesRestartService(t *testing.T) {
	useUpdaterOnce.Do(func() { mygo.Use(updater.New(updater.Options{Language: "en"})) })
	app := &stubTrayApp{}
	menu := Menu(app)
	want := locales.TrayRestartService()
	var item *mygo.MenuItem
	for _, it := range menu.Items() {
		if it != nil && it.Label == want {
			item = it
			break
		}
	}
	if item == nil {
		t.Fatalf("tray menu missing item %q", want)
	}
	if item.Click == nil {
		t.Fatalf("tray menu item %q has nil Click handler", want)
	}
	item.Click(item, nil)
	if app.updated != 1 || app.restarted != 1 {
		t.Fatalf("after Click: updated=%d restarted=%d; want 1, 1", app.updated, app.restarted)
	}
}
