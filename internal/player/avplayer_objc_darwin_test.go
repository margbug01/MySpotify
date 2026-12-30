//go:build darwin

package player

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	avTestCFOnce      sync.Once
	avTestRunInMode   func(uintptr, float64, uint8) int32
	avTestDefaultMode uintptr
)

// avTestPumpMain pumps the main CFRunLoop so AVPlayerItem status/KVO and main
// queue callbacks advance during headless `go test` (the package's TestMain
// parks the main thread on Go channels rather than a runloop). In the real
// app, NSApplication's main runloop runs continuously.
func avTestPumpMain(t *testing.T, d time.Duration) {
	t.Helper()
	avTestCFOnce.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LOCAL|purego.RTLD_NOW)
		if err != nil {
			t.Fatalf("dlopen CoreFoundation: %v", err)
		}
		purego.RegisterLibFunc(&avTestRunInMode, cf, "CFRunLoopRunInMode")
		addr, err := purego.Dlsym(cf, "kCFRunLoopDefaultMode")
		if err != nil {
			t.Fatalf("dlsym kCFRunLoopDefaultMode: %v", err)
		}
		avTestDefaultMode = *(*uintptr)(avUintptrToPointer(addr))
	})
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		done := make(chan struct{})
		mainCalls <- func() {
			avTestRunInMode(avTestDefaultMode, 0.01, 1)
			close(done)
		}
		<-done
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAVCMTimeConversion(t *testing.T) {
	if got := unsafe.Sizeof(avCMTime{}); got != 24 {
		t.Fatalf("sizeof(avCMTime) = %d, want 24", got)
	}
	cases := []struct {
		name string
		in   avCMTime
		want time.Duration
		ok   bool
	}{
		{"zero valid", avCMTime{Value: 0, Timescale: 1, Flags: 1}, 0, true},
		{"1.5s", avCMTime{Value: 1500, Timescale: 1000, Flags: 1}, 1500 * time.Millisecond, true},
		{"2.5s timescale 2", avCMTime{Value: 5, Timescale: 2, Flags: 1}, 2500 * time.Millisecond, true},
		{"rounded valid flag 3", avCMTime{Value: 3, Timescale: 1, Flags: 3}, 3 * time.Second, true},
		{"invalid flags 0", avCMTime{Value: 100, Timescale: 100}, 0, false},
		{"timescale zero", avCMTime{Value: 100, Timescale: 0, Flags: 1}, 0, false},
		{"timescale negative", avCMTime{Value: 100, Timescale: -10, Flags: 1}, 0, false},
		{"indefinite flags 17", avCMTime{Value: 0, Timescale: 0, Flags: 17}, 0, false},
		{"pos inf", avCMTime{Value: 1, Timescale: 1, Flags: 5}, 0, false},
		{"neg inf", avCMTime{Value: -1, Timescale: 1, Flags: 9}, 0, false},
	}
	for _, tc := range cases {
		got, ok := avDurationFromCMTime(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	for _, d := range []time.Duration{0, time.Millisecond, 123456*time.Millisecond + 789*time.Microsecond, time.Hour} {
		back, ok := avDurationFromCMTime(avCMTimeFromDuration(d))
		if !ok || absAVDuration(back-d) > time.Microsecond {
			t.Errorf("roundtrip %v -> %v (ok=%v)", d, back, ok)
		}
	}
	if neg := avCMTimeFromDuration(-time.Second); neg.Value != 0 || neg.Timescale != 1000000 {
		t.Errorf("negative duration CMTime = %+v, want clamped 0", neg)
	}
}

func TestAVAssetHexAndContentIdentifier(t *testing.T) {
	hex40 := "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct{ raw, fallback, want string }{
		{"skd://" + hex40, "fallback", hex40},
		{"skd://" + "ABCDEF0123456789ABCDEF0123456789ABCDEF12" + "?foo=1", "fallback", "ABCDEF0123456789ABCDEF0123456789ABCDEF12"},
		{"  skd://00aabbcc  ", "fb", "00aabbcc"},
		{hex40, "fb", hex40}, // bare hex accepted
		{"skd://not-hex-at-all", "fb", "fb"},
		{"", "fb", "fb"},
	} {
		if got := avAssetHex(tc.raw, tc.fallback); got != tc.want {
			t.Errorf("avAssetHex(%q, %q) = %q, want %q", tc.raw, tc.fallback, got, tc.want)
		}
	}

	if err := avInitFramework(); err != nil {
		t.Fatal(err)
	}
	// Default hook returns NSData of the bare hex string.
	reqID := avStringObj("skd://" + hex40)
	defer avReleaseObj(reqID)
	got := avSPCContentIdentifier(reqID, hex40)
	if got == 0 || got == reqID {
		avReleaseObj(got)
		t.Fatalf("default avSPCContentIdentifier must return a new NSData, got %#x for %#x", uintptr(got), uintptr(reqID))
	}
	if b := avDataBytes(got); !bytes.Equal(b, []byte(hex40)) {
		t.Errorf("default contentIdentifier bytes = %q, want %q", b, hex40)
	}
	avReleaseObj(got)
	// Fallback with bare hex assetHex: NSData of assetHex bytes.
	fb := avSPCContentIdentifier(0, "deadbeef")
	if fb == 0 {
		t.Fatal("fallback contentIdentifier is nil")
	}
	if b := avDataBytes(fb); !bytes.Equal(b, []byte("deadbeef")) {
		t.Errorf("fallback bytes = %q, want %q", b, "deadbeef")
	}
	avReleaseObj(fb)

	// Hex variant helper produces NSData of hex bytes.
	hx := avSPCContentIdentifierHex(reqID, hex40)
	if b := avDataBytes(hx); !bytes.Equal(b, []byte(hex40)) {
		t.Errorf("hex contentIdentifier bytes len=%d, want %d", len(b), len(hex40))
	}
	avReleaseObj(hx)

	// String helpers, NSData binary copy, NSError creation.
	bin := []byte{0, 1, 2, 0, 255, 128, 7}
	nd := avNSDataFromBytes(bin)
	gotBin := avDataBytes(nd)
	avReleaseObj(nd)
	bin[0] = 99 // mutating original slice after dataWithBytes must not affect NSData
	if !bytes.Equal(gotBin, []byte{0, 1, 2, 0, 255, 128, 7}) {
		t.Errorf("NSData bytes = %v", gotBin)
	}
	if e := avTestEmptyNSDataBytes(); len(e) != 0 {
		t.Errorf("empty NSData = %v", e)
	}
	errObj := avNSError("dev.margbug.vinyl.test", 42, "synthetic failure")
	txt := avNSErrorText(errObj)
	avReleaseObj(errObj)
	if !strings.Contains(txt, "synthetic failure") || !strings.Contains(txt, "42") {
		t.Errorf("NSError reads %q, without its reason and code", txt)
	}
	t.Logf("NSError text sample: %s", txt)
}

func avTestEmptyNSDataBytes() []byte {
	d := avNSDataFromBytes(nil)
	defer avReleaseObj(d)
	return avDataBytes(d)
}

func TestAVObjCPlayerBridgeLifecycleNoUI(t *testing.T) {
	if err := avInitFramework(); err != nil {
		t.Fatal(err)
	}
	// AVPlayer with no item: create, volume/rate set, pause, release — no UI,
	// no NSApplication, no audio playback needed.
	player := objc.ID(avClasses.AVPlayer).Send(avSels.alloc).Send(avSels.init)
	if player == 0 {
		t.Fatal("nil AVPlayer from alloc init")
	}
	defer player.Send(avSels.release)

	avMsgFloatArg(player, avSels.setVolume, float32(0.42))
	if got := avMsgFloatRet(player, avSels.volume); math.Abs(float64(got)-0.42) > 0.01 {
		t.Fatalf("empty AVPlayer volume = %v, want ~0.42", got)
	}
	// CMTime currentTime on an empty player is valid zero.
	ct := avMsgCMTimeRet(player, avSels.currentTime)
	// With no currentItem AVPlayer returns an invalid CMTime; our helper must
	// report ok=false and never NaN, and avOut keeps its last position.
	if d, ok := avDurationFromCMTime(ct); d != 0 {
		t.Fatalf("empty player currentTime duration = %v (ok=%v, cm=%+v), want 0", d, ok, ct)
	}
	player.Send(avSels.pause)
	player.Send(avSels.replaceCurrentItem, 0)
}

func TestAVLocalMP3SeekRateVolumeAndPlay(t *testing.T) {
	if err := avInitFramework(); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(filepath.Join("testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("testdata/seek.mp3 missing: %v", err)
	}

	// NSURL fileURLWithPath: uses NSString with UTF8String (avStringObj retains +1).
	pStr := avStringObj(abs)
	nsurl := avRetainObj(objc.ID(avClasses.NSURL).Send(objc.RegisterName("fileURLWithPath:"), pStr))
	avReleaseObj(pStr)
	defer avReleaseObj(nsurl)

	asset := avRetainObj(objc.ID(avClasses.AVURLAsset).Send(avSels.URLAssetWithURL, nsurl, 0))
	defer avReleaseObj(asset)
	item := avRetainObj(objc.ID(avClasses.AVPlayerItem).Send(avSels.playerItemWithAsset, asset))
	defer avReleaseObj(item)
	player := objc.ID(avClasses.AVPlayer).Send(avSels.alloc).Send(avSels.initWithPlayerItem, item)
	defer player.Send(avSels.release)
	defer func() {
		player.Send(avSels.pause)
		player.Send(avSels.replaceCurrentItem, 0)
	}()

	// Pump main runloop so AVPlayerItem reaches ReadyToPlay and duration loads.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		avTestPumpMain(t, 50*time.Millisecond)
		if item.Send(objc.RegisterName("status")) == 1 { // AVPlayerItemStatusReadyToPlay
			break
		}
	}
	if st := item.Send(objc.RegisterName("status")); st != 1 {
		t.Fatalf("AVPlayerItem status = %d, want 1 (ReadyToPlay)", st)
	}
	dur, ok := avDurationFromCMTime(avMsgCMTimeRet(item, avSels.duration))
	t.Logf("seek.mp3 AVPlayerItem duration = %v (ok=%v)", dur, ok)
	if !ok || dur < 4*time.Second || dur > 6*time.Second {
		t.Fatalf("unexpected duration %v ok=%v", dur, ok)
	}

	// Volume float32 round trip via typed objc_msgSend.
	avMsgFloatArg(player, avSels.setVolume, float32(0.25))
	if got := avMsgFloatRet(player, avSels.volume); math.Abs(float64(got)-0.25) > 0.01 {
		t.Fatalf("volume = %v, want ~0.25", got)
	}

	// Precise seek to 2.0s.
	target := avCMTimeFromDuration(2 * time.Second)
	zero := avCMTimeFromDuration(0)
	avMsgSeekTolerant(player, avSels.seekTolerant, target, zero, zero)
	seekDeadline := time.Now().Add(2 * time.Second)
	landed := false
	for time.Now().Before(seekDeadline) {
		avTestPumpMain(t, 60*time.Millisecond)
		ct, ok := avDurationFromCMTime(avMsgCMTimeRet(player, avSels.currentTime))
		if ok && absAVDuration(ct-2*time.Second) < 300*time.Millisecond {
			landed = true
			break
		}
	}
	if !landed {
		ct := avMsgCMTimeRet(player, avSels.currentTime)
		t.Fatalf("seek to 2s did not land: %+v", ct)
	}

	// Silent playback at 1.5x: position advances, rate reads back ~1.5.
	avMsgFloatArg(player, avSels.setVolume, float32(0))
	before, _ := avDurationFromCMTime(avMsgCMTimeRet(player, avSels.currentTime))
	player.Send(avSels.play)
	avMsgFloatArg(player, avSels.setRate, float32(1.5))
	avTestPumpMain(t, 800*time.Millisecond)
	after, _ := avDurationFromCMTime(avMsgCMTimeRet(player, avSels.currentTime))
	rate := avMsgFloatRet(player, avSels.rate)
	t.Logf("after 800ms play at 1.5x: pos %v -> %v, rate=%v tcs=%d", before, after, rate, player.Send(avSels.timeControlStatus))
	if math.Abs(float64(rate)-1.5) > 0.05 {
		t.Fatalf("rate = %v, want ~1.5", rate)
	}
	if after <= before+300*time.Millisecond {
		t.Fatalf("position did not advance during silent playback: before=%v after=%v", before, after)
	}
	player.Send(avSels.pause)
	avTestPumpMain(t, 150*time.Millisecond)
	if tcs := uintptr(player.Send(avSels.timeControlStatus)); tcs != avTimeControlPaused {
		t.Logf("timeControlStatus shortly after pause = %d (paused target 0)", tcs)
	}
}

func TestAVBackendKeySessionAndDelegateSelectors(t *testing.T) {
	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatalf("NewAVPlayerBackend: %v", err)
	}
	defer b.Close()
	if b.keySession == 0 {
		t.Fatal("nil keySession")
	}
	// Key system string matches FairPlayStreaming.
	ks := b.keySession.Send(objc.RegisterName("keySystem"))
	if got := avUTF8String(ks); got != "FairPlayStreaming" {
		t.Fatalf("keySession keySystem = %q, want FairPlayStreaming", got)
	}
	delegate := b.keySession.Send(objc.RegisterName("delegate"))
	if delegate == 0 {
		t.Fatal("keySession delegate not set")
	}
	for _, s := range []string{
		"contentKeySession:didProvideContentKeyRequest:",
		"contentKeySession:didProvideRenewingContentKeyRequest:",
		"contentKeySession:contentKeyRequest:didFailWithError:",
		"contentKeySession:shouldRetryContentKeyRequest:reason:",
		"contentKeySession:contentKeyRequestDidSucceed:",
	} {
		if delegate.Send(avSels.responds, objc.RegisterName(s)) == 0 {
			t.Errorf("delegate does not respond to %s", s)
		}
	}
	if b.keySession.Send(objc.RegisterName("storageURL")) != 0 {
		t.Log("note: storageURL non-nil (unexpected default)")
	}

	// Add/remove an AVURLAsset recipient directly without playing.
	uStr := avStringObj("http://" + b.addr + "/nonexistent.m3u8")
	u := avRetainObj(objc.ID(avClasses.NSURL).Send(avSels.URLWithString, uStr))
	avReleaseObj(uStr)
	asset := avRetainObj(objc.ID(avClasses.AVURLAsset).Send(avSels.URLAssetWithURL, u, 0))
	avReleaseObj(u)
	defer avReleaseObj(asset)
	b.keySession.Send(avSels.addContentKeyRecipient, asset)
	time.Sleep(20 * time.Millisecond)
	b.keySession.Send(avSels.removeContentKeyRecipient, asset)

}
