package app

import (
	"cmp"
	"log"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

// A playNote follows one local listen until it ends. A seek or a retry
// can stop and restart its clock without changing its identity.
type playNote struct {
	ID, Account string
	At, EndedAt time.Time
	Heard       time.Duration
	Track       spotify.Track
	history.Origin
	history.Stamp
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
		done, ended = h.note, h.note.Track.ID != "" && !h.note.Track.Episode && history.Counts(h.note.Heard.Milliseconds(), h.note.Track.Duration)
		h.note = playNote{}
	}
	if tr != nil {
		// Connect may name the artist later, or give just the URI on
		// handoff. Keep what we already know about this song.
		prev := h.note.Track
		h.note.Track = *tr
		h.note.Track.Duration = cmp.Or(tr.Duration, prev.Duration)
		h.note.Track.Name = cmp.Or(tr.Name, prev.Name)
		h.note.Track.LinkedFrom = cmp.Or(tr.LinkedFrom, prev.LinkedFrom)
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

type historyLog struct {
	history.Log
	local sync.WaitGroup // pending local plays and repeat changes
}

func (a *app) playHistory() *historyLog {
	if a.plays == nil && a.historyDir != "" {
		a.plays = &historyLog{Log: history.Log{Dir: a.historyDir}}
	}
	return a.plays
}

func (a *app) historyAccount() string {
	if a.profile != nil {
		return a.profile.UserID
	}
	return ""
}

func (a *app) notePlay(n playNote) {
	if a.plays == nil || n.Account == "" || n.Expired() {
		return
	}
	a.plays.local.Go(func() {
		p := history.LocalPlay(n.ID, n.Account, n.At, n.EndedAt, n.Heard, n.Track, n.Origin)
		if err := n.Write(p); err != nil {
			log.Printf("plays: %v", err)
			return
		}
		a.post(func() {
			if !n.Expired() && a.historyAccount() == n.Account && a.route.page == pageStats {
				a.loadStats()
			}
		})
	})
}

// A Connect pause can still be in flight at sign-out. A late event from
// that output must not start a listen for the next account.
func (a *app) leaveHistory() {
	if a.profile != nil && a.pl != nil && a.pl.Playing() && !a.isRemote() {
		a.here(func() { a.pl.SetPlaying(false) })
	}
	a.finishPlay()
	if a.connect != nil {
		a.connect.queueChanges = nil
		a.connect.queueGuard = queueGuard{}
	}
	if a.pl != nil && a.pl.ForgetAccountQueue() {
		a.nowPlaying = false
		a.sessionTrack = ""
	}
	a.resetStats()
	a.resetCalendar()
	a.playSource, a.queuedFrom = playSource{}, nil
}

// heardNow follows only local sound. A mirror must never extend or
// resume a play, even when the phone takes over the same song.
func (a *app) heardNow() {
	a.pl.FlushSound()
	a.soundChanged(time.Now(), a.pl.Sounding())
}

func (a *app) soundChanged(at time.Time, sounding bool) {
	if a.isRemote() || a.historyAccount() == "" {
		a.fadeChanged(at, false, true)
		a.listenAt(at, nil, false)
		return
	}
	a.listenAt(at, a.pl.Current(), sounding)
}

func (a *app) beginFade() {
	a.fading = a.hear
	a.hear = hearing{list: a.hear.list}
}

func (a *app) fadeChanged(at time.Time, sounding, done bool) {
	h := &a.fading
	if h.note.ID == "" {
		return
	}
	if !done {
		h.hear(at, &h.note.Track, sounding)
		return
	}
	if n, ok := h.hear(at, nil, false); ok {
		a.notePlay(n)
	}
	*h = hearing{}
}

// The six-month span and the visible part of a year cover the same weeks.
const calendarWeeks = 26

// statsSpans counts calendar days including today, or zero for all time.
var statsSpans = [...]int{28, 7 * calendarWeeks, 0}

// A statsPlay projects one qualifying row without retaining the full
// archive or any live recorder state.
type statsPlay struct {
	At    time.Time
	Heard time.Duration
	Track spotify.Track
	byEnd bool
}

type listeningDay struct {
	heard time.Duration
	songs []spotify.Track // in play order, including repeats
	byEnd []bool          // same row order, true for plays dated by their end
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

// ReadPlays has already merged the sources and ordered ties. Use its
// date basis even when we only know a song's end or the original legacy cue.
func statsFor(rows []history.Play, now time.Time) []stats {
	plays := make([]statsPlay, 0, len(rows))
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
			plays = append(plays, statsPlay{At: at, Heard: p.Heard(), Track: tr, byEnd: basis == "ts"})
		}
	}
	return calendarStats(plays, now)
}

// The UTC value is a key for the local date, even in zones that skip midnight.
func calendarDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// calendarStats shares each day's listens across spans.
func calendarStats(plays []statsPlay, now time.Time) []stats {
	dayOf := func(t time.Time) time.Time {
		return calendarDate(t.In(now.Location()))
	}
	today := dayOf(now)
	// Don't let a missing date extend the calendar back to year one or
	// count a play for a future day that the calendar cannot show.
	plays = slices.DeleteFunc(plays, func(n statsPlay) bool {
		return n.At.IsZero() || dayOf(n.At).After(today)
	})
	first := today
	days := make(map[time.Time]*listeningDay)
	// A clock change can cross back into yesterday. Group by civil
	// date first so the two parts of the day don't overwrite each other.
	byDay := func(a, b statsPlay) int {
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
	of := make([]stats, len(statsSpans))
	for i, span := range statsSpans {
		inSpan, spanDays := plays, days
		if span > 0 {
			since := today.AddDate(0, 0, 1-span)
			start, _ := slices.BinarySearchFunc(plays, since, func(n statsPlay, date time.Time) int {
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

func (m playCounts) add(key string, n *statsPlay, i int) {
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
func tallyDay(plays []statsPlay, counts playCounts) *listeningDay {
	d := &listeningDay{songs: make([]spotify.Track, len(plays)), byEnd: make([]bool, len(plays))}
	clear(counts)
	for i := range plays {
		d.heard += plays[i].Heard
		d.songs[i], d.byEnd[i] = plays[i].Track, plays[i].byEnd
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
func tally(plays []statsPlay) stats {
	var s stats
	songs, artists, albums := playCounts{}, playCounts{}, playCounts{}
	for i := range plays {
		n := &plays[i]
		s.heard += n.Heard
		s.plays++
		if n.Track.ID == "" {
			continue
		}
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
