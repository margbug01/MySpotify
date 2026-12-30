package player

import (
	"net/http"
	"time"
)

// Reachable reports whether the local server AVPlayer reads from still
// answers: iOS takes the listening socket of an app it suspends.
func (b *AVPlayerBackend) Reachable() bool {
	c := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := c.Get("http://" + b.addr + "/")
	if err != nil {
		return false
	}
	res.Body.Close()
	return true
}

// Clear stops what plays and empties the queue, as the listener signs out:
// the next one starts with nothing of theirs.
func (p *Player) Clear() {
	p.endRadio()
	p.CloseWeb()
	p.gen++
	p.lyricsGen++
	p.queue, p.order, p.at, p.track, p.media = nil, nil, -1, nil, nil
	p.lyrics, p.lyricsLoaded, p.cover, p.err = nil, false, nil, ""
	p.playing, p.waiting, p.pending = false, false, 0
	p.sync()
}
