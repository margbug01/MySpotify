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

// Creating an output used to count the wait before sound and every buffering gap.
func TestHearingPageEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		posted := make(chan func(), 8)
		p := New(func(fn func()) { posted <- fn })
		p.Cue([]spotify.Track{{ID: "a", Duration: 60000}})
		p.Web = &Web{cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
		p.playing = true
		var sounding bool
		p.SoundChanged = func(_ time.Time, running bool) { sounding = running }
		p.Changed = func() { sounding = p.Sounding() }
		cues := 0
		p.Cued = func(spotify.Track, bool) { cues++ }
		p.open(p.gen, &spotify.Media{Duration: time.Minute}, nil)
		out := p.out.(*webOut)
		if sounding || !p.Ready() {
			t.Fatal("heard a page that had not started")
		}
		out.event("playing", 0, "", 0)
		next(t, posted)
		if !sounding {
			t.Fatal("missed first sound")
		}
		out.event("waiting", time.Second, "", 0)
		next(t, posted)
		if sounding {
			t.Fatal("heard buffering")
		}
		out.event("playing", time.Second, "", 0)
		next(t, posted)
		p.Seek(0)
		if sounding {
			t.Fatal("heard a seek")
		}
		next(t, posted) // the seek timer posts back to the player thread
		out.event("playing", 0, "", 0)
		next(t, posted)
		if !sounding || cues != 0 {
			t.Fatalf("seek: sounding %v, %d new plays", sounding, cues)
		}
		p.ahead.id, p.ahead.lines = "a", []lyrics.Line{{}}
		p.cooling = true // stop the retry after cue, before any media lookup
		p.again(time.Second, "offline")
		next(t, posted)
		if cues != 0 {
			t.Fatal("a retry began a new play")
		}
		out.event("playing", time.Second, "", 0)
		next(t, posted)
		if sounding {
			t.Fatal("heard stale output")
		}
	})
}

// A busy player thread used to count the time between waiting and playing as sound.
func TestHearingDelayedEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		posted := make(chan func(), 8)
		p := New(func(fn func()) { posted <- fn })
		p.Cue([]spotify.Track{{ID: "a", Duration: 60000}})
		p.Web = &Web{cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
		p.playing = true
		var since time.Time
		var heard time.Duration
		p.SoundChanged = func(at time.Time, running bool) {
			if !since.IsZero() {
				heard += at.Sub(since)
				since = time.Time{}
			}
			if running {
				since = at
			}
		}
		p.open(p.gen, &spotify.Media{Duration: time.Minute}, nil)
		out := p.out.(*webOut)
		out.event("playing", 0, "", 0)
		next(t, posted)
		out.event("time", time.Second, "", 0)
		time.Sleep(29 * time.Second)
		out.event("waiting", 29*time.Second, "", 0)
		time.Sleep(2 * time.Second)
		out.event("playing", 29*time.Second, "", 0)
		time.Sleep(500 * time.Millisecond)
		next(t, posted)
		p.stop()
		if heard != 29500*time.Millisecond {
			t.Fatalf("heard %v including a stall", heard)
		}
	})
}

// A cue during crossfade must keep routing sound from the old output through its actual end.
func TestHearingOverlap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		posted := make(chan func(), 8)
		p := New(func(fn func()) { posted <- fn })
		p.Cue([]spotify.Track{{ID: "a", Duration: 60000}})
		p.Web = &Web{cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
		p.playing = true
		var fading bool
		var ends []time.Time
		p.SoundChanged = func(time.Time, bool) {}
		p.Fading = func() { fading = true }
		p.FadeChanged = func(at time.Time, running, done bool) {
			if !fading || running {
				t.Fatal("sound routed to the wrong output")
			}
			if done {
				ends = append(ends, at)
			}
		}
		p.open(p.gen, &spotify.Media{Duration: time.Minute}, nil)
		old := p.out.(*webOut)
		old.event("playing", 50*time.Second, "", 0)
		old.event("time", 51*time.Second, "", 0)
		next(t, posted)
		p.crossing = 10 * time.Second
		p.stop()
		p.gen++
		time.Sleep(10 * time.Second)
		end := time.Now()
		old.event("faded", time.Minute, "", 0)
		time.Sleep(2 * time.Second) // the close timer also fires, without a second end
		next(t, posted)
		if len(ends) != 1 || !ends[0].Equal(end) {
			t.Fatalf("fade ended %v, want once at %v", ends, end)
		}
	})
}

// Reusing a decoder used to merge a repeat or adjacent queue entry with the previous play.
func TestHearingSameOutput(t *testing.T) {
	for _, kind := range []string{"repeat", "queue", "Connect"} {
		t.Run(kind, func(t *testing.T) {
			p := New(func(fn func()) { fn() })
			tr := spotify.Track{ID: "a", UID: "first", Duration: 60000}
			p.Cue([]spotify.Track{tr, {ID: "a", UID: "second", Queued: true, Duration: 60000}})
			out := &connectTestOutput{paused: true}
			p.out, p.playing = out, true
			p.fade.attach(out, 1)
			switch kind {
			case "repeat":
				p.repeat = RepeatOne
			case "Connect":
				p.Control = func(action string, _ any) bool {
					if action != "advance" {
						return false
					}
					p.ApplyConnect(tr, 0, false)
					return true
				}
			}
			var cues []spotify.Track
			p.Cued = func(tr spotify.Track, auto bool) {
				if !auto {
					t.Error("automatic pass reported as a selection")
				}
				cues = append(cues, tr)
			}
			if kind == "Connect" {
				p.playing = false
				p.ApplyConnect(tr, 0, true)
				if len(cues) != 0 {
					t.Fatal("Connect seek created a play")
				}
				p.playing = true
			}
			p.ended()
			if len(cues) != 1 || p.out != out || kind == "queue" && (!cues[0].Queued || p.Current().UID != "second") {
				t.Fatalf("cues: %+v, current: %+v", cues, p.Current())
			}
		})
	}
}
