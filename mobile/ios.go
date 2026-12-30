//go:build ios

package mobile

import (
	"io"
	"log"
	"os"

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
	loop.do(func() {
		if b, ok := pl.Backend.(*player.AVPlayerBackend); ok && !b.Reachable() {
			log.Print("player: the local server is gone after a suspension; opening anew")
			pl.Release()
		}
	})
}

// Clear stops what plays and empties the queue. The app calls it after
// SignOut.
func Clear() { loop.do(func() { pl.Clear() }) }

// PrevTrack plays the track before this one, however far this one has
// played, as flinging the cover back asks for.
func PrevTrack() { loop.do(func() { pl.PrevTrack() }) }

// Picture returns the picture at url, by the way SetProxy and SetCDNDirect
// have the app's requests go.
func Picture(url string) ([]byte, error) { return spotify.Fetch(url) }

// LogTo keeps the log in the file at path too, starting it over once it is
// larger than a megabyte, for what happened on a phone to be read later.
func LogTo(path string) error {
	mode := os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		mode = os.O_TRUNC
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|mode, 0o600)
	if err != nil {
		return err
	}
	log.SetOutput(io.MultiWriter(log.Writer(), f))
	return nil
}

// Log writes line, the app's own, to the log.
func Log(line string) { log.Print(line) }
