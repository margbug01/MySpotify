package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// listeningDayApp opens a day's songs in the order they were heard.
func listeningDayApp(day time.Time, tracks ...spotify.Track) *app {
	plays := make([]playNote, len(tracks))
	for i, track := range tracks {
		plays[i] = playNote{At: day.Add(time.Duration(i) * time.Minute), Heard: time.Minute, Track: track}
	}
	a := listeningApp(day.Add(12*time.Hour), plays)
	a.route.day = day
	return a
}

// Adding a song to the queue used to mark every occurrence of the current song as playing.
func TestListeningDayQueue(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	repeat := one
	repeat.Name = "Four Seasons" // Same ID, different title when recorded again.
	a := listeningDayApp(day, one, two, repeat)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// A pending playlist with the same first song and length must not get credit.
	a.queuedFrom = &queued{from: spotify.HomeItem{List: &spotify.Playlist{ID: "old"}}, first: one.ID, n: 3}
	click(t, tt, repeat.Name)
	a.notePlayedFrom()
	if len(a.playedFrom) != 0 {
		t.Fatal("playing a day put the previous playlist in recently played")
	}
	tracks := a.statsOf[2].days[day].songs
	row := func(want int) {
		t.Helper()
		if got := a.playingDayRow(tracks, a.pl.Current().ID); got != want {
			t.Fatalf("playing row %d, want %d", got, want)
		}
	}
	row(2)
	if !a.pl.AddToQueue(statsSong("c", "晴天", "3", "z")) {
		t.Fatal("could not append to the queue")
	}
	a.pl.ToggleShuffle()
	row(2)
	tracks = append(tracks, one)
	row(2)
	a.pl.ConnectQueue([]spotify.Track{one})
	row(-1)
	a.playQueue(tracks, 0) // Identical songs, unrelated source.
	row(-1)
	a.playQueue([]spotify.Track{two}, 0)
	row(1)
}

// Restarting used to lose the playing repeat even when only one day's queue matched.
func TestListeningDayRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(was func() (string, error)) { sessionPath = was }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	tracks := []spotify.Track{one, two, one}
	a := newTestApp()
	a.playDay(day, tracks, 2)
	a.pl.AddToQueue(statsSong("c", "晴天", "3", "z"))
	a.saveSession()
	days := map[time.Time]*listeningDay{day: {songs: tracks}}
	restore := func(want int) {
		t.Helper()
		b := newTestApp()
		b.settings = defaultSettings()
		b.route = route{page: pageStats, day: day}
		b.statsOf = []stats{{days: days}}
		b.restoreSession()
		tt := ui.NewTester(b.view, 1200, 800)
		tt.Frame()
		if cur := b.pl.Current(); cur == nil || b.playingDayRow(tracks, cur.ID) != want {
			t.Fatalf("wrong restored play, want row %d", want)
		}
	}
	restore(2)
	other := day.AddDate(0, 0, -1)
	days[other] = days[day]
	restore(-1) // Two identical days cannot be distinguished.
	delete(days, other)
	a.playsCleared()
	restore(-1) // The same songs reappearing must not revive a cleared day.
	a.playQueue(tracks, 2)
	a.saveSession()
	restore(-1) // An anonymous queue from another page.
}

// Clicking the video of a later repeat used to leave the queue at its first occurrence.
func TestListeningDayVideoRepeat(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	song := statsSong("a", "四季", "1", "x")
	video := song
	video.Video = true
	a := listeningDayApp(day, song, statsSong("b", "宝船", "2", "y"), video)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click(t, tt, song.Name)
	click(t, tt, mvAction(l10n.T("播放"), "MV"))
	order, pos := a.pl.PlayOrder()
	if !a.nowPlaying || pos < 0 || order[pos] != 2 {
		t.Fatalf("MV opened at %d in %v, want the last play", pos, order)
	}
}

// Play All on a day used to start at row zero even when shuffle was on.
func TestListeningDayShuffle(t *testing.T) {
	was := randomPick
	randomPick = func(int) int { return 1 }
	defer func() { randomPick = was }()

	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	unplayable := spotify.Track{ID: "b", Name: "哑曲", Unplayable: true}
	a := listeningDayApp(day, statsSong("a", "四季", "1", "x"), unplayable, statsSong("c", "晴天", "2", "y"))
	a.pl.ToggleShuffle()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click(t, tt, "播放全部")
	if cur := a.pl.Current(); !a.pl.Shuffle() || cur == nil || cur.ID != "c" {
		t.Fatalf("shuffled day started at %v, want the second playable track", cur)
	}
}
