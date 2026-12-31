package app

import (
	"log"
	"sync"
	"time"

	"vinyl/internal/history"
	listens "vinyl/internal/listening"
	"vinyl/internal/spotify"
)

type playNote = listens.Note

// hearing is the song playing here and how long it was heard, which is
// noted once another song plays.
type hearing struct {
	note  playNote
	since time.Time    // when it last began to sound, zero while it does not
	list  *playRequest // local list that survives songs inserted into its queue
}

func (h *hearing) hear(now time.Time, tr *spotify.Track, sounding bool) (playNote, bool) {
	return h.note.Hear(&h.since, now, tr, sounding)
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
		if err := n.Write(n.Play()); err != nil {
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
		a.controller().Here(func() { a.pl.SetPlaying(false) })
	}
	a.finishPlay()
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

const calendarWeeks = listens.CalendarWeeks
const maxTopSongs = listens.MaxTopSongs

var statsSpans = listens.Spans

type statsPlay = listens.Entry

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

func calendarDate(t time.Time) time.Time { return listens.Date(t) }

func statsFor(rows []history.Play, now time.Time) []stats {
	return calendarStats(listens.Entries(rows), now)
}

func calendarStats(plays []statsPlay, now time.Time) []stats {
	spans := listens.Calendar(plays, now)
	// Keep one view model per day, shared by all three spans.
	out := make([]stats, len(spans))
	all := make(map[time.Time]*listeningDay)
	for i, s := range spans {
		days := make(map[time.Time]*listeningDay, len(s.Days))
		for date, d := range s.Days {
			if all[date] == nil {
				all[date] = &listeningDay{d.Heard, d.Songs, d.ByEnd, d.Top}
			}
			days[date] = all[date]
		}
		out[i] = stats{s.Today, s.First, days, s.Heard, s.Plays, s.Songs, s.Artists, s.Albums}
	}
	return out
}
