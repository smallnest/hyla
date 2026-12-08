package settings

import "testing"

// A setting of an earlier Hyla, with its chime and none of the states',
// rings for a finished turn, as it did.
func TestChimesOfAnEarlierSetting(t *testing.T) {
	var s Settings
	s.normalize()
	if w := s.Chimes.WhenDone; !w.On || w.Sound != "Hyla" {
		t.Errorf("done: %+v, want Hyla's chime", w)
	}
	if w := s.Chimes.WhenWaiting; w.On {
		t.Errorf("waiting rings: %+v", w)
	}
	// A chosen sound says its state is on; none says it is off.
	k := chimeSoundKey("x", "", func(s *Settings) *When { return &s.Chimes.WhenFailed })
	if err := k.set(&s, []string{"Glass"}); err != nil || !s.Chimes.WhenFailed.On || s.Chimes.WhenFailed.Sound != "Glass" {
		t.Errorf("Glass: %+v", s.Chimes.WhenFailed)
	}
	if err := k.set(&s, []string{"none"}); err != nil || s.Chimes.WhenFailed.On {
		t.Errorf("none: %+v", s.Chimes.WhenFailed)
	}
}
