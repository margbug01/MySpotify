package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"vinyl/internal/connect"

	"vinyl/internal/spotify"
)

// Reproduces the radio report: starting radio from the current song left old
// artist tracks on screen until pause. All radio tracks must appear at once
// without restarting audio, and stale small clusters must not revert them.
func TestRadioQueueShowsImmediatelyWithoutWaitingForPause(t *testing.T) {
	oldCommand := connect.Command
	defer func() { connect.Command = oldCommand }()
	connect.Command = func(*spotify.Connect, string, string, map[string]any) error { return nil }

	a := testConnectApp(t)
	deviceSnapshot(a, "local", true)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}

	artist := make([]spotify.Track, 10)
	for i := range artist {
		artist[i] = spotify.Track{ID: fmt.Sprintf("artist%d", i), Name: fmt.Sprintf("Artist %d", i)}
	}
	artist[0] = spotify.Track{ID: "seed", Name: "Seed"}
	a.pl.Cue(artist)
	a.pl.Hold(3 * 1000 * 1000) // playing at 3s, nothing loading

	radioList := make([]spotify.Track, 50)
	for i := range radioList {
		radioList[i] = spotify.Track{ID: fmt.Sprintf("r%02d", i), Name: fmt.Sprintf("Radio %d", i)}
	}
	radioList[0] = spotify.Track{ID: "seed", Name: "Seed"}
	name := radioName("spotify:track:seed", "Seed")
	a.radioStarting = name
	a.radioLoaded(name, "spotify:track:seed", radioList, nil)

	if q := a.pl.Queue(); len(q) != 50 || q[1].ID != "r01" || q[49].ID != "r49" {
		t.Fatalf("radio queue not shown immediately: len=%d, want 50 radio tracks", len(q))
	}
	if a.pl.Current().ID != "seed" || a.pl.Loading() {
		t.Fatalf("radio restarted song or changed current: cur=%s loading=%v", a.pl.Current().ID, a.pl.Loading())
	}

	// Stale cluster still carrying old 10-track artist list arrives: must not revert.
	staleNext := ""
	for i := 1; i < 10; i++ {
		if i > 1 {
			staleNext += ","
		}
		staleNext += fmt.Sprintf(`{"uri":"spotify:track:artist%d","uid":"au%d","metadata":{"title":"Artist %d"}}`, i, i, i)
	}
	staleCluster := `{"active_device_id":"local","player_state":{"track":{"uri":"spotify:track:seed","uid":"u0","metadata":{"title":"Seed"}},"next_tracks":[` + staleNext + `]}}`
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(staleCluster)})
	if len(a.pl.Queue()) != 50 {
		t.Fatalf("stale old-artist cluster reverted radio queue to %d tracks", len(a.pl.Queue()))
	}

	// Leaving radio by its chip also applies locally at once.
	a.pl.EndRadio()
	if a.pl.Radio() != "" || len(a.pl.Queue()) != 1 || a.pl.Current().ID != "seed" {
		t.Fatalf("after leaving radio: radio=%q len=%d cur=%s", a.pl.Radio(), len(a.pl.Queue()), a.pl.Current().ID)
	}
}
