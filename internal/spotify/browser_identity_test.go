package spotify

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// spGet and Connect requests all carry the token-minting browser's UA plus
// open.spotify.com Origin and Referer, rather than mixing Edge and Safari.
func TestRequestsCarryUnifiedBrowserHeaders(t *testing.T) {
	oldClient := Client
	defer func() { Client = oldClient; SetIdentity(Identity{}) }()
	SetIdentity(Identity{Token: "tok", ClientToken: "ct", Expires: time.Now().Add(time.Hour)})

	var bad []string
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("User-Agent") != BrowserUserAgent() ||
			req.Header.Get("Origin") != "https://open.spotify.com" ||
			req.Header.Get("Referer") != "https://open.spotify.com/" ||
			req.Header.Get("app-platform") != "WebPlayer" ||
			req.Header.Get("client-token") != "ct" ||
			req.Header.Get("Authorization") != "Bearer tok" {
			b, _ := json.Marshal(map[string]string{
				"ua": req.Header.Get("User-Agent"), "origin": req.Header.Get("Origin"),
				"referer": req.Header.Get("Referer"), "platform": req.Header.Get("app-platform"),
			})
			bad = append(bad, string(b))
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	if _, err := spGet("/test", "application/json"); err != nil {
		t.Fatal(err)
	}
	c := NewConnect("dev", "Vinyl", nil)
	defer c.Close()
	if _, err := c.request(c.ctx, http.MethodPut, "/track-playback/v1/devices/dev/state", "", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Fatalf("mixed identity headers: %v", bad)
	}
}

// Two stale renewals seconds apart reuse the token the first renewal just
// put in place, instead of minting a fresh access token per request.
func TestConcurrentStaleIdentitySharesOneRenewal(t *testing.T) {
	oldRenew := Renew
	defer func() { Renew = oldRenew; SignOut() }()
	SignOut()
	var renewals atomic.Int32
	release := make(chan struct{})
	Renew = func() (Identity, error) {
		renewals.Add(1)
		<-release
		return Identity{Token: "renewed-token", ClientToken: "ct", Expires: time.Now().Add(time.Hour)}, nil
	}
	SetIdentity(Identity{Token: "old", Expires: time.Now().Add(time.Hour)})
	got := make([]Identity, 8)
	done := make(chan struct{}, len(got))
	for i := range got {
		go func(i int) {
			id, _ := RenewedIdentity()
			got[i] = id
			done <- struct{}{}
		}(i)
	}
	// renewing is set under idMu before Renew runs, so the other goroutines
	// join the same in-flight renewal rather than starting their own.
	time.Sleep(50 * time.Millisecond)
	close(release)
	for range got {
		<-done
	}
	for _, id := range got {
		if id.Token != "renewed-token" {
			t.Fatalf("got token %q, want renewed-token", id.Token)
		}
	}
	if n := renewals.Load(); n != 1 {
		t.Fatalf("%d renewals for 8 concurrent stale asks, want 1", n)
	}
}
