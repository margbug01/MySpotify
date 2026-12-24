package app

import (
	"fmt"
	"math"
	"testing"
	"time"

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
		if w < narrowWidth-0.1 || h < minHeight-0.1 {
			t.Fatalf("%d wide, the layout has %v×%v", width, w, h)
		}
		clear(zooms)
		tt.Frame()
		if len(zooms) != 1 {
			t.Fatalf("%d wide, the frames after zoom to each of %v", width, zooms)
		}
	}
}

// Zoomed until the page needs the whole window, the sidebar opens over it with
// its button or the key of the search, and goes with Escape, a press outside
// it or a page opened. A display 960 wide stopped at 109% to keep it beside.
func TestZoomTucksSidebarAway(t *testing.T) {
	a := searchApp()
	var zoom float32
	tt := ui.NewTester(func(c *ui.Context) { a.view(c); zoom = c.Zoom() }, 960, 1200)
	tt.SetPreferences(ui.Preferences{TextScale: 1.5})
	tt.Frame()
	if zoom < 1.45 {
		t.Fatalf("960 wide zooms to %v, want nearly 1.5", zoom)
	}
	shows := func(want bool, after string) {
		t.Helper()
		tt.Frame()
		if _, ok := tt.Find("排行榜"); ok != want {
			t.Fatalf("after %s, the sidebar shows: %v, want %v", after, ok, want)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	shows(false, "zooming")
	click("侧边栏")
	shows(true, "its button")
	tt.Key(0, ui.KeyEscape)
	shows(false, "Escape")
	click("侧边栏")
	shows(true, "its button")
	click("关闭")
	shows(false, "a press outside it")
	tt.Key(ui.Cmd, ui.KeyF)
	shows(true, "the key of the search")
	tt.Type("晴天")
	tt.Frame()
	if a.query != "晴天" {
		t.Fatalf("typed after the key of the search, it holds %q", a.query)
	}
	click("每日推荐")
	shows(false, "opening a page")
	if a.route.page != pageDaily {
		t.Fatalf("on page %v, want the daily mix", a.route.page)
	}
	click("侧边栏")
	tt.SetSize(1500, 1200)
	shows(true, "the window grew")
	if a.sideOpen {
		t.Fatal("beside the page, the sidebar is over it too")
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
	for _, name := range []string{"page", "sidebar", "playing", "stage"} {
		a := searchApp()
		a.settings.Zoom = 1.5
		a.pl.Cue(a.results)
		a.pl.Hold(0)
		a.nowPlaying = name == "playing" || name == "stage"
		if name == "stage" {
			a.npPane = paneStage
		}
		tt := ui.NewTester(a.view, 960, 1000)
		tt.Frame()
		if name == "sidebar" {
			if err := tt.Click("侧边栏"); err != nil {
				t.Fatal(err)
			}
		}
		tt.Advance(time.Second)
		saveTestFrame(t, tt, "narrow-"+name+".png")
	}
}
