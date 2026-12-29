package main

import (
	"strings"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

type query struct {
	from, to            time.Time
	kind, artist, track string
	limit               int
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
	if at.Before(q.from) || (!q.to.IsZero() && !at.Before(q.to)) {
		return false
	}
	switch r := row.(type) {
	case history.Play:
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
