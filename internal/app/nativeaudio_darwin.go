//go:build darwin

package app

import (
	"log"
	"os"

	"vinyl/internal/player"
)

// configureNativeAudio plays songs natively through AVPlayer and FairPlay's
// AVContentKeySession, with no playback WebView at all. Set
// VINYL_AUDIO_BACKEND=web to keep the WebView player for comparison or
// recovery; if native setup itself fails, it falls back to a WebView player.
func configureNativeAudio(p *player.Player) {
	switch os.Getenv("VINYL_AUDIO_BACKEND") {
	case "web", "WebView":
		log.Print("player: audio backend WebView (VINYL_AUDIO_BACKEND)")
		return
	}
	p.NewBackend = func() (player.AudioBackend, error) {
		b, err := player.NewAVPlayerBackend()
		if err != nil {
			log.Printf("player: native AVPlayer backend unavailable (%v), falling back to WebView", err)
			w, werr := player.NewWeb()
			if werr != nil {
				return nil, err
			}
			w.Cache = p.Cache
			return w, nil
		}
		b.Cache = p.Cache
		log.Print("player: native AVPlayer audio backend, no WebView")
		return b, nil
	}
}
