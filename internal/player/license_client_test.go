package player

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// licTestEnv restores Spotify's identity, Renew and the licence globals at
// the end of a test and starts each as signed in as token "old".
func licTestEnv(t *testing.T) {
	t.Helper()
	host, origin, melody, spOrigin := licenseHost, licenseOrigin, licMelodyEndpoint, licSpclientOrigin
	renew := spotify.Renew
	sleep := licenseRetrySleep
	t.Cleanup(func() {
		licenseHost, licenseOrigin, licMelodyEndpoint, licSpclientOrigin = host, origin, melody, spOrigin
		spotify.Renew = renew
		licenseRetrySleep = sleep
		spotify.SetIdentity(spotify.Identity{})
	})
	spotify.SetIdentity(spotify.Identity{Token: "old", ClientToken: "ct", Expires: time.Now().Add(time.Hour)})
}

// Certificates keep max-age minus ten minutes with a floor of fifty.
func TestLicenseCertTTL(t *testing.T) {
	if got := licCertTTL(1200, true); got != 10*time.Minute {
		t.Fatalf("1200s max-age: ttl %v, want 10m", got)
	}
	for _, c := range []struct {
		age int64
		ok  bool
	}{{600, true}, {300, true}, {0, false}} {
		if got := licCertTTL(c.age, c.ok); got != 50*time.Minute {
			t.Fatalf("max-age %v (%v): ttl %v, want default 50m", c.age, c.ok, got)
		}
	}
}

// A certificate is fetched with the browser's headers and cached per key
// system, concurrent callers sharing one fetch.
func TestLicenseCertificateHeadersAndCache(t *testing.T) {
	licTestEnv(t)
	var mu sync.Mutex
	hits := 0
	var gotHeader http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/application-certificate" || r.Method != http.MethodGet {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		mu.Lock()
		hits++
		gotHeader = r.Header.Clone()
		mu.Unlock()
		w.Header().Set("Cache-Control", "max-age=1200, must-revalidate")
		w.Write([]byte("CERT-BYTES"))
	}))
	defer srv.Close()
	licenseHost = srv.URL

	c := NewLicenseClient()
	var wg sync.WaitGroup
	out := make([][]byte, 8)
	errs := make([]error, 8)
	for i := range out {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out[i], errs[i] = c.Certificate(context.Background(), "com.example.ks")
		}(i)
	}
	wg.Wait()
	for i := range out {
		if errs[i] != nil || string(out[i]) != "CERT-BYTES" {
			t.Fatalf("caller %d: %q, %v", i, out[i], errs[i])
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if hits != 1 {
		t.Fatalf("certificate endpoint asked %d times for 8 concurrent callers, want 1", hits)
	}
	want := map[string]string{
		"User-Agent":      spotify.BrowserUserAgent(),
		"Origin":          "https://open.spotify.com",
		"Referer":         "https://open.spotify.com/",
		"Accept":          "*/*",
		"Accept-Language": l10n.Language(),
		"Sec-Fetch-Dest":  "empty",
		"Sec-Fetch-Mode":  "cors",
		"Sec-Fetch-Site":  "same-site",
		"client-token":    "ct",
	}
	for k, v := range want {
		if got := gotHeader.Get(k); got != v {
			t.Errorf("header %s = %q, want %q", k, got, v)
		}
	}
	if got := gotHeader.Get("Authorization"); got != "" {
		t.Errorf("certificate GET sent Authorization %q", got)
	}
}

// A 401 from the certificate service renews the identity once and asks again.
func TestLicenseCertificateRenewsOn401(t *testing.T) {
	licTestEnv(t)
	hits, renewed := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("client-token") != "ct-new" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte("CERT2"))
	}))
	defer srv.Close()
	licenseHost = srv.URL
	spotify.Renew = func() (spotify.Identity, error) {
		renewed++
		return spotify.Identity{Token: "tok-new", ClientToken: "ct-new", Expires: time.Now().Add(time.Hour)}, nil
	}
	out, err := NewLicenseClient().Certificate(context.Background(), "ks")
	if err != nil || string(out) != "CERT2" || hits != 2 || renewed != 1 {
		t.Fatalf("cert %q err %v: hits %d renewed %d, want 2 and 1", out, err, hits, renewed)
	}
}

// Exchange resolves melody's URL (asking once and caching until expiry),
// appends assetId query properly and posts with browser + auth headers.
func TestLicenseExchangeMelodyURLAndHeaders(t *testing.T) {
	licTestEnv(t)
	var mu sync.Mutex
	melodyHits, postHits := 0, 0
	var melodyURL, postURL *url.URL
	var postHeader, melodyHeader http.Header
	var postBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/melody":
			melodyHits++
			melodyURL = r.URL
			melodyHeader = r.Header.Clone()
			// Relative melody URI with an existing query parameter.
			json.NewEncoder(w).Encode(map[string]any{
				"uri":     "/custom-license?foo=bar",
				"expires": time.Now().Add(10 * time.Minute).Unix(),
			})
		case "/custom-license":
			postHits++
			postURL = r.URL
			postHeader = r.Header.Clone()
			postBody, _ = io.ReadAll(r.Body)
			w.Write([]byte("CKC"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	// Keep licenseHost's production value so melody resolution runs, while
	// melody's endpoint and relative-URI base point at the local server.
	licenseHost = defaultLicenseHost
	licMelodyEndpoint = srv.URL + "/melody"
	licSpclientOrigin = srv.URL
	c := NewLicenseClient()

	keySystemArg := "com.example/key system"
	for i := 0; i < 2; i++ {
		out, status, wait, err := c.Exchange(context.Background(), keySystemArg, "audio", []byte("SPC"), "")
		if err != nil || status != 200 || string(out) != "CKC" || wait != 0 {
			t.Fatalf("exchange %d: status %d wait %v err %v out %q", i, status, wait, err, out)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if melodyHits != 1 || postHits != 2 {
		t.Fatalf("melody asked %d times, licence %d times; want 1 and 2", melodyHits, postHits)
	}
	q := melodyURL.Query()
	if q.Get("keysystem") != keySystemArg || q.Get("mediatype") != "audio" || q.Get("sdk_name") != "harmony" || q.Get("sdk_version") != spotify.CurrentHarmonyVersion() {
		t.Fatalf("melody query %v", q)
	}
	if postURL.Path != "/custom-license" || postURL.Query().Get("foo") != "bar" {
		t.Fatalf("licence posted to %s", postURL)
	}
	wantAsset := ""
	if strings.HasPrefix(licenseQuery, "?") {
		wantAsset = "hex"
	}
	if postURL.Query().Get("assetId") != wantAsset {
		t.Fatalf("assetId = %q, want %q (url %s)", postURL.Query().Get("assetId"), wantAsset, postURL)
	}
	if !bytes.Equal(postBody, []byte("SPC")) {
		t.Fatalf("posted body %q", postBody)
	}
	if postHeader.Get("Authorization") != "Bearer old" || postHeader.Get("client-token") != "ct" ||
		postHeader.Get("Content-Type") != "application/octet-stream" || postHeader.Get("User-Agent") != spotify.BrowserUserAgent() ||
		postHeader.Get("Origin") != "https://open.spotify.com" || postHeader.Get("Accept") != "*/*" ||
		postHeader.Get("Sec-Fetch-Site") != "same-site" {
		t.Fatalf("licence POST headers missing browser/auth fields: %v", postHeader)
	}
	if melodyHeader.Get("Authorization") != "Bearer old" || melodyHeader.Get("app-platform") != "WebPlayer" ||
		melodyHeader.Get("Accept") != "application/json" || melodyHeader.Get("Origin") != "https://open.spotify.com" {
		t.Fatalf("melody GET headers missing fields: %v", melodyHeader)
	}
}

// A relative melody URI is anchored on spclient, and queries join cleanly.
func TestLicenseMelodyURIResolution(t *testing.T) {
	if got := licResolveMelodyURI("fairplay-license/v1/audio/license"); got != "https://spclient.wg.spotify.com/fairplay-license/v1/audio/license" {
		t.Fatalf("relative uri resolved to %s", got)
	}
	if got := licResolveMelodyURI("/fairplay-license/v1/audio/license"); got != "https://spclient.wg.spotify.com/fairplay-license/v1/audio/license" {
		t.Fatalf("leading-slash uri resolved to %s", got)
	}
	if got := licResolveMelodyURI("https://other.example/lic"); got != "https://other.example/lic" {
		t.Fatalf("absolute uri changed to %s", got)
	}
}

// An overridden licenseHost or overrideURL goes straight to the licence
// server without asking melody, and a failing melody falls back to licenseHost.
func TestLicenseExchangeTargetSelection(t *testing.T) {
	licTestEnv(t)
	var paths []string
	melodyHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/melody") {
			melodyHits++
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		paths = append(paths, r.URL.Path)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	// Overridden licenseHost: no melody call, direct audio path.
	licenseHost = srv.URL
	licMelodyEndpoint = srv.URL + "/melody"
	c := NewLicenseClient()
	if _, status, _, err := c.Exchange(context.Background(), "ks", "audio", []byte("x"), ""); err != nil || status != 200 {
		t.Fatalf("direct exchange: %d %v", status, err)
	}
	if _, _, _, err := c.Exchange(context.Background(), "ks", "video", []byte("x"), ""); err != nil {
		t.Fatal(err)
	}
	// overrideURL relative (music video path on licenseOrigin) and absolute.
	licenseOrigin = srv.URL
	if _, _, _, err := c.Exchange(context.Background(), "ks", "audio", []byte("x"), "/mv-lic"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := c.Exchange(context.Background(), "ks", "audio", []byte("x"), srv.URL+"/abs-lic"); err != nil {
		t.Fatal(err)
	}
	if melodyHits != 0 {
		t.Fatalf("melody called %d times for overridden licenseHost/overrideURL", melodyHits)
	}
	if len(paths) != 4 || paths[0] != "/audio/license" || paths[1] != "/video/license" || paths[2] != "/mv-lic" || paths[3] != "/abs-lic" {
		t.Fatalf("paths hit: %v", paths)
	}

	// Production licenseHost with melody failing 500: falls back to licenseHost's audio URL.
	licenseHost = defaultLicenseHost
	paths = nil
	licMelodyEndpoint = srv.URL + "/melody"
	target, err := c.licenseTarget(context.Background(), "ks-fallback", "audio", "")
	wantFallback := defaultLicenseHost + "/audio/license" + licenseQuery
	if err != nil || target != wantFallback {
		t.Fatalf("fallback target %q (err %v), want %q", target, err, wantFallback)
	}
	if melodyHits != 1 {
		t.Fatalf("melody called %d times for failing endpoint, want 1", melodyHits)
	}
}

// Exchange renews once on 401, returns a Retry-After 429 at once, and retries
// a headerless 429 with bounded jittered sleeps and the same token.
func TestLicenseExchangeRetriesAndBackoff(t *testing.T) {
	licTestEnv(t)
	mode := "401"
	hits, renewed := 0, 0
	var tokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		tokens = append(tokens, r.Header.Get("Authorization"))
		switch mode {
		case "401":
			if r.Header.Get("Authorization") == "Bearer new" {
				w.Write([]byte("renewed"))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		case "429-after":
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
		case "429-backoff":
			if hits < 3 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Write([]byte("after-backoff"))
		case "429-always":
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer srv.Close()
	licenseHost = srv.URL
	c := NewLicenseClient()

	spotify.Renew = func() (spotify.Identity, error) {
		renewed++
		return spotify.Identity{Token: "new", ClientToken: "ct", Expires: time.Now().Add(time.Hour)}, nil
	}
	out, status, _, err := c.Exchange(context.Background(), "ks", "audio", []byte("b"), "")
	if err != nil || status != 200 || string(out) != "renewed" || renewed != 1 || hits != 2 {
		t.Fatalf("401 retry: status %d renewed %d hits %d err %v", status, renewed, hits, err)
	}

	mode, hits = "429-after", 0
	_, status, wait, err := c.Exchange(context.Background(), "ks", "audio", []byte("b"), "")
	if err != nil || status != 429 || wait != 7*time.Second || hits != 1 {
		t.Fatalf("429 with Retry-After: status %d wait %v hits %d err %v", status, wait, hits, err)
	}

	// Headerless 429s: sleep durations come from licenseRetrySleep, no real sleep.
	spotify.SetIdentity(spotify.Identity{Token: "old", ClientToken: "ct", Expires: time.Now().Add(time.Hour)})
	mode, hits = "429-backoff", 0
	tokens = nil
	var sleeps []time.Duration
	licenseRetrySleep = func(ctx context.Context, d time.Duration) bool {
		sleeps = append(sleeps, d)
		return true
	}
	out, status, _, err = c.Exchange(context.Background(), "ks", "audio", []byte("b"), "")
	if err != nil || status != 200 || string(out) != "after-backoff" || hits != 3 || len(sleeps) != 2 {
		t.Fatalf("429 backoff success: status %d hits %d sleeps %v err %v", status, hits, sleeps, err)
	}
	// ±20% jitter around 1.5s and 3.5s, and the same identity token reused.
	if sleeps[0] < 1200*time.Millisecond || sleeps[0] > 1800*time.Millisecond ||
		sleeps[1] < 2800*time.Millisecond || sleeps[1] > 4200*time.Millisecond {
		t.Fatalf("backoff durations out of jitter range: %v", sleeps)
	}
	for _, tok := range tokens {
		if tok != "Bearer old" {
			t.Fatalf("429 retries changed Authorization token: %v", tokens)
		}
	}

	// Persistent headerless 429: initial + license429MaxRetries tries, returns 429 with wait 0.
	mode, hits = "429-always", 0
	sleeps = nil
	_, status, wait, err = c.Exchange(context.Background(), "ks", "audio", []byte("b"), "")
	if err != nil || status != 429 || wait != 0 || hits != 1+license429MaxRetries || len(sleeps) != license429MaxRetries {
		t.Fatalf("persistent 429: status %d wait %v hits %d sleeps %d err %v", status, wait, hits, len(sleeps), err)
	}

	// The player waits that out and asks again: once a time while Spotify still
	// says no, not four times, and with the retries back after a licence.
	hits = 0
	c.Exchange(context.Background(), "ks", "audio", []byte("b"), "")
	if hits != 1 {
		t.Fatalf("still throttled: asked %d times, want 1", hits)
	}
	mode, hits = "429-backoff", 5
	c.Exchange(context.Background(), "ks", "audio", []byte("b"), "")
	mode, hits, sleeps = "429-always", 0, nil

	// A deadline too near for the wait gives the 429 at once, with time left to
	// say why the song did not start.
	near, stop := context.WithTimeout(context.Background(), time.Second)
	_, status, _, err = c.Exchange(near, "ks", "audio", []byte("b"), "")
	stop()
	if err != nil || status != 429 || len(sleeps) != 0 {
		t.Fatalf("near its deadline: status %d err %v after sleeps %v", status, err, sleeps)
	}
	c.setThrottled(false)

	// Cancelling ctx during backoff stops retrying immediately.
	ctx, cancel := context.WithCancel(context.Background())
	hits = 0
	licenseRetrySleep = func(c context.Context, d time.Duration) bool {
		cancel()
		return false
	}
	_, _, _, err = c.Exchange(ctx, "ks", "audio", []byte("b"), "")
	if err == nil || !strings.Contains(err.Error(), context.Canceled.Error()) || hits != 1 {
		t.Fatalf("cancelled backoff: hits %d err %v", hits, err)
	}
}

// What this system's key system asks of melody and of the licence service:
// Widevine's own name and address, with no assetId of FairPlay's, and its
// binary messages passed through the page's /license byte for byte.
func TestLicenseThroughThePageForThisKeySystem(t *testing.T) {
	licTestEnv(t)
	want := struct{ keySystem, fallback string }{"com.widevine.alpha", "https://spclient.wg.spotify.com/widevine-license/v1/audio/license"}
	if runtime.GOOS == "darwin" {
		want.keySystem, want.fallback = "com.apple.fps.1_0", "https://spclient.wg.spotify.com/fairplay-license/v1/audio/license?assetId=hex"
	}
	if got := licFallbackLicenseURL("audio"); got != want.fallback {
		t.Errorf("without melody the licence is asked at %s, want %s", got, want.fallback)
	}

	challenge, licence := make([]byte, 512), make([]byte, 512)
	for i := range challenge {
		challenge[i], licence[i] = byte(i), byte(255-i)
	}
	var asked, query string
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/melody" {
			asked = r.URL.Query().Get("keysystem")
			json.NewEncoder(w).Encode(map[string]any{"uri": "lic", "expires": time.Now().Add(time.Hour).Unix()})
			return
		}
		query = r.URL.RawQuery
		got, _ = io.ReadAll(r.Body)
		w.Write(licence)
	}))
	defer srv.Close()
	licMelodyEndpoint, licSpclientOrigin = srv.URL+"/melody", srv.URL

	w := &Web{addr: "page", outs: map[int]*webOut{}, cmds: make(chan string, 1)}
	o := &webOut{w: w, gen: 1}
	w.outs[1] = o
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://page/license?gen=1", bytes.NewReader(challenge)))
	if asked != want.keySystem {
		t.Errorf("melody asked for %q, want %q", asked, want.keySystem)
	}
	if wantQuery := strings.TrimPrefix(want.fallback[strings.LastIndex(want.fallback, "license")+len("license"):], "?"); query != wantQuery {
		t.Errorf("licence asked with query %q, want %q", query, wantQuery)
	}
	if rec.Code != http.StatusOK || !bytes.Equal(got, challenge) || !bytes.Equal(rec.Body.Bytes(), licence) || o.licence != http.StatusOK {
		t.Errorf("page got http %d; challenge kept %v, licence kept %v, noted %d", rec.Code, bytes.Equal(got, challenge), bytes.Equal(rec.Body.Bytes(), licence), o.licence)
	}
}

// A certificate Spotify throttles or fails is noted on the track as a licence
// is, to be waited out: taken for the network's failure, the song was asked
// for again two seconds later, and passed over.
func TestLicenseCertificateFailureIsNoted(t *testing.T) {
	licTestEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	licenseHost = srv.URL
	w := &Web{addr: "page", outs: map[int]*webOut{}, cmds: make(chan string, 1)}
	o := &webOut{w: w, gen: 1}
	w.outs[1] = o
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://page/cert?gen=1", nil))
	if rec.Code != http.StatusTooManyRequests || o.licence != http.StatusTooManyRequests || o.wait != time.Minute {
		t.Fatalf("page got http %d; noted %d, wait %v", rec.Code, o.licence, o.wait)
	}
}

// Waiting on a certificate another track is fetching ends with one's own
// track: a fetch that hung held up every track after.
func TestLicenseCertificateWaitEndsWithTheTrack(t *testing.T) {
	licTestEnv(t)
	asked, hang := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(asked)
		<-hang
	}))
	defer srv.Close()
	licenseHost = srv.URL
	c := NewLicenseClient()
	first := make(chan struct{})
	go func() {
		defer close(first)
		c.Certificate(context.Background(), "ks")
	}()
	<-asked
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Certificate(ctx, "ks"); err != context.Canceled {
		t.Errorf("waiting on the fetch: %v, want cancelled", err)
	}
	close(hang)
	<-first
}
