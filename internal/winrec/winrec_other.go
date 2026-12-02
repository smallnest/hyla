//go:build !darwin || ios

package winrec

import (
	"errors"
	"time"
)

// Recorder represents an active window recording session.
type Recorder struct{}

func supported() bool         { return false }
func hasPermission() bool     { return false }
func requestPermission() bool { return false }

func windowInfo(uintptr) (uint32, float64, error) {
	return 0, 0, errors.ErrUnsupported
}

func start(Options) (*Recorder, error) {
	return nil, errors.ErrUnsupported
}

func (r *Recorder) stop() (string, error) {
	return "", errors.ErrUnsupported
}

func (r *Recorder) outputPath() string     { return "" }
func (r *Recorder) elapsed() time.Duration { return 0 }
func (r *Recorder) hasMic() bool           { return false }
