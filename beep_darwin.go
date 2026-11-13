//go:build darwin && !linux && !freebsd && !netbsd && !openbsd && !windows && !js

package beeep

import (
	"os"
	"time"

	"github.com/ebitengine/purego/objc"
)

const (
	userPreferredAlert = 0x1000
	beepTimeout        = 3 * time.Second
)

var (
	// DefaultFreq - frequency, in Hz, middle A
	DefaultFreq = 0.0
	// DefaultDuration - duration in milliseconds
	DefaultDuration = 0
)

// Beep beeps the PC speaker (https://en.wikipedia.org/wiki/PC_speaker).
//
// On macOS, this plays the system alert sound and will fall back to sending bell character.
func Beep(freq float64, duration int) error {
	if err := loadCocoa(); err != nil {
		_, err = os.Stdout.Write([]byte{7})
		return err
	}

	done := make(chan struct{})
	completion := objc.NewBlock(func(objc.Block) {
		close(done)
	})

	playAlertSound(userPreferredAlert, completion)

	select {
	case <-done:
		completion.Release()
	case <-time.After(beepTimeout):
	}

	return nil
}
