//go:build darwin

package player

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"net/http"
	"net/http/httptest"

	"vinyl/internal/spotify"
)

type avTestFakeKeyService struct {
	mu           sync.Mutex
	cert         []byte
	certErr      error
	ckc          []byte
	status       int
	wait         time.Duration
	exErr        error
	certCalls    int
	exCalls      int
	lastBody     []byte
	lastKS       string
	lastMedia    string
	lastOverride string
}

func (f *avTestFakeKeyService) Certificate(ctx context.Context, ks string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.certCalls++
	return f.cert, f.certErr
}

func (f *avTestFakeKeyService) Exchange(ctx context.Context, ks, mediaType string, body []byte, overrideURL string) ([]byte, int, time.Duration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.exCalls++
	f.lastBody = append([]byte(nil), body...)
	f.lastKS, f.lastMedia, f.lastOverride = ks, mediaType, overrideURL
	return f.ckc, f.status, f.wait, f.exErr
}

func (f *avTestFakeKeyService) snapshot() (certCalls, exCalls int, body []byte, ks, media, override string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.certCalls, f.exCalls, append([]byte(nil), f.lastBody...), f.lastKS, f.lastMedia, f.lastOverride
}

const avTestSKDHex = "0123456789abcdef0123456789abcdef01234567"

// avWaitCond pumps the main runloop while polling cond on loopback only.
func avWaitCond(t *testing.T, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		avTestPumpMain(t, 25*time.Millisecond)
	}
	return cond()
}

func avLocalM3U8WithSKD(cdnURL, skdHex string) string {
	return "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:4\n#EXT-X-MEDIA-SEQUENCE:0\n" +
		"#EXT-X-MAP:URI=\"" + cdnURL + "/init.mp4\"\n" +
		"#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"skd://" + skdHex + "\",IV=0x0123456789abcdef0123456789abcdef\n" +
		"#EXTINF:4.0,\n" + cdnURL + "/seg.m4s\n#EXT-X-ENDLIST\n"
}

// avStartLocalEncryptedPlayer opens a local HLS track with an skd:// key on a
// fresh AVPlayerBackend, starts silent playback so AVFoundation asks our key
// session for FairPlay keys, and registers cleanup. Only 127.0.0.1 is touched.
func avStartLocalEncryptedPlayer(t *testing.T, fake *avTestFakeKeyService, spcFn func(context.Context, objc.ID, []byte, string) ([]byte, error)) (*AVPlayerBackend, *avOut, *int32) {
	t.Helper()
	avLoopbackHTTPForTests(t)
	initData, err := os.ReadFile("testdata/init-cbcs.mp4")
	if err != nil {
		t.Fatalf("read testdata/init-cbcs.mp4: %v", err)
	}
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "f.mp4", time.Unix(1700000000, 0), bytes.NewReader(initData))
	}))
	t.Cleanup(cdn.Close)

	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	b.setKeyDeps(fake, spcFn)

	o := b.Open(&spotify.Media{
		Manifest: avLocalM3U8WithSKD(cdn.URL, avTestSKDHex),
		Duration: 4 * time.Second,
		FileID:   avTestSKDHex,
		URI:      "spotify:track:av",
		Bitrate:  128000,
	}).(*avOut)
	var endCount int32
	o.OnEnd(func() { atomic.AddInt32(&endCount, 1) })
	t.Cleanup(func() {
		o.Close()
		b.Close()
	})

	o.SetVolume(0) // never disturb the sleeping user
	o.Play()
	return b, o, &endCount
}

func TestAVKeyExchangeSuccess200AndIdentifierUnchanged(t *testing.T) {
	// Its 256k licence refused, the song plays at 128k: that licence, granted
	// without a page to see it, still keeps the session at 128k (#103).
	spotify.SetHighQuality(true)
	defer spotify.SetHighQuality(false)
	spotify.Downgrade("spotify:track:av", 256000)
	defer func() {
		if spotify.UndoDowngrade("spotify:track:av") {
			t.Error("the licence granted at 128k was not noted")
		}
	}()
	fake := &avTestFakeKeyService{cert: []byte("test-cert-bytes"), ckc: []byte{0xde, 0xad, 0xbe, 0xef}, status: 200}
	var gotAssetHex, gotCIDString string
	spcFn := func(ctx context.Context, req objc.ID, appCert []byte, assetHex string) ([]byte, error) {
		ident := req.Send(avSels.identifier)
		cid := avSPCContentIdentifier(ident, assetHex)
		gotAssetHex = assetHex
		gotCIDString = string(avDataBytes(cid))
		avReleaseObj(cid)
		return []byte("fake-spc-challenge"), nil
	}
	_, o, endCount := avStartLocalEncryptedPlayer(t, fake, spcFn)

	ok := avWaitCond(t, 8*time.Second, func() bool {
		_, lic, _ := o.Fault()
		return lic == 200
	})
	o.Pause()
	if !ok {
		msg, lic, w := o.Fault()
		c, ex, _, _, _, _ := fake.snapshot()
		t.Fatalf("expected licence 200 within 8s: Fault=(%q,%d,%v), certCalls=%d exCalls=%d gotAssetHex=%q", msg, lic, w, c, ex, gotAssetHex)
	}
	msg, lic, w := o.Fault()
	// The licence is made up, which AVFoundation finds out a moment later and
	// may have said by now: only the exchange is not to be what failed.
	if strings.Contains(msg, "LicenseRequestFailed") || strings.Contains(msg, "NoSession") || lic != 200 || w != 0 {
		t.Fatalf("Fault after success = (%q, %d, %v), want the licence noted as granted", msg, lic, w)
	}
	cCalls, exCalls, body, ks, media, override := fake.snapshot()
	if cCalls != 1 || exCalls != 1 {
		t.Fatalf("key service calls: cert=%d exchange=%d, want 1/1", cCalls, exCalls)
	}
	if !bytes.Equal(body, []byte("fake-spc-challenge")) {
		t.Fatalf("Exchange body = %q, want fake SPC bytes", body)
	}
	if ks != keySystem || media != "audio" || override != "" {
		t.Fatalf("Exchange params: ks=%q media=%q override=%q, want %q/audio/empty", ks, media, override, keySystem)
	}
	if gotAssetHex != avTestSKDHex {
		t.Errorf("assetHex passed to SPC = %q, want %q", gotAssetHex, avTestSKDHex)
	}
	if gotCIDString != avTestSKDHex {
		t.Errorf("default contentIdentifier string = %q, want %s", gotCIDString, avTestSKDHex)
	}
	if got := atomic.LoadInt32(endCount); got > 1 {
		t.Fatalf("OnEnd fired %d times, want once at most", got)
	}
}

func TestAVKeyExchangeFaultStatusesOffline(t *testing.T) {
	cases := []struct {
		name       string
		fake       *avTestFakeKeyService
		wantMsg    string
		wantLic    int
		wantWait   time.Duration
		wantExCall int
	}{
		{
			name:       "429 with Retry-After",
			fake:       &avTestFakeKeyService{cert: []byte("cert"), status: 429, wait: 7 * time.Second},
			wantMsg:    "keySystemError keySystemLicenseRequestFailed http=429",
			wantLic:    429,
			wantWait:   7 * time.Second,
			wantExCall: 1,
		},
		{
			name:       "429 with err still carries status",
			fake:       &avTestFakeKeyService{cert: []byte("cert"), status: 429, wait: 3 * time.Second, exErr: errors.New("http 429")},
			wantMsg:    "keySystemError keySystemLicenseRequestFailed http=429",
			wantLic:    429,
			wantWait:   3 * time.Second,
			wantExCall: 1,
		},
		{
			name:       "503 outage",
			fake:       &avTestFakeKeyService{cert: []byte("cert"), status: 503, exErr: errors.New("server error")},
			wantMsg:    "keySystemError keySystemLicenseRequestFailed http=503",
			wantLic:    503,
			wantExCall: 1,
		},
		{
			name:       "403 forbidden downgrade signal",
			fake:       &avTestFakeKeyService{cert: []byte("cert"), status: 403},
			wantMsg:    "keySystemError keySystemLicenseRequestFailed http=403",
			wantLic:    403,
			wantExCall: 1,
		},
		{
			name:       "network error status 0",
			fake:       &avTestFakeKeyService{cert: []byte("cert"), status: 0, exErr: errors.New("dial tcp: timeout")},
			wantMsg:    "keySystemError keySystemLicenseRequestFailed",
			wantLic:    0,
			wantExCall: 1,
		},
		{
			name:       "certificate fetch error no exchange",
			fake:       &avTestFakeKeyService{certErr: errors.New("cert timeout")},
			wantMsg:    "keySystemError keySystemNoSession certificate",
			wantLic:    0,
			wantExCall: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spcFn := func(ctx context.Context, req objc.ID, appCert []byte, assetHex string) ([]byte, error) {
				return []byte("stub-spc"), nil
			}
			_, o, endCount := avStartLocalEncryptedPlayer(t, tc.fake, spcFn)

			ok := avWaitCond(t, 8*time.Second, func() bool {
				msg, _, _ := o.Fault()
				return msg != ""
			})
			if !ok {
				c, ex, _, _, _, _ := tc.fake.snapshot()
				t.Fatalf("no Fault within 8s; fake certCalls=%d exCalls=%d", c, ex)
			}
			// Give didFailWithError / AVFoundation failure callbacks time to
			// arrive too: OnEnd must still have fired at most once and Fault
			// must not be overwritten by didFailWithError's keySystemSessionError.
			avTestPumpMain(t, 300*time.Millisecond)

			msg, lic, wait := o.Fault()
			if msg != tc.wantMsg || lic != tc.wantLic || wait != tc.wantWait {
				t.Fatalf("Fault = (%q, %d, %v), want (%q, %d, %v)", msg, lic, wait, tc.wantMsg, tc.wantLic, tc.wantWait)
			}
			if got := atomic.LoadInt32(endCount); got != 1 {
				t.Fatalf("OnEnd fired %d times, want exactly 1", got)
			}
			_, exCalls, _, _, _, _ := tc.fake.snapshot()
			// macOS 26 asks for the key again once turned down.
			if exCalls != tc.wantExCall {
				t.Fatalf("Exchange called %d times, want %d", exCalls, tc.wantExCall)
			}
			if o.Playing() {
				t.Error("output still Playing after terminal licence failure")
			}
			// Player.failed() routing checks (player.go lines 401-492):
			switch tc.wantLic {
			case 429:
				if pageNetFault(msg, lic) {
					t.Error("429 misrouted as pageNetFault")
				}
			case 503:
				if lic < 500 || pageNetFault(msg, lic) {
					t.Error("503 misrouted away from outage")
				}
			case 0:
				if !pageNetFault(msg, lic) {
					t.Error("licence==0 keySystemError must be pageNetFault (network retry/offline wait)")
				}
			}
		})
	}
}

func TestAVKeyExchangeSPCErrorStopsBeforeExchange(t *testing.T) {
	fake := &avTestFakeKeyService{cert: []byte("cert"), status: 200, ckc: []byte{1, 2}}
	spcFn := func(ctx context.Context, req objc.ID, appCert []byte, assetHex string) ([]byte, error) {
		return nil, errors.New("spc engine failed")
	}
	_, o, endCount := avStartLocalEncryptedPlayer(t, fake, spcFn)
	ok := avWaitCond(t, 8*time.Second, func() bool {
		msg, _, _ := o.Fault()
		return msg != ""
	})
	if !ok {
		t.Fatal("no Fault on SPC error")
	}
	msg, lic, _ := o.Fault()
	if lic != 0 || pageNetFault(msg, lic) == false {
		t.Fatalf("SPC error should carry licence 0 network path: msg=%q lic=%d", msg, lic)
	}
	if _, exCalls, _, _, _, _ := fake.snapshot(); exCalls != 0 {
		t.Fatalf("Exchange must not run after SPC failure; exCalls=%d", exCalls)
	}
	if atomic.LoadInt32(endCount) != 1 {
		t.Fatalf("OnEnd count = %d, want 1", atomic.LoadInt32(endCount))
	}
}

// Real native makeStreamingContentKeyRequestDataForApp with an invalid dummy
// cert and real AVContentKeyRequest: exercises the native ObjC SPC call and
// real async block callback offline (no Spotify network, no quota). SPC
// generation fails locally with NSError -> processContentKeyResponseError:.
func TestAVNativeMakeSPCOfflineWithDummyCert(t *testing.T) {
	fake := &avTestFakeKeyService{cert: []byte("definitely-not-a-valid-fairplay-app-certificate")}
	// spcFn == nil -> AVPlayerBackend uses nativeMakeSPC (production path).
	_, o, endCount := avStartLocalEncryptedPlayer(t, fake, nil)
	ok := avWaitCond(t, 10*time.Second, func() bool {
		msg, _, _ := o.Fault()
		return msg != ""
	})
	if !ok {
		t.Fatal("native SPC with dummy cert did not produce Fault within 10s")
	}
	msg, lic, _ := o.Fault()
	t.Logf("native SPC dummy-cert Fault: msg=%q licence=%d", msg, lic)
	if lic != 0 {
		t.Fatalf("SPC local failure licence = %d, want 0", lic)
	}
	if len(msg) < len("keySystemError ") || msg[:len("keySystemError ")] != "keySystemError " {
		t.Fatalf("Fault msg prefix = %q, want keySystemError ...", msg)
	}
	if _, exCalls, _, _, _, _ := fake.snapshot(); exCalls != 0 {
		t.Fatalf("Exchange called after failed SPC generation: %d", exCalls)
	}
	if atomic.LoadInt32(endCount) != 1 {
		t.Fatalf("OnEnd count = %d, want 1", atomic.LoadInt32(endCount))
	}
}

// TestAVOutForKeyRequestRecipientMapping verifies originatingRecipient ->
// AVURLAsset pointer map lookup isolates tracks on the shared key session.
var (
	avTestHolderClsOnce sync.Once
	avTestHolderClsVal  objc.Class
	avTestHolderClsErr  error
	avTestHolderMapMu   sync.Mutex
	avTestHolderMap     = map[objc.ID]objc.ID{}
)

func TestAVOutForKeyRequestRecipientMapping(t *testing.T) {
	b, err := NewAVPlayerBackend()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	// Tiny ObjC object exposing originatingRecipient -> registered via MethodDef.
	m := &avTestHolderMapMu
	recvToRecip := avTestHolderMap
	avTestHolderClsOnce.Do(func() {
		cls, err := objc.RegisterClass("AVTestOriginatingHolder",
			objc.GetClass("NSObject"), nil, nil,
			[]objc.MethodDef{{
				Cmd: objc.RegisterName("originatingRecipient"),
				Fn: func(self objc.ID, _ objc.SEL) objc.ID {
					avTestHolderMapMu.Lock()
					defer avTestHolderMapMu.Unlock()
					return avTestHolderMap[self]
				},
			}})
		avTestHolderClsErr = err
		avTestHolderClsVal = cls
	})
	if avTestHolderClsErr != nil {
		t.Fatal(avTestHolderClsErr)
	}
	cls := avTestHolderClsVal
	newHolder := func(recip objc.ID) (objc.ID, func()) {
		h := objc.ID(cls).Send(avSels.alloc).Send(avSels.init)
		m.Lock()
		recvToRecip[h] = recip
		m.Unlock()
		return h, func() {
			m.Lock()
			delete(recvToRecip, h)
			m.Unlock()
			h.Send(avSels.release)
		}
	}

	manifest := "#EXTM3U\nhttps://cdn.invalid.test/seg.m4s\n"
	o1 := b.Open(&spotify.Media{Manifest: manifest, Duration: time.Minute, FileID: "1111"}).(*avOut)
	o2 := b.Open(&spotify.Media{Manifest: manifest, Duration: time.Minute, FileID: "2222"}).(*avOut)
	defer o1.Close()
	defer o2.Close()
	if o1.asset == 0 || o2.asset == 0 || o1.asset == o2.asset {
		t.Fatalf("assets unexpected: %x %x", o1.asset, o2.asset)
	}

	// o1's asset -> o1 even though b.cur is o2.
	h1, release1 := newHolder(o1.asset)
	defer release1()
	if got := b.outForKeyRequest(h1); got != o1 {
		t.Fatalf("outForKeyRequest for asset1 = %p, want o1 %p", got, o1)
	}

	// Unknown non-nil recipient -> nil (never blames b.cur/o2).
	sObj := avStringObj("http://127.0.0.1:1/x")
	uObj := avRetainObj(objc.ID(avClasses.NSURL).Send(avSels.URLWithString, sObj))
	avReleaseObj(sObj)
	unknownAsset := avRetainObj(objc.ID(avClasses.AVURLAsset).Send(avSels.URLAssetWithURL, uObj, 0))
	avReleaseObj(uObj)
	defer avReleaseObj(unknownAsset)
	hUnknown, relU := newHolder(unknownAsset)
	defer relU()
	if got := b.outForKeyRequest(hUnknown); got != nil {
		t.Fatalf("unknown non-nil recipient mapped to %p, want nil", got)
	}

	// Nil originatingRecipient -> fallback b.cur (o2).
	hNil, relNil := newHolder(0)
	defer relNil()
	if got := b.outForKeyRequest(hNil); got != o2 {
		t.Fatalf("nil recipient fallback = %p, want o2 %p", got, o2)
	}

	// Close o1 -> its old asset pointer removed from recipient map.
	oldAssetPtr := o1.asset
	o1.Close()
	hOld, relOld := newHolder(oldAssetPtr)
	defer relOld()
	if got := b.outForKeyRequest(hOld); got != nil {
		t.Fatalf("closed track's old asset still mapped to %p, want nil", got)
	}
}

// A key that came too late for CoreMedia is the network's failure, tried again
// even with its licence granted, where another of the key session's is not;
// and a licence still asked for ends with its track.
func TestAVLateKeyIsTriedAgain(t *testing.T) {
	late := avNSError("CoreMediaErrorDomain", avKeyTimeout, "")
	other := avNSError("CoreMediaErrorDomain", -12881, "")
	defer avReleaseObj(late)
	defer avReleaseObj(other)
	if msg := avFault(late, "keySystemError keySystemSessionError"); !pageNetFault(msg, http.StatusOK) {
		t.Errorf("a late key fails with %q, which passes the song over", msg)
	}
	if msg := avFault(other, "keySystemError keySystemSessionError"); pageNetFault(msg, http.StatusOK) {
		t.Errorf("another failure fails with %q, which asks for another licence", msg)
	}

	asked, ended := make(chan struct{}), make(chan struct{})
	b, o, _ := avStartLocalEncryptedPlayer(t, &avTestFakeKeyService{cert: []byte("c")}, func(ctx context.Context, _ objc.ID, _ []byte, _ string) ([]byte, error) {
		if _, bounded := ctx.Deadline(); !bounded {
			t.Error("a key is asked for with no time limit")
		}
		close(asked)
		<-ctx.Done()
		close(ended)
		return nil, ctx.Err()
	})
	_ = b
	if !avWaitCond(t, 10*time.Second, func() bool {
		select {
		case <-asked:
			return true
		default:
			return false
		}
	}) {
		t.Fatal("no key was asked for")
	}
	o.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("still asking for the licence of a song gone on from")
	}
}
