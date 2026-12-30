//go:build darwin

package player

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// avLoopbackHTTPForTests overrides cdnDo/mirrorsOf for tests so fetchPart/getRange
// only ever talk to 127.0.0.1 servers and never to Spotify mirror APIs.
func avLoopbackHTTPForTests(t *testing.T) {
	t.Helper()
	origCDN, origMirrors := cdnDo, mirrorsOf
	localClient := &http.Client{Timeout: 5 * time.Second}
	cdnDo = func(req *http.Request) (*http.Response, error) {
		u, err := url.Parse(req.URL.String())
		if err != nil || !strings.HasPrefix(u.Host, "127.0.0.1:") {
			t.Errorf("test attempted non-loopback CDN request: %s", req.URL)
			return nil, fmt.Errorf("blocked non-loopback URL %s", req.URL)
		}
		return localClient.Do(req)
	}
	mirrorsOf = func(string) ([]string, error) { return nil, nil }
	t.Cleanup(func() {
		cdnDo, mirrorsOf = origCDN, origMirrors
	})
}

func TestAVProxyManifestSegmentsRangeAndCache(t *testing.T) {
	avLoopbackHTTPForTests(t)

	var cdnDown atomic.Int32
	var mu sync.Mutex
	hits := map[string]int{}
	bodyBytes := bytes.Repeat([]byte("0123456789abcdef"), 16) // 256 bytes

	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cdnDown.Load() != 0 {
			http.Error(w, "cdn down", http.StatusBadGateway)
			return
		}
		mu.Lock()
		hits[r.URL.Path+"|"+r.Header.Get("Range")]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, "seg", time.Unix(1700000000, 0), bytes.NewReader(bodyBytes))
	}))
	defer cdn.Close()

	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.SetCache(NewCache(t.TempDir(), 1<<20))

	const skdHex = "0123456789abcdef0123456789abcdef01234567"
	manifest := "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:4\n" +
		"#EXT-X-MAP:URI=\"" + cdn.URL + "/init.mp4\"\n" +
		"#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"skd://" + skdHex + "\",IV=0x0123456789abcdef0123456789abcdef\n" +
		"#EXTINF:4.0,\n" + cdn.URL + "/seg0.m4s\n#EXT-X-ENDLIST\n"
	m := &spotify.Media{Manifest: manifest, Duration: 4 * time.Second, FileID: skdHex}
	o := b.Open(m).(*avOut)
	defer o.Close()

	// 1. Manifest over real HTTP listener: localized segment/init URLs,
	// skd:// EXT-X-KEY preserved untouched.
	resp, err := http.Get("http://" + b.addr + fmt.Sprintf("/m/%d/track.m3u8", o.gen))
	if err != nil {
		t.Fatal(err)
	}
	mb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("manifest status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/vnd.apple.mpegurl" {
		t.Fatalf("manifest Content-Type = %q", ct)
	}
	gotManifest := string(mb)
	if !strings.Contains(gotManifest, `URI="skd://`+skdHex+`"`) {
		t.Fatalf("#EXT-X-KEY skd:// URI was rewritten or lost:\n%s", gotManifest)
	}
	if !strings.Contains(gotManifest, fmt.Sprintf("/m/%d/0", o.gen)) || !strings.Contains(gotManifest, fmt.Sprintf("/m/%d/1", o.gen)) {
		t.Fatalf("manifest parts not localized under gen %d:\n%s", o.gen, gotManifest)
	}

	// 2. Ranged part fetch proxied to local CDN, then served from cache.
	getRangeReq := func(part int, rg string) (int, http.Header, []byte) {
		req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("http://%s/m/%d/%d", b.addr, o.gen, part), nil)
		if rg != "" {
			req.Header.Set("Range", rg)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("proxy request error: %v", err)
		}
		defer res.Body.Close()
		bb, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header, bb
	}

	code, hdr, partBytes := getRangeReq(1, "bytes=0-15")
	if code != http.StatusPartialContent {
		t.Fatalf("ranged proxy status = %d body=%s", code, partBytes)
	}
	if !strings.Contains(hdr.Get("Content-Range"), "0-15") {
		t.Fatalf("Content-Range = %q", hdr.Get("Content-Range"))
	}
	if !bytes.Equal(partBytes, bodyBytes[:16]) {
		t.Fatalf("proxied bytes mismatch: got %d bytes", len(partBytes))
	}
	if b.Cache.Size() <= 0 {
		t.Fatal("expected cache to hold fetched part")
	}
	mu.Lock()
	cdnRangeHits := hits["/seg0.m4s|bytes=0-15"]
	mu.Unlock()
	if cdnRangeHits != 1 {
		t.Fatalf("CDN range hits = %d, want 1", cdnRangeHits)
	}

	// Take the CDN "down": cached part must STILL be served from disk cache
	// with zero further CDN hits; uncached parts fail rather than reach external mirrors.
	cdnDown.Store(1)
	code2, _, cachedBytes := getRangeReq(1, "bytes=0-15")
	if code2 != http.StatusPartialContent || !bytes.Equal(cachedBytes, bodyBytes[:16]) {
		t.Fatalf("cached part after CDN down: status=%d len=%d", code2, len(cachedBytes))
	}
	mu.Lock()
	cdnRangeHitsAfter := hits["/seg0.m4s|bytes=0-15"]
	mu.Unlock()
	if cdnRangeHitsAfter != cdnRangeHits {
		t.Fatalf("cache miss on repeated request: CDN hits %d -> %d", cdnRangeHits, cdnRangeHitsAfter)
	}

	// Negative ServeHTTP cases.
	rec := httptest.NewRecorder()
	rBadHost := httptest.NewRequest(http.MethodGet, "http://"+b.addr+fmt.Sprintf("/m/%d/track.m3u8", o.gen), nil)
	rBadHost.Host = "evil.attacker.example"
	b.ServeHTTP(rec, rBadHost)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign Host status = %d, want 403", rec.Code)
	}

	for _, p := range []string{
		"/m/999999/track.m3u8",
		fmt.Sprintf("/m/%d/99", o.gen),
		fmt.Sprintf("/m/%d/-1", o.gen),
		"/",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://"+b.addr+p, nil)
		b.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("path %s status = %d, want 404", p, rec.Code)
		}
	}

	// Closing output removes it from proxy maps immediately (404 before Close).
	o.Close()
	if b.out(o.gen) != nil {
		t.Fatal("b.out(gen) should be nil after o.Close()")
	}
	if b.recipients[uintptr(o.asset)] != nil {
		// o.asset zeroed by Close; map size should be 0 for this asset.
		t.Fatal("recipient map not cleaned")
	}
	b.mu.Lock()
	remRecips := len(b.recipients)
	b.mu.Unlock()
	if remRecips != 0 {
		t.Fatalf("recipients map still has %d entries after o.Close()", remRecips)
	}
}

func TestAVPodcastFileProxyRedirectCaching(t *testing.T) {
	avLoopbackHTTPForTests(t)

	data := bytes.Repeat([]byte("abcdefgh"), 64)
	var startHits, cdnHits, badHits int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			atomic.AddInt32(&startHits, 1)
			http.Redirect(w, r, "/cdn/file.mp3", http.StatusFound)
		case "/cdn/file.mp3":
			atomic.AddInt32(&cdnHits, 1)
			w.Header().Set("Content-Type", "audio/mpeg")
			http.ServeContent(w, r, "file.mp3", time.Unix(1700000000, 0), bytes.NewReader(data))
		case "/bad":
			atomic.AddInt32(&badHits, 1)
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	o := b.Open(&spotify.Media{File: srv.URL + "/start", Duration: 10 * time.Minute}).(*avOut)
	defer o.Close()
	if !o.file || len(o.sources) != 1 {
		t.Fatalf("file output flags: file=%v sources=%v", o.file, o.sources)
	}

	fetchPartHTTP := func(rg string) (int, []byte) {
		req, _ := http.NewRequest(http.MethodGet, "http://"+b.addr+"/m/"+strconv.Itoa(o.gen)+"/0", nil)
		if rg != "" {
			req.Header.Set("Range", rg)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		bb, _ := io.ReadAll(res.Body)
		return res.StatusCode, bb
	}

	code, bb := fetchPartHTTP("bytes=0-9")
	if code != http.StatusPartialContent || !bytes.Equal(bb, data[:10]) {
		t.Fatalf("first file range: status=%d bytes=%d", code, len(bb))
	}
	if atomic.LoadInt32(&startHits) != 1 || atomic.LoadInt32(&cdnHits) != 1 {
		t.Fatalf("first fetch hits: start=%d cdn=%d", startHits, cdnHits)
	}

	// Second range goes straight to redirected URL without re-hitting /start.
	code, bb = fetchPartHTTP("bytes=10-19")
	if code != http.StatusPartialContent || !bytes.Equal(bb, data[10:20]) {
		t.Fatalf("second file range: status=%d bytes=%d", code, len(bb))
	}
	if atomic.LoadInt32(&startHits) != 1 || atomic.LoadInt32(&cdnHits) != 2 {
		t.Fatalf("second fetch hits: start=%d (want still 1) cdn=%d (want 2)", startHits, cdnHits)
	}

	// Point wentTo at a failing URL: follow() must clear it and retry original.
	o.mu.Lock()
	o.wentTo = srv.URL + "/bad"
	o.mu.Unlock()
	code, _ = fetchPartHTTP("bytes=0-9")
	if code != http.StatusPartialContent {
		t.Fatalf("fallback after bad redirect status = %d, want 206", code)
	}
	if atomic.LoadInt32(&badHits) == 0 || atomic.LoadInt32(&startHits) < 2 {
		t.Fatalf("fallback did not hit /bad and re-resolve /start: bad=%d start=%d", badHits, startHits)
	}
	if got := o.went("src"); got != srv.URL+"/cdn/file.mp3" {
		t.Errorf("went() = %q, want redirected cdn URL", got)
	}
}

func TestAVCrossfadeLeadConsumptionAndFadeAway(t *testing.T) {
	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.SetCrossfade(20)
	if got := b.crossfadeSecs(); got != 12 {
		t.Fatalf("crossfade clamp = %v, want 12", got)
	}
	b.SetCrossfade(6)
	b.SetLead(4)

	manifest := "#EXTM3U\nhttps://cdn.invalid.test/a.m4s\n"
	o1 := b.Open(&spotify.Media{Manifest: manifest, Duration: 60 * time.Second}).(*avOut)
	o2 := b.Open(&spotify.Media{Manifest: manifest, Duration: 60 * time.Second}).(*avOut)
	defer o1.Close()
	defer o2.Close()

	o1.mu.Lock()
	o1Lead, o1Fade, o1Wait := o1.leadSecs, o1.fadeLevel, o1.fadeInWait
	o1.mu.Unlock()
	if o1Lead != 4 || o1Fade != 0 || !o1Wait {
		t.Fatalf("lead output state: lead=%v fade=%v wait=%v, want 4/0/true", o1Lead, o1Fade, o1Wait)
	}
	o2.mu.Lock()
	o2Lead, o2Fade := o2.leadSecs, o2.fadeLevel
	o2.mu.Unlock()
	if o2Lead != 0 || o2Fade != 1 {
		t.Fatalf("lead must be consumed by first Open only: o2 lead=%v fade=%v", o2Lead, o2Fade)
	}

	// Lead fade-in starts when playback reports running and reaches 1 at leadSecs.
	o1.mu.Lock()
	o1.fading = false
	o1.fadeLevel = 0
	o1.fadeInWait = true
	o1.playing = true
	nowT := time.Now()
	o1.observeLocked(nowT, avCMTimeFromDuration(0), true, 0, false, avTimeControlPlaying, 6)
	if !o1.fading || o1.fadeInWait {
		t.Fatal("lead fade did not start when running")
	}
	o1.observeLocked(o1.fadeStart.Add(2*time.Second), avCMTimeFromDuration(2*time.Second), true, 0, false, avTimeControlPlaying, 6)
	midIn := o1.fadeLevel
	o1.observeLocked(o1.fadeStart.Add(4*time.Second), avCMTimeFromDuration(4*time.Second), true, 0, false, avTimeControlPlaying, 6)
	endIn := o1.fadeLevel
	o1.mu.Unlock()
	if math.Abs(midIn-math.Sqrt(0.5)) > 0.02 || math.Abs(endIn-1) > 1e-6 {
		t.Errorf("lead fade-in curve: mid=%v end=%v, want ~0.707/1", midIn, endIn)
	}

	// FadeAway on o1 ramps down to silence with cos curve and emits no OnEnd.
	o1.FadeAway()
	o1.mu.Lock()
	midOutT := o1.fadeStart.Add(3 * time.Second)
	a := o1.observeLocked(midOutT, avCMTimeFromDuration(59*time.Second), true, 0, false, avTimeControlPlaying, 6)
	midFade := o1.fadeLevel
	a2 := o1.observeLocked(o1.fadeStart.Add(7*time.Second), avCMTimeFromDuration(59*time.Second), true, 0, false, avTimeControlPaused, 6)
	finalFade, stillFading := o1.fadeLevel, o1.fading
	o1.mu.Unlock()
	if math.Abs(midFade-math.Sqrt(0.5)) > 0.02 {
		t.Errorf("FadeAway midpoint level = %v, want ~0.707", midFade)
	}
	if finalFade != 0 || stillFading {
		t.Errorf("FadeAway final: level=%v fading=%v, want 0/false", finalFade, stillFading)
	}
	if a.endFn != nil || a2.endFn != nil {
		t.Error("fadingAway output must not emit endFn")
	}
}

func TestAVOutPodcastFileRealPlaybackOverLocalProxy(t *testing.T) {
	avLoopbackHTTPForTests(t)
	mp3, err := os.ReadFile(filepath.Join("testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "seek.mp3", time.Unix(1700000000, 0), bytes.NewReader(mp3))
	}))
	defer cdn.Close()

	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	o := b.Open(&spotify.Media{File: cdn.URL + "/seek.mp3", Duration: 5 * time.Second}).(*avOut)
	defer o.Close()
	o.SetVolume(0) // silent

	o.Play()
	// Pump main runloop so AVPlayerItem/AVPlayer advance; pollLoop runs on its
	// own goroutine and updates o.pos from currentTime.
	started := avWaitCond(t, 6*time.Second, func() bool {
		avTestPumpMain(t, 40*time.Millisecond)
		return o.Playing() && o.Position() > 200*time.Millisecond
	})
	if !started {
		fmsg, _, _ := o.Fault()
		t.Fatalf("AVPlayer did not advance over local HTTP proxy: pos=%v playing=%v fault=%q", o.Position(), o.Playing(), fmsg)
	}
	dur := o.Duration()
	t.Logf("podcast MP3 over proxy playing: pos=%v dur=%v", o.Position(), dur)
	if dur < 4*time.Second || dur > 6*time.Second {
		t.Fatalf("file duration from AVPlayerItem = %v, want ~5.04s", dur)
	}

	o.Pause()
	p1 := o.Position()
	avTestPumpMain(t, 350*time.Millisecond)
	p2 := o.Position()
	if absAVDuration(p2-p1) > 50*time.Millisecond {
		t.Fatalf("position moved while paused: %v -> %v", p1, p2)
	}

	o.Seek(2 * time.Second)
	landed := avWaitCond(t, 3*time.Second, func() bool {
		avTestPumpMain(t, 50*time.Millisecond)
		return absAVDuration(o.Position()-2*time.Second) < 350*time.Millisecond
	})
	if !landed {
		t.Fatalf("Seek(2s) did not land near 2s: pos=%v", o.Position())
	}
}
