package app

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

// A paused restore and the time after the last pause don't belong to the play.
func TestPlayInterval(t *testing.T) {
	a := historyApp(t)
	songs := a.playlists[pl10].Tracks
	start := time.Unix(1000, 0)
	end := start.Add(80 * time.Second)
	// Read the new play alongside an untagged row from an existing file.
	if err := os.WriteFile(history.Paths(a.historyDir).LegacyPlays, []byte(`{"heard":36000000000,"track":{"id":"old"}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.listenAt(start.Add(-time.Hour), &songs[0], false)
	a.expectPlay(songs, 0, spotify.HomeItem{}, "search", "track")
	a.listenAt(start, &songs[0], true)
	a.listenAt(start.Add(10*time.Second), &songs[0], false)
	a.listenAt(start.Add(time.Minute), &songs[0], true)
	a.listenAt(end, &songs[0], false)
	a.listenAt(end.Add(time.Hour), nil, false)
	a.plays.local.Wait()
	got, old, err := history.ReadPlays(a.historyDir, a.historyAccount())
	if err != nil || len(got) != 1 || len(old) != 1 || old[0].Heard() != 36*time.Second {
		t.Fatalf("records %+v, error %v", got, err)
	}
	n := got[0].MySpotify
	if n.ID == "" || n.Account != a.profile.UserID || n.SourceType != "search" || n.Selection != "track" ||
		!n.StartedAt.Equal(start) || !got[0].TS.Equal(end) || got[0].Heard() != 30*time.Second {
		t.Fatalf("recorded %+v", n)
	}
}

// A list's first selection stays with that song, even if the list is later renamed.
func TestPlayOriginChanges(t *testing.T) {
	a := editTestApp()
	pl := a.playlists[pl10]
	tracks := pl.Tracks
	a.setPlaySource(pl10, tracks, "", sortNone, false)
	a.expectPlay(tracks, 0, spotify.HomeItem{List: pl}, "", "collection")
	a.pl.Cue(tracks)
	at := time.Unix(1000, 0)
	a.listenAt(at, &tracks[0], true)
	id, name := a.hear.note.ID, pl.Name
	a.setPlaylistName(pl10, "After")
	a.expectPlay(tracks, 0, spotify.HomeItem{}, "queue", "track")
	a.listenAt(at.Add(time.Minute), &tracks[0], true)
	if n := a.hear.note; n.IsOwnPlaylist == nil || !*n.IsOwnPlaylist || n.SourceID != pl10 ||
		n.SourceName != name || n.Selection != "collection" || n.ID != id {
		t.Fatalf("unconfirmed request changed the current play: %+v", n)
	}
	a.listenAt(at.Add(2*time.Minute), &tracks[0], false)
	a.pl.Cue(tracks[1:])
	a.trackCued(tracks[1], true)
	a.listenAt(at.Add(3*time.Minute), &tracks[1], true)
	if n := a.hear.note; n.ID == id || n.Selection != "auto" || n.SourceName != "After" || n.SourceID != pl10 {
		t.Fatalf("automatic play: %+v", n)
	}
}

// A playable replacement without its original ID and an inserted song both used to lose the local list.
func TestLocalListAfterQueue(t *testing.T) {
	for _, kind := range []string{"daily", "recent", "history"} {
		a := newTestApp()
		songs := []spotify.Track{{ID: "a", LinkedFrom: "original"}, {ID: "b", LinkedFrom: "other"}}
		play := func(tr spotify.Track, source, selection string) {
			t.Helper()
			a.trackCued(tr, selection == "auto")
			at := time.Unix(1000, 0)
			a.listenAt(at, &tr, true)
			if n := a.hear.note; n.SourceType != source || n.Selection != selection {
				t.Fatalf("%s, track %s: got %+v, want %s/%s", kind, tr.ID, n.Origin, source, selection)
			}
			a.listenAt(at.Add(time.Second), &tr, false)
		}
		a.expectPlay(songs, 0, spotify.HomeItem{}, kind, "track")
		play(spotify.Track{ID: "a"}, kind, "track")
		play(spotify.Track{ID: "x", Queued: true}, "queue", "auto")
		play(spotify.Track{ID: "y", Queued: true}, "queue", "auto")
		play(spotify.Track{ID: "unrelated"}, "unknown", "auto")
		play(spotify.Track{ID: "other"}, kind, "auto")

		// Starting a new source on the same song replaces the old list.
		a.expectPlay(songs, 1, spotify.HomeItem{}, "search", "track")
		same := spotify.Track{ID: "other"}
		a.trackCued(same, false)
		a.listenAt(time.Unix(1002, 0), &same, true)
		a.listenAt(time.Unix(1003, 0), &same, false)
		play(songs[0], "unknown", "auto")

		// The new queue can take over even if its first song is skipped before it sounds.
		a.expectPlay(songs, 0, spotify.HomeItem{}, kind, "collection")
		a.trackCued(songs[0], false)
		play(songs[1], kind, "auto")
	}
}

// Skips, a command rejected during reconnection and a remote handoff must not leave an old selection on a later song.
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
	a.connect.Decorating = true
	a.connect.Receiver = false
	a.connect.Ref = &spotify.ConnectRef{}
	a.controller().Control("play", nil)
	if a.pendingPlay != nil {
		t.Fatal("rejected selection kept")
	}
	choose()
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","player_state":{"is_playing":true,"track":{"uri":"spotify:track:two"}}}`)})
	a.heardNow()
	if a.pendingPlay != nil || a.hear.note.ID != "" || !a.hear.since.IsZero() {
		t.Fatal("a remote song counted here")
	}
}

// Starting a list and clicking its first song request the same track but record different choices.
func TestPlaybackEntry(t *testing.T) {
	songs := searchMixedTracks()
	first := songs[0].Name
	for _, tc := range []struct {
		page                          pageKind
		button, kind, selection, name string
	}{
		{pagePlaylist, "播放", "playlist", "collection", "通勤"},
		{pagePlaylist, first, "playlist", "track", "通勤"},
		{pageDaily, "播放全部", "daily", "collection", ""},
		{pageDaily, first, "daily", "track", ""},
		{pageSearch, first, "search", "track", ""},
	} {
		t.Run(tc.kind+"/"+tc.selection, func(t *testing.T) {
			a := newTestApp()
			a.route.page = tc.page
			switch tc.page {
			case pagePlaylist:
				a.route.playlist = pl10
				a.playlists[pl10] = &spotify.Playlist{ID: pl10, Name: "通勤", Tracks: songs}
			case pageDaily:
				a.daily = songs
			case pageSearch:
				a.searched, a.results = "private query", songs
			}
			var choice *playRequest
			a.pl.Control = func(action string, _ any) bool {
				if action == "play" {
					choice = a.pendingPlay
				}
				return true
			}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			click(t, tt, tc.button)
			if choice == nil || choice.TrackID != songs[0].ID || choice.SourceType != tc.kind ||
				choice.Selection != tc.selection || choice.SourceName != tc.name {
				t.Fatalf("choice at play request = %+v", choice)
			}
		})
	}
}
