package app

import (
	"cmp"
	"log"
	"slices"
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
	a.resetStats()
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
