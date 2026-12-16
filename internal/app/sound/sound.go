// Package sound is the chime Hyla rings when an agent finishes its turn,
// as Rex does. The user picks it in Settings: one of the system's sounds,
// which this machine converts as it first plays one, Hyla's own two notes,
// or a sound file of the user's (~/Library/Application Support/hyla/sounds).
package sound

import (
	"hyla/internal/appdir"

	"embed"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/audio"
)

// Choice is the sound Hyla rings: the name of a sound to pick in Settings.
// A built-in is one Hyla carries (redalert), system sounds are the ones
// macOS ships (/System/Library/Sounds), Hyla is Hyla's own, and user is the
// file of a sound the user put in Hyla's sounds folder, which Settings
// lists by its name.
type Choice struct {
	Builtin string // a built-in sound's file, without .wav
	System  string // a system sound's name, without .aiff
	User    string // a file in Hyla's sounds folder
}

// The built-in sounds, from Red Alert 2 (redalert/LICENSE), each for the
// state it names: the mission's end for a turn that ended, Kirov
// Reporting for a session that needs the user, EVA's nuclear warning for
// one that failed, and EVA's battle control coming online and standing
// down, a unit lost and a unit ready, for whichever state the user gives
// them.
//
//go:embed redalert/*.wav
var builtinFS embed.FS

var builtinSounds = []string{"mission-complete", "kirov-reporting", "nuclear-warning", "battle-control-online", "battle-control-terminated", "unit-lost", "unit-ready"}

// IsBuiltin tells a built-in sound's name, as Settings offers them.
func IsBuiltin(name string) bool { return slices.Contains(builtinSounds, name) }

// BuiltinSounds are the built-in sounds Settings offers.
func BuiltinSounds() []string { return slices.Clone(builtinSounds) }

// Hyla is the name Settings gives Hyla's own chime.
const Hyla = "Hyla"

// systemSounds are the sounds macOS ships: their files are .aiff, which
// this package converts as it first plays one.
var systemSounds = []string{"Basso", "Blow", "Bottle", "Frog", "Funk", "Glass", "Hero", "Morse", "Ping", "Pop", "Purr", "Sosumi", "Submarine", "Tink"}

// IsSystem tells a name of the sounds macOS ships, as Settings offers
// them: Hyla's own is not one, nor a user's.
func IsSystem(name string) bool { return slices.Contains(systemSounds, name) }

// SystemSounds are the sounds Settings offers, macOS's.
func SystemSounds() []string { return slices.Clone(systemSounds) }

// userExt is what a sound file of the user's may be named: the formats
// mygo's audio decodes, and what macOS converts to them.
var userExt = map[string]bool{".aiff": true, ".aif": true, ".aifc": true, ".wav": true, ".mp3": true, ".m4a": true, ".caf": true, ".flac": true, ".ogg": true}

// UserSounds are the names of the sounds in Hyla's sounds folder, as
// Settings offers them: each file's name without its extension.
func UserSounds() []string {
	dir := Dir()
	if dir == "" {
		return nil
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range es {
		if !e.IsDir() && userExt[strings.ToLower(filepath.Ext(e.Name()))] {
			names = append(names, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Dir is the folder of the user's sounds.
func Dir() string { return filepath.Join(appdir.Dir(), "sounds") }

// userFile is the file of a user's sound.
func userFile(name string) string {
	for _, ext := range []string{".aiff", ".aif", ".aifc", ".wav", ".mp3", ".m4a", ".caf", ".flac", ".ogg"} {
		if p := filepath.Join(Dir(), name+ext); fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Resolve returns the sound name picks: "" for none, as the chime is off.
func Resolve(name string) *Choice {
	switch {
	case name == "" || name == "none":
		return nil
	case name == Hyla:
		return &Choice{}
	case IsBuiltin(name):
		return &Choice{Builtin: name}
	case IsSystem(name):
		return &Choice{System: name}
	default:
		return &Choice{User: name}
	}
}

// sounds are the sounds played, by name: a system sound and a user's stay
// decoded once played, and Hyla's is made once.
var (
	mu     sync.Mutex
	sounds = map[string]*audio.Sound{}
)

// Names are the sounds Settings offers: none first, which the list shows
// without scrolling, then Hyla's own, the built-in ones and the
// system's.
func Names() []string {
	names := []string{"none", Hyla}
	names = append(names, BuiltinSounds()...)
	return append(names, SystemSounds()...)
}

// Play rings the sound named, as Settings names it. A sound that cannot be
// read rings nothing.
func Play(name string) {
	c := Resolve(name)
	if c == nil {
		return
	}
	s := c.sound()
	if s != nil {
		s.Play()
	}
}

// sound returns the sound to play, decoded once.
func (c Choice) sound() *audio.Sound {
	key := Hyla
	if c.Builtin != "" {
		key = "builtin:" + c.Builtin
	} else if c.System != "" {
		key = "system:" + c.System
	} else if c.User != "" {
		key = "user:" + c.User
	}
	mu.Lock()
	defer mu.Unlock()
	if s, ok := sounds[key]; ok {
		return s
	}
	var s *audio.Sound
	switch {
	case c.Builtin != "":
		if data, err := builtinFS.ReadFile("redalert/" + c.Builtin + ".wav"); err == nil {
			s, _ = audio.DecodeSound(data)
		}
	case c.System != "":
		s = decodeSystem(c.System)
	case c.User != "":
		if data, err := os.ReadFile(userFile(c.User)); err == nil {
			s, _ = audio.DecodeSound(data)
		}
	default:
		s = chime()
	}
	sounds[key] = s
	return s
}

// decodeSystem reads a sound macOS ships, converting it to WAV first, as
// the audio package has no AIFF decoder: afconvert makes it in a moment,
// once for each sound.
func decodeSystem(name string) *audio.Sound {
	if runtime.GOOS != "darwin" || !IsSystem(name) {
		return nil
	}
	src := filepath.Join("/System/Library/Sounds", name+".aiff")
	if !fileExists(src) {
		return nil
	}
	dir, err := os.MkdirTemp("", "hyla-sound")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	dst := filepath.Join(dir, "s.wav")
	if err := exec.Command("/usr/bin/afconvert", "-f", "WAVE", "-d", "LEI16", src, dst).Run(); err != nil {
		return nil
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		return nil
	}
	s, _ := audio.DecodeSound(data)
	return s
}

// chimeRate is the rate Hyla's chime is made at.
const chimeRate = 32000

// chime is Hyla's own sound: two notes, a fourth apart, that fade as they
// ring.
func chime() *audio.Sound {
	length := int(0.45 * chimeRate)
	samples := make([]float32, length)
	// The second note comes a little after the first, as a doorbell's.
	const second = 0.12
	for i := range samples {
		t := float64(i) / chimeRate
		// Each note decays as it rings, and ends without a click.
		fade := math.Min(1, t*200) * math.Min(1, (float64(length)-float64(i))/(0.02*chimeRate))
		v := note(t, 880) * math.Exp(-t*7) * 0.32
		if t >= second {
			ts := t - second
			v += note(ts, 880*4.0/3.0) * math.Exp(-ts*7) * 0.32
		}
		samples[i] = float32(v * fade)
	}
	return audio.NewSound(chimeRate, 1, samples)
}

// note is a sine at freq, with a faint second harmonic that gives it a
// chime's brightness rather than a flute's.
func note(t, freq float64) float64 {
	return math.Sin(2*math.Pi*freq*t) + 0.18*math.Sin(2*math.Pi*2*freq*t)
}
