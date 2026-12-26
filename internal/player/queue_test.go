package player

import (
	"slices"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// played returns the IDs of p's queue in the order it plays them.
func played(p *Player) []string {
	order, _ := p.PlayOrder()
	ids := make([]string, len(order))
	for i, k := range order {
		ids[i] = p.Queue()[k].ID
	}
	return ids
}

// A song to play next goes right after the one playing, a queued one moved
// there; the one playing stays where it is.
func TestPlayNext(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}})
	p.at, p.track = 1, &p.queue[1]
	p.PlayNext(spotify.Track{ID: "9"})
	if got := played(p); !slices.Equal(got, []string{"1", "2", "9", "3", "4"}) {
		t.Fatalf("after a new song: %v", got)
	}
	p.PlayNext(spotify.Track{ID: "1"})
	if got := played(p); !slices.Equal(got, []string{"2", "1", "9", "3", "4"}) || p.Current().ID != "2" {
		t.Fatalf("after one played before: %v, playing %s", got, p.Current().ID)
	}
	p.PlayNext(spotify.Track{ID: "4"})
	p.PlayNext(spotify.Track{ID: "2"})
	if got := played(p); !slices.Equal(got, []string{"2", "4", "1", "9", "3"}) || len(p.Queue()) != 5 {
		t.Fatalf("after one later and the one playing: %v, queue of %d", got, len(p.Queue()))
	}
}

// A song added to the queue plays last, and only once.
func TestAddToQueue(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}})
	if !p.AddToQueue(spotify.Track{ID: "9"}) || p.AddToQueue(spotify.Track{ID: "2"}) {
		t.Fatal("added a queued song, or not a new one")
	}
	if got := played(p); !slices.Equal(got, []string{"1", "2", "9"}) {
		t.Fatalf("queue %v", got)
	}
}

// An episode's audio is asked for by its own URI, not a track's.
func TestEpisodeResolvesByItsURI(t *testing.T) {
	got := make(chan string, 1)
	real := resolve
	resolve = func(uri string) (*spotify.Media, error) { got <- uri; return nil, spotify.ErrNotFound }
	defer func() { resolve = real }()
	p := New(func(func()) {})
	p.PlayQueue([]spotify.Track{{ID: "e1", Episode: true}}, 0)
	select {
	case uri := <-got:
		if uri != "spotify:episode:e1" {
			t.Errorf("asked for %s", uri)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not asked")
	}
}

// MoveInQueue moves songs that are to come, only: the one playing and those
// played stay, nothing goes before the one next, and a move that changes
// nothing, or that Spotify Connect holds, reports so.
func TestMoveInQueue(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5"}, {ID: "6"}})
	p.at, p.track = 1, &p.queue[1]
	for _, c := range []struct {
		from  []int
		to    int
		moved bool
		want  []string
	}{
		{[]int{4}, 2, true, []string{"1", "2", "5", "3", "4", "6"}},     // one up
		{[]int{0, 1}, 5, false, []string{"1", "2", "5", "3", "4", "6"}}, // played and playing stay
		{[]int{2, 3}, 6, true, []string{"1", "2", "4", "6", "5", "3"}},  // two, to the end
		{[]int{5}, 0, true, []string{"1", "2", "3", "4", "6", "5"}},     // before the playing: right after it
		{[]int{2}, 2, false, []string{"1", "2", "3", "4", "6", "5"}},    // where it is
	} {
		if got := p.MoveInQueue(c.from, c.to); got != c.moved || !slices.Equal(played(p), c.want) {
			t.Fatalf("MoveInQueue(%v, %d) = %v, queue %v, want %v, %v", c.from, c.to, got, played(p), c.moved, c.want)
		}
		if p.Current().ID != "2" {
			t.Fatalf("after MoveInQueue(%v, %d) playing %s", c.from, c.to, p.Current().ID)
		}
	}
	p.Control = func(action string, _ any) bool { return action == "reorder" }
	if p.MoveInQueue([]int{5}, 2) || !slices.Equal(played(p), []string{"1", "2", "3", "4", "6", "5"}) {
		t.Errorf("moved the queue Spotify holds: %v", played(p))
	}
}

// A move in a radio's queue stays as the radio adds songs to its end, and
// with shuffle on the songs move in the order they play, not the queue's.
func TestMoveInQueueStaysAsTheRadioFeeds(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}})
	p.at, p.track = 0, &p.queue[0]
	var more func([]spotify.Track)
	p.AttachRadio("r", func(got func([]spotify.Track)) { more = got })
	p.MoveInQueue([]int{3}, 1)
	p.at = 2
	p.refill()
	if more == nil {
		t.Fatal("the radio was not asked for more")
	}
	more([]spotify.Track{{ID: "5"}, {ID: "6"}})
	if got, want := played(p), []string{"1", "4", "2", "3", "5", "6"}; !slices.Equal(got, want) {
		t.Errorf("after the radio fed: %v, want %v", got, want)
	}

	p.order = []int{0, 2, 1, 3, 4, 5} // shuffled: 1 3 2 4 5 6
	p.at = 0
	p.MoveInQueue([]int{2}, 1)
	if got, want := played(p), []string{"1", "2", "3", "4", "5", "6"}; !slices.Equal(got, want) {
		t.Errorf("shuffled, moving the third song up: %v, want %v", got, want)
	}
}
