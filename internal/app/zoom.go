package app

import (
	"math"
	"runtime"

	"github.com/egoist/mygo/ui"
)

// The least the main window's layout fits in, in its DIPs, with the sidebar
// beside the page: how small the window gets.
const minWidth, minHeight = 880, 580

// narrowWidth is the least width it fits in zoomed, the sidebar away: the
// page is as wide then as beside the sidebar in the smallest window.
const narrowWidth = minWidth - sidebarWidth

// sideWidth is what the sidebar takes of a layout w wide: nothing where the
// page needs the room, which it then opens over (sideOpen).
func sideWidth(w float32) float32 {
	// The width comes back from the zoom a hair off.
	if w < minWidth-0.5 {
		return 0
	}
	return sidebarWidth
}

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
	room := float64(min(w*c.Zoom()/narrowWidth, h*c.Zoom()/minHeight))
	// In whole hundredths: the window's size comes back from the zoom a
	// hair off, and would have each frame zoom anew.
	room = math.Floor(room*100) / 100
	return max(1, min(want, float32(room)))
}

// setZoom keeps z as the zoom, 0 to follow the system. The window stays as it
// is: the listener made room for it among the others.
func (a *app) setZoom(z float64) {
	a.settings.Zoom = z
	a.settings.save()
	a.redraw()
}

// zoomShortcuts are the keys browsers zoom with. On macOS, Cmd+0 brings the
// main window up, as in Music, and Option goes with it.
func (a *app) zoomShortcuts(c *ui.Context) {
	in := func() {
		for _, z := range zoomSteps {
			if z > float64(c.Zoom())+0.005 {
				a.setZoom(z)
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
				a.setZoom(zoomSteps[i])
				return
			}
		}
	})
	reset := ui.Cmd
	if runtime.GOOS == "darwin" {
		reset |= ui.Alt
	}
	c.OnShortcut(reset, ui.Key0, func() { a.setZoom(0) })
}

// zoomKeys are the keys of zoomShortcuts, as the settings name them.
func zoomKeys() (in, out, reset string) {
	mod, zero := "Ctrl", "Ctrl+0"
	if runtime.GOOS == "darwin" {
		mod, zero = "Super", "Alt+Super+0"
	}
	return hotkeyLabel(mod + "+="), hotkeyLabel(mod + "+-"), hotkeyLabel(zero)
}
