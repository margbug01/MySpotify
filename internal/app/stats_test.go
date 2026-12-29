package app

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// statsSong is a song of the stats tests, by artist ar on album al.
func statsSong(id, name, ar, al string) spotify.Track {
	return spotify.Track{ID: id, Name: name, Duration: 200000,
		Artists: []spotify.Artist{{ID: ar, Name: "歌手" + ar}}, Album: spotify.Album{ID: "spotify:album:" + al, Name: "专辑" + al}}
}

// A song counts once it has been heard 30 seconds, or half of a short one,
// pauses aside; one skipped before that does not, nor an episode.
func TestHearingCountsPlays(t *testing.T) {
	var h hearing
	at := time.Date(2026, 11, 1, 20, 0, 0, 0, time.Local)
	a, b := statsSong("a", "一张相片", "1", "x"), statsSong("b", "宝船", "2", "y")
	short := statsSong("s", "间奏", "1", "x")
	short.Duration = 40000
	ep := statsSong("e", "一集", "3", "z")
	ep.Episode = true
	step := func(d time.Duration, tr *spotify.Track, sounding bool) (playNote, bool) {
		at = at.Add(d)
		return h.hear(at, tr, sounding)
	}
	step(0, &a, true)
	step(20*time.Second, &a, false) // paused at 0:20
	step(time.Hour, &a, true)       // the hour paused is not heard
	n, ok := step(15*time.Second, &b, true)
	if !ok || n.Track.ID != "a" || n.Heard != 35*time.Second {
		t.Fatalf("after 35 seconds of a: counted %v, %+v", ok, n)
	}
	if _, ok := step(10*time.Second, &short, true); ok {
		t.Fatal("b counted after 15 seconds")
	}
	if n, ok := step(25*time.Second, &ep, true); !ok || n.Track.ID != "s" {
		t.Fatalf("25 seconds of a 40-second song did not count: %v", ok)
	}
	if _, ok := step(10*time.Minute, nil, false); ok {
		t.Fatal("an episode counted")
	}
}

// A Connect handoff with only the URI used to erase the length of a short song and lose a qualifying play.
func TestHearingKeepsShortSongOnHandoff(t *testing.T) {
	var h hearing
	at := time.Unix(1000, 0)
	song := statsSong("s", "间奏", "1", "x")
	song.Duration = 40000
	start := song
	start.Artists = nil
	h.hear(at, &start, true)
	h.hear(at.Add(time.Second), &spotify.Track{ID: song.ID, Artists: song.Artists}, true)
	h.hear(at.Add(21*time.Second), &spotify.Track{ID: song.ID}, false)
	n, ok := h.hear(at.Add(time.Minute), nil, false)
	if !ok || n.Heard != 21*time.Second || n.Track.Duration != song.Duration || n.Track.Name != song.Name ||
		n.Track.ArtistNames() != song.ArtistNames() || n.Track.Album.ID != song.Album.ID {
		t.Fatalf("after handoff: counted %v, %+v", ok, n)
	}
}

// The tops go by plays, then by time heard, and a span counts its plays
// only; an artist named by URI and by ID is one.
func TestTallyTops(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	a, b, c := statsSong("a", "一张相片", "1", "x"), statsSong("b", "宝船", "2", "y"), statsSong("c", "晴天", "3", "x")
	viaConnect := a
	viaConnect.Artists = []spotify.Artist{{ID: "spotify:artist:1", Name: "歌手1"}}
	plays := []playNote{
		{At: now.AddDate(-1, 0, 0), Heard: time.Hour, Track: c},
		{At: now.AddDate(0, 0, -1), Heard: 3 * time.Minute, Track: a},
		{At: now.AddDate(0, 0, -2), Heard: time.Minute, Track: viaConnect},
		{At: now.AddDate(0, 0, -3), Heard: 3 * time.Minute, Track: b},
		{At: now.AddDate(0, 0, -4), Heard: 3 * time.Minute, Track: b},
		{At: now.AddDate(0, 0, -5), Heard: time.Minute, Track: c},
	}
	names := func(tracks []spotify.Track) []string {
		var out []string
		for _, tr := range tracks {
			out = append(out, tr.Name)
		}
		return out
	}
	month := tally(plays, now.AddDate(0, 0, -28))
	if got, want := names(month.songs), []string{"宝船", "一张相片", "晴天"}; !slices.Equal(got, want) {
		t.Errorf("the month's songs %v, want %v", got, want)
	}
	if month.plays != 5 || month.heard != 11*time.Minute {
		t.Errorf("the month counts %d plays over %v, want 5 over 11m", month.plays, month.heard)
	}
	if len(month.artists) != 3 || month.artists[0].Name != "歌手2" || month.artists[1].ID != "spotify:artist:1" {
		t.Errorf("the month's artists %+v, want 歌手2 then 歌手1 once", month.artists)
	}
	if len(month.albums) != 2 || month.albums[0].ID != "spotify:album:x" {
		t.Errorf("the month's albums %+v, want x first, played thrice", month.albums)
	}
	all := tally(plays, time.Time{})
	if got := names(all.songs); got[0] != "晴天" {
		t.Errorf("all time, the songs go %v; 晴天, played as often for an hour more, comes first", got)
	}
}

// Plays kept are read back, past a line a crash cut short, and clearing
// forgets them.
func TestPlaysKept(t *testing.T) {
	log := &history.Log{Dir: t.TempDir()}
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	write := func(id string) {
		t.Helper()
		n := history.LocalPlay(id, "listener", at, at.Add(time.Minute), time.Minute, statsSong(id, id, "1", "x"), history.Origin{})
		if err := log.Stamp().Write(n); err != nil {
			t.Fatal(err)
		}
	}
	write("a")
	f, err := os.OpenFile(history.Paths(log.Dir).Plays, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"ts":"2026-11-30T12:05:00+08:00","ms_played":6`); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	write("b")
	plays, _, err := history.ReadPlays(log.Dir, "listener")
	if err != nil || len(plays) != 2 || plays[0].Track().ID != "a" || plays[1].Track().ID != "b" {
		t.Fatalf("read %v, %+v", err, plays)
	}
	if err := log.ClearPlays(); err != nil {
		t.Fatal(err)
	}
	if plays, _, err := history.ReadPlays(log.Dir, "listener"); err != nil || len(plays) != 0 {
		t.Errorf("after clearing, %d plays are left (%v)", len(plays), err)
	}
}

// The stats page shows the span chosen; its songs play from it, and its
// artists open their page.
func TestStatsPage(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	now := time.Unix(60000000, 0)
	old, recent := statsSong("o", "晴天", "3", "x"), statsSong("r", "一张相片", "1", "y")
	plays := []playNote{{At: now.AddDate(-1, 0, 0), Heard: time.Hour, Track: old}, {At: now.Add(-time.Hour), Heard: time.Minute, Track: recent}}
	for _, span := range statsSpans {
		since := time.Time{}
		if span > 0 {
			since = now.Add(-span)
		}
		a.statsOf = append(a.statsOf, tally(plays, since))
	}
	a.route = route{page: pageStats}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("晴天"); ok {
		t.Fatal("a song played a year ago is among the last four weeks'")
	}
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("晴天"); err != nil {
		t.Fatalf("all time does not list 晴天: %v", err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "o" {
		t.Errorf("clicking the top song plays %v", cur)
	}
	if err := tt.Click("歌手3"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.route.artist != "spotify:artist:3" {
		t.Errorf("clicking the top artist opens %+v", a.route)
	}
}

// A valid song without an ID contributes to time and count, never to the replay queue.
func TestStatsWithUnknownTracks(t *testing.T) {
	now := time.Unix(6000000, 0)
	rows := []history.Play{
		{TS: now, MSPlayed: new(int64(180000)), TrackURI: "spotify:track:a"},
		{TS: now, MSPlayed: new(int64(60000)), TrackName: "No URI"},
		{TS: now, MSPlayed: new(int64(5000)), TrackURI: "spotify:track:b", MySpotify: history.Details{DurationMS: 240000}},
		{TS: now, MSPlayed: new(int64(21000)), TrackName: "Length unknown"},
	}
	s := statsFor(rows, now)[0]
	if s.heard != 4*time.Minute || s.plays != 2 || len(s.songs) != 1 || s.songs[0].ID != "a" {
		t.Fatalf("stats: %+v", s)
	}
}

// The two scopes used to be mixed into the same ranking and playback queue.
func TestStatsUnassignedQueue(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageStats}
	at := time.Unix(60000000, 0)
	a.statsOf = []stats{tally([]playNote{{At: at, Heard: 3 * time.Minute, Track: statsSong("mine", "我的歌", "1", "x")}}, time.Time{})}
	a.unassignedStats = []stats{tally([]playNote{{At: at, Heard: 2 * time.Minute, Track: statsSong("old", "旧日的歌", "2", "y")}}, time.Time{})}
	a.pl.Control = func(action string, value any) bool {
		if action == "play" {
			a.pl.Cue(value.(player.QueueRequest).Tracks)
		}
		return true
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, scope := range []struct{ label, song, id string }{
		{"本机未归属记录", "旧日的歌", "old"}, {"当前账号", "我的歌", "mine"},
	} {
		click(t, tt, scope.label)
		tt.Advance(time.Second)
		tt.Frame()
		saveTestFrame(t, tt, "history-"+scope.id+".png")
		click(t, tt, scope.song)
		if queue := a.pl.Queue(); len(queue) != 1 || queue[0].ID != scope.id {
			t.Fatalf("%s queued %+v", scope.label, queue)
		}
	}
}

// A read that finishes after clearing, switching accounts or a newer load cannot repopulate stats.
func TestLateStats(t *testing.T) {
	a := historyApp(t)
	old := []stats{{plays: 1}}
	h := a.playHistory()
	stamp := h.Stamp()
	account, gen := a.historyAccount(), a.statsGen
	a.showStats(gen, account, stamp, old, old)
	if a.statsOf == nil || a.unassignedStats == nil {
		t.Fatal("current read was discarded")
	}
	a.resetStats()
	a.showStats(gen, account, stamp, old, old)
	if a.statsOf != nil || a.unassignedStats != nil {
		t.Fatal("old read replaced newer stats")
	}
	a.profile = &spotify.Profile{UserID: "second"}
	a.showStats(a.statsGen, account, stamp, old, old)
	if a.statsOf != nil || a.unassignedStats != nil {
		t.Fatal("saw another account's stats")
	}
	if err := h.ClearPlays(); err != nil {
		t.Fatal(err)
	}
	a.showStats(a.statsGen, a.historyAccount(), stamp, old, old)
	if a.statsOf != nil || a.unassignedStats != nil {
		t.Fatal("cleared plays came back")
	}
}
