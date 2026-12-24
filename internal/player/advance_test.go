package player

import (
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// A cue distinguishes natural transitions from skips, including after an asynchronous radio refill.
func TestCueOnAdvance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := []spotify.Track{{ID: "first"}, {ID: "next"}}
		check := func(name string, wantAuto bool, advance func(*Player)) {
			t.Helper()
			p := New(func(func()) {})
			p.Cue(queue)
			// Stop at cue, without fetching media or lyrics.
			p.cooling = true
			p.ahead.id, p.ahead.lines = "next", []lyrics.Line{{}}
			cues := 0
			p.Cued = func(tr spotify.Track, auto bool) {
				cues++
				if tr.ID != "next" || p.Ready() || auto != wantAuto {
					t.Errorf("%s: cue %q, ready %v, automatic %v", name, tr.ID, p.Ready(), auto)
				}
			}
			advance(p)
			if cues != 1 {
				t.Errorf("%s: got %d cues, want one", name, cues)
			}
		}
		check("end", true, (*Player).ended)
		check("skip", false, (*Player).Next)
		check("crossfade", true, func(p *Player) {
			p.playing, p.crossfade = true, 3
			p.upNext.id, p.upNext.m, p.upNext.at = "next", &spotify.Media{}, time.Now()
			p.nearEnd()
		})
		check("Connect", true, func(p *Player) {
			p.Control = func(action string, _ any) bool {
				if action != "advance" {
					return false
				}
				p.ApplyConnect(queue[1], 0, false)
				return true
			}
			p.ended()
		})
		radio := func(p *Player, next func()) {
			p.Cue(queue[:1])
			var feed func([]spotify.Track)
			p.AttachRadio("radio", func(got func([]spotify.Track)) { feed = got })
			next()
			feed(queue[1:])
		}
		check("radio end", true, func(p *Player) { radio(p, p.ended) })
		check("radio skip", false, func(p *Player) { radio(p, p.Next) })
	})
}
