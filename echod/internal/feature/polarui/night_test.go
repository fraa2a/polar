package polarui

import (
	"testing"
	"time"
)

func TestHourText(t *testing.T) {
	for m, want := range map[int]string{0: "00:00", 390: "06:30", 1320: "22:00", 1439: "23:59"} {
		if got := hourText(m); got != want {
			t.Errorf("hourText(%d) = %q, want %q", m, got, want)
		}
	}
}

func TestNightOut(t *testing.T) {
	if (night{}).out() {
		t.Error("no night puts the screen out")
	}
	if !(night{active: true, dark: true}).out() {
		t.Error("a dark night with no touch should be out")
	}
	if (night{active: true, dark: true, lit: true}).out() {
		t.Error("a touched dark night is lit")
	}
	if (night{active: true}).key() == (night{active: true, lit: true}).key() {
		t.Error("lit and out must differ, or the backlight is never set again")
	}
}

func TestNightRaw(t *testing.T) {
	if nightRaw(1) >= 4 || nightRaw(10) > 20 {
		t.Errorf("night levels should sit under the day's floor of 4 at the bottom and stay dim: %d..%d", nightRaw(1), nightRaw(10))
	}
}

func TestNightWakeIsShort(t *testing.T) {
	if nightWake > time.Minute {
		t.Error("a touch should not keep a night screen lit for long")
	}
}
