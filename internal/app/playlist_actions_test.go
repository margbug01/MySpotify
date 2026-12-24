package app

import (
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"

	"vinyl/internal/spotify"
)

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
		a := editTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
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
		notes := readActions(t, a)
		if len(notes) != 3 || notes[0].Event != "playlist_created" || notes[0].TargetID != pl12 || notes[0].Name != "Weekend" {
			t.Fatalf("created playlist in %+v", notes)
		}
		if n := notes[1]; n.Event != "playlist_renamed" || n.TargetID != pl11 || n.OldName != before || n.Name != "Night" {
			t.Errorf("rename = %+v", n)
		}
		if n := notes[2]; n.Event != "playlist_removed" || n.TargetID != pl11 || n.Name != "Night" {
			t.Errorf("removed = %+v", n)
		}
	})
}

// Only songs actually added count, and the playlist name belongs to the time of the request.
func TestPlaylistAddActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := editTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
		addToPlaylist = func(id string, songs ...string) error {
			if id == pl11 {
				return errors.New("refused")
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
		notes := readActions(t, a)
		if len(notes) != 1 || notes[0].Event != "playlist_tracks_added" || notes[0].TargetID != pl10 || notes[0].Name != before {
			t.Fatalf("additions = %+v", notes)
		}
		if got := notes[0].Tracks; len(got) != 1 || got[0].ID != song.ID || got[0].Name != song.Name || got[0].Artist != "Artist" {
			t.Errorf("added tracks = %+v", got)
		}
	})
}

// A toast left over from the previous account must not restore songs under another user.
func TestPlaylistUndoAfterSignOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := editTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
		removeFromPlaylist = func(string, ...string) error { return nil }
		putInPlaylist = func(string, []string, string) error { t.Error("undo sent from new account"); return nil }
		defer func() { removeFromPlaylist, putInPlaylist = spotify.RemoveFromPlaylist, spotify.PutInPlaylist }()
		a.removeFrom(pl10, a.playlists[pl10].Tracks[:1])
		a.profile = &spotify.Profile{UserID: "second"}
		a.undo.undo()
		synctest.Wait()
		if got := readActions(t, a); len(got) != 1 || got[0].Account != "1" {
			t.Fatalf("wrong account: %v", got)
		}
	})
}

// Undo records only the restored songs and links them to the removal even when a later batch fails.
func TestPlaylistPartialUndoActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := editTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
		removeFromPlaylist = func(string, ...string) error { return nil }
		putInPlaylist = func(pid string, ids []string, after string) error {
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
		notes := readActions(t, a)
		if len(notes) != 2 || notes[0].Event != "playlist_tracks_removed" || notes[0].ID == "" || len(notes[0].Tracks) != 2 {
			t.Fatalf("removal in %+v", notes)
		}
		if n := notes[1]; n.Event != "playlist_tracks_restored" || n.UndoOf != notes[0].ID || len(n.Tracks) != 1 || n.Tracks[0].ID != "1" {
			t.Errorf("restored = %+v", n)
		}
	})
}
