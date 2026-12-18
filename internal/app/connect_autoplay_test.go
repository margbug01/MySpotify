package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func autoplayQueueIDs(tracks []spotify.Track) []string {
	ids := make([]string, len(tracks))
	for i, tr := range tracks {
		ids[i] = tr.ID
	}
	return ids
}

func setupAutoplayMachine(t *testing.T, a *app, currentID, nextID string) {
	t.Helper()
	machine := `{"state_machine_id":"m1","states":[{"state_id":"s1","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"s2","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:` + currentID + `","name":"Current","duration":200000}},{"metadata":{"uri":"spotify:track:` + nextID + `","name":"Next","duration":200000}}]}`
	if err := json.Unmarshal([]byte(machine), &a.connect.machine); err != nil {
		t.Fatal(err)
	}
	a.connect.ref = &spotify.ConnectRef{Index: 0}
	a.pl.Cue([]spotify.Track{{ID: currentID, Name: "Current", Duration: 200000}})
	a.pl.Hold(time.Second)
	t.Cleanup(a.pl.StopConnect)
}

// Autoplay defaults to enabled for fresh installs and legacy settings files without the field, and turning it off in Settings persists across reloads.
func TestAutoplayDefaultAndPersistence(t *testing.T) {
	if !defaultSettings().Autoplay {
		t.Fatal("defaultSettings().Autoplay = false, want true")
	}

	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)

	if !loadSettings().Autoplay {
		t.Fatal("missing settings.json loaded Autoplay = false, want true")
	}

	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"volume":0.5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettings()
	if !loaded.Autoplay {
		t.Fatal("legacy settings.json without autoplay loaded Autoplay = false, want true")
	}

	a := newTestApp()
	a.settings = loaded
	tt := settingsTester(a)
	sw, ok := tt.AccessByRole(ui.RoleSwitch, l10n.T("播完自动续播"))
	if !ok {
		t.Fatal("autoplay switch not found in settings")
	}
	tt.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	tt.Frame()
	if a.settings.Autoplay {
		t.Fatal("Autoplay stayed true after toggling off in settings")
	}
	if reloaded := loadSettings(); reloaded.Autoplay {
		t.Fatal("reloaded Autoplay = true after saving off, want false")
	}
}

// With Autoplay disabled, Connect hides only provider "autoplay" tracks while keeping context and manually queued tracks; enabling Autoplay shows them all.
func TestConnectHidesAutoplayTracksWhenDisabled(t *testing.T) {
	a := testConnectApp(t)
	a.settings = defaultSettings()
	a.settings.Autoplay = false
	setupAutoplayMachine(t, a, "one", "ctx")
	cluster := json.RawMessage(`{"active_device_id":"local","server_timestamp_ms":"1000","player_state":{` +
		`"context_uri":"spotify:album:a1","duration":"200000","queue_revision":"9",` +
		`"track":{"uri":"spotify:track:one","uid":"u1","provider":"context","metadata":{"title":"One","artist_name":"Artist"}},` +
		`"next_tracks":[` +
		`{"uri":"spotify:track:ctx","uid":"u2","provider":"context","metadata":{"title":"Ctx","artist_name":"Artist"}},` +
		`{"uri":"spotify:track:queued","uid":"u3","provider":"queue","metadata":{"title":"Queued","artist_name":"Artist","is_queued":"true"}},` +
		`{"uri":"spotify:track:auto","uid":"u4","provider":"autoplay","metadata":{"title":"Auto","artist_name":"Other"}}` +
		`]}}`)

	a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: cluster})
	if got, want := autoplayQueueIDs(a.pl.Queue()), []string{"one", "ctx", "queued"}; !slices.Equal(got, want) {
		t.Fatalf("Autoplay=false queue = %v, want %v", got, want)
	}

	// Reordering visible tracks still works while autoplay entries are hidden.
	order, at := a.pl.PlayOrder()
	body := reorderedQueueWithAutoplay(a.connect.cluster, a.pl.Queue(), order, at, player.QueueMove{From: []int{2}, To: 1}, a.allowConnectAutoplay())
	if body == nil {
		t.Fatal("reordering visible queue failed while autoplay tracks were hidden")
	}

	a.settings.Autoplay = true
	a.refreshConnectQueue()
	if got, want := autoplayQueueIDs(a.pl.Queue()), []string{"one", "ctx", "queued", "auto"}; !slices.Equal(got, want) {
		t.Fatalf("Autoplay=true queue = %v, want %v", got, want)
	}
}

// With Autoplay disabled, Connect does not crossfade early into an autoplay track and stops cleanly at the end of the last song instead of loading autoplay.
func TestConnectStopsBeforeAutoplayAdvanceWhenDisabled(t *testing.T) {
	oldReport := connectReport
	t.Cleanup(func() { connectReport = oldReport })
	var reports []struct {
		ref   map[string]any
		speed float64
	}
	connectReport = func(_ *spotify.Connect, ref any, _, _ int64, speed float64) error {
		m, _ := ref.(map[string]any)
		reports = append(reports, struct {
			ref   map[string]any
			speed float64
		}{ref: m, speed: speed})
		return nil
	}

	a := testConnectApp(t)
	a.settings = defaultSettings()
	a.settings.Autoplay = false
	setupAutoplayMachine(t, a, "last", "auto")
	a.playSource = playSource{id: "spotify:album:a1"}
	a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","server_timestamp_ms":"1000","player_state":{` +
		`"context_uri":"spotify:album:a1","duration":"200000",` +
		`"track":{"uri":"spotify:track:last","uid":"u1","provider":"context","metadata":{"title":"Last","artist_name":"Artist"}},` +
		`"next_tracks":[{"uri":"spotify:track:auto","uid":"u2","provider":"autoplay","metadata":{"title":"Auto","artist_name":"Other"}}]}}`)})

	// Early crossfade overlap must let the last song finish naturally.
	if !a.connectControl("advance", "spotify:track:auto") {
		t.Fatal("overlapping advance was not handled")
	}
	if !a.pl.Playing() || a.pl.Current().ID != "last" || a.connect.ref.Index != 0 {
		t.Fatalf("early crossfade switched into autoplay: playing=%v cur=%v ref=%+v", a.pl.Playing(), a.pl.Current(), a.connect.ref)
	}
	if len(a.connect.jobs) != 0 {
		t.Fatalf("early crossfade queued %d Connect jobs, want 0", len(a.connect.jobs))
	}

	// End-of-track advance stops cleanly and reports paused state to Connect.
	if !a.connectControl("advance", nil) {
		t.Fatal("end-of-track advance was not handled")
	}
	if a.pl.Playing() || a.pl.Current().ID != "last" || a.connect.ref.Index != 0 || !a.connect.ref.Paused || a.playSource.id != "" {
		t.Fatalf("advance into autoplay did not stop cleanly: playing=%v cur=%v ref=%+v source=%+v", a.pl.Playing(), a.pl.Current(), a.connect.ref, a.playSource)
	}
	drainConnectJobs(a)
	if len(reports) != 1 || reports[0].ref["state_id"] != "s1" || reports[0].ref["paused"] != true || reports[0].speed != 0 {
		t.Fatalf("unexpected Connect report after stopping autoplay: %+v", reports)
	}

	// A manually queued track still advances even when Autoplay is disabled.
	b := testConnectApp(t)
	b.settings = defaultSettings()
	b.settings.Autoplay = false
	setupAutoplayMachine(t, b, "last", "queued")
	b.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","server_timestamp_ms":"1000","player_state":{` +
		`"context_uri":"spotify:station:track:last","duration":"200000",` +
		`"track":{"uri":"spotify:track:last","uid":"u1","metadata":{"title":"Last","artist_name":"Artist"}},` +
		`"next_tracks":[{"uri":"spotify:track:queued","uid":"u2","provider":"queue","metadata":{"title":"Queued","artist_name":"Artist","is_queued":"true"}}]}}`)})
	if !b.connectControl("advance", nil) {
		t.Fatal("manually queued advance was not handled")
	}
	if b.connect.ref.Index != 1 || b.pl.Current().ID != "queued" {
		t.Fatalf("manually queued track was blocked: ref=%+v cur=%v", b.connect.ref, b.pl.Current())
	}

	// Switching to a spotify:station: autoplay context without Radio also stops before advancing.
	c := testConnectApp(t)
	c.settings = defaultSettings()
	c.settings.Autoplay = false
	setupAutoplayMachine(t, c, "last", "station_next")
	c.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","server_timestamp_ms":"1000","player_state":{` +
		`"context_uri":"spotify:station:album:a1","duration":"200000",` +
		`"track":{"uri":"spotify:track:last","uid":"u1","metadata":{"title":"Last","artist_name":"Artist"}},` +
		`"next_tracks":[{"uri":"spotify:track:station_next","uid":"u2","provider":"context","metadata":{"title":"Station Next","artist_name":"Other"}}]}}`)})
	if !c.connectControl("advance", nil) {
		t.Fatal("station advance was not handled")
	}
	if c.pl.Playing() || c.pl.Current().ID != "last" || c.connect.ref.Index != 0 {
		t.Fatalf("spotify:station: autoplay was not blocked: playing=%v cur=%v ref=%+v", c.pl.Playing(), c.pl.Current(), c.connect.ref)
	}
}

// Default settings (Autoplay enabled) or playing an explicit Radio allow Connect to advance into autoplay tracks.
func TestConnectAllowsAutoplayWhenEnabledOrInRadio(t *testing.T) {
	oldReport := connectReport
	t.Cleanup(func() { connectReport = oldReport })
	connectReport = func(*spotify.Connect, any, int64, int64, float64) error { return nil }

	for _, tc := range []struct {
		name            string
		disableAutoplay bool
		radio           bool
	}{
		{"default", false, false},
		{"radio", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testConnectApp(t)
			a.settings = defaultSettings()
			if tc.disableAutoplay {
				a.settings.Autoplay = false
			}
			setupAutoplayMachine(t, a, "last", "auto")
			if tc.radio {
				a.pl.AttachRadio("radio", func(func([]spotify.Track)) {})
			}
			a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","server_timestamp_ms":"1000","player_state":{` +
				`"context_uri":"spotify:album:a1","duration":"200000",` +
				`"track":{"uri":"spotify:track:last","uid":"u1","provider":"context","metadata":{"title":"Last","artist_name":"Artist"}},` +
				`"next_tracks":[{"uri":"spotify:track:auto","uid":"u2","provider":"autoplay","metadata":{"title":"Auto","artist_name":"Other"}}]}}`)})

			if !a.connectControl("advance", nil) {
				t.Fatal("advance was not handled")
			}
			if a.connect.ref.Index != 1 || a.pl.Current().ID != "auto" {
				t.Fatalf("%s: advance did not load autoplay track: ref=%+v cur=%v", tc.name, a.connect.ref, a.pl.Current())
			}
		})
	}
}

// When another device is active in the Connect cluster, the Autoplay guard never sends pause or stop commands to disrupt remote playback.
func TestConnectAutoplayGuardDoesNotPauseRemoteDevice(t *testing.T) {
	sent := captureConnectCommands(t)
	oldReport := connectReport
	t.Cleanup(func() { connectReport = oldReport })
	reports := 0
	connectReport = func(*spotify.Connect, any, int64, int64, float64) error {
		reports++
		return nil
	}

	a := testConnectApp(t)
	a.settings = defaultSettings()
	a.settings.Autoplay = false
	a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"2000","player_state":{` +
		`"is_playing":true,"is_paused":false,"position_as_of_timestamp":"5000","timestamp":"2000","duration":"200000",` +
		`"context_uri":"spotify:station:track:one",` +
		`"track":{"uri":"spotify:track:one","uid":"u1","metadata":{"title":"One","artist_name":"Artist"}},` +
		`"next_tracks":[{"uri":"spotify:track:auto","uid":"u2","provider":"autoplay","metadata":{"title":"Auto","artist_name":"Other"}}]}}`)})

	if !a.pl.IsRemote() || !a.pl.Playing() {
		t.Fatalf("remote device playback should keep mirroring: remote=%v playing=%v", a.pl.IsRemote(), a.pl.Playing())
	}
	if a.connectControl("advance", nil) {
		t.Fatal("advance should not act on a remote device")
	}

	// Even with a stale local ref, a remote active device must never receive stop or pause.
	a.connect.ref = &spotify.ConnectRef{Index: 0}
	json.Unmarshal([]byte(`{"state_machine_id":"m1","states":[{"state_id":"s1","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"s2","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:one"}},{"metadata":{"uri":"spotify:track:auto"}}]}`), &a.connect.machine)
	if a.connectControl("advance", nil) {
		t.Fatal("advance with stale ref should not disrupt a remote active device")
	}

	drainConnectJobs(a)
	if len(*sent) != 0 || reports != 0 {
		t.Fatalf("remote device received commands=%v reports=%d, want none", *sent, reports)
	}
	if !a.pl.IsRemote() || !a.pl.Playing() {
		t.Fatalf("remote mirror was disturbed: remote=%v playing=%v", a.pl.IsRemote(), a.pl.Playing())
	}
}
