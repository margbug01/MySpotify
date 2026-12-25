package app

import (
	"fmt"
	"io/fs"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// A failed or out-of-date read must not erase the day the listener is returning to.
func TestListeningCalendarReadFailure(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	day := time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC)
	a.route = route{page: pageStats, day: day}
	a.history = []route{{page: pageStats}}
	a.receiveStats(a.statsGen, nil, fs.ErrPermission)
	tt := ui.NewTester(a.view, 1200, 820)
	tt.Frame()
	if a.route.day != day || len(a.history) != 1 {
		t.Fatal("a read error removed a visit to the day")
	}
	song := statsSong("a", "四季", "1", "x")
	plays := []playNote{{At: day, Track: song, Heard: time.Minute}}
	a.statsGen++
	a.receiveStats(a.statsGen, statsFor(plays, day), nil)
	a.receiveStats(a.statsGen-1, statsFor(nil, day), nil)
	tt.Frame()
	if err := tt.Click(song.Name); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); a.route.day != day || cur == nil || cur.ID != song.ID {
		t.Fatal("the late result displaced the recovered day")
	}
}

// A frame without the plays used to reset the list to the top on Back from an album.
func TestListeningCalendarReturnToSong(t *testing.T) {
	day := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	tracks := make([]spotify.Track, 65)
	for i := range tracks {
		id := fmt.Sprint(i)
		tracks[i] = statsSong(id, "song "+id, "1", id)
	}
	a := listeningDayApp(day, tracks...)
	loaded := a.statsOf
	tt := ui.NewTester(a.view, 1200, 820)
	tt.Frame()
	tt.Scroll(530, 450, 0, 1400)
	tt.Advance(time.Second)
	tt.Frame()
	first, _ := a.trackList.Visible()
	if first < 10 {
		t.Fatal("did not scroll down the day's songs")
	}
	song := tracks[first+2]
	a.playlists[song.Album.ID] = &spotify.Playlist{ID: song.Album.ID, Name: song.Album.Name, Tracks: []spotify.Track{song}}
	click(t, tt, song.Album.Name)
	if a.route.page != pagePlaylist {
		t.Fatal("did not open the album")
	}
	// Let one frame go by while the stats load, then deliver the same plays.
	a.back()
	a.statsOf = nil
	tt.Frame()
	a.statsOf = loaded
	tt.Frame()
	if r, ok := tt.Find(song.Name); a.route.day != day || !ok || r.H == 0 {
		t.Fatalf("Back lost the selected song %q", song.Name)
	}
}

// Returning to a day that no longer has plays used to leave two overviews in the history.
func TestListeningCalendarMissingDay(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	overview := route{page: pageStats}
	day := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	a.route = route{page: pageSettings}
	a.history = []route{{page: pageHome}, overview, {page: pageStats, day: day}}
	tt := ui.NewTester(a.view, 1200, 820)
	tt.Frame()
	click(t, tt, l10n.T("返回"))
	if a.route != overview {
		t.Fatalf("Back kept a missing day: %+v", a.route)
	}
	navigate := func(key ui.Key, want route) {
		t.Helper()
		tt.Key(0, key)
		tt.Frame()
		if a.route != want {
			t.Fatalf("after %v reached %+v, want %+v", key, a.route, want)
		}
	}
	navigate(ui.KeyBack, route{page: pageHome})
	navigate(ui.KeyForward, overview)
	navigate(ui.KeyForward, route{page: pageSettings})
}

// Clearing the history must keep playback but drop old day links and follow the latest plays again.
func TestListeningCalendarClear(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	song := statsSong("a", "四季", "1", "x")
	a.pl.Cue([]spotify.Track{song})
	a.playSource = playSource{day: day, dayLen: 1}
	a.route = route{page: pageSettings}
	a.history = []route{{page: pageStats}, {page: pageStats, day: day}}
	a.weekYear, a.weekBrowsing, a.halfPitch = 2026, true, 30
	a.playsCleared()
	if cur := a.pl.Current(); cur == nil || cur.ID != song.ID || !a.playSource.day.IsZero() {
		t.Fatal("clear changed the song or kept its old listening day")
	}
	a.back()
	a.statsOf = statsFor([]playNote{{At: day, Heard: time.Minute, Track: song}}, day.Add(time.Hour))
	tt := ui.NewTester(a.view, 880, 780)
	for _, span := range []int{1, 2} {
		a.statsSpan = span
		tt.Frame()
		click(t, tt, shortDate(day, true))
		if a.route.day != day {
			t.Fatalf("did not reach the new day's plays in span %d", span)
		}
		a.back()
	}
}
