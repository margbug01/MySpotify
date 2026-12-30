//go:build darwin

package player

// FairPlay Streaming key delivery for AVPlayer via AVContentKeySession,
// mirroring WebKit's CDMSessionAVContentKeySession flow:
//  1. AVPlayer parses skd:// from our local HLS manifest and asks our
//     AVContentKeySession delegate for content keys (on a background GCD queue).
//  2. We fetch the FairPlay application certificate through avKeyService
//     (LicenseClient by default), build the SPC with
//     makeStreamingContentKeyRequestDataForApp:contentIdentifier:options:...
//     passing keyRequest.identifier unchanged (exactly what WebKit does for
//     AVFoundation-initiated requests), and POST the SPC through
//     avKeyService.Exchange with mediaType "audio".
//  3. On 200 + CKC we call processContentKeyResponse: with an
//     AVContentKeyResponse. Otherwise we call processContentKeyResponseError:
//     and surface a Fault()/OnEnd failure in the exact format player.html used
//     so Player.ended()/failed() handles 429 (throttled), 5xx (outage), 403
//     (downgrade/stop) and licence==0 network errors (flaky/offline retry).

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"

	"vinyl/internal/spotify"
)

// avKeyService is the slice of LicenseClient that AVPlayerBackend uses.
// Tests inject a fake so no real network or Spotify licence is ever touched.
type avKeyService interface {
	Certificate(ctx context.Context, keySystem string) ([]byte, error)
	Exchange(ctx context.Context, keySystem, mediaType string, body []byte, overrideURL string) (out []byte, status int, wait time.Duration, err error)
}

var _ avKeyService = (*LicenseClient)(nil)

// avSPCContentIdentifier returns the contentIdentifier argument passed to
// makeStreamingContentKeyRequestDataForApp:contentIdentifier:options:....
//
// Default: bare hex asset ID (UTF-8 ASCII) in an NSData, matching the
// licence URL's assetId=hex parameter. AVFoundation requires NSData, not
// NSString (passing NSString throws NSInvalidArgumentException on -bytes).
//
// Ownership contract: returns a retained (+1) NSData (released once by the
// caller after makeStreaming... Send returns).
var avSPCContentIdentifier = func(reqIdentifier objc.ID, assetHex string) objc.ID {
	return avNSDataFromBytes([]byte(assetHex))
}

// avSPCContentIdentifierHex is an alternative encoding hook lead can switch
// avSPCContentIdentifier to if a live run returns 400 from Spotify: NSData of
// the bare hex asset ID's UTF-8 bytes.
func avSPCContentIdentifierHex(reqIdentifier objc.ID, assetHex string) objc.ID {
	return avNSDataFromBytes([]byte(assetHex))
}

const avSPCTimeout = 15 * time.Second

var (
	avKeyDelegateOnce sync.Once
	avKeyDelegateErr  error
	avKeyDelegateObj  objc.ID // shared delegate instance, lives for process lifetime (+1)
	avKeyDelegateCls  objc.Class
	avKeyQueue        uintptr // shared serial GCD queue for AVContentKeySession callbacks

	avKeySessionsMu sync.Mutex
	avKeySessions   = map[uintptr]*AVPlayerBackend{} // uintptr(session) -> backend
)

// avSetupKeyDelegate registers the AVContentKeySessionDelegate class once.
func avSetupKeyDelegate() error {
	avKeyDelegateOnce.Do(func() {
		if err := avInitFramework(); err != nil {
			avKeyDelegateErr = err
			return
		}
		sel := objc.RegisterName
		methods := []objc.MethodDef{
			{
				Cmd: sel("contentKeySession:didProvideContentKeyRequest:"),
				Fn:  func(_ objc.ID, _ objc.SEL, session objc.ID, req objc.ID) { avOnProvideKeyRequest(session, req) },
			},
			{
				Cmd: sel("contentKeySession:didProvideRenewingContentKeyRequest:"),
				Fn:  func(_ objc.ID, _ objc.SEL, session objc.ID, req objc.ID) { avOnProvideKeyRequest(session, req) },
			},
			{
				Cmd: sel("contentKeySession:contentKeyRequest:didFailWithError:"),
				Fn: func(_ objc.ID, _ objc.SEL, session objc.ID, req objc.ID, errObj objc.ID) {
					avOnKeyRequestFailed(session, req, errObj)
				},
			},
			{
				// Vinyl's Player.failed already implements throttling (429 +
				// Retry-After), outage backoff (5xx) and offline/flaky retries.
				// Returning NO avoids AVContentKeySession independently retrying
				// failed HTTP requests and burning extra licence quota.
				Cmd: sel("contentKeySession:shouldRetryContentKeyRequest:reason:"),
				Fn:  func(_ objc.ID, _ objc.SEL, session objc.ID, req objc.ID, reason objc.ID) bool { return false },
			},
			{
				Cmd: sel("contentKeySession:contentKeyRequestDidSucceed:"),
				Fn: func(_ objc.ID, _ objc.SEL, session objc.ID, req objc.ID) {
					log.Printf("player: avplayer content key request succeeded")
				},
			},
		}
		var protos []*objc.Protocol
		if p := objc.GetProtocol("AVContentKeySessionDelegate"); p != nil {
			protos = append(protos, p)
		}
		cls, err := objc.RegisterClass("VinylAVContentKeySessionDelegate", objc.GetClass("NSObject"), protos, nil, methods)
		if err != nil {
			// Tolerate an already-registered class of the same name if GetClass finds it.
			if existing := objc.GetClass("VinylAVContentKeySessionDelegate"); existing != 0 {
				cls, err = existing, nil
			} else {
				avKeyDelegateErr = fmt.Errorf("RegisterClass AVContentKeySessionDelegate: %w", err)
				return
			}
		}
		avKeyDelegateCls = cls
		// +1 from alloc/init, never released: session.delegate is weak, and the
		// singleton lives for the whole process.
		avKeyDelegateObj = objc.ID(cls).Send(avSels.alloc).Send(avSels.init)
		if avKeyDelegateObj == 0 {
			avKeyDelegateErr = errors.New("alloc/init AVContentKeySession delegate failed")
			return
		}
		avKeyQueue = avDispatchCreateQueue("dev.margbug.vinyl.fairplay", 0)
		if avKeyQueue == 0 {
			avKeyDelegateErr = errors.New("dispatch_queue_create for FairPlay failed")
		}
	})
	return avKeyDelegateErr
}

func avAttachKeySession(session objc.ID, b *AVPlayerBackend) error {
	if err := avSetupKeyDelegate(); err != nil {
		return err
	}
	avKeySessionsMu.Lock()
	avKeySessions[uintptr(session)] = b
	avKeySessionsMu.Unlock()
	session.Send(avSels.setDelegateQueue, avKeyDelegateObj, avKeyQueue)
	return nil
}

func avDetachKeySession(session objc.ID, b *AVPlayerBackend) {
	avKeySessionsMu.Lock()
	if cur := avKeySessions[uintptr(session)]; cur == b {
		delete(avKeySessions, uintptr(session))
	}
	avKeySessionsMu.Unlock()
	if session != 0 {
		// AVContentKeySession requires newDelegateQueue == NULL when delegate
		// is nil (verified: passing non-null queue with nil delegate throws).
		session.Send(avSels.setDelegateQueue, 0, 0)
	}
}

func avBackendForKeySession(session objc.ID) *AVPlayerBackend {
	avKeySessionsMu.Lock()
	defer avKeySessionsMu.Unlock()
	return avKeySessions[uintptr(session)]
}

// avOnProvideKeyRequest runs on avKeyQueue (serial GCD queue). It retains req,
// hands off to a Go goroutine, and returns immediately so the queue never
// blocks on certificate/SPC/licence I/O.
func avOnProvideKeyRequest(session objc.ID, req objc.ID) {
	if req == 0 {
		return
	}
	b := avBackendForKeySession(session)
	if b == nil {
		avRejectKeyRequest(req, "FairPlay session detached")
		return
	}
	avRetainObj(req)
	go func() {
		defer avPool()()
		defer avReleaseObj(req)
		b.handleContentKeyRequest(req)
	}()
}

func avOnKeyRequestFailed(session objc.ID, req objc.ID, errObj objc.ID) {
	b := avBackendForKeySession(session)
	if b == nil || req == 0 {
		return
	}
	o := b.outForKeyRequest(req)
	msg := avNSErrorText(errObj)
	log.Printf("player: avplayer content key request failed: %s", msg)
	if o == nil {
		return
	}
	// If handleContentKeyRequest already recorded a licence HTTP failure,
	// failPlayback leaves o.err and o.licence untouched.
	o.failPlayback(avFault(errObj, "keySystemError keySystemSessionError"))
}

func avRejectKeyRequest(req objc.ID, reason string) {
	if req == 0 {
		return
	}
	errObj := avNSError("dev.margbug.vinyl.fairplay", -1, reason)
	defer avReleaseObj(errObj)
	req.Send(avSels.processResponseError, errObj)
}

func avShortLog(s string) string {
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

// avExchangeLicence decides what licence status Fault()/failed() should see.
// A 429/5xx/403 is kept as its HTTP status even when LicenseClient also
// returns an err alongside it; a 200 carrying a broken/empty body or transport
// error becomes 0 (no usable answer) so Player treats it as network-flaky
// rather than skipping the track.
func avExchangeLicence(status int, exErr error, bodyLen int) int {
	switch {
	case status == http.StatusOK:
		if exErr != nil || bodyLen == 0 {
			return 0
		}
		return http.StatusOK
	case status > 0:
		return status
	default:
		return 0
	}
}

func (b *AVPlayerBackend) keyDeps() (avKeyService, func(context.Context, objc.ID, []byte, string) ([]byte, error)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.keys, b.makeSPC
}

// setKeyDeps injects the licence client and/or SPC builder (tests pass stubs
// to stay fully offline). nil fields are left unchanged.
func (b *AVPlayerBackend) setKeyDeps(k avKeyService, spc func(context.Context, objc.ID, []byte, string) ([]byte, error)) {
	b.mu.Lock()
	if k != nil {
		b.keys = k
	}
	if spc != nil {
		b.makeSPC = spc
	}
	b.mu.Unlock()
}

func (b *AVPlayerBackend) handleContentKeyRequest(req objc.ID) {
	if req == 0 {
		return
	}
	o := b.outForKeyRequest(req)
	if o == nil || o.isClosed() || o.file {
		avRejectKeyRequest(req, "no active encrypted track for this request")
		return
	}
	// Ends with the track: gone on from, it asks for no more licences.
	if o.ctx.Err() != nil {
		return
	}
	// Turned down, macOS 26 asks once more at once, which would spend another
	// licence request on a track that has failed already.
	if msg, _, _ := o.Fault(); msg != "" {
		avRejectKeyRequest(req, "the track failed already")
		return
	}
	ctx, cancel := context.WithTimeout(o.ctx, licenseBudget)
	defer cancel()

	ident := avRetainObj(req.Send(avSels.identifier))
	defer avReleaseObj(ident)
	rawIdent := avObjString(ident)
	assetHex := avAssetHex(rawIdent, o.fileID)
	log.Printf("player: avplayer track %d key request identifier=%q", o.gen, rawIdent)

	keysSvc, spcMaker := b.keyDeps()
	if keysSvc == nil {
		avRejectKeyRequest(req, "nil licence client")
		o.failLicense("keySystemError keySystemNoSession licence client", 0, 0)
		return
	}
	cert, err := keysSvc.Certificate(ctx, keySystem)
	if err != nil {
		if o.ctx.Err() != nil {
			return
		}
		log.Printf("player: avplayer track %d certificate error: %v", o.gen, err)
		// Record o.err BEFORE processContentKeyResponseError: AVFoundation may
		// invoke didFailWithError concurrently on the delegate queue, and
		// failPlayback would otherwise claim o.err with a generic session error.
		status, wait := licFailure(err)
		o.failLicense("keySystemError keySystemNoSession certificate", status, wait)
		avRejectKeyRequest(req, "certificate error")
		return
	}
	if len(cert) == 0 {
		o.failLicense("keySystemError keySystemNoSession certificate", 0, 0)
		avRejectKeyRequest(req, "empty FairPlay certificate")
		return
	}

	if spcMaker == nil {
		spcMaker = b.nativeMakeSPC
	}
	spc, err := spcMaker(ctx, req, cert, assetHex)
	if err != nil {
		if o.ctx.Err() != nil {
			return
		}
		log.Printf("player: avplayer track %d SPC error: %v", o.gen, err)
		o.failLicense("keySystemError keySystemNoSession "+avShortLog(err.Error()), 0, 0)
		avRejectKeyRequest(req, "SPC generation failed")
		return
	}

	ckc, status, wait, exErr := keysSvc.Exchange(ctx, keySystem, "audio", spc, o.licenseOverride)
	licence := avExchangeLicence(status, exErr, len(ckc))
	if licence == http.StatusOK {
		spotify.LicenceGranted(o.uri, o.bitrate)
	}
	o.answered(licence, wait)
	if o.ctx.Err() != nil {
		return
	}

	if status == http.StatusOK && exErr == nil && len(ckc) > 0 {
		ckcData := avNSDataFromBytes(ckc)
		resp := avRetainObj(objc.ID(avClasses.AVContentKeyResponse).Send(avSels.ckResponseWithData, ckcData))
		avReleaseObj(ckcData)
		if resp != 0 {
			req.Send(avSels.processResponse, resp)
			avReleaseObj(resp)
			log.Printf("player: avplayer track %d licence granted", o.gen)
			return
		}
		o.failLicense("keySystemError keySystemSessionError contentKeyResponse", 0, 0)
		avRejectKeyRequest(req, "AVContentKeyResponse creation failed")
		return
	}

	msg := "keySystemError keySystemLicenseRequestFailed"
	if licence > 0 {
		msg = fmt.Sprintf("keySystemError keySystemLicenseRequestFailed http=%d", licence)
	}
	log.Printf("player: avplayer track %d licence failed: status=%d wait=%v err=%v", o.gen, status, wait, exErr)
	o.failLicense(msg, licence, wait)
	avRejectKeyRequest(req, msg)
}

type avSPCResult struct {
	data []byte
	err  error
}

// nativeMakeSPC asks FairPlay (via AVContentKeyRequest) to build the SPC.
// contentIdentifier defaults to keyRequest.identifier unchanged, matching
// WebKit. block.Release() runs exactly once in a scoped defer right after
// Send returns: AVFoundation copies/retains the block for async invocation,
// so our caller reference is dropped promptly whether or not the block ever
// fires (verified on device with real AVContentKeyRequest offline).
func (b *AVPlayerBackend) nativeMakeSPC(ctx context.Context, req objc.ID, appCert []byte, assetHex string) ([]byte, error) {
	if len(appCert) == 0 {
		return nil, errors.New("empty FairPlay application certificate")
	}
	if req == 0 {
		return nil, errors.New("nil AVContentKeyRequest")
	}
	certData := avNSDataFromBytes(appCert)
	defer avReleaseObj(certData)

	ident := avRetainObj(req.Send(avSels.identifier))
	defer avReleaseObj(ident)
	cid := avSPCContentIdentifier(ident, assetHex)
	if cid == 0 {
		return nil, errors.New("nil FairPlay contentIdentifier")
	}
	defer avReleaseObj(cid)

	ch := make(chan avSPCResult, 1) // buffered: block never blocks, even after timeout
	blk := objc.NewBlock(func(_ objc.Block, data objc.ID, errObj objc.ID) {
		if errObj != 0 {
			ch <- avSPCResult{err: errors.New(avNSErrorText(errObj))}
			return
		}
		spc := avDataBytes(data)
		if len(spc) == 0 {
			ch <- avSPCResult{err: errors.New("empty SPC data from FairPlay")}
			return
		}
		ch <- avSPCResult{data: spc}
	})
	func() {
		defer blk.Release()
		// options = 0 (nil): SDK header specifies default protocol version 1
		// when AVContentKeyRequestProtocolVersionsKey is not given.
		req.Send(avSels.makeSPC, certData, cid, 0, blk)
	}()

	timer := time.NewTimer(avSPCTimeout)
	defer timer.Stop()
	select {
	case res := <-ch:
		return res.data, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errors.New("FairPlay SPC generation timed out")
	}
}

// outForKeyRequest finds the avOut that owns req's originatingRecipient
// (AVURLAsset). Falls back to the current output only when recipient is nil;
// an unmapped non-nil recipient (e.g. an old track just closed) never blames
// the new track.
func (b *AVPlayerBackend) outForKeyRequest(req objc.ID) *avOut {
	var recip objc.ID
	if req != 0 && req.Send(avSels.responds, avSels.originatingRecipient) != 0 {
		recip = req.Send(avSels.originatingRecipient)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if recip != 0 {
		return b.recipients[uintptr(recip)]
	}
	return b.cur
}
