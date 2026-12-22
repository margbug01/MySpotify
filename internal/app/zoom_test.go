package app

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The whole window shows as large as the system has text, which only what
// takes the theme's size followed: the songs and the sidebar stayed small.
func TestZoomFollowsTextSize(t *testing.T) {
	a := searchApp()
	tt := ui.NewTester(a.view, 1600, 1000)
	tt.Frame()
	song, _ := tt.Find("歌1")
	field, _ := tt.Find("显示全部")
	tt.SetPreferences(ui.Preferences{TextScale: 1.5})
	for label, was := range map[string]ui.Rect{"歌1": song, "显示全部": field} {
		if now, ok := tt.Find(label); !ok || math.Abs(float64(now.H/was.H-1.5)) > 0.05 {
			t.Errorf("%s is %v tall, was %v, want 1.5 times", label, now.H, was.H)
		}
	}
}

// The keys zoom through the steps from what shows, and back to the system's
// text size.
func TestZoomKeys(t *testing.T) {
	a := searchApp()
	var zoom float32
	tt := ui.NewTester(func(c *ui.Context) { a.view(c); zoom = c.Zoom() }, 1800, 1200)
	tt.SetPreferences(ui.Preferences{TextScale: 1.2})
	reset := ui.Cmd
	if in, _, zero := zoomKeys(); in == "⌘=" && zero == "⌥⌘0" {
		reset |= ui.Alt
	}
	for i, press := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want float32
	}{
		{ui.Cmd, ui.KeyEqual, 1.25},
		{ui.Cmd | ui.Shift, ui.KeyEqual, 1.5},
		{ui.Cmd, ui.KeyMinus, 1.25},
		{ui.Cmd, ui.KeyMinus, 1.1},
		{reset, ui.Key0, 1.2},
	} {
		tt.Key(press.mods, press.key)
		tt.Frame()
		if zoom != press.want {
			t.Fatalf("press %d zooms to %v, want %v", i+1, zoom, press.want)
		}
	}
}

// In a window with no room for the zoom, the layout keeps the least size it
// fits in, and settles: the size, back from the zoom a hair off, must not
// zoom each frame anew.
func TestZoomLeavesRoom(t *testing.T) {
	a := searchApp()
	a.settings.Zoom = 2
	var w, h float32
	zooms := map[float32]bool{}
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		w, h = c.Size()
		zooms[c.Zoom()] = true
	}, 1180, 780)
	for _, width := range []int{880, 914, 1100, 1180, 1500} {
		tt.SetSize(width, 780)
		tt.Frame()
		if w < minWidth-0.1 || h < minHeight-0.1 {
			t.Fatalf("%d wide, the layout has %v×%v", width, w, h)
		}
		clear(zooms)
		tt.Frame()
		if len(zooms) != 1 {
			t.Fatalf("%d wide, the frames after zoom to each of %v", width, zooms)
		}
	}
}

// Growing for the zoom, the window stays on its display.
func TestGrowStaysOnDisplay(t *testing.T) {
	area := mygo.Rectangle{X: 0, Y: 25, Width: 1536, Height: 900}
	for _, tc := range []struct {
		b      mygo.Rectangle
		dw, dh int
		want   mygo.Rectangle
	}{
		{mygo.Rectangle{X: 100, Y: 100, Width: 900, Height: 600}, 200, 0, mygo.Rectangle{X: 100, Y: 100, Width: 1100, Height: 600}},
		{mygo.Rectangle{X: 600, Y: 300, Width: 900, Height: 600}, 420, 270, mygo.Rectangle{X: 216, Y: 55, Width: 1320, Height: 870}},
		{mygo.Rectangle{X: 100, Y: 100, Width: 900, Height: 600}, 860, 560, mygo.Rectangle{X: 0, Y: 25, Width: 1536, Height: 900}},
	} {
		if got := grow(tc.b, area, tc.dw, tc.dh); got != tc.want {
			t.Errorf("%v grown by %d×%d is %v, want %v", tc.b, tc.dw, tc.dh, got, tc.want)
		}
	}
}

// Saves what the pages look like zoomed, to look at.
func TestZoomFrames(t *testing.T) {
	for _, z := range []float64{0.8, 1, 1.5} {
		for _, page := range []pageKind{pageSearch, pageSettings} {
			a := searchApp()
			a.route.page = page
			a.settings.Zoom = z
			tt := ui.NewTester(a.view, 1320, 870)
			tt.Frame()
			tt.Advance(time.Second) // the bars' edges fade in
			saveTestFrame(t, tt, fmt.Sprintf("zoom-%v-%v.png", z, page))
		}
	}
}
