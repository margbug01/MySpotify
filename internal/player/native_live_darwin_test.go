//go:build darwin

package player

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

type liveStats struct {
	mu       sync.Mutex
	licStat  map[int]int
	licPosts int
	ctPosts  int
	tokGets  int
	mediaGET int
	stPut    map[int]int
}

func (s *liveStats) addStatus(r *http.Request, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.Contains(r.URL.Host, "clienttoken"):
		s.ctPosts++
	case r.Method == http.MethodGet && strings.Contains(p, "/api/token"):
		s.tokGets++
	case r.Method == http.MethodGet && strings.Contains(p, "/track-playback/v1/media/"):
		s.mediaGET++
	case r.Method == http.MethodPost && strings.Contains(p, "license") && !strings.Contains(p, "melody"):
		s.licPosts++
		s.licStat[status]++
	case r.Method == http.MethodPut && strings.Contains(p, "/track-playback/v1/devices/") && strings.HasSuffix(p, "/state"):
		s.stPut[status]++
	}
}

type liveSnapshot struct {
	licStat  map[int]int
	licPosts int
	ctPosts  int
	tokGets  int
	mediaGET int
	stPut    map[int]int
}

func (s *liveStats) snapshot() liveSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := liveSnapshot{licPosts: s.licPosts, ctPosts: s.ctPosts, tokGets: s.tokGets, mediaGET: s.mediaGET, licStat: map[int]int{}, stPut: map[int]int{}}
	for k, v := range s.licStat {
		c.licStat[k] = v
	}
	for k, v := range s.stPut {
		c.stPut[k] = v
	}
	return c
}

type liveRT struct {
	base  http.RoundTripper
	stats *liveStats
}

func (rt *liveRT) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := rt.base.RoundTrip(r)
	if err == nil && res != nil {
		rt.stats.addStatus(r, res.StatusCode)
	}
	return res, err
}

// TestLiveNativePlayerSkips plays real tracks through Player and the native
// AVPlayer backend (no WebView, no window), then stress-tests 8 rapid Next
// clicks and normal skips, checking licence counts, 429s, client-token
// stability and track-playback state reporting status codes. Skips unless
// VINYL_LIVE_NATIVE=1. Uses an isolated cookie copy; writes nothing to the
// user's real settings directory.
func TestLiveNativePlayerSkips(t *testing.T) {
	if os.Getenv("VINYL_LIVE_NATIVE") != "1" {
		t.Skip("set VINYL_LIVE_NATIVE=1 to run live native player skip stress test")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(home, "Library", "Application Support", "Vinyl")

	chain := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", "dev.margbug.vinyl", "-a", "account-cookies", "-w", chain).Output()
	if err != nil {
		t.Fatalf("keychain key read: %v", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(out)))
	if err != nil || len(key) != 32 {
		t.Fatal("bad keychain key")
	}
	sealed, err := os.ReadFile(filepath.Join(dataDir, "account-cookies"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
	if err != nil {
		t.Fatalf("unseal cookies: %v", err)
	}

	tmp := t.TempDir()
	spotify.ClientTokenFile = filepath.Join(tmp, "client-token")
	t.Cleanup(func() {
		spotify.ClientTokenFile = ""
		spotify.SignOut()
		spotify.SetIdentity(spotify.Identity{})
	})

	stats := &liveStats{licStat: map[int]int{}, stPut: map[int]int{}}
	origClient := spotify.Client
	spotify.Client = &http.Client{Transport: &liveRT{base: origClient.Transport, stats: stats}, Timeout: origClient.Timeout}
	t.Cleanup(func() { spotify.Client = origClient })

	id, err := spotify.AccountIdentity(strings.TrimSpace(string(plain)))
	if err != nil {
		t.Fatalf("AccountIdentity: %v", err)
	}
	t.Logf("account identity: anonymous=%v clientToken len=%d", id.Anonymous, len(id.ClientToken))
	spotify.SetIdentity(id)

	// Build a 20+ track queue from real queue + played history so 8 rapid skips never wrap.
	var uris []string
	seen := map[string]bool{}
	addID := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			uris = append(uris, id)
		}
	}
	var sess struct {
		Queue []struct {
			ID      string `json:"id"`
			Episode bool   `json:"episode"`
		} `json:"queue"`
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "session.json")); err == nil {
		json.Unmarshal(b, &sess)
	}
	for _, tr := range sess.Queue {
		if !tr.Episode {
			addID(tr.ID)
		}
	}
	var played []struct {
		ID string `json:"id"`
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "played.json")); err == nil {
		json.Unmarshal(b, &played)
	}
	for _, p := range played {
		if len(uris) >= 20 {
			break
		}
		addID(p.ID)
	}
	if len(uris) < 10 {
		t.Fatalf("not enough distinct track ids in history: %d", len(uris))
	}
	tracks := make([]spotify.Track, len(uris))
	for i, id := range uris {
		tracks[i] = spotify.Track{ID: id}
	}

	ch := make(chan func(), 512)
	p := New(func(fn func()) { ch <- fn })
	drain := func() {
		for {
			select {
			case fn := <-ch:
				fn()
			default:
				return
			}
		}
	}
	step := func(d time.Duration) {
		end := time.Now().Add(d)
		for time.Now().Before(end) {
			drain()
			avTestPumpMain(t, 5*time.Millisecond)
			time.Sleep(2 * time.Millisecond)
		}
		drain()
	}

	p.NewBackend = func() (AudioBackend, error) { return NewAVPlayerBackend() }
	p.SetVolume(0)
	t.Cleanup(func() { p.CloseWeb() })

	// 1. Initial play.
	p.PlayQueue(tracks, 0)
	startWait := time.Now()
	for time.Now().Sub(startWait) < 25*time.Second {
		step(500 * time.Millisecond)
		if p.Err() != "" {
			t.Fatalf("initial play error: %s", p.Err())
		}
		if p.Position() >= 2*time.Second && p.Playing() {
			break
		}
	}
	if p.Position() < 1*time.Second {
		t.Fatalf("initial track did not play: pos=%v err=%s", p.Position(), p.Err())
	}
	beforeBurst := stats.snapshot()
	t.Logf("initial play OK: track=%d/%d pos=%v stats=%+v", p.at, len(p.order), p.Position().Round(time.Millisecond), beforeBurst)

	// 2. Eight rapid Next clicks, ~120ms apart.
	for i := 0; i < 8; i++ {
		p.Next()
		step(120 * time.Millisecond)
	}
	// Give the coalesced final track time to resolve, licence and play.
	step(12 * time.Second)
	afterBurst := stats.snapshot()
	burstLic200 := afterBurst.licStat[200] - beforeBurst.licStat[200]
	burstLic429 := afterBurst.licStat[429] - beforeBurst.licStat[429]
	t.Logf("after 8 rapid Next: at=%d pos=%v playing=%v err=%q license200 delta=%d license429 delta=%d stats=%+v",
		p.at, p.Position().Round(time.Millisecond), p.Playing(), p.Err(), burstLic200, burstLic429, afterBurst)
	if p.at != 8 {
		t.Fatalf("after 8 rapid Next, at=%d, want 8", p.at)
	}
	if p.Position() < time.Second || p.Err() != "" {
		t.Fatalf("final track not playing cleanly: pos=%v err=%q", p.Position(), p.Err())
	}
	if burstLic200 > 3 {
		t.Fatalf("rapid burst burned %d granted licences, want <= 3", burstLic200)
	}
	if burstLic429 != 0 {
		t.Fatalf("rapid burst hit %d licence 429s", burstLic429)
	}

	// 3. Three normal skips spaced ~4s apart.
	for i := 0; i < 3; i++ {
		prevAt := p.at
		p.Next()
		want := (prevAt + 1) % len(p.order)
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			step(500 * time.Millisecond)
			if p.at == want && !p.Loading() && p.Position() >= 1*time.Second {
				break
			}
			if p.Err() == "Spotify 暂时限流，稍后重试" {
				t.Fatalf("hit rate limit UI during normal skip %d: %s", i+1, p.Err())
			}
		}
		t.Logf("normal skip %d: at=%d pos=%v playing=%v err=%q", i+1, p.at, p.Position().Round(time.Millisecond), p.Playing(), p.Err())
		if p.at != want || p.Position() < time.Second {
			t.Fatalf("normal skip %d failed to advance and play: at=%d pos=%v err=%q", i+1, p.at, p.Position(), p.Err())
		}
	}

	finalStats := stats.snapshot()
	t.Logf("FINAL STATS: licencePosts=%d licStatus=%v clienttokenPOSTs=%d apiTokenGETs=%d mediaGETs=%d trackPlaybackStatePUTs=%v",
		finalStats.licPosts, finalStats.licStat, finalStats.ctPosts, finalStats.tokGets, finalStats.mediaGET, finalStats.stPut)
	if finalStats.licStat[429] != 0 {
		t.Fatalf("got %d licence 429s overall", finalStats.licStat[429])
	}
	if finalStats.stPut[400] != 0 {
		t.Fatalf("got %d HTTP 400 on track-playback state reporting: %v", finalStats.stPut[400], finalStats.stPut)
	}
	if finalStats.ctPosts > 2 {
		t.Fatalf("clienttoken requested %d times in one short session (device churn regression)", finalStats.ctPosts)
	}
	if pErr := p.Err(); pErr != "" {
		t.Fatalf("player ended with error: %s", pErr)
	}
}
