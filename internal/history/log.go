package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"vinyl/internal/spotify"
)

type Files struct {
	LegacyPlays, LegacyActions string
	Plays, Actions             string
}

// Paths takes the app's user data directory, including for a read-only client.
func Paths(dir string) Files {
	v1 := filepath.Join(dir, "history", "v1")
	return Files{
		LegacyPlays: filepath.Join(dir, "plays.jsonl"), LegacyActions: filepath.Join(dir, "actions.jsonl"),
		Plays: filepath.Join(v1, "plays.jsonl"), Actions: filepath.Join(v1, "actions.jsonl"),
	}
}

// Only file snapshots and appends share the lock. Decoding and sorting
// happen outside it, even for a history spanning years.
var filesMu sync.Mutex

type Log struct {
	Dir     string
	cleared atomic.Pointer[time.Time]
	imports atomic.Uint64 // batch changes invalidate exports, never active listens
	publish sync.Mutex    // orders export publication with clear and shutdown
	closing bool
	writes  sync.WaitGroup // file operations, including cancellable import staging
}

// A Stamp belongs to the start of a play or read, not to the worker
// which may finish after the listener has cleared all local plays.
type Stamp struct {
	log     *Log
	cleared *time.Time
}

func (l *Log) Stamp() Stamp   { return Stamp{l, l.cleared.Load()} }
func (s Stamp) Expired() bool { return s.log != nil && s.cleared != s.log.cleared.Load() }

// ClearedAt shares the generation's identity, so a delayed playback
// event can never use an old cutoff with the new write permission.
func (s Stamp) ClearedAt() time.Time {
	if s.cleared == nil {
		return time.Time{}
	}
	return *s.cleared
}

func (s Stamp) Write(p Play) error {
	return appendNote(Paths(s.log.Dir).Plays, p, s)
}

func AppendAction(dir string, a Action) error {
	return appendNote(Paths(dir).Actions, a, Stamp{})
}

// appendNote starts a new line even after a crash cut one short.
func appendNote(path string, n any, s Stamp) error {
	line, err := json.Marshal(n)
	if err != nil {
		return err
	}
	filesMu.Lock()
	defer filesMu.Unlock()
	if s.Expired() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err == nil && st.Size() > 0 {
		var last [1]byte
		if _, err = f.ReadAt(last[:], st.Size()-1); err == nil && last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	if err == nil {
		_, err = f.Write(append(line, '\n'))
	}
	return errors.Join(err, f.Close())
}

func (l *Log) ClearPlays() error {
	l.publish.Lock()
	defer l.publish.Unlock()
	filesMu.Lock()
	defer filesMu.Unlock()
	l.cleared.Store(new(time.Now()))
	f := Paths(l.Dir)
	var errs []error
	for _, path := range []string{f.LegacyPlays, f.Plays} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// A torn line must not hide the following records. A playlist action
// can contain thousands of tracks, well beyond Scanner's line limit.
func readLines(path string, visit func([]byte)) error {
	filesMu.Lock()
	b, err := os.ReadFile(path)
	filesMu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for line := range bytes.Lines(b) {
		visit(bytes.TrimSpace(line))
	}
	return nil
}

type legacyPlay struct {
	ID      string        `json:"play_id"`
	Account string        `json:"account_id"`
	At      time.Time     `json:"at"`
	EndedAt time.Time     `json:"ended_at"`
	Heard   time.Duration `json:"heard"`
	Track   spotify.Track `json:"track"`
	Origin
}

// The original at was a cue, not the first sound. Trial versions kept a
// real interval, an account and a play ID in the same file. Never rewrite it.
func readPlays(dir, account string, visit func(Play)) error {
	f := Paths(dir)
	occurrences := make(map[[32]byte]int)
	err := readLines(f.LegacyPlays, func(line []byte) {
		var n legacyPlay
		if json.Unmarshal(line, &n) != nil || n.Account != "" && n.Account != account ||
			n.Track.Episode || n.Track.ID == "" && n.Track.Name == "" || n.Heard <= 0 {
			return
		}
		p := LocalPlay(n.ID, n.Account, n.At, n.EndedAt, n.Heard, n.Track, n.Origin)
		d := &p.MySpotify
		d.RecordSource = "legacy"
		if n.ID == "" && n.EndedAt.IsZero() {
			d.LegacyAt, d.StartedAt = n.At, time.Time{}
		}
		if n.ID == "" {
			sum := sha256.Sum256(line)
			occurrences[sum]++
			d.ID = fmt.Sprintf("legacy-%x-%d", sum, occurrences[sum])
		}
		visit(p)
	})
	if err != nil {
		return err
	}
	return readLines(f.Plays, func(line []byte) {
		var p Play
		if json.Unmarshal(line, &p) != nil || p.MySpotify.SchemaVersion != 1 || p.MySpotify.ID == "" ||
			p.MySpotify.Account == "" || p.MySpotify.Account != account || p.OccurredAt().IsZero() {
			return
		}
		visit(p)
	})
}

// ReadPlays skips the action logs for stats. With no account only the
// computer's old, unassigned plays are available. A damaged manifest
// returns healthy rows alongside an error so the UI can warn the listener.
func ReadPlays(dir, account string) (own, unassigned []Play, err error) {
	c, err := collect(context.Background(), dir, account, false)
	if err != nil {
		return nil, nil, err
	}
	own = make([]Play, 0, len(c.plays))
	for _, p := range c.plays {
		if p.MySpotify.Account == "" {
			unassigned = append(unassigned, *p)
		} else {
			own = append(own, *p)
		}
	}
	byTime := func(a, b Play) int { return a.OccurredAt().Compare(b.OccurredAt()) }
	slices.SortStableFunc(own, byTime)
	slices.SortStableFunc(unassigned, byTime)
	if c.incomplete {
		err = errInvalidBatch
	}
	return
}

// Timeline includes only one account and the old plays of unknown owner.
type Timeline struct {
	rows       []Record
	unassigned bool
}

func Read(dir, account string) (*Timeline, error) {
	if account == "" {
		return nil, errors.New("history requires an account")
	}
	c, err := collect(context.Background(), dir, account, true)
	if err != nil {
		return nil, err
	}
	h := Timeline{rows: make([]Record, 0, len(c.plays)+len(c.actions))}
	for _, p := range c.plays {
		h.unassigned = h.unassigned || p.MySpotify.Account == ""
		h.rows = append(h.rows, *p)
	}
	for _, a := range c.actions {
		h.rows = append(h.rows, a)
	}
	slices.SortStableFunc(h.rows, func(a, b Record) int { return a.OccurredAt().Compare(b.OccurredAt()) })
	return &h, nil
}

func readActions(dir, account string, visit func(Action)) error {
	f := Paths(dir)
	for _, path := range []string{f.LegacyActions, f.Actions} {
		err := readLines(path, func(line []byte) {
			var a Action
			if json.Unmarshal(line, &a) == nil && a.Account == account && a.ID != "" && a.Event != "" && a.TargetID != "" && !a.At.IsZero() {
				if a.RecordSource == "" {
					a.RecordSource = "local"
					if path == f.LegacyActions {
						a.RecordSource = "legacy"
					}
				}
				visit(a)
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (h *Timeline) HasUnassigned() bool { return h.unassigned }

func (h *Timeline) Records(includeUnassigned bool) []Record {
	if includeUnassigned || !h.unassigned {
		return slices.Clone(h.rows)
	}
	var rows []Record
	for _, r := range h.rows {
		if p, ok := r.(Play); ok && p.MySpotify.Account == "" {
			continue
		}
		rows = append(rows, r)
	}
	return rows
}
