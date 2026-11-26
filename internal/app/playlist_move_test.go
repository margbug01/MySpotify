package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// move is a move asked of Spotify: the songs' places, and the place they
// go after, or before the first, at the top.
type move struct {
	pid          string
	uids         []string
	after, first string
}

// moveApp is editTestApp with three songs in playlist 10, and the moves
// asked of Spotify sent to the channel.
func moveApp(t *testing.T) (*app, chan move) {
	t.Helper()
	calls := make(chan move, 4)
	moveInPlaylist = func(pid string, uids []string, after, first string) error {
		calls <- move{pid, uids, after, first}
		return nil
	}
	t.Cleanup(func() { moveInPlaylist = spotify.MoveInPlaylist })
	a := editTestApp()
	tracks := &a.playlists[pl10].Tracks
	*tracks = append(*tracks, spotify.Track{ID: "3", UID: "u3", Name: "晴天", Artists: []spotify.Artist{{Name: "周杰伦"}}, Duration: 200000})
	return a, calls
}

// listed is the names of the playlist 10, in the order it lists them.
func listed(a *app) []string {
	var names []string
	for _, tr := range a.playlists[pl10].Tracks {
		names = append(names, tr.Name)
	}
	return names
}

// A song of the listener's playlist moves up and down from its menu: its
// row moves at once, and Spotify is told to put it after the song above it,
// or at the top.
func TestMoveSongFromMenu(t *testing.T) {
	a, calls := moveApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	pick := func(song, item string) {
		t.Helper()
		if err := tt.RightClick(song); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
	}
	pick("一张相片", "下移")
	if got, want := <-calls, (move{pl10, []string{"u1"}, "u2", ""}); !slices.Equal(got.uids, want.uids) || got.pid != want.pid || got.after != want.after {
		t.Errorf("moving a song down asked %+v, want %+v", got, want)
	}
	if got, want := listed(a), []string{"宝船", "一张相片", "晴天"}; !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
	pick("晴天", "上移")
	if got, want := <-calls, (move{pl10, []string{"u3"}, "u2", ""}); !slices.Equal(got.uids, want.uids) || got.after != want.after {
		t.Errorf("moving a song up asked %+v, want %+v", got, want)
	}
	pick("晴天", "上移")
	if got := <-calls; got.after != "" || got.first != "u2" || !slices.Equal(got.uids, []string{"u3"}) {
		t.Errorf("moving a song to the top asked %+v, want it before u2", got)
	}
	if got, want := listed(a), []string{"晴天", "宝船", "一张相片"}; !slices.Equal(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
	// The first song has no way up, nor the last any down.
	if err := tt.RightClick("晴天"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "上移") {
		t.Errorf("the first song can move up: %q", tt.Menu())
	}
}

// A song dragged to another place in the playlist goes there.
func TestMoveSongByDragging(t *testing.T) {
	a, calls := moveApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	from, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("no row")
	}
	to, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no row")
	}
	x, y, ty := from.X+from.W/2, from.Y+from.H/2, to.Y+6
	tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Move(x, y+(ty-y)*float32(i)/8)
	}
	tt.Release(x, ty)
	tt.Advance(time.Second)
	tt.Frame()
	if got, want := listed(a), []string{"一张相片", "晴天", "宝船"}; !slices.Equal(got, want) {
		t.Fatalf("after dragging 晴天 above 宝船: %v, want %v", got, want)
	}
	if got := <-calls; got.after != "u1" || !slices.Equal(got.uids, []string{"u3"}) {
		t.Errorf("asked %+v, want u3 after u1", got)
	}
}

// A playlist the listener only saved cannot be rearranged, nor can one a
// filter narrows: the rows are not the playlist's then.
func TestNoMovingWhereTheListIsNotTheirs(t *testing.T) {
	a, _ := moveApp(t)
	a.playlists[pl20] = &spotify.Playlist{ID: pl20, Name: "飙升榜", Tracks: a.playlists[pl10].Tracks}
	a.route = route{page: pagePlaylist, playlist: pl20}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "上移") || slices.Contains(tt.Menu(), "下移") {
		t.Errorf("a saved playlist offers moving: %q", tt.Menu())
	}
}

// A move Spotify turns down puts the rows back as they were, and a toast
// says so.
func TestMoveSongRefused(t *testing.T) {
	a, calls := moveApp(t)
	pl := a.playlists[pl10]
	before := pl.Tracks
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("晴天"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("上移"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	<-calls
	a.moveRefused(pl10, pl, before)
	if got, want := listed(a), []string{"一张相片", "宝船", "晴天"}; !slices.Equal(got, want) {
		t.Errorf("after the refusal the playlist lists %v, want %v as before", got, want)
	}
	if a.toast != "移动失败，请稍后再试" {
		t.Errorf("the refusal said nothing (toast %q)", a.toast)
	}
}
