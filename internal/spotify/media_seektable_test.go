package spotify

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// buildSeektableM3U8 lays out init BYTERANGE map and segment byte ranges
// exactly as web player ea does, using inclusive byteEnd from seektable.
func TestBuildSeektableM3U8MatchesEA(t *testing.T) {
	raw := []byte(`{"seektableVersion":2,"offset":1000,"timescale":1000,"segments":[{"duration":10000,"size":5000},{"duration":2500,"size":1250}]}`)
	m, err := buildSeektableM3U8("https://cdn.test/audio/file?tok=1", "AA11", raw)
	if err != nil {
		t.Fatal(err)
	}
	wantLines := []string{
		"#EXTM3U",
		"#EXT-X-VERSION:6",
		"#EXT-X-TARGETDURATION:10",
		"#EXT-X-MEDIA-SEQUENCE:0",
		"#EXT-X-PLAYLIST-TYPE:VOD",
		`#EXT-X-KEY:METHOD=SAMPLE-AES,URI="skd://aa11",KEYFORMATVERSIONS="1",KEYFORMAT="com.apple.streamingkeydelivery"`,
		`#EXT-X-MAP:URI="https://cdn.test/audio/file?tok=1",BYTERANGE="1000@0"`,
		"#EXTINF:10,",
		"#EXT-X-BYTERANGE:5000@1000",
		"https://cdn.test/audio/file?tok=1",
		"#EXTINF:2.5,",
		"#EXT-X-BYTERANGE:1250@6000",
		"https://cdn.test/audio/file?tok=1",
		"#EXT-X-ENDLIST",
	}
	if m != strings.Join(wantLines, "\n")+"\n" {
		t.Fatalf("manifest mismatch:\n%s\nwant:\n%s", m, strings.Join(wantLines, "\n"))
	}
	// Map line comes before the first EXTINF (headOf and localizer expect it).
	if strings.Index(m, "#EXT-X-MAP:") > strings.Index(m, "#EXTINF:") {
		t.Fatal("EXT-X-MAP after EXTINF")
	}

	for name, bad := range map[string]string{
		"version 1":    `{"seektableVersion":1,"offset":1000,"timescale":1000,"segments":[{"duration":100,"size":10}]}`,
		"no timescale": `{"seektableVersion":2,"offset":1000,"timescale":0,"segments":[{"duration":100,"size":10}]}`,
		"no segments":  `{"seektableVersion":2,"offset":1000,"timescale":1000,"segments":[]}`,
		"bad json":     `{not json`,
	} {
		if _, err := buildSeektableM3U8("https://cdn.test/a", "aa11", []byte(bad)); err == nil {
			t.Errorf("%s: accepted malformed seektable", name)
		}
	}
}

// ResolveMediaContext returns immediately when its context is already
// cancelled, rather than starting HTTP requests.
func TestResolveMediaContextHonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ResolveMediaContext(ctx, "spotify:track:x"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
