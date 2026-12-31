package app

import (
	"strings"
	"testing"
	"time"
	"vinyl/internal/connect"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// A radio from the song playing plays on from it, with the radio's songs
// queued after; the chip over its title in Now Playing leaves the radio,
// the song playing on.
func TestRadioFromPlayingSong(t *testing.T) {
	seeds := make(chan string, 2)
	real := radioTracks
	radioTracks = func(seed string) ([]spotify.Track, error) { seeds <- seed; return nil, nil }
	defer func() { radioTracks = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "1", Name: "晚风"}, {ID: "2", Name: "下一首"}})
	a.startRadio("spotify:track:1", "晚风")
	if got := <-seeds; got != "spotify:track:1" {
		t.Fatalf("asked the radio of %s", got)
	}
	// As the radio's songs come back.
	a.radioLoaded(radioName("spotify:track:1", "晚风"), "spotify:track:1",
		[]spotify.Track{{ID: "1", Name: "晚风"}, {ID: "7", Name: "像晚风的歌"}}, nil)
	if q := a.pl.Queue(); a.pl.Radio() == "" || a.pl.Current().ID != "1" || len(q) != 2 || q[1].ID != "7" {
		t.Fatalf("radio %q, current %v, queue %v", a.pl.Radio(), a.pl.Current(), q)
	}
	if a.pl.Loading() {
		t.Fatal("started the song playing over")
	}

	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("晚风 电台") {
		t.Fatalf("no chip: %q", tt.Texts())
	}
	if err := tt.Click("退出电台"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Radio() != "" || a.pl.Current().ID != "1" || len(a.pl.Queue()) != 1 {
		t.Fatalf("after leaving: radio %q, current %v, queue %d", a.pl.Radio(), a.pl.Current(), len(a.pl.Queue()))
	}
}

// Played through Spotify Connect, a radio from the song playing, and leaving
// it by its chip, ask Spotify to play the song on from where it is with the
// radio's songs after it, then with none: the queue is Spotify's, and made
// here only it was put back a moment later (#76).
func TestRadioThroughConnect(t *testing.T) {
	defer func(old func(*spotify.Connect, string, string, map[string]any) error) { connect.Command = old }(connect.Command)
	var plays [][]string
	connect.Command = func(_ *spotify.Connect, _, endpoint string, extra map[string]any) error {
		options := extra["options"].(map[string]any)
		if endpoint != "play" || options["seek_to"] != int64(5000) || options["initially_paused"] != false {
			t.Errorf("asked Spotify %s with options %v", endpoint, options)
		}
		var uris []string
		for _, tr := range extra["context"].(map[string]any)["pages"].([]any)[0].(map[string]any)["tracks"].([]map[string]string) {
			uris = append(uris, tr["uri"])
		}
		plays = append(plays, uris)
		return nil
	}
	a := testConnectApp(t)
	a.settings = defaultSettings()
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.pl.Hold(5 * time.Second)
	name := radioName("spotify:track:one", "One")
	a.radioStarting = name
	a.radioLoaded(name, "spotify:track:one", []spotify.Track{{ID: "one"}, {ID: "seven"}}, nil)
	for len(a.connect.Jobs) > 0 {
		(<-a.connect.Jobs)()
	}
	// Screen shows the same radio queue immediately rather than only once
	// paused; Spotify is still asked with the exact same tracks.
	if len(plays) != 1 || strings.Join(plays[0], " ") != "spotify:track:one spotify:track:seven" || len(a.pl.Queue()) != 2 || a.pl.Radio() != name {
		t.Fatalf("Spotify asked to play %v; queue here %d, radio %q", plays, len(a.pl.Queue()), a.pl.Radio())
	}

	// Spotify says the radio's queue.
	a.pl.ConnectQueue([]spotify.Track{{ID: "one"}, {ID: "seven"}}, true)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("退出电台"); err != nil {
		t.Fatal(err)
	}
	for len(a.connect.Jobs) > 0 {
		(<-a.connect.Jobs)()
	}
	if len(plays) != 2 || strings.Join(plays[1], " ") != "spotify:track:one" || a.pl.Radio() != "" {
		t.Fatalf("on leaving, Spotify asked to play %v, radio %q", plays, a.pl.Radio())
	}
}
