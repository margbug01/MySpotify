package app

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// queueApp is a test app with the queue open on six songs, the second
// playing, and the names of the queue in the order it plays them.
func queueApp(t *testing.T) (*app, *ui.Tester, func() []string) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	var tracks []spotify.Track
	for i := range 6 {
		tracks = append(tracks, spotify.Track{ID: strconv.Itoa(i + 1), Name: fmt.Sprintf("歌0%d", i), Duration: 200000})
	}
	a.pl.Cue(tracks)
	a.pl.Jump(1)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	names := func() []string {
		order, _ := a.pl.PlayOrder()
		out := make([]string, len(order))
		for i, k := range order {
			out[i] = a.pl.Queue()[k].Name
		}
		return out
	}
	return a, tt, names
}

// A song of the queue to come moves up and down from its menu, and goes no
// higher than right after the one playing, nor lower than the last.
func TestQueueMoveFromMenu(t *testing.T) {
	_, tt, names := queueApp(t)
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
	pick("歌04", "上移")
	if got, want := names(), []string{"歌00", "歌01", "歌02", "歌04", "歌03", "歌05"}; !slices.Equal(got, want) {
		t.Fatalf("after moving 歌04 up: %v, want %v", got, want)
	}
	pick("歌02", "下移")
	if got, want := names(), []string{"歌00", "歌01", "歌04", "歌02", "歌03", "歌05"}; !slices.Equal(got, want) {
		t.Fatalf("after moving 歌02 down: %v, want %v", got, want)
	}
	// The first of what is to come has no way up, the last none down.
	if err := tt.RightClick("歌04"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "上移") {
		t.Errorf("the song next can move up: %q", tt.Menu())
	}
}

// A song dragged to another place in the queue goes there; dragged above
// the one playing it goes right after it.
func TestQueueMoveByDragging(t *testing.T) {
	_, tt, names := queueApp(t)
	dragTo := func(song, over string, above bool) {
		t.Helper()
		from, ok := tt.Find(song)
		if !ok {
			t.Fatalf("no row %s", song)
		}
		to, ok := tt.Find(over)
		if !ok {
			t.Fatalf("no row %s", over)
		}
		x, y := from.X+from.W/2, from.Y+from.H/2
		ty := to.Y + to.H - 6
		if above {
			ty = to.Y + 6
		}
		tt.Press(x, y)
		for i := 1; i <= 8; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.Move(x, y+(ty-y)*float32(i)/8)
		}
		tt.Release(x, ty)
		tt.Advance(time.Second)
		tt.Frame()
	}
	dragTo("歌05", "歌03", true)
	if got, want := names(), []string{"歌00", "歌01", "歌02", "歌05", "歌03", "歌04"}; !slices.Equal(got, want) {
		t.Fatalf("after dragging 歌05 above 歌03: %v, want %v", got, want)
	}
	dragTo("歌04", "歌00", true)
	if got, want := names(), []string{"歌00", "歌01", "歌04", "歌02", "歌05", "歌03"}; !slices.Equal(got, want) {
		t.Errorf("after dragging 歌04 above the playing: %v, want %v", got, want)
	}
}
