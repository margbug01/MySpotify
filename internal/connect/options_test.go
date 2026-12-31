package connect

import (
	"testing"
	"time"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// A change Spotify would not take shows what it says again; one it took is
// let go once the latest it said is the same, or after a while.
func TestHeldLetsGo(t *testing.T) {
	var h held[bool]
	ask := h.set(true)
	h.set(false)
	h.Answered(ask, false) // an answer to the change before
	if v, _ := h.show(true, true, true); v {
		t.Fatal("an earlier change's answer let go of the latest")
	}
	h.Answered(ask+1, false)
	if v, _ := h.show(true, true, false); !v {
		t.Fatal("refused, still held")
	}

	ask = h.set(false)
	h.show(false, true, true) // said before it was taken
	if !h.on {
		t.Fatal("let go before Spotify took it")
	}
	h.Answered(ask, true)
	h.show(false, true, false)
	if h.on {
		t.Fatal("taken and said, still held")
	}

	ask = h.set(false)
	h.show(false, true, true)
	h.show(true, true, true) // and otherwise since
	h.Answered(ask, true)
	if v, _ := h.show(true, true, false); v {
		t.Fatal("let go, Spotify last saying otherwise")
	}

	ask = h.set(false)
	h.Answered(ask, true)
	if v, ok := h.show(true, false, false); v || !ok || !h.until.After(time.Now()) {
		t.Fatalf("taken: shown %v, %v, held till %v", v, ok, h.until)
	}
	h.until = time.Now().Add(-time.Second)
	if v, _ := h.show(true, true, false); !v {
		t.Fatal("held past its time")
	}
}

// Without a link to Spotify Connect a phone still plays: only what plays on
// another device waits for it. A phone starting up, offline or turned down by
// Spotify could not start a song.
func TestPlaysHereWithoutALink(t *testing.T) {
	state := &State{Client: spotify.NewConnect("phone", "", nil)}
	defer state.Client.Close()
	c := Controller{Current: &state, Player: player.New(func(fn func()) { fn() }), Notify: func(string) {}}
	if c.Control("toggle", nil) {
		t.Error("playing here waited for the link")
	}
	state.Cluster.Active = "speaker"
	if !c.Control("toggle", nil) {
		t.Error("playing elsewhere started here instead")
	}
}
