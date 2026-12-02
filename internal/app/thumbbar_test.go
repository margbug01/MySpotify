package app

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/audio"

	"vinyl/internal/spotify"
)

// The taskbar preview's buttons are grayed out with nothing loaded, and
// Play/Pause plays and pauses, showing the glyph of what a click would do.
func TestThumbBarPlaysAndPauses(t *testing.T) {
	a := newTestApp()
	for _, b := range a.thumbButtons() {
		if !b.Disabled {
			t.Fatalf("%s is enabled with nothing loaded", b.ToolTip)
		}
	}
	a.pl.Cue([]spotify.Track{{ID: "7", Name: "宝船", Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	// Attached, the song plays.
	toggle := a.thumbButtons()[1]
	if toggle.Disabled || !bytes.Equal(toggle.Icon, thumbLight.pause) {
		t.Fatal("a playing song doesn't offer to pause")
	}
	toggle.Click(&toggle, nil)
	if a.pl.Playing() {
		t.Fatal("Pause didn't pause")
	}
	toggle = a.thumbButtons()[1]
	if !bytes.Equal(toggle.Icon, thumbLight.play) {
		t.Fatal("paused, the button doesn't offer to play")
	}
	toggle.Click(&toggle, nil)
	if !a.pl.Playing() {
		t.Fatal("Play didn't play")
	}

	a.thumbDark = true
	if !bytes.Equal(a.thumbButtons()[1].Icon, thumbDark.pause) {
		t.Error("a dark taskbar doesn't get the white glyphs")
	}
}
