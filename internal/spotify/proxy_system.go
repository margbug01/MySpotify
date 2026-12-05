//go:build windows || darwin

package spotify

import (
	"net/http"
	"net/url"
	"sync"
	"time"
)

// systemProxy routes requests through the proxy the system is set to, read
// again every 30 seconds, so switching it needs no restart without blocking
// concurrent requests behind scutil. Go reads only the environment, which wins
// here too.
func systemProxy(req *http.Request) (*url.URL, error) {
	if u, err := http.ProxyFromEnvironment(req); u != nil || err != nil {
		return u, err
	}
	const proxyTTL = 30 * time.Second
	proxyMu.Lock()
	if !proxyRead.IsZero() && time.Since(proxyRead) <= proxyTTL {
		u := proxyURL
		proxyMu.Unlock()
		return u, nil
	}
	if proxyRefreshing {
		u := proxyURL
		proxyMu.Unlock()
		return u, nil
	}
	proxyRefreshing = true
	cached := proxyURL
	cold := proxyRead.IsZero()
	proxyMu.Unlock()

	if !cold {
		go func() {
			u := readSystemProxy()
			proxyMu.Lock()
			proxyURL, proxyRead, proxyRefreshing = u, time.Now(), false
			proxyMu.Unlock()
		}()
		return cached, nil
	}

	u := readSystemProxy()
	proxyMu.Lock()
	proxyURL, proxyRead, proxyRefreshing = u, time.Now(), false
	proxyMu.Unlock()
	return u, nil
}

var (
	proxyMu         sync.Mutex
	proxyRead       time.Time
	proxyURL        *url.URL
	proxyRefreshing bool
)
