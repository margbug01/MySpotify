package mobile

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/spotify"
)

type silentHost struct{}

func (silentHost) Changed(string)          {}
func (silentHost) SetDeviceVolume(float64) {}
func (silentHost) LoadPage(string)         {}
func (silentHost) LoadVideo(string)        {}

func totals(t *testing.T, zone string) (listeningSpan, map[string]int64) {
	t.Helper()
	data, err := Listening(zone, "")
	var result struct {
		Spans []listeningSpan
		Days  map[string]int64
	}
	if err != nil || json.Unmarshal([]byte(data), &result) != nil || len(result.Spans) != 3 {
		t.Fatalf("summary: %s, %v", data, err)
	}
	return result.Spans[2], result.Days
}

// Background sound keeps reaching disk without progress updates, even across a clear.
func TestListeningInBackground(t *testing.T) {
	root := t.TempDir()
	oldLoop, oldDisk, oldPlayer := loop, listeningDisk, pl
	defer func() { loop, listeningDisk, pl = oldLoop, oldDisk, oldPlayer }()
	synctest.Test(t, func(t *testing.T) {
		loop, listeningDisk = newSerial(), newSerial()
		defer close(loop.wake)
		defer close(listeningDisk.wake)
		Start(root, root, silentHost{})
		setMe("local")
		defer setMe("")
		var event func(string, time.Duration)
		loop.do(func() {
			pl.Cue([]spotify.Track{{ID: "one", Duration: 180000}})
			event = pl.PlayPageForTest()
		})
		event("playing", 0)
		event("time", time.Second)
		time.Sleep(7 * time.Second)
		FlushListening()
		if got := openRecorder(root, "local").note.Heard; got != 7*time.Second {
			t.Fatalf("on background: %v", got)
		}
		if err := ClearListening(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(35 * time.Second)
		synctest.Wait()
		if got := openRecorder(root, "local").note.Heard; got < 31*time.Second || got > 35*time.Second {
			t.Fatalf("background restore after clear: %v", got)
		}
		event("waiting", 42*time.Second)
		time.Sleep(time.Minute)
		loop.do(pl.Finished)
		if s, _ := totals(t, "UTC"); s.Plays != 1 || s.MS != 35000 {
			t.Fatal(s)
		}
	})
}

// Resuming after a restart keeps the pre-midnight start and only the actual sound on either side of the pause.
func TestListeningRestart(t *testing.T) {
	root := t.TempDir()
	Start(root, t.TempDir(), silentHost{})
	setMe("one")
	defer setMe("")
	at := time.Date(2024, 3, 10, 7, 59, 50, 0, time.UTC)
	song := spotify.Track{ID: "a", Name: "A", Duration: 180000}
	loop.do(func() {
		pl.Cue([]spotify.Track{song})
		pl.SoundChanged(at, true)
		pl.SoundChanged(at.Add(21*time.Second), false)
	})
	SaveSession()
	FlushListening()
	// Discard the entire in-memory recorder without a track change or sign-out.
	recovered := openRecorder(root, "one")
	Start(root, t.TempDir(), silentHost{})
	loop.do(func() { listener = recovered })
	RestoreSession()
	loop.do(func() {
		pl.SoundChanged(at.Add(time.Hour), true)
		pl.SoundChanged(at.Add(time.Hour+9*time.Second), false)
		pl.Cued(song, true)
		pl.SoundChanged(at.Add(2*time.Hour), true)
		pl.SoundChanged(at.Add(2*time.Hour+30*time.Second), false)
		pl.Finished()
	})
	setMe("")
	setMe("one")
	s, days := totals(t, "America/Los_Angeles")
	if s.Plays != 2 || s.MS != 60000 || days["2024-03-09"] != 30000 || days["2024-03-10"] != 30000 {
		t.Fatalf("after resume and repeat: %+v, %v", s, days)
	}
	_, days = totals(t, "Asia/Shanghai")
	if len(days) != 1 || days["2024-03-10"] != 60000 {
		t.Fatalf("after zone change: %v", days)
	}
	data, err := Listening("Asia/Shanghai", "2024-03-10")
	var songs []spotify.Track
	if err != nil || json.Unmarshal([]byte(data), &songs) != nil || len(songs) != 2 || songs[0].ID != "a" || songs[1].ID != "a" {
		t.Fatalf("daily queue: %s, %v", data, err)
	}
}

// Only local signed-in songs qualify, and clearing one account leaves the other account's log intact.
func TestListeningAccounts(t *testing.T) {
	Start(t.TempDir(), t.TempDir(), silentHost{})
	defer setMe("")
	at := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	short := spotify.Track{ID: "b", Duration: 40001}
	play := func(track spotify.Track, ms int) {
		loop.do(func() {
			pl.Cue([]spotify.Track{track})
			pl.SoundChanged(at, true)
			pl.SoundChanged(at.Add(time.Duration(ms)*time.Millisecond), false)
			pl.Finished()
		})
		at = at.Add(time.Hour)
	}
	play(short, 30000)
	setMe("one")
	play(short, 20000)
	play(spotify.Track{ID: "podcast", Episode: true}, 60000)
	play(short, 20001)
	loop.do(func() {
		pl.MirrorConnect(short, 0, true)
		pl.SoundChanged(at, true)
		pl.SoundChanged(at.Add(time.Minute), false)
		pl.StopConnect()
	})
	setMe("two")
	if s, _ := totals(t, "UTC"); s.Plays != 0 {
		t.Fatal(s)
	}
	play(short, 30000)
	if err := ClearListening(); err != nil {
		t.Fatal(err)
	}
	if s, _ := totals(t, "UTC"); s.Plays != 0 {
		t.Fatal(s)
	}
	setMe("one")
	if s, _ := totals(t, "UTC"); s.Plays != 1 || s.MS != 20001 {
		t.Fatal(s)
	}
}
