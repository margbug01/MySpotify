package mobile

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"vinyl/internal/spotify"
)

type destination struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

var (
	uriLink   = regexp.MustCompile(`^(?:my)?spotify:([a-z]+):([^:/?#]+)$`)
	openPath  = regexp.MustCompile(`^/(?:intl-[a-zA-Z]{2}/)?([a-z]+)/([^/]+)/?$`)
	shortPath = regexp.MustCompile(`^/[a-zA-Z0-9_-]{1,128}/?$`)
	username  = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9._-]{0,127}$`)
)

// ResolveLink accepts a shared message as well as a single link. Never
// pass the original URL or any query parameters to the native router.
func ResolveLink(text string) string {
	if len(text) > 65536 {
		return ""
	}
	expanded := false
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" \t\n\r\u3000【】<>\"，。！？：、（）", r) }) {
		raw := strings.Trim(strings.TrimRight(word, ",!;"), "()[]")
		parts := uriLink.FindStringSubmatch(raw)
		if parts == nil {
			u, err := url.Parse(raw)
			if err != nil || u.User != nil {
				continue
			}
			switch u.Scheme {
			case "spotify", "myspotify":
				if u.Host == "" || strings.Count(u.EscapedPath(), "/") != 1 {
					continue
				}
				parts = uriLink.FindStringSubmatch("spotify:" + u.Host + ":" + u.EscapedPath()[1:])
			case "https":
				if u.Host == "spotify.link" && !expanded {
					expanded = true
					u = expandLink(u)
				}
				if u == nil || u.Host != "open.spotify.com" {
					continue
				}
				parts = openPath.FindStringSubmatch(u.EscapedPath())
			}
			if parts == nil {
				continue
			}
		}
		d := destination{parts[1], parts[2]}
		switch d.Kind {
		case "user":
			if !username.MatchString(d.ID) {
				continue
			}
		case "track", "album", "artist", "playlist", "show", "episode":
			if len(d.ID) != 22 {
				continue
			}
			if _, err := spotify.GID(d.ID); err != nil {
				continue
			}
		default:
			continue
		}
		b, _ := json.Marshal(d)
		return string(b)
	}
	return ""
}

// Stop at the destination, without fetching it or sending a Referer or cookies.
func expandLink(u *url.URL) *url.URL {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	client := http.Client{Transport: spotify.Client.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for range 4 {
		if u.Host != "spotify.link" || !shortPath.MatchString(u.EscapedPath()) {
			return nil
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil
		}
		res, err := client.Do(req)
		if err != nil {
			return nil
		}
		res.Body.Close()
		switch res.StatusCode {
		case 301, 302, 303, 307, 308:
		default:
			return nil
		}
		u, err = res.Location()
		if err != nil || u.Scheme != "https" || u.User != nil {
			return nil
		}
		if u.Host == "open.spotify.com" {
			return u
		}
	}
	return nil
}
