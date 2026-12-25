package window

import (
	"hyla/internal/app/petspot"
	uisettings "hyla/internal/ui/settings"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"hyla/internal/actions"
	"hyla/internal/pets"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/petme"
	"hyla/locales"
)

// The pet follows the most urgent session: one waiting beats any number
// of failures, which beat finishes, which beat work.
func TestPetMood(t *testing.T) {
	a := testApp(t)
	a.Pet.LastActive = time.Now()
	s := &a.St.Sessions[0]
	cases := []struct {
		name   string
		status proto.Status
		unread bool
		want   petme.Mood
	}{
		{"idle", proto.Idle, false, petme.Idle},
		{"working", proto.Working, false, petme.Working},
		{"done", proto.Idle, true, petme.Done},
		{"done exited", proto.Exited, true, petme.Done},
		{"failed", proto.Failed, true, petme.Failed},
		{"waiting", proto.Waiting, true, petme.Waiting},
	}
	for _, c := range cases {
		s.Status, s.Unread = c.status, c.unread
		if got, _ := petme.MoodNow(a.St.Sessions, a.Pet.LastActive, time.Now()); got != c.want {
			t.Errorf("%s: mood %v, want %v", c.name, got, c.want)
		}
	}
	// A session that needs the user counts.
	s.Status, s.Unread = proto.Waiting, true
	a.St.Sessions = append(a.St.Sessions, proto.Session{ID: "s2", Project: "p1"})
	a.St.Sessions[1].Status, a.St.Sessions[1].Unread = proto.Waiting, true
	if got, n := petme.MoodNow(a.St.Sessions, a.Pet.LastActive, time.Now()); got != petme.Waiting || n != 2 {
		t.Errorf("two waiting: %v, %d", got, n)
	}
}

// Each mood is the Codex app's row for it: at its desk at work, waiting as
// it waits, a failure failing, a finish jumping, and at rest, or asleep,
// idle.
func TestPetSetState(t *testing.T) {
	a := testApp(t)
	cases := []struct {
		mood petme.Mood
		want pets.State
	}{
		{petme.Idle, pets.Idle},
		{petme.Working, pets.Working},
		{petme.Waiting, pets.Waiting},
		{petme.Done, pets.Jump},
		{petme.Failed, pets.Fail},
		{petme.Asleep, pets.Idle},
	}
	for _, c := range cases {
		if got, _ := petme.StateAt(a, c.mood, time.Now()); got != c.want {
			t.Errorf("mood %v: state %v, want %v", c.mood, got, c.want)
		}
	}
}

// A pat on a Codex pet shows its wave for a while, even while a mood shows
// itself, and then the mood is back.
func TestPetClickWaves(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	a.Pet.Since, a.Pet.LastActive = now, now
	if got, _ := petme.StateAt(a, petme.Idle, now); got != pets.Idle {
		t.Fatalf("at rest %v, want idle", got)
	}
	petme.Petted(a, now, petme.Idle)
	if got, since := petme.StateAt(a, petme.Idle, now); got != pets.Wave || !since.Equal(now) {
		t.Errorf("a pat shows %v since %v, want the wave", got, since)
	}
	if got, _ := petme.StateAt(a, petme.Working, now); got != pets.Wave {
		t.Errorf("a pat while working shows %v, want the wave", got)
	}
	if got, _ := petme.StateAt(a, petme.Idle, now.Add(petme.Pat)); got != pets.Idle {
		t.Errorf("after the wave %v, want idle", got)
	}
}

// All calm for long enough, and the pet dozes; work wakes it.
func TestPetDozes(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	a.Pet.LastActive = now.Add(-petme.Doze - time.Second)
	if got, _ := petme.MoodNow(a.St.Sessions, a.Pet.LastActive, now); got != petme.Asleep {
		t.Fatalf("mood %v, want asleep", got)
	}
	a.St.Sessions[0].Status = proto.Working
	petme.Note(a, now)
	if got, _ := petme.MoodNow(a.St.Sessions, a.Pet.LastActive, now); got != petme.Working {
		t.Errorf("work woke it to %v", got)
	}
}

// The pet stands over the window's top edge where the screen leaves room
// for it, at the left, center or right, and otherwise hangs from the
// window's top edge, inside.
func TestPetSpot(t *testing.T) {
	a := testApp(t)
	// The room a Codex pet takes above the edge at its default size: 1.5
	// times the Codex app's 82 DIPs, and a little.
	a.settingsIn.PetSize = settings.DefaultPetSize
	setH := petme.BodyH(a)
	if setH != 123+8 {
		t.Fatalf("petme.BodyH = %v, want %d", setH, 131)
	}
	for _, size := range []float32{0.5, 1, 1.5, 2, 3} {
		a.settingsIn.PetSize = size
		if h := petme.BodyH(a); h != float32(math.Round(float64(82*size)))+8 {
			t.Errorf("size %v: petme.BodyH = %v", size, h)
		}
	}
	work := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	main := mygo.Rectangle{X: 100, Y: 300, Width: 1000, Height: 700}
	for _, c := range []struct {
		offset float32
		x      int
	}{{0.5, 540}, {0.25, 290}, {0, 40}} {
		r, bottom := petspot.Spot(main, work, c.offset, setH, 0)
		// Its window runs from its feet's line on the edge down to the
		// speech's top at 181.
		if bottom || r.Y != 181 || r.Height != 143 || r.X != c.x {
			t.Errorf("offset %v: %+v bottom %v, want x %d", c.offset, r, bottom, c.x)
		}
	}
	// Little room above: the speech gives way, the Codex pet still stands
	// on the edge, its feet on it, and as wide as a pet its size is. edge
	// is the main window's top where what is above it is just setH.
	edge := work.Y + int(setH) - petspot.Perch
	for _, c := range []struct {
		name   string
		mainY  int
		bottom bool
		y      int
		height int
	}{
		// Its window shows all of the pet, as tall as it stands above the
		// edge.
		{"little room", edge + 1, false, 26, 143},
		{"enough", edge, false, 25, 143},
		// No room for a Codex pet, or the window's top off the screen: it
		// stands inside the window at its bottom edge, as tall as it stands
		// above the edge, so that the whole of it shows.
		{"no room", edge - 1, true, edge - 1 + 700 - int(setH) - petspot.Perch, int(setH) + petspot.Perch},
		{"half on", 13, true, 13 + 700 - int(setH) - petspot.Perch, int(setH) + petspot.Perch},
	} {
		main.Y = c.mainY
		got, bottom := petspot.Spot(main, work, 0.5, setH, 0)
		if bottom != c.bottom || got.Height != c.height || got.Y != c.y {
			t.Errorf("%s at %d: %+v bottom %v, want y %d height %d bottom %v", c.name, c.mainY, got, bottom, c.y, c.height, c.bottom)
		}
	}
	// A frog, or a small Codex pet, stands inside a window at its bottom,
	// as tall as the frog shows there: a window at the screen's top leaves
	// no room for its hands above it. Its window shows the frog below the
	// edge: its bottom left there at 607.
	main.Y = 25
	got, bottom := petspot.Spot(main, work, 0.5, 87, 0)
	if !bottom || got.Height != petspot.H || got.Y != 607 {
		t.Errorf("inside: %+v bottom %v, want y 607", got, bottom)
	}
	// The room a pet's frame leaves empty above its art goes under the
	// screen: it stands on the edge where the frame alone no longer fits.
	// Its window starts at the menu bar, its bottom staying where the pet
	// stands.
	main.Y = edge - 24
	got, bottom = petspot.Spot(main, work, 0.5, setH, 24)
	if bottom || got.Y != work.Y || got.Height != int(setH)+petspot.Perch-24 {
		t.Errorf("a pet with room above its art: %+v bottom %v", got, bottom)
	}
	main.Y = edge - 25
	if _, bottom := petspot.Spot(main, work, 0.5, setH, 24); !bottom {
		t.Error("a pet whose art does not fit still stands above the edge")
	}
}

// A press on the frog pets it, even when it has nothing to jump to.
func TestPetClickWinks(t *testing.T) {
	a := testApp(t)
	a.Pet.Since, a.Pet.LastActive = time.Now(), time.Now()
	tt := newUITester(t, petme.Window(a), petspot.W, petspot.H)
	tt.Frame()
	tt.ClickAt(petspot.W/2, petspot.H-30)
	tt.Frame()
	if a.Pet.Wink.IsZero() {
		t.Fatal("a click on the frog did not pet it")
	}
}

// Without room for its speech, the frog still stands on the edge, and
// no half a bubble shows.
func TestPetShortWindow(t *testing.T) {
	a := testApp(t)
	a.St.Sessions[0].Status, a.St.Sessions[0].Unread = proto.Waiting, true
	a.Pet.Since, a.Pet.LastActive = time.Now(), time.Now()
	tt := newUITester(t, petme.Window(a), petspot.W, petspot.H-20)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "pet-perched-short")
	if tt.HasText("needs you") {
		t.Error("the speech shows in a window too short for it")
	}
}

// The frog's faces, for a look: HYLA_SHOTS=dir writes them.
func TestPetLooks(t *testing.T) {
	for _, c := range []struct {
		name   string
		mood   petme.Mood
		status proto.Status
		unread bool
		since  time.Duration
	}{
		{"idle", petme.Idle, proto.Idle, false, 900 * time.Millisecond},
		{"working", petme.Working, proto.Working, false, 900 * time.Millisecond},
		{"waiting", petme.Waiting, proto.Waiting, true, 900 * time.Millisecond},
		{"done", petme.Done, proto.Idle, true, 500 * time.Millisecond},
		{"failed", petme.Failed, proto.Failed, true, 250 * time.Millisecond},
		{"asleep", petme.Asleep, proto.Idle, false, 0},
	} {
		a := testApp(t)
		a.St.Sessions[0].Status, a.St.Sessions[0].Unread = c.status, c.unread
		a.Pet.LastActive = time.Now().Add(-c.since - time.Second)
		if c.mood == petme.Asleep {
			a.Pet.LastActive = time.Now().Add(-petme.Doze - 2*time.Second)
		}
		a.Pet.Since = time.Now().Add(-c.since)
		tt := newUITester(t, petme.Window(a), petspot.W, petspot.H)
		tt.Advance(c.since + 100*time.Millisecond)
		tt.Frame()
		shot(t, tt, "pet-"+c.name)
		if got, _ := petme.MoodNow(a.St.Sessions, a.Pet.LastActive, tt.Now()); c.mood != petme.Asleep && got != c.mood {
			t.Errorf("%s: mood %v", c.name, got)
		}
	}
}

// The Appearance page's switch, for a look: HYLA_SHOTS=dir writes it.
func TestPetSettingRow(t *testing.T) {
	a := testApp(t)
	a.Ss.Draft = map[string]string{}
	a.Ss.Page = "appearance"
	tt := newUITester(t, uisettings.View(a), 820, 640)
	tt.Frame()
	shot(t, tt, "settings-pet")
	if !tt.HasText(locales.SetPet()) || !tt.HasText(locales.SetPetSize()) {
		t.Errorf("the Appearance page does not offer the pet and its size; texts %q", tt.Texts())
	}
}

// The View action turns the frog on and off, under its shortcut.
func TestPetToggleAction(t *testing.T) {
	act, ok := actions.Find("pet.toggle")
	if !ok || actions.Keys(act, nil) == "" {
		t.Fatal("no pet.toggle action, or no shortcut for it")
	}
	a := testApp(t)
	if !a.settingsIn.Pet {
		t.Fatal("the pet starts off")
	}
	a.run("pet.toggle", nil)
	if a.settingsIn.Pet || a.Applied.Pet {
		t.Error("the action left the pet on")
	}
	a.run("pet.toggle", nil)
	if !a.settingsIn.Pet || !a.Applied.Pet {
		t.Error("the action did not turn the pet back on")
	}
}

// The action is in the command palette, found by what it does.
func TestPetToggleInPalette(t *testing.T) {
	a := testApp(t)
	tt := newUITester(t, a.testView, 1100, 640)
	a.OpenPalette()
	tt.Frame()
	tt.Type("frog")
	tt.Frame()
	if !tt.HasText(locales.ActionTogglePet()) {
		t.Errorf("frog finds no %q; texts %q", locales.ActionTogglePet(), tt.Texts())
	}
}

// A dream run puts the frog to sleep with the question it studies above its
// head, and without one it wakes.
func TestPetDreamQuestion(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	a.St.Sessions[0].Status, a.St.Sessions[0].Unread = proto.Idle, false
	a.St.Dream = &proto.DreamState{RunID: "fac_1", Question: "Hyla Dream / quality", Tasks: 2}
	a.Pet.LastActive, a.Pet.Since = now, now
	if got, _ := petme.MoodNow(a.St.Sessions, a.Pet.LastActive, now); got != petme.Idle {
		t.Fatalf("without a dream the sessions say %v, want idle", got)
	}
	tt := newUITester(t, petme.Window(a), petspot.W, petspot.H)
	tt.Frame()
	if !tt.HasText("Hyla Dream / quality") {
		t.Errorf("the sleeping frog does not show its dream question; texts %q", tt.Texts())
	}
	a.St.Dream = nil
	tt.Frame()
	if tt.HasText("Hyla Dream / quality") {
		t.Error("the dream question stays after the dream stopped")
	}
}
