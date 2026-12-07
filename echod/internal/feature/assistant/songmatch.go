package assistant

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/HuskerMinion/techo5/echod/internal/lib/lavalink"
)

// A search on YouTube answers with whatever is nearest, which for a title it does not know is a
// different song. For one song asked by name, a result is played only when its title and artist hold
// enough of the words that were asked for.

// matchShare is how much of the query's words a song must hold to be played as the one asked for.
const matchShare = 0.6

// leftOut are words that say nothing about which song is meant.
var leftOut = map[string]bool{
	"the": true, "a": true, "an": true, "by": true, "of": true, "and": true, "feat": true, "ft": true,
	"song": true, "official": true, "video": true, "audio": true, "lyrics": true,
	"di": true, "da": true, "il": true, "lo": true, "la": true, "le": true, "e": true,
	"canzone": true, "brano": true, "musica": true,
}

// songWords is the lower case words of s that can tell one song from another.
func songWords(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if !leftOut[w] {
			out = append(out, w)
		}
	}
	return out
}

// sameWord is whether a word of the query is one of the song's: equal, or inside it, as "xan" is in
// "xanax", when it is long enough not to be inside anything.
func sameWord(asked, have string) bool {
	if asked == have {
		return true
	}
	if len(asked) >= 4 && strings.Contains(have, asked) || len(have) >= 4 && strings.Contains(asked, have) {
		return true
	}
	// A name misheard by a letter or two, as "suprime" for "supreme": only for words long enough that
	// a different word is not that close to them.
	reach := 0
	switch n := min(len([]rune(asked)), len([]rune(have))); {
	case n >= 8:
		reach = 2
	case n >= 5:
		reach = 1
	}
	return reach > 0 && distance(asked, have) <= reach
}

// distance is the number of letters to change, add or take away to turn a into b.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			diagonal, row[j] = row[j], min(row[j]+1, row[j-1]+1, diagonal+cost)
		}
	}
	return row[len(y)]
}

// share is the part of the query's words that the song's title and artist hold, from 0 to 1. A query with
// no words to go by is held by every song.
func share(query string, song lavalink.Track) float64 {
	asked := songWords(query)
	if len(asked) == 0 {
		return 1
	}
	have := songWords(song.Title + " " + song.Author)
	found := 0
	for _, a := range asked {
		for _, h := range have {
			if sameWord(a, h) {
				found++
				break
			}
		}
	}
	return float64(found) / float64(len(asked))
}

// closeMatches is the songs that hold enough of the query's words, the best first and, among equals, in
// the order YouTube gave them.
func closeMatches(query string, songs []lavalink.Track) []lavalink.Track {
	type scored struct {
		song  lavalink.Track
		share float64
	}
	var kept []scored
	for _, s := range songs {
		if sh := share(query, s); sh >= matchShare {
			kept = append(kept, scored{s, sh})
		}
	}
	slices.SortStableFunc(kept, func(x, y scored) int { return cmp.Compare(y.share, x.share) })
	out := make([]lavalink.Track, len(kept))
	for i, k := range kept {
		out[i] = k.song
	}
	return out
}
