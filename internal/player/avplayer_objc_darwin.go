//go:build darwin

package player

// Low-level Objective-C / AVFoundation bridge for the native AVPlayer
// backend. Everything here is pure Go via purego (CGO_ENABLED=0 safe).
//
// ABI notes verified on arm64 (Darwin 27 / macOS 27, SDK headers):
//   - CMTime is 24 bytes (int64 value, int32 timescale, uint32 flags,
//     int64 epoch): returned indirectly through x8, passed by value as an
//     indirect pointer. Typed purego.RegisterFunc bindings to objc_msgSend
//     handle both deterministically (tested in avplayer_objc tests).
//   - float properties (rate, volume) take/return C float in s0/f1: always
//     pass float32, never float64, and never through ...any boxing.
//   - Objects returned by convenience constructors (+stringWithUTF8String:,
//     +dataWithBytes:length:, +URLAssetWithURL:options:, etc.) are autoreleased
//     so helpers here retain before returning (+1) and callers release once via
//     avReleaseObj. Go threads have no autorelease pool of their own: whatever
//     sends messages off the main thread does it within avPool.

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// avCMTime mirrors CoreMedia's CMTime struct (24 bytes, 8-byte aligned).
type avCMTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

const (
	avCMTimeFlagsValid      uint32 = 1 << 0
	avCMTimeFlagsPosInf     uint32 = 1 << 2
	avCMTimeFlagsNegInf     uint32 = 1 << 3
	avCMTimeFlagsIndefinite uint32 = 1 << 4
	avCMTimeImpliedMask     uint32 = avCMTimeFlagsPosInf | avCMTimeFlagsNegInf | avCMTimeFlagsIndefinite
)

// AVPlayerTimeControlStatus values (AVPlayer.h).
const (
	avTimeControlPaused  uintptr = 0
	avTimeControlWaiting uintptr = 1
	avTimeControlPlaying uintptr = 2
)

// avSelectors caches SELs so hot paths don't re-lock the ObjC runtime lock.
type avSelectors struct {
	alloc                       objc.SEL
	init                        objc.SEL
	retain                      objc.SEL
	release                     objc.SEL
	responds                    objc.SEL
	UTF8String                  objc.SEL
	absoluteString              objc.SEL
	description                 objc.SEL
	localizedDescription        objc.SEL
	class                       objc.SEL
	code                        objc.SEL
	stringWithUTF8              objc.SEL
	URLWithString               objc.SEL
	URLAssetWithURL             objc.SEL
	playerItemWithAsset         objc.SEL
	initWithPlayerItem          objc.SEL
	replaceCurrentItem          objc.SEL
	play                        objc.SEL
	pause                       objc.SEL
	setVolume                   objc.SEL
	volume                      objc.SEL
	setRate                     objc.SEL
	rate                        objc.SEL
	currentTime                 objc.SEL
	duration                    objc.SEL
	seekToTime                  objc.SEL
	seekTolerant                objc.SEL
	timeControlStatus           objc.SEL
	status                      objc.SEL
	error                       objc.SEL
	domain                      objc.SEL
	errorLog                    objc.SEL
	events                      objc.SEL
	count                       objc.SEL
	setAudioTimePitchAlgorithm  objc.SEL
	addContentKeyRecipient      objc.SEL
	removeContentKeyRecipient   objc.SEL
	contentKeySessionWithKeySys objc.SEL
	setDelegateQueue            objc.SEL
	identifier                  objc.SEL
	originatingRecipient        objc.SEL
	makeSPC                     objc.SEL
	processResponse             objc.SEL
	processResponseError        objc.SEL
	ckResponseWithData          objc.SEL
	dataWithBytes               objc.SEL
	length                      objc.SEL
	bytes                       objc.SEL
	dictWithObject              objc.SEL
	errorWithDomainCodeUserInfo objc.SEL
}

var avSels avSelectors

func avInitSelectors() {
	r := objc.RegisterName
	avSels = avSelectors{
		alloc:                       r("alloc"),
		init:                        r("init"),
		retain:                      r("retain"),
		release:                     r("release"),
		responds:                    r("respondsToSelector:"),
		UTF8String:                  r("UTF8String"),
		absoluteString:              r("absoluteString"),
		description:                 r("description"),
		localizedDescription:        r("localizedDescription"),
		class:                       r("class"),
		code:                        r("code"),
		stringWithUTF8:              r("stringWithUTF8String:"),
		URLWithString:               r("URLWithString:"),
		URLAssetWithURL:             r("URLAssetWithURL:options:"),
		playerItemWithAsset:         r("playerItemWithAsset:"),
		initWithPlayerItem:          r("initWithPlayerItem:"),
		replaceCurrentItem:          r("replaceCurrentItemWithPlayerItem:"),
		play:                        r("play"),
		pause:                       r("pause"),
		setVolume:                   r("setVolume:"),
		volume:                      r("volume"),
		setRate:                     r("setRate:"),
		rate:                        r("rate"),
		currentTime:                 r("currentTime"),
		duration:                    r("duration"),
		seekToTime:                  r("seekToTime:"),
		seekTolerant:                r("seekToTime:toleranceBefore:toleranceAfter:"),
		timeControlStatus:           r("timeControlStatus"),
		status:                      r("status"),
		error:                       r("error"),
		domain:                      r("domain"),
		errorLog:                    r("errorLog"),
		events:                      r("events"),
		count:                       r("count"),
		setAudioTimePitchAlgorithm:  r("setAudioTimePitchAlgorithm:"),
		addContentKeyRecipient:      r("addContentKeyRecipient:"),
		removeContentKeyRecipient:   r("removeContentKeyRecipient:"),
		contentKeySessionWithKeySys: r("contentKeySessionWithKeySystem:"),
		setDelegateQueue:            r("setDelegate:queue:"),
		identifier:                  r("identifier"),
		originatingRecipient:        r("originatingRecipient"),
		makeSPC:                     r("makeStreamingContentKeyRequestDataForApp:contentIdentifier:options:completionHandler:"),
		processResponse:             r("processContentKeyResponse:"),
		processResponseError:        r("processContentKeyResponseError:"),
		ckResponseWithData:          r("contentKeyResponseWithFairPlayStreamingKeyResponseData:"),
		dataWithBytes:               r("dataWithBytes:length:"),
		length:                      r("length"),
		bytes:                       r("bytes"),
		dictWithObject:              r("dictionaryWithObject:forKey:"),
		errorWithDomainCodeUserInfo: r("errorWithDomain:code:userInfo:"),
	}
}

var (
	avInitOnce sync.Once
	avInitErr  error
	avAVFLib   uintptr
	avClasses  struct {
		NSString             objc.Class
		NSURL                objc.Class
		NSData               objc.Class
		NSDictionary         objc.Class
		NSError              objc.Class
		AVURLAsset           objc.Class
		AVPlayerItem         objc.Class
		AVPlayer             objc.Class
		AVContentKeySession  objc.Class
		AVContentKeyResponse objc.Class
	}
	avFPSKeySystemConst   objc.ID // NSString* AVContentKeySystemFairPlayStreaming
	avTimePitchTimeDomain objc.ID // NSString* AVAudioTimePitchAlgorithmTimeDomain
	avMsgCMTimeArg        func(objc.ID, objc.SEL, avCMTime) objc.ID
	avMsgSeekTolerant     func(objc.ID, objc.SEL, avCMTime, avCMTime, avCMTime) objc.ID
	avMsgCMTimeRet        func(objc.ID, objc.SEL) avCMTime
	avMsgFloatArg         func(objc.ID, objc.SEL, float32) objc.ID
	avMsgFloatRet         func(objc.ID, objc.SEL) float32
	avDispatchCreateQueue func(string, uintptr) uintptr
	avPoolPush            func() uintptr
	avPoolPop             func(uintptr)
)

// avInitFramework loads AVFoundation/CoreMedia/Foundation and binds
// objc_msgSend and libdispatch symbols. Idempotent across all backends.
func avInitFramework() error {
	avInitOnce.Do(func() {
		avInitSelectors()
		var err error
		if avAVFLib, err = purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_LOCAL|purego.RTLD_NOW); err != nil {
			avInitErr = fmt.Errorf("dlopen AVFoundation: %w", err)
			return
		}
		for _, path := range []string{
			"/System/Library/Frameworks/CoreMedia.framework/CoreMedia",
			"/System/Library/Frameworks/Foundation.framework/Foundation",
		} {
			if _, err := purego.Dlopen(path, purego.RTLD_LOCAL|purego.RTLD_NOW); err != nil {
				avInitErr = fmt.Errorf("dlopen %s: %w", path, err)
				return
			}
		}
		libobjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LOCAL|purego.RTLD_NOW)
		if err != nil {
			avInitErr = fmt.Errorf("dlopen libobjc: %w", err)
			return
		}
		msgAddr, err := purego.Dlsym(libobjc, "objc_msgSend")
		if err != nil {
			avInitErr = fmt.Errorf("dlsym objc_msgSend: %w", err)
			return
		}
		purego.RegisterFunc(&avMsgCMTimeArg, msgAddr)
		purego.RegisterFunc(&avMsgSeekTolerant, msgAddr)
		purego.RegisterFunc(&avMsgCMTimeRet, msgAddr)
		purego.RegisterFunc(&avMsgFloatArg, msgAddr)
		purego.RegisterFunc(&avMsgFloatRet, msgAddr)
		purego.RegisterLibFunc(&avPoolPush, libobjc, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&avPoolPop, libobjc, "objc_autoreleasePoolPop")

		libsys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LOCAL|purego.RTLD_NOW)
		if err != nil {
			avInitErr = fmt.Errorf("dlopen libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&avDispatchCreateQueue, libsys, "dispatch_queue_create")

		avClasses.NSString = objc.GetClass("NSString")
		avClasses.NSURL = objc.GetClass("NSURL")
		avClasses.NSData = objc.GetClass("NSData")
		avClasses.NSDictionary = objc.GetClass("NSDictionary")
		avClasses.NSError = objc.GetClass("NSError")
		avClasses.AVURLAsset = objc.GetClass("AVURLAsset")
		avClasses.AVPlayerItem = objc.GetClass("AVPlayerItem")
		avClasses.AVPlayer = objc.GetClass("AVPlayer")
		avClasses.AVContentKeySession = objc.GetClass("AVContentKeySession")
		avClasses.AVContentKeyResponse = objc.GetClass("AVContentKeyResponse")
		if avClasses.AVPlayer == 0 || avClasses.AVContentKeySession == 0 || avClasses.AVURLAsset == 0 {
			avInitErr = errors.New("AVFoundation classes not registered after dlopen")
			return
		}
		fpsAddr, err := purego.Dlsym(avAVFLib, "AVContentKeySystemFairPlayStreaming")
		if err != nil {
			avInitErr = fmt.Errorf("dlsym AVContentKeySystemFairPlayStreaming: %w", err)
			return
		}
		avFPSKeySystemConst = *(*objc.ID)(avUintptrToPointer(fpsAddr))
		if pitchAddr, err := purego.Dlsym(avAVFLib, "AVAudioTimePitchAlgorithmTimeDomain"); err == nil && pitchAddr != 0 {
			avTimePitchTimeDomain = *(*objc.ID)(avUintptrToPointer(pitchAddr))
		}
	})
	return avInitErr
}

// avPool opens an autorelease pool, which the func it returns drains, keeping
// the goroutine on its thread between: defer avPool()(). Without one, what
// AVFoundation autoreleases on a Go thread is never let go: six objects for
// each poll of a player, twenty times a second.
func avPool() func() {
	runtime.LockOSThread()
	pool := avPoolPush()
	return func() {
		avPoolPop(pool)
		runtime.UnlockOSThread()
	}
}

// avRetainObj takes an ownership reference (+1) on an ObjC object; nil-safe.
func avRetainObj(id objc.ID) objc.ID {
	if id != 0 {
		id.Send(avSels.retain)
	}
	return id
}

// avReleaseObj drops one ownership reference; nil-safe.
func avReleaseObj(id objc.ID) {
	if id != 0 {
		id.Send(avSels.release)
	}
}

// avUintptrToPointer converts an address held in a uintptr into an
// unsafe.Pointer without tripping vet's unsafeptr check (same pointer-to-pointer
// dereference idiom purego uses internally).
func avUintptrToPointer(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

// avGoCString copies a NUL-terminated C string safely (NULL -> "").
func avGoCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := avUintptrToPointer(p)
	const maxLen = 1 << 20
	var b []byte
	for i := 0; i < maxLen; i++ {
		c := *(*byte)(unsafe.Add(base, i))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
	return string(b)
}

// avStringObj creates a retained (+1) NSString from a Go string.
// Caller must avReleaseObj when done.
func avStringObj(s string) objc.ID {
	// Trailing NUL is added by purego for Go strings automatically.
	sid := objc.ID(avClasses.NSString).Send(avSels.stringWithUTF8, s)
	return avRetainObj(sid)
}

// avUTF8String reads a UTF8String selector result as a Go string.
func avUTF8String(id objc.ID) string {
	if id == 0 || avSels.UTF8String == 0 {
		return ""
	}
	return avGoCString(objc.Send[uintptr](id, avSels.UTF8String))
}

// avObjString extracts a string from NSString, NSURL, or anything with a
// UTF8String/absoluteString/description representation.
func avObjString(id objc.ID) string {
	return avObjStringDepth(id, 0)
}

func avObjStringDepth(id objc.ID, depth int) string {
	if id == 0 || depth > 3 {
		return ""
	}
	if id.Send(avSels.responds, avSels.UTF8String) != 0 {
		return avUTF8String(id)
	}
	if id.Send(avSels.responds, avSels.absoluteString) != 0 {
		return avObjStringDepth(id.Send(avSels.absoluteString), depth+1)
	}
	if id.Send(avSels.responds, avSels.description) != 0 {
		return avObjStringDepth(id.Send(avSels.description), depth+1)
	}
	return ""
}

// avNSDataFromBytes builds a retained (+1) NSData copying b. Caller releases.
func avNSDataFromBytes(b []byte) objc.ID {
	var ptr unsafe.Pointer
	if len(b) > 0 {
		ptr = unsafe.Pointer(&b[0])
	}
	d := objc.ID(avClasses.NSData).Send(avSels.dataWithBytes, ptr, uintptr(len(b)))
	runtime.KeepAlive(b)
	return avRetainObj(d)
}

// avDataBytes copies the contents of an NSData into a Go-owned slice.
func avDataBytes(d objc.ID) []byte {
	if d == 0 {
		return nil
	}
	n := objc.Send[uintptr](d, avSels.length)
	if n == 0 {
		return []byte{}
	}
	p := avUintptrToPointer(objc.Send[uintptr](d, avSels.bytes))
	if p == nil {
		return nil
	}
	return append([]byte(nil), unsafe.Slice((*byte)(p), n)...)
}

// avNSError builds a retained (+1) NSError with an optional localized
// description. Caller releases.
func avNSError(domain string, code int64, message string) objc.ID {
	dom := avStringObj(domain)
	defer avReleaseObj(dom)
	var info objc.ID
	if message != "" {
		msgStr := avStringObj(message)
		defer avReleaseObj(msgStr)
		key := avStringObj("NSLocalizedDescription") // NSLocalizedDescriptionKey's value
		defer avReleaseObj(key)
		info = avRetainObj(objc.ID(avClasses.NSDictionary).Send(avSels.dictWithObject, msgStr, key))
		defer avReleaseObj(info)
	}
	e := objc.ID(avClasses.NSError).Send(avSels.errorWithDomainCodeUserInfo, dom, code, info)
	return avRetainObj(e)
}

func avNSErrorText(errObj objc.ID) string {
	if errObj == 0 {
		return "unknown NSError"
	}
	msg := avObjString(errObj.Send(avSels.localizedDescription))
	if msg == "" {
		msg = avObjString(errObj)
	}
	domain, code := avNSErrorCode(errObj)
	return strings.TrimSpace(fmt.Sprintf("%s (%s %d)", msg, domain, code))
}

func avNSErrorCode(errObj objc.ID) (domain string, code int64) {
	if errObj == 0 {
		return "", 0
	}
	return avObjString(errObj.Send(avSels.domain)), int64(objc.Send[uintptr](errObj, avSels.code))
}

// avKeyTimeout is CoreMediaErrorDomain's code for a key that did not come
// within its 20 seconds.
const avKeyTimeout = -19152

// avFault is the message a track fails with for errObj, of its item or its key
// request, in the words the page's errors have, which Player.failed goes by:
// networkError for what trying the song again can mend, a key that came late
// among them, even one Spotify had granted; other otherwise.
func avFault(errObj objc.ID, other string) string {
	domain, code := avNSErrorCode(errObj)
	if domain == "NSURLErrorDomain" || domain == "CoreMediaErrorDomain" && code == avKeyTimeout {
		other = "networkError"
	}
	return other + " " + avShortLog(avNSErrorText(errObj))
}

// avDurationFromCMTime converts a numeric CMTime to time.Duration; ok=false
// for invalid, indefinite, infinite or zero-timescale times (never NaN).
func avDurationFromCMTime(t avCMTime) (time.Duration, bool) {
	if t.Flags&avCMTimeFlagsValid == 0 || t.Flags&avCMTimeImpliedMask != 0 || t.Timescale <= 0 {
		return 0, false
	}
	sec := float64(t.Value) / float64(t.Timescale)
	if sec < 0 {
		sec = 0
	}
	return time.Duration(sec * float64(time.Second)), true
}

// avCMTimeFromDuration builds a valid CMTime in microsecond units.
func avCMTimeFromDuration(d time.Duration) avCMTime {
	if d < 0 {
		d = 0
	}
	return avCMTime{Value: int64(d / time.Microsecond), Timescale: 1000000, Flags: avCMTimeFlagsValid}
}

var avSKDHexRe = regexp.MustCompile(`(?i)skd://([0-9a-fA-F]+)`)
var avBareHexRe = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// avAssetHex extracts the hex asset ID from an skd:// URI/identifier string,
// falling back to the Media's FileID when the identifier isn't skd://hex.
func avAssetHex(identifier, fallbackFileID string) string {
	identifier = strings.TrimSpace(identifier)
	if m := avSKDHexRe.FindStringSubmatch(identifier); len(m) > 1 && m[1] != "" {
		return m[1]
	}
	if avBareHexRe.MatchString(identifier) {
		return identifier
	}
	return fallbackFileID
}
