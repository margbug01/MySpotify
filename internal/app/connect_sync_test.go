package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"vinyl/internal/connect"

	"vinyl/internal/spotify"
)

// localConnectApp plays song 0 of ids on this computer, Spotify's machine
// holding it and the one after; sent are the commands Spotify gets.
func localConnectApp(t *testing.T, ids ...string) (a *app, sent *[]capturedConnectCmd) {
	t.Helper()
	sent = captureConnectCommands(t)
	a = testConnectApp(t)
	deviceSnapshot(a, "local", true)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	json.Unmarshal([]byte(replaceState(ids[:min(len(ids), 2)]...)), &struct {
		Machine *spotify.ConnectMachine `json:"state_machine"`
	}{&a.connect.Machine})
	queue := make([]spotify.Track, len(ids))
	for i, id := range ids {
		queue[i] = spotify.Track{ID: id, Name: id, Duration: 200000}
	}
	a.pl.Cue(queue)
	a.pl.Hold(time.Second)
	return a, sent
}

// replaceState is Spotify putting this computer on the first of ids, its
// machine holding them all.
func replaceState(ids ...string) string {
	var states, tracks []string
	for i, id := range ids {
		next := ""
		if i+1 < len(ids) {
			next = fmt.Sprintf(`,"transitions":{"advance":{"state_index":%d}}`, i+1)
		}
		states = append(states, fmt.Sprintf(`{"state_id":"s-%s","track":%d%s}`, id, i, next))
		tracks = append(tracks, fmt.Sprintf(`{"metadata":{"uri":"spotify:track:%s"}}`, id))
	}
	return `{"type":"replace_state","state_ref":{"state_index":0},"state_machine":{"state_machine_id":"m-` + ids[0] + `","states":[` +
		strings.Join(states, ",") + `],"tracks":[` + strings.Join(tracks, ",") + `]}}`
}

func command(a *app, data string) {
	a.controller().Event(spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(data)})
}

// clusterLists has Spotify's cluster list the queue ids, the first playing on the
// device active.
func clusterLists(a *app, active string, shuffle bool, ids ...string) {
	var next []string
	for _, id := range ids[1:] {
		next = append(next, fmt.Sprintf(`{"uri":"spotify:track:%s","uid":"u-%s","metadata":{"title":%q,"artist_name":"A"}}`, id, id, id))
	}
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(fmt.Sprintf(
		`{"active_device_id":%q,"player_state":{"is_playing":true,"options":{"shuffling_context":%t},"track":{"uri":"spotify:track:%s","metadata":{"title":%q,"artist_name":"A"}},"next_tracks":[%s]}}`,
		active, shuffle, ids[0], ids[0], strings.Join(next, ",")))})
}

// playOrder is the queue in the order it plays, the song playing in brackets.
func playOrder(a *app) string {
	order, at := a.pl.PlayOrder()
	var ids []string
	for i, k := range order {
		id := a.pl.Queue()[k].ID
		if i == at {
			id = "[" + id + "]"
		}
		ids = append(ids, id)
	}
	return strings.Join(ids, " ")
}

func numbered(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("t%d", i)
	}
	return ids
}

// A song Next went to that Spotify's machine doesn't hold is handed over,
// once: reported as the old state, Spotify went on showing the old song, and
// its answer to the next command put that song back on here.
func TestConnectHandsOverASongItsMachineLacks(t *testing.T) {
	a, sent := localConnectApp(t, "one", "two", "three")
	var reported []any
	old := connect.ReportState
	defer func() { connect.ReportState = old }()
	connect.ReportState = func(_ *spotify.Connect, ref any, _, _ int64, _ float64) error {
		reported = append(reported, ref.(map[string]any)["state_id"])
		return nil
	}
	a.pl.Cue([]spotify.Track{{ID: "two"}, {ID: "three"}})
	a.controller().Report()
	runConnectJobs(t, a)
	if !slices.Equal(reported, []any{"s-two"}) || len(*sent) != 0 {
		t.Fatalf("on the machine's next song: reported %v, sent %v; want its state", reported, *sent)
	}

	a.pl.Cue([]spotify.Track{{ID: "three"}, {ID: "four"}})
	a.pl.Hold(5 * time.Second)
	a.controller().Report()
	a.controller().Report()
	runConnectJobs(t, a)
	if len(reported) != 1 || len(*sent) != 1 || (*sent)[0].endpoint != "play" {
		t.Fatalf("on a song it lacks: reported %v, sent %v; want it handed over once", reported, *sent)
	}
	options := (*sent)[0].extra["options"].(map[string]any)
	if options["seek_to"] != int64(5000) || options["initially_paused"] != false {
		t.Fatalf("handed over with %v, want playing on from 5s", options)
	}

	command(a, replaceState("three", "four"))
	runConnectJobs(t, a)
	if a.pl.Current().ID != "three" || a.pl.Position() < 5*time.Second || reported[len(reported)-1] != "s-three" {
		t.Fatalf("answered: on %s at %v, reported %v", a.pl.Current().ID, a.pl.Position(), reported)
	}
}

// Spotify's answer to a song played here doesn't put it back on once the
// listener has pressed Next, but the same song picked elsewhere later does.
func TestConnectAnswerDoesNotUndoNext(t *testing.T) {
	a, _ := localConnectApp(t, "one")
	a.pl.PlayQueue([]spotify.Track{{ID: "a"}, {ID: "b"}, {ID: "c"}}, 0)
	a.pl.Next()
	command(a, replaceState("a", "b"))
	if got := playOrder(a); got != "a [b] c" {
		t.Fatalf("after the answer: %s, want a [b] c", got)
	}
	command(a, replaceState("a", "b"))
	if a.pl.Current().ID != "a" {
		t.Fatalf("picked on the phone: on %s, want a", a.pl.Current().ID)
	}
}

// A song Spotify plays another of here (relinked) is the same song when its
// state comes back: loaded again, it cost a second licence.
func TestConnectAnswerKnowsARelinkedSong(t *testing.T) {
	a, _ := localConnectApp(t, "asked", "b")
	a.connect.Hand(a.pl.Current()) // as playing it does
	a.pl.Hold(3 * time.Second)
	command(a, strings.Replace(replaceState("played", "b"), `"uri":"spotify:track:played"`, `"uri":"spotify:track:played","linked_from_uri":"spotify:track:asked"`, 1))
	if a.pl.Loading() || a.pl.Position() < 3*time.Second || a.connect.Ref == nil {
		t.Fatalf("relinked song: loading %v at %v, ref %v", a.pl.Loading(), a.pl.Position(), a.connect.Ref)
	}
}

// A song played next plays next in a queue longer than Spotify lists, after
// those queued before it: it was only in Spotify's list, which was dropped as
// shorter, and Next went past it.
func TestConnectQueuedSongPlaysNextInALongQueue(t *testing.T) {
	a, sent := localConnectApp(t, numbered(200)...)
	a.pl.PlayNext(spotify.Track{ID: "x"})
	a.pl.AddToQueue(spotify.Track{ID: "y"})
	runConnectJobs(t, a)
	clusterLists(a, "local", false, append([]string{"t0", "x", "y"}, numbered(80)[1:]...)...)
	if got := playOrder(a); !strings.HasPrefix(got, "[t0] x y t1 t2 ") || len(a.pl.Queue()) != 202 {
		t.Fatalf("queue of %d: %.40s", len(a.pl.Queue()), got)
	}
	if len(*sent) != 2 || (*sent)[0].endpoint != "add_to_queue" {
		t.Fatalf("Spotify was sent %v", *sent)
	}
}

// Shuffle pressed changes what Next plays at once, and pressed off the queue
// goes on as Spotify lists it, even with fewer songs left: the button turned
// and the order stayed.
func TestConnectShuffleReordersTheQueueHere(t *testing.T) {
	a, _ := localConnectApp(t, numbered(60)...)
	before := playOrder(a)
	a.pl.ToggleShuffle()
	if got := playOrder(a); got == before || !strings.HasPrefix(got, "[t0] ") {
		t.Fatalf("shuffled: %.40s", got)
	}
	took(a)
	clusterLists(a, "local", true, "t0", "t9", "t5")
	if got := playOrder(a); got != "[t0] t9 t5" {
		t.Fatalf("Spotify's order: %.40s", got)
	}
	a.pl.ToggleShuffle()
	clusterLists(a, "local", true, "t0", "t9") // from before the press
	if got := playOrder(a); got != "[t0] t9 t5" {
		t.Fatalf("a list from before the press took over: %s", got)
	}
	took(a)
	clusterLists(a, "local", false, "t0", "t1")
	if got := playOrder(a); got != "[t0] t1" {
		t.Fatalf("off: %s, want the album's rest", got)
	}
}

// Prev plays the song before after Spotify has listed the queue, which
// starts at the song playing: it went to the last of the queue.
func TestConnectQueueKeepsWhatPlayedBefore(t *testing.T) {
	a, _ := localConnectApp(t, "one")
	a.pl.PlayQueue([]spotify.Track{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}, 2)
	clusterLists(a, "local", false, "c", "d")
	if got := playOrder(a); got != "a b [c] d" {
		t.Fatalf("listed: %s", got)
	}
	a.pl.PrevTrack()
	if a.pl.Current().ID != "b" {
		t.Fatalf("Prev played %s, want b", a.pl.Current().ID)
	}
}

// A song removed from the queue on a phone goes from the queue here too,
// whichever of the two plays.
func TestConnectQueueTakesARemoval(t *testing.T) {
	for _, active := range []string{"phone", "local"} {
		a, _ := localConnectApp(t, "p0", "p1", "p2", "p3")
		clusterLists(a, active, false, "p0", "p1", "p2", "p3")
		clusterLists(a, active, false, "p0", "p1", "p3")
		if got := playOrder(a); got != "[p0] p1 p3" {
			t.Errorf("%s playing: %s", active, got)
		}
	}
}

// The queue can be reordered after Next, and when longer than Spotify lists:
// it said it could not be.
func TestConnectReorderPastTheListedQueue(t *testing.T) {
	a, sent := localConnectApp(t, "t0", "t1", "t2", "t3")
	clusterLists(a, "local", false, "t0", "t1", "t2", "t3")
	a.pl.Next()
	clusterLists(a, "local", false, "t1", "t2", "t3")
	a.pl.MoveInQueue([]int{3}, 2)
	runConnectJobs(t, a)
	if len(*sent) != 1 || (*sent)[0].endpoint != "set_queue" {
		t.Fatalf("after Next, Spotify was sent %v", *sent)
	}
	next := (*sent)[0].extra["next_tracks"].([]spotify.ConnectTrack)
	if len(next) != 2 || next[0].UID != "u-t3" || next[1].UID != "u-t2" {
		t.Fatalf("asked for %v, want t3 before t2", next)
	}

	a, sent = localConnectApp(t, numbered(200)...)
	clusterLists(a, "local", false, numbered(80)...)
	a.pl.MoveInQueue([]int{150}, 1)
	runConnectJobs(t, a)
	if got := playOrder(a); !strings.HasPrefix(got, "[t0] t150 t1 ") || a.toast != "" {
		t.Fatalf("long queue: %.40s, toast %q", got, a.toast)
	}
	if len(*sent) != 1 || (*sent)[0].endpoint != "play" {
		t.Fatalf("Spotify was sent %v, want the queue as it is now", *sent)
	}
}

// A radio's song jumped to before Spotify has listed it keeps the radio.
func TestConnectJumpKeepsTheRadio(t *testing.T) {
	a, _ := localConnectApp(t, "seed")
	a.pl.RadioFrom("radio", []spotify.Track{{ID: "r1"}, {ID: "r2"}, {ID: "r3"}, {ID: "r4"}}, func(func([]spotify.Track)) {})
	a.pl.Jump(2)
	if a.pl.Radio() != "radio" || a.pl.Current().ID != "r2" {
		t.Fatalf("radio %q, on %s", a.pl.Radio(), a.pl.Current().ID)
	}
}
