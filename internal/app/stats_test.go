package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
	path := filepath.Join(t.TempDir(), "plays.jsonl")
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	if err := writePlay(path, playNote{At: at, Heard: time.Minute, Track: statsSong("a", "一张相片", "1", "x")}); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"at":"2026-11-30T12:05:00+08:00","heard":6`)
	f.Close()
	if err := writePlay(path, playNote{At: at.Add(time.Hour), Heard: time.Minute, Track: statsSong("b", "宝船", "2", "y")}); err != nil {
		t.Fatal(err)
	}
	plays, err := readPlays(path)
	if err != nil || len(plays) != 2 || plays[0].Track.Name != "一张相片" || plays[1].Track.Name != "宝船" {
		t.Fatalf("read %v, %+v", err, plays)
	}
	if err := (&historyLog{path: path}).clear(); err != nil {
		t.Fatal(err)
	}
	if plays, _ := readPlays(path); len(plays) != 0 {
		t.Errorf("after clearing, %d plays are left", len(plays))
	}
}

// The stats page shows the span chosen; its songs play from it, and its
// artists open their page.
func TestStatsPage(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	now := time.Now()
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
