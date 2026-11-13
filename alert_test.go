package beeep

import (
	"testing"
)

func TestAlert(t *testing.T) {
	desktopTest(t)

	for _, tt := range iconTests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Alert("Alert "+tt.name, "Message body", tt.icon); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestAlertUnsupportedIcon(t *testing.T) {
	for _, icon := range []any{42, nil, struct{}{}} {
		if err := Alert("Alert title", "Message body", icon); err == nil {
			t.Errorf("icon %T: expected error", icon)
		}
	}
}
