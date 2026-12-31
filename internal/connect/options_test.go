package connect

import (
	"testing"
	"time"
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
