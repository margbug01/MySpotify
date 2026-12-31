//go:build darwin

package player

// avOut is one AVPlayer playing one track's Output. A 50ms goroutine ticker
// polls currentTime / timeControlStatus / duration (no ObjC periodic time
// observer blocks or main-thread KVO needed) and drives position updates,
// natural-end detection, crossfade OnNear and equal-power volume ramps.
//
// Optional interfaces deliberately implemented:
//   - SetRate(float64)                    -> Player's SetRate
//   - OnNear(func()) func()              -> crossfade pre-roll
//   - FadeAway()                         -> outgoing crossfade overlap
//   - Fault() (string, int, time.Duration) -> Player.ended()/failed() routing
// Deliberately NOT implemented: OnSystem (Player's MyGo NowPlaying handles
// media keys), SetEqualizer / SetNormalize+OnLoudness (no verified native PCM
// tap on FairPlay streams; omitting keeps Player from assuming EQ applied).

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
)

const (
	avPollInterval   = 50 * time.Millisecond
	avStartTimeout   = 20 * time.Second
	avSeekConfirmTol = 500 * time.Millisecond
	avSeekTimeout    = time.Second

	avItemFailed = 2 // AVPlayerItemStatusFailed

	avStoppedTicks = 10 // half a second
)

// avStartAfter schedules the start watchdog; tests can run it manually.
var avStartAfter = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }

var _ Output = (*avOut)(nil)

type avOut struct {
	b   *AVPlayerBackend
	gen int
	// Media proxy data (immutable after Open except dur for files, wentTo).
	manifest        string
	playlists       map[string]string
	sources         []string
	fileID          string
	uri             string
	bitrate         int
	licenseOverride string
	file            bool // external unencrypted podcast file (m.File)

	// ObjC handles: owned (+1 each: player via alloc/init, item & asset retained).
	// Only touched under o.mu (except teardown after o.closed=true).
	asset          objc.ID
	item           objc.ID
	player         objc.ID
	recipientAdded bool

	mu         sync.Mutex
	dur        time.Duration
	pos        time.Duration // position at time at
	at         time.Time
	rate       float64 // desired speed (1 = normal)
	running    bool    // audio time advancing (timeControlStatus == Playing)
	playing    bool    // asked to play and has not ended/failed
	closed     bool
	ended      bool // reached natural end in current cycle
	endSent    bool // OnEnd fired in current cycle
	nearSent   bool // OnNear fired in current cycle
	asked      int  // Play/Pause generation, invalidates old start watchdogs
	started    bool // position advanced past heard at least once
	heard      time.Duration
	lastRawPos time.Duration // last polled currentTime (stationary check)
	stillTicks int
	idleTicks  int       // polls it has stood paused, asked to play
	playAt     time.Time // last Play time, for end-detection grace period

	// Seek landing confirmation: AVPlayer seek is async, so Position() keeps
	// reporting the seek target until currentTime lands or seekAt times out.
	seekPending bool
	seekTarget  time.Duration
	seekAt      time.Time

	// Volume & equal-power crossfade levels: effective AVPlayer volume is
	// volume * fadeLevel (multiplicative with Player.fader's SetVolume).
	volume         float64
	fadeLevel      float64
	lastVolApplied float32
	leadSecs       float64 // configured lead fade-in seconds for next Play
	fadeInWait     bool    // lead fade starts once playback actually runs
	fading         bool
	fadeFrom       float64
	fadeTo         float64
	fadeDur        float64 // seconds
	fadeStart      time.Time
	fadingAway     bool // outgoing crossfade track: ramp to 0, no OnEnd/OnNear

	err     string
	licence int
	wait    time.Duration
	onEnd   func()
	onNear  func()
	onHeard func()        // hears that changes has some
	changes []soundChange // when it began and ceased to be heard
	wentTo  string        // cached final redirect URL for podcast file ranges

	// ctx is what the track asks of Spotify's licence service with, cancelled
	// with done as the track closes.
	ctx    context.Context
	cancel context.CancelFunc

	done      chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
}

// end stops the polling and the licence requests of a track closed.
func (o *avOut) end() {
	o.doneOnce.Do(func() {
		close(o.done)
		if o.cancel != nil {
			o.cancel()
		}
	})
}

// avFadeLevel computes the equal-power crossfade curve shared with
// player.html: incoming rises sin(angle), outgoing falls cos(angle), angle
// from 0 to pi/2 over secs.
func avCrossfadeLevel(elapsed, secs float64, incoming bool) float64 {
	if secs <= 0 || math.IsNaN(elapsed) || math.IsNaN(secs) {
		if incoming {
			return 1
		}
		return 0
	}
	frac := min(max(elapsed/secs, 0), 1)
	angle := frac * math.Pi / 2
	if incoming {
		return math.Sin(angle)
	}
	return math.Cos(angle)
}

// avFadeBetween ramps from `from` to `to` over secs using sin/cos easing.
func avFadeBetween(from, to, elapsed, secs float64) float64 {
	if secs <= 0 || math.IsNaN(elapsed) {
		return to
	}
	frac := min(max(elapsed/secs, 0), 1)
	angle := frac * math.Pi / 2
	if to >= from {
		return from + (to-from)*math.Sin(angle)
	}
	return to + (from-to)*math.Cos(angle)
}

// avNearDue mirrors player.html's crossfade pre-roll trigger.
func avNearDue(fadeSecs float64, dur, pos time.Duration, wantPlay, isFile, nearSent bool) bool {
	if nearSent || !wantPlay || isFile || fadeSecs <= 0 || math.IsNaN(fadeSecs) || dur <= 0 {
		return false
	}
	fade := time.Duration(fadeSecs * float64(time.Second))
	if dur <= 3*fade {
		return false
	}
	limit := dur - time.Duration((fadeSecs+0.5)*float64(time.Second))
	return pos >= limit
}

func absAVDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// positionLocked returns the current position; caller holds o.mu.
func (o *avOut) positionLocked(now time.Time) time.Duration {
	p := o.pos
	if o.running {
		d := now.Sub(o.at)
		if d < 0 {
			d = 0
		}
		r := o.rate
		if r <= 0 {
			r = 1
		}
		p += time.Duration(float64(d) * r)
	}
	if p < 0 {
		p = 0
	}
	if o.dur > 0 && p > o.dur {
		p = o.dur
	}
	return p
}

func (o *avOut) effectiveVolumeLocked() float32 {
	v := o.volume * o.fadeLevel
	if math.IsNaN(v) || v < 0 {
		v = 0
	}
	return float32(min(v, 1))
}

// avOutActions are side effects to perform after releasing o.mu.
type avOutActions struct {
	endFn   func()
	nearFn  func()
	soundFn func()
	stopped bool // AVPlayer has paused itself short of the end
}

// noteSoundLocked keeps that the song began or ceased to be heard at at,
// and returns whom to tell once o.mu is released, or nil.
func (o *avOut) noteSoundLocked(at time.Time, faded bool) func() {
	if o.onHeard == nil {
		return nil
	}
	o.changes = append(o.changes, soundChange{at, o.running && o.playing, faded})
	if len(o.changes) > 1 {
		return nil // told already
	}
	return o.onHeard
}

func (o *avOut) onSound(fn func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.onHeard = fn
}

func (o *avOut) takeSound() []soundChange {
	o.mu.Lock()
	defer o.mu.Unlock()
	changes := o.changes
	o.changes = nil
	return changes
}

func (o *avOut) sounding() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.running && o.playing
}

func (o *avOut) faded() {
	o.mu.Lock()
	o.running, o.playing = false, false
	fn := o.noteSoundLocked(time.Now(), true)
	o.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// observeLocked folds one tick of AVPlayer state into o and returns callbacks
// to invoke outside o.mu. Kept pure of ObjC calls so tests drive it directly.
func (o *avOut) observeLocked(now time.Time, cur avCMTime, curOK bool, itemDur time.Duration, itemDurOK bool, tcs uintptr, fadeSecs float64) avOutActions {
	var acts avOutActions
	if o.closed {
		return acts
	}
	if itemDurOK && itemDur > 0 {
		// AVPlayerItem's duration reflects the actual playable media length
		// (and ads/extra content on podcast files), keeping Position and
		// end detection aligned with real playback.
		o.dur = itemDur
	}
	pDur, rawOK := avDurationFromCMTime(cur)
	hasPos := curOK && rawOK

	if o.seekPending {
		landed := hasPos && (absAVDuration(pDur-o.seekTarget) <= avSeekConfirmTol || now.Sub(o.seekAt) >= avSeekTimeout)
		if landed {
			o.seekPending = false
			o.pos, o.at = pDur, now
		}
	} else if hasPos {
		o.pos, o.at = pDur, now
	}

	// Track started for the start watchdog (mirror webOut's heard logic).
	if hasPos && (!o.seekPending || now.Sub(o.seekAt) < avSeekTimeout) {
		if pDur > o.heard {
			o.started = true
		}
		o.heard = pDur
	}

	wasRunning := o.running
	o.running = tcs == avTimeControlPlaying

	// Lead fade-in starts once AVPlayer actually begins playing.
	if o.fadeInWait && o.playing && o.running && !o.fadingAway {
		o.fadeInWait = false
		o.fading = true
		o.fadeFrom, o.fadeTo = o.fadeLevel, 1
		o.fadeStart, o.fadeDur = now, o.leadSecs
	}
	if o.fading {
		o.fadeLevel = avFadeBetween(o.fadeFrom, o.fadeTo, now.Sub(o.fadeStart).Seconds(), o.fadeDur)
		if o.fadeDur <= 0 || now.Sub(o.fadeStart).Seconds() >= o.fadeDur {
			o.fadeLevel = o.fadeTo
			o.fading = false
		}
	}

	// Natural end: asked to play, near track duration, AVPlayer stopped
	// advancing its clock (paused at end rather than Playing) for 4 ticks.
	pos := o.positionLocked(now)
	atTail := o.dur > 0 && pos >= o.dur-500*time.Millisecond && pos <= o.dur+time.Second
	graceOK := now.Sub(o.playAt) >= 500*time.Millisecond
	switch {
	case !o.playing || o.ended || o.err != "" || o.seekPending || o.fadingAway || !atTail || !graceOK:
		o.stillTicks = 0
	case tcs == avTimeControlPlaying:
		o.stillTicks = 0
	default:
		if hasPos && absAVDuration(pDur-o.lastRawPos) < 15*time.Millisecond {
			o.stillTicks++
		} else {
			o.stillTicks = 1
		}
		if o.stillTicks >= 4 {
			o.ended = true
			o.endSent = true
			o.playing, o.running = false, false
			o.pos, o.at = pos, now
			if o.dur > 0 {
				o.pos = o.dur
			}
			if !o.fadingAway {
				acts.endFn = o.onEnd
			}
		}
	}
	if hasPos {
		o.lastRawPos = pDur
	}
	if o.playing && tcs == avTimeControlPaused && graceOK && !atTail && !o.seekPending && !o.fadingAway && o.err == "" {
		o.idleTicks++
		acts.stopped = o.idleTicks == avStoppedTicks
	} else {
		o.idleTicks = 0
	}

	if o.running != wasRunning {
		acts.soundFn = o.noteSoundLocked(now, false)
	}

	if avNearDue(fadeSecs, o.dur, pos, o.playing && !o.ended, o.file, o.nearSent || o.fadingAway) {
		o.nearSent = true
		acts.nearFn = o.onNear
	}
	return acts
}

// pollOnce reads AVPlayer under o.mu, runs observeLocked and applies volume,
// then fires callbacks without holding any lock.
func (o *avOut) pollOnce(now time.Time) {
	defer avPool()()
	fadeSecs := o.b.crossfadeSecs() // b.mu acquired BEFORE o.mu (lock order)
	o.mu.Lock()
	if o.closed || o.player == 0 {
		o.mu.Unlock()
		return
	}
	cur := avMsgCMTimeRet(o.player, avSels.currentTime)
	tcs := uintptr(o.player.Send(avSels.timeControlStatus))
	itemDurCM := avMsgCMTimeRet(o.item, avSels.duration)
	itemDur, itemDurOK := avDurationFromCMTime(itemDurCM)
	fault := ""
	if o.err == "" && o.item.Send(avSels.status) == avItemFailed {
		// It plays no more, and says so nowhere else: the song stayed silent
		// where it was, shown as playing.
		fault = avFault(o.item.Send(avSels.error), "mediaError")
	}
	acts := o.observeLocked(now, cur, true, itemDur, itemDurOK, tcs, fadeSecs)
	if fault == "" && acts.stopped && o.item.Send(avSels.errorLog).Send(avSels.events).Send(avSels.count) != 0 {
		// Out of parts, it asks for them for some 15 seconds, then pauses for
		// good, its item not failed, even once they can be had again.
		fault = "networkError AVPlayer ran out of the song and stopped"
	}
	vol := o.effectiveVolumeLocked()
	if vol != o.lastVolApplied {
		o.lastVolApplied = vol
		avMsgFloatArg(o.player, avSels.setVolume, vol)
	}
	endFn, nearFn := acts.endFn, acts.nearFn
	o.mu.Unlock()

	if acts.soundFn != nil {
		acts.soundFn()
	}

	if fault != "" {
		o.failPlayback(fault)
		return
	}
	if endFn != nil {
		endFn()
	}
	if nearFn != nil {
		nearFn()
	}
}

func (o *avOut) pollLoop() {
	t := time.NewTicker(avPollInterval)
	defer t.Stop()
	for {
		select {
		case <-o.done:
			return
		case now := <-t.C:
			o.pollOnce(now)
		}
	}
}

func (o *avOut) Play() {
	defer avPool()()
	o.mu.Lock()
	if o.closed || o.err != "" || o.fadingAway {
		o.mu.Unlock()
		return
	}
	now := time.Now()
	restart := false
	if o.ended {
		// Playing again after natural end restarts at 0 (like <audio>.play()).
		o.ended, o.endSent, o.nearSent, o.stillTicks = false, false, false, 0
		o.pos, o.at, o.heard = 0, now, 0
		o.seekTarget, o.seekAt, o.seekPending = 0, now, true
		restart = true
	}
	o.playing = true
	o.playAt = now
	o.asked++
	asked := o.asked
	alreadyStarted := o.started
	if o.player != 0 {
		if restart {
			tol := avCMTimeFromDuration(0)
			avMsgSeekTolerant(o.player, avSels.seekTolerant, avCMTimeFromDuration(0), tol, tol)
		}
		o.player.Send(avSels.play)
		if o.rate > 0 && o.rate != 1 {
			avMsgFloatArg(o.player, avSels.setRate, float32(o.rate))
		}
	}
	o.mu.Unlock()

	if !alreadyStarted {
		avStartAfter(avStartTimeout, func() { o.unstarted(asked) })
	}
}

func (o *avOut) unstarted(asked int) {
	o.mu.Lock()
	stuck := !o.closed && o.asked == asked && o.playing && !o.started && o.err == ""
	licence, wait := o.licence, o.wait
	o.mu.Unlock()
	if !stuck {
		return
	}
	msg := fmt.Sprintf("startTimeout no sound after %v (native AVPlayer, licence http=%d)", avStartTimeout, licence)
	o.failLicense(msg, licence, wait)
}

func (o *avOut) Pause() {
	defer avPool()()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return
	}
	now := time.Now()
	o.pos, o.at = o.positionLocked(now), now
	o.playing, o.running = false, false
	o.asked++
	if o.player != 0 {
		o.player.Send(avSels.pause)
	}
}

func (o *avOut) Playing() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.playing
}

func (o *avOut) Seek(t time.Duration) {
	defer avPool()()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return
	}
	if t < 0 {
		t = 0
	}
	if o.dur > 0 && t > o.dur {
		t = o.dur
	}
	now := time.Now()
	o.pos, o.at, o.heard = t, now, t
	o.seekTarget, o.seekAt, o.seekPending = t, now, true
	o.nearSent, o.ended, o.endSent, o.stillTicks = false, false, false, 0
	if o.player != 0 {
		tol := avCMTimeFromDuration(0)
		avMsgSeekTolerant(o.player, avSels.seekTolerant, avCMTimeFromDuration(t), tol, tol)
	}
}

func (o *avOut) Position() time.Duration {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.positionLocked(time.Now())
}

func (o *avOut) Duration() time.Duration {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.dur
}

func (o *avOut) SetVolume(v float64) {
	defer avPool()()
	if math.IsNaN(v) {
		v = 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.volume = min(max(v, 0), 1)
	vol := o.effectiveVolumeLocked()
	o.lastVolApplied = vol
	if !o.closed && o.player != 0 {
		avMsgFloatArg(o.player, avSels.setVolume, vol)
	}
}

// SetRate plays faster or slower, pitch kept by AVAudioTimePitchAlgorithmTimeDomain.
// When paused we store r and apply it on Play (setting non-zero rate on a
// paused AVPlayer would start playback immediately).
func (o *avOut) SetRate(r float64) {
	defer avPool()()
	if math.IsNaN(r) || r <= 0 {
		r = 1
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	o.pos, o.at, o.rate = o.positionLocked(now), now, r
	if !o.closed && o.player != 0 && o.playing {
		avMsgFloatArg(o.player, avSels.setRate, float32(r))
	}
}

func (o *avOut) OnEnd(fn func()) (off func()) {
	o.mu.Lock()
	o.onEnd = fn
	failed := o.err != ""
	o.mu.Unlock()
	if failed && fn != nil {
		fn()
	}
	return func() {
		o.mu.Lock()
		o.onEnd = nil
		o.mu.Unlock()
	}
}

func (o *avOut) OnNear(fn func()) (off func()) {
	o.mu.Lock()
	o.onNear = fn
	o.mu.Unlock()
	return func() {
		o.mu.Lock()
		o.onNear = nil
		o.mu.Unlock()
	}
}

// FadeAway fades the outgoing crossfade song to silence over the configured
// crossfade duration; Player closes it shortly afterwards.
func (o *avOut) FadeAway() {
	secs := o.b.crossfadeSecs() // b.mu before o.mu
	if secs <= 0 {
		secs = 3
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed || o.fadingAway {
		return
	}
	o.fadingAway = true
	o.fadeInWait = false
	o.fading = true
	o.fadeFrom, o.fadeTo = o.fadeLevel, 0
	o.fadeDur, o.fadeStart = secs, time.Now()
}

func (o *avOut) Close() {
	o.closeOnce.Do(func() {
		defer avPool()()
		o.mu.Lock()
		o.closed = true
		o.playing, o.running = false, false
		player, item, asset, recipientAdded := o.player, o.item, o.asset, o.recipientAdded
		o.player, o.item, o.asset = 0, 0, 0
		o.mu.Unlock()
		o.end()

		if player != 0 {
			player.Send(avSels.pause)
			player.Send(avSels.replaceCurrentItem, 0)
		}
		b := o.b
		b.mu.Lock()
		if b.outs[o.gen] == o {
			delete(b.outs, o.gen)
		}
		if asset != 0 {
			if m, ok := b.recipients[uintptr(asset)]; ok && m == o {
				delete(b.recipients, uintptr(asset))
			}
		}
		if b.cur == o {
			b.cur = nil
		}
		b.mu.Unlock()

		if recipientAdded && b.keySession != 0 && asset != 0 {
			b.keySession.Send(avSels.removeContentKeyRecipient, asset)
		}
		avReleaseObj(player)
		avReleaseObj(item)
		avReleaseObj(asset)
	})
}

// teardownObjC cleans up ObjC objects of an avOut that never became visible
// (Open failure paths before maps were populated). No locks held by callers.
func (o *avOut) teardownObjC() {
	if o.player != 0 {
		o.player.Send(avSels.pause)
		o.player.Send(avSels.replaceCurrentItem, 0)
	}
	avReleaseObj(o.player)
	avReleaseObj(o.item)
	avReleaseObj(o.asset)
	o.player, o.item, o.asset = 0, 0, 0
}

func (o *avOut) isClosed() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.closed
}

// Fault returns why the track could not play, "" if it could, with how the
// licence service last answered and its requested wait.
func (o *avOut) Fault() (msg string, licence int, wait time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.err, o.licence, o.wait
}

// answered records how the licence service answered the track's request, 0
// if no usable answer came. nil-safe like webOut.answered.
func (o *avOut) answered(status int, wait time.Duration) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.licence, o.wait = status, wait
	o.mu.Unlock()
}

// failLicense records a terminal licence/transport failure with explicit
// HTTP status and Retry-After, then notifies OnEnd once.
func (o *avOut) failLicense(msg string, licence int, wait time.Duration) {
	o.mu.Lock()
	if o.closed || o.err != "" {
		o.mu.Unlock()
		return
	}
	o.err, o.licence, o.wait = msg, licence, wait
	o.playing, o.running = false, false
	if o.player != 0 {
		o.player.Send(avSels.pause)
	}
	end := o.onEnd
	o.mu.Unlock()

	log.Printf("player: avplayer track %d error: %s (licence=%d, wait=%v)", o.gen, msg, licence, wait)
	if end != nil {
		end()
	}
}

// failPlayback records a playback/session error (e.g. didFailWithError)
// without overwriting a licence status already recorded. OnEnd fires once.
func (o *avOut) failPlayback(msg string) {
	o.mu.Lock()
	if o.closed || o.err != "" {
		o.mu.Unlock()
		return
	}
	o.err = msg
	o.playing, o.running = false, false
	if o.player != 0 {
		o.player.Send(avSels.pause)
	}
	end := o.onEnd
	o.mu.Unlock()

	log.Printf("player: avplayer track %d playback error: %s", o.gen, msg)
	if end != nil {
		end()
	}
}

// went and follow mirror webOut's podcast redirect caching (see web.go):
// podcasts redirect through several hops taking seconds, and AVPlayer asks
// for byte ranges many times as it starts.
func (o *avOut) went(source string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.wentTo != "" {
		return o.wentTo
	}
	return source
}

func (o *avOut) follow(r *http.Request, i int, source, rg string, res *http.Response, err error) (*http.Response, error) {
	if (err != nil || !answers(res)) && source != o.sources[i] {
		if err == nil {
			res.Body.Close()
		}
		o.mu.Lock()
		o.wentTo = ""
		o.mu.Unlock()
		source = o.sources[i]
		res, err = getRange(r, source, rg)
	}
	if err == nil && answers(res) && res.Request != nil && res.Request.URL.String() != source {
		o.mu.Lock()
		o.wentTo = res.Request.URL.String()
		o.mu.Unlock()
	}
	return res, err
}
