package player

import (
	"errors"
	"testing"

	"vinyl/internal/spotify"
)

// A shorter Connect machine slice (two states) or lagging cluster snapshot
// must never truncate a playlist's remaining tracks.
func TestConnectQueueNeverShrinksRemainingTracks(t *testing.T) {
	defer func(old func(string) (*spotify.Media, error)) { resolve = old }(resolve)
	resolve = func(string) (*spotify.Media, error) { return nil, errors.New("offline") }

	p := New(func(func()) {})
	tracks := make([]spotify.Track, 12)
	for i := range tracks {
		tracks[i] = spotify.Track{ID: string(rune('a' + i)), Name: "Track"}
	}
	p.Cue(tracks)
	p.at = 5
	p.track = &p.queue[p.order[5]]

	// Candidate from a two-state machine starting at current track: only 2.
	small := []spotify.Track{tracks[p.order[5]], tracks[p.order[5]+1]}
	p.ConnectQueue(small, false)
	if len(p.Queue()) != 12 {
		t.Fatalf("shorter machine queue cut playlist to %d tracks, want 12", len(p.Queue()))
	}

	// Richer cluster slice (20 tracks from current onward) replaces what is to
	// come, the five played before kept for Prev.
	bigger := make([]spotify.Track, 20)
	for i := range bigger {
		bigger[i] = spotify.Track{ID: string(rune('A' + i)), Name: "C"}
	}
	bigger[0] = tracks[p.order[5]]
	p.ConnectQueue(bigger, false)
	if len(p.Queue()) != 25 || p.at != 5 || p.Current().ID != tracks[5].ID {
		t.Fatalf("richer cluster queue not applied cleanly: len=%d at=%d cur=%s", len(p.Queue()), p.at, p.Current().ID)
	}
	// A later two-state report can still not cut it back to two.
	p.ConnectQueue([]spotify.Track{bigger[0], bigger[1]}, false)
	if len(p.Queue()) != 25 {
		t.Fatalf("later small report cut cluster queue to %d tracks", len(p.Queue()))
	}
}

// A candidate list that contains the current track further down is placed
// at that position without moving p.track to another song.
func TestConnectQueueLocatesCurrentTrackPosition(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "cur"}})
	cand := []spotify.Track{{ID: "prev"}, {ID: "cur"}, {ID: "next1"}, {ID: "next2"}}
	// Candidate has 3 tracks after current (3 remaining incl. current) vs current 1: applies.
	p.ConnectQueue(cand, false)
	order, at := p.PlayOrder()
	if len(p.Queue()) != 4 || at != 1 || order[at] != 1 || p.Current().ID != "cur" {
		t.Fatalf("pos mismatch: len=%d at=%d cur=%s", len(p.Queue()), at, p.Current().ID)
	}
}
