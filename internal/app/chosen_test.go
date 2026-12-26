package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// chosenNames is the names of the songs of playlist 10 chosen, in order.
func chosenNames(a *app) []string {
	var names []string
	for _, tr := range a.chosenSongs(a.playlists[pl10].Tracks) {
		names = append(names, tr.Name)
	}
	return names
}

// Cmd-click picks songs without playing them, Shift-click picks those from
// the one picked last, Esc and Cmd+A pick none and all, and a plain click
// plays the song and picks none.
func TestChooseSongsWithClicks(t *testing.T) {
	a, _ := moveApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click := func(mods ui.Modifiers, song string) {
		t.Helper()
		if err := tt.ClickWith(mods, song); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click(ui.Cmd, "一张相片")
	click(ui.Cmd, "晴天")
	if got, want := chosenNames(a), []string{"一张相片", "晴天"}; !slices.Equal(got, want) || a.pl.Current() != nil {
		t.Fatalf("Cmd-clicks chose %v and played %v, want %v and nothing", got, a.pl.Current(), want)
	}
	click(ui.Shift, "一张相片")
	if got, want := chosenNames(a), []string{"一张相片", "宝船", "晴天"}; !slices.Equal(got, want) {
		t.Fatalf("Shift-click chose %v, want %v", got, want)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := chosenNames(a); len(got) != 0 {
		t.Fatalf("Esc left %v chosen", got)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	if got := chosenNames(a); len(got) != 3 {
		t.Fatalf("Cmd+A chose %v, want all three", got)
	}
	click(0, "宝船")
	if got := chosenNames(a); len(got) != 0 || a.pl.Current() == nil || a.pl.Current().Name != "宝船" {
		t.Fatalf("a plain click left %v chosen and plays %v, want none and 宝船", got, a.pl.Current())
	}
}

// The menu of songs chosen takes them all out of the playlist in one go,
// and Undo puts each back where it was (#72, #73).
func TestRemoveChosenSongsAndUndo(t *testing.T) {
	a, _ := moveApp(t)
	removed := make(chan []string, 1)
	removeFromPlaylist = func(pid string, uids ...string) error { removed <- uids; return nil }
	type put struct {
		ids   []string
		after string
	}
	puts := make(chan put, 2)
	putInPlaylist = func(pid string, ids []string, after string) error { puts <- put{ids, after}; return nil }
	defer func() { removeFromPlaylist, putInPlaylist = spotify.RemoveFromPlaylist, spotify.PutInPlaylist }()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, song := range []string{"一张相片", "晴天"} {
		if err := tt.ClickWith(ui.Cmd, song); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if err := tt.RightClick("晴天"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), "已选 2 首") {
		t.Fatalf("the menu of two songs chosen shows %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("从歌单中移除"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if got := <-removed; !slices.Equal(got, []string{"u1", "u3"}) {
		t.Errorf("asked Spotify to remove %v, want u1 and u3 in one call", got)
	}
	if got := listed(a); !slices.Equal(got, []string{"宝船"}) {
		t.Fatalf("after removing, the playlist lists %v", got)
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("no Undo after removing: %v", err)
	}
	tt.Frame()
	if got, want := listed(a), []string{"一张相片", "宝船", "晴天"}; !slices.Equal(got, want) {
		t.Errorf("after undoing the playlist lists %v, want %v", got, want)
	}
	first, second := <-puts, <-puts
	if !slices.Equal(first.ids, []string{"1"}) || first.after != "" || !slices.Equal(second.ids, []string{"3"}) || second.after != "u2" {
		t.Errorf("put back %+v then %+v, want song 1 at the top and song 3 after u2", first, second)
	}
}

// The menu of songs chosen adds them all to another playlist in one call.
func TestAddChosenSongsToPlaylist(t *testing.T) {
	a, _ := moveApp(t)
	added := make(chan []string, 1)
	addToPlaylist = func(pid string, ids ...string) error { added <- ids; return nil }
	defer func() { addToPlaylist = spotify.AddToPlaylist }()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, song := range []string{"宝船", "晴天"} {
		if err := tt.ClickWith(ui.Cmd, song); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到歌单", "睡前"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if got := <-added; !slices.Equal(got, []string{"2", "3"}) {
		t.Errorf("added %v, want songs 2 and 3", got)
	}
}

// Dragging one of the songs chosen moves them all.
func TestDragChosenSongs(t *testing.T) {
	a, calls := moveApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, song := range []string{"一张相片", "宝船"} {
		if err := tt.ClickWith(ui.Cmd, song); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	from, _ := tt.Find("宝船")
	to, ok := tt.Find("晴天")
	if !ok {
		t.Fatal("no row")
	}
	x, y, ty := from.X+from.W/2, from.Y+from.H/2, to.Y+to.H+6
	tt.Press(x, y)
	for i := 1; i <= 8; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Move(x, y+(ty-y)*float32(i)/8)
	}
	tt.Release(x, ty)
	tt.Advance(time.Second)
	tt.Frame()
	if got, want := listed(a), []string{"晴天", "一张相片", "宝船"}; !slices.Equal(got, want) {
		t.Fatalf("after dragging the two chosen below 晴天: %v, want %v", got, want)
	}
	if got := <-calls; got.after != "u3" || !slices.Equal(got.uids, []string{"u1", "u2"}) {
		t.Errorf("asked %+v, want u1 and u2 after u3", got)
	}
}
