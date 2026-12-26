package app

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"time"
)

// normalizeLevels are the loudness normalizing can bring songs to, in
// LUFS, as Spotify's own apps do: the first, none.
var normalizeLevels = []struct {
	key, name string
	lufs      float64
}{
	{"", "关", 0},
	{"quiet", "安静", -19},
	{"normal", "正常", -14},
	{"loud", "响亮", -11},
}

// applyNormalize hands the player the loudness to bring songs to: only
// where the page hears what plays to measure it, as the equalizer needs to
// (eqHere).
func (a *app) applyNormalize() {
	target := 0.0
	if eqHere {
		for _, l := range normalizeLevels {
			if l.key == a.settings.Normalize {
				target = l.lufs
			}
		}
	}
	a.pl.SetNormalize(target)
}

// loudness keeps how loud the songs played were heard to be, in LUFS, by
// ID (loudness.json): played again, a song is at the level chosen from its
// start.
type loudness struct {
	of  map[string]float64
	due bool // a write of it is due
}

// typicalLoudness is the guess for a song never heard before while none
// has been: as loud as most are mastered now.
const typicalLoudness = -9.0

// loadLoudness reads the loudness of the songs heard, as last kept.
func loadLoudness() loudness {
	l := loudness{of: map[string]float64{}}
	if path, err := playedPath("loudness.json"); err == nil {
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &l.of)
		}
	}
	return l
}

// loudnessOf is how loud the song id was heard to be, else, not known, a
// guess: the middle of those heard.
func (a *app) loudnessOf(id string) (float64, bool) {
	if l, ok := a.loud.of[id]; ok {
		return l, true
	}
	if len(a.loud.of) == 0 {
		return typicalLoudness, false
	}
	heard := slices.Sorted(maps.Values(a.loud.of))
	return heard[len(heard)/2], false
}

// heardLoudness keeps how loud the page measured the song id, written down
// within half a minute: the page tells it every 15 seconds as it plays.
func (a *app) heardLoudness(id string, lufs float64) {
	if a.loud.of == nil {
		a.loud.of = map[string]float64{}
	}
	a.loud.of[id] = math.Round(lufs*10) / 10
	if a.loud.due {
		return
	}
	a.loud.due = true
	time.AfterFunc(30*time.Second, func() {
		a.post(func() {
			a.loud.due = false
			a.keepPlayed("loudness.json", a.loud.of)
		})
	})
}
