// Package mobile is what the Android app calls, through gomobile: Spotify's
// catalogue, the listener's sign-in and playback, as the desktop app has
// them, with the app's own views instead of MyGo's. What crosses over is
// strings: JSON for what has a shape.
package mobile

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Host is the app, which Go calls back. It is called on Go's goroutines:
// the app hands what it does over to its own main thread.
type Host interface {
	// LoadPage has the app's hidden web view load url, the page that plays
	// (player.html), or leave the page it has for nothing when url is "".
	LoadPage(url string)
	// Changed hands over the state of playback (State) when what plays,
	// whether it plays or where it is changed.
	Changed(state string)
}

var (
	host Host
	dir  string
	pl   *player.Player
	loop = newSerial()
)

// Start sets up the app's Go side: dataDir is where it keeps the listener's
// sign-in and what it learns of Spotify. It is called once, first.
func Start(dataDir string, h Host) {
	host, dir = h, dataDir
	spotify.OpsFile = filepath.Join(dir, "queries.json")
	spotify.LoadOps()
	spotify.ClientTokenFile = filepath.Join(dir, "client-token")
	spotify.Renew = renew
	// Searching works signed out, as the desktop app's browsing does.
	spotify.RenewGuest = spotify.AnonymousIdentity
	loop.do(func() {
		pl = player.New(loop.post)
		pl.NewWeb = func() (*player.Web, error) {
			return player.NewPageWeb(h.LoadPage, func() { h.LoadPage("") })
		}
		pl.Changed = func() { h.Changed(state()) }
	})
}

// SetProxy has Spotify's requests go through proxy, host:port or a URL, as
// the network's settings name it; "" sends them direct. Android tells apps
// its proxy, which Go does not read for itself.
func SetProxy(proxy string) error {
	u, err := spotify.ParseProxy(proxy)
	if err != nil {
		return err
	}
	spotify.SetProxy(u)
	return nil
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
		return spotify.Identity{}, spotify.ErrSignedOut
	}
	return id, err
}

// SignIn signs in with the cookies the sign-in page left (the web view's
// CookieManager for open.spotify.com), keeps them and returns who signed in,
// as Profile's JSON. It blocks on the network.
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
// Profile's JSON, or "" when nobody is signed in. It blocks on the network.
func Restore() (string, error) {
	if _, err := os.Stat(cookiesFile()); err != nil {
		return "", nil
	}
	if _, err := spotify.CurrentIdentity(); err != nil {
		if errors.Is(err, spotify.ErrSignedOut) {
			return "", nil
		}
		return "", err
	}
	return profile()
}

func profile() (string, error) {
	p, err := spotify.Account()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}

// SignOut forgets the listener and stops what plays.
func SignOut() {
	os.Remove(cookiesFile())
	spotify.SignOut()
	loop.do(func() { pl.CloseWeb() })
}

// Search returns the tracks q finds, as JSON of []spotify.Track. It blocks
// on the network.
func Search(q string) (string, error) {
	tracks, err := spotify.Search(q, 30)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(tracks)
	return string(b), err
}

// Play plays tracks, JSON of []spotify.Track as Search gives, from start.
func Play(tracks string, start int) error {
	var list []spotify.Track
	if err := json.Unmarshal([]byte(tracks), &list); err != nil {
		return err
	}
	loop.do(func() { pl.PlayQueue(list, start) })
	return nil
}

func TogglePlay()       { loop.do(func() { pl.TogglePlay() }) }
func Next()             { loop.do(func() { pl.Next() }) }
func Prev()             { loop.do(func() { pl.Prev() }) }
func Seek(ms int64)     { loop.do(func() { pl.Seek(time.Duration(ms) * time.Millisecond) }) }
func State() (s string) { loop.do(func() { s = state() }); return }

// playback is what the app shows of what plays.
type playback struct {
	Track    *spotify.Track `json:"track"`
	Playing  bool           `json:"playing"`
	Loading  bool           `json:"loading"`
	Position int64          `json:"positionMs"`
	Duration int64          `json:"durationMs"`
	Err      string         `json:"error"`
}

// state is playback as JSON. It runs on the loop.
func state() string {
	b, _ := json.Marshal(playback{
		Track:    pl.Current(),
		Playing:  pl.Playing(),
		Loading:  pl.Loading(),
		Position: pl.Position().Milliseconds(),
		Duration: pl.Duration().Milliseconds(),
		Err:      pl.Err(),
	})
	return string(b)
}

// serial runs what is posted to it one at a time, in order, on a goroutine
// of its own: the player's main thread, which it takes everything it does
// to be on. Posting never blocks, so the player may post from within.
type serial struct {
	mu   sync.Mutex
	jobs []func()
	wake chan struct{}
}

func newSerial() *serial {
	s := &serial{wake: make(chan struct{}, 1)}
	go s.run()
	return s
}

func (s *serial) post(fn func()) {
	s.mu.Lock()
	s.jobs = append(s.jobs, fn)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// do runs fn on the loop and waits for it.
func (s *serial) do(fn func()) {
	done := make(chan struct{})
	s.post(func() { fn(); close(done) })
	<-done
}

func (s *serial) run() {
	for range s.wake {
		for {
			s.mu.Lock()
			if len(s.jobs) == 0 {
				s.mu.Unlock()
				break
			}
			fn := s.jobs[0]
			s.jobs = s.jobs[1:]
			s.mu.Unlock()
			fn()
		}
	}
}
