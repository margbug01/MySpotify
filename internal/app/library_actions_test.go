package app

import (
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"

	"vinyl/internal/spotify"
)

// A heart records the song as it was clicked and only after Spotify accepts it.
func TestHeartHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
		accepted := make(chan struct{})
		old := likeSong
		defer func() { likeSong = old }()
		likeSong = func(string, bool) error { <-accepted; return nil }
		tr := spotify.Track{ID: "played", LinkedFrom: "asked", Name: "晴天", Artists: []spotify.Artist{{Name: "周杰伦"}}}
		a.toggleLike(&tr)
		synctest.Wait()
		before := readActions(t, a)
		tr.Name, tr.Artists[0].Name = "other", "other"
		close(accepted)
		synctest.Wait()
		a.toggleLike(&tr)
		synctest.Wait()
		got := readActions(t, a)
		if len(before) != 0 || len(got) != 2 || got[0].Event != "track_liked" || got[1].Event != "track_unliked" {
			t.Fatalf("before approval %v, after liking and unliking %v", before, got)
		}
		n := got[0]
		if n.TargetID != "asked" || n.Name != "晴天" || len(n.Tracks) != 1 || n.Tracks[0].Artist != "周杰伦" {
			t.Fatalf("lost the original song: %+v", n)
		}
		a.toggleLike(&spotify.Track{ID: "episode", Episode: true})
		likeSong = func(string, bool) error { return errors.New("refused") }
		a.toggleLike(&tr)
		synctest.Wait()
		if got := readActions(t, a); len(got) != 2 {
			t.Fatalf("recorded a failed heart or podcast: %v", got)
		}
	})
}

// Saved albums and playlists and followed artists have distinct histories, excluding podcasts and failed edits.
func TestSavedMusicHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
		oldSave, oldFollow := saveToLibrary, followPlaylist
		defer func() { saveToLibrary, followPlaylist = oldSave, oldFollow }()
		var result error
		saveToLibrary = func(string, bool) error { return result }
		followPlaylist = func(string, string, bool) error { return result }
		artist := &spotify.ArtistPage{ArtistCard: spotify.ArtistCard{ID: "spotify:artist:1", Name: "歌手"}}
		album := &spotify.Playlist{ID: "spotify:album:2", Name: "专辑"}
		list := &spotify.Playlist{ID: "spotify:playlist:3", Name: "歌单"}
		a.toggleSaved(&spotify.Playlist{ID: "spotify:show:4"})
		synctest.Wait()
		seen := 0
		for _, tc := range []struct {
			id, added, removed string
			toggle             func()
		}{
			{artist.ID, "artist_followed", "artist_unfollowed", func() { a.toggleFollow(artist) }},
			{album.ID, "album_saved", "album_unsaved", func() { a.toggleSaved(album) }},
			{list.ID, "playlist_saved", "playlist_unsaved", func() { a.toggleSaved(list) }},
		} {
			result = nil
			for range 2 {
				tc.toggle()
				synctest.Wait()
			}
			result = errors.New("refused")
			tc.toggle()
			synctest.Wait()
			got := readActions(t, a)[seen:]
			if len(got) != 2 || got[0].TargetID != tc.id || got[0].Event != tc.added || got[1].Event != tc.removed {
				t.Fatalf("actions for %s: %v", tc.id, got)
			}
			seen += len(got)
		}
	})
}
