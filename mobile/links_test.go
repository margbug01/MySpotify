package mobile

import (
	"encoding/json"
	"net/http"
	"testing"

	"vinyl/internal/spotify"
)

// URI, regional web links and shared text open the same entity, never an arbitrary URL.
func TestResolveLink(t *testing.T) {
	const id = "0VjIjW4GlUZAMYd2vXMi3b"
	for _, kind := range []string{"track", "album", "playlist", "artist", "episode", "show", "user"} {
		for _, raw := range []string{"spotify:" + kind + ":" + id, "myspotify://" + kind + "/" + id, "分享：https://open.spotify.com/intl-es/" + kind + "/" + id + "?si=test 来听"} {
			var d destination
			if json.Unmarshal([]byte(ResolveLink(raw)), &d) != nil || d != (destination{kind, id}) {
				t.Errorf("%s: %+v", raw, d)
			}
		}
	}
	if got := ResolveLink("spotify:user:alex_3"); got != `{"kind":"user","id":"alex_3"}` {
		t.Error(got)
	}
	for _, raw := range []string{
		"https://open.spotify.com.example/user/alex",
		"https://example@open.spotify.com/user/name",
		"https://evil.test/?next=https://open.spotify.com/user/name",
		"http://open.spotify.com/user/name",
		"spotify:user:../alex",
		"spotify:track:bad",
		"spotify:local:" + id,
		"https://open.spotify.com/user/%2F",
		"https://open.spotify.com/user/name/extra",
	} {
		if ResolveLink(raw) != "" {
			t.Errorf("accepted %s", raw)
		}
	}
}

type publicTransport func(*http.Request) *http.Response

func (f publicTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// Short links stop before the destination, even when redirects leave Spotify or loop.
func TestShortLink(t *testing.T) {
	old := spotify.Client.Transport
	defer func() { spotify.Client.Transport = old }()
	for _, tc := range []struct {
		location string
		calls    int
		valid    bool
	}{
		{"https://open.spotify.com/user/alex", 1, true},
		{"https://other.example/user/alex", 1, false},
		{"https://u@open.spotify.com/user/alex", 1, false},
		{"http://spotify.link/no", 1, false},
		{"/again", 4, false},
	} {
		calls := 0
		spotify.Client.Transport = publicTransport(func(r *http.Request) *http.Response {
			calls++
			if r.URL.Host != "spotify.link" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Fatal("unsafe request")
			}
			return &http.Response{Request: r, StatusCode: 302, Header: http.Header{"Location": {tc.location}}, Body: http.NoBody}
		})
		if got := ResolveLink("https://spotify.link/test"); (got != "") != tc.valid || calls != tc.calls {
			t.Errorf("%s: %s in %d requests", tc.location, got, calls)
		}
	}
}
