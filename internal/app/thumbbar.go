package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/l10n"
)

// syncThumbBar gives the window's taskbar preview the player's controls
// (Windows), as the Dock's menu has them on macOS: previous, play or pause
// as the player is, and next, grayed out while nothing is loaded.
func (a *app) syncThumbBar() {
	if runtime.GOOS != "windows" || a.win == nil {
		return
	}
	sig := fmt.Sprint(a.pl.Playing(), a.pl.Current() == nil, a.thumbDark, l10n.T("播放"))
	if sig == a.thumbSig {
		return
	}
	a.thumbSig = sig
	// Turned down, as before the taskbar has the window's button, it is
	// set again on the next redraw.
	if a.win.SetThumbBar(a.thumbButtons()) != nil {
		a.thumbSig = ""
	}
}

// syncProgress fills the window's taskbar button as the song plays
// (Windows).
func (a *app) syncProgress() {
	if runtime.GOOS != "windows" || a.win == nil {
		return
	}
	if bar := a.progressBar(); bar != a.progress {
		a.progress = bar
		a.win.SetProgressBar(bar)
	}
}

// progressBar is the song's progress, yellow while it is paused, and none
// while nothing is loaded or the song's length is unknown.
func (a *app) progressBar() (bar mygo.ProgressBar) {
	if d := a.pl.Duration(); a.pl.Current() != nil && d > 0 {
		bar.State = mygo.ProgressNormal
		if !a.pl.Playing() {
			bar.State = mygo.ProgressPaused
		}
		// In thousandths: finer steps don't show, and would only set the
		// same bar again.
		bar.Value = math.Round(float64(a.pl.Position())/float64(d)*1000) / 1000
	}
	return bar
}

// tickProgress moves the taskbar button's progress on every second while
// a song plays, on the main thread but drawing nothing: no redraw comes
// as it plays, and none should, with the window hidden.
func (a *app) tickProgress() {
	if runtime.GOOS != "windows" {
		return
	}
	go func() {
		for range time.Tick(time.Second) {
			mygo.RunOnMain(func() {
				if a.pl.Playing() {
					a.syncProgress()
				}
			})
		}
	}()
}

// thumbButtons are the taskbar preview's buttons as the player is now.
func (a *app) thumbButtons() []mygo.ThumbButton {
	run := func(fn func()) func(*mygo.ThumbButton, *mygo.Window) {
		return func(*mygo.ThumbButton, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	// The preview is drawn in the taskbar's mode, not the apps'.
	g := thumbLight
	if a.thumbDark {
		g = thumbDark
	}
	toggle, tip := g.play, l10n.T("播放")
	if a.pl.Playing() {
		toggle, tip = g.pause, l10n.T("暂停")
	}
	idle := a.pl.Current() == nil
	return []mygo.ThumbButton{
		{Icon: g.prev, ToolTip: l10n.T("上一首"), Disabled: idle, Click: run(func() { a.pl.Prev() })},
		{Icon: toggle, ToolTip: tip, Disabled: idle, Click: run(func() { a.pl.TogglePlay() })},
		{Icon: g.next, ToolTip: l10n.T("下一首"), Disabled: idle, Click: run(func() { a.pl.Next() })},
	}
}

// The buttons' glyphs, drawn as the 32 px squares Windows scales to its
// toolbar: dark ink for a light taskbar, white for a dark one.
type thumbGlyphs struct{ play, pause, prev, next []byte }

var thumbLight, thumbDark = thumbSet(color.NRGBA{0x1f, 0x1f, 0x1f, 0}), thumbSet(color.NRGBA{0xff, 0xff, 0xff, 0})

func thumbSet(ink color.NRGBA) thumbGlyphs {
	return thumbGlyphs{
		play:  thumbGlyph(ink, func(x, y float64) bool { return tri(x, y, 9, 23, 6) }),
		pause: thumbGlyph(ink, func(x, y float64) bool { return y >= 7 && y < 25 && (x >= 9 && x < 14 || x >= 18 && x < 23) }),
		next:  thumbGlyph(ink, func(x, y float64) bool { return tri(x, y, 7, 21, 7) || y >= 7 && y < 25 && x >= 21 && x < 25 }),
		prev:  thumbGlyph(ink, func(x, y float64) bool { return tri(32-x, y, 7, 21, 7) || y >= 7 && y < 25 && x >= 7 && x < 11 }),
	}
}

// tri reports whether x, y lies in the triangle pointing right from the
// edge at x0 to its tip at x1, its top and bottom pad from the square's.
func tri(x, y, x0, x1, pad float64) bool {
	if x < x0 || x > x1 {
		return false
	}
	half := (16 - pad) * (x1 - x) / (x1 - x0)
	return y >= 16-half && y <= 16+half
}

func thumbGlyph(ink color.NRGBA, in func(x, y float64) bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			// Four samples a pixel smooth the triangles' edges.
			n := 0
			for _, d := range [][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}} {
				if in(float64(x)+d[0], float64(y)+d[1]) {
					n++
				}
			}
			ink.A = uint8(n * 255 / 4)
			img.Set(x, y, ink)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}
