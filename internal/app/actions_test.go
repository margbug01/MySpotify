package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/spotify"
)

func historyApp(t *testing.T) *app {
	t.Helper()
	a := editTestApp()
	a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
	return a
}

// Check the file itself, including one event per line and no extra writes.
func wantActions(t *testing.T, a *app, events ...string) []actionNote {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(filepath.Dir(a.playsFile), "actions.jsonl"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var notes []actionNote
	var got []string
	seen := map[string]bool{}
	for line := range bytes.Lines(b) {
		var n actionNote
		if err := json.Unmarshal(line, &n); err != nil {
			t.Fatal(err)
		}
		if n.ID == "" || seen[n.ID] || n.At.IsZero() || n.Account == "" || n.TargetID == "" {
			t.Fatalf("invalid or duplicate action: %+v", n)
		}
		seen[n.ID] = true
		got = append(got, n.Event)
		notes = append(notes, n)
	}
	if !slices.Equal(got, events) {
		t.Fatalf("got actions %v, want %v", got, events)
	}
	return notes
}

// Clearing either history discards late writes to it, including a paused song previously restored on quit.
func TestClearHistory(t *testing.T) {
	a := historyApp(t)
	tr := statsSong("a", "A", "1", "x")
	at := time.Unix(1000, 0)
	a.listenAt(at, &tr, true)
	a.listenAt(at.Add(time.Minute), &tr, false)
	before := a.hear.note
	a.newAction("track_liked", tr.ID, tr.Name, tr).record(nil)
	if err := a.playHistory().clear(); err != nil {
		t.Fatal(err)
	}
	// A write already queued or flushed by OnBeforeQuit must be discarded.
	if err := writePlay(a.playsFile, before); err != nil {
		t.Fatal(err)
	}
	a.listenAt(at.Add(time.Hour), &tr, true)
	a.listenAt(at.Add(time.Hour+31*time.Second), nil, false)
	a.plays.local.Wait()
	wantActions(t, a, "track_liked")

	// Clearing actions discards late replies but keeps the new play.
	late := a.newAction("track_unliked", tr.ID, tr.Name)
	if err := a.actionHistory().clear(); err != nil {
		t.Fatal(err)
	}
	late.record(nil)
	wantActions(t, a)
	a.newAction("track_liked", tr.ID, tr.Name).record(nil)
	wantActions(t, a, "track_liked")
	plays, err := readPlays(a.playsFile)
	if err != nil || len(plays) != 1 || plays[0].Heard != 31*time.Second || plays[0].ID == before.ID {
		t.Fatalf("plays after clear: %v, error %v", plays, err)
	}
}

// Only entering or leaving repeat-one on a song records an action.
func TestLocalRepeatHistory(t *testing.T) {
	a := historyApp(t)
	a.pl.RepeatCycled = a.repeatCycled
	a.pl.Cue(a.playlists[pl10].Tracks)
	for range 3 {
		a.pl.CycleRepeat()
		a.actionHistory().local.Wait()
	}
	for _, n := range wantActions(t, a, "repeat_one_on", "repeat_one_off") {
		if n.TargetID != "1" {
			t.Fatalf("wrong song: %+v", n)
		}
	}
}

// Connect can show a rejected repeat change briefly, or drop it when another device takes over.
func TestConnectRepeatHistory(t *testing.T) {
	a := testConnectApp(t)
	a.pl.RepeatCycled = a.repeatCycled
	a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
	old := connectCommand
	defer func() { connectCommand = old }()
	var result error
	connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return result }
	reply := func(err error) {
		t.Helper()
		result = err
		if len(a.connect.jobs) != 1 || !errors.Is((<-a.connect.jobs)(), err) {
			t.Fatalf("expected one repeat command returning %v", err)
		}
	}
	cluster(a, false, true, false)
	a.pl.CycleRepeat()
	wantActions(t, a)
	reply(nil)
	took(a)
	a.pl.CycleRepeat()
	reply(errors.New("rejected"))
	cluster(a, false, true, false)
	a.pl.ConnectOptions(spotify.ConnectOptions{RepeatContext: new(true), RepeatTrack: new(false)})
	a.pl.CycleRepeat()
	a.connect.mu.Lock()
	a.connect.setActiveLocked("phone")
	a.connect.mu.Unlock()
	reply(nil)
	if n := wantActions(t, a, "repeat_one_on")[0]; n.TargetID != "one" {
		t.Fatalf("wrong song: %+v", n)
	}
}

// A heart records the song as it was clicked and only after Spotify accepts it.
func TestHeartHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		accepted := make(chan struct{})
		old := likeSong
		defer func() { likeSong = old }()
		likeSong = func(string, bool) error { <-accepted; return nil }
		// Joining the credits into one string used to lose each artist's ID.
		artists := []spotify.Artist{{ID: "1", Name: "周杰伦"}, {ID: "2", Name: "温岚"}}
		tr := spotify.Track{ID: "played", LinkedFrom: "asked", Name: "屋顶", Artists: slices.Clone(artists)}
		a.toggleLike(&tr)
		synctest.Wait()
		wantActions(t, a)
		a.profile.UserID = "second"
		a.liked = map[string]bool{"asked": true}
		tr.Name, tr.Artists[0].Name = "other", "other"
		close(accepted)
		synctest.Wait()
		a.toggleLike(&tr)
		synctest.Wait()
		a.toggleLike(&spotify.Track{ID: "episode", Episode: true})
		likeSong = func(string, bool) error { return errors.New("refused") }
		a.toggleLike(&tr)
		synctest.Wait()
		got := wantActions(t, a, "track_liked", "track_unliked")
		n := got[0]
		if n.Account != "1" || got[1].Account != "second" || n.TargetID != "asked" ||
			n.Name != "屋顶" || len(n.Tracks) != 1 || !slices.Equal(n.Tracks[0].Artists, artists) {
			t.Fatalf("wrong account or song: %+v", got)
		}
	})
}

// Saved albums and playlists and followed artists have distinct histories, excluding podcasts and failed edits.
func TestSavedMusicHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		oldSave, oldFollow := saveToLibrary, followPlaylist
		defer func() { saveToLibrary, followPlaylist = oldSave, oldFollow }()
		var result error
		saveToLibrary = func(string, bool) error { return result }
		followPlaylist = func(string, string, bool) error { return result }
		artist := &spotify.ArtistPage{ArtistCard: spotify.ArtistCard{ID: "spotify:artist:1", Name: "歌手"}}
		album := &spotify.Playlist{ID: "spotify:album:2", Name: "专辑"}
		list := &spotify.Playlist{ID: "spotify:playlist:3", Name: "歌单"}
		h := historyApp(t)
		h.toggleSaved(&spotify.Playlist{ID: "spotify:show:4"})
		synctest.Wait()
		wantActions(t, h)
		for _, tc := range []struct {
			id, added, removed string
			toggle             func(*app)
		}{
			{artist.ID, "artist_followed", "artist_unfollowed", func(a *app) { a.toggleFollow(artist) }},
			{album.ID, "album_saved", "album_unsaved", func(a *app) { a.toggleSaved(album) }},
			{list.ID, "playlist_saved", "playlist_unsaved", func(a *app) { a.toggleSaved(list) }},
		} {
			a := historyApp(t)
			for _, reply := range []error{nil, nil, errors.New("refused")} {
				result = reply
				tc.toggle(a)
				synctest.Wait()
			}
			got := wantActions(t, a, tc.added, tc.removed)
			if got[0].TargetID != tc.id || got[1].TargetID != tc.id {
				t.Errorf("wrong target for %s: %+v", tc.id, got)
			}
		}
	})
}

// Creation keeps Spotify's new ID, renaming keeps both names, and removing the list keeps its last name.
func TestPlaylistNameActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		createPlaylist = func(user, name string) (*spotify.Playlist, error) {
			return &spotify.Playlist{ID: pl12, Name: name}, nil
		}
		renamePlaylist = func(string, string) error { return nil }
		deletePlaylist = func(string, string) error { return nil }
		defer func() {
			createPlaylist, renamePlaylist, deletePlaylist = spotify.CreatePlaylist, spotify.RenamePlaylist, spotify.DeletePlaylist
		}()
		a := historyApp(t)
		a.naming = nameDialog{name: "Weekend"}
		a.submitName()
		synctest.Wait()
		before := a.editable(pl11).Name
		a.naming = nameDialog{rename: pl11, name: "Night"}
		a.submitName()
		synctest.Wait()
		a.confirmDelete(a.editable(pl11))
		a.deleteChosen()
		synctest.Wait()
		notes := wantActions(t, a, "playlist_created", "playlist_renamed", "playlist_removed")
		created, renamed, removed := notes[0], notes[1], notes[2]
		if created.TargetID != pl12 || created.Name != "Weekend" ||
			renamed.TargetID != pl11 || renamed.OldName != before || renamed.Name != "Night" ||
			removed.TargetID != pl11 || removed.Name != "Night" {
			t.Fatalf("playlist names: %+v", notes)
		}
	})
}

// Clearing history during playlist creation used to let its initial songs reappear in the log.
func TestClearDuringPlaylistCreation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		var sent []string
		addToPlaylist = func(_ string, ids ...string) error { sent = append(sent, ids...); return nil }
		defer func() { addToPlaylist = spotify.AddToPlaylist }()
		created := a.newAction("playlist_created", pl12, "Weekend")
		if err := a.actionHistory().clear(); err != nil {
			t.Fatal(err)
		}
		tracks := a.playlists[pl10].Tracks
		a.addTracks(pl12, tracks[:1], created.logStamp)
		synctest.Wait()
		a.addTo(pl12, tracks[1:])
		synctest.Wait()
		n := wantActions(t, a, "playlist_tracks_added")[0]
		if !slices.Equal(sent, []string{"1", "2"}) || len(n.Tracks) != 1 || n.Tracks[0].ID != "2" {
			t.Fatalf("sent %v, recorded %+v", sent, n)
		}
	})
}

// Only songs actually added count, and the playlist name belongs to the time of the request.
func TestPlaylistAddActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		addToPlaylist = func(id string, songs ...string) error {
			if id == pl11 {
				return errors.New("refused")
			}
			if len(songs) != 1 || songs[0] != "3" {
				t.Errorf("sent %v", songs)
			}
			return nil
		}
		defer func() { addToPlaylist = spotify.AddToPlaylist }()
		song := spotify.Track{ID: "3", Name: "Replay", Artists: []spotify.Artist{{Name: "Artist"}}}
		before := a.playlists[pl10].Name
		a.addTo(pl10, []spotify.Track{a.playlists[pl10].Tracks[0], song, song})
		a.setPlaylistName(pl10, "Renamed")
		a.addTo(pl11, []spotify.Track{song})
		synctest.Wait()
		n := wantActions(t, a, "playlist_tracks_added")[0]
		if n.TargetID != pl10 || n.Name != before || len(n.Tracks) != 1 ||
			n.Tracks[0].ID != song.ID || n.Tracks[0].Name != song.Name || !slices.Equal(n.Tracks[0].Artists, song.Artists) {
			t.Fatalf("wrong addition: %+v", n)
		}
	})
}

// Undo links only the successfully restored batch to the removal and cannot run from a second account.
func TestPlaylistUndoHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		removeFromPlaylist = func(string, ...string) error { return nil }
		puts := 0
		putInPlaylist = func(pid string, ids []string, after string) error {
			puts++
			if after != "" {
				return errors.New("refused")
			}
			return nil
		}
		defer func() { removeFromPlaylist, putInPlaylist = spotify.RemoveFromPlaylist, spotify.PutInPlaylist }()
		pl := a.playlists[pl10]
		pl.Tracks = append(pl.Tracks, spotify.Track{ID: "3", UID: "u3"})
		a.removeFrom(pl10, []spotify.Track{pl.Tracks[0], pl.Tracks[2]})
		a.undo.undo()
		synctest.Wait()
		a.removeFrom(pl10, pl.Tracks[:1])
		a.profile = &spotify.Profile{UserID: "second"}
		a.undo.undo()
		synctest.Wait()
		notes := wantActions(t, a, "playlist_tracks_removed", "playlist_tracks_restored", "playlist_tracks_removed")
		n := notes[1]
		if puts != 2 || len(notes[0].Tracks) != 2 || n.UndoOf != notes[0].ID ||
			len(n.Tracks) != 1 || n.Tracks[0].ID != "1" || notes[2].Account != "1" {
			t.Fatalf("undo after %d calls: %+v", puts, notes)
		}
	})
}
