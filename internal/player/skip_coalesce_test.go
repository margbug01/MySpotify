package player

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/spotify"
)

// Five rapid Next presses while a track is resolving coalesce into resolving
// and opening only the final track; older settle timers and late answers are no-ops.
func TestRapidNextCoalescesToFinalTrack(t *testing.T) {
	oldResolve, oldAfter := resolve, afterFunc
	var mu sync.Mutex
	var resolvedURIs []string
	gate1 := make(chan struct{})
	gate2 := make(chan struct{})
	done1 := make(chan struct{})
	var close1, close2 sync.Once
	resolve = func(uri string) (*spotify.Media, error) {
		mu.Lock()
		resolvedURIs = append(resolvedURIs, uri)
		mu.Unlock()
		if uri == "spotify:track:1" {
			defer close(done1)
			<-gate1
		}
		if uri == "spotify:track:2" {
			<-gate2
		}
		return &spotify.Media{Manifest: "#EXTM3U\nhttps://cdn.test/" + uri + ".mp4\n", Duration: time.Minute}, nil
	}
	var settles []func()
	afterFunc = func(d time.Duration, fn func()) {
		if d == skipSettleDelay {
			settles = append(settles, fn)
			return
		}
		oldAfter(d, fn)
	}
	t.Cleanup(func() {
		close1.Do(func() { close(gate1) })
		close2.Do(func() { close(gate2) })
		resolve, afterFunc = oldResolve, oldAfter
		mygo.NowPlaying.Clear()
	})

	ch := make(chan func(), 64)
	p := New(func(fn func()) { ch <- fn })
	p.Web = &Web{addr: "127.0.0.1:1", cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	defer p.CloseWeb()

	// Track 1's resolve is in flight (still loading) when Next is pressed five times.
	p.PlayQueue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5"}, {ID: "6"}, {ID: "7"}}, 0)
	if !p.Loading() {
		t.Fatal("expected initial track loading")
	}
	for i := 0; i < 5; i++ {
		p.Next()
	}
	if p.Current().ID != "6" || p.at != 5 || !p.Loading() {
		t.Fatalf("after 5 Next: current %s at %d loading %v, want track 6 loading", p.Current().ID, p.at, p.Loading())
	}
	if len(settles) != 5 {
		t.Fatalf("scheduled %d settle timers, want 5", len(settles))
	}
	// Run every settle callback (stale ones first, newest last), then their posts.
	for _, fn := range settles {
		fn()
	}
	for len(ch) > 0 {
		next(t, ch)
	}
	until(t, ch, func() bool { return p.out != nil })

	mu.Lock()
	uris := append([]string(nil), resolvedURIs...)
	mu.Unlock()
	// Tracks 2–5 never called ResolveMedia, and track 6 resolved exactly once.
	// (Track 1's lookup may have been abandoned before its goroutine even called
	// resolve, or started once before the burst cancelled it.)
	six, one := 0, 0
	for _, u := range uris {
		switch u {
		case "spotify:track:1":
			one++
		case "spotify:track:6":
			six++
		default:
			t.Fatalf("unexpected ResolveMedia for skipped track: %v", uris)
		}
	}
	if six != 1 || one > 1 {
		t.Fatalf("ResolveMedia asked for %v; want track 6 once and at most track 1 once", uris)
	}
	if p.Current().ID != "6" {
		t.Fatalf("current track %s, want 6", p.Current().ID)
	}
	opened := 0
	p.Web.mu.Lock()
	for _, o := range p.Web.outs {
		opened++
		if !strings.Contains(strings.Join(o.sources, "\n"), "spotify:track:6.mp4") {
			t.Errorf("opened sources for wrong track: %v", o.sources)
		}
	}
	p.Web.mu.Unlock()
	if opened != 1 {
		t.Fatalf("opened %d tracks in Web, want only 1 (the final track)", opened)
	}

	// Stale settle timers and late resolves after settle must be no-ops.
	for _, fn := range settles {
		fn()
	}
	for len(ch) > 0 {
		next(t, ch)
	}
	close1.Do(func() { close(gate1) })
	close2.Do(func() { close(gate2) })
	<-done1 // track 1's abandoned lookup has returned and been dropped
	for len(ch) > 0 {
		next(t, ch)
	}
	if p.Current().ID != "6" || len(p.Web.outs) != 1 {
		t.Fatalf("stale callbacks changed playback: track %s, %d outs", p.Current().ID, len(p.Web.outs))
	}
}

// A superseded load abandons a blocking resolve through ctx even while
// resolve ignores cancellation, and resolveContext is honoured when set.
func TestSupersededResolveCancellation(t *testing.T) {
	oldResolve := resolve
	blocking := make(chan struct{})
	resolve = func(string) (*spotify.Media, error) {
		<-blocking
		return &spotify.Media{Manifest: "#EXTM3U\n"}, nil
	}
	defer func() {
		close(blocking)
		resolve = oldResolve
	}()

	p := &Player{}
	ctx, cancel := context.WithCancel(context.Background())
	res, errCh := make(chan *spotify.Media, 1), make(chan error, 1)
	go func() {
		m, err := p.resolveTrack(ctx, "spotify:track:slow")
		if m != nil {
			res <- m
			return
		}
		errCh <- err
	}()
	cancel()
	select {
	case err := <-errCh:
		if err != context.Canceled {
			t.Fatalf("cancelled resolve returned %v, want context.Canceled", err)
		}
	case m := <-res:
		t.Fatalf("cancelled resolve returned media %+v", m)
	case <-time.After(time.Second):
		t.Fatal("resolveTrack did not abandon resolve on ctx cancellation")
	}

	oldCtxResolve := resolveContext
	defer func() { resolveContext = oldCtxResolve }()
	called := false
	resolveContext = func(c context.Context, uri string) (*spotify.Media, error) {
		called = true
		if uri != "spotify:track:fast" {
			t.Errorf("resolveContext uri %q", uri)
		}
		return &spotify.Media{Bitrate: 128000}, nil
	}
	m, err := p.resolveTrack(context.Background(), "spotify:track:fast")
	if err != nil || !called || m.Bitrate != 128000 {
		t.Fatalf("resolveContext hook: called %v m %+v err %v", called, m, err)
	}
}
