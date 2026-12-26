package player

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// normalizeSent returns the normalize command among cmds, without its
// generation: the target, the loudness and whether it is known.
func normalizeSent(cmds []string) string {
	for _, c := range slices.Backward(cmds) {
		if rest, ok := strings.CutPrefix(c, "vinyl.normalize("); ok {
			_, args, _ := strings.Cut(rest, ",")
			return strings.TrimSuffix(args, ")")
		}
	}
	return ""
}

// Normalizing tells the page how loud each song is, as heard before or
// guessed, and keeps what the page measures under the song it measured,
// one played before included.
func TestNormalizeReachesThePage(t *testing.T) {
	old := resolve
	defer func() { resolve = old }()
	resolve = func(uri string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\nhttps://cdn.test/a.mp4\n", Duration: time.Minute}, nil
	}
	ch := make(chan func(), 16)
	p := New(func(fn func()) { ch <- fn })
	p.Web = &Web{addr: "127.0.0.1:1", cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.Loudness = func(id string) (float64, bool) {
		if id == "a" {
			return -8, true
		}
		return -9, false
	}
	var heard []string
	p.HeardLoudness = func(id string, lufs float64) { heard = append(heard, fmt.Sprintf("%s %.1f", id, lufs)) }
	p.PlayQueue([]spotify.Track{{ID: "a"}, {ID: "b"}}, 0)
	until(t, ch, func() bool { return p.out != nil })
	if got := normalizeSent(sent(p.Web)); got != "" {
		t.Fatalf("off, sent normalize %q", got)
	}

	p.SetNormalize(-14)
	if got := normalizeSent(sent(p.Web)); got != "-14,-8.00,true" {
		t.Fatalf("on: sent %q", got)
	}
	first := p.out.(*webOut)
	p.Next()
	until(t, ch, func() bool { return p.out != nil && p.track.ID == "b" })
	if got := normalizeSent(sent(p.Web)); got != "-14,-9.00,false" {
		t.Fatalf("a song not heard before: sent %q", got)
	}

	p.out.(*webOut).event("loudness", 0, "-10.42", 0)
	first.event("loudness", 0, "-7.96", 0)
	until(t, ch, func() bool { return len(heard) == 2 })
	if !slices.Equal(heard, []string{"b -10.4", "a -8.0"}) {
		t.Fatalf("heard %q", heard)
	}

	p.SetNormalize(0)
	if got := normalizeSent(sent(p.Web)); got != "null,-9.00,false" {
		t.Fatalf("off again: sent %q", got)
	}
}
