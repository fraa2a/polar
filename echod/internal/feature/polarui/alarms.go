package polarui

import (
	"slices"
	"strconv"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/alarm"
)

// alarmRow is one alarm on the screen's alarms page.
type alarmRow struct {
	ID     string `json:"id"`
	Hour   int    `json:"hour"`
	Minute int    `json:"minute"`
	Time   string `json:"time"`  // as the clock shows it, 12 or 24 hours
	Days   uint8  `json:"days"`  // bit 0 is Sunday; none is once
	Label  string `json:"label"` // its name, if it has one
	On     bool   `json:"on"`
	// Volume is how loud it rings, in steps; zero follows the ring volume.
	Volume int `json:"volume"`
}

// alarmsMessage is the alarms the screen's page lists, soonest time of day first.
type alarmsMessage struct {
	Type string     `json:"type"`
	List []alarmRow `json:"list"`
	// Ring is the volume an alarm with none of its own rings at, in steps; Steps is the top step.
	Ring  int `json:"ring"`
	Steps int `json:"steps"`
}

// pageAlarm is whether an alarm belongs on the page: one that rings, not a reminder, a silent
// automation's wake-up call or a light with no sound.
func pageAlarm(a config.Alarm) bool { return !a.Remind && !a.Silent && !a.LightOnly }

func (u *UI) alarmsMessage(now time.Time) alarmsMessage {
	m := alarmsMessage{Type: "alarms", List: []alarmRow{}, Steps: config.VolumeSteps,
		Ring: config.Get().Alarms.Ring(config.Get().Speaker.Daytime())}
	for _, a := range alarm.Get().View(now).Local {
		if !pageAlarm(a) {
			continue
		}
		m.List = append(m.List, alarmRow{ID: a.ID, Hour: a.Hour, Minute: a.Minute,
			Time: alarmName(a), Days: a.Days, Label: a.Label, On: a.On, Volume: a.Volume})
	}
	return m
}

func alarmName(a config.Alarm) string {
	return timeOfDay(time.Date(2000, 1, 1, a.Hour, a.Minute, 0, 0, time.Local))
}

// saveAlarm creates the alarm with no id, or changes the one that has it, to what the page sent. What the
// page does not show (its sound, wake light, what it wakes with) stays as it was.
func (u *UI) saveAlarm(c command) {
	if c.Hour < 0 || c.Hour > 23 || c.Minute < 0 || c.Minute > 59 {
		return
	}
	a := config.Alarm{ID: strconv.FormatInt(time.Now().UnixNano(), 36)}
	if i := slices.IndexFunc(config.Get().Alarms.List, func(x config.Alarm) bool { return x.ID == c.ID }); c.ID != "" && i >= 0 {
		a = config.Get().Alarms.List[i]
	}
	a.Hour, a.Minute, a.Days, a.On = c.Hour, c.Minute, uint8(c.Days&0x7f), c.On
	a.Volume = min(max(c.Volume, 0), config.VolumeSteps)
	saved(alarm.Get().Put(a))
	u.wake()
}

func (u *UI) deleteAlarm(id string) {
	saved(alarm.Get().Delete(id))
	u.wake()
}
