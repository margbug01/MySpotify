package player

import (
	"context"
	"errors"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	mygo "vinyl/internal/player/desktop"

	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// Output plays a track's audio: the web player's (see Web), or in tests
// package audio's.
type Output interface {
	Play()
	Pause()
	Playing() bool
	Seek(time.Duration)
	Position() time.Duration
	Duration() time.Duration
	OnEnd(func()) (off func())
	SetVolume(float64)
	Close()
}

// systemOutput is an Output the system pauses, plays and skips by itself,
// as the web player's (see webOut.OnSystem).
type systemOutput interface {
	OnSystem(func(cmd string, at time.Duration)) (off func())
}

// Bands is how many bands of pitch Levels splits a spectrum into.
const Bands = 24

type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// Player plays a queue of tracks. Its methods run on the main thread;
// loading happens on goroutines, whose results post brings back there.
type Player struct {
	post func(func())
	// Web plays what loads; without it, as in tests, nothing does.
	Web    *Web
	Cache  *Cache
	NewWeb func() (*Web, error)
	// Backend, when non-nil, plays audio in place of Web (a native AVPlayer
	// backend on macOS); NewBackend builds one lazily when Backend and Web
	// are both nil. Video still plays in Video's page.
	Backend    AudioBackend
	NewBackend func() (AudioBackend, error)
	// Video plays music videos, made by NewVideo the first time one plays.
	Video    *Web
	NewVideo func() (*Web, error)
	idle     *time.Timer
	idleGen  int
	// videoWait is how long Video's page is to stay, unused as it is now, 0
	// while it is in use; videoGen counts those waits.
	videoWait time.Duration
	videoGen  int
	// Leads, if set, returns how far the listener has the music video of
	// a song run ahead of it, where they set it (VideoLead).
	Leads func(id string) (time.Duration, bool)
	// Loudness, if set, returns how loud the song id is, in LUFS, and
	// whether it was heard to be: not, a guess, which the page corrects as
	// it hears it. HeardLoudness hears what the page measured of a song
	// as it played.
	Loudness      func(id string) (lufs float64, known bool)
	HeardLoudness func(id string, lufs float64)
	// Changed, if set, hears that what plays, where it is or whether it
	// plays changed.
	Changed func()
	Control func(string, any) bool
	// RepeatCycled hears local choices only. Connect handles its own
	// requests, which the other device may refuse.
	RepeatCycled func(before, after RepeatMode)
	// StopAfterTrack takes precedence over repeating and advancing the queue.
	StopAfterTrack bool
	// Cued reports a new play, including reusing the same output for
	// another pass. Retries and seeks resume the current play instead.
	Cued func(track spotify.Track, automatic bool)
	// Finished reports that there is no next track to cue.
	Finished     func()
	SoundChanged func(at time.Time, sounding bool)
	// Fading moves the current listen out of the way for the next.
	// The old output can still play or stall until the page lets it go.
	Fading      func()
	FadeChanged func(at time.Time, sounding, done bool)
	leaving     soundOutput
	advancing   bool // inside the automatic transition and any synchronous Connect command

	queue        []spotify.Track
	queueAccount string // private replay queues stay with the listener, even after a source is cleared
	order        []int  // the queue's indices in play order: shuffled or not
	at           int    // where in order the current track is, -1 for none
	shuffle      bool
	repeat       RepeatMode
	volume       float64
	eq           []float64 // the gain of each band in dB, nil with the equalizer off
	norm         float64   // the loudness songs are brought to, in LUFS; 0 for as they are
	// crossfade is how many seconds a song overlaps the next, 0 for none;
	// crossing is set while the song after starts over it, and overlap is how
	// long it fades in over, taken by the song it opens.
	crossfade float64
	crossing  time.Duration
	overlap   float64
	rate      float64 // how fast episodes play, 0 as 1; songs play at their own pace

	// A radio goes on with the tracks its feed gives, as the queue nears
	// its end, for as long as nothing else is played.
	radio      string
	feed       func(got func([]spotify.Track))
	radioSongs map[string]bool // the IDs of the songs it gave
	fedAfter   string          // the ID of the last song when it was last asked
	radioGen   int             // counts radios, to drop what an old one gives
	feeding    bool            // the feed is asked
	awaiting   bool            // at the queue's end, for what the feed gives
	autoFeed   bool            // an end, not a skip, began the wait

	track         *spotify.Track
	mirroredQueue bool // remains true when a remote output stops before the next cue
	out           Output
	// media is where the track's audio is, once resolved; video whether
	// its music video plays rather than its audio, when it has one, and
	// showsVideo whether out is the video.
	media           *spotify.Media
	video           bool
	videoBackground bool // keep the preference while the screen is away
	videoRequest    int  // invalidates a manifest still loading across a switch
	showsVideo      bool
	lead            time.Duration // how far the video shown likely runs ahead of the song
	fade            fader
	loading         bool
	playing         bool // what the listener wants: false while paused
	err             string
	gen             int // counts loads, to drop the results of stale ones
	skipped         int // the tracks skipped, as they could not play, before this one
	// loadCancel cancels the current load's media lookup once a newer load
	// or CloseWeb supersedes it; coalesceGen identifies the last scheduled
	// coalesced skip so earlier settle timers do nothing; lastSkipAt is when
	// the listener last asked for Next.
	loadCancel  context.CancelFunc
	coalesceGen int
	lastSkipAt  time.Time
	aheadGen    atomic.Uint64 // bumped on each new cue/close; stale ahead timers check it

	// Spotify turned the track away for asking too often: it loads again
	// once the wait is over, if it is to play then.
	waiting   bool
	throttles int // the times in a row, to wait longer each
	offline   int // the times in a row the network was down, likewise
	outages   int // the times in a row Spotify's servers failed, likewise
	flaky     int // the times this track failed on the network, Spotify answering
	// cooling is whether Spotify's wait is still running: a track picked
	// meanwhile waits with it, rather than asking for a licence the
	// service turns away; cools counts the waits, so an earlier one's end
	// doesn't cut a later one short.
	cooling bool
	cools   int

	lyrics       []lyrics.Line
	lyricsLoaded bool
	lyricsGen    int // counts lyrics loads/reloads, to drop stale fetches after cue or language change
	// lyricsTW is whether the lyrics were last fetched to be written in
	// Traditional Chinese: ReloadLyrics fetches again only when that changes.
	lyricsTW bool
	// ahead are the lyrics of the track after this one, fetched as this
	// one plays: LRCLIB, busy, can take seconds.
	ahead struct {
		id    string
		lines []lyrics.Line
	}
	// upNext is the track after this one resolved as this one plays
	// (mediaAhead): its media, and when, as its CDN URLs are signed for a
	// while.
	upNext struct {
		id    string
		m     *spotify.Media
		at    time.Time
		epoch uint64
	}
	cover []byte // the cover the system shows of the track, once loaded
	// Only an actual remote output or an explicitly released idle page
	// needs the native session on macOS. Loading local audio never does.
	nativeShown bool
	idleNative  bool
	pageNamed   *Web // the page last given the current track's metadata

	// pending holds a seek asked for while the track loads.
	pending time.Duration
	// A seek playing fades out, then lands, then fades in: meanwhile the
	// position is where it goes.
	seeking bool
	seekTo  time.Duration
	seekGen int
}

func New(post func(func())) *Player {
	p := &Player{post: post, at: -1, volume: 0.8, lyricsTW: traditional()}
	// The media keys, and the controls of Control Center.
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		switch cmd {
		case mygo.MediaPlay, mygo.MediaPause:
			log.Printf("player: native play=%t remote=%t", cmd == mygo.MediaPlay, p.IsRemote())
			p.SetPlaying(cmd == mygo.MediaPlay)
		case mygo.MediaNext:
			p.Next()
		case mygo.MediaPrevious:
			p.Prev()
		case mygo.MediaSeek:
			p.Seek(pos)
		}
		p.post(func() {})
	})
	return p
}

// sync shows the system, and Changed, where playback is.
func (p *Player) sync() {
	p.updateIdle()
	if p.Changed != nil {
		defer p.Changed()
	}
	if p.track == nil {
		p.hideNativeNowPlaying()
		p.pageNamed = nil
		return
	}
	page := p.pageOut()
	if page != nil {
		if page.w != p.pageNamed || p.nativeShown {
			p.announce(p.track, p.cover)
		}
		return // WebKit follows the page itself.
	}
	if !p.needsNativeNowPlaying() {
		p.hideNativeNowPlaying()
		p.pageNamed = nil
		return
	}
	if !p.nativeShown {
		p.announce(p.track, p.cover)
		return
	}
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, p.Position())
}

// pageNowPlaying is whether the system shows a page playing as a media
// session of its own: WebKit's does, on macOS, which no setting turns off;
// WebView2's is turned off (see app.go).
var pageNowPlaying = runtime.GOOS == "darwin"

func (p *Player) needsNativeNowPlaying() bool {
	if p.isNativeAudio() && !p.showsVideo && !p.IsRemote() {
		return true
	}
	return !pageNowPlaying || p.IsRemote() || p.idleNative
}

func (p *Player) hideNativeNowPlaying() {
	if p.nativeShown {
		mygo.NowPlaying.Clear()
		nativeNowPlayingVisible(false)
		p.nativeShown = false
	}
}

// pageOut is the page playing the track, if the system shows it.
func (p *Player) pageOut() *webOut {
	if o, ok := p.out.(*webOut); ok && pageNowPlaying && o.w != nil {
		return o
	}
	return nil
}

// system follows what the system did to what plays rather than Vinyl.
// WebKit pauses and plays the page itself for the media keys, Control
// Center and apps such as Mami, which pauses what plays while one talks:
// Vinyl went on showing it playing, kept it from being let go when idle,
// and told Spotify Connect it played. It passes the page the skips and
// seeks too.
func (p *Player) system(cmd string, at time.Duration) {
	switch cmd {
	case "pause", "play":
		playing := cmd == "play"
		if p.out == nil || p.playing == playing {
			return
		}
		log.Printf("player: %s from the system", cmd)
		p.playing = playing
		if playing {
			// A pause of Vinyl's faded it out.
			p.fade.fade(1, fadeIn, nil)
		}
		p.sync()
	case "next":
		p.Next()
	case "previous":
		p.Prev()
	case "seek":
		p.Seek(at)
	}
}

// announce shows the system the track, and its cover once loaded. Where
// the system shows the page playing it (pageOut), the page shows it, and
// the app nothing beside it: the app showed it too, as a second session
// beside the page's, titled Vinyl and naming no song (#27).
func (p *Player) announce(t *spotify.Track, artwork []byte) {
	if o := p.pageOut(); o != nil {
		o.w.nowPlaying(t, artwork)
		p.hideNativeNowPlaying()
		p.pageNamed = o.w
		return
	}
	p.pageNamed = nil
	if !p.needsNativeNowPlaying() {
		p.hideNativeNowPlaying()
		return
	}
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	rate := 1.0
	if t.Episode && p.rate > 0 {
		rate = p.rate
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    t.Name,
		Artist:   t.ArtistNames(),
		Album:    t.Album.Name,
		Artwork:  artwork,
		Duration: t.Length(),
		Position: p.SongPosition(),
		Rate:     rate,
		State:    state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
	p.nativeShown = true
	nativeNowPlayingVisible(true)
}

// nativeNowPlayingVisible also changes the native client's eligibility on
// macOS: clearing its metadata alone left a stopped card beside WebKit's.
var nativeNowPlayingVisible = setNativeNowPlayingVisible

func (p *Player) ended() {
	if f, ok := p.out.(interface {
		Fault() (string, int, time.Duration)
	}); ok {
		if msg, licence, wait := f.Fault(); msg != "" {
			if strings.HasPrefix(msg, "backendError ") {
				p.pending = p.Position()
				p.stop()
				p.closeAudioBackend()
				p.err, p.playing = "音频播放进程已退出，点击播放重试", false
				p.sync()
				return
			}
			// A phone's controlled video page can lack EME while its separate
			// audio player works. If audio also lacks it, stop on this track.
			phoneVideo := p.showsVideo && p.Video != nil && p.Video.browserKey != ""
			if !phoneVideo && (strings.HasPrefix(msg, "keySystemError keySystemNoAccess") || strings.HasPrefix(msg, "keySystemError keySystemNoEME")) {
				p.err = "当前播放器不支持所需 DRM（Widevine / EME），无法播放加密媒体"
				p.playing = false
				p.sync()
				return
			}
			if p.showsVideo {
				p.videoFailed(msg)
				return
			}
			if strings.HasPrefix(msg, "startTimeout ") {
				// The songs after would not start either: it stays at this
				// one, to try again in a page made anew.
				p.pending = p.Position()
				p.stop()
				p.closeAudioBackend()
				p.err, p.playing = "播放没能开始，这台设备可能解不开加密音频（DRM），点击播放重试", false
				p.sync()
				return
			}
			p.failed(msg, licence, wait)
			return
		}
	}
	// Played to its end, under Spotify Connect too: the next 429 waits
	// 30 seconds again, not the 8 minutes the last ones came to.
	p.throttles, p.flaky, p.outages = 0, 0, 0
	// An output can end during the pause fade. A cue without an output
	// can still advance, including to fetch the next radio page.
	if p.StopAfterTrack || p.out != nil && !p.playing {
		p.StopAfterTrack = false
		p.finishPlay()
		p.playing = false
		p.sync()
		return
	}
	p.advancing = true
	defer func() { p.advancing = false }()
	if p.control("advance", nil) {
		return
	}
	if p.repeat == RepeatOne {
		p.cued(*p.track)
		p.out.Seek(0)
		p.out.Play()
		return
	}
	if p.at+1 >= len(p.order) && p.feed != nil {
		p.finishPlay()
		p.awaitFeed()
		return
	}
	if p.at+1 >= len(p.order) && p.repeat == RepeatOff {
		p.finishPlay()
		p.playing = false
		p.sync()
		return
	}
	// The same song next, as a queue of one repeating: it plays again
	// here, as with RepeatOne. Loaded anew, it would cost one more of the
	// licences Spotify gives a device only so many of in a few hours.
	if at := (p.at + 1) % len(p.order); p.queue[p.order[at]].ID == p.track.ID {
		p.at = at
		next := p.queue[p.order[at]]
		p.track = &next
		p.cued(next)
		p.out.Seek(0)
		p.out.Play()
		p.sync()
		return
	}
	p.Next()
}

// failed goes on from a track the page could not play, for msg: licence is
// how the licence service last answered for it, wait how long it asked to
// wait.
func (p *Player) failed(msg string, licence int, wait time.Duration) {
	// A licence for more than the lowest bitrate is Premium's: a track
	// refused it is asked for again at the lowest, where it was.
	if licence == http.StatusForbidden && p.media != nil && p.track != nil {
		if spotify.Downgrade(p.track.URI(), p.media.Bitrate) {
			log.Printf("player: %dk licence refused; falling back to 128k", p.media.Bitrate/1000)
			from := p.Position()
			p.stop()
			p.loadSkipping(p.at, p.skipped, true, from, false)
			return
		}
		spotify.UndoDowngrade(p.track.URI())
	}
	switch {
	case licence >= 500:
		p.outage()
	case licence == http.StatusTooManyRequests:
		p.throttled(wait)
	case licence == http.StatusUnauthorized, licence == http.StatusForbidden:
		// Turned down: the rest of the queue would be too, one after
		// another. Or offline, the identity could not be renewed.
		p.unlessOffline(false, func() {
			p.err = "这首歌暂时无法播放"
			p.playing = false
			p.sync()
		})
	default:
		// The page tried again, and could not: on to the next.
		at, skipped := p.at, p.skipped
		p.unlessOffline(pageNetFault(msg, licence), func() {
			p.err = "这首歌暂时无法播放"
			p.skip(at, skipped)
		})
	}
}

// unlessOffline does then with the track that could not load or play, but
// not with the network down, which no track would play without: the queue
// skipped through all of them and stopped. The track waits for the network
// then, and loads again from where it was. flaky says the network failed it,
// as a timeout or a connection cut: then it is tried again where it was a
// few times even with Spotify answering, as a link or a proxy that drops
// connections now and then answers between its drops; on it went, three
// tracks failed as the identity could not be renewed, and it stopped.
func (p *Player) unlessOffline(flaky bool, then func()) {
	from := p.Position()
	p.stop()
	p.pending, p.loading = from, true
	gen, up := p.gen, online
	go func() {
		ok := up()
		p.post(func() {
			if gen != p.gen {
				return
			}
			p.loading = false
			if ok && flaky && p.flaky < flakyTries {
				p.flaky++
				log.Printf("player: network failed the track, again (%d)", p.flaky)
				p.again(2*time.Second<<(p.flaky-1), "网络不稳定，正在重试")
				return
			}
			if ok {
				then()
				return
			}
			wait := min(2*time.Second<<min(p.offline, 4), 30*time.Second)
			p.offline++
			log.Printf("player: offline, again in %v", wait)
			p.again(wait, "网络已断开，恢复后接着播放")
		})
	}()
	p.sync()
}

// online reports whether Spotify can be reached; tests swap it.
var online = spotify.Reachable

// flakyTries is how many times a track the network failed is tried again,
// Spotify answering, before it is passed over: after 2, 4 and 8 seconds.
const flakyTries = 3

// netFault reports whether err is the network's, as a timeout or a
// connection cut, rather than an answer of Spotify's.
func netFault(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF)
}

// pageNetFault reports whether the page could not play the track for the
// network: hls.js's network errors, the media element's, or a licence or
// certificate request no answer came back for (licence 0).
func pageNetFault(msg string, licence int) bool {
	return strings.HasPrefix(msg, "networkError ") || strings.HasPrefix(msg, "media 2 ") ||
		strings.HasPrefix(msg, "keySystemError ") && licence == 0
}

// serverFault reports whether err is Spotify's own servers failing.
func serverFault(err error) bool {
	var se *spotify.ServerError
	return errors.As(err, &se)
}

// outage waits for Spotify's servers to work again, longer each time they
// still do not, then loads the track again from where it was. No other track
// would play meanwhile: passed off as the network's, a 500 for each licence
// had the queue skipping through its songs (2026-12-24).
func (p *Player) outage() {
	wait := min(5*time.Second<<min(p.outages, 4), time.Minute)
	p.outages++
	log.Printf("player: Spotify's servers fail, again in %v", wait)
	p.again(wait, "Spotify 服务异常，稍后自动重试")
}

// throttled waits as Spotify asked, wait, or longer each time if it did not
// say, then loads the track again from where it was, or the one picked
// while it waited.
func (p *Player) throttled(wait time.Duration) {
	if wait <= 0 {
		wait = 30 * time.Second << min(p.throttles, 4)
	}
	wait = min(wait, 30*time.Minute)
	p.throttles++
	log.Printf("player: throttled, again in %v", wait)
	from := p.Position()
	p.stop()
	p.cool(from)
	p.cooling = true
	p.cools++
	cools := p.cools
	afterFunc(wait, func() {
		p.post(func() {
			if cools != p.cools {
				return
			}
			p.cooling = false
			if !p.waiting {
				return
			}
			p.waiting = false
			if p.playing {
				p.loadSkipping(p.at, p.skipped, true, p.pending, false)
			}
		})
	})
}

// cool has the current track wait, from from, for Spotify's wait to end.
func (p *Player) cool(from time.Duration) {
	p.pending, p.waiting = from, true
	p.err = "Spotify 暂时限流，稍后重试"
	p.sync()
}

// again loads the track again from where it is once wait is over, if it is
// to play then; msg says why it waits.
func (p *Player) again(wait time.Duration, msg string) {
	from := p.Position()
	p.stop()
	p.pending, p.waiting = from, true
	p.err = msg
	gen := p.gen
	afterFunc(wait, func() {
		p.post(func() {
			if gen != p.gen || !p.waiting {
				return
			}
			p.waiting = false
			if p.playing {
				p.loadSkipping(p.at, p.skipped, true, p.pending, false)
			}
		})
	})
	p.sync()
}

// afterFunc runs fn after d, on a goroutine; tests run it when they like.
var afterFunc = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }

// skip goes on from the track at order[at], which cannot play, unless
// nothing in the queue can: skipped of them so far.
func (p *Player) skip(at, skipped int) {
	if skipped+1 >= len(p.order) || skipped+1 >= 3 {
		if skipped+1 >= 3 {
			p.err = "连续三首无法播放，已停止自动切歌"
		}
		p.playing = false
		p.sync()
		return
	}
	p.loadSkipping((at+1)%len(p.order), skipped+1, p.playing, 0, true)
}

// PlayQueue replaces the queue with tracks and plays the one at start.
func (p *Player) PlayQueue(tracks []spotify.Track, start int) {
	p.PlayContext("", tracks, start)
}

// PlayContext replaces the queue with tracks, passing contextURI to Connect when non-empty.
func (p *Player) PlayContext(contextURI string, tracks []spotify.Track, start int) {
	p.playContext(contextURI, tracks, start, "")
}

// PlayAccountQueue keeps a private queue local to an account. The account
// is never sent to Connect as a context or as track metadata. It reports
// whether the queue was replaced here, rather than on another device.
func (p *Player) PlayAccountQueue(account string, tracks []spotify.Track, start int) bool {
	return account != "" && p.playContext("", tracks, start, account)
}

func (p *Player) playContext(contextURI string, tracks []spotify.Track, start int, account string) bool {
	if len(tracks) == 0 {
		return false
	}
	start = min(max(start, 0), len(tracks)-1)
	p.endRadio()
	gen := p.gen
	if p.control("play", QueueRequest{Tracks: tracks, Start: start, ContextURI: contextURI, Account: account}) {
		// Through Connect it plays here at once too (StartQueue), unless
		// another device plays or Connect is away.
		return p.gen != gen
	}
	p.StartQueue(tracks, start, account)
	return true
}

// ForgetAccountQueue drops the previous account's queue and pending loads
// on sign-out. An ordinary queue keeps its usual pause and resume behavior.
func (p *Player) ForgetAccountQueue() bool {
	if p.queueAccount == "" {
		return false
	}
	p.gen++
	p.seekGen++
	p.endRadio()
	p.stop()
	p.queueAccount = ""
	p.track, p.queue, p.order, p.at = nil, nil, nil, -1
	p.loading, p.playing, p.waiting, p.video = false, false, false, false
	p.pending, p.err = 0, ""
	p.media, p.cover, p.lyrics, p.lyricsLoaded = nil, nil, nil, false
	p.ahead.id, p.ahead.lines = "", nil
	p.upNext.id, p.upNext.m = "", nil
	p.sync()
	return true
}

// playQueue makes tracks the queue here and plays the one at start.
func (p *Player) playQueue(tracks []spotify.Track, start int) {
	p.queue = append([]spotify.Track(nil), tracks...)
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	if p.shuffle {
		p.shuffleOrder(start)
		p.load(0)
		return
	}
	p.load(start)
}

// PlayRadio plays tracks in their order, then goes on with those feed
// gives as the queue nears its end, until something else is played. The
// radio's name says which it is. feed calls got on the main thread.
func (p *Player) PlayRadio(name string, tracks []spotify.Track, feed func(got func([]spotify.Track))) {
	if len(tracks) == 0 {
		return
	}
	shuffle := p.shuffle
	p.shuffle = false
	if !p.control("play", QueueRequest{Tracks: tracks, Start: 0}) {
		p.queueAccount = ""
		p.endRadio()
		p.playQueue(tracks, 0)
	}
	p.shuffle = shuffle
	p.tune(name, tracks, feed)
}

// RadioFrom makes the track playing the first of a radio's queue, which
// goes on with tracks, then with those feed gives: without starting it
// over. Played through Spotify Connect, the queue is Spotify's, and is
// given it: made here only, it was put back at Spotify's next word.
func (p *Player) RadioFrom(name string, tracks []spotify.Track, feed func(got func([]spotify.Track))) {
	if p.track == nil {
		return
	}
	queue := []spotify.Track{*p.track}
	next := newTracks(queue, tracks)
	queue = append(queue, next...)
	if !p.control("upnext", next) {
		p.queueAccount = ""
		p.queue, p.order, p.at = queue, make([]int, len(queue)), 0
		for i := range p.order {
			p.order[i] = i
		}
	}
	p.tune(name, queue, feed)
}

// AttachRadio makes the queue the radio name's, which feed goes on with,
// as after restoring a session that played it.
func (p *Player) AttachRadio(name string, feed func(got func([]spotify.Track))) {
	p.tune(name, p.queue, feed)
}

// tune makes the radio name, which gave tracks, the one playing, and feed
// what it goes on with.
func (p *Player) tune(name string, tracks []spotify.Track, feed func(got func([]spotify.Track))) {
	p.endRadio()
	p.radio, p.feed = name, feed
	p.radioSongs = make(map[string]bool, len(tracks))
	for _, t := range tracks {
		p.radioSongs[t.ID] = true
	}
	p.refill()
}

// EndRadio stops the radio playing: the song playing plays on, but the
// songs the radio queued after it go, and it adds no more.
func (p *Player) EndRadio() {
	if p.radio == "" && p.feed == nil {
		return
	}
	awaiting := p.awaiting
	p.endRadio()
	if p.at >= 0 && p.at+1 < len(p.order) && !p.control("upnext", []spotify.Track{}) {
		kept := make([]spotify.Track, p.at+1)
		for i, k := range p.order[:p.at+1] {
			kept[i] = p.queue[k]
		}
		p.queue, p.order = kept, make([]int, len(kept))
		for i := range p.order {
			p.order[i] = i
		}
	}
	if awaiting {
		// At its end, waiting for more: nothing plays on.
		p.playing = false
		p.sync()
	}
}

func (p *Player) endRadio() {
	p.radioGen++
	p.radio, p.feed, p.radioSongs, p.fedAfter, p.feeding, p.awaiting = "", nil, nil, "", false, false
}

// endRadioUnless ends the radio, unless track is one of its songs: Spotify
// playing another, from here or another device, played something else.
func (p *Player) endRadioUnless(track spotify.Track) {
	if !p.radioSongs[track.ID] {
		p.endRadio()
	}
}

// Radio returns the name of the radio playing, or "".
func (p *Player) Radio() string { return p.radio }

// refill asks the radio for more once the queue it gave nears its end: its
// last song still to come, once for each last song, or the queue at its
// end, waiting. Spotify Connect shows, until it has the radio's queue, the
// queue before, the song playing alone, or the radio's before more were
// added, none of them near the radio's end. Played through Connect, the
// songs to come go to Spotify with the new ones after.
func (p *Player) refill() {
	if p.feed == nil || p.feeding || len(p.order) == 0 || p.at < len(p.order)-2 {
		return
	}
	last := p.queue[len(p.queue)-1]
	if !p.awaiting && (!p.radioSongs[last.ID] || p.track != nil && p.track.ID == last.ID || p.fedAfter == last.ID) {
		return
	}
	p.feeding, p.fedAfter = true, last.ID
	gen := p.radioGen
	p.feed(func(more []spotify.Track) {
		if gen != p.radioGen {
			return
		}
		p.feeding = false
		more = newTracks(p.queue, more)
		for _, t := range more {
			p.radioSongs[t.ID] = true
		}
		if len(more) > 0 && p.control("upnext", append(p.upcoming(), more...)) {
			return
		}
		p.appendTracks(more)
		switch {
		case !p.awaiting:
		case p.at+1 < len(p.order):
			p.awaiting = false
			p.advancing = p.autoFeed
			defer func() { p.advancing = false }()
			p.load(p.at + 1)
		default:
			// The radio has nothing more: it stops at its end.
			p.awaiting, p.playing = false, false
			p.err = "电台暂时没有更多歌曲"
			p.sync()
		}
	})
}

// awaitFeed waits at the end of a radio's queue for what its feed gives.
func (p *Player) awaitFeed() {
	p.awaiting = true
	p.autoFeed = p.advancing
	p.refill()
}

// appendTracks adds tracks to the end of the queue, but those in it.
func (p *Player) appendTracks(tracks []spotify.Track) {
	for _, t := range newTracks(p.queue, tracks) {
		p.order = append(p.order, len(p.queue))
		p.queue = append(p.queue, t)
	}
}

// newTracks is tracks without those in queue, each once.
func newTracks(queue, tracks []spotify.Track) []spotify.Track {
	in := make(map[string]bool, len(queue)+len(tracks))
	for _, t := range queue {
		in[t.ID] = true
	}
	var out []spotify.Track
	for _, t := range tracks {
		if !in[t.ID] {
			in[t.ID] = true
			out = append(out, t)
		}
	}
	return out
}

// upcoming is what plays after the track playing, in order.
func (p *Player) upcoming() []spotify.Track {
	var out []spotify.Track
	for _, k := range p.order[p.at+1:] {
		out = append(out, p.queue[k])
	}
	return out
}

// PlayNext puts tr after the track playing, to play next: moved there if
// queued already. With nothing queued, it plays tr. Played through Spotify
// Connect, Spotify is asked to queue it: what it holds is what plays next,
// and put here only, tr was gone at its next word.
func (p *Player) PlayNext(tr spotify.Track) {
	p.QueueTrack(tr, true, "")
}

// AddToQueue puts tr at the end of the queue, and reports whether it did:
// not if queued already. With nothing queued, it plays tr.
func (p *Player) AddToQueue(tr spotify.Track) bool {
	return p.QueueTrack(tr, false, "")
}

// QueueTrack puts tr next or last. Mixing in a private selection binds
// the resulting queue to its account only when the queue actually changes.
func (p *Player) QueueTrack(tr spotify.Track, next bool, account string) bool {
	if p.at < 0 || len(p.order) == 0 {
		p.playContext("", []spotify.Track{tr}, 0, account)
		return true
	}
	// A repeat can be next even when its first occurrence is behind us.
	if next && p.at+1 < len(p.order) && p.queue[p.order[p.at+1]].ID == tr.ID {
		return false
	}
	if (!next || p.track == nil || p.track.ID != tr.ID) && p.control("queue", QueueRequest{Tracks: []spotify.Track{tr}, Account: account}) {
		return true
	}
	i := slices.IndexFunc(p.queue, func(t spotify.Track) bool { return t.ID == tr.ID })
	if i >= 0 {
		k := slices.Index(p.order, i)
		if !next || k == p.at {
			return false
		}
		p.order = slices.Delete(p.order, k, k+1)
		if k < p.at {
			p.at--
		}
	} else {
		tr.Queued = true
		i = len(p.queue)
		p.queue = append(p.queue, tr)
	}
	if next {
		p.order = slices.Insert(p.order, p.at+1, i)
	} else {
		p.order = append(p.order, i)
	}
	if account != "" {
		p.queueAccount = account
	}
	p.sync()
	return true
}

// MovedOrder is order, the play order, with the songs at the places from
// moved to before the place to, the length of the order for its end; nil if
// that changes nothing. The song playing, at, and those played stay where
// they are: only what is to come moves, and none of it before the song next.
func MovedOrder(order []int, at int, from []int, to int) []int {
	to = max(to, at+1)
	var moved, kept []int
	keptBefore := 0
	for k, v := range order {
		if k > at && slices.Contains(from, k) {
			moved = append(moved, v)
			continue
		}
		kept = append(kept, v)
		if k < to {
			keptBefore++
		}
	}
	if len(moved) == 0 {
		return nil
	}
	moved = slices.Concat(kept[:keptBefore], moved, kept[keptBefore:])
	if slices.Equal(moved, order) {
		return nil
	}
	return moved
}

// QueueMove is a move of songs in the queue, which Spotify is asked to make
// when it holds the queue (MoveInQueue): the places in the play order to
// move, and the place they go before.
type QueueMove struct {
	From []int
	To   int
}

// MoveInQueue moves the songs at the places from of the play order, as
// PlayOrder lists them, to before the place to (MovedOrder), and reports
// whether it moved any here. Played through Spotify Connect, Spotify holds
// the queue and is asked to move them: they move as it says so, and this
// reports none.
func (p *Player) MoveInQueue(from []int, to int) bool {
	order := MovedOrder(p.order, p.at, from, to)
	if order == nil || p.control("reorder", QueueMove{from, to}) {
		return false
	}
	p.order = order
	p.sync()
	return true
}

// shuffleOrder shuffles the order, with first first.
func (p *Player) shuffleOrder(first int) {
	rand.Shuffle(len(p.order), func(i, j int) { p.order[i], p.order[j] = p.order[j], p.order[i] })
	for i, v := range p.order {
		if v == first {
			p.order[0], p.order[i] = p.order[i], p.order[0]
		}
	}
}

func (p *Player) ToggleShuffle() {
	if p.control("shuffle", !p.shuffle) {
		return
	}
	p.shuffle = !p.shuffle
	if len(p.order) == 0 {
		return
	}
	cur := p.order[max(p.at, 0)]
	if p.shuffle {
		p.shuffleOrder(cur)
		p.at = 0
	} else {
		for i := range p.order {
			p.order[i] = i
		}
		p.at = cur
	}
}

func (p *Player) CycleRepeat() {
	mode := (p.repeat + 1) % 3
	if p.control("repeat", mode) {
		return
	}
	before := p.repeat
	p.repeat = mode
	if p.RepeatCycled != nil {
		p.RepeatCycled(before, mode)
	}
}

// Current returns the track playing or loading, or nil.
func (p *Player) Current() *spotify.Track { return p.track }

// Queue returns the tracks queued, in the order they were given.
func (p *Player) Queue() []spotify.Track { return p.queue }

// Playing reports what the listener wants: false while paused.
func (p *Player) Playing() bool { return p.playing }

// Loading reports whether the current track is still loading.
func (p *Player) Loading() bool { return p.loading || p.awaiting }

// Ready reports whether the current track has loaded, to play.
func (p *Player) Ready() bool { return p.out != nil }

type soundChange struct {
	at             time.Time
	running, faded bool
}

// soundOutput is an Output that knows when it is heard: asked to play, it
// may still be loading, or have run out of what is loaded.
type soundOutput interface {
	Output
	// onSound has fn called, off the player's thread, once there are changes
	// to take.
	onSound(fn func())
	takeSound() []soundChange
	sounding() bool
	// faded notes that the song has faded out under the next.
	faded()
}

// FlushSound delivers buffered page events before the player changes
// tracks, samples the current state or closes the last listen on quit.
func (p *Player) FlushSound() {
	if out, ok := p.out.(soundOutput); ok {
		p.flushSound(out)
	}
	if p.leaving != nil {
		p.flushSound(p.leaving)
	}
}

func (p *Player) flushSound(out soundOutput) {
	for _, c := range out.takeSound() {
		switch {
		case p.leaving == out:
			p.FadeChanged(c.at, c.running, c.faded)
			if c.faded {
				p.leaving = nil
			}
		case p.out == out && p.SoundChanged != nil:
			p.SoundChanged(c.at, c.running && p.playing && !p.seeking)
		}
	}
}

// Sounding reports whether the song is heard here. Playing alone is a
// request, even while there is no audio yet.
func (p *Player) Sounding() bool {
	if !p.playing || p.out == nil || p.seeking || p.IsRemote() {
		return false
	}
	if o, ok := p.out.(soundOutput); ok {
		return o.sounding()
	}
	return p.out.Playing()
}

// Err returns why the current track did not play, or "".
func (p *Player) Err() string { return l10n.T(p.err) }

func (p *Player) Shuffle() bool      { return p.shuffle }
func (p *Player) Repeat() RepeatMode { return p.repeat }

// Volume returns the player's current local volume, in [0, 1].
func (p *Player) Volume() float64 { return p.volume }

// Lyrics returns the current track's lyrics, and whether they have loaded.
func (p *Player) Lyrics() ([]lyrics.Line, bool) { return p.lyrics, p.lyricsLoaded }

// PlayOrder returns the queue's indices in play order, and where the
// current track is among them, -1 for none.
func (p *Player) PlayOrder() ([]int, int) { return p.order, p.at }

func (p *Player) Next() {
	if p.control("skip_next", nil) {
		return
	}
	if len(p.order) == 0 {
		return
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.feed != nil {
			p.stop()
			p.finishPlay()
			p.awaitFeed()
			return
		}
		at = 0
	}
	p.loadSkippingKind(at, 0, true, 0, true, true)
}

func (p *Player) Prev() {
	if p.control("skip_prev", nil) {
		return
	}
	if len(p.order) == 0 {
		return
	}
	// As every player does: the start of this track, then the one before.
	if p.Position() > 3*time.Second {
		p.Seek(0)
		return
	}
	p.PrevTrack()
}

// PrevTrack plays the track before this one, however far this one has
// played, as flicking the cover back does.
func (p *Player) PrevTrack() {
	if p.control("skip_prev", nil) {
		return
	}
	if len(p.order) == 0 {
		return
	}
	at := p.at - 1
	if at < 0 {
		at = len(p.order) - 1
	}
	p.load(at)
}

// Jump plays the queue's track i.
func (p *Player) Jump(i int) {
	if i >= 0 && i < len(p.queue) && (p.control("jump", i) || p.control("play", QueueRequest{Tracks: p.queue, Start: i, Account: p.queueAccount})) {
		return
	}
	for k, v := range p.order {
		if v == i {
			p.load(k)
			return
		}
	}
}

// SetPlaying preserves a media key's explicit play or pause: Connect can
// still be waiting for a previous command when the opposite one arrives.
func (p *Player) SetPlaying(playing bool) {
	if p.IsRemote() && p.control("set_playing", playing) {
		return
	}
	if p.playing != playing {
		p.TogglePlay()
	}
}

// TogglePlay pauses, fading out, or plays, fading in.
func (p *Player) TogglePlay() {
	if p.control("toggle", nil) {
		return
	}
	if p.out == nil {
		switch {
		case p.loading || p.waiting:
			// It plays once loaded, or not.
			p.playing = !p.playing
			p.sync()
		case len(p.order) > 0:
			p.loadSkipping(max(p.at, 0), 0, true, p.pending, false)
		}
		return
	}
	out := p.out
	if p.playing {
		p.FlushSound()
		p.playing = false
		p.fade.fade(0, fadeOut, func() {
			p.post(func() {
				if p.out == out && !p.playing {
					out.Pause()
					p.sync()
				}
			})
		})
		p.sync()
		return
	}
	p.playing = true
	if !p.seeking && !out.Playing() {
		// A song in its last second starts again, but not with songs
		// overlapping: it goes on to its end, and the page starts one that
		// ended again as it plays.
		if p.crossfade == 0 && out.Position() >= out.Duration()-time.Second {
			out.Seek(0)
		}
		out.Play()
	}
	p.fade.fade(1, fadeIn, nil)
	p.sync()
}

// seekGap is how long a seek waits for what plays to fade out, which the
// audio player does over 5 ms, as it pauses: within the next buffer or
// two it sends the system.
const seekGap = 30 * time.Millisecond

// Seek moves to t. Playing, it pauses and plays again around the jump,
// which the audio player fades over a few milliseconds, rather than
// cutting from one sound to the other with a click.
func (p *Player) Seek(t time.Duration) {
	if p.control("seek", t) {
		return
	}
	if p.out == nil {
		p.pending = t
		return
	}
	out := p.out
	// Paused, it jumps at once; but a seek on its way paused it only for
	// the jump, and this one takes its place, playing on from there.
	if !out.Playing() && !p.seeking {
		out.Seek(t)
		p.sync()
		return
	}
	p.FlushSound()
	p.seekGen++
	gen := p.seekGen
	p.seeking, p.seekTo = true, t
	out.Pause()
	time.AfterFunc(seekGap, func() {
		p.post(func() {
			if gen != p.seekGen || p.out != out {
				return
			}
			p.seeking = false
			out.Seek(t)
			if p.playing || !p.fade.silent() {
				out.Play()
			}
			p.sync()
		})
	})
	p.sync()
}

func (p *Player) SetVolume(v float64) {
	if p.control("volume", v) {
		return
	}
	p.volume = v
	p.applyGain()
}

// SetCrossfade sets how many seconds a song overlaps the next, 0 for none.
func (p *Player) SetCrossfade(secs float64) {
	p.crossfade = min(max(secs, 0), 12)
	if b := p.audioBackend(); b != nil {
		b.SetCrossfade(p.crossfade)
	}
}

// nearEnd starts the song after over the one that nears its end, if it is
// one that overlaps: a song after a song, each from another album, with the
// next already found. Otherwise the one ends as it would.
func (p *Player) nearEnd() {
	if p.StopAfterTrack || p.crossfade <= 0 || !p.playing || p.loading || p.showsVideo || p.repeat == RepeatOne || p.track == nil || p.track.Episode || p.feed != nil {
		return
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.repeat != RepeatAll {
			return
		}
		at = 0
	}
	next := p.queue[p.order[at]]
	// Songs one after the other on an album are made to follow each other.
	if next.Episode || next.ID == p.track.ID || (next.Album.ID != "" && next.Album.ID == p.track.Album.ID) {
		return
	}
	if p.aheadMedia(next.ID) == nil {
		return
	}
	p.crossing = time.Duration(p.crossfade * float64(time.Second))
	p.throttles, p.flaky, p.outages = 0, 0, 0
	// With Spotify Connect, the song goes on as it does at the end of one: its
	// state moves on, which loads the next.
	p.advancing = true
	defer func() { p.advancing = false }()
	if p.control("advance", next.URI()) {
		p.crossing = 0
		return
	}
	p.load(at)
}

// equalized is an Output that can equalize, as the web player's.
type equalized interface{ SetEqualizer([]float64) }

// EQBands are the frequencies of the equalizer, in Hz.
var EQBands = [6]int{60, 150, 400, 1000, 2400, 15000}

// SetEqualizer sets the gain of each band in dB, or turns the equalizer off.
func (p *Player) SetEqualizer(on bool, gains [6]float64) {
	p.eq = nil
	if on {
		p.eq = gains[:]
	}
	if out, ok := p.out.(equalized); ok {
		out.SetEqualizer(p.eq)
	}
	p.switchAudioBackendIfNeeded()
}

// normalizing is an Output that brings its song to a loudness, and hears
// it measured as it plays, as the web player's.
type normalizing interface {
	SetNormalize(target, lufs float64, known bool)
	OnLoudness(func(lufs float64))
}

// SetNormalize brings every song to target LUFS, as loud as each other;
// 0 plays them as they are.
func (p *Player) SetNormalize(target float64) {
	p.norm = target
	p.normalize()
	p.switchAudioBackendIfNeeded()
}

// normalize tells the song playing the loudness to bring it to, and its
// own. Not a music video's, which is mixed apart from the song.
func (p *Player) normalize() {
	out, ok := p.out.(normalizing)
	if !ok || p.track == nil || p.showsVideo {
		return
	}
	lufs, known := 0.0, false
	if p.Loudness != nil {
		lufs, known = p.Loudness(p.track.ID)
	}
	out.SetNormalize(p.norm, lufs, known)
}

// rated is an Output that plays faster or slower, as the web player's.
type rated interface{ SetRate(float64) }

// SetRate has episodes play at r times their pace, their pitch kept.
func (p *Player) SetRate(r float64) {
	p.rate = r
	if out, ok := p.out.(rated); ok {
		out.SetRate(p.Rate())
	}
	if p.track != nil {
		p.announce(p.track, p.cover)
		// Changed tells Spotify Connect at once, whose other devices move
		// this one's progress at the speed it last reported.
		p.sync()
	}
}

// Rate is how fast what plays plays: an episode at the rate set, a song at
// its own pace, 1.
func (p *Player) Rate() float64 {
	if p.track != nil && p.track.Episode && p.rate > 0 {
		return p.rate
	}
	return 1
}

// applyGain sets the volume of what plays: the listener's, which the ear
// hears in powers.
func (p *Player) applyGain() {
	p.fade.setGain(p.volume * p.volume)
}

func (p *Player) Position() time.Duration {
	switch {
	case p.out == nil:
		return p.pending
	case p.seeking:
		return p.seekTo
	}
	return p.out.Position()
}

// SongPosition is where the song is: the position, or as its music video
// plays, the moment of the song the video is at, which its lyrics follow.
func (p *Player) SongPosition() time.Duration {
	pos := p.Position()
	if p.showsVideo {
		pos = max(pos-p.VideoLead(), 0)
		if p.track != nil && p.track.Length() > 0 {
			pos = min(pos, p.track.Length())
		}
	}
	return pos
}

// VideoLead is how far the music video playing runs ahead of the song:
// what is sung at the song's t is at the video's t+VideoLead. It is the
// listener's, where they set it (Leads), else a guess (leadGuess).
func (p *Player) VideoLead() time.Duration {
	if !p.showsVideo {
		return 0
	}
	if p.track != nil && p.Leads != nil {
		if d, ok := p.Leads(p.track.ID); ok {
			return d
		}
	}
	return p.lead
}

// maxLeadGuess is the most a music video runs longer than its song by to
// be taken for a few seconds before it and after: longer ones may as well
// have scenes of their own.
const maxLeadGuess = 10 * time.Second

// leadGuess is how far v, the music video of tr, likely runs ahead of it:
// Spotify tells nothing of it, nor do the lyrics, which follow the song.
// What a video a few seconds longer than its song has more may come before
// the song or after it: taken for half before, the lyrics are at most half
// of it off, wherever it is. Else the two are taken to start together.
func leadGuess(tr *spotify.Track, v *spotify.Video) time.Duration {
	// A video podcast's episode is its video: the two keep the same time.
	if tr == nil || v == nil || tr.Episode || tr.Length() <= 0 {
		return 0
	}
	extra := v.Duration - tr.Length()
	if extra <= 0 || extra > maxLeadGuess {
		return 0
	}
	return extra / 2
}

func (p *Player) Duration() time.Duration {
	if p.track == nil {
		return 0
	}
	if p.showsVideo && p.out != nil {
		// The video's own: it can run longer than the song, or shorter.
		return p.out.Duration()
	}
	return p.track.Length()
}

// Levels returns the spectrum of what plays now. The page decrypts and
// plays the audio out of reach, so it is a stand-in, as Spotify's own apps
// animate theirs: waves across the bands, neighbors rising together,
// moving with the position, and still while paused.
func (p *Player) Levels() ([Bands]float32, bool) {
	var lv [Bands]float32
	if p.out == nil || !p.playing {
		return lv, false
	}
	t := p.Position().Seconds()
	for i := range lv {
		f := float64(i) / (Bands - 1) // from the lowest band to the highest
		v := 0.55 - 0.25*f
		v += 0.28 * math.Sin(2*math.Pi*(1.7*t+1.3*f))
		v += 0.16 * math.Sin(2*math.Pi*(2.9*t-0.7*f)+1)
		v += 0.08 * math.Sin(2*math.Pi*(5.3*t+3.1*f)+2)
		lv[i] = float32(min(1, max(0.05, v)))
	}
	return lv, true
}

// videoSpare is how long the music videos' page stays once it shows none:
// long enough for the video of the song after the next, not for the rest of
// the time Vinyl runs, as it did, a browser of its own kept for one video.
const videoSpare = time.Minute

// updateVideo lets go of the music videos' page once it is not used for a
// while: showing none, or one paused for as long as a song's page is kept.
func (p *Player) updateVideo() {
	wait := time.Duration(0)
	switch {
	case p.Video == nil || p.loading:
	case !p.showsVideo:
		wait = videoSpare
	case !p.playing:
		wait = 5 * time.Minute
	}
	if wait == p.videoWait {
		return
	}
	p.videoWait = wait
	p.videoGen++
	if wait == 0 {
		return
	}
	gen := p.videoGen
	afterFunc(wait, func() {
		p.post(func() { p.releaseVideo(gen) })
	})
}

// releaseVideo closes the music videos' page, unless it has been used since
// the wait gen began. A video paused in it goes on from there once played.
func (p *Player) releaseVideo(gen int) {
	if gen != p.videoGen || p.Video == nil {
		return
	}
	if p.showsVideo {
		p.pending = p.SongPosition()
		p.stop()
		p.idleNative = true
	}
	p.closeVideo()
	log.Print("player: released the music videos' page")
	p.sync()
}

func (p *Player) closeVideo() {
	if p.Video != nil {
		p.Video.Close()
		p.Video = nil
	}
}

func (p *Player) updateIdle() {
	p.updateVideo()
	if p.isNativeAudio() && p.audioBackend() != nil {
		// A native audio backend holds no WebView and its key session stays
		// warm: keep it across a long pause rather than tearing it down.
		if p.idle != nil {
			p.idle.Stop()
			p.idle = nil
		}
		p.idleGen++
		return
	}
	if p.Web == nil || p.playing || p.loading {
		if p.idle != nil {
			p.idle.Stop()
			p.idle = nil
		}
		p.idleGen++
		return
	}
	if p.idle != nil {
		return
	}
	p.idleGen++
	gen := p.idleGen
	p.idle = time.AfterFunc(5*time.Minute, func() {
		p.post(func() { p.releaseIdle(gen) })
	})
}

func (p *Player) releaseIdle(gen int) {
	if p.isNativeAudio() {
		return
	}
	if gen != p.idleGen || p.playing || p.loading || p.Web == nil {
		return
	}
	// The page left behind on transfer is idle. CloseWeb would stop
	// the phone's mirror too, making the next play look local.
	if p.IsRemote() {
		p.Web.Close()
		p.Web = nil
		p.updateIdle()
		log.Print("player: released idle page, keeping remote playback")
		return
	}
	p.pending = p.SongPosition()
	p.CloseWeb()
	p.idleNative = true
	p.sync()
}

// Release lets go of the page that plays, paused where it is, as an app
// whose page goes away with what keeps it (Android's playback service): the
// next play loads a page anew and picks up from there.
func (p *Player) Release() {
	if p.audioBackend() == nil {
		return
	}
	p.playing = false
	p.pending = p.SongPosition()
	p.CloseWeb()
	p.sync()
}

// Clear stops what plays and empties the queue, as the listener signs out:
// the next one starts with nothing of theirs.
func (p *Player) Clear() {
	p.endRadio()
	p.mirroredQueue = false
	p.queueAccount = ""
	p.CloseWeb()
	p.gen++
	p.lyricsGen++
	p.queue, p.order, p.at, p.track, p.media = nil, nil, -1, nil, nil
	p.lyrics, p.lyricsLoaded, p.cover, p.err = nil, false, nil, ""
	p.playing, p.waiting, p.pending = false, false, 0
	p.sync()
}

func (p *Player) CloseWeb() {
	p.idleNative = false
	if p.idle != nil {
		p.idle.Stop()
		p.idle = nil
	}
	p.idleGen++
	p.cancelLoad()
	p.loading = false // or play would wait on the load just dropped
	p.stop()
	p.closeAudioBackend()
	p.closeVideo()
}

func (p *Player) stop() {
	p.FlushSound()
	lead := p.crossing
	p.crossing, p.overlap = 0, 0
	if out := p.out; out != nil {
		if f, ok := out.(interface{ FadeAway() }); ok && lead > 0 {
			// As the song after starts, this one fades out over it.
			f.FadeAway()
			closeOut := out.Close
			if old, ok := out.(soundOutput); ok && p.Fading != nil && p.FadeChanged != nil {
				if p.leaving != nil {
					p.FadeChanged(time.Now(), false, true)
				}
				p.leaving = old
				p.Fading()
				closeOut = func() {
					// Also end a fade never reported back.
					old.faded()
					old.Close()
				}
			}
			time.AfterFunc(lead+time.Second, closeOut)
			p.overlap = lead.Seconds()
		} else {
			// Paused first, it fades out over a few milliseconds, rather than
			// stopping with a click.
			out.Pause()
			time.AfterFunc(100*time.Millisecond, out.Close)
		}
	}
	hadOutput := p.out != nil
	p.out = nil
	if hadOutput && p.SoundChanged != nil {
		p.SoundChanged(time.Now(), false)
	}
	p.showsVideo = false
	p.seeking = false
	p.fade.attach(nil, 1)
}

// load plays the track at order[at], skipping those that cannot play.
func (p *Player) load(at int) {
	p.loadSkipping(at, 0, true, 0, true)
}

func (p *Player) cued(t spotify.Track) {
	if p.Cued != nil {
		p.Cued(t, p.advancing)
	}
}

func (p *Player) finishPlay() {
	if p.Finished != nil {
		p.Finished()
	}
}

// skipSettleDelay is how long a burst of rapid Next presses settles before
// resolving the last track, so intermediate ones never fetch media or a
// licence.
const skipSettleDelay = 150 * time.Millisecond

// skipBurstWindow is how soon after a Next another Next counts as part of a
// burst.
const skipBurstWindow = 400 * time.Millisecond

// cancelLoad abandons the in-flight media lookup, if any, and disarms any
// coalesced skip not yet resolved.
func (p *Player) cancelLoad() {
	if p.loadCancel != nil {
		p.loadCancel()
		p.loadCancel = nil
	}
	p.coalesceGen++
	p.aheadGen.Add(1)
}

// loadSkipping loads the track at order[at], to play or not, from from,
// skipping those that cannot play: skipped of them so far. fresh says it is
// a new play, not one going on, as after a retry.
func (p *Player) loadSkipping(at, skipped int, play bool, from time.Duration, fresh bool) {
	p.loadSkippingKind(at, skipped, play, from, false, fresh)
}

// loadSkippingKind cues the track at once so the queue and title follow the
// click, and resolves and opens it: straight away, or after skipSettleDelay
// when userSkip is part of a rapid burst of Next presses. A skip within the
// burst window only settles once its timer still holds the newest token, so
// one ResolveMedia and one licence belong to the track that finally plays.
func (p *Player) loadSkippingKind(at, skipped int, play bool, from time.Duration, userSkip, fresh bool) {
	wasLoading := p.loading
	gen, t := p.cue(at, play, from)
	if fresh {
		p.cued(t)
	}
	p.skipped = skipped
	spotify.CancelDowngradeProbe(t.URI())
	// Asked now, the licence would be turned away and the wait begin anew.
	// An episode's file is its podcast's, no licence of Spotify's.
	if p.cooling && !t.Episode {
		p.cool(from)
		return
	}
	p.loading = true
	p.updateIdle()
	coalesce := userSkip && (wasLoading || time.Since(p.lastSkipAt) < skipBurstWindow)
	if userSkip {
		p.lastSkipAt = time.Now()
	}
	if coalesce {
		p.coalesceGen++
		token := p.coalesceGen
		afterFunc(skipSettleDelay, func() {
			p.post(func() {
				if token != p.coalesceGen || gen != p.gen {
					return
				}
				p.loadSkippingNow(gen, at, skipped, t)
			})
		})
		return
	}
	p.loadSkippingNow(gen, at, skipped, t)
}

// resolveContext, when set (at integration to spotify.ResolveMediaContext),
// resolves a track's media honouring ctx's cancellation. While nil,
// resolveTrack runs resolve on a goroutine and drops its answer if ctx is
// cancelled, keeping tests that swap resolve working.
var resolveContext func(context.Context, string) (*spotify.Media, error)

// resolveTrack resolves uri, abandoning a resolve still running if ctx is
// cancelled so a skipped track never holds up the one after it.
func (p *Player) resolveTrack(ctx context.Context, uri string) (*spotify.Media, error) {
	return skipResolveTrack(ctx, uri, resolve, resolveContext)
}

// skipResolveTrack runs resolveMedia (or ctxResolve when non-nil), returning
// ctx's error as soon as ctx is done even if resolveMedia ignores ctx.
func skipResolveTrack(ctx context.Context, uri string, resolveMedia func(string) (*spotify.Media, error), ctxResolve func(context.Context, string) (*spotify.Media, error)) (*spotify.Media, error) {
	if ctxResolve != nil {
		return ctxResolve(ctx, uri)
	}
	type skipResult struct {
		m   *spotify.Media
		err error
	}
	ch := make(chan skipResult, 1)
	go func() {
		m, err := resolveMedia(uri)
		ch <- skipResult{m, err}
	}()
	select {
	case r := <-ch:
		return r.m, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// loadSkippingNow resolves the cued track t of load gen and opens it on the
// main thread when it arrives and is still current.
func (p *Player) loadSkippingNow(gen, at, skipped int, t spotify.Track) {
	// One-shot: starting a resolve disarms this and any other scheduled skip.
	p.coalesceGen++
	ctx, cancel := context.WithCancel(context.Background())
	p.loadCancel = cancel
	ahead := p.takeAhead(t.ID)
	resolveMedia, ctxResolve := resolve, resolveContext
	if ctxResolve == nil && reflect.ValueOf(resolveMedia).Pointer() == reflect.ValueOf(spotify.ResolveMedia).Pointer() {
		// Default resolver: cancel its HTTP requests on supersede, not just
		// abandon the answer. Tests swapping resolve keep their fake.
		ctxResolve = spotify.ResolveMediaContext
	}
	video, findVideo := p.wantsVideo(), resolveVideo
	go func() {
		var m *spotify.Media
		var err error
		if ahead != nil {
			m = ahead
		} else {
			m, err = skipResolveTrack(ctx, t.URI(), resolveMedia, ctxResolve)
		}
		var v *spotify.Video
		if err == nil && ctx.Err() == nil && video && m.Video != "" {
			v = videoOf(m, findVideo)
		}
		if ctx.Err() != nil {
			// Superseded or stopped meanwhile: its result is nobody's to play.
			return
		}
		p.post(func() {
			if gen != p.gen || ctx.Err() != nil {
				return
			}
			p.loading = false
			if err == nil {
				err = p.ensureAudioBackend()
			}
			if err != nil {
				log.Printf("player: %s: %v", t.URI(), err)
				var thr *spotify.Throttled
				if errors.As(err, &thr) {
					p.throttled(thr.Wait)
					return
				}
				if serverFault(err) {
					p.outage()
					return
				}
				if !errors.Is(err, spotify.ErrNoAudioHere) {
					p.unlessOffline(netFault(err), func() {
						p.err = "这首歌暂时无法播放"
						p.skip(at, skipped)
					})
					return
				}
				p.err = "这一集在这台设备上放不了"
				// Its podcast's other episodes are kept as it is, and
				// would not play either: they are not asked for one
				// after another, as the songs after one that fails are.
				if n := len(p.order); n > 1 {
					if after := p.queue[p.order[(at+1)%n]]; after.Episode && after.Album.ID == t.Album.ID {
						p.playing = false
						p.sync()
						return
					}
				}
				p.skip(at, skipped)
				return
			}
			p.offline = 0
			p.media = m
			if !p.wantsVideo() {
				v = nil
			} else if video && m.Video != "" && v == nil {
				p.video, p.err = false, videoUnavailable
			}
			p.open(gen, m, v)
			if !video && p.wantsVideo() && p.HasVideo() {
				p.reopen()
			}
			p.mediaAhead()
		})
	}()
}

// open plays the current track, of load gen, from p.pending: its music
// video v, if there is one to play and somewhere to play it, or else its
// audio m.
func (p *Player) open(gen int, m *spotify.Media, v *spotify.Video) {
	p.idleNative = false
	if v != nil && p.Video == nil && p.NewVideo != nil {
		var err error
		if p.Video, err = p.NewVideo(); err != nil {
			log.Printf("player: video: %v", err)
			p.video, p.err = false, videoUnavailable
		}
	}
	p.lead = 0
	if v != nil && p.Video != nil {
		p.out, p.showsVideo = p.Video.OpenVideo(v), true
		p.lead = leadGuess(p.track, v)
		if p.pending > 0 {
			p.pending = max(p.pending+p.VideoLead(), 0)
		}
	} else {
		if err := p.ensureAudioBackend(); err != nil {
			log.Printf("player: %v", err)
		}
		b := p.audioBackend()
		if b == nil {
			p.err, p.playing = "这首歌暂时无法播放", false
			p.sync()
			return
		}
		if p.crossfade > 0 {
			b.SetCrossfade(p.crossfade)
		}
		b.SetLead(p.overlap)
		p.overlap = 0
		if m.URI == "" && p.track != nil {
			copied := *m
			copied.URI = p.track.URI()
			m = &copied
		}
		p.out = b.Open(m)
	}
	// From its middle, as a session picked up again, it fades in.
	level := 1.0
	if p.pending > 0 {
		level = 0
	}
	p.fade.attach(p.out, level)
	p.applyGain()
	if out, ok := p.out.(equalized); ok && p.eq != nil {
		out.SetEqualizer(p.eq)
	}
	if out, ok := p.out.(rated); ok && p.Rate() != 1 {
		out.SetRate(p.Rate())
	}
	if out, ok := p.out.(normalizing); ok && !p.showsVideo {
		id := p.track.ID
		out.OnLoudness(func(lufs float64) {
			p.post(func() {
				if p.HeardLoudness != nil {
					p.HeardLoudness(id, lufs)
				}
			})
		})
		if p.norm != 0 {
			p.normalize()
		}
	}
	currentOutput := p.out
	if out, ok := p.out.(soundOutput); ok && p.SoundChanged != nil {
		out.onSound(func() {
			p.post(func() {
				if gen == p.gen && p.out == currentOutput || p.leaving == out {
					p.flushSound(out)
				}
			})
		})
	}
	if out, ok := p.out.(interface{ OnNear(func()) func() }); ok {
		out.OnNear(func() {
			p.post(func() {
				if gen == p.gen && p.out == currentOutput {
					p.nearEnd()
				}
			})
		})
	}
	p.out.OnEnd(func() {
		p.post(func() {
			if gen == p.gen && p.out == currentOutput {
				p.ended()
			}
		})
	})
	if out, ok := p.out.(systemOutput); ok {
		out.OnSystem(func(cmd string, at time.Duration) {
			p.post(func() {
				if gen == p.gen && p.out == currentOutput {
					p.system(cmd, at)
				}
			})
		})
	}
	if p.pending > 0 {
		// Not past the end, as a video shorter than the song would be.
		p.out.Seek(min(p.pending, max(p.out.Duration()-time.Second, 0)))
		p.pending = 0
	}
	if p.playing {
		p.out.Play()
		p.fade.fade(1, fadeIn, nil)
	}
	p.sync()
}

// videoOf resolves m's music video with find, nil if it can't be: the song
// plays. find is resolveVideo, read before the goroutine videoOf runs on,
// as tests put theirs back.
func videoOf(m *spotify.Media, find func(string) (*spotify.Video, error)) *spotify.Video {
	v, err := find(m.Video)
	if err != nil {
		log.Printf("player: video %s: %v", m.Video, err)
	}
	return v
}

// HasVideo reports whether the current track has a music video, as far as
// is known: once its media is resolved.
func (p *Player) HasVideo() bool { return p.media != nil && p.media.Video != "" }

// Bitrate is the bits per second of the file playing, 0 before it is known.
func (p *Player) Bitrate() int {
	if p.media == nil {
		return 0
	}
	return p.media.Bitrate
}

// VideoOn reports whether music videos play, for the tracks that have one.
func (p *Player) VideoOn() bool { return p.video }

// ShowsVideo reports whether the current track's music video plays, in
// Video's page.
func (p *Player) ShowsVideo() bool { return p.showsVideo && p.out != nil }

// VideoNext turns music videos on for the track about to be played, its
// video playing rather than the song first; the one playing plays on as it
// does, rather than load its own video only to stop.
func (p *Player) VideoNext() {
	p.video = true
	p.sync()
}

// SetVideo plays music videos rather than the songs, or the songs again:
// the current track's from where it is, and the tracks after it.
func (p *Player) SetVideo(on bool) {
	if p.video == on {
		return
	}
	p.video = on
	if on && p.err == videoUnavailable {
		p.err = ""
	}
	p.reopen()
}

func (p *Player) wantsVideo() bool { return p.video && !p.videoBackground }

// SetVideoBackground leaves the song playing when the screen goes away.
func (p *Player) SetVideoBackground(background bool) {
	if background == p.videoBackground {
		return
	}
	p.videoBackground = background
	if p.video && !p.IsRemote() {
		p.reopen()
	}
}

// VideoPageFailed discards a dead web view so retrying creates a new one.
func (p *Player) VideoPageFailed() {
	if p.ShowsVideo() {
		p.videoFailed("video page exited")
	}
	p.closeVideo()
}

const videoUnavailable = "MV 暂时无法播放"

// VideoUnavailable distinguishes a return to audio from a playback failure.
func (p *Player) VideoUnavailable() bool { return p.err == videoUnavailable }

// reopen plays the current track again from where it is: its music video
// or its audio, as p.video says. Not playing or loading yet, it loads as
// that says once it plays.
func (p *Player) reopen() {
	p.videoRequest++
	if p.out == nil || p.media == nil || p.showsVideo == (p.wantsVideo() && p.HasVideo()) {
		p.sync()
		return
	}
	m, gen := p.media, p.gen
	if !p.wantsVideo() {
		p.pending = p.SongPosition()
		p.stop()
		p.open(gen, m, nil)
		return
	}
	// Keep playing audio until the manifest arrives. The listener can
	// seek, pause or lock the phone while the request is in flight.
	find, request, out := resolveVideo, p.videoRequest, p.out
	go func() {
		v := videoOf(m, find)
		p.post(func() {
			if gen != p.gen || request != p.videoRequest || p.out != out {
				return
			}
			if v == nil {
				p.video, p.err = false, videoUnavailable
				p.sync()
				return
			}
			p.pending = p.SongPosition()
			p.stop()
			p.open(gen, m, v)
		})
	}()
	p.sync()
}

// videoFailed goes back to the song from a music video that could not
// play, from where the video was.
func (p *Player) videoFailed(msg string) {
	log.Printf("player: video failed, the song plays: %s", msg)
	p.video, p.err = false, videoUnavailable
	p.reopen()
}

// cue makes the track at order[at] the current one, at from, to play or
// not, and loads its cover and lyrics but not its audio, which
// loadSkipping goes on to load. Its generation and track are returned.
func (p *Player) cue(at int, play bool, from time.Duration) (int, spotify.Track) {
	p.cancelLoad()
	p.stop()
	p.idleNative = false
	p.gen++
	gen := p.gen
	p.at = at
	t := p.queue[p.order[at]]
	if p.track == nil || p.track.ID != t.ID {
		p.flaky = 0
	}
	p.track = &t
	p.mirroredQueue = false
	p.loading, p.playing, p.err = false, play, ""
	p.media = nil
	p.awaiting, p.waiting = false, false
	p.lyrics, p.lyricsLoaded = nil, false
	p.pending = from
	p.cover = nil
	p.announce(&t, nil)
	p.refill()

	go func() {
		cover, err := spotify.Fetch(spotify.Sized(t.Album.PicURL, 600))
		if err == nil {
			p.post(func() {
				if gen == p.gen {
					// The track as it is now: Connect may have named its
					// artist since.
					p.cover = cover
					p.announce(p.track, cover)
				}
			})
		}
	}()

	p.lyricsGen++
	if p.ahead.id == t.ID && len(p.ahead.lines) > 0 {
		p.lyrics, p.lyricsLoaded = p.ahead.lines, true
		p.lyricsAhead()
		return gen, t
	}
	p.fetchLyrics(gen, p.lyricsGen, t)
	return gen, t
}

func (p *Player) fetchLyrics(gen, lgen int, t spotify.Track) {
	go func() {
		lines := lyricsOf(t)
		p.post(func() {
			if gen == p.gen && lgen == p.lyricsGen {
				p.lyrics = lines
				p.lyricsLoaded = true
				p.lyricsAhead()
			}
		})
	}()
}

// ReloadLyrics fetches this track's lyrics again, and drops the next one's,
// when the interface language changes whether they are written in
// Traditional Chinese; other switches leave them as they are.
func (p *Player) ReloadLyrics() {
	tw := traditional()
	if tw == p.lyricsTW {
		return
	}
	p.lyricsTW = tw
	p.lyricsGen++
	p.ahead.id, p.ahead.lines = "", nil
	if p.track == nil || p.track.ID == "" {
		return
	}
	p.lyrics, p.lyricsLoaded = nil, false
	p.fetchLyrics(p.gen, p.lyricsGen, *p.track)
}

// lyricsAhead fetches the lyrics of the track after this one, once this
// one's are in, so they show as it begins.
func (p *Player) lyricsAhead() {
	if !p.lyricsLoaded || p.at+1 >= len(p.order) {
		return
	}
	next := p.queue[p.order[p.at+1]]
	if next.Episode || p.ahead.id == next.ID {
		return
	}
	lgen := p.lyricsGen
	p.ahead.id, p.ahead.lines = next.ID, nil
	go func() {
		lines := lyricsOf(next)
		p.post(func() {
			if lgen == p.lyricsGen && p.ahead.id == next.ID {
				p.ahead.lines = lines
			}
		})
	}()
}

// aheadDelay is how long after a track opens the next one is resolved:
// once this one's start has come, so as not to slow it.
var aheadDelay = 3 * time.Second

// aheadFresh is how long media resolved ahead is played from: its CDN URLs
// are signed for a while.
const aheadFresh = 10 * time.Minute

// mediaAhead resolves the track after this one as this one starts, and, on
// a web player that serves its page, has it fetch the start of its file:
// the next track then starts without waiting on the service or the CDN,
// only on its licence. A native audio backend keeps the resolved media for
// takeAhead and leaves fetching and licences to its own player.
func (p *Player) mediaAhead() {
	web := p.Web
	if len(p.order) < 2 || (!p.isNativeAudio() && (web == nil || web.server == nil)) {
		return
	}
	// The one Next goes to: after the last, the first, but for a radio,
	// which goes on with what its feed gives.
	at := p.at + 1
	if at >= len(p.order) {
		if p.feed != nil {
			return
		}
		at = 0
	}
	next := p.queue[p.order[at]]
	epoch := spotify.HighQualityEpoch()
	if p.upNext.id == next.ID && p.upNext.epoch == epoch {
		return
	}
	p.upNext.id, p.upNext.m, p.upNext.epoch = next.ID, nil, epoch
	resolveMedia, gen, aheadGen := resolve, p.gen, p.aheadGen.Load()
	time.AfterFunc(aheadDelay, func() {
		if p.aheadGen.Load() != aheadGen || spotify.HighQualityEpoch() != epoch {
			return
		}
		m, err := resolveMedia(next.URI())
		if err != nil {
			log.Printf("player: ahead %s: %v", next.URI(), err)
			return
		}
		if spotify.HighQualityEpoch() != epoch {
			return
		}
		p.post(func() {
			if gen != p.gen || p.upNext.id != next.ID || spotify.HighQualityEpoch() != epoch {
				return
			}
			p.upNext.m, p.upNext.at = m, time.Now()
			if web != nil && web.server != nil && !p.isNativeAudio() {
				// Off the main thread, which it would hold for as long as a
				// minute of the song takes to come.
				go web.Prefetch(m)
			}
		})
	})
}

// aheadMedia returns the media of track id resolved ahead if it is still
// fresh and matches the current high-quality epoch.
func (p *Player) aheadMedia(id string) *spotify.Media {
	m, at := p.upNext.m, p.upNext.at
	if p.upNext.id != id || m == nil || p.upNext.epoch != spotify.HighQualityEpoch() || time.Since(at) > aheadFresh {
		return nil
	}
	return m
}

// takeAhead returns the media of track id resolved ahead, if it is still
// fresh, and forgets it.
func (p *Player) takeAhead(id string) *spotify.Media {
	m := p.aheadMedia(id)
	if m == nil {
		return nil
	}
	p.upNext.id, p.upNext.m = "", nil
	return m
}

var errNoWeb = errors.New("no web player to play in")

// resolve finds where a track's audio is, and resolveVideo its music
// video; tests swap them.
var (
	resolve      = spotify.ResolveMedia
	resolveVideo = spotify.ResolveVideo
)

// Session is where playback was left, to pick up again.
type Session struct {
	QueueAccount string          `json:"queue_account,omitempty"`
	Queue        []spotify.Track `json:"queue"`
	Order        []int           `json:"order"`
	At           int             `json:"at"`
	Shuffle      bool            `json:"shuffle"`
	Repeat       RepeatMode      `json:"repeat"`
	Position     int64           `json:"position"` // milliseconds
	Radio        string          `json:"radio,omitempty"`
}

// Session returns where playback is, or false with nothing queued.
func (p *Player) Session() (Session, bool) {
	if p.track == nil || p.at < 0 {
		return Session{}, false
	}
	return Session{
		QueueAccount: p.queueAccount,
		Queue:        p.queue,
		Order:        p.order,
		At:           p.at,
		Shuffle:      p.shuffle,
		Repeat:       p.repeat,
		Position:     p.SongPosition().Milliseconds(),
		Radio:        p.radio,
	}, true
}

// Restore picks up a session where it was left, paused. Its track's audio
// loads once it plays: loading asks Spotify for a licence, and starts the
// web view's Widevine module, which takes 60 MB.
func (p *Player) Restore(s Session) {
	n := len(s.Queue)
	if n == 0 || len(s.Order) != n || s.At < 0 || s.At >= n {
		return
	}
	seen := make([]bool, n)
	for _, i := range s.Order {
		if i < 0 || i >= n || seen[i] {
			return
		}
		seen[i] = true
	}
	p.queueAccount, p.queue, p.order = s.QueueAccount, s.Queue, s.Order
	p.shuffle, p.repeat = s.Shuffle, s.Repeat%3
	p.cue(s.At, false, time.Duration(s.Position)*time.Millisecond)
}
