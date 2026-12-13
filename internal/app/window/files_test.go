package window

import (
	"bytes"
	"encoding/json"
	"errors"
	"hyla/internal/app/filepane"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"hyla/internal/proto"
	"hyla/internal/ui/files"
	"hyla/locales"
)

// The Files tab is the worktree's tree, a folder listed as it unfolds,
// without .git; a click on a file opens it in the viewer, as its text,
// which follows the file, read only.
func TestFilesTab(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	g := &proto.GitInfo{Root: "/tmp/demo", Branch: "main", Default: "main"}
	s.Panes[0].Git, s.Panes[1].Git = g, g
	a.Prefs.Side = sideFiles
	h := a.hostOf(s.ID)
	fs := &a.Side.Files
	fs.Dirs = map[string]*files.DirList{
		filesKeyShim(h, "/tmp/demo"): {Entries: []proto.FSEntry{
			{Name: ".git", Dir: true}, {Name: "internal", Dir: true}, {Name: "main.go"},
		}},
		filesKeyShim(h, "/tmp/demo/internal"): {Entries: []proto.FSEntry{{Name: "auth.go"}}},
	}
	tt := ui.NewTester(a.view, 1280, 720)
	tt.Frame()
	for _, want := range []string{"internal", "main.go"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("no %q; texts %q", want, tt.Texts())
		}
	}
	for _, not := range []string{".git", "auth.go"} {
		if _, ok := tt.Find(not); ok {
			t.Errorf("%q shows", not)
		}
	}

	if err := tt.Click("internal"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("auth.go"); !ok {
		t.Fatalf("unfolding internal didn't show auth.go; texts %q", tt.Texts())
	}
	if err := tt.Click("auth.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fv := fs.Views[s.ID]
	if fv == nil || fv.Path != "/tmp/demo/internal/auth.go" || fv.Rel != "internal/auth.go" {
		t.Fatalf("a click on auth.go opened %+v", fv)
	}
	fv.Fetched = time.Now()
	showText(fv, "package internal\r\n\r\nfunc Auth() {}\r\n")
	tt.Frame()
	tt.Frame()
	if got := fv.St.Buffer.String(); got != "package internal\n\nfunc Auth() {}\n" {
		t.Errorf("the viewer shows %q", got)
	}
	if !fv.St.ReadOnly {
		t.Error("the file's text is editable")
	}
	shot(t, tt, "side-files")

	// The file changing changes the text in place.
	st := fv.St
	showText(fv, "package internal\n\n// Auth signs in.\nfunc Auth() {}\n")
	if fv.St != st || fv.St.Buffer.String() != "package internal\n\n// Auth signs in.\nfunc Auth() {}\n" {
		t.Error("the file's text didn't change in place")
	}

	// The viewer's own button hides it, which a click on the file shows
	// again.
	if err := tt.Click(locales.SideClose()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if fv.Open {
		t.Error("the close left the viewer open")
	}
	if err := tt.Click("auth.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !fv.Open {
		t.Error("a click on the file didn't show the viewer again")
	}
}

func TestIsBinary(t *testing.T) {
	if filepane.IsBinary([]byte("hello\nworld")) || !filepane.IsBinary([]byte("PNG\x00\x01")) || filepane.IsBinary(nil) {
		t.Error("isBinary is wrong")
	}
}

// The viewer shows an image as an image, and its header opens the file in
// a file pane, and in the host's editor.
func TestViewerImageAndOpen(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	var splits []proto.CreateParams
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		if method != "split" {
			return nil, errors.New("unexpected method " + method)
		}
		var p proto.CreateParams
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		splits = append(splits, p)
		return s, nil
	})
	defer stop()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	bm, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	a.Prefs.Side = sideFiles
	a.Local().Client = cl
	pane := s.Panes[0].ID
	fv := &files.View{Pane: pane, Path: "/tmp/demo/logo.png", Rel: "logo.png", BM: bm, Open: true, Fetched: time.Now()}
	a.Side.Files.Views = map[string]*files.View{s.ID: fv}
	tt := ui.NewTester(a.view, 1280, 720)
	tt.Frame()
	if !tt.HasText("logo.png") {
		t.Fatalf("no image in the viewer; texts %q", tt.Texts())
	}
	if fv.St != nil {
		t.Error("an image shows as text")
	}
	for _, id := range []string{"files-edit", "files-editor"} {
		if err := tt.Click(a.tip(map[string]string{"files-edit": locales.FilesOpenInPane(), "files-editor": locales.FilesOpenInEditor()}[id], id)); err != nil {
			t.Fatalf("click %s: %v", id, err)
		}
	}
	for i := 0; i < 100 && len(splits) < 2; i++ {
		tt.Frame()
	}
	if len(splits) != 2 {
		t.Fatalf("the header split %d times, want 2", len(splits))
	}
	if p := splits[0]; p.Split != pane || p.File != "/tmp/demo/logo.png" || p.Direction != "right" {
		t.Errorf("a file pane split %+v", p)
	}
	if p := splits[1]; p.Split != pane || len(p.Command) == 0 || p.File != "" {
		t.Errorf("an editor split %+v", p)
	}
}

// The Files tree shows each file's and folder's icons, and a row's menu
// makes files in its folder, and renames and deletes the row.
func TestFilesIconsAndMenu(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	g := &proto.GitInfo{Root: "/tmp/demo", Branch: "main", Default: "main"}
	// The focused pane's, whose dir in the worktree of the other.
	s.Panes[0].Dir = "/tmp/demo"
	s.Panes[1].Git = g
	a.Prefs.Side = sideFiles
	h := a.hostOf(s.ID)
	a.Side.Files.Dirs = map[string]*files.DirList{
		filesKeyShim(h, "/tmp/demo"): {Entries: []proto.FSEntry{{Name: "src", Dir: true}, {Name: "main.go"}}},
	}
	tt := ui.NewTester(a.view, 1280, 720)
	tt.Frame()
	// The root's menu has none of the header's: the menu's name shows
	// first, in the root's header.
	if r, _ := tt.Find(locales.FilesCollapseFolders()); r.Y < 40 {
		t.Errorf("the header still has a menu, at %v", r)
	}

	// The root's buttons put a field for a new file's, a new folder's,
	// at the top of the root, which they unfold; and fold its folders.
	var made []proto.FSCreateParams
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		if method != "fs.create" {
			return nil, errors.New("unexpected method " + method)
		}
		var p proto.FSCreateParams
		err := json.Unmarshal(raw, &p)
		made = append(made, p)
		return nil, err
	})
	defer stop()
	a.Local().Client = cl
	a.Side.Files.Open[filesKeyShim(h, "/tmp/demo/src")] = true
	for _, c := range []struct {
		label, op, name string
		dir             bool
	}{{locales.FilesNewFile(), files.EditNewFile, "new.go", false}, {locales.FilesNewFolder(), files.EditNewFolder, "pkg", true}} {
		if err := tt.Click(c.label); err != nil {
			t.Fatalf("click %s: %v", c.label, err)
		}
		tt.Frame()
		if e := a.Side.Files.Edit; e == nil || e.Op != c.op || e.Dir != "/tmp/demo" {
			t.Fatalf("%s put %+v", c.label, e)
		}
		if !a.Side.Files.Open[filesKeyShim(h, "/tmp/demo")] {
			t.Fatalf("%s didn't unfold the root", c.label)
		}
		// The field takes the focus, which settles in a frame or two,
		// and typing comes after.
		time.Sleep(20 * time.Millisecond)
		tt.TypeKey(0, ui.Key(c.name[0]), c.name)
		tt.Frame()
		if e := a.Side.Files.Edit; e == nil || e.Name != c.name {
			t.Fatalf("%s: the field shows %+v after typing %q", c.label, e, c.name)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if e := a.Side.Files.Edit; e != nil {
			t.Fatalf("%s: Enter left %+v", c.label, e)
		}
	}
	for i := 0; i < 100 && len(made) < 2; i++ {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if len(made) != 2 {
		t.Fatalf("the buttons made %v", made)
	}
	if p := made[0]; p.Path != "/tmp/demo/new.go" || p.Dir {
		t.Errorf("the file is %+v", p)
	}
	if p := made[1]; p.Path != "/tmp/demo/pkg" || !p.Dir {
		t.Errorf("the folder is %+v", p)
	}
	// Collapse folds the folders the tree has open.
	a.Side.Files.Open[filesKeyShim(h, "/tmp/demo/src")] = true
	if err := tt.Click(locales.FilesCollapseFolders()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Side.Files.Open[filesKeyShim(h, "/tmp/demo/src")] {
		t.Error("Collapse Folders left src unfolded")
	}

	// Rename puts the field in the row's place, and Delete asks first.
	if err := tt.RightClick("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want := []string{locales.FilesNewFile(), locales.FilesNewFolder(), "-", locales.FilesRename(), locales.FilesDeleteItem()}
	if got := tt.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the row's menu shows %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem(locales.FilesRename()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if e := a.Side.Files.Edit; e == nil || e.Op != files.EditRename || e.Path != "/tmp/demo/main.go" {
		t.Fatalf("Rename put %+v", a.Side.Files.Edit)
	}
	a.Side.Files.Edit = nil
	if err := tt.RightClick("src"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.FilesDeleteItem()); err != nil {
		t.Fatal(err)
	}
	if c := a.Confirm; c == nil || !c.Open || c.Title != locales.FilesDeleteFolderTitle("src") {
		t.Fatalf("Delete asked %+v", a.Confirm)
	}
	a.Confirm = nil
}

// A window too narrow for the panel beside the panes leaves it to them,
// kept open, which toggling opens anyway, until the window widens.
func TestPanelMakesRoom(t *testing.T) {
	a := testApp(t)
	a.Prefs.Side = sideFiles
	tt := ui.NewTester(a.view, 1280, 720)
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	settle()
	if a.Side.Crowded {
		t.Fatal("the window crowds the panel")
	}
	// The cards, as the panel shows beside them, come in from the sidebar.
	for i := 0; i < 20 && !tt.HasText("Split Right (⌘D)"); i++ {
		tt.Advance(time.Second)
		tt.Frame()
	}
	tt.SetSize(640, 720)
	settle()
	if !a.Side.Crowded || a.Prefs.Side != sideFiles || a.rightShown() {
		t.Fatalf("a narrow window left the panel crowded %v, shown %v, opened %q", a.Side.Crowded, a.rightShown(), a.Prefs.Side)
	}
	a.toggleSide("")
	settle()
	if !a.rightShown() || !a.Side.Forced {
		t.Fatal("toggling didn't show the panel in a narrow window")
	}
	// Room again, then narrow again, hides it.
	tt.SetSize(1290, 720)
	settle()
	if !a.rightShown() {
		t.Fatal("a wide window hid the panel")
	}
	a.showSide(sideInfo)
	tt.SetSize(640, 720)
	settle()
	if a.rightShown() {
		t.Error("narrowing the window again kept the panel")
	}
}

// filePaneApp is an app whose session has a file pane showing text, and a
// host that records the saves, which it refuses once blocked. The window
// takes the app's updates as they come, and draws after them, as its loop
// does.
func filePaneApp(t *testing.T, text string) (*App, *proto.Session, *proto.Pane, *updQueue, *ui.Tester, *atomic.Bool, func() []proto.FSWriteParams) {
	t.Helper()
	a := testApp(t)
	s := &a.St.Sessions[0]
	var blocked atomic.Bool
	var mu sync.Mutex
	var written []proto.FSWriteParams
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		if method != "fs.write" {
			return nil, errors.New("unexpected method " + method)
		}
		var p proto.FSWriteParams
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if blocked.Load() {
			return nil, errors.New("no room on the host")
		}
		mu.Lock()
		written = append(written, p)
		mu.Unlock()
		return nil, nil
	})
	t.Cleanup(stop)
	a.Local().Client = cl
	// The file pane alone, as the session's only pane.
	p := &proto.Pane{ID: "f", Dir: "/tmp", Status: proto.Idle, Progress: -1, File: "/tmp/demo/notes.md"}
	s.Panes = []proto.Pane{*p}
	s.Layout, s.Focus, a.Focus[s.ID] = nil, p.ID, p.ID
	q := &updQueue{}
	a.updHook = q
	tt := ui.NewTester(a.view, 1280, 720)
	f := a.filePaneFor(p)
	// The read never comes, as the test's host does not answer it: the
	// test's text does.
	f.Read, f.Busy = true, true
	tt.Frame()
	q.settle()
	b := editor.NewBuffer(text)
	b.SetLanguage(editor.LanguageFor("notes.md"))
	f.St, f.Busy, f.Err = &editor.State{Buffer: b}, false, ""
	f.Shown(text)
	writes := func() []proto.FSWriteParams {
		mu.Lock()
		defer mu.Unlock()
		return append([]proto.FSWriteParams(nil), written...)
	}
	return a, s, p, q, tt, &blocked, writes
}

// pump draws a frame, then runs and draws each update that is due.
func pump(q *updQueue, tt *ui.Tester) {
	tt.Frame()
	for i := 0; i < 200; i++ {
		fn, ok := q.take(5 * time.Millisecond)
		if !ok {
			break
		}
		fn()
		tt.Frame()
	}
}

// waitFrames draws frames and runs their updates until cond holds.
func waitFrames(q *updQueue, tt *ui.Tester, cond func() bool) {
	for i := 0; i < 100 && !cond(); i++ {
		pump(q, tt)
	}
}

// A file pane shows the file in an editor the user changes, whose title
// wears a dot while its text is unsaved, and whose Save button, Command-S
// and Control-S write the text to the host.
func TestFilePaneEdits(t *testing.T) {
	a, s, p, q, tt, _, writes := filePaneApp(t, "one\n")
	f := a.filePaneFor(p)
	if f.St.ReadOnly {
		t.Error("the file's text is read only")
	}
	if !tt.HasText("demo") {
		t.Fatalf("no title for the session's file pane; texts %q", tt.Texts())
	}
	// The editor takes the keys from the frame that shows it.
	f.St.Buffer.Edit(editor.Edit{Start: len("one\n"), End: len("one\n"), Text: "two\n"})
	tt.Frame()
	tt.Frame()
	if f.St.Buffer.String() != "one\ntwo\n" {
		t.Fatalf("the editor holds %q", f.St.Buffer.String())
	}
	if !f.Modified() || !tt.HasText("demo •") {
		t.Fatalf("no dot after the unsaved file's name; texts %q", tt.Texts())
	}
	// The Save button writes the text and marks it saved.
	if err := tt.Click(locales.FilePaneSave()); err != nil {
		t.Fatalf("click save: %v", err)
	}
	waitFrames(q, tt, func() bool { return len(writes()) > 0 && !f.Modified() })
	if w := writes(); len(w) != 1 || w[0].Path != "/tmp/demo/notes.md" || string(w[0].Data) != "one\ntwo\n" {
		t.Fatalf("the Save button wrote %+v", w)
	}
	if tt.HasText("demo •") {
		t.Fatalf("the saved text is still unsaved; texts %q", tt.Texts())
	}
	// Command-S saves too, and saved text writes nothing.
	f.St.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "three\n"})
	pump(q, tt)
	tt.Key(ui.Cmd, ui.KeyS)
	waitFrames(q, tt, func() bool { return len(writes()) > 1 && !f.Modified() })
	if w := writes(); len(w) != 2 || string(w[1].Data) != "three\none\ntwo\n" {
		t.Fatalf("Command-S wrote %+v", w)
	}
	tt.Key(ui.Cmd, ui.KeyS)
	pump(q, tt)
	if w := writes(); len(w) != 2 {
		t.Errorf("a save of saved text wrote %+v", w)
	}
	// A pane the user is not in saves nothing.
	f2 := &proto.Pane{ID: "g", Dir: "/tmp", Status: proto.Idle, Progress: -1, File: "/tmp/demo/other.md"}
	s.Panes = []proto.Pane{*p, *f2}
	s.Layout = &proto.Layout{Row: true, Ratio: 0.5, A: &proto.Layout{Pane: p.ID}, B: &proto.Layout{Pane: f2.ID}}
	s.Focus = p.ID
	a.Focus[s.ID] = f2.ID
	f.St.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "five\n"})
	if a.FileSaves(s, p) {
		t.Error("a save came from the file pane the user is not in")
	}
}

// A save the host refuses says so, and leaves the text unsaved.
func TestFilePaneSaveRefused(t *testing.T) {
	a, _, p, q, tt, blocked, writes := filePaneApp(t, "one\n")
	f := a.filePaneFor(p)
	blocked.Store(true)
	f.St.Buffer.Edit(editor.Edit{Start: 0, End: len("one\n"), Text: "five\n"})
	// The frames come, but the window's updates wait, as a window queues
	// them until the frame that asks comes: no frame edits the text here.
	tt.Frame()
	tt.Frame()
	if err := tt.Click(locales.FilePaneSave()); err != nil {
		t.Fatalf("click save: %v", err)
	}
	for i := 0; i < 100 && a.PendingToast == ""; i++ {
		fn, ok := q.take(50 * time.Millisecond)
		if !ok {
			continue
		}
		fn()
	}
	want := locales.FilePaneSaveFailed("notes.md", "no room on the host")
	if a.PendingToast != want {
		t.Errorf("the refused save said %q, want %q", a.PendingToast, want)
	}
	if len(writes()) != 0 || !f.Modified() {
		t.Errorf("the refused save wrote %+v, and left Modified %v", writes(), f.Modified())
	}
}
