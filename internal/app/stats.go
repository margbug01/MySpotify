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
	At    time.Time     `json:"at"`
	Heard time.Duration `json:"heard"`
	Track spotify.Track `json:"track"`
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
	since time.Time // when it last began to sound, zero while it does not
}

// hear tells the clock what plays at now: tr, nil for nothing, sounding or
// not. It returns the song before, if another plays now and it was heard
// long enough to count. A podcast's episode is no song, and never counts.
func (h *hearing) hear(now time.Time, tr *spotify.Track, sounding bool) (playNote, bool) {
	if !h.since.IsZero() {
		h.note.Heard += now.Sub(h.since)
		h.since = time.Time{}
	}
	var done playNote
	ended := false
	if tr == nil || tr.ID != h.note.Track.ID {
		done, ended = h.note, h.note.Track.ID != "" && !h.note.Track.Episode && counts(h.note.Heard, h.note.Track.Length())
		h.note = playNote{}
		if tr != nil {
			h.note.At = now
		}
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
			h.since = now
		}
	}
	return done, ended
}

// playsMu has one reader or writer of plays.jsonl at a time.
var playsMu sync.Mutex

// notePlay adds n to the plays kept in path, and has the stats page, if it
// shows, count it.
func (a *app) notePlay(n playNote) {
	path := a.playsFile
	if path == "" {
		return
	}
	go func() {
		if err := writePlay(path, n); err != nil {
			log.Printf("plays: %v", err)
			return
		}
		a.post(func() {
			if a.route.page == pageStats {
				a.loadStats()
			}
		})
	}()
}

// writePlay adds n to the plays kept in path, a line of its own: after one
// a crash cut short, on the next, or it would be lost with it.
func writePlay(path string, n playNote) error {
	line, err := json.Marshal(n)
	if err != nil {
		return err
	}
	playsMu.Lock()
	defer playsMu.Unlock()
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
	sounding := a.pl.Playing() && a.pl.Ready() && !a.isRemote()
	if n, ok := a.hear.hear(time.Now(), a.pl.Current(), sounding); ok {
		a.notePlay(n)
	}
}

// readPlays returns the plays kept in path; a line it cannot read, as one
// cut short by a crash, is passed over.
func readPlays(path string) ([]playNote, error) {
	playsMu.Lock()
	b, err := os.ReadFile(path)
	playsMu.Unlock()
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

// clearPlays forgets every play kept in path.
func clearPlays(path string) error {
	playsMu.Lock()
	defer playsMu.Unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// The six-month span and the visible part of a year cover the same weeks.
const calendarWeeks = 26

// statsSpans counts calendar days including today, or zero for all time.
var statsSpans = [...]int{28, 7 * calendarWeeks, 0}

type listeningDay struct {
	heard time.Duration
	songs []spotify.Track // in play order, including repeats
	top   *spotify.Track  // highest-ranked song, shared by all calendar views
}

// stats are the plays of a span added up: how long and how many, and the
// songs, artists and albums played most, the most first.
type stats struct {
	today   time.Time // local calendar dates use UTC midnight as a date key
	first   time.Time // earliest day on record, even outside this span
	days    map[time.Time]*listeningDay
	heard   time.Duration
	plays   int
	songs   []spotify.Track
	artists []spotify.ArtistCard
	albums  []spotify.Playlist
}

// statsFor puts the file's plays in order and shares each day's songs
// across spans. A song running past midnight belongs to its starting day.
func statsFor(plays []playNote, now time.Time) []stats {
	// Some zones skip local midnight. Read the local date first, then
	// keep its fields in UTC so adding days never skips or repeats a date.
	dayOf := func(t time.Time) time.Time {
		y, m, d := t.In(now.Location()).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	today := dayOf(now)
	// Don't let a missing date extend the calendar back to year one or
	// count a play for a future day that the calendar cannot show.
	plays = slices.DeleteFunc(plays, func(n playNote) bool {
		return n.At.IsZero() || dayOf(n.At).After(today)
	})
	first := today
	days := make(map[time.Time]*listeningDay)
	// Writes run in the background and may reach the file out of order.
	byTime := func(a, b playNote) int { return a.At.Compare(b.At) }
	if !slices.IsSortedFunc(plays, byTime) {
		slices.SortStableFunc(plays, byTime)
	}
	counts := playCounts{}
	for i := 0; i < len(plays); {
		date := dayOf(plays[i].At)
		if i == 0 {
			first = date
		}
		start := i
		i++
		for i < len(plays) && dayOf(plays[i].At) == date {
			i++
		}
		days[date] = tallyDay(plays[start:i], counts)
	}
	of := make([]stats, len(statsSpans))
	for i, span := range statsSpans {
		inSpan, spanDays := plays, days
		if span > 0 {
			since := today.AddDate(0, 0, 1-span)
			start, _ := slices.BinarySearchFunc(plays, since, func(n playNote, date time.Time) int {
				return dayOf(n.At).Compare(date)
			})
			inSpan = plays[start:]
			spanDays = make(map[time.Time]*listeningDay)
			for day, d := range days {
				if !day.Before(since) {
					spanDays[day] = d
				}
			}
		}
		s := tally(inSpan)
		s.first, s.today, s.days = first, today, spanDays
		of[i] = s
	}
	return of
}

// maxTopSongs and maxTop are how many songs, and artists and albums, the
// stats list.
const (
	maxTopSongs = 50
	maxTop      = 12
)

type playCount struct {
	key   string
	plays int
	heard time.Duration
	last  time.Time
	first int // the play that names it
}

type playCounts map[string]*playCount

func (m playCounts) add(key string, n *playNote, i int) {
	if key == "" {
		return
	}
	c := m[key]
	if c == nil {
		c = &playCount{key: key, first: i}
		m[key] = c
	}
	c.plays++
	c.heard += n.Heard
	if n.At.After(c.last) {
		c.last, c.first = n.At, i
	}
}

func comparePlays(x, y *playCount) int {
	return cmp.Or(cmp.Compare(y.plays, x.plays), cmp.Compare(y.heard, x.heard), y.last.Compare(x.last), cmp.Compare(x.key, y.key))
}

// tallyDay reuses the counts across days and needs only the winner,
// not a sorted list. Keep the songs themselves in playback order.
func tallyDay(plays []playNote, counts playCounts) *listeningDay {
	d := &listeningDay{songs: make([]spotify.Track, len(plays))}
	if len(plays) == 1 {
		d.heard, d.songs[0] = plays[0].Heard, plays[0].Track
		d.top = &d.songs[0]
		return d
	}
	clear(counts)
	for i := range plays {
		d.heard += plays[i].Heard
		d.songs[i] = plays[i].Track
		counts.add(d.songs[i].ID, &plays[i], i)
	}
	var best *playCount
	for _, c := range counts {
		if best == nil || comparePlays(c, best) < 0 {
			best = c
		}
	}
	if best == nil {
		return d
	}
	// A Connect play can lack credits or artwork. Use another play of
	// the same song when available, never a different song with a cover.
	d.top = &d.songs[best.first]
	if best.plays > 1 && (d.top.Unnamed() || d.top.Album.PicURL == "") {
		for i := len(d.songs) - 1; i >= 0; i-- {
			tr := &d.songs[i]
			if tr.ID != best.key || tr.Unnamed() {
				continue
			}
			if tr.Album.PicURL != "" {
				d.top = tr
				break
			}
			if d.top.Unnamed() {
				d.top = tr
			}
		}
	}
	return d
}

// tally adds up a span's plays: each song, each of its artists and
// its album counted once a play. Those played as often go by how long they
// were heard, then by which was played last.
func tally(plays []playNote) stats {
	var s stats
	songs, artists, albums := playCounts{}, playCounts{}, playCounts{}
	for i := range plays {
		n := &plays[i]
		s.heard += n.Heard
		s.plays++
		songs.add(n.Track.ID, n, i)
		for _, ar := range n.Track.Artists {
			if ar.ID != "" {
				// Connect names some by URI, the catalogue by ID.
				artists.add(artistURI(ar.ID), n, i)
			}
		}
		albums.add(n.Track.Album.ID, n, i)
	}
	top := func(m playCounts, most int) []*playCount {
		all := make([]*playCount, 0, len(m))
		for _, c := range m {
			all = append(all, c)
		}
		slices.SortFunc(all, comparePlays)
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
