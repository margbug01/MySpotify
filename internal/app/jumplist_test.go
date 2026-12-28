package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// The jump list's Play/Pause pauses the song playing and plays it again.
func TestJumpListPlaysAndPauses(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]spotify.Track{{ID: "7", Name: "宝船", Duration: 200000}})
	attachSilentAudio(t, a, 0)
	was := a.pl.Playing()
	for range 2 {
		a.runTask([]string{argPlay})
		if a.pl.Playing() == was {
			t.Fatalf("playing stayed %v", was)
		}
		was = !was
	}
}

// Started by the jump list's Play/Pause, the app plays once the session is
// back, and only then: started any other way, it comes back paused.
func TestJumpListPlaysTheRestoredSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(p func() (string, error)) { sessionPath = p }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }
	a := newTestApp()
	a.pl.Cue([]spotify.Track{{ID: "7", Name: "宝船", Duration: 200000}})
	attachSilentAudio(t, a, 55*time.Second)
	a.saveSession()

	for _, task := range []string{argPlay, argSearch} {
		b := newTestApp()
		b.runTask([]string{task})
		b.restoreSession()
		if b.pl.Current() == nil {
			t.Fatal("the session is not back")
		}
		if got, want := b.pl.Playing(), task == argPlay; got != want {
			t.Errorf("started with %s: playing = %v, want %v", task, got, want)
		}
	}
}

// The jump list's Search leaves Now Playing for the search field, ready to
// type in, also where the window is too narrow for the sidebar.
func TestJumpListSearches(t *testing.T) {
	for _, width := range []int{1200, 700} {
		a := newTestApp()
		tt := ui.NewTester(a.view, width, 800)
		tt.Frame()
		a.nowPlaying = true
		a.runTask([]string{argSearch})
		tt.Frame()
		tt.Frame()
		tt.Type("abc")
		tt.Frame()
		if a.nowPlaying || a.query != "abc" {
			t.Errorf("%v wide: Now Playing open = %v, search = %q", width, a.nowPlaying, a.query)
		}
	}
}

// The jump list's liked songs open their page.
func TestJumpListOpensLikedSongs(t *testing.T) {
	a := newTestApp()
	a.playlists[spotify.LikedURI] = &spotify.Playlist{ID: spotify.LikedURI}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.runTask([]string{argLiked})
	tt.Frame()
	if a.route != (route{page: pagePlaylist, playlist: spotify.LikedURI}) {
		t.Errorf("the page is %+v", a.route)
	}
}
