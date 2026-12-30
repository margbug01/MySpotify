package mobile

import (
	"testing"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// An app the system ended picks up the queue where it was, paused; signed
// out, the queue is not left for whoever signs in next.
func TestSessionPicksUpAndGoesWithTheListener(t *testing.T) {
	dir = t.TempDir()
	setMe("listener")
	start := func() { loop.do(func() { pl = player.New(loop.post) }) }
	start()
	loop.do(func() {
		pl.Cue([]spotify.Track{{ID: "1", Name: "a", Duration: 200000}, {ID: "2", Name: "b", Duration: 200000}})
	})
	SaveSession()

	start()
	RestoreSession()
	loop.do(func() {
		if cur := pl.Current(); cur == nil || cur.ID != "1" || len(pl.Queue()) != 2 || pl.Playing() {
			t.Errorf("back with %v of %d, playing %v", cur, len(pl.Queue()), pl.Playing())
		}
	})

	SignOut()
	start()
	RestoreSession()
	loop.do(func() {
		if cur := pl.Current(); cur != nil {
			t.Errorf("signed out, %q is still queued", cur.Name)
		}
	})
}
