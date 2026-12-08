// Package sound is the chime Hyla rings when an agent finishes its turn,
// as Rex does: two notes, a fourth apart, that fade as they ring.
package sound

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// chimeRate is the rate the chime is made at.
const chimeRate = 32000

// chime is the sound, made once.
var chime = sync.OnceValue(func() *audio.Sound {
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
})

// note is a sine at freq, with a faint second harmonic that gives it a
// chime's brightness rather than a flute's.
func note(t, freq float64) float64 {
	return math.Sin(2*math.Pi*freq*t) + 0.18*math.Sin(2*math.Pi*2*freq*t)
}

// Play rings the chime. It stops at once on machines without audio.
func Play() { chime().Play() }

// Test rings the chime as Play does, for the settings' test button.
func Test() { Play() }

// Duration is how long the chime rings.
func Duration() time.Duration { return chime().Duration() }
