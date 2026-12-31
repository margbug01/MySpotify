package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"net/http"
	"strings"
	"testing"
	"time"
	"vinyl/internal/connect"
	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func testConnectApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.castRegistry = spotify.NewSpeakerRegistry(spotify.WithNoopDiscovery())
	a.connect = &connect.State{Client: spotify.NewConnect("local", "Vinyl", nil), Observer: true, Receiver: true, Jobs: make(chan func() error, 32), Done: make(chan struct{})}
	client := a.connect.Client
	t.Cleanup(func() {
		a.closeCastResources()
		client.Close()
	})
	a.pl.Control = a.controller().Control
	a.pl.Cue([]spotify.Track{{ID: "one", Name: "One", Duration: 200000}})
	t.Cleanup(player.SetResolveForTest(func(string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\n", Duration: time.Minute}, nil
	}))
	return a
}

// Remote playback is mirrored without starting local audio, and old cluster snapshots cannot win.
func TestConnectRemoteOwnership(t *testing.T) {
	a := testConnectApp(t)
	a.pl.Hold(time.Second)
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"2000","player_state":{"is_playing":true,"is_paused":false,"position_as_of_timestamp":"12000","timestamp":"2000","duration":"200000","track":{"uri":"spotify:track:two","metadata":{"title":"Two"}}}}`)})
	if !a.pl.IsRemote() || a.pl.Current().ID != "two" || !a.pl.Playing() {
		t.Fatal("remote playback was not mirrored")
	}
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"old","server_timestamp_ms":"1000"}`)})
	if a.connect.Cluster.Active != "phone" {
		t.Fatal("stale cluster replaced current device")
	}
	a.pl.TogglePlay()
	a.pl.Seek(3 * time.Second)
	a.pl.Next()
	if len(a.connect.Jobs) != 3 || !a.pl.IsRemote() {
		t.Fatal("remote controls did not route to Connect")
	}
	a.controller().Event(spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(`{"type":"replace_state","state_ref":null}`)})
	if !a.pl.IsRemote() || !a.pl.Playing() {
		t.Fatal("late local revocation erased remote playback")
	}
	<-a.connect.Jobs
	a.connect.Observer = false
	a.pl.TogglePlay()
	if len(a.connect.Jobs) != 3 || a.toast == "" {
		t.Fatal("offline remote controls should wait, not start locally")
	}
}

// A revoked state must immediately stop local playback.
func TestConnectRevokesOwnership(t *testing.T) {
	a := testConnectApp(t)
	a.pl.Hold(time.Second)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.controller().Event(spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(`{"type":"replace_state","state_ref":null}`)})
	if a.pl.Playing() || a.connect.Ref != nil {
		t.Fatal("a revoked state did not stop playback")
	}
}

// The dealer dropping leaves the song playing here, its controls here until
// the receiver is back: it stopped the song where it was, nothing in the log,
// each time a link or a proxy dropped the dealer (2026-11-10, and a listener's).
func TestConnectDealerDropPlaysOn(t *testing.T) {
	a := testConnectApp(t)
	a.pl.Hold(time.Second)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.controller().Event(spotify.ConnectEvent{Kind: "receiver_offline"})
	if !a.pl.Playing() || a.connect.Ref != nil {
		t.Fatalf("dealer dropped: playing %v, ref %v; want playing on, the ref dropped", a.pl.Playing(), a.connect.Ref)
	}
	a.pl.TogglePlay()
	if len(a.connect.Jobs) != 0 || a.toast != "" {
		t.Fatalf("toggled offline: %d Connect jobs, toast %q; want it done here", len(a.connect.Jobs), a.toast)
	}
}

// A saved local song needs a play context, not resume against an empty server state.
func TestConnectResumeAndPlayRouting(t *testing.T) {
	a := testConnectApp(t)
	a.pl.TogglePlay()
	if len(a.connect.Jobs) != 1 || a.pl.Playing() {
		t.Fatal("saved session was played locally before the server accepted it")
	}
	request := player.QueueRequest{Tracks: []spotify.Track{{ID: "a"}, {ID: "b"}}, Start: 1}
	body := connect.PlayBody(request)
	tracks := body["context"].(map[string]any)["pages"].([]any)[0].(map[string]any)["tracks"].([]map[string]string)
	if len(tracks) != 2 || tracks[1]["uri"] != "spotify:track:b" || body["options"].(map[string]any)["skip_to"].(map[string]any)["track_index"] != 1 {
		t.Fatal("play context lost tracks or starting index")
	}
	a.pl.PlayQueue(request.Tracks, 1)
	if len(a.connect.Jobs) != 2 {
		t.Fatal("new queue was not routed")
	}
}

// An early crossfade hint can't stop or switch tracks if Connect lacks the prepared transition.
func TestConnectCrossfadeWaitsForMatchingAdvance(t *testing.T) {
	a := testConnectApp(t)
	a.pl.Hold(time.Second)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	machine := []byte(`{"state_machine_id":"m","states":[{"state_id":"s1","track":0},{"state_id":"s2","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:one"}},{"metadata":{"uri":"spotify:track:two"}}]}`)
	if err := json.Unmarshal(machine, &a.connect.Machine); err != nil {
		t.Fatal(err)
	}
	for _, hasAdvance := range []bool{false, true} {
		if hasAdvance {
			a.connect.Machine.States[0].Transitions.Advance = &spotify.ConnectRef{Index: 1}
		}
		if !a.controller().Control("advance", "spotify:track:three") || !a.pl.Playing() || a.pl.Current().ID != "one" {
			t.Fatalf("early advance with transition %v interrupted the current song", hasAdvance)
		}
	}
}

// Extended state machines update the visible queue without restarting the current audio.
func TestConnectAdoptsExtendedQueue(t *testing.T) {
	a := testConnectApp(t)
	json.Unmarshal([]byte(`{"state_machine_id":"old","states":[{"state_id":"old-state","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:one"}}]}`), &a.connect.Machine)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.controller().Event(spotify.ConnectEvent{Kind: "report", Data: json.RawMessage(`{"updated_state_ref":{"state_index":0},"state_machine":{"state_machine_id":"new","states":[{"state_id":"new-state","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"next","track":1,"transitions":{"advance":{"state_index":0}}}],"tracks":[{"metadata":{"uri":"spotify:track:one"}},{"metadata":{"uri":"spotify:track:two"}}]}}`)})
	if a.connect.Machine.ID != "new" || len(a.pl.Queue()) != 2 || a.pl.Current().ID != "one" || a.pl.Loading() {
		t.Fatal("extended queue not adopted without a reload")
	}
}

// Choosing an online device queues a transfer; hidden observer devices are not selectable.
func TestConnectDeviceMenu(t *testing.T) {
	a := testConnectApp(t)
	cluster, err := spotify.ParseConnectCluster([]byte(`{"active_device_id":"phone","devices":{"phone":{"name":"My Phone"},"hidden":{"name":"Observer","capabilities":{"hidden":true}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	a.connect.Cluster = cluster
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(l10n.T("播放设备")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	saveTestFrame(t, tt, "connect-menu.png")
	if err := tt.Click(l10n.T("此电脑") + " · " + appName); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.connect.Jobs) != 1 || a.connectOpen {
		t.Fatal("device selection did not queue transfer and close menu")
	}
}

// Spotify's machine holds only the track playing and the next: the queue
// shown is the cluster's, as phones show it, without its hidden repeats; a
// report does not cut it back to two; and a track of it is skipped to in
// its place, not played as a queue of its own.
func TestConnectQueueIsTheClusters(t *testing.T) {
	a := testConnectApp(t)
	machine := `{"state_machine_id":"m","states":[{"state_id":"s1","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"s2","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:one","name":"One"}},{"metadata":{"uri":"spotify:track:two","name":"Two"}}]}`
	json.Unmarshal([]byte(machine), &a.connect.Machine)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.connect.Known = map[string]spotify.Track{"spotify:track:three": {ID: "three", Name: "Three"}}
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","player_state":{"duration":"200000","track":{"uri":"spotify:track:one","uid":"u1","metadata":{"title":"One","artist_name":"Singer"}},"next_tracks":[{"uri":"spotify:delimiter","uid":"delimiter0","metadata":{"hidden":"true"}},{"uri":"spotify:track:two","uid":"u2","metadata":{"title":"Two","artist_name":"Singer"}},{"uri":"spotify:track:three","uid":"u3"},{"uri":"spotify:track:one","uid":"u1","metadata":{"hidden":"true","title":"One"}}]}}`)})
	a.controller().Event(spotify.ConnectEvent{Kind: "report", Data: json.RawMessage(`{"updated_state_ref":{"state_index":0},"state_machine":` + machine + `}`)})
	var got []string
	for _, tr := range a.pl.Queue() {
		got = append(got, tr.Name+"/"+tr.UID)
	}
	if strings.Join(got, " ") != "One/u1 Two/u2 Three/u3" {
		t.Fatalf("queue %v, not the cluster's", got)
	}

	// Swapping spotify.Client here raced the previous song's cover fetch.
	old := connect.Command
	defer func() { connect.Command = old }()
	var endpoint string
	var track map[string]string
	connect.Command = func(_ *spotify.Connect, target, action string, extra map[string]any) error {
		if target != "local" {
			t.Errorf("jump targeted %q", target)
		}
		endpoint = action
		track, _ = extra["track"].(map[string]string)
		return nil
	}
	a.pl.Jump(2)
	if len(a.connect.Jobs) != 1 || a.pl.Current().ID != "one" {
		t.Fatal("jump was not routed to Connect")
	}
	if err := (<-a.connect.Jobs)(); err != nil {
		t.Fatal(err)
	}
	if endpoint != "skip_next" || track["uid"] != "u3" || track["uri"] != "spotify:track:three" {
		t.Fatalf("jump sent %s %+v", endpoint, track)
	}
}

// The machine names some tracks' artists only by URI: what plays shows the
// artist the cluster names, or else the one named before.
func TestConnectNamesTheArtist(t *testing.T) {
	for _, c := range []struct{ name, meta, want string }{
		{"cluster", `"title":"One","artist_name":"Singer"`, "Singer"},
		{"known", `"title":"One"`, "Known"},
	} {
		a := testConnectApp(t)
		json.Unmarshal([]byte(`{"state_machine_id":"m","states":[{"state_id":"s1","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:one","name":"One","authors":[{"uri":"spotify:artist:s"}]}}]}`), &a.connect.Machine)
		a.connect.Ref = &spotify.ConnectRef{Index: 0}
		a.connect.Known = map[string]spotify.Track{"spotify:track:one": {ID: "one", Name: "One", Artists: []spotify.Artist{{Name: "Known"}}}}
		a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","player_state":{"duration":"200000","track":{"uri":"spotify:track:one","uid":"u1","metadata":{` + c.meta + `}}}}`)})
		if got := a.pl.Current().ArtistNames(); got != c.want {
			t.Errorf("%s: artist %q, want %q", c.name, got, c.want)
		}
	}
}

// A report answered once the song has moved on takes the new machine, at the
// state of the song now: the machine was dropped, and each report after named
// a state Spotify had replaced, turned down with a 400 every five seconds.
func TestConnectReportAnsweredAfterTheSongEnded(t *testing.T) {
	a := testConnectApp(t)
	json.Unmarshal([]byte(`{"state_machine_id":"old","states":[{"state_id":"old-one","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"old-two","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:one"}},{"metadata":{"uri":"spotify:track:two"}}]}`), &a.connect.Machine)
	a.connect.Ref = &spotify.ConnectRef{Index: 1}
	a.pl.Cue([]spotify.Track{{ID: "two", Name: "Two", Duration: 200000}})

	a.controller().Event(spotify.ConnectEvent{Kind: "report", Data: json.RawMessage(`{"updated_state_ref":{"state_index":0},"state_machine":{"state_machine_id":"new","states":[{"state_id":"new-one","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"new-two","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:one"}},{"metadata":{"uri":"spotify:track:two"}}]}}`)})
	if a.connect.Machine.ID != "new" || a.connect.Ref.Index != 1 {
		t.Fatalf("on machine %q state %d, want new at 1", a.connect.Machine.ID, a.connect.Ref.Index)
	}

	var reported any
	connect.ReportState = func(_ *spotify.Connect, ref any, _, _ int64, _ float64) error {
		reported = ref
		return nil
	}
	defer func() { connect.ReportState = (*spotify.Connect).Report }()
	a.controller().Report()
	if err := (<-a.connect.Jobs)(); err != nil {
		t.Fatal(err)
	}
	if got := reported.(map[string]any)["state_id"]; got != "new-two" {
		t.Errorf("reported state %v, want new-two", got)
	}
}

// A report Spotify turns down says nothing to the listener. Refused for good,
// the device stops reporting and its controls act here until it registers
// again, but a refusal of a state since replaced changes nothing.
func TestConnectReportTurnedDown(t *testing.T) {
	a := testConnectApp(t)
	json.Unmarshal([]byte(`{"state_machine_id":"m","states":[{"state_id":"s1","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:one"}}]}`), &a.connect.Machine)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}

	connect.ReportState = func(*spotify.Connect, any, int64, int64, float64) error {
		return &spotify.ConnectError{Status: http.StatusBadRequest}
	}
	defer func() { connect.ReportState = (*spotify.Connect).Report }()
	a.controller().Report()
	if err := (<-a.connect.Jobs)(); err != nil {
		t.Errorf("the worker would toast: %v", err)
	}

	a.controller().TurnedDown(a.connect, "replaced")
	if a.connect.Ref == nil {
		t.Fatal("a refusal of a state since replaced gave the device up")
	}

	a.controller().TurnedDown(a.connect, "s1")
	a.controller().Report()
	if a.connect.Ref != nil || len(a.connect.Jobs) != 0 {
		t.Fatal("went on reporting a state Spotify refuses")
	}
	a.pl.TogglePlay()
	if len(a.connect.Jobs) != 0 || !a.pl.Playing() {
		t.Fatal("the play button asked Spotify, which turns it down, rather than playing here")
	}

	a.controller().Event(spotify.ConnectEvent{Kind: "receiver_ready"})
	a.pl.TogglePlay()
	if len(a.connect.Jobs) != 1 {
		t.Fatal("registered again, the controls should go through Connect")
	}
}

// Played through Connect, a song played next or queued was put only in
// Vinyl's queue: Spotify, which says what plays next, never heard of it,
// and the cluster that followed dropped it. It is now put in Spotify's, and
// in the one here, after the songs queued before.
func TestConnectQueuesThroughSpotify(t *testing.T) {
	a := testConnectApp(t)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}

	old := connect.Command
	defer func() { connect.Command = old }()
	var sent []string
	connect.Command = func(_ *spotify.Connect, target, action string, extra map[string]any) error {
		if target != "local" {
			t.Errorf("queued on %q", target)
		}
		track, _ := extra["track"].(map[string]any)
		sent = append(sent, action+" "+fmt.Sprint(track["uri"]))
		return nil
	}

	// The queue here is what is left of the playlist: "two", further down
	// it, was turned away as queued already.
	a.pl.Cue([]spotify.Track{{ID: "one", Duration: 200000}, {ID: "two", Duration: 200000}})
	a.pl.PlayNext(spotify.Track{ID: "next"})
	if !a.pl.AddToQueue(spotify.Track{ID: "two"}) {
		t.Fatal("a song further down the playlist was turned away as queued")
	}
	a.pl.PlayNext(spotify.Track{ID: "one"}) // the one playing: nothing to do
	for len(a.connect.Jobs) > 0 {
		if err := (<-a.connect.Jobs)(); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(sent, ", ") != "add_to_queue spotify:track:next, add_to_queue spotify:track:two" {
		t.Fatalf("sent %v", sent)
	}
	if got := playOrder(a); got != "[one] next two two" {
		t.Fatalf("the queue here, which Next steps through: %s", got)
	}

	// Not played through Connect, the songs are queued here.
	a.connect.Ref = nil
	a.pl.PlayNext(spotify.Track{ID: "here"})
	if len(a.connect.Jobs) != 0 || len(a.pl.Queue()) != 5 {
		t.Fatal("a song played here was sent to Spotify")
	}
}

// While Connect reconnects, a song played next from its menu is not
// queued: the menu said it would play next all the same, over the toast
// saying to wait.
func TestConnectQueueWhileReconnectingSaysSo(t *testing.T) {
	a := testConnectApp(t)
	a.settings = defaultSettings()
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	a.connect.Observer = false
	a.playlists["42"] = &spotify.Playlist{ID: "42", Name: "List", Tracks: []spotify.Track{{ID: "2", Name: "Two", Duration: 200000}}}
	a.route = route{page: pagePlaylist, playlist: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, item := range []string{"下一首播放", "添加到待播清单"} {
		if err := tt.RightClick("Two"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		if !tt.HasText("Connect 正在重连，请稍后") || tt.HasText("将在下一首播放") || tt.HasText("已添加到待播清单") {
			t.Fatalf("%s did not say to wait, or said it queued", item)
		}
		tt.Advance(10 * time.Second)
		tt.Frame()
	}
	if len(a.connect.Jobs) != 0 || len(a.pl.Queue()) != 1 {
		t.Fatal("queued while Connect reconnects")

	}
}

// Discovered Cast speakers keep a stable order across frames and when joining the Connect cluster.
func TestConnectCastDevicesMenuOrderAndTransfer(t *testing.T) {
	a := testConnectApp(t)
	a.speakersRegistry().Seed(
		&spotify.CastSpeaker{ID: "id-bedroom", Name: "Bedroom", Model: "Google Home Mini", IP: "192.0.2.10", Port: 8009, ExpiresAt: time.Now().Add(time.Minute)},
		&spotify.CastSpeaker{ID: "id-group", Name: "Home Group", Model: "Google Cast Group", IP: "192.0.2.10", Port: 32072, ExpiresAt: time.Now().Add(time.Minute)},
		&spotify.CastSpeaker{ID: "id-kitchen", Name: "Kitchen", Model: "Google Nest Mini", IP: "192.0.2.11", Port: 8009, ExpiresAt: time.Now().Add(time.Minute)},
	)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(l10n.T("播放设备")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 15; i++ {
		tt.Frame()
		got := a.speakersRegistry().Speakers()
		if len(got) != 3 || got[0].Name != "Bedroom" || got[1].Name != "Home Group" || got[2].Name != "Kitchen" {
			t.Fatalf("frame %d: unexpected speaker order: %+v", i, got)
		}
	}
	if err := tt.Click("Home Group · Google Cast Group"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.connect.Jobs) != 1 || a.connectOpen {
		t.Fatal("clicking Cast speaker did not queue wakeAndTransferCast job and close menu")
	}
}

// Connect is told how fast an episode plays here: the devices showing this
// one moved its progress at 1× between reports, an episode at 1.5× drifting
// behind by seconds each time. Paused it moves at 0, a song at its own pace.
func TestConnectReportsTheSpeed(t *testing.T) {
	a := testConnectApp(t)
	json.Unmarshal([]byte(`{"state_machine_id":"m","states":[{"state_id":"s1","track":0}],"tracks":[{"metadata":{"uri":"spotify:episode:ep"}}]}`), &a.connect.Machine)
	a.connect.Ref = &spotify.ConnectRef{Index: 0}
	var speed float64
	connect.ReportState = func(_ *spotify.Connect, _ any, _, _ int64, s float64) error {
		speed = s
		return nil
	}
	defer func() { connect.ReportState = (*spotify.Connect).Report }()
	report := func() float64 {
		t.Helper()
		a.controller().Report()
		if err := (<-a.connect.Jobs)(); err != nil {
			t.Fatal(err)
		}
		return speed
	}
	a.pl.Cue([]spotify.Track{{ID: "ep", Name: "Episode", Episode: true, Duration: 3600 * 1000}})
	a.pl.SetRate(1.5)
	if got := report(); got != 0 {
		t.Fatalf("paused: reported %v", got)
	}
	a.pl.Hold(time.Minute)
	if got := report(); got != 1.5 {
		t.Fatalf("episode at 1.5×: reported %v", got)
	}
	a.pl.Cue([]spotify.Track{{ID: "song", Name: "Song", Duration: 200000}})
	a.connect.Machine.Tracks[0].Metadata.URI = "spotify:track:song"
	if got := report(); got != 1 {
		t.Fatalf("song: reported %v", got)
	}
}

// Now Playing shows the playback device button beside the volume slider in both
// lyrics and queue panes (not stage), opens the dark popover to transfer playback,
// closes the popover on Now Playing transitions, and stays within bounds when narrow.
func TestNowPlayingConnectDeviceButton(t *testing.T) {
	flatGenie(t)
	a := testConnectApp(t)
	a.settings = defaultSettings()
	a.volume = 0.75
	a.npArt = &artwork{tint: ui.RGB(145, 115, 68)}
	a.pl.Cue([]spotify.Track{
		{ID: "one", Name: "一樣美麗", Artists: []spotify.Artist{{Name: "Eric Chou"}}, Duration: 277000},
		{ID: "two", Name: "以後別做朋友", Artists: []spotify.Artist{{Name: "Eric Chou"}}, Duration: 260000},
	})
	a.pl.SetLyrics(nil)
	// The speaker used to expire while the race detector rendered the
	// first pane. Discovery time is irrelevant to switching panes.
	a.speakersRegistry().Seed(
		&spotify.CastSpeaker{ID: "cast-1", SpotifyDeviceID: "speaker-1", Name: "Living Room", Model: "Nest Audio", IP: "192.0.2.10", Port: 8009, ExpiresAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)},
	)
	cluster, err := spotify.ParseConnectCluster([]byte(`{"active_device_id":"phone-1","devices":{"local":{"name":"Vinyl","device_type":"COMPUTER"},"speaker-1":{"name":"Living Room","device_type":"SPEAKER"},"phone-1":{"name":"iPhone","device_type":"SMARTPHONE"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	a.connect.Cluster = cluster

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()

	// Opening the popover on the main bar closes it automatically when entering Now Playing.
	if err := tt.Click(l10n.T("播放设备")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.connectOpen {
		t.Fatal("main bar connect popover did not open")
	}
	saveTestFrame(t, tt, "bar-connect-light.png")

	tt.SetDark(true)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	saveTestFrame(t, tt, "bar-connect-dark.png")
	tt.SetDark(false)

	for _, pane := range []struct {
		name string
		id   int
	}{
		{"lyrics", paneLyrics},
		{"queue", paneQueue},
	} {
		a.nowPlaying, a.npPane = true, pane.id
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if a.connectOpen {
			t.Fatalf("%s: entering Now Playing left connect popover open", pane.name)
		}

		muteRect, ok := tt.Find(l10n.T("静音"))
		if !ok {
			t.Fatalf("%s: mute button not found", pane.name)
		}
		volRect, ok := tt.Find(l10n.T("音量"))
		if !ok {
			t.Fatalf("%s: volume slider not found", pane.name)
		}
		devRect, ok := tt.Find(l10n.T("播放设备"))
		if !ok {
			t.Fatalf("%s: connect device button not found", pane.name)
		}
		if devRect.X < volRect.X+volRect.W {
			t.Fatalf("%s: device button %+v should sit to the right of volume slider %+v", pane.name, devRect, volRect)
		}
		if muteRect.W != devRect.W || muteRect.Y != devRect.Y {
			t.Fatalf("%s: device button %+v should align symmetrically with mute button %+v", pane.name, devRect, muteRect)
		}

		if pane.id == paneQueue {
			saveTestFrame(t, tt, "np-connect-queue.png")
		}

		if err := tt.Click(l10n.T("播放设备")); err != nil {
			t.Fatalf("%s: click device button: %v", pane.name, err)
		}
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if !a.connectOpen {
			t.Fatalf("%s: connect popover did not open", pane.name)
		}
		if !tt.HasText("iPhone") || !tt.HasText("Living Room") || !tt.HasText("Nest Audio") {
			t.Fatalf("%s: expected devices in popover, got %q", pane.name, tt.Texts())
		}
		if pane.id == paneLyrics {
			saveTestFrame(t, tt, "np-connect-lyrics.png")
		}

		if err := tt.Click("Living Room · Nest Audio"); err != nil {
			t.Fatalf("%s: click Cast speaker: %v", pane.name, err)
		}
		tt.Frame()
		if len(a.connect.Jobs) != 1 || a.connectOpen {
			t.Fatalf("%s: selecting Cast speaker did not queue transfer and close popover (jobs=%d open=%v)", pane.name, len(a.connect.Jobs), a.connectOpen)
		}
		<-a.connect.Jobs

		// Reopen, then leave Now Playing to verify automatic close on exit.
		if err := tt.Click(l10n.T("播放设备")); err != nil {
			t.Fatalf("%s: reopen device popover: %v", pane.name, err)
		}
		tt.Frame()
		a.nowPlaying = false
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if a.connectOpen {
			t.Fatalf("%s: leaving Now Playing left connect popover open", pane.name)
		}
	}

	// Stage pane keeps its minimal foot bar without the device button.
	a.nowPlaying, a.npPane = true, paneStage
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find(l10n.T("播放设备")); ok {
		t.Fatal("stage pane should not show the playback device button")
	}

	// Narrow window keeps mute, slider, and device button non-overlapping and in bounds.
	// Reuse tt rather than creating a second Tester so the virtual clock stays monotonic
	// relative to a.npChangedAt regardless of machine speed.
	a.npPane = paneLyrics
	tt.SetSize(700, 600)
	tt.Frame()
	muteR, okM := tt.Find(l10n.T("静音"))
	volR, okV := tt.Find(l10n.T("音量"))
	devR, okD := tt.Find(l10n.T("播放设备"))
	if !okM || !okV || !okD {
		t.Fatalf("narrow window missing controls: mute=%v vol=%v dev=%v", okM, okV, okD)
	}
	if muteR.X < 0 || muteR.X+muteR.W > volR.X || volR.X+volR.W > devR.X || devR.X+devR.W > 700 {
		t.Fatalf("narrow window controls overlap or clip: mute=%+v vol=%+v dev=%+v", muteR, volR, devR)
	}

	// Without Connect, the button stays hidden in Now Playing.
	a.connect = nil
	tt.Frame()
	if _, ok := tt.Find(l10n.T("播放设备")); ok {
		t.Fatal("device button shown when Connect is nil")
	}
}
