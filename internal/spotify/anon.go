package spotify

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AnonymousIdentity gets an identity from Spotify without anyone signing
// in: the web player asks /api/token for one, proving with a one-time code
// that it is the web player. It grants what an anonymous visitor sees —
// search, browsing, lyrics — but neither playback nor anything of a
// listener's own.
//
// The client token lasts a fortnight. A failure to get one is not fatal
// here: browsing goes through Pathfinder, which does not want one.
func AnonymousIdentity() (Identity, error) {
	r, err := apiToken("")
	if err != nil {
		return Identity{}, fmt.Errorf("spotify: anonymous token: %w", err)
	}
	id := r.id
	if ct, err := clientToken(r.clientID); err == nil {
		id.ClientToken = ct
	}
	return id, nil
}

// serverTimeOf reads Spotify's clock.
func serverTimeOf() (time.Time, error) {
	req, err := http.NewRequest(http.MethodGet, serverTimeURL, nil)
	if err != nil {
		return time.Time{}, err
	}
	req.Header.Set("User-Agent", BrowserUserAgent())
	res, err := Client.Do(req)
	if err != nil {
		return time.Time{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return time.Time{}, turnedDown(res.StatusCode, "server-time: "+res.Status)
	}
	var v struct {
		ServerTime int64 `json:"serverTime"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&v); err != nil {
		return time.Time{}, err
	}
	if v.ServerTime <= 0 {
		return time.Time{}, fmt.Errorf("server-time: none in the reply")
	}
	return time.Unix(v.ServerTime, 0), nil
}

// clientTokenURL is where this device's client token comes from; tests swap
// it.
var clientTokenURL = "https://clienttoken.spotify.com/v1/clienttoken"

// clientVersion is the web player build requests name themselves as by
// default; CurrentClientVersion follows the live web player's build once
// its scripts have been read.
const clientVersion = "1.3.17.472.gfb79b4220c5a"

// clientTokenWait is how long clienttoken is waited on, shorter than
// Client's: a network that cannot reach it (some proxies' exits cannot) would
// otherwise hold the first track half a minute before it fails.
const clientTokenWait = 10 * time.Second

// The in-memory client token cache. As the web player's client-token plugin
// does (this._refresh = now + refresh_after_seconds, refetched only when
// _refresh < now), a token is kept until its refresh deadline rather than
// being asked for again on every access token renewal.
var (
	ctMu        sync.Mutex
	ctToken     string
	ctRefreshAt time.Time
	ctExpires   time.Time
	ctGoing     chan struct{} // closed when the clienttoken fetch under way ends
	ctLastErr   error         // error of that fetch, shared with its waiters
)

// cachedClientTokenLocked returns the in-memory token if it is still before
// its refresh and expiry deadlines; ctMu is held by the caller.
func cachedClientTokenLocked() string {
	if ctToken != "" && time.Now().Before(ctRefreshAt) && time.Now().Before(ctExpires) {
		return ctToken
	}
	return ""
}

// cachedClientToken is the unexpired in-memory client token, "" if there is
// none.
func cachedClientToken() string {
	ctMu.Lock()
	defer ctMu.Unlock()
	return cachedClientTokenLocked()
}

// resetClientTokenCache forgets the in-memory client token (tests isolate
// runs of the app with it; ClientTokenFile is left alone).
func resetClientTokenCache() {
	ctMu.Lock()
	ctToken, ctRefreshAt, ctExpires = "", time.Time{}, time.Time{}
	ctLastErr = nil
	ctMu.Unlock()
}

// seedClientTokenFromFileLocked seeds the in-memory cache from a three-line
// ClientTokenFile whose refresh time has not passed yet. It reports whether a
// cached token is now available. ctMu is held by the caller.
func seedClientTokenFromFileLocked() bool {
	if cachedClientTokenLocked() != "" {
		return true
	}
	if ClientTokenFile == "" {
		return false
	}
	b, err := os.ReadFile(ClientTokenFile)
	if err != nil {
		return false
	}
	lines := strings.SplitN(string(b), "\n", 3)
	if len(lines) < 3 {
		return false // two-line files have no refresh time to trust
	}
	token := strings.TrimSpace(lines[0])
	expSec, err1 := strconv.ParseInt(strings.TrimSpace(lines[1]), 10, 64)
	refSec, err2 := strconv.ParseInt(strings.TrimSpace(lines[2]), 10, 64)
	if token == "" || err1 != nil || err2 != nil {
		return false
	}
	now := time.Now()
	until, refreshAt := time.Unix(expSec, 0), time.Unix(refSec, 0)
	if now.Before(refreshAt) && now.Before(until) {
		ctToken, ctExpires, ctRefreshAt = token, until, refreshAt
		return true
	}
	return false
}

// clientToken asks for this device's client token, as the web player does:
// naming its build, its client ID and what it runs on, and returning a
// cached token until refresh_after_seconds without asking again.
func clientToken(clientID string) (string, error) {
	for {
		ctMu.Lock()
		if tok := cachedClientTokenLocked(); tok != "" {
			ctMu.Unlock()
			return tok, nil
		}
		if seedClientTokenFromFileLocked() {
			tok := ctToken
			ctMu.Unlock()
			return tok, nil
		}
		if wait := ctGoing; wait != nil {
			// Someone else's fetch is under way; share its result, or its
			// failure, rather than queueing another fetch per caller.
			ctMu.Unlock()
			<-wait
			ctMu.Lock()
			if tok := cachedClientTokenLocked(); tok != "" {
				ctMu.Unlock()
				return tok, nil
			}
			err := ctLastErr
			ctMu.Unlock()
			if err != nil {
				return "", err
			}
			continue
		}
		wait := make(chan struct{})
		ctGoing = wait
		ctLastErr = nil
		ctMu.Unlock()

		tok, until, refreshAt, err := fetchClientToken(clientID)
		ctMu.Lock()
		ctGoing = nil
		ctLastErr = err
		if err == nil {
			ctToken, ctExpires, ctRefreshAt = tok, until, refreshAt
		}
		ctMu.Unlock()
		close(wait)
		if err != nil {
			return "", err
		}
		// Persist outside ctMu; keepClientTokenFull also records it in memory
		// with the same deadlines.
		keepClientTokenFile(tok, until, refreshAt)
		return tok, nil
	}
}

func fetchClientToken(clientID string) (token string, until, refreshAt time.Time, err error) {
	payload := map[string]any{"client_data": map[string]any{
		"client_version": CurrentClientVersion(),
		"client_id":      clientID,
		// As Harmony's client-token plugin sends them, with undefined
		// container_version and platform_identifier omitted by JSON.
		"js_sdk_data": map[string]any{
			"device_brand": "unknown",
			"device_model": "unknown",
			"os":           clientOSName(),
			"os_version":   clientOSVersion(),
			"device_id":    deviceID(),
			"device_type":  "computer",
		},
	}}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), clientTokenWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, clientTokenURL, bytes.NewReader(body))
	if err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	req.Header.Set("User-Agent", BrowserUserAgent())
	req.Header.Set("Origin", "https://open.spotify.com")
	req.Header.Set("Referer", "https://open.spotify.com/")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := Client.Do(req)
	if err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	if res.StatusCode != http.StatusOK {
		return "", time.Time{}, time.Time{}, turnedDown(res.StatusCode, "clienttoken: "+res.Status)
	}
	var v struct {
		Granted struct {
			Token        string `json:"token"`
			Expires      int64  `json:"expires_after_seconds"`
			RefreshAfter int64  `json:"refresh_after_seconds"`
		} `json:"granted_token"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	if v.Granted.Token == "" {
		return "", time.Time{}, time.Time{}, fmt.Errorf("clienttoken: none granted")
	}
	now := time.Now()
	lasts := time.Duration(v.Granted.Expires) * time.Second
	if lasts <= 0 {
		lasts = 14 * 24 * time.Hour
	}
	refreshAfter := time.Duration(v.Granted.RefreshAfter) * time.Second
	if refreshAfter <= 0 {
		refreshAfter = 12 * time.Hour
	}
	until = now.Add(lasts)
	refreshAt = now.Add(refreshAfter)
	if refreshAt.After(until) {
		refreshAt = until
	}
	return v.Granted.Token, until, refreshAt, nil
}

func keepClientTokenFile(token string, until, refreshAt time.Time) {
	if ClientTokenFile == "" {
		return
	}
	text := strings.Join([]string{
		token,
		strconv.FormatInt(until.Unix(), 10),
		strconv.FormatInt(refreshAt.Unix(), 10),
	}, "\n")
	os.WriteFile(ClientTokenFile, []byte(text), 0o600)
}

// clientOSName is UAParser getOSName(true) for the host: OS_MAP names
// lowercased ("macOS" -> "macos", "Windows" -> "windows").
func clientOSName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	default:
		return strings.ToLower(runtime.GOOS)
	}
}

// clientOSVersion is UAParser getOSVersion() for the host browser's UA.
func clientOSVersion() string {
	switch runtime.GOOS {
	case "darwin":
		// Safari freezes macOS 10.15.7 in its User-Agent.
		return "10.15.7"
	case "windows":
		// UAParser's Windows rule captures group 1 "NT 10.0" as version
		// (versionName "10" is used separately for platform_identifier).
		return "NT 10.0"
	default:
		return "unknown"
	}
}

var (
	deviceMu       sync.Mutex
	procDeviceOnce sync.Once
	procDeviceStr  string
)

// deviceID is client_data.js_sdk_data.device_id: a hyphenated UUID, stable
// for this installation like the web player's correlationId. It is kept in
// device-id next to ClientTokenFile so renewals and restarts present the same
// device; when that cannot be read or written, one process-lifetime UUID is
// kept in memory (never a fresh random value on each call).
func deviceID() string {
	deviceMu.Lock()
	defer deviceMu.Unlock()
	if ClientTokenFile != "" {
		path := filepath.Join(filepath.Dir(ClientTokenFile), "device-id")
		if b, err := os.ReadFile(path); err == nil {
			if id := strings.ToLower(strings.TrimSpace(string(b))); isUUID(id) {
				return id
			}
		}
		id := newUUID()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
			if f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); err == nil {
				_, werr := f.WriteString(id)
				f.Close()
				if werr == nil {
					return id
				}
			}
		}
	}
	return processDeviceID()
}

func processDeviceID() string {
	procDeviceOnce.Do(func() {
		procDeviceStr = newUUID()
	})
	return procDeviceStr
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand does not fail on supported platforms; keep a valid
		// shape regardless.
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(now >> (i % 8 * 8))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return hex.EncodeToString(b[0:4]) + "-" +
		hex.EncodeToString(b[4:6]) + "-" +
		hex.EncodeToString(b[6:8]) + "-" +
		hex.EncodeToString(b[8:10]) + "-" +
		hex.EncodeToString(b[10:16])
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if s[i] != '-' {
				return false
			}
			continue
		}
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
