package polarui

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/openmeteo"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// askPlace asks for a town or a postal code and keeps the first place found as where the device is, which
// is what the weather page shows. note says what was wrong with the last try.
func (u *UI) askPlace(note string) {
	u.ask(entryState{title: word("Weather location", "Posizione del meteo"), note: note, keys: "text", done: func(text string) {
		where := strings.TrimSpace(text)
		if where == "" {
			return
		}
		safe.Go("weather location from the screen", func() { u.savePlace(where) })
	}})
}

// savePlace looks where up (a bare five-digit number is a U.S. ZIP code, which would otherwise find the
// same number in other countries first), and asks again when there is nothing to keep.
func (u *UI) savePlace(where string) {
	country := ""
	if len(where) == 5 && strings.IndexFunc(where, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		country = "US"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	found, err := openmeteo.Find(ctx, where, country)
	if err != nil {
		warn("looking the weather location up failed", err)
		u.askPlace(word("Could not look it up: try again", "Ricerca non riuscita: riprova"))
		return
	}
	if len(found) == 0 {
		u.askPlace(word("No place found: try another name", "Nessun luogo trovato: prova un altro nome"))
		return
	}
	p := found[0]
	saved(config.Set().Home().Place(config.Place{Name: p.Name, Lat: p.Lat, Lon: p.Lon, Country: p.Country}))
	home.Get().Poke()
	u.wake()
}
