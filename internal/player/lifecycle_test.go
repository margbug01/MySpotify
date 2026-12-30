package player

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"vinyl/internal/spotify"
)

func idleTestWeb() (*Web, error) {
	return &Web{cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}, nil
}

// Long pauses release the page without losing the queue or resume position.
func TestIdleReleaseAndResume(t *testing.T) {
	ch, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected licence request") })
	defer p.CloseWeb()
	old := p.Web
	created := 0
	p.NewWeb = func() (*Web, error) {
		created++
		return idleTestWeb()
	}
	p.out.Seek(23 * time.Second)
	p.out.Pause()
	p.playing = false
	p.sync()
	generation := p.idleGen
	p.releaseIdle(generation)
	if p.Web != nil || p.Ready() || p.Position() != 23*time.Second || old.out(1) != nil {
		t.Fatal("idle player kept resources or lost its position")
	}
	if created != 0 {
		t.Fatal("created a page while idle")
	}
	p.TogglePlay()
	for p.Loading() {
		next(t, ch)
	}
	if created != 1 || !p.Playing() || !p.Ready() || p.Position() != 23*time.Second {
		t.Fatal("resume did not lazily rebuild at the saved position")
	}
	current := p.Web
	p.releaseIdle(generation)
	if p.Web != current {
		t.Fatal("stale timeout closed the new player")
	}
}

// After a long local pause, duplicate media commands must neither start
// a paused song nor cancel the resume while its page is being rebuilt.
func TestIdleNativePlaybackCommands(t *testing.T) {
	ch, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	defer p.CloseWeb()
	p.playing = false
	p.sync()
	p.releaseIdle(p.idleGen)
	p.SetPlaying(false)
	if p.Loading() || p.Playing() {
		t.Fatal("another pause restarted the released player")
	}
	p.NewWeb = idleTestWeb
	p.SetPlaying(true)
	p.SetPlaying(true)
	for p.Loading() {
		next(t, ch)
	}
	if !p.Playing() || !p.Ready() || p.IsRemote() {
		t.Fatal("the second play cancelled local playback")
	}
}

// Resumed through Spotify Connect after a long pause, the song goes on from
// where it was: Spotify's state names no position to keep it, and with the
// page let go it started again from 0 (#75).
func TestConnectResumeAfterIdleRelease(t *testing.T) {
	ch, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	defer p.CloseWeb()
	p.NewWeb = idleTestWeb
	p.out.Seek(23 * time.Second)
	p.out.Pause()
	p.playing = false
	p.sync()
	p.releaseIdle(p.idleGen)
	p.ApplyConnect(*p.Current(), -1, false)
	for p.Loading() {
		next(t, ch)
	}
	if !p.Playing() || !p.Ready() || p.Position() != 23*time.Second {
		t.Fatalf("resumed at %v, playing %v", p.Position(), p.Playing())
	}
}

// Releasing the old local page while the phone was paused also discarded
// the remote output, so a play command could start this computer instead.
func TestIdleReleaseKeepsRemoteOutput(t *testing.T) {
	ch, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	defer p.CloseWeb()
	old := p.Web
	track := *p.Current()
	track.Duration = 60000
	p.MirrorConnect(track, 23*time.Second, false)
	if p.idle == nil {
		t.Fatal("no release scheduled for the unused page")
	}
	p.releaseIdle(p.idleGen)
	if p.Web != nil || old.out(1) != nil || p.idle != nil {
		t.Fatal("the unused local page was kept")
	}
	if !p.IsRemote() || p.idleNative || p.Position() != 23*time.Second || p.Playing() {
		t.Fatalf("after release: remote %v, native fallback %v, at %v, playing %v", p.IsRemote(), p.idleNative, p.Position(), p.Playing())
	}
	p.NewWeb = idleTestWeb
	p.ApplyConnect(track, 25*time.Second, false)
	for p.Loading() {
		next(t, ch)
	}
	if p.Web == nil || p.IsRemote() || !p.Playing() || p.Position() != 25*time.Second {
		t.Fatal("an explicit transfer back did not rebuild local playback")
	}
}

// With the unused page let go while the phone played, a transfer back that
// named no position started the song again from 0.
func TestRemoteTransferWithoutSeek(t *testing.T) {
	ch, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	defer p.CloseWeb()
	track := *p.Current()
	track.Duration = 60000
	p.MirrorConnect(track, 23*time.Second, false)
	p.releaseIdle(p.idleGen)
	p.NewWeb = idleTestWeb
	p.ApplyConnect(track, -1, true)
	for p.Loading() {
		next(t, ch)
	}
	if p.IsRemote() || p.Position() != 23*time.Second {
		t.Fatalf("transferred back at %v, remote %v", p.Position(), p.IsRemote())
	}
}

// Resuming invalidates a pause timeout even when it has already been posted.
func TestIdleTimeoutCancelled(t *testing.T) {
	_, p, _ := licensed(t, func(http.ResponseWriter, *http.Request) {})
	defer p.CloseWeb()
	p.playing = false
	p.updateIdle()
	generation := p.idleGen
	p.playing = true
	p.updateIdle()
	p.playing = false
	p.updateIdle()
	p.releaseIdle(generation)
	if p.Web == nil {
		t.Fatal("old timeout closed a newer pause")
	}
}

// Closing before page readiness stops the command loop and HTTP listener.
func TestWebCloseBeforeReady(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	web := &Web{ready: make(chan struct{}), done: make(chan struct{}), ctx: ctx, cancel: cancel, outs: map[int]*webOut{}}
	server := httptest.NewUnstartedServer(web)
	server.Start()
	defer server.Close()
	web.server = server.Config
	exited := make(chan struct{})
	go func() { web.run(); close(exited) }()
	web.Close()
	web.Close()
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("command loop remained alive")
	}
	if ctx.Err() == nil {
		t.Fatal("in-flight work was not cancelled")
	}
	response, err := server.Client().Get(server.URL)
	if err == nil {
		response.Body.Close()
		t.Fatal("HTTP listener remained alive")
	}
}

// Let go of while a song loads, the player loads it again on play: the load
// was dropped and play went on waiting for it.
func TestReleaseWhileLoadingLoadsAgain(t *testing.T) {
	old := resolve
	hang := make(chan struct{})
	resolve = func(string) (*spotify.Media, error) { <-hang; return nil, errNoWeb }
	defer func() { close(hang); resolve = old }()
	p := New(func(func()) {})
	p.Web = &Web{cmds: make(chan string, 9), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.PlayQueue([]spotify.Track{{ID: "1"}}, 0)
	p.Release()
	if p.Loading() {
		t.Fatal("loading with nothing under way")
	}
	p.TogglePlay()
	if !p.Loading() || p.loadCancel == nil {
		t.Fatal("play did not load the song again")
	}
}
