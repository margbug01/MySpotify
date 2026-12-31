//go:build ios

package mobile

import (
	"log"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// On iOS songs play through AVPlayer and FairPlay's AVContentKeySession, as
// on macOS, with no page to load: LoadPage is never called.
func init() {
	nativeAudio = func(p *player.Player) {
		p.NewBackend = func() (player.AudioBackend, error) {
			b, err := player.NewAVPlayerBackend()
			if err != nil {
				log.Printf("player: AVPlayer backend unavailable: %v", err)
				return nil, err
			}
			b.Cache = p.Cache
			log.Print("player: AVPlayer audio backend")
			return b, nil
		}
		// The phone's own buttons are the volume.
		p.SetVolume(1)
	}
}

// Wake has what plays open anew, paused where it was, if the system took the
// socket AVPlayer reads it from, as it does a suspended app's. The app calls
// it as it comes back and before it plays from the lock screen.
func Wake() {
	var b *player.AVPlayerBackend
	loop.do(func() {
		if !remote() {
			b, _ = pl.Backend.(*player.AVPlayerBackend)
		}
	})
	if b == nil || b.Reachable() {
		return
	}
	loop.do(func() {
		if !remote() && pl.Backend == b {
			log.Print("player: the local server is gone after a suspension; opening anew")
			pl.Release()
		}
	})
}

// PrevTrack plays the track before this one, however far this one has
// played, as flinging the cover back asks for.
func PrevTrack() { loop.do(func() { pl.PrevTrack() }) }

// Picture returns the picture at url, by the way SetProxy and SetCDNDirect
// have the app's requests go.
func Picture(url string) ([]byte, error) { return spotify.Fetch(url) }
