//go:build darwin

package player

import (
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"syscall"
	"vinyl/internal/spotify"
)

func TestAVCrossfadeLevelCurve(t *testing.T) {
	const eps = 1e-9
	if v := avCrossfadeLevel(0, 5, true); math.Abs(v-0) > eps {
		t.Errorf("incoming at t=0 = %v, want 0", v)
	}
	if v := avCrossfadeLevel(5, 5, true); math.Abs(v-1) > eps {
		t.Errorf("incoming at t=secs = %v, want 1", v)
	}
	if v := avCrossfadeLevel(0, 5, false); math.Abs(v-1) > eps {
		t.Errorf("outgoing at t=0 = %v, want 1", v)
	}
	if v := avCrossfadeLevel(5, 5, false); math.Abs(v-0) > eps {
		t.Errorf("outgoing at t=secs = %v, want 0", v)
	}
	for _, frac := range []float64{0, 0.1, 0.25, 0.5, 0.75, 0.9, 1} {
		in := avCrossfadeLevel(frac*5, 5, true)
		out := avCrossfadeLevel(frac*5, 5, false)
		if math.Abs(in*in+out*out-1) > eps {
			t.Errorf("equal-power sum violated at frac=%v: in=%v out=%v", frac, in, out)
		}
	}
	if v := avCrossfadeLevel(0, 0, true); v != 1 {
		t.Errorf("zero secs incoming = %v", v)
	}
	if v := avCrossfadeLevel(0, 0, false); v != 0 {
		t.Errorf("zero secs outgoing = %v", v)
	}
	// Monotonicity and bounds of avFadeBetween.
	prevIn := -1.0
	prevOut := 2.0
	for i := 0; i <= 20; i++ {
		el := float64(i) * 0.25
		in := avFadeBetween(0, 1, el, 5)
		out := avFadeBetween(0.8, 0.1, el, 5)
		if in < prevIn-1e-12 || in < 0 || in > 1 {
			t.Fatalf("incoming fade not monotonic/bounded at %v: %v", el, in)
		}
		if out > prevOut+1e-12 || out < 0.1-1e-12 {
			t.Fatalf("outgoing fade not monotonic/bounded at %v: %v", el, out)
		}
		prevIn, prevOut = in, out
	}
	if v := avFadeBetween(0.2, 0.9, 0, 0); v != 0.9 {
		t.Errorf("zero dur fadeBetween = %v", v)
	}
}

func TestAVNearDueTrigger(t *testing.T) {
	_ = avNearDue
	if avNearDue(0, 60*time.Second, 58*time.Second, true, false, false) {
		t.Error("crossfade off must not fire near")
	}
	if avNearDue(5, 60*time.Second, 54*time.Second+400*time.Millisecond, true, false, false) {
		t.Error("before limit should not fire near")
	}
	if !avNearDue(5, 60*time.Second, 54*time.Second+500*time.Millisecond, true, false, false) {
		t.Error("at limit (dur - fadeSecs - 0.5) should fire near")
	}
	if avNearDue(5, 60*time.Second, 58*time.Second, true, false, true) {
		t.Error("nearSent already true must not fire twice")
	}
	if avNearDue(5, 60*time.Second, 58*time.Second, false, false, false) {
		t.Error("not playing must not fire near")
	}
	if avNearDue(5, 60*time.Second, 58*time.Second, true, true, false) {
		t.Error("podcast file must not fire near")
	}
	if avNearDue(5, 15*time.Second, 14*time.Second, true, false, false) {
		t.Error("duration <= fadeSecs*3 must not fire near")
	}
}

func TestAVOutObserveNaturalEndOnceAndSeekReset(t *testing.T) {
	base := time.Unix(1000, 0)
	var endCalls, nearCalls int32
	o := &avOut{
		dur:       60 * time.Second,
		pos:       50 * time.Second,
		at:        base,
		volume:    1,
		fadeLevel: 1,
		rate:      1,
		playing:   true,
		playAt:    base.Add(-2 * time.Second),
		onEnd:     func() { atomic.AddInt32(&endCalls, 1) },
		onNear:    func() { atomic.AddInt32(&nearCalls, 1) },
	}
	o.mu.Lock()
	defer o.mu.Unlock()

	// Mid-track paused/stalled ticks never end the track.
	for i := 0; i < 10; i++ {
		acts := o.observeLocked(base.Add(time.Duration(i)*50*time.Millisecond), avCMTimeFromDuration(50*time.Second), true, 0, false, avTimeControlPaused, 0)
		if acts.endFn != nil {
			t.Fatal("mid-track stall produced endFn")
		}
	}

	// Move near end with crossfade 5s: OnNear fires once only.
	now := base.Add(time.Second)
	o.pos, o.at = 55*time.Second, now
	acts := o.observeLocked(now, avCMTimeFromDuration(55*time.Second), true, 0, false, avTimeControlPlaying, 5)
	if acts.nearFn == nil {
		t.Fatal("expected nearFn near end")
	}
	acts.nearFn()
	acts = o.observeLocked(now.Add(50*time.Millisecond), avCMTimeFromDuration(55050*time.Millisecond), true, 0, false, avTimeControlPlaying, 5)
	if acts.nearFn != nil {
		t.Fatal("nearFn fired twice in one cycle")
	}

	// At tail still marked Playing -> not ended.
	for i := 0; i < 5; i++ {
		o.observeLocked(now.Add(time.Duration(i)*50*time.Millisecond), avCMTimeFromDuration(60*time.Second), true, 0, false, avTimeControlPlaying, 5)
	}
	// Now AVPlayer paused itself at duration: 4 stationary ticks end it once.
	tailNow := now.Add(2 * time.Second)
	o.pos, o.at = 60*time.Second, tailNow
	for i := 0; i < 3; i++ {
		a := o.observeLocked(tailNow.Add(time.Duration(i)*50*time.Millisecond), avCMTimeFromDuration(60*time.Second), true, 0, false, avTimeControlPaused, 5)
		if a.endFn != nil {
			t.Fatalf("endFn fired early on tick %d", i+1)
		}
	}
	a := o.observeLocked(tailNow.Add(150*time.Millisecond), avCMTimeFromDuration(60*time.Second), true, 0, false, avTimeControlPaused, 5)
	if a.endFn == nil {
		t.Fatal("4th stationary tail tick should produce endFn")
	}
	a.endFn()
	if o.playing || o.running || !o.ended {
		t.Fatalf("after end state: playing=%v running=%v ended=%v", o.playing, o.running, o.ended)
	}
	if a2 := o.observeLocked(tailNow.Add(300*time.Millisecond), avCMTimeFromDuration(60*time.Second), true, 0, false, avTimeControlPaused, 5); a2.endFn != nil {
		t.Fatal("end fired twice without Seek")
	}

	// Seek(0) resets ended/endSent so a subsequent cycle can end again.
	o.mu.Unlock()
	o.Seek(0)
	o.mu.Lock()
	if o.ended || o.endSent || o.nearSent {
		t.Fatalf("Seek did not reset flags: ended=%v endSent=%v nearSent=%v", o.ended, o.endSent, o.nearSent)
	}
	o.playing, o.playAt = true, tailNow
	o.seekPending = false
	t2 := tailNow.Add(2 * time.Second)
	o.pos, o.at = 60*time.Second, t2
	for i := 0; i < 4; i++ {
		a = o.observeLocked(t2.Add(time.Duration(i)*50*time.Millisecond), avCMTimeFromDuration(60*time.Second), true, 0, false, avTimeControlPaused, 0)
	}
	if a.endFn == nil {
		t.Fatal("second cycle after Seek did not end again")
	}
	a.endFn()
	if atomic.LoadInt32(&endCalls) != 2 {
		t.Fatalf("onEnd called %d times, want 2 (one per playback cycle)", endCalls)
	}
	if atomic.LoadInt32(&nearCalls) != 1 {
		t.Fatalf("nearCalls = %d, want 1", nearCalls)
	}
}

func TestAVOutPositionExtrapolation(t *testing.T) {
	base := time.Unix(2000, 0)
	o := &avOut{dur: 100 * time.Second, pos: 10 * time.Second, at: base, running: true, rate: 2}
	if got := o.positionLocked(base.Add(3 * time.Second)); got != 16*time.Second {
		t.Errorf("2x position after 3s = %v, want 16s", got)
	}
	o.rate = 1
	if got := o.positionLocked(base.Add(3 * time.Second)); got != 13*time.Second {
		t.Errorf("1x position after 3s = %v, want 13s", got)
	}
	o.pos = 99 * time.Second
	if got := o.positionLocked(base.Add(3 * time.Second)); got != 100*time.Second {
		t.Errorf("clamped at duration: got %v, want 100s", got)
	}
	o.running = false
	o.pos = -time.Second
	if got := o.positionLocked(base.Add(time.Second)); got != 0 {
		t.Errorf("clamped at 0: got %v", got)
	}
}

func TestAVOutControlMethodsAndVolumeOnAVPlayer(t *testing.T) {
	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	m := &spotify.Media{
		Manifest: "#EXTM3U\nhttps://cdn.invalid.test/seg.m4s\n",
		Duration: 180 * time.Second,
		FileID:   strings.Repeat("a", 40),
	}
	// Note: no network request is made by Open or these object methods.
	o := b.Open(m).(*avOut)
	t.Cleanup(o.Close)
	if o.Playing() {
		t.Fatal("Open must not auto-play")
	}
	if o.Duration() != 180*time.Second || o.Position() != 0 {
		t.Fatalf("initial dur=%v pos=%v", o.Duration(), o.Position())
	}
	if msg, lic, wait := o.Fault(); msg != "" || lic != 0 || wait != 0 {
		t.Fatalf("initial Fault = %q, %d, %v", msg, lic, wait)
	}

	o.SetVolume(0.6)
	o.mu.Lock()
	gotVol := avMsgFloatRet(o.player, avSels.volume)
	o.mu.Unlock()
	if math.Abs(float64(gotVol)-0.6) > 0.01 {
		t.Fatalf("AVPlayer volume after SetVolume(0.6) = %v", gotVol)
	}
	o.SetVolume(5)
	o.mu.Lock()
	gotVol = avMsgFloatRet(o.player, avSels.volume)
	o.mu.Unlock()
	if math.Abs(float64(gotVol)-1) > 0.01 {
		t.Fatalf("clamped high volume = %v, want 1", gotVol)
	}
	o.SetVolume(0.5)

	// SetRate while paused stores rate and does NOT start AVPlayer rate.
	o.SetRate(2)
	o.mu.Lock()
	avRate := avMsgFloatRet(o.player, avSels.rate)
	o.mu.Unlock()
	if avRate > 0.001 {
		t.Fatalf("SetRate while paused started AVPlayer rate: %v", avRate)
	}
	o.Play()
	if !o.Playing() {
		t.Fatal("Play did not set Playing")
	}
	o.mu.Lock()
	avRate = avMsgFloatRet(o.player, avSels.rate)
	o.mu.Unlock()
	if math.Abs(float64(avRate)-2) > 0.05 {
		t.Fatalf("AVPlayer rate after Play with rate=2: %v, want ~2", avRate)
	}
	o.SetRate(1.25)
	o.mu.Lock()
	avRate = avMsgFloatRet(o.player, avSels.rate)
	o.mu.Unlock()
	if math.Abs(float64(avRate)-1.25) > 0.05 {
		t.Fatalf("SetRate(1.25) while playing: AVPlayer rate = %v", avRate)
	}
	o.SetRate(0) // defaults to 1
	o.mu.Lock()
	if o.rate != 1 {
		t.Fatalf("SetRate(0) internal rate = %v, want 1", o.rate)
	}
	o.mu.Unlock()

	o.Seek(30 * time.Second)
	if p := o.Position(); absAVDuration(p-30*time.Second) > 200*time.Millisecond {
		t.Fatalf("Position after Seek(30s) = %v", p)
	}
	o.Seek(-time.Second)
	if p := o.Position(); p > 300*time.Millisecond {
		t.Fatalf("Position after Seek(-1s) = %v, want ~0", p)
	}
	o.Seek(500 * time.Second)
	if p := o.Position(); p < 179*time.Second || p > 180*time.Second {
		t.Fatalf("Seek past end Position = %v, want <=180s and ~180s", p)
	}
	o.Pause()
	if o.Playing() {
		t.Fatal("Pause did not clear Playing")
	}

	// Idempotent Close and safe post-Close calls.
	o.Close()
	o.Close()
	if !o.isClosed() {
		t.Fatal("Close did not mark closed")
	}
	o.Play()
	o.Pause()
	o.Seek(time.Second)
	o.SetVolume(0.3)
	o.SetRate(2)
	b.Close()
	b.Close() // backend Close idempotent
}

func TestAVUnstartedWatchdogAndFaultRouting(t *testing.T) {
	// Capture scheduled watchdogs without sleeping.
	origAfter := avStartAfter
	defer func() { avStartAfter = origAfter }()
	var pending []func()
	avStartAfter = func(d time.Duration, fn func()) {
		if d != avStartTimeout {
			t.Errorf("start watchdog delay = %v, want %v", d, avStartTimeout)
		}
		pending = append(pending, fn)
	}

	o := &avOut{dur: 60 * time.Second, volume: 1, rate: 1, fadeLevel: 1, done: make(chan struct{})}
	var ends int32
	o.OnEnd(func() { atomic.AddInt32(&ends, 1) })
	o.Play()
	if len(pending) != 1 {
		t.Fatalf("Play scheduled %d watchdogs, want 1", len(pending))
	}
	pending[0]() // position never advanced -> startTimeout
	msg, lic, wait := o.Fault()
	if !strings.HasPrefix(msg, "startTimeout ") {
		t.Fatalf("unstarted Fault msg = %q", msg)
	}
	if lic != 0 || wait != 0 {
		t.Fatalf("unstarted Fault licence/wait = %d/%v", lic, wait)
	}
	if o.Playing() || atomic.LoadInt32(&ends) != 1 {
		t.Fatalf("unstarted playing=%v ends=%d", o.Playing(), ends)
	}
	// Late OnEnd registration after failure fires once immediately (like webOut).
	var late int32
	off := o.OnEnd(func() { atomic.AddInt32(&late, 1) })
	if late != 1 {
		t.Fatalf("late OnEnd after error called %d times, want 1", late)
	}
	off()

	// Quota/network failure semantics vs player.go failed()/pageNetFault():
	o429 := &avOut{done: make(chan struct{})}
	o429.failLicense("keySystemError keySystemLicenseRequestFailed http=429", 429, 7*time.Second)
	m429, l429, w429 := o429.Fault()
	if m429 != "keySystemError keySystemLicenseRequestFailed http=429" || l429 != 429 || w429 != 7*time.Second {
		t.Fatalf("429 Fault = %q, %d, %v", m429, l429, w429)
	}
	if pageNetFault(m429, l429) {
		t.Error("429 must NOT be classified pageNetFault (must throttle via licence==429)")
	}
	m503, l503, _ := func() (string, int, time.Duration) {
		x := &avOut{done: make(chan struct{})}
		x.failLicense("keySystemError keySystemLicenseRequestFailed http=503", 503, 0)
		return x.Fault()
	}()
	if l503 < 500 || pageNetFault(m503, l503) {
		t.Error("503 must route to outage via licence>=500, not pageNetFault")
	}
	// Status 0 network failure: pageNetFault must return true so Player takes
	// offline/flaky retry path instead of skipping tracks.
	onet := &avOut{done: make(chan struct{})}
	onet.failLicense("keySystemError keySystemLicenseRequestFailed", 0, 0)
	mnet, lnet, _ := onet.Fault()
	if !pageNetFault(mnet, lnet) {
		t.Errorf("status-0 key error must satisfy pageNetFault: msg=%q licence=%d", mnet, lnet)
	}
	if pageNetFault("keySystemError keySystemLicenseRequestFailed http=403", 403) {
		t.Error("403 must not be pageNetFault")
	}

	// Once failed, unstarted cannot overwrite a licence HTTP failure and
	// further failures fire OnEnd at most once.
	o429.mu.Lock()
	o429.asked = 3
	o429.playing = true
	o429.mu.Unlock()
	o429.unstarted(3)
	// Simulate unstarted timer already scheduled with same asked:
	o429b := &avOut{done: make(chan struct{}), onEnd: func() { atomic.AddInt32(&ends, 10) }}
	o429b.Play()
	o429b.failLicense("keySystemError keySystemLicenseRequestFailed http=429", 429, 3*time.Second)
	o429b.unstarted(o429b.asked)
	if m, l, w := o429b.Fault(); m != "keySystemError keySystemLicenseRequestFailed http=429" || l != 429 || w != 3*time.Second {
		t.Fatalf("unstarted overwrote existing 429 Fault: %q, %d, %v", m, l, w)
	}
	if got := atomic.LoadInt32(&ends); got != 11 { // 1 from o + 10 from o429b
		t.Fatalf("OnEnd fired unexpectedly more than once: ends=%d", got)
	}

	// OnNear off unsubscribe.
	nearCalled := false
	offNear := o429.OnNear(func() { nearCalled = true })
	offNear()
	o429.mu.Lock()
	fn := o429.onNear
	o429.mu.Unlock()
	if fn != nil || nearCalled {
		t.Error("OnNear off() did not unsubscribe")
	}
}

// What AVFoundation autoreleases as a player is polled is let go: on a Go
// thread, which has no pool, it piled up for as long as Vinyl ran.
func TestAVPollLeavesNothingAutoreleased(t *testing.T) {
	avLoopbackHTTPForTests(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "testdata/seek.mp3") }))
	defer srv.Close()
	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	o := b.Open(&spotify.Media{File: srv.URL + "/a.mp3", Duration: 5 * time.Second}).(*avOut)
	defer o.Close()

	// An object autoreleased on this thread outside a pool would stay retained.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	probe := avStringObj(strings.Repeat("a string too long for a tagged pointer ", 2))
	defer avReleaseObj(probe)
	count := objc.RegisterName("retainCount")
	before := objc.Send[uint](probe, count)
	func() {
		defer avPool()()
		avRetainObj(probe).Send(objc.RegisterName("autorelease"))
	}()
	if after := objc.Send[uint](probe, count); after != before {
		t.Fatalf("avPool left an object retained %d times, %d before", after, before)
	}
	pending := avPendingReleases(t)
	for range 100 {
		o.pollOnce(time.Now())
	}
	if after := avPendingReleases(t); after != pending {
		t.Fatalf("100 polls left %d objects more to release", after-pending)
	}
}

// avPendingReleases is how many objects this thread has yet to release, as
// the Objective-C runtime prints it.
func avPendingReleases(t *testing.T) int {
	t.Helper()
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	var show func()
	purego.RegisterLibFunc(&show, lib, "_objc_autoreleasePoolPrint")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	out := make(chan string)
	go func() { b, _ := io.ReadAll(r); out <- string(b) }()
	stderr, err := syscall.Dup(2)
	if err != nil {
		t.Fatal(err)
	}
	syscall.Dup2(int(w.Fd()), 2)
	show()
	syscall.Dup2(stderr, 2)
	syscall.Close(stderr)
	w.Close()
	m := regexp.MustCompile(`(\d+) releases pending`).FindStringSubmatch(<-out)
	if m == nil {
		t.Fatal("the runtime did not say what is pending")
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// A song whose item fails says so, as the network's failure that it is, and
// so does one AVPlayer stops short of its end once out of parts, though not
// one paused otherwise: they stayed silent, shown as playing.
func TestAVFailureOfTheItemIsAFault(t *testing.T) {
	avLoopbackHTTPForTests(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	defer srv.Close()
	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	o := b.Open(&spotify.Media{File: srv.URL + "/a.mp3", Duration: 5 * time.Second}).(*avOut)
	defer o.Close()
	o.SetVolume(0)
	o.Play()
	if !avWaitCond(t, 10*time.Second, func() bool { msg, _, _ := o.Fault(); return msg != "" }) {
		t.Fatal("the item failed and the song went on as if playing")
	}
	if msg, licence, _ := o.Fault(); !pageNetFault(msg, licence) || o.Playing() {
		t.Fatalf("fault %q, playing %v; want one to try again for", msg, o.Playing())
	}

	start := time.Unix(1700000000, 0)
	x := &avOut{dur: time.Minute, volume: 1, rate: 1, fadeLevel: 1, playing: true, playAt: start}
	stops := func(tcs uintptr, from time.Duration) (stopped int) {
		for i := range 40 {
			at := start.Add(from + time.Duration(i)*avPollInterval)
			if x.observeLocked(at, avCMTimeFromDuration(15*time.Second), true, 0, false, tcs, 0).stopped {
				stopped++
			}
		}
		return stopped
	}
	if n := stops(avTimeControlWaiting, time.Second); n != 0 {
		t.Fatalf("waiting for parts: said to have stopped %d times", n)
	}
	if n := stops(avTimeControlPaused, 4*time.Second); n != 1 {
		t.Fatalf("paused by itself: said to have stopped %d times, want once", n)
	}
	x.playing = false
	if n := stops(avTimeControlPaused, 8*time.Second); n != 0 {
		t.Fatalf("paused by the listener: said to have stopped %d times", n)
	}
}

// Only the time a song is heard counts in the listening history: not that before it starts,
// nor while it waits for more of the song.
func TestAVSoundChanges(t *testing.T) {
	now := time.Now()
	told := 0
	o := &avOut{playing: true, rate: 1, volume: 1, fadeLevel: 1, dur: time.Minute, playAt: now}
	o.onSound(func() { told++ })
	for i, tcs := range []uintptr{avTimeControlWaiting, avTimeControlPlaying, avTimeControlPlaying, avTimeControlWaiting} {
		acts := o.observeLocked(now.Add(time.Duration(i)*time.Second), avCMTimeFromDuration(time.Duration(i)*time.Second), true, 0, false, tcs, 0)
		if acts.soundFn != nil {
			acts.soundFn()
		}
		if o.sounding() != (tcs == avTimeControlPlaying) {
			t.Errorf("poll %d: sounding %v", i, o.sounding())
		}
	}
	changes := o.takeSound()
	if told != 1 || len(changes) != 2 || !changes[0].running || !changes[0].at.Equal(now.Add(time.Second)) ||
		changes[1].running || !changes[1].at.Equal(now.Add(3*time.Second)) {
		t.Fatalf("told %d times of %+v", told, changes)
	}
}
