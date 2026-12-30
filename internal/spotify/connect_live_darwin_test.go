//go:build darwin

package spotify

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveConnectTrackPlaybackReport registers a temporary paused receiver
// on the real account, obtains a server state_ref and exercises Report
// (debug_source progress/pause with full sub_state) and Reject. Skips unless
// VINYL_LIVE_CONNECT=1. Uses no licences and deregisters on exit.
func TestLiveConnectTrackPlaybackReport(t *testing.T) {
	if os.Getenv("VINYL_LIVE_CONNECT") != "1" {
		t.Skip("set VINYL_LIVE_CONNECT=1 to run live Connect report test")
	}
	home, _ := os.UserHomeDir()
	dataDir := filepath.Join(home, "Library", "Application Support", "Vinyl")
	chain := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", "dev.margbug.vinyl", "-a", "account-cookies", "-w", chain).Output()
	if err != nil {
		t.Fatalf("keychain: %v", err)
	}
	key, _ := hex.DecodeString(strings.TrimSpace(string(out)))
	sealed, err := os.ReadFile(filepath.Join(dataDir, "account-cookies"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
	if err != nil {
		t.Fatalf("unseal: %v", err)
	}

	tmp := t.TempDir()
	ClientTokenFile = filepath.Join(tmp, "client-token")
	defer func() { ClientTokenFile = ""; SignOut() }()
	id, err := AccountIdentity(strings.TrimSpace(string(plain)))
	if err != nil {
		t.Fatalf("AccountIdentity: %v", err)
	}
	SetIdentity(id)
	t.Logf("identity ok anonymous=%v", id.Anonymous)

	sum := sha256.Sum256([]byte(time.Now().String() + string(plain[:8])))
	devID := hex.EncodeToString(sum[:20]) // 40 hex chars, same shape as app Connect IDs
	evs := make(chan ConnectEvent, 128)
	c := NewConnect(devID, "VinylLiveProbe", func(e ConnectEvent) { evs <- e })
	c.Start()
	defer c.Close()

	// Stage 1: receiver registered with our platform-specific payload.
	deadline := time.Now().Add(25 * time.Second)
	ready := false
	for time.Now().Before(deadline) && !ready {
		select {
		case ev := <-evs:
			if ev.Kind == "receiver_ready" {
				ready = true
			} else if ev.Err != nil {
				t.Logf("event %s err: %v", ev.Kind, ev.Err)
			}
		case <-time.After(200 * time.Millisecond):
		}
	}
	if !ready {
		t.Fatal("receiver never became ready with new registration payload")
	}

	// Build a two-track paused play command for OUR test receiver only.
	var sess struct {
		Queue []struct {
			ID      string `json:"id"`
			Episode bool   `json:"episode"`
		} `json:"queue"`
	}
	jsonFile, _ := os.ReadFile(filepath.Join(dataDir, "session.json"))
	json.Unmarshal(jsonFile, &sess)
	var trackURIs []map[string]string
	seen := map[string]bool{}
	for _, tr := range sess.Queue {
		if !tr.Episode && tr.ID != "" && !seen[tr.ID] {
			seen[tr.ID] = true
			trackURIs = append(trackURIs, map[string]string{"uri": "spotify:track:" + tr.ID})
		}
		if len(trackURIs) >= 2 {
			break
		}
	}
	playBody := map[string]any{
		"context":     map[string]any{"uri": "", "url": "", "metadata": map[string]any{}, "pages": []any{map[string]any{"tracks": trackURIs}}},
		"play_origin": map[string]any{},
		"options":     map[string]any{"license": "on-demand", "skip_to": map[string]any{"track_index": 0}, "initially_paused": true},
	}
	if err := c.Command(c.ID, "play", playBody); err != nil {
		t.Fatalf("send play command to own test device: %v", err)
	}

	// Stage 2: receive replace_state with real state_ref.
	deadline = time.Now().Add(20 * time.Second)
	var machine ConnectMachine
	var ref *ConnectRef
	for time.Now().Before(deadline) && machine.ID == "" {
		select {
		case ev := <-evs:
			if ev.Kind == "command" {
				var cmd ConnectCommand
				if json.Unmarshal(ev.Data, &cmd) == nil && cmd.Type == "replace_state" && cmd.Ref != nil && cmd.Machine.ID != "" {
					machine = cmd.Machine
					r := *cmd.Ref
					ref = &r
				}
			} else if ev.Err != nil {
				t.Logf("event %s err: %v", ev.Kind, ev.Err)
			}
		case <-time.After(200 * time.Millisecond):
		}
	}
	if machine.ID == "" || ref == nil || len(machine.States) == 0 {
		t.Fatal("no replace_state with state_ref received for test device")
	}
	stateID := machine.States[ref.Index].ID

	// Stage 3: Report with valid debug_source + sub_state (pause and progress), and Reject without debug_source.
	c.SetMediaInfo(SubStateMedia{Format: 10, Bitrate: 128000, AudioQuality: "HIGH", MediaType: "AUDIO"})
	refPause := map[string]any{"state_machine_id": machine.ID, "state_id": stateID, "paused": true}
	if err := c.Report(refPause, 5000, 200000, 0); err != nil {
		t.Fatalf("Report pause (debug_source=pause) rejected by real server: %v", err)
	}
	t.Log("Report debug_source=pause -> 200 OK")

	refProg := map[string]any{"state_machine_id": machine.ID, "state_id": stateID, "paused": false}
	if err := c.Report(refProg, 10000, 200000, 1); err != nil {
		t.Fatalf("Report progress (debug_source=progress) rejected by real server: %v", err)
	}
	t.Log("Report debug_source=progress -> 200 OK")

	cur := map[string]any{"state_machine_id": machine.ID, "state_id": stateID, "paused": false}
	if err := c.Reject(machine, ref, cur, 10000, 200000, 0); err != nil {
		t.Logf("Reject returned error (check type): %v", err)
	} else {
		t.Log("Reject without debug_source -> OK")
	}
}
