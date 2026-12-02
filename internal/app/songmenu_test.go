package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestSongMenuCopies(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	tr := spotify.Track{ID: "1859245776", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}, {Name: "小明"}}, Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()

	for _, c := range []struct{ item, want string }{
		{"复制歌名", "宝船"},
		{"复制歌名和歌手", "宝船 - DOUDOU, 小明"},
		{"复制链接", "https://open.spotify.com/track/1859245776"},
	} {
		if err := tt.Click("更多"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click(c.item); err != nil {
			t.Fatalf("click %s: %v; texts %q", c.item, err, tt.Texts())
		}
		tt.Frame()
		if a.npSongMenuOpen {
			t.Errorf("%s left Now Playing song menu open", c.item)
		}
		if copied != c.want {
			t.Errorf("%s copied %q, want %q", c.item, copied, c.want)
		}
	}
}

func TestSongMenuOnRightClick(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists["42"] = &spotify.Playlist{ID: "42", Name: "飙升榜", Tracks: []spotify.Track{
		{ID: "1", Name: "一张相片", Artists: []spotify.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: "2", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, playlist: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"下一首播放", "添加到待播清单", "开启电台", "-", "复制歌名", "复制歌名和歌手", "-", "复制链接", "-", "查看歌曲", "查看制作人员", "-", "添加到歌单"}; !slices.Equal(got, want) {
		t.Fatalf("the menu shows %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("复制链接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if want := "https://open.spotify.com/track/2"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	if a.pl.Current() != nil {
		t.Error("the right click played the song")
	}
}

// A song's menu plays it after the one playing, or queues it at the end.
func TestSongMenuQueues(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "8", Name: "正在放"}, {ID: "9", Name: "接着放"}})
	a.playlists["42"] = &spotify.Playlist{ID: "42", Name: "飙升榜", Tracks: []spotify.Track{
		{ID: "1", Name: "一张相片", Artists: []spotify.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: "2", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, playlist: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, c := range []struct{ song, item string }{{"宝船", "添加到待播清单"}, {"一张相片", "下一首播放"}} {
		if err := tt.RightClick(c.song); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
	}
	order, at := a.pl.PlayOrder()
	var got []string
	for _, k := range order[at:] {
		got = append(got, a.pl.Queue()[k].Name)
	}
	if want := []string{"正在放", "一张相片", "接着放", "宝船"}; !slices.Equal(got, want) {
		t.Errorf("plays %v, want %v", got, want)
	}
}

// TestSongMenuCopiesLyrics: the playing song's menu copies its lyrics as
// plain text, a line to a line with its translation under it, a blank line
// where the song pauses; a song that is not playing has no lyrics to copy.
func TestSongMenuCopiesLyrics(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "1", Name: "一张相片", Duration: 200000}})
	a.pl.SetLyrics([]lyrics.Line{
		{At: time.Second, Text: "first"},
		{At: 2 * time.Second, Text: "second", Translation: "secondo"},
		{At: 3 * time.Second},
		{At: 4 * time.Second},
		{At: 5 * time.Second, Text: " third "},
		{At: 6 * time.Second},
	})
	a.playlists["42"] = &spotify.Playlist{ID: "42", Name: "飙升榜", Tracks: []spotify.Track{
		{ID: "1", Name: "一张相片", Duration: 200000},
		{ID: "2", Name: "宝船", Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, playlist: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "复制歌词") {
		t.Errorf("a song that is not playing offers its lyrics: %q", tt.Menu())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if err := tt.RightClick("一张相片"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制歌词"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if want := "first\nsecond\nsecondo\n\nthird"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
}

// Now Playing's song menu opens, keeps its submenu open when earlier items
// appear (lyrics loading), closes on Escape/pane switch/leaving Now Playing,
// and works in the stage bar too.
func TestNowPlayingSongMenuGlass(t *testing.T) {
	flatGenie(t)
	var copied string
	realCopy := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = realCopy }()

	type addCall struct {
		pid string
		ids []string
	}
	added := make(chan addCall, 1)
	realAdd := addToPlaylist
	addToPlaylist = func(pid string, ids ...string) error {
		added <- addCall{pid: pid, ids: ids}
		return nil
	}
	defer func() { addToPlaylist = realAdd }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &spotify.Profile{UserID: "u1"}
	a.mine = []spotify.Playlist{{ID: "pl1", Name: "睡前"}}
	a.npArt = &artwork{tint: ui.RGB(145, 115, 68)}
	tr := spotify.Track{ID: "1859245776", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !a.npSongMenuOpen {
		t.Fatal("Now Playing song menu did not open")
	}
	saveTestFrame(t, tt, "np-songmenu-glass.png")

	if err := tt.Click("添加到歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("睡前") {
		t.Fatalf("playlist submenu did not open; texts %q", tt.Texts())
	}
	saveTestFrame(t, tt, "np-songmenu-submenu-glass.png")

	// Lyrics arriving inserts an item above the submenu; stable keys keep it open.
	a.pl.SetLyrics([]lyrics.Line{{Text: "line"}})
	tt.Frame()
	if !tt.HasText("睡前") {
		t.Fatalf("playlist submenu closed when lyrics loaded; texts %q", tt.Texts())
	}

	if err := tt.Click("睡前"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.npSongMenuOpen {
		t.Fatal("choosing submenu item left song menu open")
	}
	select {
	case got := <-added:
		if got.pid != "pl1" || !slices.Equal(got.ids, []string{"1859245776"}) {
			t.Fatalf("addToPlaylist(%q, %v), want (pl1, [1859245776])", got.pid, got.ids)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for addToPlaylist")
	}

	// Escape closes the open menu.
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.npSongMenuOpen {
		t.Fatal("Escape did not close Now Playing song menu")
	}

	// Switching panes closes the open menu.
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.npSongMenuOpen {
		t.Fatal("switching Now Playing pane left song menu open")
	}

	// Leaving Now Playing closes the open menu.
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.npSongMenuOpen {
		t.Fatal("leaving Now Playing left song menu open")
	}

	// Stage pane also opens and closes the Liquid Glass song menu.
	a.nowPlaying, a.npPane = true, paneStage
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !a.npSongMenuOpen || !tt.HasText("复制歌名") {
		t.Fatalf("stage song menu did not open (open=%v)", a.npSongMenuOpen)
	}
	if err := tt.Click("复制歌名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.npSongMenuOpen || copied != "宝船" {
		t.Fatalf("stage song menu item failed: open=%v copied=%q", a.npSongMenuOpen, copied)
	}
}
