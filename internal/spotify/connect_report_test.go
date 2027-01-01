package spotify

import (
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"
)

// platformIdentifierForUA renders Harmony's platform_identifier for Safari
// on macOS, Edge and Chrome on Windows.
func TestPlatformIdentifierForUA(t *testing.T) {
	cases := []struct{ ua, want string }{
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Safari/605.1.15", "web_player osx 10.15.7;safari 27.0;desktop"},
		{UserAgent, "web_player windows 10;microsoft edge 141.0.0.0;desktop"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36", "web_player windows 10;chrome 141.0.0.0;desktop"},
	}
	for _, tc := range cases {
		if got := platformIdentifierForUA(tc.ua); got != tc.want {
			t.Errorf("platformIdentifierForUA(%q) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}

// client_data calls the system what the web player's Bowser does, by the
// User-Agent the requests go with and not by what Vinyl runs on.
func TestClientOSForUA(t *testing.T) {
	for ua, want := range map[string][2]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Safari/605.1.15": {"macos", "10.15.7"},
		UserAgent: {"windows", "NT 10.0"},
	} {
		if name, version := clientOS(ua); [2]string{name, version} != want {
			t.Errorf("clientOS(%q) = %q %q, want %v", ua, name, version, want)
		}
	}
}

// registerReceiver names the current Harmony SDK, UA-derived platform
// identifier and cbcs-capable manifest formats on macOS.
func TestConnectRegistrationMatchesPlatformAndHarmony(t *testing.T) {
	oldClient := Client
	defer func() { Client = oldClient; SetIdentity(Identity{}) }()
	SetIdentity(Identity{Token: "t", ClientToken: "c", Expires: time.Now().Add(time.Hour)})

	var body map[string]any
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		json.Unmarshal(raw, &body)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"initial_seq_num":1}`))}, nil
	})}
	c := NewConnect("dev", "Vinyl", nil)
	defer c.Close()
	if err := c.registerReceiver(c.ctx, "conn"); err != nil {
		t.Fatal(err)
	}
	if body["client_version"] != CurrentHarmonySDKID() {
		t.Errorf("client_version = %v, want %s", body["client_version"], CurrentHarmonySDKID())
	}
	dev := body["device"].(map[string]any)
	platform := "web_player windows 10;microsoft edge 141.0.0.0;desktop"
	if runtime.GOOS == "darwin" {
		platform = "web_player osx 10.15.7;safari "
	}
	if got, _ := dev["platform_identifier"].(string); !strings.HasPrefix(got, platform) {
		t.Errorf("platform_identifier = %v", dev["platform_identifier"])
	}
	formats, _ := dev["capabilities"].(map[string]any)["manifest_formats"].([]any)
	if runtime.GOOS == "darwin" {
		if len(formats) != 3 || formats[0] != "file_ids_mp4_cbcs" {
			t.Errorf("darwin manifest_formats = %v, want cbcs first of three", formats)
		}
	} else if len(formats) == 0 || formats[0] != "file_ids_mp4" {
		t.Errorf("manifest_formats = %v", formats)
	}
}

// Spotify is told when a song begins and when it goes on after a pause, again
// if it did not hear. Told only of progress, the other devices showed what
// played as paused, and playback handed over arrived paused (2026-12-31).
func TestConnectReportTellsOfPlaying(t *testing.T) {
	oldClient := Client
	defer func() { Client = oldClient; SetIdentity(Identity{}) }()
	SetIdentity(Identity{Token: "t", ClientToken: "c", Expires: time.Now().Add(time.Hour)})
	status, source := 200, ""
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Source string `json:"debug_source"`
		}
		json.NewDecoder(req.Body).Decode(&body)
		source = body.Source
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	c := NewConnect("dev", "Vinyl", nil)
	defer c.Close()
	for i, step := range []struct {
		state  string
		speed  float64
		status int
		want   string
	}{
		{"a", 1, 400, "started_playing"},
		{"a", 1, 200, "started_playing"},
		{"a", 1, 200, "progress"},
		{"a", 0, 200, "pause"},
		{"a", 1.5, 200, "resume"},
		{"b", 1, 200, "started_playing"},
	} {
		status = step.status
		c.Report(map[string]any{"state_id": step.state}, 0, 1000, step.speed)
		if source != step.want {
			t.Errorf("step %d: debug_source = %q, want %q", i, source, step.want)
		}
	}
}

// Report sends an enriched sub_state with previous_position, and Reject omits
// debug_source like Harmony's conflict.
func TestConnectReportAndRejectPayloads(t *testing.T) {
	oldClient := Client
	defer func() { Client = oldClient; SetIdentity(Identity{}) }()
	SetIdentity(Identity{Token: "t", ClientToken: "c", Expires: time.Now().Add(time.Hour)})

	var reports, conflicts []map[string]any
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		var m map[string]any
		raw, _ := io.ReadAll(req.Body)
		json.Unmarshal(raw, &m)
		if strings.HasSuffix(req.URL.Path, "/state_conflict") {
			conflicts = append(conflicts, m)
		} else {
			reports = append(reports, m)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"commands":[]}`))}, nil
	})}

	c := NewConnect("dev", "Vinyl", nil)
	defer c.Close()
	c.SetMediaInfo(SubStateMedia{Format: 11, Bitrate: 256000, AudioQuality: "VERY_HIGH"})
	if err := c.Report("ref", 5000, 180000, 1); err != nil {
		t.Fatal(err)
	}
	if err := c.Report("ref", 7000, 180000, 0); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 2 {
		t.Fatalf("got %d reports", len(reports))
	}
	r0, r1 := reports[0], reports[1]
	if r1["previous_position"] != float64(5000) || r0["previous_position"] != float64(0) {
		t.Errorf("previous_position = %v, %v", r0["previous_position"], r1["previous_position"])
	}
	sub := r1["sub_state"].(map[string]any)
	if sub["format"] != float64(11) || sub["bitrate"] != float64(256000) ||
		sub["audio_quality"] != "VERY_HIGH" || sub["media_type"] != "AUDIO" {
		t.Errorf("sub_state missing media info: %v", sub)
	}

	var machine ConnectMachine
	if err := json.Unmarshal([]byte(`{"state_machine_id":"m","states":[{"state_id":"s0"}]}`), &machine); err != nil {
		t.Fatal(err)
	}
	if err := c.Reject(machine, &ConnectRef{Index: 0, Paused: true}, "cur", 7000, 180000, 0); err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 {
		t.Fatalf("got %d conflicts", len(conflicts))
	}
	if _, ok := conflicts[0]["debug_source"]; ok {
		t.Errorf("Reject sent debug_source %v, want omitted", conflicts[0]["debug_source"])
	}
	if _, ok := conflicts[0]["rejected_state_refs"]; !ok {
		t.Error("Reject omitted rejected_state_refs")
	}
}
