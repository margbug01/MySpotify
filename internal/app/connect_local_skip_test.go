package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"vinyl/internal/connect"

	"vinyl/internal/spotify"
)

// Next/prev and natural end on this computer act on the local queue instead
// of sending bare REST skip_next commands to ourselves (403); controls of a
// remote active device still go through Connect.
func TestLocalSkipAndNaturalAdvanceStayLocal(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "local", true)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.pl.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5"}})
	json.Unmarshal([]byte(`{"state_machine_id":"m","states":[{"state_id":"s1","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"s2","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:1"}},{"metadata":{"uri":"spotify:track:2"}}]}`), &a.connect.Machine)

	if a.controller().Control("skip_next", nil) || a.controller().Control("skip_prev", nil) || a.controller().Control("advance", nil) {
		t.Fatal("local skip/advance claimed by Connect control")
	}
	if len(a.connect.Jobs) != 0 {
		t.Fatalf("local skip queued %d Connect jobs, want 0", len(a.connect.Jobs))
	}
	if !a.controller().Control("advance", "spotify:track:other") {
		t.Fatal("crossfade advance hint not kept on its guard")
	}

	// Remote active device keeps routing skips to that device.
	deviceSnapshot(a, "phone", true)
	var sent []string
	recordConnectControls(t, &sent)
	a.pl.Next()
	runConnectJobs(t, a)
	if !slices.Contains(sent, "phone/skip_next") {
		t.Fatalf("remote Next did not go to phone: %v", sent)
	}
}

// Reproduces the real sequence after switching albums: replace_state arrives
// before connect-state cluster, reports arrive every few seconds, and late
// cluster/report events must end with a full queue and never cut it back to 2.
func TestConnectQueueBridgeKeepsFullContextQueue(t *testing.T) {
	a := testConnectApp(t)

	mkMachine := func(idA, idB string) string {
		return `{"state_machine_id":"m` + idA + `","states":[{"state_id":"s` + idA + `","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"s` + idB + `","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:` + idA + `","name":"` + idA + `"}},{"metadata":{"uri":"spotify:track:` + idB + `","name":"` + idB + `"}}]}`
	}
	// Start on context A (20 tracks) so p.queue begins full of A.
	tracksA := make([]spotify.Track, 20)
	for i := range tracksA {
		tracksA[i] = spotify.Track{ID: fmt.Sprintf("A%02d", i), Name: fmt.Sprintf("A%02d", i)}
	}
	a.pl.Cue(tracksA)

	// replace_state for album B arrives BEFORE cluster updates: machine has 2 states (b0, b1).
	cmd := `{"type":"replace_state","state_ref":{"state_index":0},"state_machine":` + mkMachine("b0", "b1") + `}`
	a.controller().Event(spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(cmd)})

	// Report response arrives while cluster still points at context A: must not wedge cursor into mismatch.
	repA := `{"updated_state_ref":{"state_index":0},"state_machine":` + mkMachine("b0", "b1") + `}`
	a.controller().Event(spotify.ConnectEvent{Kind: "report", Data: json.RawMessage(repA)})
	if a.pl.Current() == nil {
		t.Fatal("current lost after early report")
	}

	// Now cluster for album B arrives with full 30 next_tracks.
	next := ""
	for i := 1; i < 30; i++ {
		if i > 1 {
			next += ","
		}
		next += fmt.Sprintf(`{"uri":"spotify:track:b%d","uid":"u%d","metadata":{"title":"t%d"}}`, i, i, i)
	}
	cl := `{"active_device_id":"local","player_state":{"track":{"uri":"spotify:track:b0","uid":"u0","metadata":{"title":"b0"}},"next_tracks":[` + next + `]}}`
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(cl)})
	if len(a.pl.Queue()) < 25 {
		t.Fatalf("queue not expanded to full cluster queue: got %d tracks", len(a.pl.Queue()))
	}
	fullLen := len(a.pl.Queue())
	curID := a.pl.Current().ID

	// Later lagging machine reports (machine on b0 while p.track maybe b1, or small cluster) must never shrink queue.
	repSmall := `{"updated_state_ref":{"state_index":1},"state_machine":` + mkMachine("b0", "b1") + `}`
	for i := 0; i < 3; i++ {
		a.controller().Event(spotify.ConnectEvent{Kind: "report", Data: json.RawMessage(repSmall)})
	}
	if len(a.pl.Queue()) != fullLen {
		t.Fatalf("later reports shrank queue from %d back to %d", fullLen, len(a.pl.Queue()))
	}
	_ = curID
}

// Starting an album/playlist locally while Connect is healthy fills p.queue
// with all tracks at once, and Next walks through it without skip_next.
func TestLocalPlayContextKeepsFullQueueAndNextStepsThroughIt(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "local", true)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}

	oldCommand := connect.Command
	defer func() { connect.Command = oldCommand }()
	var endpoints []string
	connect.Command = func(_ *spotify.Connect, target, action string, _ map[string]any) error {
		endpoints = append(endpoints, target+"/"+action)
		return nil
	}

	tracks := make([]spotify.Track, 30)
	for i := range tracks {
		tracks[i] = spotify.Track{ID: fmt.Sprintf("t%02d", i), Name: fmt.Sprintf("Track %d", i), Duration: 200000}
	}
	// Start via public PlayContext as UI play buttons do (routes through connectControl).
	a.pl.PlayContext("spotify:album:abc", tracks, 3)
	if len(a.pl.Queue()) != 30 {
		t.Fatalf("local queue len = %d, want full 30 immediately", len(a.pl.Queue()))
	}
	_, at := a.pl.PlayOrder()
	if at != 3 || a.pl.Current().ID != "t03" {
		t.Fatalf("start position wrong: at=%d cur=%s, want at=3 t03", at, a.pl.Current().ID)
	}

	// Several local Next clicks walk through subsequent tracks in queue.
	for want := 4; want <= 8; want++ {
		a.pl.Next()
		_, at = a.pl.PlayOrder()
		if at != want || a.pl.Current().ID != tracks[want].ID {
			t.Fatalf("Next step %d: at=%d cur=%s, want %d %s", want, at, a.pl.Current().ID, want, tracks[want].ID)
		}
	}
	for _, e := range endpoints {
		if e == a.connect.Client.ID+"/skip_next" || e == a.connect.Client.ID+"/skip_prev" {
			t.Fatalf("bare skip sent to self over Connect: %v", endpoints)
		}
	}
}
