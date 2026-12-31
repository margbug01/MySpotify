package mobile

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/i18n"

	"vinyl/internal/connect"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// The phone's language determines the language Spotify receives, including regional variants.
func TestLanguage(t *testing.T) {
	defer SetLanguage(i18n.Locale())
	for tag, want := range map[string]string{
		"zh-Hans": "zh-CN", "zh-Hant": "zh-TW", "zh-Hant-HK": "zh-TW", "en-US": "en",
		"es-419": "es", "it": "it", "ja": "ja", "fr": "zh-CN",
	} {
		SetLanguage(tag)
		if got := l10n.Language(); got != want {
			t.Errorf("%s: got %s, want %s", tag, got, want)
		}
	}
}

// Songs cued here have no lyrics to look for: the search would go on past its
// test, over the network, as the next one starts the app anew.
func TestMain(m *testing.M) {
	player.SetLyricsFetcherForTest(func(spotify.Track) []lyrics.Line { return nil })
	os.Exit(m.Run())
}

// A widget tap controls the named speaker only while that speaker is active.
func TestWidgetControlsActiveSpeaker(t *testing.T) {
	dir = t.TempDir()
	setMe("listener")
	defer SignOut()
	s := &connect.State{Client: &spotify.Connect{ID: "phone"}, Observer: true, Receiver: true, Jobs: make(chan func() error, 4)}
	s.Cluster.Active = "speaker"
	old, command := phone.controller, connect.Command
	defer func() {
		loop.do(func() { phone.current, phone.controller = nil, old })
		connect.Command = command
	}()
	loop.do(func() {
		pl = player.New(loop.post)
		pl.MirrorConnect(spotify.Track{ID: "song", Duration: 180000}, 0, true)
		phone.current = s
		phone.controller = connect.Controller{Current: &phone.current, Player: pl}
	})
	var sent []string
	connect.Command = func(_ *spotify.Connect, target, action string, _ map[string]any) error {
		sent = append(sent, target+"/"+action)
		return nil
	}
	WidgetCommand("old speaker", "skip_next")
	WidgetCommand("speaker", "toggle")
	WidgetCommand("speaker", "skip_prev")
	WidgetCommand("speaker", "skip_next")
	for len(s.Jobs) > 0 {
		if err := (<-s.Jobs)(); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(sent, []string{"speaker/pause", "speaker/skip_prev", "speaker/skip_next"}) {
		t.Errorf("sent %v", sent)
	}
}

// A stopped mirror still holds the other device's queue until the next local cue.
func TestSessionIgnoresRemoteQueue(t *testing.T) {
	dir = t.TempDir()
	setMe("listener")
	defer SignOut()
	loop.do(func() {
		pl = player.New(loop.post)
		pl.Cue([]spotify.Track{{ID: "own"}})
		saveSession()
	})
	original, err := os.ReadFile(sessionFile())
	if err != nil {
		t.Fatal(err)
	}
	loop.do(func() {
		pl.MirrorConnect(spotify.Track{ID: "elsewhere", Duration: 180000}, 0, true)
	})
	PauseLocal()
	Release()
	SaveSession()
	loop.do(func() {
		if !pl.Playing() {
			t.Error("a local interruption stopped remote playback")
		}
		pl.StopConnect()
		saveSession()
	})
	got, err := os.ReadFile(sessionFile())
	if err != nil || !bytes.Equal(got, original) {
		t.Errorf("remote playback replaced the saved queue: %q, %v", got, err)
	}
}

// An app the system ended picks up the queue where it was, paused; signed
// out, the queue is not left for whoever signs in next.
func TestSessionPicksUpAndGoesWithTheListener(t *testing.T) {
	dir = t.TempDir()
	setMe("listener")
	start := func() { loop.do(func() { pl = player.New(loop.post) }) }
	start()
	loop.do(func() {
		pl.Cue([]spotify.Track{{ID: "1", Name: "a", Duration: 200000}, {ID: "2", Name: "b", Duration: 200000}})
	})
	SaveSession()

	start()
	RestoreSession()
	// A tap for a speaker before Connect reconnects must leave this queue paused.
	WidgetCommand("speaker", "skip_next")
	WidgetCommand("speaker", "toggle")
	loop.do(func() {
		if cur := pl.Current(); cur == nil || cur.ID != "1" || len(pl.Queue()) != 2 || pl.Playing() {
			t.Errorf("back with %v of %d, playing %v", cur, len(pl.Queue()), pl.Playing())
		}
	})

	SignOut()
	start()
	RestoreSession()
	loop.do(func() {
		if cur := pl.Current(); cur != nil {
			t.Errorf("signed out, %q is still queued", cur.Name)
		}
	})
}
