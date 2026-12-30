package player

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/spotify"
)

// licensed sets up a player that plays in a Web with no page, the licence
// service the handler, as the web player signed in as "old": the track at
// the head of the queue loaded, as track 1. It returns what the player
// posts, the player and the waits it asked for, whose functions the test
// runs.
func licensed(t *testing.T, licence http.HandlerFunc) (chan func(), *Player, *[]func()) {
	t.Helper()
	srv := httptest.NewServer(licence)
	host, res := licenseHost, resolve
	licenseHost = srv.URL
	resolve = func(string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\nhttps://cdn.test/a.mp4\n", Duration: time.Minute}, nil
	}
	spotify.SetIdentity(spotify.Identity{Token: "old", Expires: time.Now().Add(time.Hour)})
	var waits []func()
	after := afterFunc
	afterFunc = func(d time.Duration, fn func()) { waits = append(waits, fn) }
	sleep := licenseRetrySleep
	licenseRetrySleep = func(context.Context, time.Duration) bool { return true }
	t.Cleanup(func() {
		srv.Close()
		licenseHost, resolve, afterFunc = host, res, after
		licenseRetrySleep = sleep
		spotify.SetIdentity(spotify.Identity{})
		spotify.Renew = nil
		mygo.NowPlaying.Clear()
	})

	ch := make(chan func(), 16)
	p := New(func(fn func()) { ch <- fn })
	p.Web = &Web{addr: "127.0.0.1:1", cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.PlayQueue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}}, 0)
	next(t, ch)
	if p.out == nil {
		t.Fatal("did not load")
	}
	return ch, p, &waits
}

// page asks the server what the page in the web view would, and returns
// the status it answers.
func page(p *Player, method, path, body string) int {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "http://"+p.Web.addr+path, strings.NewReader(body))
	p.Web.ServeHTTP(rec, req)
	return rec.Code
}

// fails asks for the licence of track gen as the page would, which the page
// then reports it could not play.
func fails(t *testing.T, ch chan func(), p *Player, gen string) {
	t.Helper()
	page(p, http.MethodPost, "/license?gen="+gen, "challenge")
	page(p, http.MethodPost, "/event", `{"gen":`+gen+`,"type":"error","msg":"keySystemError keySystemLicenseRequestFailed"}`)
	next(t, ch)
}

// A licence turned away for asking too often waits as long as Spotify asks,
// saying so, then loads the track again; it doesn't give up on it.
func TestThrottledLicenceWaits(t *testing.T) {
	var asked int
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	fails(t, ch, p, "1")
	// The page reports it twice, as the licence and the media element both
	// fail: the second didn't pass for the track ending, on to the next.
	page(p, http.MethodPost, "/event", `{"gen":1,"type":"error","msg":"media 3"}`)
	for len(ch) > 0 {
		next(t, ch)
	}
	if p.Err() != "Spotify 暂时限流，稍后重试" || !p.Playing() || p.Current().ID != "1" {
		t.Fatalf("throttled: err %q, playing %v, track %s", p.Err(), p.Playing(), p.Current().ID)
	}
	if len(*waits) != 1 || asked != 1 {
		t.Fatalf("%d waits, licence asked %d times", len(*waits), asked)
	}
	(*waits)[0]()
	next(t, ch)
	if !p.Loading() || p.Current().ID != "1" || p.Err() != "" {
		t.Fatalf("after the wait: loading %v, track %s, err %q", p.Loading(), p.Current().ID, p.Err())
	}
	next(t, ch)
	if p.out == nil {
		t.Fatal("did not load again")
	}
}

// Turned away for asking too often where the audio is, the track waits too,
// rather than the queue skipping on through tracks that would be as well.
func TestThrottledMediaWaits(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {})
	resolve = func(string) (*spotify.Media, error) { return nil, &spotify.Throttled{Wait: 3 * time.Second} }
	p.Next()
	next(t, ch)
	if p.Current().ID != "2" || p.Err() != "Spotify 暂时限流，稍后重试" || len(*waits) != 1 {
		t.Fatalf("track %s, err %q, %d waits", p.Current().ID, p.Err(), len(*waits))
	}
}

// Paused while it waits, the track doesn't load once the wait is over.
func TestThrottledPausedStays(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	fails(t, ch, p, "1")
	p.TogglePlay()
	(*waits)[0]()
	next(t, ch)
	if p.Loading() || p.Playing() {
		t.Fatalf("loading %v, playing %v after the wait, paused", p.Loading(), p.Playing())
	}
}

// A track picked while Spotify's wait runs waits with it, then loads. It
// used to load at once, a licence asked and turned away each time, three in
// six seconds on 2026-11-26, the wait begun anew.
func TestThrottledPickWaits(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	fails(t, ch, p, "1")
	p.Next()
	if p.Loading() || p.out != nil || p.Current().ID != "2" || p.Err() != "Spotify 暂时限流，稍后重试" {
		t.Fatalf("picked while throttled: loading %v, track %s, err %q", p.Loading(), p.Current().ID, p.Err())
	}
	(*waits)[0]()
	next(t, ch) // the wait is over
	next(t, ch) // its audio is resolved
	if p.out == nil || p.Current().ID != "2" {
		t.Fatalf("after the wait: track %s, loaded %v", p.Current().ID, p.out != nil)
	}
}

// A track played to its end under Spotify Connect starts the waits over:
// the next 429 waits 30 seconds. They used to stay at 8 minutes all evening
// after a few 429s in the afternoon (2026-11-26).
func TestThrottlesResetUnderConnect(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("gen") != "2" {
			w.WriteHeader(http.StatusTooManyRequests)
		}
	})
	var asked []time.Duration
	pick := afterFunc
	afterFunc = func(d time.Duration, fn func()) { asked = append(asked, d); pick(d, fn) }
	fails(t, ch, p, "1")
	(*waits)[0]()
	next(t, ch)
	next(t, ch) // loaded again, as track 2, whose licence comes
	p.Control = func(action string, value any) bool { return action == "advance" }
	page(p, http.MethodPost, "/event", `{"gen":2,"type":"ended","t":60,"seq":1,"msg":"media ended"}`)
	next(t, ch)
	p.Control = nil
	p.Next()
	next(t, ch)
	fails(t, ch, p, "3")
	if len(asked) != 2 || asked[1] != 30*time.Second {
		t.Fatalf("waits %v, want the second 30s", asked)
	}
}

// The same song next, as a queue of one repeating, plays again where it is.
// Loaded anew it cost a licence each time, nine for one song on 2026-11-26,
// of the forty or so Spotify gives a device in a few hours.
func TestSameSongRepeatsInPlace(t *testing.T) {
	ch, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	p.PlayQueue([]spotify.Track{{ID: "1"}}, 0)
	next(t, ch)
	p.repeat = RepeatAll
	out, gen := p.out, p.gen
	page(p, http.MethodPost, "/event", `{"gen":`+strconv.Itoa(gen)+`,"type":"ended","t":60,"seq":1,"msg":"media ended"}`)
	next(t, ch)
	if p.gen != gen || p.out != out || !out.Playing() || p.Position() != 0 {
		t.Fatalf("repeating one song: gen %d→%d, same output %v, playing %v at %v", gen, p.gen, p.out == out, out.Playing(), p.Position())
	}
}

// Spotify's servers failing, the track waits where it is, longer each time,
// and plays once they work again. Each 500 for a licence passed for the
// network's: the queue skipped on after three, through one song after another
// that could not play either (2026-12-24).
func TestSpotifyDownStaysAtTheTrack(t *testing.T) {
	down := true
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		if down {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	var asked []time.Duration
	pick := afterFunc
	afterFunc = func(d time.Duration, fn func()) { asked = append(asked, d); pick(d, fn) }
	for i := range 6 {
		fails(t, ch, p, strconv.Itoa(p.gen))
		if p.Current().ID != "1" || !p.Playing() || p.Err() != "Spotify 服务异常，稍后自动重试" || len(*waits) != i+1 {
			t.Fatalf("failure %d: track %s, playing %v, err %q, %d waits", i+1, p.Current().ID, p.Playing(), p.Err(), len(*waits))
		}
		(*waits)[i]()
		next(t, ch) // the wait is over
		next(t, ch) // its audio is resolved
	}
	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, time.Minute, time.Minute}
	if !slices.Equal(asked, want) {
		t.Fatalf("waits %v, want %v", asked, want)
	}
	down = false
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(p.gen), "challenge"); code != http.StatusOK || p.out == nil || p.Err() != "" {
		t.Fatalf("working again: licence %d, loaded %v, err %q", code, p.out != nil, p.Err())
	}
}

// Spotify's servers failing where the audio is, or as the identity is renewed
// for a licence, the track waits too, rather than being passed over or
// stopped at.
func TestSpotifyDownElsewhereWaits(t *testing.T) {
	failure := fmt.Errorf("renew: %w", &spotify.ServerError{})
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	spotify.Renew = func() (spotify.Identity, error) { return spotify.Identity{}, failure }
	fails(t, ch, p, "1")
	if p.Current().ID != "1" || !p.Playing() || p.Err() != "Spotify 服务异常，稍后自动重试" || len(*waits) != 1 {
		t.Fatalf("renewing: track %s, playing %v, err %q, %d waits", p.Current().ID, p.Playing(), p.Err(), len(*waits))
	}
	resolve = func(string) (*spotify.Media, error) { return nil, failure }
	p.Next()
	next(t, ch)
	if p.Current().ID != "2" || !p.Playing() || p.Err() != "Spotify 服务异常，稍后自动重试" || len(*waits) != 2 {
		t.Fatalf("resolving: track %s, playing %v, err %q, %d waits", p.Current().ID, p.Playing(), p.Err(), len(*waits))
	}
}

// A licence request the network cut is the network's, not Spotify's servers
// failing, which the app's own 502 for it looked like.
func TestLicenceCutIsTheNetworks(t *testing.T) {
	ch, p, _ := licensed(t, func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) })
	fails(t, ch, p, "1")
	next(t, ch) // the network is up
	if p.Current().ID != "1" || p.Err() != "网络不稳定，正在重试" {
		t.Fatalf("track %s, err %q", p.Current().ID, p.Err())
	}
}

// A licence refused stops at the track: the rest of the queue would be
// refused too.
func TestRefusedLicenceStops(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	fails(t, ch, p, "1")
	next(t, ch) // the network is up
	if p.Playing() || p.Current().ID != "1" || p.Err() != "这首歌暂时无法播放" || len(*waits) != 0 {
		t.Fatalf("refused: playing %v, track %s, err %q, %d waits", p.Playing(), p.Current().ID, p.Err(), len(*waits))
	}
}

// A licence refused for the highest bitrate, as a free account's is, loads
// the track again at the lowest, where it was, rather than stopping at it; the
// lowest refused too, it stops (high quality, 2026-11-17).
func TestHighQualityRefusedFallsBack(t *testing.T) {
	ch, p, _ := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	spotify.SetHighQuality(true)
	t.Cleanup(func() { spotify.SetHighQuality(false) })
	bitrate := 256000
	resolve = func(string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\nhttps://cdn.test/a.mp4\n", Duration: time.Minute, Bitrate: bitrate}, nil
	}
	// Each run asks for a track no other has been refused for.
	p.PlayQueue([]spotify.Track{{ID: "hq" + rand.Text()}}, 0)
	next(t, ch)
	// The refusal starts the next lookup in a goroutine. Changing its
	// answer afterwards raced that lookup.
	bitrate = 128000
	fails(t, ch, p, strconv.Itoa(p.gen)) // refused at 256k
	if !p.Loading() || !p.Playing() {
		t.Fatalf("refused at 256k: loading %v, playing %v; want it loading again", p.Loading(), p.Playing())
	}
	next(t, ch)
	fails(t, ch, p, strconv.Itoa(p.gen)) // refused at 128k
	next(t, ch)                          // the network is up
	if p.Playing() || p.Err() != "这首歌暂时无法播放" {
		t.Fatalf("refused at 128k: playing %v, err %q; want it stopped", p.Playing(), p.Err())
	}
}

type faultRoundTrip func(*http.Request) (*http.Response, error)

func (f faultRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var hqTransport atomic.Pointer[faultRoundTrip]

func init() {
	base := spotify.Client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	spotify.Client.Transport = faultRoundTrip(func(req *http.Request) (*http.Response, error) {
		if fn := hqTransport.Load(); fn != nil {
			return (*fn)(req)
		}
		return base.RoundTrip(req)
	})
}

// highQualityPlayer sets up a player wired to real spotify.ResolveMedia where
// each track offers 128k and 256k, mediaAhead runs immediately, and licence
// answers /license requests.
func highQualityPlayer(t *testing.T, licence http.HandlerFunc) (chan func(), *Player) {
	t.Helper()
	srv := httptest.NewServer(licence)
	oldHost, oldResolve, oldDelay := licenseHost, resolve, aheadDelay
	licenseHost = srv.URL
	resolve = spotify.ResolveMedia
	aheadDelay = 0
	rt := faultRoundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.HasPrefix(req.URL.String(), srv.URL) {
			return http.DefaultTransport.RoundTrip(req)
		}
		switch {
		case strings.HasPrefix(req.URL.Path, "/track-playback/v1/media/"):
			uri := strings.TrimPrefix(req.URL.Path, "/track-playback/v1/media/")
			body := fmt.Sprintf(`{"media":{%q:{"item":{"track_type":"AUDIO","metadata":{"duration":60000},"manifest":{"file_ids_mp4_cbcs":[{"file_id":"1111111111111111","bitrate":128000},{"file_id":"2222222222222222","bitrate":256000}],"file_ids_mp4":[{"file_id":"1111111111111111","bitrate":128000},{"file_id":"2222222222222222","bitrate":256000}]}}}}}`, uri)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		case strings.HasPrefix(req.URL.Path, "/sneaktables/v2/hls/1/"):
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("#EXTM3U\nhttps://cdn.test/a.mp4\n")), Header: http.Header{}}, nil
		default:
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
	})
	hqTransport.Store(&rt)
	spotify.SetIdentity(spotify.Identity{Token: "old", ClientToken: "ct", Expires: time.Now().Add(time.Hour)})
	spotify.SetHighQuality(true)
	t.Cleanup(func() {
		srv.Close()
		hqTransport.Store(nil)
		licenseHost, resolve, aheadDelay = oldHost, oldResolve, oldDelay
		spotify.SetHighQuality(false)
		spotify.SetIdentity(spotify.Identity{})
		mygo.NowPlaying.Clear()
	})
	ch := make(chan func(), 64)
	p := New(func(fn func()) { ch <- fn })
	p.Web = &Web{addr: "127.0.0.1:1", cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}, server: &http.Server{}}
	return ch, p
}

// waitUntil drains posted callbacks with next until done holds.
func waitUntil(t *testing.T, ch chan func(), what string, done func() bool) {
	t.Helper()
	for range 32 {
		if done() {
			return
		}
		next(t, ch)
	}
	t.Fatal("waited for", what)
}

// Once a 256k licence is refused and 128k plays, later tracks (even one
// already prefetched ahead) play directly at 128k instead of burning a 403
// licence on every song and exhausting Spotify's rate limit (2026-12-19).
func TestHighQualityRefusedStaysAtLowest(t *testing.T) {
	var asked, curBitrate atomic.Int32
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if curBitrate.Load() > 128000 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte("licence"))
	})

	p.PlayQueue([]spotify.Track{{ID: "1", Episode: true}, {ID: "2", Episode: true}, {ID: "3", Episode: true}}, 0)
	waitUntil(t, ch, "track 1 loaded and track 2 resolved ahead at 256k", func() bool {
		return p.out != nil && p.aheadMedia("2") != nil
	})
	if p.Bitrate() != 256000 || p.aheadMedia("2").Bitrate != 256000 {
		t.Fatalf("initial bitrates: current=%d upNext=%d, want 256000", p.Bitrate(), p.aheadMedia("2").Bitrate)
	}

	// Track 1 is refused at 256k, reloads at 128k, and gets its licence.
	curBitrate.Store(int32(p.Bitrate()))
	gen1 := strconv.Itoa(p.gen)
	page(p, http.MethodPost, "/license?gen="+gen1, "challenge")
	page(p, http.MethodPost, "/event", `{"gen":`+gen1+`,"type":"error","msg":"keySystemError keySystemLicenseRequestFailed"}`)
	waitUntil(t, ch, "track 1 reloaded at 128k and track 2 resolved ahead", func() bool {
		return p.out != nil && p.Bitrate() == 128000 && p.aheadMedia("2") != nil
	})
	curBitrate.Store(int32(p.Bitrate()))
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(p.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("track 1 at 128k: licence HTTP %d, want 200", code)
	}

	// Track 2 must load directly at 128k without a 256k 403 licence request.
	p.Next()
	waitUntil(t, ch, "track 2 loaded and track 3 resolved ahead", func() bool {
		return p.out != nil && p.Current().ID == "2" && p.aheadMedia("3") != nil
	})
	if p.Bitrate() != 128000 || p.aheadMedia("3").Bitrate != 128000 {
		t.Fatalf("track 2 bitrate = %d, upNext = %d; want 128000", p.Bitrate(), p.aheadMedia("3").Bitrate)
	}
	curBitrate.Store(int32(p.Bitrate()))
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(p.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("track 2 licence HTTP %d, want 200", code)
	}
	if n := asked.Load(); n != 3 {
		t.Fatalf("licence asked %d times for 2 tracks, want 3 (1 probe + 2 grants)", n)
	}
}

// When a track is refused at both 256k and 128k (for example a region-blocked
// track on a Premium account), high quality stays enabled for later tracks.
func TestHighQualityRestoredWhenLowestAlsoRefused(t *testing.T) {
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	p.PlayQueue([]spotify.Track{{ID: "blocked", Episode: true}, {ID: "ok", Episode: true}}, 0)
	waitUntil(t, ch, "blocked track loaded at 256k", func() bool {
		return p.out != nil && p.Bitrate() == 256000 && p.aheadMedia("ok") != nil
	})
	fails(t, ch, p, strconv.Itoa(p.gen)) // refused at 256k
	waitUntil(t, ch, "blocked track reloaded at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000 && p.aheadMedia("ok") != nil
	})
	fails(t, ch, p, strconv.Itoa(p.gen)) // refused at 128k too
	waitUntil(t, ch, "stopped at blocked track", func() bool { return !p.Playing() && p.Err() == "这首歌暂时无法播放" })

	p.Next()
	waitUntil(t, ch, "next track loaded and ahead resolved", func() bool {
		return p.out != nil && p.Current().ID == "ok" && p.aheadMedia("blocked") != nil
	})
	if p.Bitrate() != 256000 {
		t.Fatalf("next track bitrate = %d, want 256000 after track-specific 403", p.Bitrate())
	}
}

// Once a 128k licence succeeds after a 256k refusal, a later 403 on that same
// track does not re-enable 256k; signing into a different account does.
func TestHighQualityDowngradeConfirmedAndResetOnSignIn(t *testing.T) {
	var refuseAll, curBitrate atomic.Int32
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		if refuseAll.Load() != 0 || curBitrate.Load() > 128000 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte("licence"))
	})

	p.PlayQueue([]spotify.Track{{ID: "1", Episode: true}, {ID: "2", Episode: true}}, 0)
	waitUntil(t, ch, "track 1 loaded at 256k", func() bool {
		return p.out != nil && p.Bitrate() == 256000 && p.aheadMedia("2") != nil
	})
	curBitrate.Store(int32(p.Bitrate()))
	fails(t, ch, p, strconv.Itoa(p.gen)) // refused at 256k -> downgrades session
	waitUntil(t, ch, "track 1 reloaded at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000 && p.aheadMedia("2") != nil
	})
	curBitrate.Store(int32(p.Bitrate()))
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(p.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("track 1 at 128k: licence HTTP %d, want 200", code)
	}

	// A later 403 on track 1 after downgrade was confirmed must not undo it.
	refuseAll.Store(1)
	p.Jump(0)
	waitUntil(t, ch, "track 1 reloaded at 128k again", func() bool {
		return p.out != nil && p.Current().ID == "1" && p.Bitrate() == 128000
	})
	fails(t, ch, p, strconv.Itoa(p.gen))
	waitUntil(t, ch, "stopped at track 1", func() bool { return !p.Playing() && p.Err() == "这首歌暂时无法播放" })

	refuseAll.Store(0)
	p.Next()
	waitUntil(t, ch, "track 2 loaded at 128k", func() bool {
		return p.out != nil && p.Current().ID == "2" && p.aheadMedia("1") != nil
	})
	if p.Bitrate() != 128000 {
		t.Fatalf("track 2 bitrate = %d, want 128000 after confirmed downgrade", p.Bitrate())
	}

	// Signing into a new account resets the per-session downgrade and
	// invalidates the 128k track already resolved ahead.
	spotify.SetIdentity(spotify.Identity{Token: "premium", ClientToken: "ct", Expires: time.Now().Add(time.Hour)})
	p.Next()
	waitUntil(t, ch, "track 1 loaded at 256k after sign in", func() bool {
		return p.out != nil && p.Current().ID == "1" && p.Bitrate() == 256000
	})
}

// Signing out or toggling the high-quality setting resets a confirmed session
// downgrade and invalidates 128k media already resolved ahead.
func TestHighQualityResetOnSignOutAndToggle(t *testing.T) {
	var curBitrate atomic.Int32
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		if curBitrate.Load() > 128000 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte("licence"))
	})

	p.PlayQueue([]spotify.Track{{ID: "1", Episode: true}, {ID: "2", Episode: true}}, 0)
	waitUntil(t, ch, "track 1 loaded at 256k", func() bool {
		return p.out != nil && p.Bitrate() == 256000 && p.aheadMedia("2") != nil
	})
	curBitrate.Store(int32(p.Bitrate()))
	fails(t, ch, p, strconv.Itoa(p.gen))
	waitUntil(t, ch, "track 1 reloaded at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000 && p.aheadMedia("2") != nil
	})
	curBitrate.Store(int32(p.Bitrate()))
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(p.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("track 1 at 128k: licence HTTP %d, want 200", code)
	}

	// Sign out resets the downgrade; after signing in again, track 2 loads at 256k.
	spotify.SignOut()
	spotify.SetIdentity(spotify.Identity{Token: "new-user", ClientToken: "ct", Expires: time.Now().Add(time.Hour)})
	p.Next()
	waitUntil(t, ch, "track 2 loaded at 256k after sign out", func() bool {
		return p.out != nil && p.Current().ID == "2" && p.Bitrate() == 256000 && p.aheadMedia("1") != nil
	})

	// Downgrade and confirm again, then toggle the setting off and back on.
	curBitrate.Store(int32(p.Bitrate()))
	fails(t, ch, p, strconv.Itoa(p.gen))
	waitUntil(t, ch, "track 2 reloaded at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000 && p.aheadMedia("1") != nil
	})
	curBitrate.Store(int32(p.Bitrate()))
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(p.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("track 2 at 128k: licence HTTP %d, want 200", code)
	}

	spotify.SetHighQuality(false)
	spotify.SetHighQuality(true)
	p.Next()
	waitUntil(t, ch, "track 1 loaded at 256k after toggling setting", func() bool {
		return p.out != nil && p.Current().ID == "1" && p.Bitrate() == 256000
	})
}

// A transient 5xx from Spotify while probing 128k waits and retries the same
// track without losing probe state, so a subsequent 403 still restores 256k.
func TestHighQualityProbeSurvivesServerError(t *testing.T) {
	var mode atomic.Int32 // 0=403 on 256k, 1=500, 2=403 all
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	})
	var waits []func()
	oldAfter := afterFunc
	afterFunc = func(d time.Duration, fn func()) { waits = append(waits, fn) }
	t.Cleanup(func() { afterFunc = oldAfter })

	p.PlayQueue([]spotify.Track{{ID: "blocked", Episode: true}, {ID: "ok", Episode: true}}, 0)
	waitUntil(t, ch, "blocked track loaded at 256k", func() bool {
		return p.out != nil && p.Bitrate() == 256000 && p.aheadMedia("ok") != nil
	})
	fails(t, ch, p, strconv.Itoa(p.gen)) // 256k 403 -> enters 128k probe
	waitUntil(t, ch, "blocked track reloaded at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000
	})

	// Upstream 500 during the 128k probe triggers outage wait, keeping probe state.
	mode.Store(1)
	gen2 := strconv.Itoa(p.gen)
	page(p, http.MethodPost, "/license?gen="+gen2, "challenge")
	page(p, http.MethodPost, "/event", `{"gen":`+gen2+`,"type":"error","msg":"keySystemError keySystemLicenseRequestFailed"}`)
	waitUntil(t, ch, "outage wait after 500", func() bool {
		return p.Err() == "Spotify 服务异常，稍后自动重试" && len(waits) == 1
	})

	// After outage wait, retry at 128k gets 403 -> restores 256k for later tracks.
	mode.Store(2)
	waits[0]()
	waitUntil(t, ch, "blocked track retried at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000
	})
	fails(t, ch, p, strconv.Itoa(p.gen))
	waitUntil(t, ch, "stopped at blocked track", func() bool { return !p.Playing() && p.Err() == "这首歌暂时无法播放" })

	p.Next()
	waitUntil(t, ch, "ok track loaded at 256k after 500 then 403", func() bool {
		return p.out != nil && p.Current().ID == "ok" && p.Bitrate() == 256000
	})
}

// Skipping to another track before a 128k probe finishes cancels the probe and
// invalidates 128k ahead media, so a Premium user skipping a blocked track is
// not stuck at 128k.
func TestHighQualityProbeCancelledOnSkip(t *testing.T) {
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	p.PlayQueue([]spotify.Track{{ID: "blocked", Episode: true}, {ID: "ok", Episode: true}}, 0)
	waitUntil(t, ch, "blocked track loaded at 256k", func() bool {
		return p.out != nil && p.Bitrate() == 256000 && p.aheadMedia("ok") != nil
	})
	fails(t, ch, p, strconv.Itoa(p.gen)) // 256k 403 -> probing 128k
	waitUntil(t, ch, "blocked track reloaded at 128k and ok resolved ahead", func() bool {
		return p.out != nil && p.Bitrate() == 128000 && p.aheadMedia("ok") != nil
	})

	// Skip before the 128k licence answers: track 2 must load at 256k.
	p.Next()
	waitUntil(t, ch, "ok track loaded at 256k after skipping during probe", func() bool {
		return p.out != nil && p.Current().ID == "ok" && p.Bitrate() == 256000
	})
}

// A 200 licence for an earlier 256k output or a music video does not lock a
// 128k probe in flight, so a double-403 on the probing track still restores 256k.
func TestHighQualityConfirmIgnoresUnrelatedLicence(t *testing.T) {
	var grant atomic.Bool
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		if grant.Load() {
			w.Write([]byte("licence"))
			return
		}
		w.WriteHeader(http.StatusForbidden)
	})
	oldOrigin := licenseOrigin
	licenseOrigin = licenseHost
	t.Cleanup(func() { licenseOrigin = oldOrigin })

	p.PlayQueue([]spotify.Track{{ID: "blocked", Episode: true}, {ID: "ok", Episode: true}}, 0)
	waitUntil(t, ch, "blocked track loaded at 256k", func() bool {
		return p.out != nil && p.Bitrate() == 256000 && p.aheadMedia("ok") != nil
	})
	fails(t, ch, p, strconv.Itoa(p.gen)) // 256k 403 -> probing 128k
	waitUntil(t, ch, "blocked track reloaded at 128k", func() bool {
		return p.out != nil && p.Bitrate() == 128000
	})

	// Simulate an unrelated 256k output and a music video output both receiving 200.
	otherAudio := p.Web.Open(&spotify.Media{URI: "spotify:episode:other", Manifest: "#EXTM3U\n", Duration: time.Minute, Bitrate: 256000}).(*webOut)
	videoOut := p.Web.OpenVideo(&spotify.Video{Master: "#EXTM3U\n", Duration: time.Minute, License: "/video/license"}).(*webOut)
	grant.Store(true)
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(otherAudio.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("other 256k audio licence HTTP %d, want 200", code)
	}
	if code := page(p, http.MethodPost, "/license?gen="+strconv.Itoa(videoOut.gen), "challenge"); code != http.StatusOK {
		t.Fatalf("video licence HTTP %d, want 200", code)
	}

	// Now the probing track's 128k licence is refused: 256k must still be restored.
	grant.Store(false)
	fails(t, ch, p, strconv.Itoa(p.gen))
	waitUntil(t, ch, "stopped at blocked track", func() bool { return !p.Playing() && p.Err() == "这首歌暂时无法播放" })

	p.Next()
	waitUntil(t, ch, "ok track loaded at 256k", func() bool {
		return p.out != nil && p.Current().ID == "ok" && p.Bitrate() == 256000
	})
}

// When the high-quality epoch changes while mediaAhead is resolving the next
// track, the stale media is neither stored nor prefetched from the CDN.
func TestHighQualityStaleAheadDoesNotPrefetch(t *testing.T) {
	ch, p := highQualityPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("licence"))
	})
	aheadStarted := make(chan struct{})
	aheadRelease := make(chan struct{})
	aheadReturned := make(chan struct{})
	var track2Calls atomic.Int32
	var cdnHits atomic.Int32
	oldCDN := cdnDo
	cdnDo = func(req *http.Request) (*http.Response, error) {
		cdnHits.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	}
	t.Cleanup(func() { cdnDo = oldCDN })

	manifest := "#EXTM3U\n#EXT-X-MAP:URI=\"https://cdn.test/seg.mp4\",BYTERANGE=\"100@0\"\n#EXT-X-BYTERANGE:100@100\nhttps://cdn.test/seg.mp4\n#EXT-X-ENDLIST\n"
	resolve = func(uri string) (*spotify.Media, error) {
		if uri == "spotify:episode:2" {
			if track2Calls.Add(1) == 1 {
				close(aheadStarted)
				<-aheadRelease
				defer close(aheadReturned)
				return &spotify.Media{URI: uri, Manifest: manifest, Duration: time.Minute, Bitrate: 256000}, nil
			}
			return &spotify.Media{URI: uri, Manifest: "#EXTM3U\n", Duration: time.Minute, Bitrate: 128000}, nil
		}
		return &spotify.Media{URI: uri, Manifest: "#EXTM3U\n", Duration: time.Minute, Bitrate: 256000}, nil
	}

	p.PlayQueue([]spotify.Track{{ID: "1", Episode: true}, {ID: "2", Episode: true}}, 0)
	waitUntil(t, ch, "track 1 loaded", func() bool { return p.out != nil })
	<-aheadStarted
	// Change high-quality epoch while track 2 is mid-resolve.
	spotify.Downgrade("spotify:episode:1", 256000)
	close(aheadRelease)
	<-aheadReturned
	// Switching to track 2 must resolve fresh at 128k instead of using the stale 256k result.
	p.Next()
	waitUntil(t, ch, "track 2 loaded at 128k", func() bool {
		return p.out != nil && p.Current().ID == "2" && p.Bitrate() == 128000
	})
	if n := track2Calls.Load(); n != 2 {
		t.Fatalf("track 2 resolved %d times, want 2 (stale ahead discarded)", n)
	}
	if n := cdnHits.Load(); n != 0 {
		t.Fatalf("stale ahead media prefetched %d CDN requests, want 0", n)
	}
}

// A track the page gave up on, its licence granted, goes on to the next.
func TestFailedTrackSkips(t *testing.T) {
	ch, p, _ := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("licence"))
	})
	fails(t, ch, p, "1")
	next(t, ch) // the network is up
	if !p.Loading() || p.Current().ID != "2" {
		t.Fatalf("loading %v, track %s; want track 2 loading", p.Loading(), p.Current().ID)
	}
}

// A track that can't load as its identity could not be renewed in time,
// Spotify answering, is tried again, and passed over only after a few
// tries: a link dropping connections had three tracks skipped that way,
// each renewal timing out, and playback stopped (2026-10-27).
func TestRenewalTimeoutTriesAgain(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {})
	resolve = func(string) (*spotify.Media, error) { return nil, context.DeadlineExceeded }
	p.Next()
	next(t, ch) // fails to load
	next(t, ch) // the network is up
	for i := range flakyTries {
		if p.Current().ID != "2" || !p.Playing() || p.Err() != "网络不稳定，正在重试" || len(*waits) != i+1 {
			t.Fatalf("try %d: track %s, playing %v, err %q, %d waits", i, p.Current().ID, p.Playing(), p.Err(), len(*waits))
		}
		(*waits)[i]()
		next(t, ch) // loads again
		next(t, ch) // fails
		next(t, ch) // the network is up
	}
	if p.Current().ID != "3" {
		t.Fatalf("after %d tries: track %s; want it passed over", flakyTries, p.Current().ID)
	}
}

// A track the network cut off as it played, Spotify answering again by the
// time the page gave up, plays on where it was rather than the queue
// skipping to the next.
func TestNetworkCutPlaysOnWhereItWas(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("licence"))
	})
	page(p, http.MethodPost, "/event", `{"gen":1,"type":"playing","t":42}`)
	page(p, http.MethodPost, "/event", `{"gen":1,"type":"error","msg":"networkError fragLoadError http=502"}`)
	next(t, ch)
	next(t, ch) // the network is up
	if p.Current().ID != "1" || !p.Playing() || len(*waits) != 1 {
		t.Fatalf("track %s, playing %v, %d waits; want track 1 waiting", p.Current().ID, p.Playing(), len(*waits))
	}
	(*waits)[0]()
	next(t, ch)
	if !p.Loading() || p.Current().ID != "1" || p.Position() < 42*time.Second {
		t.Fatalf("again: loading %v, track %s, at %v", p.Loading(), p.Current().ID, p.Position())
	}
}

// A licence whose identity the network kept from being renewed tries the
// track again, rather than stopping at it as at a licence refused.
func TestLicenceRenewalTimeoutTriesAgain(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	spotify.Renew = func() (spotify.Identity, error) { return spotify.Identity{}, context.DeadlineExceeded }
	fails(t, ch, p, "1")
	next(t, ch) // the network is up
	if !p.Playing() || p.Current().ID != "1" || p.Err() != "网络不稳定，正在重试" || len(*waits) != 1 {
		t.Fatalf("playing %v, track %s, err %q, %d waits", p.Playing(), p.Current().ID, p.Err(), len(*waits))
	}
}

// A licence asked for with an identity run out is asked for again with a
// fresh one.
func TestLicenceRenewsIdentity(t *testing.T) {
	_, p, _ := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer new" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte("licence"))
	})
	renewed := 0
	spotify.Renew = func() (spotify.Identity, error) {
		renewed++
		return spotify.Identity{Token: "new", Expires: time.Now().Add(time.Hour)}, nil
	}
	if code := page(p, http.MethodPost, "/license?gen=1", "challenge"); code != http.StatusOK || renewed != 1 {
		t.Fatalf("answered %d, renewed %d times", code, renewed)
	}
}

// offlineFor has Spotify be unreachable until the test ends, or it calls the
// function returned.
func offlineFor(t *testing.T) (back func()) {
	online = func() bool { return false }
	back = func() { online = func() bool { return true } }
	t.Cleanup(back)
	return back
}

// A track that stopped as the network went down waits for it, where it was,
// and plays on from there once it is back: it went on to the next, which
// could not load either, and so through the queue to its end, stopped.
func TestOfflineWaitsWhereItWas(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("licence"))
	})
	back := offlineFor(t)
	page(p, http.MethodPost, "/event", `{"gen":1,"type":"playing","t":42}`)
	page(p, http.MethodPost, "/event", `{"gen":1,"type":"error","msg":"networkError fragLoadError http=502"}`)
	next(t, ch)
	next(t, ch)
	if p.Current().ID != "1" || !p.Playing() || p.Err() != "网络已断开，恢复后接着播放" || len(*waits) != 1 {
		t.Fatalf("offline: track %s, playing %v, err %q, %d waits", p.Current().ID, p.Playing(), p.Err(), len(*waits))
	}
	if pos := p.Position(); pos < 42*time.Second || pos > 43*time.Second {
		t.Fatalf("offline at %v; want where it was, 42s", pos)
	}
	back()
	(*waits)[0]()
	next(t, ch)
	if !p.Loading() || p.Current().ID != "1" || p.Err() != "" || p.Position() < 42*time.Second {
		t.Fatalf("back online: loading %v, track %s, err %q, at %v", p.Loading(), p.Current().ID, p.Err(), p.Position())
	}
}

// A track that can't load as the network is down waits for it too, longer
// each time it is still down, rather than the queue skipping on.
func TestOfflineLoadWaits(t *testing.T) {
	ch, p, waits := licensed(t, func(w http.ResponseWriter, r *http.Request) {})
	offlineFor(t)
	resolve = func(string) (*spotify.Media, error) { return nil, errors.New("dial tcp: no route to host") }
	p.Next()
	next(t, ch)
	next(t, ch)
	if p.Current().ID != "2" || p.Err() != "网络已断开，恢复后接着播放" || len(*waits) != 1 {
		t.Fatalf("track %s, err %q, %d waits", p.Current().ID, p.Err(), len(*waits))
	}
	(*waits)[0]()
	next(t, ch) // loads again
	next(t, ch) // fails
	next(t, ch) // still offline
	if p.Current().ID != "2" || len(*waits) != 2 || p.offline != 2 {
		t.Fatalf("still offline: track %s, %d waits, %d times", p.Current().ID, len(*waits), p.offline)
	}
	// Back, it waits the shortest again the next time.
	resolve = func(string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\n", Duration: time.Minute}, nil
	}
	(*waits)[1]()
	next(t, ch)
	next(t, ch)
	if p.out == nil || p.offline != 0 {
		t.Fatalf("back online: loaded %v, %d times offline", p.out != nil, p.offline)
	}
}
