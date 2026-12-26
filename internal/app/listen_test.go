package app

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/shazam"
	"vinyl/internal/spotify"
)

// The button listens from the source chosen, as a click on the microphone
// chose it; clicked again it stops, and what the stopped recording comes
// to never shows.
func TestListenButtonRecordsAndStops(t *testing.T) {
	old := recognize
	defer func() { recognize = old }()
	asked := make(chan shazam.Source, 1)
	stopped := make(chan struct{})
	recognize = func(ctx context.Context, src shazam.Source, level func(float32), recorded func()) heard {
		asked <- src
		<-ctx.Done()
		close(stopped)
		return heard{err: ctx.Err()}
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageListen}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("麦克风"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("开始识别"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if src := <-asked; src != shazam.Microphone || a.listen.phase != listenRecording {
		t.Fatalf("listening from %v, phase %v", src, a.listen.phase)
	}
	gen := a.listen.gen
	if err := tt.Click("停止识别"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	<-stopped
	if a.listen.phase != listenIdle {
		t.Fatalf("phase %v after stopping", a.listen.phase)
	}
	a.heard(gen, shazam.Microphone, heard{match: &shazam.Match{Title: "迟到的"}})
	if a.listen.match != nil {
		t.Fatal("a stopped recording's song showed")
	}
}

// A recording that fails says so: it once read as a lost connection, as
// any failure but a missing device did.
func TestRecordingFailureSaysSo(t *testing.T) {
	old := record
	defer func() { record = old }()
	record = func(context.Context, shazam.Source, time.Duration, func(float32)) ([]float32, int, int, error) {
		return nil, 0, 0, errors.New("shazam: Initialize: 0x88890004")
	}
	a := newTestApp()
	a.listen.gen = 1
	a.heard(1, shazam.Microphone, recognize(context.Background(), shazam.Microphone, nil, func() {}))
	if a.listen.err != "录音失败，请检查声音设备后再试" {
		t.Fatalf("says %q", a.listen.err)
	}
}

// A song recognized shows Spotify's track of it first, ahead of a cover
// Spotify's search put higher, and its play button plays that track.
func TestHeardSongPlays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageListen}
	a.listen.gen = 1
	a.listen.phase = listenMatching
	cover := spotify.Track{ID: "c", Name: "富士山下 (Cover)", Artists: []spotify.Artist{{Name: "某某"}}, Duration: 250000}
	song := spotify.Track{ID: "s", Name: "富士山下", Artists: []spotify.Artist{{Name: "陳奕迅"}}, Album: spotify.Album{Name: "What's Going On...?"}, Duration: 259000}
	a.heard(1, shazam.System, heard{
		match:  &shazam.Match{Title: "富士山下", Artist: "陳奕迅", Album: "What's Going On...?"},
		tracks: []spotify.Track{cover, song},
	})
	if !a.listen.exact || len(a.listen.tracks) != 2 || a.listen.tracks[0].ID != "s" {
		t.Fatalf("exact %v, tracks %v", a.listen.exact, a.listen.tracks)
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != "s" || len(a.pl.Queue()) != 1 {
		t.Fatalf("playing %v of %d, want 富士山下 alone", cur, len(a.pl.Queue()))
	}
}

// Spotify's tracks go by how surely each is the song Shazam named: a
// title the same but for a version's brackets or suffix, by an artist
// Shazam credits, first; one Spotify won't play after those it will; and
// those sharing neither title nor artist left out.
func TestRankMatches(t *testing.T) {
	m := &shazam.Match{Title: "Blinding Lights", Artist: "The Weeknd & Rosalía"}
	track := func(id, name, artist string, unplayable bool) spotify.Track {
		return spotify.Track{ID: id, Name: name, Artists: []spotify.Artist{{Name: artist}}, Unplayable: unplayable}
	}
	got := rankMatches(m, []spotify.Track{
		track("karaoke", "Blinding Lights (Karaoke)", "Karaoke Stars", false),
		track("other", "Save Your Tears", "Someone", false),
		track("gone", "Blinding Lights", "The Weeknd", true),
		track("remaster", "Blinding Lights - Remastered 2024", "The Weeknd", false),
		track("partial", "Blinding", "Nobody", false),
	})
	var ids []string
	for _, t := range got {
		ids = append(ids, t.ID)
	}
	if want := []string{"remaster", "karaoke", "gone", "partial"}; !slices.Equal(ids, want) {
		t.Fatalf("ranked %v, want %v", ids, want)
	}
	if leadArtist("The Weeknd & Rosalía") != "The Weeknd" || leadArtist("A feat. B, C") != "A" {
		t.Fatal("first artist")
	}
}

// With NM_FRAMES set, saves the song recognition page listening, and with a
// song recognized, light and dark.
func TestListenFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.route = route{page: pageListen}
		tt := ui.NewTester(a.view, 1200, 900)
		tt.SetDark(dark)
		suffix := map[bool]string{false: "light", true: "dark"}[dark]
		save := func(name string) {
			tt.Advance(700 * time.Millisecond)
			tt.Frame()
			f, _ := os.Create(filepath.Join(dir, name+"-"+suffix+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
		a.listen.gen, a.listen.phase, a.listen.started = 1, listenRecording, tt.Now()
		save("listen-recording")
		a.heard(1, shazam.System, heard{
			match: &shazam.Match{Title: "富士山下", Artist: "陳奕迅", Album: "What's Going On...?", Year: "2006"},
			tracks: []spotify.Track{
				{ID: "s", Name: "富士山下", Artists: []spotify.Artist{{Name: "陳奕迅"}}, Album: spotify.Album{Name: "What's Going On...?"}, Duration: 259000},
				{ID: "l", Name: "富士山下 (Live)", Artists: []spotify.Artist{{Name: "陳奕迅"}}, Album: spotify.Album{Name: "DUO 陳奕迅 2010 演唱會"}, Duration: 280000},
			},
		})
		save("listen-found")
	}
}

// The tray's song recognition opens the page from wherever the window was,
// Now Playing too, and listens at once; chosen again, it stops.
func TestTrayListens(t *testing.T) {
	old := recognize
	defer func() { recognize = old }()
	asked := make(chan shazam.Source, 1)
	recognize = func(ctx context.Context, src shazam.Source, level func(float32), recorded func()) heard {
		asked <- src
		<-ctx.Done()
		return heard{err: ctx.Err()}
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.route, a.nowPlaying = route{page: pageHome}, true
	a.listenFromTray()
	if src := <-asked; src != shazam.System || a.route.page != pageListen || a.nowPlaying || !a.listen.busy() {
		t.Fatalf("from %v, on page %v (now playing %v), busy %v", src, a.route.page, a.nowPlaying, a.listen.busy())
	}
	a.listenFromTray()
	if a.listen.busy() || a.route.page != pageListen {
		t.Fatalf("busy %v on page %v after stopping", a.listen.busy(), a.route.page)
	}
}

// Searching Spotify from the card of a song with only close matches opens
// the search: it used to search at once, from the header of the list of
// those matches, which reset the list as it was being built and hung the
// window.
func TestSearchFromCloseMatches(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageListen}
	a.listen.gen = 1
	a.heard(1, shazam.System, heard{
		match:  &shazam.Match{Title: "小情歌", Artist: "sodagreen"},
		tracks: []spotify.Track{{ID: "x", Name: "小情歌", Artists: []spotify.Artist{{Name: "某某"}}, Duration: 200000}},
	})
	if a.listen.exact || len(a.listen.tracks) != 1 {
		t.Fatalf("exact %v, %d tracks", a.listen.exact, len(a.listen.tracks))
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("在 Spotify 上搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageSearch || a.searched != "小情歌 sodagreen" {
		t.Fatalf("on page %v, searched %q", a.route.page, a.searched)
	}
}

// A song Shazam credits by another name of its artist, sodagreen for
// 蘇打綠, is found by its title alone, and is the song for its album being
// the one Shazam names.
func TestFindsArtistByAnotherName(t *testing.T) {
	old := searchTracks
	defer func() { searchTracks = old }()
	song := spotify.Track{ID: "s", Name: "小情歌", Artists: []spotify.Artist{{Name: "蘇打綠"}}, Album: spotify.Album{Name: "小宇宙"}}
	searchTracks = func(q string, limit int) ([]spotify.Track, error) {
		if q == "小情歌" {
			return []spotify.Track{{ID: "c", Name: "小情歌", Artists: []spotify.Artist{{Name: "翻唱者"}}}, song}, nil
		}
		return []spotify.Track{{ID: "o", Name: "Other", Artists: []spotify.Artist{{Name: "Someone"}}}}, nil
	}
	m := &shazam.Match{Title: "小情歌", Artist: "sodagreen", Album: "小宇宙"}
	tracks, err := findOnSpotify(m)
	if err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.listen.gen = 1
	a.heard(1, shazam.System, heard{match: m, tracks: tracks})
	if !a.listen.exact || a.listen.tracks[0].ID != "s" {
		t.Fatalf("exact %v, first %v", a.listen.exact, a.listen.tracks)
	}
}
