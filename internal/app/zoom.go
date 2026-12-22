package app

import (
	"math"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The least the main window's layout fits in, in its DIPs: how small the
// window gets, and, zoomed, how large it shows.
const minWidth, minHeight = 880, 580

// zoomSteps are the zooms the settings offer and the keys go through.
var zoomSteps = []float64{0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

// wantedZoom is how many times larger than usual the main window should
// show: as the listener set, or as large as the system has text.
func (a *app) wantedZoom(c *ui.Context) float32 {
	if a.settings.Zoom > 0 {
		return float32(a.settings.Zoom)
	}
	return c.Preferences().TextScale
}

// zoom is wantedZoom, or as much of it as leaves the layout room in the
// window.
func (a *app) zoom(c *ui.Context) float32 {
	want := a.wantedZoom(c)
	if want <= 1 {
		return want
	}
	w, h := c.Size()
	room := float64(min(w*c.Zoom()/minWidth, h*c.Zoom()/minHeight))
	// In whole hundredths: the window's size comes back from the zoom a
	// hair off, and would have each frame zoom anew.
	room = math.Floor(room*100) / 100
	return max(1, min(want, float32(room)))
}

// setZoom keeps z as the zoom, 0 to follow the system, and makes the window
// large enough for it, where the display is.
func (a *app) setZoom(c *ui.Context, z float64) {
	a.settings.Zoom = z
	a.settings.save()
	a.redraw()
	want := float64(a.wantedZoom(c))
	a.post(func() {
		if a.win.IsMaximized() || a.win.IsFullScreen() {
			return
		}
		w, h := a.win.ContentSize()
		dw := max(0, int(math.Ceil(minWidth*want))-w)
		dh := max(0, int(math.Ceil(minHeight*want))-h)
		if dw == 0 && dh == 0 {
			return
		}
		b := a.win.Bounds()
		for _, d := range mygo.Screen.Displays() {
			if x, y := b.X+b.Width/2, b.Y+b.Height/2; x >= d.Bounds.X && x < d.Bounds.X+d.Bounds.Width && y >= d.Bounds.Y && y < d.Bounds.Y+d.Bounds.Height {
				a.win.SetBounds(grow(b, d.WorkArea, dw, dh))
				return
			}
		}
	})
}

// grow is b larger by dw and dh, no larger than area, and moved no further
// than keeps what grew in it.
func grow(b, area mygo.Rectangle, dw, dh int) mygo.Rectangle {
	if dw > 0 {
		b.Width = max(b.Width, min(b.Width+dw, area.Width))
		b.X = max(area.X, min(b.X, area.X+area.Width-b.Width))
	}
	if dh > 0 {
		b.Height = max(b.Height, min(b.Height+dh, area.Height))
		b.Y = max(area.Y, min(b.Y, area.Y+area.Height-b.Height))
	}
	return b
}

// zoomShortcuts are the keys browsers zoom with. On macOS, Cmd+0 brings the
// main window up, as in Music, and Option goes with it.
func (a *app) zoomShortcuts(c *ui.Context) {
	in := func() {
		for _, z := range zoomSteps {
			if z > float64(c.Zoom())+0.005 {
				a.setZoom(c, z)
				return
			}
		}
	}
	// The plus is on the key of the equals sign, with Shift or without.
	c.OnShortcut(ui.Cmd, ui.KeyEqual, in)
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyEqual, in)
	c.OnShortcut(ui.Cmd, ui.KeyMinus, func() {
		for i := len(zoomSteps) - 1; i >= 0; i-- {
			if zoomSteps[i] < float64(c.Zoom())-0.005 {
				a.setZoom(c, zoomSteps[i])
				return
			}
		}
	})
	reset := ui.Cmd
	if runtime.GOOS == "darwin" {
		reset |= ui.Alt
	}
	c.OnShortcut(reset, ui.Key0, func() { a.setZoom(c, 0) })
}

// zoomKeys are the keys of zoomShortcuts, as the settings name them.
func zoomKeys() (in, out, reset string) {
	mod, zero := "Ctrl", "Ctrl+0"
	if runtime.GOOS == "darwin" {
		mod, zero = "Super", "Alt+Super+0"
	}
	return hotkeyLabel(mod + "+="), hotkeyLabel(mod + "+-"), hotkeyLabel(zero)
}
