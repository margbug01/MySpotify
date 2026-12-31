package mobile

import (
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// A pause leaves the deadline running without UI polling, and expiry preserves the queue.
func TestSleepTimer(t *testing.T) {
	defer player.SetResolveForTest(func(string) (*spotify.Media, error) { return &spotify.Media{Duration: time.Hour}, nil })()
	root := t.TempDir()
	oldLoop, oldDisk, oldPlayer := loop, listeningDisk, pl
	defer func() { loop, listeningDisk, pl = oldLoop, oldDisk, oldPlayer }()
	synctest.Test(t, func(t *testing.T) {
		loop, listeningDisk = newSerial(), newSerial()
		defer close(loop.wake)
		defer close(listeningDisk.wake)
		Start(root, root, silentHost{})
		var event func(string, time.Duration)
		loop.do(func() { pl.Cue([]spotify.Track{{ID: "local", Duration: 3600000}}); event = pl.PlayPageForTest() })
		event("playing", 0)
		before := Queue()
		SetSleep(15)
		SetPlaying(false)
		time.Sleep(time.Second)
		loop.do(func() {
			if sleepSeconds() != 899 {
				t.Errorf("paused: %d", sleepSeconds())
			}
		})
		SetPlaying(true)
		event("playing", time.Second)
		event("time", 2*time.Second)
		time.Sleep(15 * time.Minute)
		if Queue() != before || pl.Playing() {
			t.Fatal("timer failed to pause in place")
		}
		SetPlaying(true)
		event("playing", time.Second)
		event("time", 2*time.Second)
		SetSleep(15)
		SetSleep(0)
		time.Sleep(16 * time.Minute)
		if !pl.Playing() {
			t.Fatal("cancelled timer paused playback")
		}
		var paused bool
		loop.do(func() {
			pl.MirrorConnect(spotify.Track{ID: "remote", Duration: 3600000}, 0, true)
			pl.Control = func(action string, v any) bool { paused = action == "set_playing" && v == false; return true }
		})
		SetSleep(15)
		SetSleep(-1)
		time.Sleep(16 * time.Minute)
		synctest.Wait()
		if !paused {
			t.Fatal("did not send an explicit pause to the remote player")
		}
		SetSleep(15)
		SignOut()
		if sleepSeconds() != 0 {
			t.Fatal("timer survived sign out")
		}
	})
}
