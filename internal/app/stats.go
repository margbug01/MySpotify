package app

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"vinyl/internal/spotify"
)

// Listening stats, kept on this computer only (#74): Spotify hears nothing
// of what Vinyl plays, so its history, stats and Wrapped never count it.
// Each song played long enough is a line of plays.jsonl; the stats page
// adds them up as it opens.

// A playNote is a song Vinyl played long enough to count: the song, when it
// began, and how long it was heard, pauses aside.
type playNote struct {
	ID      string        `json:"play_id,omitempty"`
	Account string        `json:"account_id,omitempty"`
	At      time.Time     `json:"at"`
	EndedAt time.Time     `json:"ended_at,omitzero"`
	Heard   time.Duration `json:"heard"`
	Track   spotify.Track `json:"track"`
	playOrigin
	logStamp
}

// counts reports whether a song of length was heard long enough to be
// played, as Spotify and Last.fm count one: 30 seconds, or half of a song
// shorter than a minute.
func counts(heard, length time.Duration) bool {
	least := 30 * time.Second
	if length > 0 {
		least = min(least, length/2)
	}
	return heard >= least
}

// hearing is the song playing here and how long it was heard, which is
// noted once another song plays.
type hearing struct {
	note  playNote
	since time.Time    // when it last began to sound, zero while it does not
	list  *playRequest // local list that survives songs inserted into its queue
}

// hear tells the clock what plays at now: tr, nil for nothing, sounding or
// not. It returns the song before, if another plays now and it was heard
// long enough to count. A podcast's episode is no song, and never counts.
func (h *hearing) hear(now time.Time, tr *spotify.Track, sounding bool) (playNote, bool) {
	if !h.since.IsZero() {
		h.note.Heard += now.Sub(h.since)
		h.note.EndedAt = now
		h.since = time.Time{}
	}
	var done playNote
	ended := false
	if tr == nil || tr.ID != h.note.Track.ID {
		done, ended = h.note, h.note.Track.ID != "" && !h.note.Track.Episode && counts(h.note.Heard, h.note.Track.Length())
		h.note = playNote{}
	}
	if tr != nil {
		// Connect may name the artist later, or give just the URI on
		// handoff. Keep what we already know about this song.
		prev := h.note.Track
		h.note.Track = *tr
		h.note.Track.Duration = cmp.Or(tr.Duration, prev.Duration)
		h.note.Track.Name = cmp.Or(tr.Name, prev.Name)
		if len(tr.Artists) == 0 {
			h.note.Track.Artists = prev.Artists
		}
		if tr.Album == (spotify.Album{}) {
			h.note.Track.Album = prev.Album
		}
		h.note.Track.UID, h.note.Track.Queued = "", false
		if sounding {
			if h.note.At.IsZero() {
				h.note.At = now
			}
			h.since = now
		}
	}
	return done, ended
}

// Clearing listening stats invalidates pending plays and the song still playing.
type historyLog struct {
	path       string
	generation atomic.Uint64
	local      sync.WaitGroup // pending local writes for plays and repeat changes
}

type logStamp struct {
	log        *historyLog
	generation uint64
}

func (h *historyLog) stamp() logStamp { return logStamp{h, h.generation.Load()} }
func (s logStamp) expired() bool      { return s.log != nil && s.generation != s.log.generation.Load() }

func (a *app) playHistory() *historyLog {
	if a.plays == nil && a.playsFile != "" {
		a.plays = &historyLog{path: a.playsFile}
	}
	return a.plays
}

var historyMu sync.Mutex

// notePlay adds n to the plays kept in path, and has the stats page, if it
// shows, count it.
func (a *app) notePlay(n playNote) {
	path := a.playsFile
	if path == "" {
		return
	}
	a.playHistory().local.Go(func() {
		if err := writePlay(path, n); err != nil {
			log.Printf("plays: %v", err)
			return
		}
		a.post(func() {
			if a.route.page == pageStats {
				a.loadStats()
			}
		})
	})
}

func writePlay(path string, n playNote) error {
	return appendNote(path, n, n.logStamp)
}

// appendNote starts a new line even after a crash cut one short.
func appendNote(path string, n any, s logStamp) error {
	line, err := json.Marshal(n)
	if err != nil {
		return err
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	if s.expired() {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if st, err := f.Stat(); err == nil && st.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, st.Size()-1); err == nil && last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	_, err = f.Write(append(line, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// heardNow follows what plays here for the stats: playing on another
// device through Connect, this one hears nothing.
func (a *app) heardNow() {
	a.listenAt(time.Now(), a.pl.Current(), a.pl.Playing() && a.pl.Ready() && !a.isRemote())
}

// readPlays returns the plays kept in path; a line it cannot read, as one
// cut short by a crash, is passed over.
func readPlays(path string) ([]playNote, error) {
	historyMu.Lock()
	b, err := os.ReadFile(path)
	historyMu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var plays []playNote
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var n playNote
		if json.Unmarshal(sc.Bytes(), &n) == nil && n.Track.ID != "" {
			plays = append(plays, n)
		}
	}
	return plays, nil
}

func (h *historyLog) clear() error {
	historyMu.Lock()
	defer historyMu.Unlock()
	if err := os.Remove(h.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	h.generation.Add(1)
	return nil
}

// statsSpans are the spans the stats add up: the last four weeks, the last
// six months, and all time, 0.
var statsSpans = []time.Duration{28 * 24 * time.Hour, 182 * 24 * time.Hour, 0}

// stats are the plays of a span added up: how long and how many, and the
// songs, artists and albums played most, the most first.
type stats struct {
	heard   time.Duration
	plays   int
	songs   []spotify.Track
	artists []spotify.ArtistCard
	albums  []spotify.Playlist
}

// maxTopSongs and maxTop are how many songs, and artists and albums, the
// stats list.
const (
	maxTopSongs = 50
	maxTop      = 12
)

// tally adds up the plays since since: each song, each of its artists and
// its album counted once a play. Those played as often go by how long they
// were heard, then by which was played last.
func tally(plays []playNote, since time.Time) stats {
	type count struct {
		key   string
		plays int
		heard time.Duration
		last  time.Time
		first int // the play that names it
	}
	var s stats
	songs, artists, albums := map[string]*count{}, map[string]*count{}, map[string]*count{}
	add := func(m map[string]*count, key string, n *playNote, i int) {
		if key == "" {
			return
		}
		c := m[key]
		if c == nil {
			c = &count{key: key, first: i}
			m[key] = c
		}
		c.plays++
		c.heard += n.Heard
		if n.At.After(c.last) {
			c.last, c.first = n.At, i
		}
	}
	for i := range plays {
		n := &plays[i]
		if n.At.Before(since) {
			continue
		}
		s.heard += n.Heard
		s.plays++
		add(songs, n.Track.ID, n, i)
		for _, ar := range n.Track.Artists {
			if ar.ID != "" {
				// Connect names some by URI, the catalogue by ID.
				add(artists, artistURI(ar.ID), n, i)
			}
		}
		add(albums, n.Track.Album.ID, n, i)
	}
	top := func(m map[string]*count, most int) []*count {
		all := make([]*count, 0, len(m))
		for _, c := range m {
			all = append(all, c)
		}
		slices.SortFunc(all, func(x, y *count) int {
			return cmp.Or(cmp.Compare(y.plays, x.plays), cmp.Compare(y.heard, x.heard), y.last.Compare(x.last), cmp.Compare(x.key, y.key))
		})
		return all[:min(len(all), most)]
	}
	for _, c := range top(songs, maxTopSongs) {
		s.songs = append(s.songs, plays[c.first].Track)
	}
	for _, c := range top(artists, maxTop) {
		for _, ar := range plays[c.first].Track.Artists {
			if ar.ID != "" && artistURI(ar.ID) == c.key {
				s.artists = append(s.artists, spotify.ArtistCard{ID: c.key, Name: ar.Name})
				break
			}
		}
	}
	for _, c := range top(albums, maxTop) {
		al := plays[c.first].Track.Album
		s.albums = append(s.albums, spotify.Playlist{ID: al.ID, Name: al.Name, CoverURL: al.PicURL, Artists: plays[c.first].Track.Artists})
	}
	return s
}
