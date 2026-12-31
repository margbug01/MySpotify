package player

import (
	"testing"
	"vinyl/internal/spotify"
)

// Sleeping at a track boundary precedes both Connect advance and single-track repeat.
func TestStopAfterTrack(t *testing.T) {
	for _, mode := range []RepeatMode{RepeatOff, RepeatOne} {
		p := New(func(func()) {})
		p.Cue([]spotify.Track{{ID: "first"}, {ID: "next"}})
		p.out = &connectTestOutput{paused: true}
		p.playing = true
		p.repeat = mode
		p.Control = func(action string, _ any) bool { t.Errorf("unexpected %s", action); return true }
		p.StopAfterTrack = true
		p.ended()
		if p.Playing() || p.StopAfterTrack || p.Current().ID != "first" || p.repeat != mode || len(p.order) != 2 || p.queue[p.order[1]].ID != "next" {
			t.Fatalf("did not stop in place with repeat %v", mode)
		}
	}
}
