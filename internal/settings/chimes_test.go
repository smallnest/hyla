package settings

import "testing"

// A chime rings with its notification: one switch turns both on. A
// setting of an earlier Hyla, and one that turned the notification off,
// rings nothing, and keeps the sound it would ring.
func TestChimesFollowNotifications(t *testing.T) {
	var s Settings
	s.normalize()
	if w := s.Chimes.WhenDone; w.On || w.Sound != "Hyla" {
		t.Errorf("done, with no notification: %+v, want Hyla's chime, off", w)
	}
	s.NotifyWaiting, s.NotifyDone, s.NotifyFailed = true, true, false
	s.NotifySessionStart, s.NotifyTurnStart = true, true
	s.normalize()
	if w := s.Chimes.WhenSessionStart; !w.On || w.Sound != "Hyla" {
		t.Errorf("session start: %+v, want Hyla's chime", w)
	}
	if w := s.Chimes.WhenTurnStart; !w.On || w.Sound != "Hyla" {
		t.Errorf("turn start: %+v, want Hyla's chime", w)
	}
	if w := s.Chimes.WhenSessionClose; w.On {
		t.Errorf("session close, with no notification: %+v, want off", w)
	}
	if w := s.Chimes.WhenTurnEnd; w.On {
		t.Errorf("turn end, with no notification: %+v, want off", w)
	}
	if w := s.Chimes.WhenWaiting; !w.On || w.Sound != "Hyla" {
		t.Errorf("waiting: %+v, want Hyla's chime", w)
	}
	if w := s.Chimes.WhenFailed; w.On || w.Sound != "Hyla" {
		t.Errorf("failed: %+v, want Hyla's chime, off", w)
	}
	// A session that ends has no notification: its own switch, which a
	// chosen sound turns on and none turns off.
	if w := s.Chimes.WhenExited; w.On || w.Sound != "Hyla" {
		t.Errorf("exited: %+v, want Hyla's chime, off", w)
	}
	k := chimeSoundKey("x", "", func(s *Settings) *When { return &s.Chimes.WhenExited })
	if err := k.set(&s, []string{"Glass"}); err != nil || !s.Chimes.WhenExited.On || s.Chimes.WhenExited.Sound != "Glass" {
		t.Errorf("Glass: %+v", s.Chimes.WhenExited)
	}
	if err := k.set(&s, []string{"none"}); err != nil || s.Chimes.WhenExited.On {
		t.Errorf("none: %+v", s.Chimes.WhenExited)
	}
	// A sound chosen for a state stays its own, whatever it is on or off.
	if err := chimeSoundKey("y", "", func(s *Settings) *When { return &s.Chimes.WhenFailed }).set(&s, []string{"Glass"}); err != nil {
		t.Fatal(err)
	}
	s.normalize()
	if w := s.Chimes.WhenFailed; w.On || w.Sound != "Glass" {
		t.Errorf("failed, with its notification off: %+v", w)
	}
}
