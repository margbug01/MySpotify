package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// searchApp is on the results of a search that found 25 songs, an artist,
// and an album, a playlist and a podcast.
func searchApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageSearch}
	a.searched = "陈奕迅"
	for i := range 25 {
		a.results = append(a.results, spotify.Track{ID: fmt.Sprint(i), Name: fmt.Sprint("歌", i+1),
			Artists: []spotify.Artist{{Name: "陳奕迅"}}, Album: spotify.Album{Name: "U87"}, Duration: 200000})
	}
	a.found = []spotify.ArtistCard{{ID: "spotify:artist:1", Name: "陳奕迅"}}
	a.foundAlbums = []spotify.Playlist{{ID: "spotify:album:1", Name: "U87", Note: "专辑"}}
	a.foundLists = []spotify.Playlist{{ID: "spotify:playlist:1", Name: "陈奕迅精选"}}
	a.foundShows = []spotify.Playlist{{ID: "spotify:show:1", Name: "粤语时光"}}
	return a
}

// A search lists its first ten songs, which a click plays; "show all"
// lists the rest, and "show less" folds them again.
func TestSearchFoldsSongs(t *testing.T) {
	a := searchApp()
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if _, ok := tt.Find("歌10"); !ok {
		t.Fatal("the tenth song does not show")
	}
	if _, ok := tt.Find("歌11"); ok {
		t.Fatal("the eleventh song shows before asking")
	}
	if err := tt.Click("歌3"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" || len(a.pl.Queue()) != 10 {
		t.Fatalf("playing %v of %d, want 歌3 of the 10 shown", cur, len(a.pl.Queue()))
	}

	if err := tt.Click("显示全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("歌11"); !ok {
		t.Fatal("the eleventh song does not show after asking")
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("歌11"); ok {
		t.Error("the eleventh song still shows after folding")
	}
}

// With NM_FRAMES set, saves a search's results, folded and in full, light
// and dark.
func TestSearchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := searchApp()
		tt := ui.NewTester(a.view, 1200, 1500)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		mode := "light"
		if dark {
			mode = "dark"
		}
		f, _ := os.Create(filepath.Join(dir, "search-"+mode+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
}
