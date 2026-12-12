package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

// The video button gives way to the speaker at minimum width (#43) and
// fits again in the space freed by hiding the desktop lyrics button.
func TestPlayerBarKeepsTheSpeaker(t *testing.T) {
	a := playerBarTestApp(playerBarCase{connected: true, video: true})
	for _, w := range []int{880, 960, 1180} {
		tt := ui.NewTester(a.view, w, 600)
		tt.Frame()
		r, ok := tt.Find(l10n.T("音量"))
		if !ok || r.X+r.W > float32(w) {
			t.Fatalf("%d wide: the speaker at %+v (found %v), out of the window", w, r, ok)
		}
		_, video := tt.Find(mvAction(l10n.T("播放"), mvName(a.pl.Current())))
		if video != (w > 880) {
			t.Errorf("%d wide: video button shown %v", w, video)
		}
	}
}

// The wheel over the speaker shows the volume in percent over it, which
// its three icons hardly told (#87), and the percent goes a moment after.
func TestWheelOverTheSpeakerShowsTheVolume(t *testing.T) {
	a := newTestApp()
	a.setVolume(0.5)
	tt := ui.NewTester(a.view, 1180, 600)
	tt.Frame()
	r, ok := tt.Find(l10n.T("音量"))
	if !ok {
		t.Fatal("no speaker")
	}
	if tt.HasText("50%") || tt.HasText("60%") {
		t.Fatal("the percent shows before the wheel turns")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, -40)
	tt.Frame()
	if !tt.HasText("60%") {
		t.Fatalf("turned up to %v, the percent doesn't show", a.volume)
	}
	tt.Advance(2 * volumeHint)
	if tt.HasText("60%") {
		t.Error("the percent stays")
	}
}
