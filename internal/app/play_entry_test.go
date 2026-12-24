package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Starting a list and clicking its first song request the same track but record different choices.
func TestPlaybackEntry(t *testing.T) {
	songs := searchMixedTracks()
	for _, tc := range []struct {
		page                          pageKind
		button, kind, selection, name string
	}{
		{pagePlaylist, "播放", "playlist", "collection", "My Mix"},
		{pagePlaylist, songs[0].Name, "playlist", "track", "My Mix"},
		{pageDaily, "播放全部", "daily", "collection", ""},
		{pageDaily, songs[0].Name, "daily", "track", ""},
		{pageSearch, songs[0].Name, "search", "track", ""},
	} {
		t.Run(tc.kind+"/"+tc.selection, func(t *testing.T) {
			a := newTestApp()
			a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
			a.route.page = tc.page
			switch tc.page {
			case pagePlaylist:
				pl := &spotify.Playlist{ID: "spotify:playlist:mix", Name: "My Mix", Tracks: songs}
				a.playlists[pl.ID], a.route.playlist = pl, pl.ID
			case pageDaily:
				a.daily = songs
			case pageSearch:
				a.searched, a.results = "private query", songs
			}
			// Hold the request, as when the player waits for Connect.
			requested := false
			a.pl.Control = func(action string, value any) bool {
				if action == "play" {
					requested = true
					p := a.pendingPlay
					if p == nil || p.TrackID != songs[0].ID || p.SourceType != tc.kind || p.Selection != tc.selection || p.SourceName != tc.name {
						t.Errorf("choice at play request = %+v", p)
					}
				}
				return true
			}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			if err := tt.Click(tc.button); err != nil {
				t.Fatal(err)
			}
			if !requested {
				t.Error("no play request")
			}
		})
	}
}
