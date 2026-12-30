package player

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

const (
	licDefaultDarwinHost = "https://spclient.wg.spotify.com/fairplay-license/v1"
	licDefaultOtherHost  = "https://spclient.wg.spotify.com/widevine-license/v1"
	licDefaultCertTTL    = 50 * time.Minute
	licCertMargin        = 600 * time.Second
	licMelodyMargin      = 60 * time.Second
	// licMelodyWait is how long melody is waited on: the web player gives it
	// a second and goes on without it.
	licMelodyWait = 3 * time.Second
)

// licenseBudget is how long a track's key request may take, certificate and
// retries included. CoreMedia gives up on a key after 20 seconds
// (CoreMediaErrorDomain -19152) and startTimeout on a track as late, both
// without a word of why: answered before them, a 429 is known for one and
// waited out, rather than taken for a DRM that does not work.
const licenseBudget = 15 * time.Second

// defaultLicenseHost is licenseHost's platform value, before tests or
// callers point licenseHost at their own server.
var defaultLicenseHost = licDefaultOtherHost

func init() {
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		defaultLicenseHost = licDefaultDarwinHost
	}
}

// licMelodyEndpoint is where the web player asks which licence server a
// key system uses; a variable so tests can serve it locally.
var licMelodyEndpoint = "https://spclient.wg.spotify.com/melody/v1/license_url"

// licSpclientOrigin is where a relative melody uri is served from.
var licSpclientOrigin = "https://spclient.wg.spotify.com"

// license429MaxRetries is how many times a licence 429 that named no wait
// is tried again before giving it to the track to handle.
var license429MaxRetries = 3

// licenseRetrySleep waits d between 429 retries, reporting false when ctx
// ended first. Tests swap it to run without waiting on the clock.
var licenseRetrySleep = func(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

type licCertEntry struct {
	data    []byte
	expires time.Time
}

type licMelodyEntry struct {
	target  string
	expires time.Time
}

// licIdentityError marks an error getting or renewing Spotify's identity,
// before any licence request was made.
type licIdentityError struct{ err error }

func (e *licIdentityError) Error() string { return e.err.Error() }
func (e *licIdentityError) Unwrap() error { return e.err }

// licStatusError is an answer of the certificate service other than 200,
// with how long it asked to wait.
type licStatusError struct {
	status int
	wait   time.Duration
	msg    string
}

func (e *licStatusError) Error() string { return e.msg }

// licFailure is the licence status and wait a track is to note for err: the
// service's own answer, or 0 when none came.
func licFailure(err error) (status int, wait time.Duration) {
	var se *licStatusError
	if errors.As(err, &se) {
		return se.status, se.wait
	}
	return 0, 0
}

// LicenseClient talks to Spotify's key/certificate service without a page:
// melody/v1/license_url resolution with caching, unified browser headers,
// identity renewal on 401 and transparent retries of 429s that carry no
// Retry-After.
type LicenseClient struct {
	mu     sync.Mutex
	certs  map[string]licCertEntry
	melody map[string]licMelodyEntry
	// throttled says the last licence was a 429 to the end of its retries:
	// the player waits it out, and asks once a time until one is granted.
	throttled bool
	// certGate is held by the one fetching a certificate, apart from mu: a
	// slow fetch held up every licence, even of a track gone since.
	certGate chan struct{}
}

func NewLicenseClient() *LicenseClient {
	return &LicenseClient{
		certs:    make(map[string]licCertEntry),
		melody:   make(map[string]licMelodyEntry),
		certGate: make(chan struct{}, 1),
	}
}

// licBrowserHeaders sets the headers Spotify's web player sends to its key
// and certificate services from open.spotify.com.
func licBrowserHeaders(h http.Header) {
	h.Set("User-Agent", spotify.BrowserUserAgent())
	h.Set("Origin", "https://open.spotify.com")
	h.Set("Referer", "https://open.spotify.com/")
	h.Set("Accept", "*/*")
	h.Set("Accept-Language", l10n.Language())
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-site")
}

// licCacheMaxAge reads max-age seconds from a Cache-Control header.
func licCacheMaxAge(v string) (int64, bool) {
	for _, part := range strings.Split(v, ",") {
		k, val, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "max-age") {
			continue
		}
		n, err := strconv.ParseInt(strings.Trim(strings.TrimSpace(val), `"`), 10, 64)
		if err == nil && n >= 0 {
			return n, true
		}
	}
	return 0, false
}

// licCertTTL is how long a certificate is kept: max-age less ten minutes
// when there is room for it, else fifty minutes as the vendor's default.
func licCertTTL(maxAge int64, ok bool) time.Duration {
	if ok && maxAge > int64(licCertMargin/time.Second) {
		return time.Duration(maxAge)*time.Second - licCertMargin
	}
	return licDefaultCertTTL
}

// Certificate returns the key system's application certificate, cached for
// its Cache-Control max-age (defaulting to 50 minutes).
func (c *LicenseClient) Certificate(ctx context.Context, keySystem string) ([]byte, error) {
	select {
	case c.certGate <- struct{}{}:
		defer func() { <-c.certGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	c.mu.Lock()
	entry, ok := c.certs[keySystem]
	c.mu.Unlock()
	if ok && time.Now().Before(entry.expires) {
		return bytes.Clone(entry.data), nil
	}
	var (
		out []byte
		res *http.Response
	)
	for attempt := 0; ; attempt++ {
		var id spotify.Identity
		if attempt > 0 {
			// Only an actual 401 reaches here: offline renewal failures are
			// left to the server's answer rather than failing before asking.
			id, _ = spotify.RenewedIdentity()
		} else {
			// A renewal failure still carries the token held: send it, with
			// its client token, and let the service decide.
			id, _ = spotify.CurrentIdentity()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, licenseHost+"/application-certificate", nil)
		if err != nil {
			return nil, err
		}
		licBrowserHeaders(req.Header)
		if id.ClientToken != "" {
			req.Header.Set("client-token", id.ClientToken)
		}
		res, err = spotify.Client.Do(req)
		if err != nil {
			return nil, err
		}
		out, _ = io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized || attempt > 0 {
			break
		}
	}
	if res.StatusCode != http.StatusOK {
		return nil, &licStatusError{res.StatusCode, spotify.RetryAfter(res.Header),
			fmt.Sprintf("application-certificate: %s: %s", res.Status, bytes.TrimSpace(out[:min(len(out), 200)]))}
	}
	maxAge, ok := licCacheMaxAge(res.Header.Get("Cache-Control"))
	c.mu.Lock()
	c.certs[keySystem] = licCertEntry{data: bytes.Clone(out), expires: time.Now().Add(licCertTTL(maxAge, ok))}
	c.mu.Unlock()
	return out, nil
}

// licResolveMelodyURI turns melody's uri into an address on spclient.
func licResolveMelodyURI(uri string) string {
	if strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://") {
		return uri
	}
	return licSpclientOrigin + "/" + strings.TrimPrefix(uri, "/")
}

// licWithLicenseQuery appends licenseQuery (assetId on FairPlay) to target.
func licWithLicenseQuery(target string) string {
	if licenseQuery == "" {
		return target
	}
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	return target + sep + strings.TrimPrefix(licenseQuery, "?")
}

// licFallbackLicenseURL is the licence address used when melody names none.
func licFallbackLicenseURL(mediaType string) string {
	if mediaType == "video" {
		return licenseHost + "/video/license" + licenseQuery
	}
	return licenseHost + "/audio/license" + licenseQuery
}

// melodyURL resolves and caches the licence service URL for keySystem and
// mediaType from melody/v1/license_url.
func (c *LicenseClient) melodyURL(ctx context.Context, keySystem, mediaType string) (string, error) {
	if mediaType == "" {
		mediaType = "audio"
	}
	cacheKey := keySystem + ":" + mediaType
	c.mu.Lock()
	if entry, ok := c.melody[cacheKey]; ok && time.Now().Before(entry.expires) {
		c.mu.Unlock()
		return entry.target, nil
	}
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, licMelodyWait)
	defer cancel()
	endpoint := licMelodyEndpoint + "?keysystem=" + url.QueryEscape(keySystem) +
		"&mediatype=" + url.QueryEscape(mediaType) +
		"&sdk_name=harmony&sdk_version=" + url.QueryEscape(spotify.CurrentHarmonyVersion())

	// A 429 from melody gets one quick retry and otherwise falls back to
	// licenseHost, rather than holding up the track for melody's sake.
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return "", err
		}
		id, _ := spotify.CurrentIdentity()
		if id.Token != "" {
			req.Header.Set("Authorization", "Bearer "+id.Token)
		}
		if id.ClientToken != "" {
			req.Header.Set("client-token", id.ClientToken)
		}
		licBrowserHeaders(req.Header)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("app-platform", "WebPlayer")
		res, err := spotify.Client.Do(req)
		if err != nil {
			return "", err
		}
		body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			continue
		}
		if res.StatusCode != http.StatusOK {
			if res.StatusCode == http.StatusBadRequest && strings.Contains(string(body), "deprecated-version") {
				log.Printf("player: melody license_url: deprecated-version (%s)", strings.TrimSpace(string(body[:min(len(body), 200)])))
			}
			return "", fmt.Errorf("license_url: %s", res.Status)
		}
		var parsed struct {
			URI     string `json:"uri"`
			Expires int64  `json:"expires"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil || parsed.URI == "" {
			if err == nil {
				err = fmt.Errorf("empty uri")
			}
			return "", fmt.Errorf("license_url json: %w", err)
		}
		target := licWithLicenseQuery(licResolveMelodyURI(parsed.URI))
		expires := time.UnixMilli(parsed.Expires*1000 - int64(licMelodyMargin/time.Millisecond))
		if time.Now().Before(expires) {
			c.mu.Lock()
			c.melody[cacheKey] = licMelodyEntry{target: target, expires: expires}
			c.mu.Unlock()
		}
		return target, nil
	}
	return "", fmt.Errorf("license_url: throttled")
}

// licenseTarget picks where a licence POST goes, resolving melody only in
// production: an overridden licenseHost (tests) or an explicit overrideURL
// (music videos) goes straight to its address.
func (c *LicenseClient) licenseTarget(ctx context.Context, keySystem, mediaType, overrideURL string) (string, error) {
	switch {
	case overrideURL != "":
		if strings.HasPrefix(overrideURL, "http://") || strings.HasPrefix(overrideURL, "https://") {
			return overrideURL, nil
		}
		return licenseOrigin + overrideURL, nil
	case licenseHost != defaultLicenseHost ||
		strings.HasPrefix(licenseHost, "http://127.0.0.1") ||
		strings.HasPrefix(licenseHost, "http://localhost"):
		return licFallbackLicenseURL(mediaType), nil
	}
	target, err := c.melodyURL(ctx, keySystem, mediaType)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		log.Printf("player: melody license url failed (%v), using %s", err, licenseHost)
		return licFallbackLicenseURL(mediaType), nil
	}
	return target, nil
}

func (c *LicenseClient) setThrottled(on bool) {
	c.mu.Lock()
	c.throttled = on
	c.mu.Unlock()
}

// licRetryBackoff is the wait before 429 retry i, jittered by ±20% around
// 1.5s, 3.5s, 7s: about twelve seconds altogether, inside licenseBudget.
func licRetryBackoff(i int) time.Duration {
	steps := [...]time.Duration{1500 * time.Millisecond, 3500 * time.Millisecond, 7 * time.Second}
	base := steps[min(max(i, 0), len(steps)-1)]
	return time.Duration(float64(base) * (0.8 + 0.4*rand.Float64()))
}

// Exchange posts a key request body (SPC for FairPlay, CDM challenge for
// Widevine) to the licence service and returns the response body.
// mediaType is "audio" or "video". overrideURL, when non-empty (a music
// video's licence path on spclient), takes precedence over melody's URL.
// It renews the identity once on 401. A 429 carrying a positive Retry-After
// is returned at once with status 429 and wait set. A 429 without a positive
// Retry-After is retried transparently a few times, while ctx's deadline
// leaves room, before returning 429; and not at all while the last licence
// was such a 429, as the player is waiting it out already: each of its tries
// made four of them. A 200 returns status 200 and err nil. For any HTTP
// answer err is nil and status/out carry the answer; err non-nil accompanies
// failures to reach Spotify or get its identity (status then the HTTP code
// the page should see, 401 or 502, or 0 when the caller's context ended).
func (c *LicenseClient) Exchange(ctx context.Context, keySystem, mediaType string, body []byte, overrideURL string) (out []byte, status int, wait time.Duration, err error) {
	target, err := c.licenseTarget(ctx, keySystem, mediaType, overrideURL)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, 0, ctx.Err()
		}
		return nil, http.StatusBadGateway, 0, err
	}
	renews, throttles := 0, 0
	for {
		var id spotify.Identity
		if renews > 0 {
			id, err = spotify.RenewedIdentity()
		} else {
			id, err = spotify.CurrentIdentity()
		}
		if err != nil {
			st := http.StatusUnauthorized
			if serverFault(err) || netFault(err) {
				st = http.StatusBadGateway
			}
			return nil, st, 0, &licIdentityError{err}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
		if err != nil {
			return nil, http.StatusBadGateway, 0, err
		}
		licBrowserHeaders(req.Header)
		req.Header.Set("Authorization", "Bearer "+id.Token)
		if id.ClientToken != "" {
			req.Header.Set("client-token", id.ClientToken)
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		res, err := spotify.Client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, 0, 0, ctx.Err()
			}
			return nil, http.StatusBadGateway, 0, err
		}
		out, _ = io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		status = res.StatusCode
		wait = spotify.RetryAfter(res.Header)
		if status == http.StatusTooManyRequests {
			if wait > 0 {
				return nil, status, wait, nil
			}
			c.mu.Lock()
			hot := c.throttled
			c.mu.Unlock()
			d := licRetryBackoff(throttles)
			until, bounded := ctx.Deadline()
			if !hot && throttles < license429MaxRetries && (!bounded || time.Until(until) > d) {
				throttles++
				if !licenseRetrySleep(ctx, d) {
					if ctx.Err() != nil {
						return nil, 0, 0, ctx.Err()
					}
					return nil, status, 0, nil
				}
				continue
			}
			c.setThrottled(true)
			return nil, status, 0, nil
		}
		if status == http.StatusOK {
			c.setThrottled(false)
		}
		if status == http.StatusUnauthorized && renews == 0 {
			renews++
			log.Printf("player: licence: 401, renewing the identity")
			continue
		}
		return out, status, wait, nil
	}
}
