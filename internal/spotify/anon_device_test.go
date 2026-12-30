package spotify

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// deviceID is a hyphenated UUID kept across calls in device-id next to
// ClientTokenFile, replacing a corrupt file rather than returning it.
func TestDeviceIDIsAStableUUID(t *testing.T) {
	old := ClientTokenFile
	ClientTokenFile = filepath.Join(t.TempDir(), "client-token")
	defer func() { ClientTokenFile = old }()

	id := deviceID()
	if !isUUID(id) || len(id) != 36 || strings.Count(id, "-") != 4 {
		t.Fatalf("deviceID = %q, want a hyphenated UUID", id)
	}
	if id[14] != '4' {
		t.Fatalf("deviceID = %q, want a version 4 UUID", id)
	}
	if again := deviceID(); again != id {
		t.Fatalf("deviceID changed across calls: %q then %q", id, again)
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(ClientTokenFile), "device-id"))
	if err != nil || strings.TrimSpace(string(b)) != id {
		t.Fatalf("persisted device-id = %q, %v, want %q", b, err, id)
	}
	if st, err := os.Stat(filepath.Join(filepath.Dir(ClientTokenFile), "device-id")); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 { // Windows has no such bits
		t.Fatalf("device-id mode = %v, err %v, want 0600", st, err)
	}

	// A corrupt file is replaced with a valid UUID, not returned.
	os.WriteFile(filepath.Join(filepath.Dir(ClientTokenFile), "device-id"), []byte("not-a-uuid"), 0o600)
	if fixed := deviceID(); !isUUID(fixed) {
		t.Fatalf("corrupt device-id became %q", fixed)
	}

	// With nowhere to persist, the process fallback still never changes.
	ClientTokenFile = ""
	if a, b := deviceID(), deviceID(); a != b || !isUUID(a) {
		t.Fatalf("unpersisted deviceID unstable: %q, %q", a, b)
	}
}

// clientToken sends browser headers and web-player js_sdk_data, then serves
// further asks from cache until refresh_after_seconds — including across a
// restart from the three-line file — and keptClientToken reads both formats.
func TestClientTokenCachesUntilRefreshAndSendsWebPlayerData(t *testing.T) {
	oldFile, oldURL, oldClient := ClientTokenFile, clientTokenURL, Client
	resetClientTokenCache()
	ClientTokenFile = filepath.Join(t.TempDir(), "client-token")
	clientTokenURL = "https://clienttoken.test/v1/clienttoken"
	defer func() {
		ClientTokenFile, clientTokenURL, Client = oldFile, oldURL, oldClient
		resetClientTokenCache()
	}()

	var calls atomic.Int32
	var replyToken atomic.Value
	replyToken.Store("ct-one")
	var bodyErr string
	Client = &http.Client{Transport: lyricsTransport(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if got := req.Header.Get("User-Agent"); got != BrowserUserAgent() {
			bodyErr = "UA = " + got
		}
		var payload struct {
			ClientData struct {
				ClientVersion string         `json:"client_version"`
				ClientID      string         `json:"client_id"`
				JSSDK         map[string]any `json:"js_sdk_data"`
			} `json:"client_data"`
		}
		raw, _ := io.ReadAll(req.Body)
		if err := json.Unmarshal(raw, &payload); err != nil {
			bodyErr = err.Error()
		} else {
			js := payload.ClientData.JSSDK
			_, hasContainer := js["container_version"]
			_, hasPlatform := js["platform_identifier"]
			_, hasJSCV := js["client_version"]
			osName, osVer := "windows", "NT 10.0" // Edge's
			if runtime.GOOS == "darwin" {
				osName, osVer = "macos", "10.15.7"
			}
			if payload.ClientData.ClientVersion != CurrentClientVersion() ||
				payload.ClientData.ClientID != "cid" ||
				js["os"] != osName || js["os_version"] != osVer ||
				js["device_id"] != deviceID() ||
				hasContainer || hasPlatform || hasJSCV || len(js) != 6 {
				b, _ := json.Marshal(payload)
				bodyErr = string(b)
			}
		}
		out := `{"granted_token":{"token":"` + replyToken.Load().(string) + `","expires_after_seconds":1209600,"refresh_after_seconds":3600}}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out))}, nil
	})}

	tok, err := clientToken("cid")
	if err != nil || tok != "ct-one" {
		t.Fatalf("clientToken = %q, %v", tok, err)
	}
	if bodyErr != "" {
		t.Fatalf("clienttoken payload wrong: %s", bodyErr)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d clienttoken requests on first fetch, want 1", n)
	}

	// Within refresh_after_seconds no new request is made.
	if again, err := clientToken("cid"); err != nil || again != "ct-one" || calls.Load() != 1 {
		t.Fatalf("cached clientToken = %q, %v after %d calls", again, err, calls.Load())
	}

	// The file has three lines, and keptClientToken still reads it.
	b, err := os.ReadFile(ClientTokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); len(lines) != 3 {
		t.Fatalf("kept client-token file has %d lines (%q), want 3", len(lines), b)
	}
	if got := keptClientToken(); got != "ct-one" {
		t.Fatalf("keptClientToken on 3-line file = %q", got)
	}
	nowSec := time.Now().Unix()
	os.WriteFile(ClientTokenFile, []byte("legacy\n"+strconv.FormatInt(nowSec+3600, 10)), 0o600)
	if got := keptClientToken(); got != "legacy" {
		t.Fatalf("keptClientToken on 2-line file = %q, want legacy", got)
	}
	os.WriteFile(ClientTokenFile, b, 0o600)

	// Cold start with a fresh 3-line file: seeded from disk without network.
	resetClientTokenCache()
	if tok, err := clientToken("cid"); err != nil || tok != "ct-one" || calls.Load() != 1 {
		t.Fatalf("seeded clientToken = %q, %v, calls %d", tok, err, calls.Load())
	}

	// Past refresh_after_seconds: fetched again over the network.
	resetClientTokenCache()
	os.WriteFile(ClientTokenFile, []byte("ct-one\n"+strconv.FormatInt(nowSec+1209600, 10)+"\n"+strconv.FormatInt(nowSec-5, 10)), 0o600)
	replyToken.Store("ct-two")
	if tok, err := clientToken("cid"); err != nil || tok != "ct-two" || calls.Load() != 2 {
		t.Fatalf("refreshed clientToken = %q, %v, calls %d; want ct-two after 2 calls", tok, err, calls.Load())
	}
}

// A clienttoken fetch failure returns an error (callers fall back to
// lastClientToken), and lastClientToken finds the cached token before disk.
func TestClientTokenFailureFallsBackThroughCache(t *testing.T) {
	oldURL, oldClient, oldFile := clientTokenURL, Client, ClientTokenFile
	ClientTokenFile = ""
	defer func() {
		clientTokenURL, Client, ClientTokenFile = oldURL, oldClient, oldFile
		resetClientTokenCache()
		SignOut()
	}()
	resetClientTokenCache()
	SignOut()

	down := false
	Client = &http.Client{Transport: lyricsTransport(func(*http.Request) (*http.Response, error) {
		if down {
			return &http.Response{StatusCode: 500, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("no"))}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"granted_token":{"token":"cached-ct","expires_after_seconds":1209600,"refresh_after_seconds":3600}}`))}, nil
	})}
	if _, err := clientToken("cid"); err != nil {
		t.Fatal(err)
	}
	SignOut() // current/guest have no client token now; memory cache still has it
	if got := lastClientToken(); got != "cached-ct" {
		t.Fatalf("lastClientToken = %q, want cached-ct from memory cache", got)
	}
	// Once the refresh deadline passes, clientToken asks the network again
	// and surfaces its error instead of silently returning the stale cache.
	ctMu.Lock()
	ctRefreshAt = time.Now().Add(-time.Second)
	ctMu.Unlock()
	down = true
	if _, err := clientToken("cid"); err == nil {
		t.Fatal("clientToken returned no error on HTTP 500 after refresh deadline")
	}
}

// A 401 may be for the client token: the renewal after one asks for another,
// where it went back to the one refused until its refresh time, and where
// none is to be had, goes on with the one there was.
func TestRefusedClientTokenIsAskedForAnew(t *testing.T) {
	oldFile, oldClient, oldRenew := ClientTokenFile, Client, Renew
	ClientTokenFile = filepath.Join(t.TempDir(), "client-token")
	defer func() {
		ClientTokenFile, Client, Renew = oldFile, oldClient, oldRenew
		resetClientTokenCache()
		SignOut()
	}()
	resetClientTokenCache()
	SignOut()
	asks, down := 0, false
	Client = &http.Client{Transport: lyricsTransport(func(*http.Request) (*http.Response, error) {
		asks++
		if down {
			return &http.Response{StatusCode: 500, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("no"))}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
			`{"granted_token":{"token":"ct-` + strconv.Itoa(asks) + `","expires_after_seconds":1209600,"refresh_after_seconds":3600}}`))}, nil
	})}
	Renew = func() (Identity, error) {
		ct, err := clientToken("cid")
		if err != nil {
			ct = lastClientToken()
		}
		return Identity{Token: "t", ClientToken: ct, Expires: time.Now().Add(time.Hour)}, nil
	}
	for _, step := range []struct {
		down bool
		want string
	}{{false, "ct-1"}, {false, "ct-2"}, {true, "ct-2"}} {
		down = step.down
		id, err := RenewedIdentity()
		if err != nil || id.ClientToken != step.want {
			t.Fatalf("renewed after a 401: client token %q, %v; want %q", id.ClientToken, err, step.want)
		}
	}
}
