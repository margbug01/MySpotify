package mobile

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/i18n"

	"vinyl/internal/spotify"
)

// A video failure is a notice even in another language, and a remote track offers no local video controls.
func TestPhoneVideoFallbackAndTransfer(t *testing.T) {
	defer SetLanguage(i18n.Locale())
	SetLanguage("es")
	Start(t.TempDir(), t.TempDir(), silentHost{})
	defer Release()
	track := spotify.Track{ID: "one", Duration: 180000, Video: true}
	loop.do(func() {
		pl.Cue([]spotify.Track{track})
		pl.ShowVideo(nil)
		pl.SetMedia(&spotify.Media{Duration: track.Length(), Video: "video"})
	})
	read := func() playback {
		var p playback
		if err := json.Unmarshal([]byte(State()), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := read(); !p.HasVideo || !p.ShowsVideo || !p.VideoOn {
		t.Fatal("missing local video controls")
	}
	VideoError()
	if p := read(); !p.Playing || !p.VideoFailed || p.Err != "" || p.VideoOn || p.ShowsVideo {
		t.Fatalf("video failure stopped the song or surfaced as an audio error: %+v", p)
	}
	loop.do(func() { pl.MirrorConnect(track, 0, true) })
	SetVideo(true)
	SetVideoBackground(true)
	if p := read(); !p.Remote || !p.Playing || p.HasVideo || p.ShowsVideo || p.VideoOn || p.VideoFailed {
		t.Fatalf("remote controls: %+v", p)
	}
	loop.do(func() { pl.Clear() })
}
