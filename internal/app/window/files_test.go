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
	"hyla/internal/ui/paints"
	"hyla/locales"
)

// The Files tab is the worktree's tree, a folder listed as it unfolds,
// without .git; a click on a file opens it in the viewer, as its text in
// an editor, which follows the file until the user changes its text.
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
	if fv.St.ReadOnly {
		t.Error("the file's text is read only")
	}
	shot(t, tt, "side-files")

	// The file changing changes the text in place.
	st := fv.St
	showText(fv, "package internal\n\n// Auth signs in.\nfunc Auth() {}\n")
	if fv.St != st || fv.St.Buffer.String() != "package internal\n\n// Auth signs in.\nfunc Auth() {}\n" {
		t.Error("the file's text didn't change in place")
	}

	// Text the user changed stays as they left it as the file changes,
	// and its name wears a dot.
	paints.ReplaceText(fv.St.Buffer, "edited by the user\n")
	tt.Frame()
	showText(fv, "package internal\n\n// Changed on disk.\nfunc Auth() {}\n")
	tt.Frame()
	if got := fv.St.Buffer.String(); got != "edited by the user\n" {
		t.Errorf("the file's text replaced the user's, %q", got)
	}
	if !tt.HasText("auth.go •") {
		t.Errorf("no dot after the unsaved file's name; texts %q", tt.Texts())
	}
	// A save marks it saved, and the file's text shows again. A saved
	// buffer keeps its text until the save's answer marks the
	// text of the file it holds saved, so a text typed before the frame
	// drew its editor makes way for the file's once the text is what was
	// saved.
	fv.St.Buffer.Edit(editor.Edit{Start: 0, End: len(fv.St.Buffer.String()), Text: "package internal\n\n// Changed on disk.\nfunc Auth() {}\n"})
	fv.St.Buffer.MarkSaved()
	showText(fv, "package internal\n\n// Changed on disk.\nfunc Auth() {}\n")
	if got := fv.St.Buffer.String(); got != "package internal\n\n// Changed on disk.\nfunc Auth() {}\n" {
		t.Errorf("a saved file's text didn't follow the file, %q", got)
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

// The viewer edits a file's text, its name wears a dot while it is
// unsaved, and its Save button, or Command-S, writes the text to the
// host, which says what a refused save said.
func TestFilesSaves(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	g := &proto.GitInfo{Root: "/tmp/demo", Branch: "main", Default: "main"}
	s.Panes[0].Git, s.Panes[1].Git = g, g
	a.Prefs.Side = sideFiles
	a.Prefs.SideWidth = 640
	pane := s.Panes[0].ID
	fv := &files.View{Pane: pane, Path: "/tmp/demo/notes.md", Rel: "notes.md", Open: true, Fetched: time.Now()}
	a.Side.Files.Views = map[string]*files.View{s.ID: fv}
	showText(fv, "one\n")
	// The host records the saves, and refuses them while blocked.
	var blocked atomic.Bool
	var mu sync.Mutex
	var written []proto.FSWriteParams
	host := func(method string, raw json.RawMessage) (any, error) {
		if method != "fs.write" {
			return nil, errors.New("unexpected method " + method)
		}
		var p proto.FSWriteParams
		err := json.Unmarshal(raw, &p)
		mu.Lock()
		written = append(written, p)
		mu.Unlock()
		return nil, err
	}
	var hostCalls int
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		mu.Lock()
		hostCalls++
		mu.Unlock()
		if method == "fs.write" && blocked.Load() {
			return nil, errors.New("no room on the host")
		}
		return host(method, raw)
	})
	defer stop()
	a.Local().Client = cl
	writes := func() []proto.FSWriteParams {
		mu.Lock()
		defer mu.Unlock()
		return append([]proto.FSWriteParams(nil), written...)
	}
	// The window takes the app's updates as they come, and draws after
	// them, as its loop does.
	q := &updQueue{}
	a.updHook = q
	tt := ui.NewTester(a.view, 1600, 720)
	// pump draws a frame, then runs and draws each update that is due.
	pump := func() {
		t.Helper()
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
	// drawFrames draws frames that run the updates it turns up, as one
	// answer's frame, which it queued, calls for.
	drawFrames := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			tt.Frame()
			if fn, ok := q.take(20 * time.Millisecond); ok {
				fn()
			}
		}
	}
	wait := func(want int) {
		t.Helper()
		for i := 0; i < 200; i++ {
			pump()
			// A save with its answer and its frame behind it leaves no
			// save on its way.
			if w := writes(); len(w) >= want && !fv.Saving {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%d saves of %d came, saving %v", len(writes()), want, fv.Saving)
	}
	tt.Frame()
	if !tt.HasText("notes.md") || tt.HasText("notes.md •") {
		t.Fatalf("a saved file's name wears a dot; texts %q", tt.Texts())
	}

	// A key typed as Type types before the frame gave the editor its
	// focus, which drops it; the frame after types after that, into the
	// text.
	tt.Type("one")
	tt.Frame()
	if got := fv.St.Buffer.String(); got != "oneone\n" {
		t.Fatalf("typing gave %q", got)
	}
	if !tt.HasText("notes.md •") {
		t.Fatalf("no dot after the edited file's name; texts %q", tt.Texts())
	}
	if err := tt.Click(locales.FilesSave()); err != nil {
		t.Fatal(err)
	}
	wait(1)
	for fv.St.Buffer.Modified() || tt.HasText("notes.md •") {
		time.Sleep(5 * time.Millisecond)
		pump()
	}
	if fv.St.Buffer.Modified() || tt.HasText("notes.md •") {
		t.Fatalf("the saved file is unsaved still; texts %q", tt.Texts())
	}
	if w := writes(); w[0].Path != "/tmp/demo/notes.md" || string(w[0].Data) != "oneone\n" {
		t.Fatalf("Save wrote %v", w)
	}
	if fv.St.Buffer.Modified() || tt.HasText("notes.md •") {
		t.Errorf("the saved file is unsaved still; texts %q", tt.Texts())
	}
	// A saved file has no Save button, and a save of it writes nothing.
	if err := tt.Click(locales.FilesSave()); err == nil {
		t.Error("a saved file shows a Save button")
	}
	files.Save(a, fv)
	if w := writes(); len(w) != 1 {
		t.Errorf("a saved file wrote again, %v", w)
	}

	// Command-S saves too, from the editor; then Control-S.
	drawFrames(2)
	paints.ReplaceText(fv.St.Buffer, "three\n")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	wait(2)
	if w := writes(); string(w[1].Data) != "three\n" || fv.St.Buffer.Modified() {
		t.Fatalf("Command-S wrote %v, unsaved %v", w, fv.St.Buffer.Modified())
	}
	drawFrames(2)
	paints.ReplaceText(fv.St.Buffer, "four\n")
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyS)
	tt.Frame()
	wait(3)
	if w := writes(); string(w[2].Data) != "four\n" || fv.St.Buffer.Modified() {
		t.Fatalf("Control-S wrote %v, unsaved %v", w, fv.St.Buffer.Modified())
	}
	// The save of the key before comes back before the next text, which
	// saves from a text the buffer holds now and marks saved later; so
	// does the one of the text before it.
	wait(3)
}

// The viewer says what the host said when it refused a save, and keeps
// the text unsaved.
func TestFilesSavesRefused(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	g := &proto.GitInfo{Root: "/tmp/demo", Branch: "main", Default: "main"}
	s.Panes[0].Git, s.Panes[1].Git = g, g
	a.Prefs.Side = sideFiles
	a.Prefs.SideWidth = 640
	fv := &files.View{Pane: s.Panes[0].ID, Path: "/tmp/demo/notes.md", Rel: "notes.md", Open: true, Fetched: time.Now()}
	a.Side.Files.Views = map[string]*files.View{s.ID: fv}
	showText(fv, "one\n")
	paints.ReplaceText(fv.St.Buffer, "five\n")
	var mu sync.Mutex
	var written []proto.FSWriteParams
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		if method != "fs.write" {
			return nil, errors.New("unexpected method " + method)
		}
		var p proto.FSWriteParams
		_ = json.Unmarshal(raw, &p)
		mu.Lock()
		written = append(written, p)
		mu.Unlock()
		return nil, errors.New("no room on the host")
	})
	defer stop()
	a.Local().Client = cl
	q := &updQueue{}
	a.updHook = q
	tt := ui.NewTester(a.view, 1600, 720)
	tt.Frame()
	files.Save(a, fv)
	for i := 0; i < 400 && a.PendingToast == ""; i++ {
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
		if fn, ok := q.take(20 * time.Millisecond); ok {
			fn()
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(written) != 1 || string(written[0].Data) != "five\n" {
		t.Fatalf("a refused save wrote %v", written)
	}
	if msg, ok := a.TakeToast(); !ok || msg != locales.FilesSaveFailed("notes.md", "no room on the host") {
		t.Errorf("a refused save said %q", msg)
	}
	if !fv.St.Buffer.Modified() {
		t.Error("a refused save marked the file saved")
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
