package spotify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// On macOS ResolveMediaContext builds the manifest from storage-resolve and
// seektable when both succeed, and falls back to sneaktables when either
// fails — never hitting sneaktables on the happy path.
func TestResolveMediaUsesNativeHLSWithSneaktablesFallback(t *testing.T) {
	oldSR, oldST, oldHLS, oldClient := fetchStorageResolve, fetchSeektable, fetchHLSManifest, Client
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		if strings.HasPrefix(req.URL.Path, "/track-playback/v1/media/") {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
				`{"media":{"spotify:track:song":{"item":{"track_type":"AUDIO","metadata":{"duration":190000},"manifest":{"file_ids_mp4_cbcs":[{"file_id":"aabb","bitrate":256000,"format":11,"audio_quality":"VERY_HIGH"}]}}}}}`,
			))}, nil
		}
		return &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("unexpected"))}, nil
	})}
	defer func() {
		fetchStorageResolve, fetchSeektable, fetchHLSManifest, Client = oldSR, oldST, oldHLS, oldClient
		SetIdentity(Identity{})
	}()
	SetIdentity(Identity{Token: "t", ClientToken: "c", Expires: time.Now().Add(time.Hour)})

	srCalls, stCalls, hlsCalls := 0, 0, 0
	srFail, stFail := false, false
	fetchStorageResolve = func(ctx context.Context, fileID string, format int) ([]string, error) {
		srCalls++
		if srFail || fileID != "aabb" || format != 11 {
			return nil, errors.New("storage-resolve down")
		}
		return []string{"https://audio-fa.spotifycdn.com/audio/aabb?tok=1", "https://mirror/aabb"}, nil
	}
	fetchSeektable = func(ctx context.Context, fileID string) ([]byte, error) {
		stCalls++
		if stFail {
			return nil, errors.New("seektable 503")
		}
		return []byte(`{"seektableVersion":2,"offset":800,"timescale":48000,"segments":[{"duration":480000,"size":9000}]}`), nil
	}
	fetchHLSManifest = func(ctx context.Context, fileID string) ([]byte, error) {
		hlsCalls++
		return []byte("#EXTM3U\n#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"data:text/plain;base64,AAAA\"\n#EXT-X-ENDLIST\n"), nil
	}

	m, err := ResolveMediaContext(context.Background(), "spotify:track:song")
	if err != nil {
		t.Fatal(err)
	}
	if hlsCalls != 0 || srCalls != 1 || stCalls != 1 {
		t.Fatalf("happy path calls sr=%d st=%d hls=%d, want 1 1 0", srCalls, stCalls, hlsCalls)
	}
	for _, want := range []string{
		`skd://aabb`,
		`#EXT-X-MAP:URI="https://audio-fa.spotifycdn.com/audio/aabb?tok=1",BYTERANGE="800@0"`,
		"#EXTINF:10,",
		"#EXT-X-BYTERANGE:9000@800",
	} {
		if !strings.Contains(m.Manifest, want) {
			t.Errorf("native manifest missing %q:\n%s", want, m.Manifest)
		}
	}
	if m.Format != 11 || m.FileID != "aabb" || m.AudioQuality != "VERY_HIGH" || m.Bitrate != 256000 || m.Duration != 190*time.Second {
		t.Errorf("Media fields = %+v", m)
	}

	// Seektable failure falls back to sneaktables and adapts the key line.
	stFail = true
	m, err = ResolveMedia("spotify:track:song")
	if err != nil {
		t.Fatal(err)
	}
	if hlsCalls != 1 || !strings.Contains(m.Manifest, "skd://aabb") {
		t.Fatalf("fallback after seektable failure: hlsCalls=%d manifest=%s", hlsCalls, m.Manifest)
	}

	// Storage-resolve failure also falls back, without asking seektable.
	stFail = false
	srFail = true
	stBefore := stCalls
	m, err = ResolveMedia("spotify:track:song")
	if err != nil {
		t.Fatal(err)
	}
	if hlsCalls != 2 || stCalls != stBefore {
		t.Fatalf("fallback after storage-resolve failure: hlsCalls=%d stCalls=%d", hlsCalls, stCalls)
	}
}
