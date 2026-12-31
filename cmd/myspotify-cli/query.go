package main

import (
	"strings"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

type query struct {
	from, to            bound
	kind, artist, track string
	limit               int
}

// Store a calendar date as a UTC label. Local midnight can be skipped
// or repeated, so compare the local year, month and day of each event.
type bound struct {
	time.Time
	dateOnly bool
}

func (b bound) after(at time.Time) bool {
	if b.dateOnly {
		y, m, d := at.Local().Date()
		at = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return at.Before(b.Time)
}

func (b bound) before(end bound) bool {
	if b.dateOnly && !end.dateOnly {
		// A rollback can cross midnight. The start day might have
		// occurred just before the change and then disappeared again.
		last := end.Add(-time.Nanosecond).Local()
		if !b.after(last) {
			return true
		}
		start, _ := last.ZoneBounds()
		return !start.IsZero() && !b.after(start.Add(-time.Nanosecond))
	}
	if !b.dateOnly && end.dateOnly {
		if end.after(b.Time) {
			return true
		}
		_, next := b.Local().ZoneBounds()
		return !next.IsZero() && end.after(next)
	}
	return b.Time.Before(end.Time)
}

func contains(name, part string) bool {
	return part == "" || strings.Contains(strings.ToLower(name), strings.ToLower(part))
}

func (q query) song(name string, artists []spotify.Artist, legacy string) bool {
	if !contains(name, q.track) {
		return false
	}
	if contains(legacy, q.artist) {
		return true
	}
	for _, ar := range artists {
		if contains(ar.Name, q.artist) {
			return true
		}
	}
	return false
}

func (q query) matches(row history.Record) bool {
	at := row.OccurredAt()
	if q.from.after(at) || (!q.to.IsZero() && !q.to.after(at)) {
		return false
	}
	switch r := row.(type) {
	case history.Play:
		if q.artist == "" {
			return q.kind != "action" && contains(r.TrackName, q.track)
		}
		return q.kind != "action" && q.song(r.TrackName, r.Track().Artists, "")
	case history.Action:
		if q.kind == "play" {
			return false
		}
		if q.artist == "" && q.track == "" {
			return true
		}
		// Both filters must match the same song in a multi-track playlist edit.
		for _, tr := range r.Tracks {
			if q.song(tr.Name, tr.Artists, tr.Artist) {
				return true
			}
		}
		if strings.HasPrefix(r.Event, "artist_") {
			return q.track == "" && contains(r.Name, q.artist)
		}
		if len(r.Tracks) == 0 && (strings.HasPrefix(r.Event, "track_") || strings.HasPrefix(r.Event, "repeat_")) {
			return q.artist == "" && contains(r.Name, q.track)
		}
	}
	return false
}
