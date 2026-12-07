package assistant

import (
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/lavalink"
)

func TestCloseMatches(t *testing.T) {
	found := []lavalink.Track{
		{Title: "Younger", Author: "Someone"},
		{Title: "Ooh!", Author: "Another"},
		{Title: "XAN", Author: "Youngest Moonstar"},
		{Title: "XAN (Official Video)", Author: "Youngest Moonstar"},
	}
	got := closeMatches("XAN Youngest Moonstar", found)
	if len(got) != 2 || got[0].Title != "XAN" {
		t.Fatalf("matches = %v, want the two XAN songs, the first first", got)
	}
	if got := closeMatches("Bohemian Rhapsody Queen", found); len(got) != 0 {
		t.Fatalf("an unrelated query matched %v", got)
	}
	if got := closeMatches("la canzone", found); len(got) != len(found) {
		t.Fatalf("a query of filler words kept %d of %d", len(got), len(found))
	}
}

func TestNoMatchSaid(t *testing.T) {
	said := noMatchSaid("XAN", []lavalink.Track{{Title: "Younger", Author: "Someone"}})
	if !strings.Contains(said, "nothing was played") || !strings.Contains(said, `"Younger" by "Someone"`) {
		t.Fatalf("said = %q", said)
	}
}

func TestMisheardNames(t *testing.T) {
	songs := []lavalink.Track{{Title: "Nuovo Mondo", Author: "Tha Supreme"}, {Title: "Younger", Author: "Someone"}}
	if got := closeMatches("Nuovo Mondo Da Supreme", songs); len(got) != 1 || got[0].Author != "Tha Supreme" {
		t.Fatalf("a name said Da Supreme found %v", got)
	}
	if got := closeMatches("Nuovo Mondo Suprime", songs); len(got) != 1 {
		t.Fatalf("a name misheard by a letter found %v", got)
	}
	if got := closeMatches("Youngest", songs[1:]); len(got) != 0 {
		t.Fatalf("a different word matched: %v", got)
	}
}
