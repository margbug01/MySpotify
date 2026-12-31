package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"vinyl/internal/connect"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Played through Connect, a move in the queue is not made here: Spotify is
// given the queue as the cluster has it with the move made (set_queue), its
// hidden repeats and delimiters left out, and the revision it knows the
// queue by, so that every device shows the new order.
func TestConnectReorderAsksSpotifyForTheQueue(t *testing.T) {
	defer func(old func(*spotify.Connect, string, string, map[string]any) error) { connect.Command = old }(connect.Command)
	var endpoint string
	var body map[string]any
	connect.Command = func(_ *spotify.Connect, _, e string, extra map[string]any) error {
		endpoint, body = e, extra
		return nil
	}
	a := testConnectApp(t)
	machine := `{"state_machine_id":"m","states":[{"state_id":"s1","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:one","name":"One"}}]}`
	json.Unmarshal([]byte(machine), &a.connect.Machine)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	track := func(n, uid, extra string) string {
		return `{"uri":"spotify:track:` + n + `","uid":"` + uid + `","provider":"context","metadata":{"title":"` + n + `"` + extra + `}}`
	}
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","player_state":{"duration":"200000","queue_revision":"16363869724992764184",` +
		`"track":` + track("one", "u1", "") + `,` +
		`"prev_tracks":[` + track("zero", "u0", "") + `],` +
		`"next_tracks":[{"uri":"spotify:delimiter","uid":"d0","metadata":{"hidden":"true"}},` + track("two", "u2", "") + `,` + track("three", "u3", "") + `,` + track("four", "u4", "") + `,` + track("one", "u1", `,"hidden":"true"`) + `]}}`)})
	a.controller().Event(spotify.ConnectEvent{Kind: "report", Data: json.RawMessage(`{"updated_state_ref":{"state_index":0},"state_machine":` + machine + `}`)})
	if got := len(a.pl.Queue()); got != 4 {
		t.Fatalf("the queue shown holds %d songs, want the cluster's 4", got)
	}

	if a.pl.MoveInQueue([]int{3}, 1) {
		t.Error("moved the queue here, which Spotify holds")
	}
	if len(a.connect.Jobs) != 1 {
		t.Fatalf("the move asked Spotify %d times", len(a.connect.Jobs))
	}
	if err := (<-a.connect.Jobs)(); err != nil {
		t.Fatal(err)
	}
	if endpoint != "set_queue" {
		t.Fatalf("asked %q, want set_queue", endpoint)
	}
	var uris []string
	for _, tr := range body["next_tracks"].([]spotify.ConnectTrack) {
		uris = append(uris, tr.UID+"/"+tr.Provider)
	}
	if want := []string{"d0/", "u4/context", "u2/context", "u3/context", "u1/context"}; !slices.Equal(uris, want) {
		t.Errorf("next tracks %v, want %v", uris, want)
	}
	if prev := body["prev_tracks"].([]spotify.ConnectTrack); len(prev) != 1 || prev[0].UID != "u0" {
		t.Errorf("previous tracks %v, want the one that played", prev)
	}
	if body["queue_revision"] != "16363869724992764184" {
		t.Errorf("revision %v", body["queue_revision"])
	}
	if id := body["logging_params"].(map[string]any)["command_id"]; len(id.(string)) != 32 {
		t.Errorf("command id %v", id)
	}

	// A move that leaves the queue as it is asks for nothing.
	a.pl.MoveInQueue([]int{1}, 1)
	if len(a.connect.Jobs) != 0 {
		t.Error("a move to where the song is asked Spotify")
	}

	// Turned down, as when another device changed the queue and the
	// revision is stale, the move is not asked again: the queue stays
	// Spotify's, and the listener can try again on the new one.
	asked := 0
	connect.Command = func(*spotify.Connect, string, string, map[string]any) error {
		asked++
		return errors.New("409 Conflict")
	}
	a.pl.MoveInQueue([]int{3}, 1)
	for len(a.connect.Jobs) > 0 {
		(<-a.connect.Jobs)()
	}
	if asked != 1 {
		t.Errorf("a refused move was asked %d times", asked)
	}
	if order, _ := a.pl.PlayOrder(); len(order) != 4 || a.pl.Queue()[order[1]].URI() != "spotify:track:two" {
		t.Errorf("a refused move changed the queue here")
	}
}

// As in the web player, a song of the playlist moved up among the queued
// songs is queued itself (provider queue, is_queued, uid and metadata kept),
// one moved to just after them stays the playlist's, and a queued song
// moved down among the playlist's stays queued.
func TestConnectReorderBetweenQueueAndContext(t *testing.T) {
	var cluster spotify.ConnectCluster
	json.Unmarshal([]byte(`{"player_state":{"queue_revision":"7","next_tracks":[`+
		`{"uri":"spotify:track:q","uid":"q0","provider":"queue","metadata":{"is_queued":"true"}},`+
		`{"uri":"spotify:track:a","uid":"ua","provider":"context","metadata":{"title":"a"}},`+
		`{"uri":"spotify:track:b","uid":"ub","provider":"context","metadata":{"title":"b"}}]}}`), &cluster)
	queue := []spotify.Track{{ID: "now"}, {ID: "q"}, {ID: "a"}, {ID: "b"}}
	order := []int{0, 1, 2, 3}
	next := func(from, to int) string {
		t.Helper()
		body := connect.ReorderedQueue(cluster, queue, order, 0, player.QueueMove{From: []int{from}, To: to})
		var got []string
		for _, tr := range body["next_tracks"].([]spotify.ConnectTrack) {
			got = append(got, tr.UID+"/"+tr.Provider+"/"+tr.Metadata["is_queued"]+tr.Metadata["title"])
		}
		return strings.Join(got, " ")
	}
	if got, want := next(3, 1), "ub/queue/trueb q0/queue/true ua/context/a"; got != want {
		t.Errorf("b moved above the queued song: %s, want %s", got, want)
	}
	if cluster.Player.Next[2].Provider != "context" || cluster.Player.Next[2].Metadata["is_queued"] != "" {
		t.Error("queuing a moved song changed the cluster's own track")
	}
	if got, want := next(3, 2), "q0/queue/true ub/context/b ua/context/a"; got != want {
		t.Errorf("b moved to just after the queued song: %s, want %s", got, want)
	}
	if got, want := next(1, 3), "ua/context/a q0/queue/true ub/context/b"; got != want {
		t.Errorf("the queued song moved down: %s, want %s", got, want)
	}
}
