package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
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
	a.showStats(a.statsGen, a.historyAccount(), history.Stamp{}, nil, nil, true)
	tt := ui.NewTester(a.view, 1200, 820)
	tt.Frame()
	if a.route.day != day || len(a.history) != 1 {
		t.Fatal("a read error removed a visit to the day")
	}
	song := statsSong("a", "四季", "1", "x")
	plays := []statsPlay{{At: day, Track: song, Heard: time.Minute}}
	a.statsGen++
	a.showStats(a.statsGen, a.historyAccount(), history.Stamp{}, calendarStats(plays, day), nil, false)
	a.showStats(a.statsGen-1, a.historyAccount(), history.Stamp{}, statsFor(nil, day), nil, false)
	tt.Frame()
	if err := tt.Click(song.Name); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); a.route.day != day || cur == nil || cur.ID != song.ID {
		t.Fatal("the late result displaced the recovered day")
	}
}

// Back and Forward must restore the day in the scope it came from, and
// leaving an account must discard its open day and saved visits.
func TestListeningCalendarScopes(t *testing.T) {
	day := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	a := listeningApp(day, []statsPlay{{At: day, Heard: time.Minute, Track: statsSong("mine", "我的歌", "1", "x")}})
	a.unassignedStats = calendarStats([]statsPlay{{At: day, Heard: time.Minute, Track: statsSong("old", "旧日的歌", "2", "y")}}, day)
	tt := ui.NewTester(a.view, 880, 780)
	tt.Frame()
	click(t, tt, "本机未归属记录")
	click(t, tt, shortDate(day, true))
	click(t, tt, "返回")
	click(t, tt, "当前账号")
	click(t, tt, "前进")
	click(t, tt, "播放全部")
	if q := a.pl.Queue(); len(q) != 1 || q[0].ID != "old" || !a.playSource.unassigned {
		t.Fatalf("opened the same date in the wrong scope: %+v", q)
	}
	click(t, tt, "返回")
	click(t, tt, "当前账号")
	click(t, tt, shortDate(day, true))
	click(t, tt, "播放全部")
	if q := a.pl.Queue(); len(q) != 1 || q[0].ID != "mine" || a.playSource.unassigned {
		t.Fatalf("account day played the wrong queue: %+v", q)
	}
	a.leaveHistory()
	if !a.route.day.IsZero() || a.playSource.dayLen != 0 || a.statsOf != nil || a.unassignedStats != nil || a.pl.Current() != nil || len(a.pl.Queue()) != 0 {
		t.Fatal("day, source or songs survived the account change")
	}
	for r := range a.spots {
		if !r.day.IsZero() {
			t.Fatalf("day survived in navigation: %+v", r)
		}
	}
}

// Clearing local history keeps imports, and undoing an import removes
// its day even if an older read arrives late after either change.
func TestListeningCalendarUndo(t *testing.T) {
	a, tt, deliver := importTester(t)
	post, clock := statsPost, statsNow
	defer func() { statsPost, statsNow = post, clock }()
	statsNow = func() time.Time { return time.Date(2026, 1, 3, 12, 0, 0, 0, time.Local) }
	ready := make(chan func(), 2)
	statsPost = func(_ *app, apply func()) { ready <- apply }
	click(t, tt, "导入")
	deliver()
	click(t, tt, "确认导入")
	deliver()
	b := a.batches[0]
	h := a.playHistory()
	date := time.Date(2026, 1, 1, 20, 39, 35, 0, time.UTC).Local()
	local := history.LocalPlay("local", a.historyAccount(), date, date.Add(time.Minute), time.Minute, statsSong("a", "本机", "1", "x"), history.Origin{})
	if err := h.Stamp().Write(local); err != nil {
		t.Fatal(err)
	}
	a.open(route{page: pageStats})
	(<-ready)()
	tt.Frame()
	click(t, tt, shortDate(date, true))
	if d := a.dayAt(a.route); d == nil || len(d.songs) != 3 {
		t.Fatalf("missing local or imported play: %+v", d)
	}
	a.loadStats()
	beforeClear := <-ready
	if err := h.ClearPlays(); err != nil {
		t.Fatal(err)
	}
	a.playsCleared()
	(<-ready)()
	beforeClear()
	tt.Frame()
	click(t, tt, shortDate(date, true))
	d := allDays(a.statsOf)[a.route.day]
	if d == nil || len(d.songs) != 2 || d.heard != 121346*time.Millisecond || d.top == nil || d.top.Name != "Song" {
		t.Fatalf("merged or invalid rows counted twice: %+v", d)
	}
	a.loadStats()
	stale := <-ready
	a.editBatch(b, true)
	deliver()
	(<-ready)()
	stale()
	tt.Frame()
	if !a.route.day.IsZero() || len(allDays(a.statsOf)) != 0 || a.statsOf[2].plays != 0 || len(a.batches) != 0 {
		t.Fatalf("undone day returned: %+v, %+v", a.route, a.statsOf)
	}
}

// Remaining on a day's songs across midnight used to leave yesterday
// and the expired first day on the four-week calendar after Back.
func TestListeningCalendarRollover(t *testing.T) {
	a := historyApp(t)
	a.route = route{page: pageStats}
	post, clock := statsPost, statsNow
	defer func() { statsPost, statsNow = post, clock }()
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	statsNow = func() time.Time { return now }
	ready := make(chan func(), 4)
	statsPost = func(_ *app, apply func()) { ready <- apply }
	h := a.playHistory()
	for _, i := range []int{-27, 0} {
		at := now.AddDate(0, 0, i).Add(-time.Hour)
		p := history.LocalPlay(fmt.Sprint(i), a.historyAccount(), at, at.Add(time.Minute), time.Minute, statsSong("s", "四季", "1", "x"), history.Origin{})
		if err := h.Stamp().Write(p); err != nil {
			t.Fatal(err)
		}
	}
	a.loadStats()
	(<-ready)()
	tt := ui.NewTester(a.view, 1200, 820)
	tt.Frame()
	click(t, tt, shortDate(now, true))
	gen := a.statsGen
	now = now.Add(2 * time.Minute)
	tt.Advance(2 * time.Minute)
	tt.Frame()
	click(t, tt, "返回")
	if a.statsGen != gen+1 {
		t.Fatalf("expected exactly one read at midnight, got %d", a.statsGen-gen)
	}
	(<-ready)()
	tt.Frame()
	if s := a.statsOf[0]; s.plays != 1 || s.today.Year() != 2027 || len(s.days) != 1 || a.statsOf[2].plays != 2 {
		t.Fatalf("stale four-week window: %+v", s)
	}
	if _, ok := tt.Find(shortDate(now.AddDate(0, 0, -28), true)); ok {
		t.Fatal("the expired day is still in the calendar")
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
	a.statsOf = calendarStats([]statsPlay{{At: day, Heard: time.Minute, Track: song}}, day.Add(time.Hour))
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
