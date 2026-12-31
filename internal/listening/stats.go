// Package listening counts local playback and groups it by civil date.
package listening

import (
	"cmp"
	"crypto/rand"
	"net/url"
	"slices"
	"strings"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

// A Note follows one local listen until it ends. A seek or a retry
// can stop and restart its clock without changing its identity.
type Note struct {
	ID, Account string
	At, EndedAt time.Time
	Heard       time.Duration
	Track       spotify.Track
	history.Origin
	history.Stamp
}

// Begin assigns an identity on the first sound, never on a cue or a retry.
func (n *Note) Begin(account string, stamp history.Stamp) bool {
	if n.ID != "" || n.Track.Episode {
		return false
	}
	n.ID, n.Account, n.Stamp = rand.Text(), account, stamp
	return true
}

func (n Note) Play() history.Play {
	return history.LocalPlay(n.ID, n.Account, n.At, n.EndedAt, n.Heard, n.Track, n.Origin)
}

// Hear tells the clock what plays at now: tr, nil for nothing, sounding or
// not. It returns the song before, if another plays now and it was heard
// long enough to count. A podcast's episode is no song, and never counts.
func (n *Note) Hear(since *time.Time, now time.Time, tr *spotify.Track, sounding bool) (Note, bool) {
	if !since.IsZero() {
		n.Heard += now.Sub(*since)
		n.EndedAt = now
		*since = time.Time{}
	}
	var done Note
	ended := false
	if tr == nil || tr.ID != n.Track.ID {
		done, ended = *n, n.Track.ID != "" && !n.Track.Episode && history.Counts(n.Heard.Milliseconds(), n.Track.Duration)
		*n = Note{}
	}
	if tr != nil {
		// Connect may name the artist later, or give just the URI on
		// handoff. Keep what we already know about this song.
		prev := n.Track
		n.Track = *tr
		n.Track.Duration = cmp.Or(tr.Duration, prev.Duration)
		n.Track.Name = cmp.Or(tr.Name, prev.Name)
		n.Track.LinkedFrom = cmp.Or(tr.LinkedFrom, prev.LinkedFrom)
		if len(tr.Artists) == 0 {
			n.Track.Artists = prev.Artists
		}
		if tr.Album == (spotify.Album{}) {
			n.Track.Album = prev.Album
		}
		n.Track.UID, n.Track.Queued = "", false
		if sounding {
			if n.At.IsZero() {
				n.At = now
			}
			*since = now
		}
	}
	return done, ended
}

// The six-month span and the visible part of a year cover the same weeks.
const CalendarWeeks = 26

// Spans counts calendar days including today, or zero for all time.
var Spans = [...]int{28, 7 * CalendarWeeks, 0}

// An Entry projects one qualifying row without retaining the full
// archive or any live recorder state.
type Entry struct {
	At    time.Time
	Heard time.Duration
	Track spotify.Track
	ByEnd bool
}

type Day struct {
	Heard time.Duration
	Songs []spotify.Track // in play order, including repeats
	ByEnd []bool          // same row order, true for plays dated by their end
	Top   *spotify.Track  // highest-ranked song, shared by all calendar views
}

// Stats are the plays of a span added up: how long and how many, and the
// songs, artists and albums played most, the most first.
type Stats struct {
	Today   time.Time // local calendar dates use UTC midnight as a date key
	First   time.Time // earliest day on record, even outside this span
	Days    map[time.Time]*Day
	Heard   time.Duration
	Plays   int
	Songs   []spotify.Track
	Artists []spotify.ArtistCard
	Albums  []spotify.Playlist
}

// ReadPlays has already merged the sources and ordered ties. Use its
// date basis even when we only know a song's end or the original legacy cue.
func Entries(rows []history.Play) []Entry {
	plays := make([]Entry, 0, len(rows))
	for i := range rows {
		p := &rows[i]
		if p.Counts() {
			tr := p.Track()
			// Opening a calendar must not fetch arbitrary URLs embedded
			// in a restored archive. Keep the original record untouched.
			if p.MySpotify.ImportBatchID != "" && tr.Album.PicURL != "" {
				u, err := url.Parse(tr.Album.PicURL)
				if err != nil || u.Scheme != "https" || u.User != nil ||
					!strings.HasSuffix(u.Host, ".scdn.co") && !strings.HasSuffix(u.Host, ".spotifycdn.com") {
					tr.Album.PicURL = ""
				}
			}
			at, basis := p.DateBasis()
			plays = append(plays, Entry{At: at, Heard: p.Heard(), Track: tr, ByEnd: basis == "ts"})
		}
	}
	return plays
}

// The UTC value is a key for the local date, even in zones that skip midnight.
func Date(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Calendar shares each day's listens across spans.
func Calendar(plays []Entry, now time.Time) []Stats {
	dayOf := func(t time.Time) time.Time {
		return Date(t.In(now.Location()))
	}
	today := dayOf(now)
	// Don't let a missing date extend the calendar back to year one or
	// count a play for a future day that the calendar cannot show.
	plays = slices.DeleteFunc(plays, func(n Entry) bool {
		return n.At.IsZero() || dayOf(n.At).After(today)
	})
	first := today
	days := make(map[time.Time]*Day)
	// A clock change can cross back into yesterday. Group by civil
	// date first so the two parts of the day don't overwrite each other.
	byDay := func(a, b Entry) int {
		return cmp.Or(dayOf(a.At).Compare(dayOf(b.At)), a.At.Compare(b.At))
	}
	if !slices.IsSortedFunc(plays, byDay) {
		slices.SortStableFunc(plays, byDay)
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
	of := make([]Stats, len(Spans))
	for i, span := range Spans {
		inSpan, spanDays := plays, days
		if span > 0 {
			since := today.AddDate(0, 0, 1-span)
			start, _ := slices.BinarySearchFunc(plays, since, func(n Entry, date time.Time) int {
				return dayOf(n.At).Compare(date)
			})
			inSpan = plays[start:]
			spanDays = make(map[time.Time]*Day)
			for day, d := range days {
				if !day.Before(since) {
					spanDays[day] = d
				}
			}
		}
		s := tally(inSpan)
		s.First, s.Today, s.Days = first, today, spanDays
		of[i] = s
	}
	return of
}

// MaxTopSongs and maxTop are how many songs, and artists and albums, the
// stats list.
const (
	MaxTopSongs = 50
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

func (m playCounts) add(key string, n *Entry, i int) {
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
func tallyDay(plays []Entry, counts playCounts) *Day {
	d := &Day{Songs: make([]spotify.Track, len(plays)), ByEnd: make([]bool, len(plays))}
	clear(counts)
	for i := range plays {
		d.Heard += plays[i].Heard
		d.Songs[i], d.ByEnd[i] = plays[i].Track, plays[i].ByEnd
		counts.add(d.Songs[i].ID, &plays[i], i)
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
	d.Top = &d.Songs[best.first]
	if best.plays > 1 && (d.Top.Unnamed() || d.Top.Album.PicURL == "") {
		for i := len(d.Songs) - 1; i >= 0; i-- {
			tr := &d.Songs[i]
			if tr.ID != best.key || tr.Unnamed() {
				continue
			}
			if tr.Album.PicURL != "" {
				d.Top = tr
				break
			}
			if d.Top.Unnamed() {
				d.Top = tr
			}
		}
	}
	return d
}

// tally adds up a span's plays: each song, each of its artists and
// its album counted once a play. Those played as often go by how long they
// were heard, then by which was played last.
func tally(plays []Entry) Stats {
	var s Stats
	songs, artists, albums := playCounts{}, playCounts{}, playCounts{}
	for i := range plays {
		n := &plays[i]
		s.Heard += n.Heard
		s.Plays++
		if n.Track.ID == "" {
			continue
		}
		songs.add(n.Track.ID, n, i)
		for _, ar := range n.Track.Artists {
			if ar.ID != "" {
				// Connect names some by URI, the catalogue by ID.
				artists.add(ArtistURI(ar.ID), n, i)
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
	for _, c := range top(songs, MaxTopSongs) {
		s.Songs = append(s.Songs, plays[c.first].Track)
	}
	for _, c := range top(artists, maxTop) {
		for _, ar := range plays[c.first].Track.Artists {
			if ar.ID != "" && ArtistURI(ar.ID) == c.key {
				s.Artists = append(s.Artists, spotify.ArtistCard{ID: c.key, Name: ar.Name})
				break
			}
		}
	}
	for _, c := range top(albums, maxTop) {
		al := plays[c.first].Track.Album
		s.Albums = append(s.Albums, spotify.Playlist{ID: al.ID, Name: al.Name, CoverURL: al.PicURL, Artists: plays[c.first].Track.Artists})
	}
	return s
}

// ArtistURI is the URI of the artist id names: a track's artists carry
// their base62 ID, cards their URI.
func ArtistURI(id string) string {
	if strings.HasPrefix(id, "spotify:") {
		return id
	}
	return "spotify:artist:" + id
}
