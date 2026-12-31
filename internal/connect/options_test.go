package connect

import (
	"strings"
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

// A phone whose links were down has Spotify know what plays here once they
// are back, and asks for what was handed to it meanwhile: it stayed silent, as
// the phone the others showed as paused. Just opened, it plays nothing.
func TestPhonePicksUpAfterReconnecting(t *testing.T) {
	command, transfer := Command, TransferRequest
	defer func() { Command, TransferRequest = command, transfer }()
	var sent []string
	Command = func(_ *spotify.Connect, target, action string, _ map[string]any) error {
		sent = append(sent, action+" "+target)
		return nil
	}
	TransferRequest = func(_ *spotify.Connect, target string) error {
		sent = append(sent, "transfer "+target)
		return nil
	}
	for _, tc := range []struct {
		name            string
		opened, playing bool
		want            string
	}{
		{"playing here", false, true, "play phone"},
		{"handed over while away", false, false, "transfer phone"},
		{"just opened", true, false, ""},
	} {
		sent = nil
		state := &State{Client: spotify.NewConnect("phone", "", nil), Jobs: make(chan func() error, 4), registered: !tc.opened}
		p := player.New(func(fn func()) { fn() })
		c := Controller{Current: &state, Player: p, Volume: new(float64), LocalVolume: new(float64), Post: func(fn func()) { fn() }, Notify: func(string) {}, RestoreVolume: func() {}}
		if tc.playing {
			p.Cue([]spotify.Track{{ID: "one", Duration: 200000}})
			p.TogglePlay()
		}
		c.Event(spotify.ConnectEvent{Kind: "cluster", Data: []byte(`{"active_device_id":"phone"}`)})
		c.Event(spotify.ConnectEvent{Kind: "observer_ready"})
		c.Event(spotify.ConnectEvent{Kind: "cluster", Data: []byte(`{"active_device_id":""}`)})
		c.Event(spotify.ConnectEvent{Kind: "receiver_ready"})
		for len(state.Jobs) > 0 {
			if err := (<-state.Jobs)(); err != nil {
				t.Fatal(err)
			}
		}
		if got := strings.Join(sent, ","); got != tc.want {
			t.Errorf("%s: sent %q, want %q", tc.name, got, tc.want)
		}
		p.Clear()
		state.Client.Close()
	}
}
