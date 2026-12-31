// Package mobile is what the phone apps call, through gomobile: Spotify's
// catalogue, the listener's sign-in and playback, as the desktop app has
// them, with the app's own views instead of MyGo's. What crosses over is
// strings: JSON for what has a shape. The calls that ask Spotify block on
// the network, so the app makes them off its main thread.
package mobile

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/i18n"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Host is the app, which Go calls back. It is called on Go's goroutines:
// the app hands what it does over to its own main thread.
type Host interface {
	// LoadPage has the app's hidden web view load url, the page that plays
	// (player.html), or leave the page it has for nothing when url is "".
	LoadPage(url string)
	// LoadVideo opens a separate visible page. An empty URL releases it.
	LoadVideo(url string)
	// Changed hands over the state of playback (State) when what plays,
	// whether it plays or where it is changed.
	Changed(state string)
	SetDeviceVolume(fraction float64)
}

var (
	dir      string
	cacheDir string
	pl       *player.Player
	loop     = newSerial()

	meMu sync.Mutex
	me   string // the username of who is signed in, "" for nobody
)

// nativeAudio, if set, has the player play without a page (ios.go).
var nativeAudio func(*player.Player)

// SetLanguage selects the app's language before Start makes any requests.
func SetLanguage(tag string) {
	i18n.SetLocaleFunc(func() string { return tag })
}

// Start sets up the app's Go side: dataDir is where it keeps the listener's
// sign-in and what it learns of Spotify, cache where it keeps the parts of
// tracks played, which the system may clear. It is called once.
func Start(dataDir, cache string, h Host) {
	dir, cacheDir = dataDir, cache
	spotify.OpsFile = filepath.Join(dir, "queries.json")
	spotify.LoadOps()
	spotify.ClientTokenFile = filepath.Join(dir, "client-token")
	spotify.Renew = renew
	// Browsing works signed out, as the desktop app's does.
	spotify.RenewGuest = spotify.AnonymousIdentity
	loop.do(func() {
		phone.host = h
		phone.local, phone.volume = 1, 1
		pl = player.New(loop.post)
		pl.NewWeb = func() (*player.Web, error) {
			w, err := player.NewPageWeb(h.LoadPage, func() { h.LoadPage("") })
			if err == nil {
				w.Cache = pl.Cache
			}
			return w, err
		}
		pl.NewVideo = func() (*player.Web, error) {
			return player.NewVideoPage(h.LoadVideo)
		}
		if nativeAudio != nil {
			nativeAudio(pl)
		}
		pl.SoundChanged = listenSound
		pl.Cued = func(spotify.Track, bool) { finishListen() }
		pl.Finished = finishListen
		pl.Changed = func() {
			if remote() {
				pl.StopAfterTrack = false
			}
			if phone.current != nil {
				phone.controller.Report()
			}
			listenNow()
			keepSession()
			h.Changed(state())
		}
	})
}

// SetProxy has Spotify's requests go through proxy, host:port or a URL;
// "" sends them direct. Android tells apps its proxy, which Go does not read
// for itself, and the listener may set their own.
func SetProxy(proxy string) error {
	u, err := spotify.ParseProxy(proxy)
	if err != nil {
		return err
	}
	spotify.SetProxy(u)
	return nil
}

// NetworkChanged retires idle tunnels and reopens both dealer connections.
func NetworkChanged() {
	spotify.Client.CloseIdleConnections()
	RetryConnect()
}

// SetHighQuality asks for the highest bitrate, Premium's, from the next
// track on: a free account's tracks fall back to the lowest.
func SetHighQuality(on bool) { spotify.SetHighQuality(on) }

// SetCache keeps up to mb megabytes of the tracks played, to play them
// again without the network; 0 keeps none.
func SetCache(mb int) {
	loop.do(func() {
		var c *player.Cache
		if mb > 0 {
			c = player.NewCache(filepath.Join(cacheDir, "tracks"), int64(mb)<<20)
		}
		pl.Cache = c
		if pl.Web != nil {
			pl.Web.Cache = c
		}
		if b, ok := pl.Backend.(interface{ SetCache(*player.Cache) }); ok {
			b.SetCache(c)
		}
	})
}

// cookiesFile keeps the cookies of the listener's sign-in, in the app's own
// storage, which no other app reads.
func cookiesFile() string { return filepath.Join(dir, "account-cookies") }

// renew gets the listener a fresh identity with the cookies they signed in
// with, as the desktop app does without its web view.
func renew() (spotify.Identity, error) {
	b, _ := os.ReadFile(cookiesFile())
	if len(b) == 0 {
		return spotify.Identity{}, spotify.ErrSignedOut
	}
	id, err := spotify.AccountIdentity(string(b))
	if errors.Is(err, spotify.ErrStaleCookies) {
		log.Printf("renew: the cookies kept are signed out; dropped")
		os.Remove(cookiesFile())
		ForgetSearch("")
		return spotify.Identity{}, spotify.ErrSignedOut
	}
	return id, err
}

// SignIn signs in with the cookies the sign-in page left (the web view's
// CookieManager for open.spotify.com), keeps them and returns who signed in,
// as Profile's JSON.
func SignIn(cookies string) (string, error) {
	id, err := spotify.AccountIdentity(cookies)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(cookiesFile(), []byte(cookies), 0o600); err != nil {
		return "", err
	}
	spotify.SetIdentity(id)
	return profile()
}

// Restore signs in as the listener did last time, returning who it is as
// Profile's JSON, or "" when nobody is signed in. With the network slow or
// down it is who they were last time: only Spotify saying the sign-in is
// over signs them out.
func Restore() (string, error) {
	if _, err := os.Stat(cookiesFile()); err != nil {
		return "", nil
	}
	_, err := spotify.CurrentIdentity()
	if errors.Is(err, spotify.ErrSignedOut) {
		os.Remove(profileFile())
		return "", nil
	}
	if err == nil {
		var p string
		if p, err = profile(); err == nil {
			return p, nil
		}
	}
	kept, _ := os.ReadFile(profileFile())
	var p spotify.Profile
	if json.Unmarshal(kept, &p) != nil || p.UserID == "" {
		return "", err
	}
	log.Printf("restore: using saved profile after network failure (%T)", err)
	setMe(p.UserID)
	return string(kept), nil
}

// profileFile keeps who signed in, for a start without the network.
func profileFile() string { return filepath.Join(dir, "profile.json") }

func profile() (string, error) {
	p, err := spotify.Account()
	if err != nil {
		return "", err
	}
	setMe(p.UserID)
	s, err := asJSON(p, nil)
	if err == nil {
		os.WriteFile(profileFile(), []byte(s), 0o600)
	}
	return s, err
}

func setMe(user string) {
	if user == signedIn() {
		return
	}
	listeningDisk.do(func() {})
	next := openRecorder(dir, user)
	loop.do(func() {
		if listener != nil && pl != nil {
			finishListen()
		}
		listener = next
		meMu.Lock()
		me = user
		meMu.Unlock()
		syncConnect()
	})
}

func signedIn() string {
	meMu.Lock()
	defer meMu.Unlock()
	return me
}

// SignOut forgets the listener and stops what plays.
func SignOut() {
	ForgetSearch("")
	os.Remove(cookiesFile())
	os.Remove(profileFile())
	setMe("")
	spotify.SignOut()
	loop.do(func() {
		cancelSleep()
		pl.Clear()
		os.Remove(sessionFile())
		sessionTrack = ""
	})
}

// asJSON is v as JSON, or err.
func asJSON(v any, err error) (string, error) {
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(v)
	return string(b), err
}
