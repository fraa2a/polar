package polarui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/alarm"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timer"
)

// Night mode. Through the night hours (Settings, Display) the screen is either dim, at a backlight of
// its own far under the day's lowest, or dark: the backlight out altogether, a touch lighting it, dim,
// for nightWake before it goes out again. An alarm or a timer that sounds ends it for as long as it
// does, and a voice turn lights a dark screen as it does by day.
const (
	// nightWake is how long a touch keeps a dark screen lit.
	nightWake = 20 * time.Second
	// defaultNight is the night's hours until somebody sets them.
	defaultNight = "22-7"
	// nightStep is how far a tap moves the start or the end of the night, in minutes.
	nightStep = 30
	// nightForcedMost is how long "Night now" lasts when there are no hours to end it.
	nightForcedMost = 10 * time.Hour
	// nightLevelDefault is the night brightness, 1 to 10, until it is set.
	nightLevelDefault = 3
)

// night is what the night asks of the screen at a moment.
type night struct {
	active bool // it is night, and nothing sounding ends it
	dark   bool // the mode is "dark"
	lit    bool // the backlight is on: always when dim, for a touch or a turn when dark
	level  int  // the night backlight, on the driver's 0..255 scale
}

// out is whether the night has the backlight out.
func (n night) out() bool { return n.active && !n.lit }

func (n night) key() string { return fmt.Sprint(n.active, n.dark, n.lit, n.level) }

// nightLevel is the night brightness, 1 to 10, as set.
func nightLevel() int {
	if l := config.Get().Screen.NightLightLevel; l >= 1 && l <= 10 {
		return l
	}
	return nightLevelDefault
}

// nightRaw is the backlight a night level means: 2 to 20 of the driver's 255, under the lowest the
// day's slider gives.
func nightRaw(level int) int { return level * 2 }

// nightHours is the night's hours as set, or the default ones.
func nightHours() string {
	if h := config.Get().Screen.Night; h != "" {
		if _, _, ok := config.ParseWindow(h); ok {
			return h
		}
	}
	return defaultNight
}

// nightAt is the night's say at now.
func (u *UI) nightAt(now time.Time) night {
	mode := config.Get().Screen.PolarNight
	u.mu.Lock()
	forced := now.Before(u.forcedUntil)
	touched := u.touched
	busy := u.voice.Phase != "" && u.voice.Phase != "idle"
	u.mu.Unlock()
	if mode == "" && !forced {
		return night{}
	}
	if mode == "" {
		mode = "dark"
	}
	if !forced && !config.InNights(nightHours(), "", now) {
		return night{}
	}
	if _, timing := timer.Get().RingingName(); timing || alarm.Get().Ringing() {
		return night{}
	}
	n := night{active: true, dark: mode == "dark", level: nightRaw(nightLevel())}
	n.lit = !n.dark || busy || now.Sub(touched) < nightWake
	return n
}

// nightWatch looks at the night, and sets the backlight again when what it asks has changed.
func (u *UI) nightWatch(now time.Time) {
	if key := u.nightAt(now).key(); key != u.nightKey {
		u.nightKey = key
		u.relight(true)
	}
}

// nightNow starts the night at once, or ends the one that was started so, and says whether it is on.
func (u *UI) nightNow() {
	now := time.Now()
	u.mu.Lock()
	if now.Before(u.forcedUntil) {
		u.forcedUntil = time.Time{}
	} else {
		// Until the hours' end, or for the most when there are none.
		u.forcedUntil = now.Add(nightForcedMost)
		if _, to, ok := config.ParseWindow(nightHours()); ok {
			end := time.Date(now.Year(), now.Month(), now.Day(), to/60, to%60, 0, 0, now.Location())
			if !end.After(now) {
				end = end.AddDate(0, 0, 1)
			}
			u.forcedUntil = end
		}
		// Touched a moment ago, so it does not go dark under the finger that asked for it.
		u.touched = now
	}
	u.mu.Unlock()
	u.relight(true)
	u.wake()
}

// nightForced is whether "Night now" is on.
func (u *UI) nightForced() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return time.Now().Before(u.forcedUntil)
}

// clockText is minutes since midnight as the settings show an hour: 22:30.
func hourText(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// moveNight moves the start (or the end, when end is set) of the night by one step in the direction of
// part, keeping the two apart.
func moveNight(end bool, part int) {
	from, to, ok := config.ParseWindow(nightHours())
	if !ok {
		return
	}
	const day = 24 * 60
	d := step(part) * nightStep
	nf, nt := from, to
	if end {
		nt = ((to+d)%day + day) % day
	} else {
		nf = ((from+d)%day + day) % day
	}
	if nf == nt {
		return
	}
	window := strconv.Itoa(nf/60) + ":" + fmt.Sprintf("%02d", nf%60) + "-" + strconv.Itoa(nt/60) + ":" + fmt.Sprintf("%02d", nt%60)
	saved(config.Set().Screen().Night(window))
}

// nightSettings are the night mode's rows in the display settings.
func (u *UI) nightSettings() []setting {
	modes := []string{"", "dim", "dark"}
	names := []string{word("Off", "No"), word("Dim", "Fioca"), word("Screen off", "Schermo spento")}
	chosen := 0
	for i, m := range modes {
		if config.Get().Screen.PolarNight == m {
			chosen = i
		}
	}
	rows := []setting{choiceRow("night", word("Night mode", "Modalità notte"), names, chosen, func(i int) {
		saved(config.Set().Screen().PolarNight(modes[i]))
		u.wake()
	})}
	if modes[chosen] == "" {
		return rows
	}
	from, to, _ := config.ParseWindow(nightHours())
	rows[0].sub = word("A touch lights the screen for a few seconds", "Un tocco accende lo schermo per qualche secondo")
	if modes[chosen] == "dim" {
		rows[0].sub = word("The screen stays on, very dim", "Lo schermo resta acceso, molto fioco")
	}
	rows = append(rows,
		setting{id: "night_from", label: word("Night starts", "La notte inizia"), kind: "stepper", value: hourText(from),
			press: func(part int) { moveNight(false, part); u.wake() }},
		setting{id: "night_to", label: word("Night ends", "La notte finisce"), kind: "stepper", value: hourText(to),
			press: func(part int) { moveNight(true, part); u.wake() }},
		setting{id: "night_level", label: word("Night brightness", "Luminosità di notte"), kind: "stepper", value: strconv.Itoa(nightLevel()) + "/10",
			press: func(part int) {
				saved(config.Set().Screen().NightLightLevel(min(max(nightLevel()+step(part), 1), 10)))
				u.relight(true)
				u.wake()
			}})
	return rows
}

// nightNowRow is the button that starts the night at once, or ends it.
func (u *UI) nightNowRow() setting {
	if u.nightForced() {
		return setting{id: "night_now", label: word("Night mode now", "Modalità notte adesso"), sub: word("On until the night ends", "Attiva fino alla fine della notte"),
			kind: "button", button: word("End", "Termina"), press: func(int) { u.nightNow() }}
	}
	return setting{id: "night_now", label: word("Night mode now", "Modalità notte adesso"), sub: word("Without waiting for the hours", "Senza aspettare l'orario"),
		kind: "button", button: word("Start", "Avvia"), press: func(int) { u.closeSettings(); u.nightNow() }}
}
