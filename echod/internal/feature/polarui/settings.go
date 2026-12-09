package polarui

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/alarm"
	"github.com/HuskerMinion/techo5/echod/internal/feature/firstrun"
	"github.com/HuskerMinion/techo5/echod/internal/feature/media"
	"github.com/HuskerMinion/techo5/echod/internal/feature/mute"
	"github.com/HuskerMinion/techo5/echod/internal/feature/security"
	"github.com/HuskerMinion/techo5/echod/internal/feature/timezone"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
	"github.com/HuskerMinion/techo5/echod/internal/lib/wake"
)

// The parts of a settings row a tap can land on (settings.slint).
const (
	partMinus = 1
	partPlus  = 2
)

const brightnessStep = 10

type settingsState struct {
	open   bool
	cat    int
	picker string // the row whose choices are up
}

type settingsRow struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Sub      string   `json:"sub"`
	Kind     string   `json:"kind"` // "value", "toggle", "stepper", "choice", "button" or "danger"
	Value    string   `json:"value"`
	On       bool     `json:"on"`
	Button   string   `json:"button"`
	Days     uint8    `json:"days"`
	Swatches []string `json:"swatches"`
	RowTap   bool     `json:"row_tap"`
	Locked   bool     `json:"locked"`
}

type settingsAction struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Danger bool   `json:"danger"`
}

type settingsOption struct {
	Label  string `json:"label"`
	Ground string `json:"ground"`
	Accent string `json:"accent"`
}

type settingsMessage struct {
	Type       string           `json:"type"`
	Categories []string         `json:"categories"`
	Cat        int              `json:"cat"`
	Title      string           `json:"title"`
	Blurb      string           `json:"blurb"`
	Note       string           `json:"note"`
	Actions    []settingsAction `json:"actions"`
	Rows       []settingsRow    `json:"rows"`
	Picker     string           `json:"picker"`
	Options    []settingsOption `json:"options"`
	Chosen     int              `json:"chosen"`
}

// setting is one line of the settings, with what a tap on it does.
type setting struct {
	id, label, sub, kind, value string
	button                      string // what a "button" row's button says
	on                          bool
	press                       func(part int)
	choices                     []string // what a "choice" row offers
	chosen                      int
	choose                      func(i int)
}

func categories() []string {
	return []string{word("General", "Generali"), word("Display", "Schermo"), word("Sound", "Audio"), word("About", "Informazioni")}
}

func (u *UI) openSettings() {
	u.afterPIN(func() {
		u.mu.Lock()
		u.settings = settingsState{open: true}
		u.opened.name = ""
		u.mu.Unlock()
		u.wake()
	})
}

func (u *UI) closeSettings() {
	u.mu.Lock()
	u.settings = settingsState{}
	u.mu.Unlock()
	security.Relock()
}

func (u *UI) settingsUp() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.settings.open
}

func percent(share float64) string { return strconv.Itoa(int(share*100+0.5)) + "%" }

func step(part int) int {
	switch part {
	case partMinus:
		return -1
	case partPlus:
		return 1
	}
	return 0
}

func saved(err error) {
	if err != nil {
		warn("saving a setting failed", err)
	}
}

func choiceRow(id, label string, choices []string, chosen int, choose func(int)) setting {
	value := ""
	if chosen >= 0 && chosen < len(choices) {
		value = choices[chosen]
	}
	return setting{id: id, label: label, kind: "choice", value: value, choices: choices, chosen: chosen, choose: choose}
}

func (u *UI) displaySettings() []setting {
	u.mu.Lock()
	pct, auto := u.ceiling, u.autoOn
	u.mu.Unlock()

	answers := []int{0, 10, 20, -1}
	answerNames := []string{word("5 seconds", "5 secondi"), word("10 seconds", "10 secondi"), word("20 seconds", "20 secondi"), word("Until tapped", "Fino al tocco")}
	answer := 0
	for i, seconds := range answers {
		if config.Get().Screen.AnswerSeconds == seconds {
			answer = i
		}
	}
	rows := []setting{
		{id: "brightness", label: word("Brightness", "Luminosità"), kind: "stepper", value: strconv.Itoa(pct) + "%",
			press: func(part int) { u.apply(true, pct+step(part)*brightnessStep, true) }},
		{id: "auto", label: word("Auto brightness", "Luminosità automatica"), kind: "toggle", on: auto,
			press: func(int) { u.setAuto(!auto, true) }},
		{id: "clock24", label: word("24-hour clock", "Orologio a 24 ore"), kind: "toggle", on: config.Get().Screen.Clock24,
			press: func(int) { saved(firstrun.SetClock24(!config.Get().Screen.Clock24)) }},
		choiceRow("answer", word("Answer stays", "La risposta resta"), answerNames, answer,
			func(i int) { saved(config.Set().Screen().AnswerSeconds(answers[i])) }),
		{id: "off", label: word("Screen off", "Spegni schermo"), sub: word("A touch wakes it", "Un tocco lo riaccende"), kind: "button",
			button: word("Turn off", "Spegni"),
			press:  func(int) { u.closeSettings(); u.apply(false, pct, true) }},
	}
	rows = append(rows, u.nightSettings()...)
	return append(rows, u.nightNowRow())
}

// wakeThresholdStep is how far a tap on the threshold moves it.
const wakeThresholdStep = 0.05

// wakeSettings are the wake word and how sure the device has to be before it wakes to it.
func (u *UI) wakeSettings() []setting {
	var ids, names []string
	for _, m := range wake.Lib().Ours() {
		ids = append(ids, m.ID)
		names = append(names, cmp.Or(m.Phrase, m.ID))
	}
	current := config.Get().Wake.Slot(0)
	chosen := slices.Index(ids, current.ID)
	row := choiceRow("wake_word", word("Wake word", "Parola di attivazione"), names, chosen, func(i int) {
		id := ids[i]
		safe.Go("wake word from the screen", func() { voice.Get().ChooseWakeWord(id) })
	})
	if chosen < 0 {
		row.value = word("None", "Nessuna")
	}
	threshold := current.Threshold
	return []setting{row, {id: "wake_threshold", label: word("Wake threshold", "Soglia di attivazione"),
		sub:  word("Higher: fewer false wakes. Lower: it wakes more easily", "Più alta: meno attivazioni a vuoto. Più bassa: si attiva più facilmente"),
		kind: "stepper", value: strconv.Itoa(int(threshold*100+0.5)) + "%",
		press: func(part int) {
			next := math.Round((threshold+float64(step(part))*wakeThresholdStep)*100) / 100
			wakeword.Get().SetThreshold(0, min(max(next, config.MinWakeThreshold), 0.99))
		}}}
}

func (u *UI) soundSettings() []setting {
	muted, _ := mute.Get().Muted()
	sounds := speaker.AlarmSounds()
	sound := 0
	for i, name := range sounds {
		if name == alarm.Get().Sound() {
			sound = i
		}
	}
	snooze := config.Get().Alarms.Snooze()
	return append([]setting{
		{id: "volume", label: "Volume", kind: "stepper", value: percent(float64(media.Get().Volume()) / media.VolumeSteps),
			press: func(part int) { media.Get().Adjust(step(part)) }},
		{id: "mic", label: word("Microphone", "Microfono"), kind: "toggle", on: !muted,
			press: func(int) { mute.Get().Set(!muted) }},
		choiceRow("alarm_sound", word("Alarm sound", "Suono sveglia"), sounds, sound,
			func(i int) { alarm.Get().SetSound(sounds[i], true) }),
		{id: "snooze", label: word("Snooze", "Posticipa"), kind: "stepper", value: strconv.Itoa(snooze) + " min",
			press: func(part int) { alarm.Get().SetSnooze(max(snooze+step(part), 1)) }},
	}, u.wakeSettings()...)
}

func (u *UI) generalSettings() []setting {
	codes := []string{"en", "it"}
	language := 0
	if lang() == "it" {
		language = 1
	}
	zone := -1
	for i, z := range timezone.Common {
		if z == timezone.Get().Current() {
			zone = i
		}
	}
	zones := choiceRow("zone", word("Time zone", "Fuso orario"), timezone.Common, zone,
		func(i int) { saved(timezone.Get().Choose(timezone.Common[i])) })
	zones.value = timezone.Get().Current()
	return []setting{
		choiceRow("language", word("Language", "Lingua"), []string{"English", "Italiano"}, language,
			func(i int) { saved(config.Set().Screen().Language(codes[i])) }),
		zones,
		{id: "wifi", label: "Wi-Fi", kind: "button", button: word("Choose", "Scegli"), press: func(int) { u.closeSettings(); u.open("wifi") }},
		u.webSetting(),
		{id: "place", label: word("Weather location", "Posizione del meteo"), kind: "button",
			sub:    cmp.Or(config.Get().Home.Place.Name, word("Not set", "Non impostata")),
			button: word("Set", "Imposta"),
			press:  func(int) { u.closeSettings(); u.askPlace("") }},
	}
}

func (u *UI) aboutSettings() []setting {
	u.mu.Lock()
	status := u.wifi.status
	u.mu.Unlock()
	value := func(id, label, v string) setting { return setting{id: id, label: label, kind: "value", value: v} }
	rows := []setting{value("version", word("Version", "Versione"), layout.Version)}
	rows = append(rows, u.updateRows()...)
	return append(rows,
		value("name", word("Name", "Nome"), config.Get().Device.Name),
		value("network", "Wi-Fi", status.SSID),
		value("address", word("Address", "Indirizzo"), status.Address),
		value("licence", word("Licences", "Licenze"), "MIT, Slint GPLv3"),
	)
}

func (u *UI) settingRows(cat int) []setting {
	switch cat {
	case 1:
		return u.displaySettings()
	case 2:
		return u.soundSettings()
	case 3:
		return u.aboutSettings()
	}
	return u.generalSettings()
}

func (u *UI) settingsMessage() settingsMessage {
	u.mu.Lock()
	s := u.settings
	u.mu.Unlock()
	names := categories()
	m := settingsMessage{Type: "settings", Categories: names, Cat: s.cat, Title: names[s.cat], Chosen: -1,
		Actions: []settingsAction{}, Rows: []settingsRow{}, Options: []settingsOption{}}
	for _, r := range u.settingRows(s.cat) {
		row := settingsRow{ID: r.id, Label: r.label, Sub: r.sub, Kind: r.kind, Value: r.value, On: r.on, Swatches: []string{}}
		if r.kind == "button" {
			row.Button = r.button
			if row.Button == "" {
				row.Button = word("Open", "Apri")
			}
		}
		m.Rows = append(m.Rows, row)
		if s.picker == r.id {
			m.Picker, m.Chosen = r.label, r.chosen
			for _, label := range r.choices {
				m.Options = append(m.Options, settingsOption{Label: label})
			}
		}
	}
	return m
}

func (u *UI) settingsTap(c command) {
	u.mu.Lock()
	s := u.settings
	u.mu.Unlock()
	find := func(id string) (setting, bool) {
		for _, r := range u.settingRows(s.cat) {
			if r.id == id {
				return r, true
			}
		}
		return setting{}, false
	}
	set := func(cat int, picker string) {
		u.mu.Lock()
		u.settings.cat, u.settings.picker = cat, picker
		u.mu.Unlock()
	}
	switch c.Target {
	case "done":
		u.closeSettings()
	case "category":
		if c.Cat >= 0 && c.Cat < len(categories()) {
			set(c.Cat, "")
		}
		if c.Cat == 3 {
			u.wifiScan()
		}
	case "dismiss":
		set(s.cat, "")
	case "option":
		if r, ok := find(s.picker); ok && c.Opt >= 0 && c.Opt < len(r.choices) {
			r.choose(c.Opt)
		}
		set(s.cat, "")
	case "row":
		r, ok := find(c.ID)
		switch {
		case !ok:
		case r.kind == "choice":
			set(s.cat, r.id)
		case r.press != nil:
			r.press(c.Part)
		}
	}
}
