package spotify

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/coder/websocket"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Dealer payloads can be plain JSON or gzip/base64; invalid data never becomes a command.
func TestConnectPayload(t *testing.T) {
	raw := []byte(`{"type":"replace_state","state_ref":null}`)
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	writer.Write(raw)
	writer.Close()
	encoded, _ := json.Marshal(base64.StdEncoding.EncodeToString(compressed.Bytes()))
	for _, input := range [][]byte{raw, encoded} {
		got, err := decodeConnectPayload(input)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("decode: %s %v", got, err)
		}
	}
	if _, err := decodeConnectPayload([]byte(`"not base64"`)); err == nil {
		t.Fatal("accepted invalid payload")
	}
}

// Registration uses separate observer/receiver sessions and unregisters both on shutdown.
func TestConnectSessions(t *testing.T) {
	oldClient := Client
	idMu.Lock()
	oldID := current
	idMu.Unlock()
	defer func() { Client = oldClient; SetIdentity(oldID) }()
	SetIdentity(Identity{Token: "test-token", ClientToken: "test-client", Expires: time.Now().Add(time.Hour)})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		conn.Write(ctx, websocket.MessageText, []byte(`{"type":"message","uri":"hm://pusher/v1/connections/test","headers":{"Spotify-Connection-Id":"connection"}}`))
		for {
			_, _, err := conn.Read(ctx)
			if err != nil {
				return
			}
		}
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	var mu sync.Mutex
	var calls []string
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "dealer.spotify.com" {
			clone := req.Clone(req.Context())
			clone.URL.Scheme = address.Scheme
			clone.URL.Host = address.Host
			return http.DefaultTransport.RoundTrip(clone)
		}
		mu.Lock()
		calls = append(calls, req.Method+" "+req.URL.Path)
		mu.Unlock()
		if req.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing authorization")
		}
		body := `{"initial_seq_num":4}`
		if strings.Contains(req.URL.Path, "connect-state") {
			body = `{"devices":{}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	events := make(chan ConnectEvent, 16)
	client := NewConnect("test-device", "Vinyl", func(event ConnectEvent) { events <- event })
	client.Start()
	ready := map[string]bool{}
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for !ready["observer_ready"] || !ready["receiver_ready"] {
		select {
		case event := <-events:
			if event.Err != nil {
				client.Close()
				t.Fatal(event.Err)
			}
			ready[event.Kind] = true
		case <-timeout.C:
			client.Close()
			t.Fatal("registration timeout")
		}
	}
	client.Close()
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{"POST /track-playback/v1/devices", "PUT /connect-state/v1/devices/test-device-observer", "DELETE /track-playback/v1/devices/test-device", "DELETE /connect-state/v1/devices/test-device-observer"} {
		found := false
		for _, call := range calls {
			if call == want {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s", want)
		}
	}
}

// Server numbers may be strings, and an unsupported content URI is not silently played as a song.
func TestConnectModels(t *testing.T) {
	cluster, err := ParseConnectCluster([]byte(`{"cluster":{"active_device_id":"phone","server_timestamp_ms":"1200","devices":{"phone":{"name":"Phone","volume":"32768"}},"player_state":{"position_as_of_timestamp":"1000","duration":"200000","track":{"uri":"spotify:track:abc","metadata":{"title":"Song","artist_name":"Artist","image_url":"spotify:image:cover"}}}}}`))
	if err != nil || cluster.Active != "phone" || cluster.Track().ID != "abc" || cluster.Track().Album.PicURL != "https://i.scdn.co/image/cover" || cluster.Player.Position != 1000 {
		t.Fatalf("bad cluster: %v", err)
	}
	var command ConnectCommand
	json.Unmarshal([]byte(`{"type":"replace_state","state_ref":{"state_index":0,"paused":true},"state_machine":{"state_machine_id":"machine","tracks":[{"metadata":{"uri":"spotify:track:abc","name":"Song","duration":200000,"authors":[{"name":"Artist"}]}}],"states":[{"state_id":"state","track":0,"transitions":{"advance":{"state_index":0}}}]}}`), &command)
	track, err := command.Machine.Track(0)
	if err != nil || track.ID != "abc" || !command.Ref.Paused {
		t.Fatal("bad machine")
	}
	if _, err = command.Machine.Track(-1); err == nil {
		t.Fatal("negative state accepted")
	}
	command.Machine.Tracks[0].Metadata.URI = "spotify:ad:test"
	if _, err = command.Machine.Track(0); err == nil {
		t.Fatal("unsupported content accepted")
	}
}

// An empty queue revision still parses: read as a json.Number, "" failed the
// whole cluster, and Connect lost what was playing.
func TestConnectEmptyQueueRevision(t *testing.T) {
	cluster, err := ParseConnectCluster([]byte(`{"active_device_id":"phone","player_state":{"queue_revision":"","track":{"uri":"spotify:track:abc"}}}`))
	if err != nil || cluster.Active != "phone" || cluster.Track().ID != "abc" {
		t.Fatalf("cluster with an empty revision: %v", err)
	}
}

// Receiver registration sends 0 when SetInitialVolume(0) was called and defaults to 52428 only when unset.
func TestConnectRegisterReceiverInitialVolume(t *testing.T) {
	oldClient := Client
	idMu.Lock()
	oldID := current
	idMu.Unlock()
	defer func() { Client = oldClient; SetIdentity(oldID) }()
	SetIdentity(Identity{Token: "test-token", ClientToken: "test-client", Expires: time.Now().Add(time.Hour)})

	for _, tc := range []struct {
		name  string
		set   bool
		value int
		want  int
	}{
		{name: "unset defaults to 80%", set: false, want: 52428},
		{name: "explicit zero sends 0", set: true, value: 0, want: 0},
		{name: "explicit positive sends value", set: true, value: 32768, want: 32768},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got struct {
				Volume int `json:"volume"`
			}
			Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path != "/track-playback/v1/devices" {
					t.Fatalf("unexpected path: %s", req.URL.Path)
				}
				if err := json.NewDecoder(req.Body).Decode(&got); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"initial_seq_num":1}`)), Header: http.Header{}}, nil
			})}

			c := NewConnect("test-device", "Vinyl", nil)
			defer c.Close()
			if tc.set {
				c.SetInitialVolume(tc.value)
			}
			if err := c.registerReceiver(context.Background(), "conn-1"); err != nil {
				t.Fatalf("registerReceiver: %v", err)
			}
			if got.Volume != tc.want {
				t.Fatalf("got volume %d, want %d", got.Volume, tc.want)
			}
		})
	}
}

// A phone turned down as one registers as a computer on the next try, rather
// than never being a device to play on.
func TestConnectRegistersAsComputerOnceTurnedDown(t *testing.T) {
	oldClient := Client
	idMu.Lock()
	oldID := current
	idMu.Unlock()
	defer func() { Client = oldClient; SetIdentity(oldID) }()
	SetIdentity(Identity{Token: "test-token", ClientToken: "test-client", Expires: time.Now().Add(time.Hour)})
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		var got struct {
			Device struct {
				Type string `json:"device_type"`
			} `json:"device"`
		}
		json.NewDecoder(req.Body).Decode(&got)
		status := 200
		if got.Device.Type != "computer" {
			status = 400
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"initial_seq_num":1}`)), Header: http.Header{}}, nil
	})}
	c := NewConnect("phone", "Vinyl", nil)
	defer c.Close()
	c.DeviceType = "smartphone"
	if c.registerReceiver(context.Background(), "conn") == nil {
		t.Fatal("the refusal was lost")
	}
	if err := c.registerReceiver(context.Background(), "conn"); err != nil {
		t.Fatal(err)
	}
}

// A link silent through a suspension but alive is kept, and one that no
// longer answers is not: cut at once, playback handed over meanwhile was lost.
func TestConnectRevive(t *testing.T) {
	oldClient, oldWait := Client, reviveWait
	idMu.Lock()
	oldID := current
	idMu.Unlock()
	defer func() { Client, reviveWait = oldClient, oldWait; SetIdentity(oldID) }()
	SetIdentity(Identity{Token: "test-token", ClientToken: "test-client", Expires: time.Now().Add(time.Hour)})
	reviveWait = 500 * time.Millisecond
	var mute atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		conn.Write(r.Context(), websocket.MessageText, []byte(`{"type":"message","uri":"hm://pusher/v1/connections/test","headers":{"Spotify-Connection-Id":"connection"}}`))
		for {
			if _, _, err := conn.Read(r.Context()); err != nil {
				return
			}
			if !mute.Load() {
				conn.Write(r.Context(), websocket.MessageText, []byte(`{"type":"pong"}`))
			}
		}
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "dealer.spotify.com" {
			clone := req.Clone(req.Context())
			clone.URL.Scheme, clone.URL.Host = address.Scheme, address.Host
			return http.DefaultTransport.RoundTrip(clone)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"initial_seq_num":4}`)), Header: http.Header{}}, nil
	})}
	ready := make(chan string, 16)
	c := NewConnect("phone", "", func(e ConnectEvent) {
		if strings.HasSuffix(e.Kind, "_ready") {
			ready <- e.Kind
		}
	})
	c.Start()
	defer c.Close()
	<-ready
	<-ready
	dead := make(chan struct{}, 2)
	revive := func() bool {
		for i := range c.heard {
			c.heard[i].Store(1) // long ago
		}
		if !c.Stale() {
			t.Fatal("not taken for stale")
		}
		c.Revive(func() { dead <- struct{}{} })
		select {
		case <-dead:
			return false
		case <-time.After(3 * reviveWait):
			return true
		}
	}
	if !revive() {
		t.Error("cut a link that answers")
	}
	mute.Store(true)
	if revive() {
		t.Error("kept a link that does not answer")
	}
}
