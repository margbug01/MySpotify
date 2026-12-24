package player

import (
	"slices"
	"testing"
	"time"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// Reaching the end and skipping by hand cue the same song for different reasons.
func TestCueOnAdvance(t *testing.T) {
	p := New(func(func()) {})
	queue := []spotify.Track{{ID: "first"}, {ID: "next"}}
	var automatic []bool
	p.Cued = func(tr spotify.Track, auto bool) {
		if tr.ID != "next" || p.Ready() {
			t.Fatalf("cue %q, ready %v", tr.ID, p.Ready())
		}
		automatic = append(automatic, auto)
	}
	// Stop at cue, without fetching media or lyrics.
	prepare := func() {
		p.Cue(queue)
		p.cooling = true
		p.ahead.id, p.ahead.lines = "next", []lyrics.Line{{}}
	}
	prepare()
	p.ended()
	prepare()
	p.Next()
	prepare()
	p.playing, p.crossfade = true, 3
	p.upNext.id, p.upNext.m, p.upNext.at = "next", &spotify.Media{}, time.Now()
	p.nearEnd()
	prepare()
	p.Control = func(action string, value any) bool {
		if action != "advance" {
			return false
		}
		p.ApplyConnect(queue[1], 0, false)
		return true
	}
	p.ended()
	if !slices.Equal(automatic, []bool{true, false, true, true}) {
		t.Fatalf("end, skip, crossfade, Connect: %v", automatic)
	}
}

// Waiting for more radio songs preserves whether the last one ended or was skipped.
func TestCueAfterRadioWait(t *testing.T) {
	for _, skip := range []bool{true, false} {
		p := New(func(func()) {})
		p.Cue([]spotify.Track{{ID: "seed"}})
		p.cooling = true
		p.ahead.id, p.ahead.lines = "next", []lyrics.Line{{}}
		var feed func([]spotify.Track)
		p.AttachRadio("radio", func(got func([]spotify.Track)) { feed = got })
		if skip {
			p.Next()
		} else {
			p.ended()
		}
		cued := false
		p.Cued = func(tr spotify.Track, auto bool) { cued = tr.ID == "next" && auto != skip }
		feed([]spotify.Track{{ID: "next"}})
		if !cued {
			t.Fatalf("wrong cue after waiting for radio, skip %v", skip)
		}
	}
}
