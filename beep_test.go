package beeep

import (
	"testing"
)

func TestBeep(t *testing.T) {
	desktopTest(t)

	if err := Beep(DefaultFreq, DefaultDuration); err != nil {
		t.Error(err)
	}
}
