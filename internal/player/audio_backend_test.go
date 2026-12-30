package player

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/spotify"
)

// audioBackendTestOut is a minimal native Output with no optional interfaces.
type audioBackendTestOut struct {
	mu      sync.Mutex
	dur     time.Duration
	pos     time.Duration
	playing bool
	vol     float64
	closed  bool
	onEnd   func()
}

func (o *audioBackendTestOut) Play() {
	o.mu.Lock()
	o.playing = true
	o.mu.Unlock()
}
func (o *audioBackendTestOut) Pause() {
	o.mu.Lock()
	o.playing = false
	o.mu.Unlock()
}
func (o *audioBackendTestOut) Playing() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.playing
}
func (o *audioBackendTestOut) Seek(t time.Duration) {
	o.mu.Lock()
	o.pos = t
	o.mu.Unlock()
}
func (o *audioBackendTestOut) Position() time.Duration {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.pos
}
func (o *audioBackendTestOut) Duration() time.Duration { return o.dur }
func (o *audioBackendTestOut) OnEnd(fn func()) func() {
	o.mu.Lock()
	o.onEnd = fn
	o.mu.Unlock()
	return func() {}
}
func (o *audioBackendTestOut) SetVolume(v float64) {
	o.mu.Lock()
	o.vol = v
	o.mu.Unlock()
}
func (o *audioBackendTestOut) Close() {
	o.mu.Lock()
	o.closed = true
	o.playing = false
	o.mu.Unlock()
}

type audioBackendFake struct {
	opens       int
	closed      int
	crossfade   float64
	lead        float64
	openedMedia []*spotify.Media
	lastOut     *audioBackendTestOut
}

func (b *audioBackendFake) Open(m *spotify.Media) Output {
	b.opens++
	b.openedMedia = append(b.openedMedia, m)
	b.lastOut = &audioBackendTestOut{dur: m.Duration}
	return b.lastOut
}
func (b *audioBackendFake) SetCrossfade(secs float64) { b.crossfade = secs }
func (b *audioBackendFake) SetLead(lead float64)      { b.lead = lead }
func (b *audioBackendFake) Close()                    { b.closed++ }

// A native AudioBackend from NewBackend plays without p.Web, drives native
// Now Playing, stays warm when idle, and is closed by CloseWeb and Release.
func TestNativeAudioBackendPlaybackAndIdle(t *testing.T) {
	defer func(was bool) { pageNowPlaying = was }(pageNowPlaying)
	pageNowPlaying = true
	oldVis := nativeNowPlayingVisible
	var visible []bool
	nativeNowPlayingVisible = func(v bool) { visible = append(visible, v) }
	defer func() {
		nativeNowPlayingVisible = oldVis
		mygo.NowPlaying.Clear()
	}()

	ch := make(chan func(), 32)
	p := New(func(fn func()) { ch <- fn })
	fake := &audioBackendFake{}
	factoryCalls := 0
	p.NewBackend = func() (AudioBackend, error) {
		factoryCalls++
		return fake, nil
	}
	oldResolve := resolve
	resolve = func(uri string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\nhttps://cdn.test/a.mp4\n", Duration: 3 * time.Minute}, nil
	}
	defer func() { resolve = oldResolve }()

	p.PlayQueue([]spotify.Track{{ID: "1", Name: "Native Song"}, {ID: "2", Name: "Second"}}, 0)
	until(t, ch, func() bool { return p.out != nil })

	if p.Web != nil {
		t.Fatal("native backend opened a Web")
	}
	if factoryCalls != 1 || p.Backend != fake || p.audioBackend() != AudioBackend(fake) || !p.isNativeAudio() {
		t.Fatalf("backend fields: factory %d, Backend %v, native %v", factoryCalls, p.Backend, p.isNativeAudio())
	}
	if fake.opens != 1 || !p.Playing() || !p.out.Playing() {
		t.Fatalf("native backend opens %d, playing %v", fake.opens, p.Playing())
	}
	if !p.nativeShown {
		t.Fatal("native audio did not publish native Now Playing")
	}
	if info, shown := mygo.NowPlaying.Info(); !shown || info.Title != "Native Song" {
		t.Fatalf("Now Playing info %+v shown %v", info, shown)
	}
	p.SetCrossfade(4)
	if fake.crossfade != 4 {
		t.Fatalf("SetCrossfade did not reach native backend: %v", fake.crossfade)
	}

	// A long pause keeps the native backend (and its key session) alive.
	p.playing = false
	p.out.Pause()
	p.sync()
	if p.idle != nil {
		t.Fatal("native backend scheduled an idle close timer")
	}
	p.releaseIdle(p.idleGen)
	if p.Backend != fake || fake.closed != 0 {
		t.Fatalf("idle release closed native backend: closed %d", fake.closed)
	}

	p.CloseWeb()
	if fake.closed != 1 || p.Backend != nil || p.Web != nil || p.out != nil {
		t.Fatalf("CloseWeb left native backend: closed %d Backend %v Web %v out %v", fake.closed, p.Backend, p.Web, p.out)
	}

	// Release explicitly closes a native backend too (unlike idle release).
	p.playing = true
	p.load(0)
	until(t, ch, func() bool { return p.out != nil })
	p.Release()
	if p.Backend != nil || p.Web != nil {
		t.Fatalf("Release did not close native backend: %v", p.Backend)
	}
}

// A NewBackend factory returning a *Web keeps p.Web set and Web Now Playing
// and idle-release behavior intact.
func TestNewBackendReturningWebUsesWebPaths(t *testing.T) {
	oldResolve := resolve
	resolve = func(string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\n", Duration: time.Minute}, nil
	}
	defer func() { resolve = oldResolve }()
	ch := make(chan func(), 32)
	p := New(func(fn func()) { ch <- fn })
	web := &Web{addr: "127.0.0.1:1", cmds: make(chan string, 64), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.NewBackend = func() (AudioBackend, error) { return web, nil }
	p.PlayQueue([]spotify.Track{{ID: "1"}}, 0)
	until(t, ch, func() bool { return p.out != nil })
	if p.Web != web || p.Backend != AudioBackend(web) || p.isNativeAudio() {
		t.Fatalf("Web from NewBackend: Web %p Backend %v native %v", p.Web, p.Backend, p.isNativeAudio())
	}
	p.playing = false
	p.sync()
	if p.idle == nil {
		t.Fatal("Web backend did not schedule idle release")
	}
	p.CloseWeb()
}

// Switching native audio → MV WebView → native audio hands native Now
// Playing to the video page and back without leaving a stale card.
func TestNativeAudioSwitchingToAndFromMusicVideo(t *testing.T) {
	defer func(was bool) { pageNowPlaying = was }(pageNowPlaying)
	pageNowPlaying = true
	oldVis := nativeNowPlayingVisible
	nativeNowPlayingVisible = func(bool) {}
	defer func() {
		nativeNowPlayingVisible = oldVis
		mygo.NowPlaying.Clear()
	}()

	_, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	defer p.CloseWeb()
	fake := &audioBackendFake{}
	p.Backend = fake
	p.Web = nil
	p.track = &spotify.Track{ID: "mv-song", Name: "MV Song"}
	p.at, p.queue, p.order = 0, []spotify.Track{{ID: "mv-song", Name: "MV Song"}}, []int{0}

	m := &spotify.Media{Manifest: "#EXTM3U\n", Duration: 3 * time.Minute}
	p.showsVideo = false
	p.open(p.gen, m, nil)
	if p.showsVideo || p.out != fake.lastOut || !p.nativeShown {
		t.Fatalf("native audio playing: showsVideo %v nativeShown %v", p.showsVideo, p.nativeShown)
	}

	videoWeb := &Web{cmds: make(chan string, 64), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.Video = videoWeb
	p.open(p.gen, m, &spotify.Video{Master: "#EXTM3U\n", Duration: 3 * time.Minute, License: "/lic"})
	if !p.showsVideo || p.nativeShown || p.pageNamed != videoWeb {
		t.Fatalf("during MV: showsVideo %v nativeShown %v pageNamed %v", p.showsVideo, p.nativeShown, p.pageNamed)
	}
	if _, shown := mygo.NowPlaying.Info(); shown {
		t.Fatal("native session stayed visible beside MV page")
	}

	// Back to native audio.
	p.Video.Close()
	p.out = nil
	p.showsVideo = false
	p.open(p.gen, m, nil)
	if p.showsVideo || !p.nativeShown || p.pageNamed != nil {
		t.Fatalf("back to native audio: nativeShown %v pageNamed %v", p.nativeShown, p.pageNamed)
	}
	if info, shown := mygo.NowPlaying.Info(); !shown || info.Title != "MV Song" {
		t.Fatalf("native Now Playing after MV: %+v shown %v", info, shown)
	}
}

// A native backend without p.Web still resolves the next track ahead and
// plays it from takeAhead without resolving a second time.
func TestNativeMediaAheadResolvedWithoutWeb(t *testing.T) {
	ch := make(chan func(), 32)
	p := New(func(fn func()) { ch <- fn })
	defer p.CloseWeb()
	fake := &audioBackendFake{}
	p.Backend = fake
	oldResolve, oldDelay := resolve, aheadDelay
	defer func() { resolve, aheadDelay = oldResolve, oldDelay }()
	aheadDelay = 0
	var mu sync.Mutex
	calls := map[string]int{}
	resolve = func(uri string) (*spotify.Media, error) {
		mu.Lock()
		calls[uri]++
		mu.Unlock()
		return &spotify.Media{Manifest: "#EXTM3U\n", Duration: time.Minute}, nil
	}
	p.PlayQueue([]spotify.Track{{ID: "1"}, {ID: "2"}}, 0)
	until(t, ch, func() bool { return p.out != nil && p.upNext.m != nil })
	p.Next()
	until(t, ch, func() bool { return p.out != nil && p.at == 1 && fake.opens == 2 })
	mu.Lock()
	n := calls["spotify:track:2"]
	mu.Unlock()
	if n != 1 {
		t.Fatalf("track 2 resolved %d times; want 1 (takeAhead reused)", n)
	}
}
