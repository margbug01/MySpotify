package mobile

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // phones need historical offsets, including daylight saving time

	"vinyl/internal/history"
	"vinyl/internal/listening"
	"vinyl/internal/spotify"
)

// The player owns the clock. Only immutable snapshots cross to the writer,
// in the same order as pauses, track changes and clears.
var (
	listeningDisk = newSerial()
	listener      *recorder
)

type recorder struct {
	account    string
	store      history.Log
	note       listening.Note
	since, cut time.Time
	timer      *time.Timer
}

func (r *recorder) pending() string { return filepath.Join(r.store.Dir, "current.json") }

// Restore the unfinished song paused. A session restore doesn't cue a fresh
// play, so resuming it keeps the time heard before the OS stopped the app.
func openRecorder(root, user string) *recorder {
	if user == "" {
		return nil
	}
	r := &recorder{account: user}
	r.store.Dir = filepath.Join(root, "listening", fmt.Sprintf("%x", sha256.Sum256([]byte(user))))
	var p history.Play
	b, err := os.ReadFile(r.pending())
	if err == nil && json.Unmarshal(b, &p) == nil && p.MySpotify.Account == user && p.MySpotify.ID != "" {
		r.note = listening.Note{
			ID: p.MySpotify.ID, Account: user, Stamp: r.store.Stamp(),
			At: p.OccurredAt(), EndedAt: p.TS, Heard: p.Heard(), Track: p.Track(),
		}
	}
	return r
}

func listenNow() {
	pl.FlushSound()
	listenSound(time.Now(), pl.Sounding())
}

func listenSound(at time.Time, sounding bool) {
	if listener == nil {
		return
	}
	if pl.IsRemote() {
		listener.hear(at, nil, false)
		return
	}
	listener.hear(at, pl.Current(), sounding)
}

func finishListen() {
	pl.FlushSound()
	if listener != nil {
		listener.hear(time.Now(), nil, false)
	}
}

func (r *recorder) hear(at time.Time, tr *spotify.Track, sounding bool) {
	if at.Before(r.cut) {
		return
	}
	wasPlaying := !r.since.IsZero()
	prior := r.note.ID
	done, counts := r.note.Hear(&r.since, at, tr, sounding)
	if prior != "" && r.note.ID == "" {
		listeningDisk.post(func() {
			if counts {
				if err := done.Write(done.Play()); err != nil {
					log.Printf("listening: %v", err)
					return
				}
			}
			if err := os.Remove(r.pending()); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("listening: %v", err)
			}
		})
	}
	if sounding && tr != nil && tr.ID != "" {
		r.note.Begin(r.account, r.store.Stamp())
	}
	if r.since.IsZero() || r.note.ID == "" {
		if r.timer != nil {
			r.timer.Stop()
			r.timer = nil
		}
		if wasPlaying {
			r.save()
		}
	} else if r.timer == nil {
		var timer *time.Timer
		timer = time.AfterFunc(4*time.Second, func() {
			loop.post(func() {
				if listener != r || r.timer != timer {
					return
				}
				r.timer = nil
				listenNow()
				if !r.since.IsZero() {
					r.save()
				}
			})
		})
		r.timer = timer
	}
}

func (r *recorder) save() {
	n := r.note
	if n.ID == "" || n.Heard == 0 {
		return
	}
	listeningDisk.post(func() {
		path := r.pending()
		b, err := json.Marshal(n.Play())
		if err == nil {
			err = os.MkdirAll(r.store.Dir, 0700)
		}
		if err == nil {
			err = os.WriteFile(path+".part", b, 0600)
		}
		if err == nil {
			err = os.Rename(path+".part", path)
		}
		if err != nil {
			log.Printf("listening: %v", err)
		}
	})
}

// FlushListening waits off the player loop for the last background snapshot.
func FlushListening() {
	loop.do(func() {
		if listener != nil {
			listenNow()
			listener.save()
		}
	})
	listeningDisk.do(func() {})
}

// ClearListening forgets just this account, starting a new clock if the
// song keeps playing while the listener confirms.
func ClearListening() error {
	done := make(chan error, 1)
	loop.do(func() {
		r := listener
		if r == nil {
			done <- nil
			return
		}
		pl.FlushSound()
		r.note, r.since, r.cut = listening.Note{}, time.Time{}, time.Now()
		listeningDisk.post(func() { done <- os.RemoveAll(r.store.Dir) })
		listenSound(r.cut, pl.Sounding())
	})
	return <-done
}

type listeningSpan struct {
	MS      int64                `json:"ms"`
	Plays   int                  `json:"plays"`
	Songs   []spotify.Track      `json:"songs"`
	Artists []spotify.ArtistCard `json:"artists"`
	Albums  []spotify.Playlist   `json:"albums"`
}

// Listening returns the three spans and daily milliseconds, or the songs in
// play order for a single civil date (YYYY-MM-DD) in the phone's time zone.
func Listening(zone, day string) (string, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		// Android also allows a fixed offset such as GMT+05:30.
		offset, parseErr := time.Parse("-07:00", strings.TrimPrefix(zone, "GMT"))
		if parseErr != nil {
			return "", err
		}
		loc = offset.Location()
	}
	var r *recorder
	var active listening.Note
	var cut time.Time
	loop.do(func() {
		r = listener
		if r != nil {
			active, cut = r.note, r.cut
		}
	})
	var rows []history.Play
	if r != nil {
		listeningDisk.do(func() {})
		rows, _, err = history.ReadPlays(r.store.Dir, r.account)
		if err != nil {
			return "", err
		}
		// The process can die after the append but before removing the
		// checkpoint. The completed row always wins for that play ID.
		if active.ID != "" && !slices.ContainsFunc(rows, func(p history.Play) bool { return p.MySpotify.ID == active.ID }) {
			rows = append(rows, active.Play())
		}
	}
	spans := listening.Calendar(listening.Entries(rows), time.Now().In(loc))
	// A slow read must not repopulate a cleared page or cross accounts.
	var stale bool
	loop.do(func() { stale = listener != r || r != nil && r.cut != cut })
	if stale {
		return "", errors.New("listening history changed")
	}
	all := spans[len(spans)-1]
	if day != "" {
		date, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return "", err
		}
		if d := all.Days[date]; d != nil {
			return asJSON(d.Songs, nil)
		}
		return "[]", nil
	}
	out := struct {
		Spans []listeningSpan  `json:"spans"`
		Days  map[string]int64 `json:"days"`
	}{Days: make(map[string]int64, len(all.Days))}
	for _, s := range spans {
		out.Spans = append(out.Spans, listeningSpan{s.Heard.Milliseconds(), s.Plays, s.Songs, s.Artists, s.Albums})
	}
	for date, d := range all.Days {
		out.Days[date.Format(time.DateOnly)] = d.Heard.Milliseconds()
	}
	return asJSON(out, nil)
}
