package spotify

import "sync/atomic"

// BrowserUserAgent is the browser whose identity Vinyl presents on this
// platform: Safari on macOS (tokenUserAgent), the Edge UA elsewhere. Every
// step of the playback path — access token, client-token, media lookup and
// licence — must name this same agent so Spotify never sees a token issued
// to one browser used from another.
func BrowserUserAgent() string { return tokenUserAgent }

var (
	harmonyVersion = new(atomic.Value)
	harmonySDKID   = new(atomic.Value)
	webClientVer   = new(atomic.Value)
)

func init() {
	harmonyVersion.Store("4.83.0")
	harmonySDKID.Store("harmony:4.83.0-2ceb6ec9e")
	webClientVer.Store("1.3.17.472.gfb79b4220c5a")
}

// CurrentHarmonyVersion is Harmony's untagged version, for melody's sdk_version.
func CurrentHarmonyVersion() string { return harmonyVersion.Load().(string) }

// CurrentHarmonySDKID is Harmony's tagged SDK ID, as client_version of a
// track-playback device registration.
func CurrentHarmonySDKID() string { return harmonySDKID.Load().(string) }

// CurrentClientVersion is the web player build client_data names.
func CurrentClientVersion() string { return webClientVer.Load().(string) }

// setWebVersions records versions read from the live web player scripts, so
// device registration and client-token data follow Spotify's builds without
// a release of Vinyl. Empty values keep what was known.
func setWebVersions(harmonyTagged, clientVersion string) {
	if harmonyTagged != "" {
		s := harmonyTagged
		if len(s) >= 8 && s[:8] == "harmony:" {
			s = s[8:]
		}
		harmonySDKID.Store("harmony:" + s)
		ver := s
		for i := 0; i < len(ver); i++ {
			if ver[i] == '-' {
				ver = ver[:i]
				break
			}
		}
		harmonyVersion.Store(ver)
	}
	if clientVersion != "" {
		webClientVer.Store(clientVersion)
	}
}
