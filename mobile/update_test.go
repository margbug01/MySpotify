package mobile

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vinyl/internal/spotify"
)

const manifest = `{"version":"0.4.56","versionCode":4056,"minSdk":29,"notes":"new","url":"https://github.com/margbug01/MySpotify/releases/download/v0.4.56/MySpotify-0.4.56-android-arm64.apk","size":3,"sha256":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}`

// About offers only newer, compatible builds from this repository.
func TestAndroidUpdate(t *testing.T) {
	for _, tc := range []struct {
		current int64
		sdk     int
		offer   bool
	}{{4055, 29, true}, {4056, 35, false}, {4057, 35, false}, {4055, 28, false}} {
		u, err := parseUpdate([]byte(manifest), tc.current, tc.sdk)
		if err != nil || (u != nil) != tc.offer || u != nil && u.Notes != "new" {
			t.Errorf("%+v: %v %v", tc, u, err)
		}
	}
	for _, change := range [][2]string{{"https:", "http:"}, {"github.com", "github.com.example"}, {"MySpotify/releases", "other/releases"}, {"download/", "download/../"}, {"4056", "4057"}, {"ba7816", "xxxxxx"}} {
		if _, err := parseUpdate([]byte(strings.Replace(manifest, change[0], change[1], 1)), 4055, 35); err == nil {
			t.Errorf("accepted %v", change)
		}
	}
}

// The iOS prompt needs both a higher numeric version and its own IPA on the release.
func TestIOSUpdate(t *testing.T) {
	old := spotify.Client.Transport
	defer func() { spotify.Client.Transport = old }()
	for _, tc := range []struct {
		version, asset string
		valid          bool
	}{
		{"0.9.9", "MySpotify-0.10.0-ios-arm64.ipa", true},
		{"0.10.0", "MySpotify-0.10.0-ios.ipa", false},
		{"0.11.0", "MySpotify-0.10.0-ios.ipa", false},
		{"0.9.0", "MySpotify-0.10.0-android.apk", false},
		{"0.9.0", "MySpotify-0.9.9-ios.ipa", false},
	} {
		spotify.Client.Transport = publicTransport(func(r *http.Request) *http.Response {
			if r.URL.String() != "https://api.github.com/repos/margbug01/MySpotify/releases/latest" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Fatal("unsafe update request")
			}
			return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v0.10.0","body":"notes","assets":[{"name":"` + tc.asset + `"}]}`))}
		})
		got := CheckIOSUpdate(tc.version)
		if (got != "") != tc.valid || tc.valid && (!strings.Contains(got, releases+"tag/v0.10.0") || !strings.Contains(got, `"notes":"notes"`)) {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

type progressSink struct{}

func (progressSink) Progress(int) {}

// Only a complete download with the advertised digest remains installable.
func TestAPKVerification(t *testing.T) {
	var u AndroidUpdate
	if err := json.Unmarshal([]byte(manifest), &u); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "update.apk")
	for _, body := range []string{"abc", "ab", "abcd", "abd"} {
		err := u.save(strings.NewReader(body), path, progressSink{})
		data, readErr := os.ReadFile(path)
		if body == "abc" {
			if err != nil || string(data) != body {
				t.Fatal(err, readErr)
			}
		} else if err == nil || !os.IsNotExist(readErr) {
			t.Errorf("kept invalid %q", body)
		}
	}
}
