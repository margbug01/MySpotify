package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func newTestApp() *app {
	a := &app{playlists: map[string]*spotify.Playlist{}, loadingPl: map[string]bool{}, plErr: map[string]string{}, lyricAt: -1, queueAt: -1, sideQueueAt: -1,
		artists: map[string]*spotify.ArtistPage{}, loadingAr: map[string]bool{}, arErr: map[string]string{}, loadingRel: map[string]bool{}}
	// Signed in: signed out, every page asks to sign in.
	a.profile = &spotify.Profile{UserID: "listener", Nickname: "听众"}
	a.liked = map[string]bool{} // loaded at sign in: none
	a.art = newArtCache(func(func()) {})
	a.pl = player.New(func(func()) {})
	a.pl.Leads = a.mvLead
	a.pl.SetVolume(0.5)
	return a
}

// testSections returns n sections of the home, six lists each.
func testSections(n int) []spotify.HomeSection {
	var out []spotify.HomeSection
	for i := range n {
		s := spotify.HomeSection{URI: fmt.Sprintf("spotify:section:%d", i), Title: fmt.Sprintf("分区 %d", i), Total: 6}
		for j := range 6 {
			pl := spotify.Playlist{ID: fmt.Sprintf("spotify:playlist:%d-%d", i, j), Name: "歌单"}
			s.Items = append(s.Items, spotify.HomeItem{List: &pl})
		}
		out = append(out, s)
	}
	return out
}

func saveTestFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		return
	}
	file, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, tt.Image()); err != nil {
		file.Close()
		t.Fatal(err)
	}
	file.Close()
}
