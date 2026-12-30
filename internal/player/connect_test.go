package player

import (
	"errors"
	"slices"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

type connectTestOutput struct {
	closed chan struct{}
	paused bool
}

func (o *connectTestOutput) Play()                   { o.paused = false }
func (o *connectTestOutput) Pause()                  { o.paused = true }
func (o *connectTestOutput) Playing() bool           { return !o.paused }
func (o *connectTestOutput) Seek(time.Duration)      {}
func (o *connectTestOutput) Position() time.Duration { return time.Second }
func (o *connectTestOutput) Duration() time.Duration { return time.Minute }
func (o *connectTestOutput) OnEnd(func()) func()     { return func() {} }
func (o *connectTestOutput) SetVolume(float64)       {}
func (o *connectTestOutput) Close()                  { close(o.closed) }

// Mirroring another device closes real audio and never asks for a local media source.
func TestConnectMirrorStopsLocalAudio(t *testing.T) {
	p := New(func(func()) {})
	track := spotify.Track{ID: "song", Name: "Song", Duration: 60000}
	p.Cue([]spotify.Track{track})
	output := &connectTestOutput{closed: make(chan struct{})}
	p.out = output
	p.fade.attach(output, 1)
	p.playing = true
	p.MirrorConnect(track, 12*time.Second, false)
	if !output.paused || !p.IsRemote() || p.Playing() || p.Position() != 12*time.Second {
		t.Fatal("mirror did not release local playback")
	}
	select {
	case <-output.closed:
	case <-time.After(time.Second):
		t.Fatal("old audio was not released")
	}
	first := p.out
	p.MirrorConnect(track, 15*time.Second, false)
	if p.out != first || p.Position() != 15*time.Second {
		t.Fatal("same track was unnecessarily reloaded")
	}
	p.StopConnect()
	if p.out != nil || p.Playing() {
		t.Fatal("stop retained remote output")
	}
}

// Spotify's next state being the same track, as when it repeats one, plays
// it again once it has ended: it went back to 0 and stayed there (#24).
func TestConnectSameTrackAfterEndPlaysAgain(t *testing.T) {
	p := New(func(func()) {})
	track := spotify.Track{ID: "song", Name: "Song", Duration: 60000}
	p.Cue([]spotify.Track{track})
	output := &connectTestOutput{closed: make(chan struct{}), paused: true}
	p.out = output
	p.fade.attach(output, 1)
	p.playing = true
	p.ApplyConnect(track, 0, false)
	if output.paused || !p.Playing() {
		t.Fatal("the repeated track did not play again")
	}
}

// Handled Connect actions must not mutate the local queue or restart local audio.
func TestConnectInterceptsControls(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "original"}})
	var actions []string
	p.Control = func(action string, value any) bool { actions = append(actions, action); return true }
	p.PlayQueue([]spotify.Track{{ID: "other"}}, 0)
	p.TogglePlay()
	p.Next()
	p.Prev()
	p.PrevTrack()
	p.Seek(time.Second)
	p.SetVolume(.4)
	p.ToggleShuffle()
	p.CycleRepeat()
	p.ended()
	if len(actions) != 10 || p.Current().ID != "original" || p.out != nil {
		t.Fatalf("controls escaped routing: %v", actions)
	}
}

// A Connect queue naming the artist of what plays tells the system and the
// app, once: the same names again do not.
func TestConnectQueueAnnouncesANamedArtist(t *testing.T) {
	p := New(func(func()) {})
	changed := 0
	p.Cue([]spotify.Track{{ID: "song", Name: "Song", Artists: []spotify.Artist{{ID: "spotify:artist:s"}}}})
	p.Changed = func() { changed++ }
	named := []spotify.Track{{ID: "song", Name: "Song", Artists: []spotify.Artist{{Name: "Singer"}}}}
	p.ConnectQueue(named, false)
	p.ConnectQueue(named, false)
	if p.Current().ArtistNames() != "Singer" || changed != 1 {
		t.Fatalf("artist %q, %d changes", p.Current().ArtistNames(), changed)
	}
}

// A radio started from the song playing, played through Spotify Connect, is
// given Spotify, the queue here left as Spotify says it: made here only,
// Spotify put the queue before back a moment later, the chip still saying
// the radio played (#76). Spotify playing on into the radio's songs keeps
// it, its queue here with it, and near its end the radio's new songs go to
// Spotify too, once;
// another song ends it.
func TestConnectRadioIsSpotifys(t *testing.T) {
	defer func(old func(string) (*spotify.Media, error)) { resolve = old }(resolve)
	resolve = func(string) (*spotify.Media, error) { return nil, errors.New("offline") }
	p := New(func(func()) {})
	seed, before := spotify.Track{ID: "seed"}, spotify.Track{ID: "before"}
	r1, r2, r3 := spotify.Track{ID: "r1"}, spotify.Track{ID: "r2"}, spotify.Track{ID: "r3"}
	p.Cue([]spotify.Track{seed, before})
	var asked [][]string
	p.Control = func(action string, value any) bool {
		if action != "upnext" {
			return false
		}
		var ids []string
		for _, t := range value.([]spotify.Track) {
			ids = append(ids, t.ID)
		}
		asked = append(asked, ids)
		return true
	}
	feeds := 0
	var feed func([]spotify.Track)
	p.RadioFrom("radio", []spotify.Track{seed, r1, r2}, func(got func([]spotify.Track)) { feeds++; feed = got })
	if len(asked) != 1 || !slices.Equal(asked[0], []string{"r1", "r2"}) || !slices.Equal(played(p), []string{"seed", "before"}) {
		t.Fatalf("Spotify asked %v, queue here %v; want the radio's songs after the seed asked, the queue left", asked, played(p))
	}
	// Spotify a step behind, then with the radio's queue, then on into it.
	p.ConnectQueue([]spotify.Track{seed, before}, true)
	p.ConnectQueue([]spotify.Track{seed, r1, r2}, true)
	if feeds != 0 {
		t.Fatalf("asked for more %d times two songs from the radio's end", feeds)
	}
	p.ApplyConnect(r1, 0, false)
	p.ConnectQueue([]spotify.Track{r1, r2}, true)
	if p.Radio() != "radio" || !slices.Equal(played(p), []string{"seed", "r1", "r2"}) {
		t.Fatalf("radio %q, queue %v, as Spotify played its next song", p.Radio(), played(p))
	}
	if feeds != 1 {
		t.Fatalf("asked for more %d times near the radio's end", feeds)
	}
	feed([]spotify.Track{r2, r3})
	p.ConnectQueue([]spotify.Track{r1, r2}, true)
	if len(asked) != 2 || !slices.Equal(asked[1], []string{"r2", "r3"}) || feeds != 1 {
		t.Fatalf("Spotify asked %v, the radio %d times; want r2 r3 once", asked, feeds)
	}
	p.ApplyConnect(spotify.Track{ID: "elsewhere"}, 0, false)
	if p.Radio() != "" {
		t.Fatal("another song played and the radio went on")
	}
}
