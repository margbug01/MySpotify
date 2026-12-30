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
