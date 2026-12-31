package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"vinyl/internal/player"
)

// The session is where playback was left: the system ends a phone's app
// whenever it likes, and the next start picks it up again, paused.

func sessionFile() string { return filepath.Join(dir, "session.json") }

// sessionEvery is how often it is kept as playback changes.
const sessionEvery = 10 * time.Second

var (
	sessionAt    time.Time // when it was last kept
	sessionTrack string    // the track it was kept at
)

// keepSession keeps the session if the track is another, or a while went by.
// It runs on the loop, as playback changes.
func keepSession() {
	t := pl.Current()
	if t == nil || t.ID == sessionTrack && time.Since(sessionAt) < sessionEvery {
		return
	}
	saveSession()
}

func saveSession() {
	if remote() || pl.MirroredQueue() {
		return
	}
	s, ok := pl.Session()
	if !ok || signedIn() == "" {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	if os.WriteFile(sessionFile()+".part", b, 0o600) == nil && os.Rename(sessionFile()+".part", sessionFile()) == nil {
		sessionAt, sessionTrack = time.Now(), pl.Current().ID
	}
}

// SaveSession keeps where playback is now: the app calls it as it goes out of
// sight, after which the system may end it.
func SaveSession() { loop.do(saveSession) }

// RestoreSession queues what played last time, paused where it was, unless
// something is queued already. The app calls it once the listener is back
// (Restore).
func RestoreSession() {
	b, err := os.ReadFile(sessionFile())
	if err != nil {
		return
	}
	var s player.Session
	if json.Unmarshal(b, &s) != nil {
		return
	}
	loop.do(func() {
		if remote() || pl.Current() != nil {
			return
		}
		pl.Restore(s)
		if s.Radio != "" && pl.Current() != nil {
			pl.AttachRadio(s.Radio, radioFeed)
		}
	})
}
