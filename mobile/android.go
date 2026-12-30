package mobile

import (
	"fmt"
	"io"
	"net/http"

	"vinyl/internal/spotify"
)

// NetworkChanged retires idle tunnels when Android changes its network or
// proxy. Requests already playing a song can finish on their connection.
func NetworkChanged() { spotify.Client.CloseIdleConnections() }

// CoverBytes fetches artwork for Android's image cache through the same
// transport as songs, including HTTPS and authenticated SOCKS proxies.
func CoverBytes(url string) ([]byte, error) {
	res, err := spotify.Client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cover: %s", res.Status)
	}
	const maxSize = 16 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if len(b) > maxSize {
		return nil, fmt.Errorf("cover exceeds %d bytes", maxSize)
	}
	return b, err
}
