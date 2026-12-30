//go:build darwin

package player

// AVPlayerBackend is a native macOS audio backend (AudioBackend) that plays
// Spotify HLS (FairPlay-encrypted) and external podcast files through
// AVPlayer/AVFoundation with zero WebView (CGO_ENABLED=0 via purego).
//
// AVPlayer is pointed at a local HTTP server on 127.0.0.1:0 owned by the
// backend:
//   - /m/<gen>/track.m3u8 returns the HLS manifest localized by localManifest
//     (segment/init URIs rewritten to /m/<gen>/<i>; skd:// #EXT-X-KEY URIs pass
//     through untouched so AVContentKeySession sees them).
//   - /m/<gen>/<i> streams segments / byte ranges from the CDN through
//     fetchPart/getRange, optionally using the shared disk Cache, and for
//     podcast files follows/caches redirects like Web's player does.
// FairPlay keys are served by one AVContentKeySession for the backend's
// lifetime (see avplayer_keys_darwin.go).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"

	"vinyl/internal/spotify"
)

// Compile-time contract checks.
var _ AudioBackend = (*AVPlayerBackend)(nil)

type AVPlayerBackend struct {
	// Cache, if set, keeps the parts of tracks AVPlayer asks for, as Web.Cache
	// does. SetCache is also provided for setter-style wiring.
	Cache *Cache

	mu         sync.Mutex
	addr       string
	srv        *http.Server
	closed     bool
	gen        int
	outs       map[int]*avOut
	recipients map[uintptr]*avOut // uintptr(AVURLAsset) -> output
	cur        *avOut
	crossfade  float64 // seconds of overlap for OnNear/FadeAway
	lead       float64 // seconds the next Open fades in over (consumed once)

	keySession objc.ID // retained +1 for process safety; see Close
	keys       avKeyService
	// makeSPC builds the FairPlay SPC for a key request; defaults to
	// nativeMakeSPC. Tests inject a stub to run end-to-end offline without
	// valid FairPlay certs or Spotify.
	makeSPC func(ctx context.Context, req objc.ID, appCert []byte, assetHex string) ([]byte, error)

	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
}

// avSimulator says this is an iPhone simulator, which has no FairPlay: asked for
// a key session AVFoundation throws, and the app is gone. Without one only
// what is not encrypted plays.
var avSimulator = os.Getenv("SIMULATOR_UDID") != ""

// NewAVPlayerBackend starts a native AVPlayer backend listening on
// 127.0.0.1:0. It needs no window, WebView or running mygo.App event loop.
func NewAVPlayerBackend() (*AVPlayerBackend, error) {
	if err := avInitFramework(); err != nil {
		return nil, err
	}
	if err := avSetupKeyDelegate(); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var session objc.ID
	if !avSimulator {
		session = avRetainObj(objc.ID(avClasses.AVContentKeySession).Send(avSels.contentKeySessionWithKeySys, avFPSKeySystemConst))
		if session == 0 {
			ln.Close()
			return nil, errors.New("AVContentKeySession creation failed")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &AVPlayerBackend{
		addr:       ln.Addr().String(),
		outs:       make(map[int]*avOut),
		recipients: make(map[uintptr]*avOut),
		keySession: session,
		keys:       NewLicenseClient(),
		ctx:        ctx,
		cancel:     cancel,
	}
	if session != 0 {
		if err := avAttachKeySession(session, b); err != nil {
			cancel()
			ln.Close()
			avReleaseObj(session)
			return nil, err
		}
	}
	b.srv = &http.Server{
		Handler:     b,
		BaseContext: func(net.Listener) context.Context { return b.ctx },
	}
	go func() {
		if err := b.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case <-b.ctx.Done():
			default:
				log.Printf("player: avplayer local HTTP server stopped: %v", err)
			}
		}
	}()
	return b, nil
}

// Addr returns the local 127.0.0.1 address the media proxy listens on.
func (b *AVPlayerBackend) Addr() string { return b.addr }

// SetCache sets the shared segment cache used by the local media proxy.
func (b *AVPlayerBackend) SetCache(c *Cache) {
	b.mu.Lock()
	b.Cache = c
	b.mu.Unlock()
}

// SetCrossfade sets how many seconds a song overlaps the next for OnNear
// triggers and FadeAway ramps; 0 disables near-end crossfade triggers.
func (b *AVPlayerBackend) SetCrossfade(secs float64) {
	if math.IsNaN(secs) || secs < 0 {
		secs = 0
	}
	b.mu.Lock()
	b.crossfade = min(secs, 12)
	b.mu.Unlock()
}

func (b *AVPlayerBackend) crossfadeSecs() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.crossfade
}

// SetLead has the next song opened fade in over lead seconds, consumed by
// that one Open (mirrors Web.SetLead).
func (b *AVPlayerBackend) SetLead(lead float64) {
	if math.IsNaN(lead) || lead < 0 {
		lead = 0
	}
	b.mu.Lock()
	b.lead = lead
	b.mu.Unlock()
}

func (b *AVPlayerBackend) takeLead() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	lead := b.lead
	b.lead = 0
	return lead
}

// Open loads m into a fresh AVPlayer paused at its start (or at the position
// Player seeks to) and returns its Output. Player.open calls Play when it
// wants playback to start.
func (b *AVPlayerBackend) Open(m *spotify.Media) Output {
	if m == nil {
		m = &spotify.Media{}
	}
	defer avPool()()
	lead := b.takeLead()

	b.mu.Lock()
	b.gen++
	gen := b.gen
	b.mu.Unlock()

	o := &avOut{
		b:         b,
		gen:       gen,
		dur:       m.Duration,
		fileID:    m.FileID,
		uri:       m.URI,
		bitrate:   m.Bitrate,
		file:      m.File != "",
		volume:    1,
		rate:      1,
		fadeLevel: 1,
		at:        time.Now(),
		done:      make(chan struct{}),
	}
	o.ctx, o.cancel = context.WithCancel(b.ctx)
	if o.file {
		o.sources = []string{m.File}
	} else {
		o.manifest, o.sources = localManifest(m.Manifest, fmt.Sprintf("/m/%d/", gen))
	}
	if lead > 0 {
		o.leadSecs = lead
		o.fadeInWait = true
		o.fadeLevel = 0
	}

	// Build the AVURLAsset -> AVPlayerItem -> AVPlayer graph. AVPlayer's
	// control methods are thread-safe (and we also serialize them with o.mu).
	assetPath := fmt.Sprintf("/m/%d/track.m3u8", gen)
	if o.file {
		assetPath = fmt.Sprintf("/m/%d/0", gen)
	}
	uStr := avStringObj("http://" + b.addr + assetPath)
	nsurl := avRetainObj(objc.ID(avClasses.NSURL).Send(avSels.URLWithString, uStr))
	avReleaseObj(uStr)
	asset := avRetainObj(objc.ID(avClasses.AVURLAsset).Send(avSels.URLAssetWithURL, nsurl, 0))
	avReleaseObj(nsurl)
	if asset == 0 {
		o.err = "keySystemError keySystemSessionError AVURLAsset init failed"
		o.closed = true
		o.end()
		return o
	}
	item := avRetainObj(objc.ID(avClasses.AVPlayerItem).Send(avSels.playerItemWithAsset, asset))
	player := objc.ID(avClasses.AVPlayer).Send(avSels.alloc).Send(avSels.initWithPlayerItem, item)
	if player == 0 {
		avReleaseObj(asset)
		avReleaseObj(item)
		o.err = "keySystemError keySystemSessionError AVPlayer init failed"
		o.closed = true
		o.end()
		return o
	}
	if avTimePitchTimeDomain != 0 && item.Send(avSels.responds, avSels.setAudioTimePitchAlgorithm) != 0 {
		// Keep pitch constant for podcast rates (explicit rather than relying
		// on SDK-linked version defaults).
		item.Send(avSels.setAudioTimePitchAlgorithm, avTimePitchTimeDomain)
	}
	o.asset, o.item, o.player = asset, item, player
	o.recipientAdded = !o.file && b.keySession != 0
	o.lastVolApplied = float32(o.fadeLevel * o.volume)
	avMsgFloatArg(player, avSels.setVolume, o.lastVolApplied)

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		o.closed = true
		o.end()
		o.teardownObjC()
		return o
	}
	b.outs[o.gen] = o
	if !o.file {
		b.recipients[uintptr(asset)] = o
	}
	b.cur = o
	b.mu.Unlock()

	if o.recipientAdded {
		b.keySession.Send(avSels.addContentKeyRecipient, asset)
	}
	go o.pollLoop()
	return o
}

func (b *AVPlayerBackend) out(gen int) *avOut {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.outs[gen]
}

// Close stops all outputs, removes every content-key recipient from the
// session, detaches the delegate, cancels in-flight CDN/licence HTTP requests
// and closes the local HTTP server. Safe to call multiple times.
func (b *AVPlayerBackend) Close() {
	b.closeOnce.Do(func() {
		b.mu.Lock()
		b.closed = true
		outs := make([]*avOut, 0, len(b.outs))
		for _, o := range b.outs {
			outs = append(outs, o)
		}
		b.mu.Unlock()

		// Cancel first so segment Range fetches and licence exchanges abort.
		b.cancel()
		if b.srv != nil {
			b.srv.Close()
		}
		for _, o := range outs {
			o.Close()
		}
		// keySession is intentionally not -release'd here: AVFoundation's
		// docs warn AVContentKeyRequest use after session dealloc can throw,
		// and SPC callbacks may still be in flight when Close returns. The
		// session is tiny, detached (no recipients, nil delegate) and kept
		// alive for process safety.
		avDetachKeySession(b.keySession, b)
	})
}

func (b *AVPlayerBackend) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	// Only requests addressed to our exact 127.0.0.1 host (not DNS rebinding).
	if r.Host != b.addr {
		http.Error(rw, "forbidden", http.StatusForbidden)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/m/") {
		b.serveMedia(rw, r, strings.TrimPrefix(r.URL.Path, "/m/"))
		return
	}
	http.NotFound(rw, r)
}

// serveMedia serves gen's localized manifest, or passes a byte range of one
// of its parts through from the CDN (mirrors Web.serveMedia).
func (b *AVPlayerBackend) serveMedia(rw http.ResponseWriter, r *http.Request, rest string) {
	g, part, _ := strings.Cut(rest, "/")
	gen, _ := strconv.Atoi(g)
	o := b.out(gen)
	if o == nil || o.isClosed() {
		http.NotFound(rw, r)
		return
	}
	if pl, ok := o.playlists[part]; ok || part == "track.m3u8" {
		if !ok {
			pl = o.manifest
		}
		rw.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		io.WriteString(rw, pl)
		return
	}
	i, err := strconv.Atoi(part)
	if err != nil || i < 0 || i >= len(o.sources) {
		http.NotFound(rw, r)
		return
	}
	src := o.sources[i]
	rg := r.Header.Get("Range")
	b.mu.Lock()
	cache := b.Cache
	b.mu.Unlock()
	if o.file {
		// Podcast MP3 files (tens of MB) aren't cached, as in Web.serveMedia.
		cache = nil
	}
	if cache.serve(rw, src, rg) {
		return
	}
	fetch, source := fetchPart, src
	if o.file {
		fetch, source = getRange, o.went(src)
	}
	res, err := fetch(r, source, rg)
	if o.file {
		res, err = o.follow(r, i, source, rg, res, err)
	}
	if err != nil {
		if res != nil && res.Body != nil {
			res.Body.Close()
		}
		http.Error(rw, err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(h); v != "" {
			rw.Header().Set(h, v)
		}
	}
	rw.WriteHeader(res.StatusCode)
	k := cache.keep(src, rg, res) // nil cache / nil keeping safe (see cache.go)
	_, err = io.Copy(rw, io.TeeReader(res.Body, k))
	k.done(err == nil)
}
