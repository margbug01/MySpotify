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
	spans := statsFor(plays, now)
	month := spans[0]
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
	all := spans[2]
	if got := names(all.songs); got[0] != "晴天" {
		t.Errorf("all time, the songs go %v; 晴天, played as often for an hour more, comes first", got)
	}
}

// Every calendar ranks the day's songs by repeats, duration and recency,
// even when the winner lacks artwork or was played in a previous year.
func TestStatsDayTop(t *testing.T) {
	today := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	month := today.AddDate(0, 0, -1)
	half := today.AddDate(0, 0, -90)
	history := today.AddDate(-2, 0, 0)
	a, b := statsSong("a", "宝船", "1", "x"), statsSong("b", "晴天", "2", "y")
	missing := a
	a.Album.PicURL, b.Album.PicURL = "cover-a", "cover-b"
	incomplete := spotify.Track{ID: a.ID}
	spans := statsFor([]playNote{
		{At: history, Heard: time.Minute, Track: a},
		{At: history.Add(time.Minute), Heard: 10 * time.Minute, Track: b},
		{At: history.Add(time.Hour), Heard: time.Minute, Track: incomplete},
		{At: half.Add(time.Hour), Heard: time.Minute, Track: b},
		{At: half, Heard: time.Minute, Track: a},
		{At: month, Heard: time.Minute, Track: a},
		{At: today, Heard: 2 * time.Minute, Track: missing},
		{At: today.Add(time.Hour), Heard: time.Minute, Track: b},
	}, today.Add(2*time.Hour))
	old := spans[2].days[history]
	if old.top == nil || old.top.ID != a.ID || old.top.Album.PicURL != a.Album.PicURL || old.top.ArtistNames() != a.ArtistNames() {
		t.Fatalf("the most played song should use its earlier credits and cover: %+v", old.top)
	}
	if len(old.songs) != 3 || old.songs[1].ID != b.ID || old.songs[2].Name != "" || old.songs[2].Album.PicURL != "" {
		t.Fatal("picking a representative play changed the replay queue")
	}
	if top := spans[1].days[half].top; top == nil || top.ID != b.ID {
		t.Fatalf("the last play should break a tie: %+v", top)
	}
	if top := spans[0].days[month].top; top == nil || top.ID != a.ID {
		t.Fatalf("a single play should win its day: %+v", top)
	}
	for i, s := range spans {
		if top := s.days[today].top; top == nil || top.ID != a.ID || top.Album.PicURL != "" {
			t.Fatalf("span %d should show the longer listen even without artwork: %+v", i, top)
		}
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
	if err := clearPlays(path); err != nil {
		t.Fatal(err)
	}
	if plays, _ := readPlays(path); len(plays) != 0 {
		t.Errorf("after clearing, %d plays are left", len(plays))
	}
}

// Browsing even an empty year used to filter the all-time total and
// the ranked songs queued when a row was clicked.
func TestStatsPage(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local)
	old, recent := statsSong("o", "晴天", "3", "x"), statsSong("r", "一张相片", "1", "y")
	plays := []playNote{{At: now.AddDate(-2, 0, 0), Heard: time.Hour, Track: old}, {At: now.Add(-time.Hour), Heard: time.Minute, Track: recent}}
	a := listeningApp(now, plays)
	tt := ui.NewTester(a.view, 1200, 1300)
	tt.Frame()
	play := func(song spotify.Track) {
		t.Helper()
		if !tt.HasText(listened(time.Hour + time.Minute)) {
			t.Fatal("the all-time duration lost plays outside the calendar year")
		}
		click(t, tt, song.Name)
		if cur := a.pl.Current(); cur == nil || cur.ID != song.ID {
			t.Fatalf("clicking %s played %v", song.Name, cur)
		}
		if q := a.pl.Queue(); len(q) != 2 || q[0].ID != old.ID || q[1].ID != recent.ID {
			t.Fatalf("expected both years' songs in ranked order, got %+v", q)
		}
	}
	if _, ok := tt.Find(old.Name); ok {
		t.Fatal("a song from two years ago is among the last four weeks'")
	}
	click(t, tt, "全部")
	play(old)
	click(t, tt, "上一年")
	if a.statsYear != 2025 {
		t.Fatal("could not browse the year with no plays")
	}
	play(recent)
	click(t, tt, "下一年")
	if a.statsYear != 2026 {
		t.Fatal("could not return to the current year")
	}
	play(old)
	click(t, tt, "歌手3")
	if a.route.page != pageArtist || a.route.artist != "spotify:artist:3" {
		t.Errorf("clicking the top artist opens %+v", a.route)
	}
}
