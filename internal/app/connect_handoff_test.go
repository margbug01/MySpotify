package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
	"vinyl/internal/connect"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func deviceSnapshot(a *app, active string, playing bool) {
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(fmt.Sprintf(`{
		"active_device_id":%q,"player_state":{"is_playing":%t,"is_paused":%t,"duration":200000,
		"options":{"shuffling_context":false,"repeating_context":false,"repeating_track":false},
		"track":{"uri":"spotify:track:one","uid":"1","metadata":{"title":"One","artist_name":"Artist"}},
		"next_tracks":[{"uri":"spotify:track:two","uid":"2","metadata":{"title":"Two","artist_name":"Artist"}}]}}`, active, playing, !playing))})
}

func recordConnectControls(t *testing.T, sent *[]string) {
	t.Helper()
	oldCommand, oldVolume := connect.Command, connect.VolumeRequest
	t.Cleanup(func() { connect.Command, connect.VolumeRequest = oldCommand, oldVolume })
	connect.Command = func(_ *spotify.Connect, target, action string, _ map[string]any) error {
		*sent = append(*sent, target+"/"+action)
		return nil
	}
	connect.VolumeRequest = func(_ *spotify.Connect, target string, v float64) error {
		*sent = append(*sent, fmt.Sprintf("%s/%.1f", target, v))
		return nil
	}
}

func runConnectJobs(t *testing.T, a *app) {
	t.Helper()
	for len(a.connect.Jobs) > 0 {
		if err := (<-a.connect.Jobs)(); err != nil {
			t.Fatal(err)
		}
	}
}

// With no track to mirror, losing the dealer let the phone's play button
// start the saved local queue.
func TestConnectOfflineRemoteWithoutTrack(t *testing.T) {
	a := connectQueueApp(t)
	a.controller().Event(spotify.ConnectEvent{Kind: "receiver_offline"})
	a.pl.TogglePlay()
	if a.pl.Playing() || a.pl.Loading() || len(a.connect.Jobs) != 0 || a.toast == "" {
		t.Fatal("a disconnected controller started playing locally")
	}
}

// Controls queued before a handoff used to reach the old device even
// after transferring back, and an old volume drag could follow them.
func TestConnectDropsOldDeviceControls(t *testing.T) {
	var sent []string
	recordConnectControls(t, &sent)
	for _, next := range []string{"speaker", "local", ""} {
		a := testConnectApp(t)
		deviceSnapshot(a, "phone", true)
		a.pl.TogglePlay()
		a.pl.Seek(3 * time.Second)
		a.pl.Jump(1)
		a.pl.SetVolume(0.2)
		a.pl.ToggleShuffle()
		a.pl.CycleRepeat()
		deviceSnapshot(a, next, true)
		deviceSnapshot(a, "phone", true)
		a.pl.Next()
		runConnectJobs(t, a)
		if !slices.Equal(sent, []string{"phone/skip_next"}) || a.pl.Shuffle() || a.pl.Repeat() != player.RepeatOff {
			t.Fatalf("via %q: sent %v, shuffle %v, repeat %v", next, sent, a.pl.Shuffle(), a.pl.Repeat())
		}
		sent = nil
	}
}

// Confirming the initial local device must keep the queue the listener
// just started and the shuffle setting sent before it.
func TestConnectFirstLocalClusterKeepsControls(t *testing.T) {
	a := testConnectApp(t)
	var sent []string
	recordConnectControls(t, &sent)
	a.pl.ToggleShuffle()
	a.pl.PlayQueue(a.pl.Queue(), 0)
	deviceSnapshot(a, "local", true)
	runConnectJobs(t, a)
	if !slices.Equal(sent, []string{"local/set_shuffling_context", "local/play"}) {
		t.Fatalf("first cluster lost the local controls: %v", sent)
	}
}

// A failed jump retried as play on the old device even if playback had
// moved elsewhere during the first request.
func TestConnectJumpDoesNotReclaimOldDevice(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "phone", true)
	old := connect.Command
	defer func() { connect.Command = old }()
	var sent []string
	connect.Command = func(_ *spotify.Connect, target, action string, _ map[string]any) error {
		sent = append(sent, target+"/"+action)
		deviceSnapshot(a, "speaker", true)
		return &spotify.ConnectError{Status: 410}
	}
	a.pl.Jump(1)
	runConnectJobs(t, a)
	if !slices.Equal(sent, []string{"phone/skip_next"}) {
		t.Fatalf("jump over a transfer sent %v", sent)
	}
}

// Two deliberate presses before the phone answers mean pause then resume,
// even though the last reported playing state has not changed.
func TestConnectQuickPlaybackPresses(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "phone", true)
	var sent []string
	recordConnectControls(t, &sent)
	tt := ui.NewTester(a.view, 1180, 720)
	tt.Frame()
	for range 2 {
		if err := tt.Click(l10n.T("播放/暂停")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	runConnectJobs(t, a)
	if !a.pl.IsRemote() || !slices.Equal(sent, []string{"phone/pause", "phone/resume"}) {
		t.Fatalf("quick presses sent %v", sent)
	}
}

// Three pauses from the system used to become three requests to the phone.
// A later play must survive, even while the first pause is still in flight.
func TestConnectMediaCommandsInFlight(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "phone", true)
	old := connect.Command
	defer func() { connect.Command = old }()
	started, release := make(chan struct{}), make(chan struct{})
	var sent []string
	connect.Command = func(_ *spotify.Connect, _, action string, _ map[string]any) error {
		sent = append(sent, action)
		if len(sent) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	a.pl.SetPlaying(false)
	a.pl.SetPlaying(false)
	if len(a.connect.Jobs) != 1 {
		t.Fatalf("queued %d pauses", len(a.connect.Jobs))
	}
	done := make(chan error)
	go func() { done <- (<-a.connect.Jobs)() }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("the worker skipped the first request: %v", err)
	}
	a.pl.SetPlaying(false)
	a.pl.SetPlaying(true)
	a.pl.SetPlaying(true)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	deviceSnapshot(a, "phone", false)
	a.pl.SetPlaying(true)
	runConnectJobs(t, a)
	if !slices.Equal(sent, []string{"pause", "resume"}) {
		t.Fatalf("media commands sent %v", sent)
	}
}

// A pause the phone had already confirmed swallowed the next one after the
// listener resumed on the phone, so the Mac could no longer pause it.
func TestConnectPauseAfterResumeOnPhone(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "phone", true)
	var sent []string
	recordConnectControls(t, &sent)
	a.pl.SetPlaying(false)
	deviceSnapshot(a, "phone", false)
	deviceSnapshot(a, "phone", true)
	a.pl.SetPlaying(false)
	runConnectJobs(t, a)
	if !slices.Equal(sent, []string{"phone/pause", "phone/pause"}) {
		t.Fatalf("pausing after a resume on the phone sent %v", sent)
	}
}

// Failure, a full queue or a missing cluster after success must not prevent
// retrying a pause, and starting another song separates two pauses.
func TestConnectPlaybackRetry(t *testing.T) {
	a := testConnectApp(t)
	deviceSnapshot(a, "phone", true)
	old := connect.Command
	defer func() { connect.Command = old }()
	var sent []string
	connect.Command = func(_ *spotify.Connect, _, action string, _ map[string]any) error {
		sent = append(sent, action)
		if len(sent) == 1 {
			return &spotify.ConnectError{Status: 403}
		}
		return nil
	}
	for len(a.connect.Jobs) < cap(a.connect.Jobs) {
		a.connect.Jobs <- func() error { return nil }
	}
	a.pl.SetPlaying(false)
	runConnectJobs(t, a)
	a.pl.SetPlaying(false)
	if len(a.connect.Jobs) != 1 || (<-a.connect.Jobs)() == nil {
		t.Fatal("the first pause was not sent or its error was lost")
	}
	a.pl.SetPlaying(false)
	runConnectJobs(t, a)
	a.pl.SetPlaying(false)
	a.pl.PlayQueue(a.pl.Queue(), 1)
	a.pl.SetPlaying(false)
	runConnectJobs(t, a)
	if !slices.Equal(sent, []string{"pause", "pause", "pause", "play", "pause"}) {
		t.Fatalf("requests after retry and play: %v", sent)
	}
}

// Moving to another device must let its own pause and volume through,
// even while the worker is still draining the old device's requests.
func TestConnectNewDeviceKeepsItsOwnControls(t *testing.T) {
	a := testConnectApp(t)
	var sent []string
	recordConnectControls(t, &sent)
	deviceSnapshot(a, "phone", true)
	a.pl.SetPlaying(false)
	a.pl.SetVolume(0.1)
	deviceSnapshot(a, "speaker", true)
	a.pl.SetPlaying(false)
	a.pl.SetVolume(0.7)
	for range 2 {
		if len(a.connect.Jobs) == 0 || (<-a.connect.Jobs)() != nil || len(sent) > 0 {
			t.Fatalf("the old device's jobs sent %v", sent)
		}
	}
	a.pl.SetPlaying(false)
	a.pl.SetVolume(0.8)
	runConnectJobs(t, a)
	if !slices.Equal(sent, []string{"speaker/pause", "speaker/0.8"}) {
		t.Fatalf("after transfer: %v", sent)
	}
}

// A revocation may lead or follow the phone's takeover. Only commands
// queued for the revoked local session should be discarded.
func TestConnectRevocationOrder(t *testing.T) {
	var sent []string
	recordConnectControls(t, &sent)
	revoke := spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(`{"type":"replace_state","state_ref":null}`)}
	for _, early := range []bool{true, false} {
		a := testConnectApp(t)
		deviceSnapshot(a, "local", true)
		a.connect.Ref = &spotify.ConnectRef{}
		a.pl.Next()
		var want []string
		if !early {
			deviceSnapshot(a, "phone", true)
			a.pl.SetPlaying(false)
			want = []string{"phone/pause"}
		}
		a.controller().Event(revoke)
		// Leave the acknowledgement for Spotify in the queue.
		for len(a.connect.Jobs) > 1 {
			if err := (<-a.connect.Jobs)(); err != nil {
				t.Fatal(err)
			}
		}
		if len(a.connect.Jobs) != 1 || !slices.Equal(sent, want) {
			t.Fatalf("revoked early=%v: sent %v", early, sent)
		}
		sent = nil
	}
}
