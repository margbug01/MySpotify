package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// A paused restore and the time after the last pause don't belong to the play.
func TestPlayInterval(t *testing.T) {
	a := newTestApp()
	song := statsSong("a", "A", "1", "x")
	start := time.Date(2026, 12, 24, 22, 0, 0, 0, time.FixedZone("local", 8*3600))
	a.listenAt(start.Add(-time.Hour), &song, false)
	a.expectPlay([]spotify.Track{song}, 0, spotify.HomeItem{}, "search", "track")
	a.listenAt(start, &song, true)
	a.listenAt(start.Add(10*time.Second), &song, false)
	a.listenAt(start.Add(time.Minute), &song, true)
	end := start.Add(80 * time.Second)
	a.listenAt(end, &song, false)
	n, ok := a.hear.hear(start.Add(time.Hour), nil, false)
	if !ok || n.ID == "" || n.Account != "listener" || n.SourceType != "search" || n.Selection != "track" ||
		!n.At.Equal(start) || !n.EndedAt.Equal(end) || n.Heard != 30*time.Second {
		t.Fatalf("recorded %+v, counts %v", n, ok)
	}

	// Existing files may have untagged rows and must keep their old stats.
	path := filepath.Join(t.TempDir(), "plays.jsonl")
	if err := os.WriteFile(path, []byte(`{"at":"2026-01-01T01:00:00Z","heard":36000000000,"track":{"id":"old"}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writePlay(path, n); err != nil {
		t.Fatal(err)
	}
	got, err := readPlays(path)
	if err != nil || len(got) != 2 || got[0].Account != "" || got[0].Heard != 36*time.Second ||
		got[1].ID != n.ID || !got[1].EndedAt.Equal(end) || got[1].Selection != "track" || got[1].SourceType != "search" {
		t.Fatalf("records %+v, error %v", got, err)
	}
}

// A list's first selection stays with that song, even if the list is later renamed.
func TestPlayOriginChanges(t *testing.T) {
	a := newTestApp()
	tracks := []spotify.Track{statsSong("a", "A", "1", "x"), statsSong("b", "B", "2", "y")}
	id := "spotify:playlist:mine"
	a.mine = []spotify.Playlist{{ID: id, Name: "Before"}}
	a.setPlaySource(id, tracks, "", sortNone, false)
	a.expectPlay(tracks, 0, spotify.HomeItem{List: &a.mine[0]}, "", "collection")
	a.pl.Cue(tracks)
	at := time.Unix(1000, 0)
	a.listenAt(at, &tracks[0], true)
	first := a.hear.note
	a.mine[0].Name = "After"
	a.expectPlay(tracks, 0, spotify.HomeItem{}, "queue", "track")
	a.listenAt(at.Add(time.Minute), &tracks[0], true)
	if first.IsOwnPlaylist == nil || !*first.IsOwnPlaylist || first.SourceID != id || first.SourceName != "Before" ||
		first.Selection != "collection" || a.hear.note.ID != first.ID || a.hear.note.playOrigin != first.playOrigin {
		t.Fatalf("merged play changed: %+v -> %+v", first, a.hear.note)
	}
	a.listenAt(at.Add(2*time.Minute), &tracks[0], false)
	a.pl.Cue(tracks[1:])
	a.trackCued(tracks[1], true)
	a.listenAt(at.Add(3*time.Minute), &tracks[1], true)
	if n := a.hear.note; n.ID == first.ID || n.Selection != "auto" || n.SourceName != "After" || n.SourceID != id {
		t.Fatalf("automatic play: %+v", n)
	}
}

// Skips, a failed command and a remote handoff must not leave an old selection on a later song.
func TestPlayChoiceCancelled(t *testing.T) {
	a := testConnectApp(t)
	songs := []spotify.Track{{ID: "one"}, {ID: "two"}}
	choose := func() { a.expectPlay(songs, 1, spotify.HomeItem{}, "search", "track") }
	choose()
	a.trackCued(songs[0], false)
	if a.pendingPlay != nil {
		t.Fatal("selection carried past a different cue")
	}
	choose()
	a.connect.receiver = false
	a.connect.ref = &spotify.ConnectRef{}
	a.connectControl("play", nil)
	if a.pendingPlay != nil {
		t.Fatal("rejected selection kept")
	}
	choose()
	a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","player_state":{"is_playing":true,"track":{"uri":"spotify:track:two"}}}`)})
	a.heardNow()
	if a.pendingPlay != nil || a.hear.note.ID != "" || !a.hear.since.IsZero() {
		t.Fatal("a remote song counted here")
	}
}
