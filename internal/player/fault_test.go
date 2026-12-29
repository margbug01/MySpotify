package player

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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
	t.Cleanup(func() {
		srv.Close()
		licenseHost, resolve, afterFunc = host, res, after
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

// A licence refused after a switch used to be requested again as the next listener.
func TestLicenceStopsOnAccountSwitch(t *testing.T) {
	var attempts atomic.Int32
	_, p, _ := licensed(t, func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		spotify.SetIdentity(spotify.Identity{Token: "other", Expires: time.Now().Add(time.Hour)})
		w.WriteHeader(http.StatusUnauthorized)
	})
	code := page(p, http.MethodPost, "/license?gen=1", "challenge")
	if code != http.StatusUnauthorized || attempts.Load() != 1 {
		t.Fatalf("licence answered %d after %d attempts", code, attempts.Load())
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
