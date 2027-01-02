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
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"hyla/internal/platform"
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
	h := a.HostOf(s.ID)
	fs := &a.Side.Files
	fs.Dirs = map[string]*files.DirList{
		filesKeyShim(h, "/tmp/demo"): {Entries: []proto.FSEntry{
			{Name: ".git", Dir: true}, {Name: "internal", Dir: true}, {Name: "main.go"},
		}},
		filesKeyShim(h, "/tmp/demo/internal"): {Entries: []proto.FSEntry{{Name: "auth.go"}}},
	}
	tt := newUITester(t, a.testView, 1280, 720)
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
	var splitsMu sync.Mutex
	var splits []proto.CreateParams
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		if method != "split" {
			return nil, errors.New("unexpected method " + method)
		}
		var p proto.CreateParams
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		splitsMu.Lock()
		splits = append(splits, p)
		splitsMu.Unlock()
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
	tt := ui.NewTester(a.testView, 1280, 720)
	tt.Frame()
	if !tt.HasText("logo.png") {
		t.Fatalf("no image in the viewer; texts %q", tt.Texts())
	}
	if fv.St != nil {
		t.Error("an image shows as text")
	}
	for i, id := range []string{"files-edit", "files-editor"} {
		if err := tt.Click(a.tip(map[string]string{"files-edit": locales.FilesOpenInPane(), "files-editor": locales.FilesOpenInEditor()}[id], id)); err != nil {
			t.Fatalf("click %s: %v", id, err)
		}
		// Each action launches its own RPC goroutine. Observe the first request
		// before the next click so their arrival order identifies the buttons.
		a.waitPump(t, 2*time.Second, func() bool {
			splitsMu.Lock()
			defer splitsMu.Unlock()
			return len(splits) >= i+1
		})
	}
	splitsMu.Lock()
	gotSplits := slices.Clone(splits)
	splitsMu.Unlock()
	if len(gotSplits) != 2 {
		t.Fatalf("the header split %d times, want 2", len(gotSplits))
	}
	if p := gotSplits[0]; p.Split != pane || p.File != "/tmp/demo/logo.png" || p.Direction != "right" {
		t.Errorf("a file pane split %+v", p)
	}
	if p := gotSplits[1]; p.Split != pane || len(p.Command) == 0 || p.File != "" {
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
	h := a.HostOf(s.ID)
	a.Side.Files.Dirs = map[string]*files.DirList{
		filesKeyShim(h, "/tmp/demo"): {Entries: []proto.FSEntry{{Name: "src", Dir: true}, {Name: "main.go"}}},
	}
	tt := newUITester(t, a.testView, 1280, 720)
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
		tt.Frame()
		tt.Advance(20 * time.Millisecond)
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
	deadline := time.Now().Add(2 * time.Second)
	for len(made) < 2 && time.Now().Before(deadline) {
		tt.Frame()
		runtime.Gosched()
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

	// Right-clicking a folder also includes "Reveal in Finder".
	if err := tt.RightClick("src"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want := []string{locales.FilesNewFile(), locales.FilesNewFolder(), "-", locales.FilesRename(), locales.FilesDeleteItem(), "-", locales.SessionRevealIn(platform.FileManager())}
	if got := tt.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the folder's menu shows %q, want %q", got, want)
	}

	// Rename puts the field in the row's place, and Delete asks first.
	if err := tt.RightClick("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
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
	tt := newUITester(t, a.testView, 1280, 720)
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
func filePaneApp(t *testing.T, text string) (*App, *proto.Pane, *queueLoop, *ui.Tester, *atomic.Bool, func() []proto.FSWriteParams) {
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
	q := newQueueLoop()
	a.loop = q
	tt := newUITester(t, a.testView, 1280, 720)

	// The file pane alone, as the session's only pane.
	p := &proto.Pane{ID: "f", Dir: "/tmp", Status: proto.Idle, Progress: -1, File: "/tmp/demo/notes.md"}
	s.Panes = []proto.Pane{*p}
	s.Layout, s.Focus, a.Focus[s.ID] = nil, p.ID, p.ID
	// An edit's frame is the one before an input's: a click's frame would
	// take the text typed before it, which is what the user sees.
	f := a.filePaneFor(p)
	// The read never comes, as the test's host does not answer it: the
	// test's text does.
	f.Read, f.Busy = true, true
	f.Host = a.Local()
	tt.Frame()
	b := editor.NewBuffer(text)
	b.SetLanguage(editor.LanguageFor("notes.md"))
	f.St, f.Busy, f.Err = &editor.State{Buffer: b}, false, ""
	f.Shown(text)
	// The frame that shows the editor gives it the keys.
	tt.Frame()
	writes := func() []proto.FSWriteParams {
		mu.Lock()
		defer mu.Unlock()
		return append([]proto.FSWriteParams(nil), written...)
	}
	return a, p, q, tt, &blocked, writes
}

// pump draws a frame, then runs and draws each update that is due.
func pump(q *queueLoop, tt *ui.Tester) {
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
func waitFrames(q *queueLoop, tt *ui.Tester, cond func() bool) {
	for i := 0; i < 100 && !cond(); i++ {
		pump(q, tt)
	}
	tt.Frame()
}

// A file pane shows the file in an editor the user types into, whose title
// wears a dot while its text is unsaved, and whose header shows a Save
// button then.
func TestFilePaneEdits(t *testing.T) {
	a, p, _, tt, _, _ := filePaneApp(t, "one\n")
	f := a.filePaneFor(p)
	if f.St.ReadOnly {
		t.Error("the file's text is read only")
	}
	if !tt.HasText("demo") {
		t.Fatalf("no title for the session's file pane; texts %q", tt.Texts())
	}
	// The editor takes the keys from the frame that shows it, and typing
	// changes the text, which the title says is unsaved.
	tt.Type("two\n")
	tt.Frame()
	if f.St.Buffer.String() != "two\none\n" {
		t.Fatalf("the editor holds %q", f.St.Buffer.String())
	}
	if !f.Modified() || !tt.HasText("demo •") {
		t.Fatalf("no dot after the unsaved file's name; texts %q", tt.Texts())
	}
	if !tt.HasText(locales.FilePaneSave()) {
		t.Fatalf("no Save button; texts %q", tt.Texts())
	}
}

// Opening a Markdown file from the Files panel still shows its read-only source
// code, while replacing the "Open in a File Pane" action with "Open in Markdown
// Editor" (and keeping "Open in a File Pane" for non-Markdown files).
func TestFilesMarkdownView(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	g := &proto.GitInfo{Root: "/tmp/demo", Branch: "main", Default: "main"}
	s.Panes[0].Git, s.Panes[1].Git = g, g
	a.Prefs.Side = sideFiles

	var mu sync.Mutex
	var splitFile string
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "fs.list":
			return proto.FSList{Entries: []proto.FSEntry{
				{Name: "README.md"}, {Name: "main.go"},
			}}, nil
		case "fs.stat":
			return proto.FSStat{Exists: true, Size: 24}, nil
		case "fs.read":
			return proto.FSRead{Data: []byte("# Hello Hyla\n\nBody copy.\n")}, nil
		case "split":
			var p proto.CreateParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			mu.Lock()
			splitFile = p.File
			mu.Unlock()
			return *s, nil
		default:
			return nil, nil
		}
	})
	defer stop()
	a.Local().Client = cl
	q := newQueueLoop()
	a.loop = q

	h := a.HostOf(s.ID)
	fs := &a.Side.Files
	fs.Dirs = map[string]*files.DirList{
		filesKeyShim(h, "/tmp/demo"): {Entries: []proto.FSEntry{
			{Name: "README.md"}, {Name: "main.go"},
		}},
	}
	tt := newUITester(t, a.testView, 1280, 720)
	tt.Frame()

	// Clicking README.md shows read-only source code in the Files panel.
	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fv := fs.Views[s.ID]
	if fv == nil || fv.Path != "/tmp/demo/README.md" {
		t.Fatalf("clicking README.md opened %+v", fv)
	}
	waitFrames(q, tt, func() bool { return fv.St != nil })
	tt.Frame()

	if !fv.St.ReadOnly {
		t.Fatalf("expected README.md in Files panel to be read-only source")
	}
	if fv.St.Buffer.String() != "# Hello Hyla\n\nBody copy.\n" {
		t.Fatalf("unexpected README.md source: %q", fv.St.Buffer.String())
	}
	if tt.Click(locales.FilesOpenInPane()) == nil {
		t.Fatalf("Markdown file should not use %q button", locales.FilesOpenInPane())
	}
	// Clicking "Open in Markdown Editor" opens README.md in a File Pane.
	if err := tt.Click(locales.FilesOpenInMarkdownEditor()); err != nil {
		t.Fatalf("click %q: %v", locales.FilesOpenInMarkdownEditor(), err)
	}
	waitFrames(q, tt, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return splitFile != ""
	})
	mu.Lock()
	gotSplit := splitFile
	mu.Unlock()
	if gotSplit != "/tmp/demo/README.md" {
		t.Fatalf("Open in Markdown Editor split file = %q, want /tmp/demo/README.md", gotSplit)
	}

	// Non-Markdown files still show "Open in a File Pane".
	fv.Open = false
	tt.Frame()
	if err := tt.Click("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fv = fs.Views[s.ID]
	waitFrames(q, tt, func() bool { return fv != nil && fv.St != nil })
	tt.Frame()
	if tt.Click(locales.FilesOpenInMarkdownEditor()) == nil {
		t.Fatalf("non-Markdown file should not show %q button", locales.FilesOpenInMarkdownEditor())
	}
}

// A File Pane opened for a Markdown file renders the dedicated Markdown editor
// with live preview, toolbar, dirty tracking, and fs.write saving.
func TestFilesMarkdownEditor(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	s.Panes = []proto.Pane{{ID: "p-md", Dir: "/tmp/demo", Status: proto.Idle, Progress: -1, File: "/tmp/demo/README.md"}}
	s.Layout, s.Focus, a.Focus[s.ID] = nil, "p-md", "p-md"

	var mu sync.Mutex
	var written []proto.FSWriteParams
	const initialMD = "# Hello Hyla\n\nBody copy.\n"
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "fs.stat":
			return proto.FSStat{Exists: true, Size: int64(len(initialMD))}, nil
		case "fs.read":
			return proto.FSRead{Data: []byte(initialMD)}, nil
		case "fs.write":
			var p proto.FSWriteParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			mu.Lock()
			written = append(written, p)
			mu.Unlock()
			return nil, nil
		default:
			return nil, nil
		}
	})
	defer stop()
	a.Local().Client = cl
	q := newQueueLoop()
	a.loop = q

	tt := newUITester(t, a.testView, 1280, 720)
	tt.Frame()
	f := a.filePaneFor(&s.Panes[0])
	waitFrames(q, tt, func() bool { return f.St != nil })
	tt.Frame()
	tt.Frame()

	if !tt.HasText("Split") || !tt.HasText("Source") || !tt.HasText("Preview") {
		t.Fatalf("Markdown editor UI missing in File Pane; texts %q", tt.Texts())
	}

	// Typing directly edits the shared File Pane buffer and marks it modified.
	tt.Type("> Draft\n\n")
	tt.Frame()
	wantText := "> Draft\n\n" + initialMD
	if got := f.St.Buffer.String(); got != wantText {
		t.Fatalf("buffer = %q, want %q", got, wantText)
	}
	if !f.Modified() {
		t.Fatalf("expected file pane to be marked modified")
	}
	if !tt.HasText("Modified") {
		t.Fatalf("status bar missing Modified indicator; texts %q", tt.Texts())
	}

	// Clicking Save in the Markdown editor toolbar persists via fs.write and clears the dirty indicator.
	if err := tt.Click("Save (⌘S)"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	waitFrames(q, tt, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(written) > 0 && !f.Modified()
	})
	mu.Lock()
	defer mu.Unlock()
	if len(written) != 1 {
		t.Fatalf("fs.write calls = %d, want 1 (modified=%v saving=%v saveErr=%q texts=%q)", len(written), f.Modified(), f.Saving, f.SaveErr, tt.Texts())
	}
	if written[0].Path != "/tmp/demo/README.md" || string(written[0].Data) != wantText {
		t.Errorf("fs.write wrote %+v, want %q", written[0], wantText)
	}
}

// For HTML files in the Files panel, "Open in the Host's Editor" is replaced
// by "Preview in Browser", which splits a browser pane at the file's file:// URL.
func TestFilesHTMLPreviewInBrowser(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	g := &proto.GitInfo{Root: "/tmp/demo", Branch: "main", Default: "main"}
	s.Panes[0].Git, s.Panes[1].Git = g, g
	a.Prefs.Side = sideFiles

	var mu sync.Mutex
	var splitURL string
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "fs.list":
			return proto.FSList{Entries: []proto.FSEntry{
				{Name: "index.html"}, {Name: "main.go"},
			}}, nil
		case "fs.stat":
			return proto.FSStat{Exists: true, Size: 32}, nil
		case "fs.read":
			return proto.FSRead{Data: []byte("<!doctype html><h1>Hi</h1>\n")}, nil
		case "split":
			var p proto.CreateParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			mu.Lock()
			splitURL = p.URL
			mu.Unlock()
			return *s, nil
		default:
			return nil, nil
		}
	})
	defer stop()
	a.Local().Client = cl
	q := newQueueLoop()
	a.loop = q

	h := a.HostOf(s.ID)
	fs := &a.Side.Files
	fs.Dirs = map[string]*files.DirList{
		filesKeyShim(h, "/tmp/demo"): {Entries: []proto.FSEntry{
			{Name: "index.html"}, {Name: "main.go"},
		}},
	}
	tt := newUITester(t, a.testView, 1280, 720)
	tt.Frame()

	// Clicking index.html shows read-only source code and "Preview in Browser".
	if err := tt.Click("index.html"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fv := fs.Views[s.ID]
	waitFrames(q, tt, func() bool { return fv != nil && fv.St != nil })
	tt.Frame()

	if tt.Click(locales.FilesOpenInEditor()) == nil {
		t.Fatalf("HTML file should not show %q button", locales.FilesOpenInEditor())
	}
	if err := tt.Click(locales.FilesPreviewInBrowser()); err != nil {
		t.Fatalf("click %q: %v", locales.FilesPreviewInBrowser(), err)
	}
	waitFrames(q, tt, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return splitURL != ""
	})
	mu.Lock()
	gotURL := splitURL
	mu.Unlock()
	if gotURL != "file:///tmp/demo/index.html" {
		t.Fatalf("Preview in Browser split URL = %q, want file:///tmp/demo/index.html", gotURL)
	}

	// Non-HTML files still show "Open in the Host's Editor".
	fv.Open = false
	tt.Frame()
	if err := tt.Click("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fv = fs.Views[s.ID]
	waitFrames(q, tt, func() bool { return fv != nil && fv.St != nil })
	tt.Frame()
	if tt.Click(locales.FilesPreviewInBrowser()) == nil {
		t.Fatalf("non-HTML file should not show %q button", locales.FilesPreviewInBrowser())
	}
}
