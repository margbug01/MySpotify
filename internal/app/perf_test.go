package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// playingApp is an app playing a track with lyrics, at a position the test
// sets with pl.Seek, and the number of times its view was built.
func playingApp() (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := spotify.Track{ID: "7", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	// A line every 10 seconds, sung over the first 5 of them.
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "", "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1200, 800)
	return a, tt, &builds
}

// framesAt counts the frames the view asks for over a second, at 60 a
// second, with playback held at pos.
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// Now Playing asks for frames only as fast as what it shows changes. The
// Tester runs timers as it settles a frame, so this counts only what does
// not change for a while: a frame log of the app (MYGO_FRAME_STATS) measures
// the rest.
func TestNowPlayingFrameBudget(t *testing.T) {
	a, tt, _ := playingApp()
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	a.nowPlaying, a.npPane = true, paneStage
	if n := framesAt(a, tt, 18*time.Second); n > 12 {
		t.Errorf("the stage between lines: %d frames a second", n)
	}
}

// Another song's backdrop fades in over the last one's, which is then let
// go, so that the backdrop stops asking for frames.
func TestBackdropFadeEnds(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[spotify.Sized("a", 600)+"#backdrop"] = &artwork{tint: ui.RGB(200, 40, 40)}
	a.art.art[spotify.Sized("b", 600)+"#backdrop"] = &artwork{tint: ui.RGB(40, 40, 200)}
	q := a.pl.Queue()
	q[1].Album.PicURL, q[2].Album.PicURL = "a", "b"
	tt.Frame()
	a.pl.Next()
	tt.Frame()
	if a.backdropCache.before == nil {
		t.Fatal("the backdrop changed songs without fading")
	}
	tt.Advance(backdropFade + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.before != nil {
		t.Error("the last song's backdrop still fades after the fade")
	}
}

// A home shortcut tile's wave stops asking for frames once paused or once
// hovered into its Pause button.
func TestHomeShortcutIdleFrameBudget(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	p1 := spotify.Playlist{
		ID:     "spotify:playlist:budget",
		Name:   "精選華語",
		Tracks: []spotify.Track{{ID: "b1", Name: "暮色迴響", Duration: 200000}},
	}
	a.playlists[p1.ID] = &p1
	a.homeShortcuts = []spotify.HomeItem{{List: &p1}}
	a.homeSections = testSections(1)
	a.playFrom(spotify.HomeItem{List: &p1}, p1.Tracks, 0)
	attachSilentAudio(t, a, 10*time.Second)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Hover the playing shortcut tile: once the wave fades out, Home is idle.
	tile, ok := tt.Find(p1.Name)
	if !ok {
		t.Fatalf("shortcut tile %q not found", p1.Name)
	}
	tt.Move(tile.X+tile.W/2, tile.Y+tile.H/2)
	if n := framesAt(a, tt, 10*time.Second); n > 3 {
		t.Errorf("hovered playing home shortcut asked for %d frames a second, want <= 3", n)
	}

	// Move pointer away and pause: Home stops asking for wave frames.
	tt.Move(5, 5)
	a.pl.TogglePlay()
	if n := framesAt(a, tt, 10*time.Second); n > 3 {
		t.Errorf("paused home shortcut asked for %d frames a second, want <= 3", n)
	}
}

// The words of the line sung are redrawn while they light up and rest once
// the last is sung. Through a break they wait for the first, at the rate
// the song plays: the desktop lyrics waited the song's time, and at twice
// the speed lit the first words late.
func TestSungWordsRest(t *testing.T) {
	l := lyrics.Line{Words: []lyrics.Word{{Text: "一", Start: 10 * time.Second, End: 11 * time.Second}, {Text: "二", Start: 11 * time.Second, End: 12 * time.Second}}}
	for _, c := range []struct {
		pos  time.Duration
		rate float64
		wait time.Duration
		ok   bool
	}{
		{10500 * time.Millisecond, 1, 40 * time.Millisecond, true},
		{7 * time.Second, 1, 3 * time.Second, true},
		{7 * time.Second, 2, 1500 * time.Millisecond, true},
		{12 * time.Second, 1, 0, false},
		{15 * time.Second, 1, 0, false},
	} {
		if wait, ok := wordsWait(&l, c.pos, c.rate); wait != c.wait || ok != c.ok {
			t.Errorf("at %v, %gx: %v %v, want %v %v", c.pos, c.rate, wait, ok, c.wait, c.ok)
		}
	}
}

// Closed, Now Playing lets its backdrop's canvases go.
func TestBackdropReleasedOnClose(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[spotify.Sized("a", 600)+"#backdrop"] = &artwork{tint: ui.RGB(200, 40, 40)}
	a.pl.Queue()[1].Album.PicURL = "a"
	tt.Frame()
	if a.backdropCache.canvas == nil {
		t.Fatal("no backdrop with Now Playing open")
	}
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(npSettle + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
		t.Error("the backdrop's canvases are kept with Now Playing closed")
	}
}
