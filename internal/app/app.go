package app

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
	"vinyl/internal/connect"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/player"
	"vinyl/internal/qtweb"
	"vinyl/internal/spotify"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageArtist
	pageRecent
	pageTrack
	pageBrowse
	pageCategory
	pageUser
	pageSection
	pageSettings
	pageListen
	pageStats
)

type route struct {
	page     pageKind
	playlist string
	artist   string // its URI
	track    string // its ID
	category string // its page's URI
	user     string // their username
	section  string // a home section's key (sectionKey)

	day        time.Time // local listening date encoded at UTC midnight, zero for the overview
	unassigned bool      // this day belongs to the separate local history
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	win   *mygo.Window
	notch *notch
	desk  *desk      // the desktop lyrics, where they can be had
	tray  *mygo.Tray // the icon in the notification area, where there is one
	art   *artCache
	pl    *player.Player
	pal   palette

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to
	// Where each page was left. shortcut: by page, not by visit, so a page
	// in the history twice comes back where it was last left.
	spots map[route]pageSpot

	connect      *connect.State
	connectOpen  bool
	castUnsub    func()
	castRegistry *spotify.SpeakerRegistry
	castWakeup   *spotify.CastWakeupClient
	castConnect  func(context.Context, *spotify.CastSpeaker) (string, error)
	mineLoading  bool
	mineAgain    bool
	mineGen      int
	mineChecked  time.Time
	mineTimer    *time.Timer

	profile                             *spotify.Profile
	mine, saved                         []spotify.Playlist   // the listener's playlists: made, and saved
	followed                            []spotify.ArtistCard // the artists the listener follows
	next                                *route               // the page to open once the frame is built (goTo)
	nextSearch                          string               // a search to run once the frame is built, as goTo opens a page
	signin                              signin               // the web player's window, which signs the listener in
	accountOpen                         bool                 // the dropdown of the account row shows
	npSongMenuOpen                      bool                 // the Liquid Glass song menu in Now Playing shows
	liked                               map[string]bool      // the songs the listener likes
	liking                              map[string]*liking   // the songs liked or unliked here, by ID
	toast                               string               // a message to show once
	naming                              nameDialog           // the name of a playlist asked for
	deleting                            deleteDialog         // whether to delete a playlist, asked
	radioStarting                       string               // the radio asked for its first songs, or ""
	played                              []spotify.Track      // the songs Vinyl played, the latest first
	playedFrom                          []spotify.HomeItem   // the lists, artists and podcasts Vinyl played them from
	searches                            []string             // the listener's searches, the latest first
	queuedFrom                          *queued              // what the queue was played from, until it plays
	playSource                          playSource           // the list, artist or podcast the current queue came from
	recentLists                         []spotify.Playlist   // what the listener played in Spotify's apps
	recentArtists                       []spotify.ArtistCard
	recentLoading                       bool
	foundAlbums, foundLists, foundShows []spotify.Playlist // the albums, playlists and podcasts a search found

	daily       []spotify.Track
	dailyErr    string
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	charts      []spotify.Playlist
	homeErr     string
	homeLoading bool
	languageGen int // ignores localized responses requested before a language change

	homeShelves   map[string]*ui.ScrollState
	homeSections  []spotify.HomeSection            // what the home page shows: Spotify's sections
	homeShortcuts []spotify.HomeItem               // what the listener played lately, for the grid over them
	homeFacet     string                           // the chip chosen over the home page, "" for all
	facets        map[string][]spotify.HomeSection // the home's sections with a chip chosen, by chip
	sectionAll    map[string][]spotify.HomeItem    // all of a section's cards, by its URI
	homeTint      ui.Color                         // the color over the top of the home page

	playlists map[string]*spotify.Playlist
	loadingPl map[string]bool
	plErr     map[string]string

	artists    map[string]*spotify.ArtistPage
	loadingAr  map[string]bool
	arErr      map[string]string
	loadingRel map[string]bool // an artist's releases of a kind, all asked for

	tracks    map[string]*spotify.TrackPage
	loadingTr map[string]bool
	trErr     map[string]string

	credits   map[string]*spotify.Credits // who made a track, by its ID
	loadingCr map[string]bool
	crErr     map[string]string
	creditsOf creditsDialog // whose credits the dialog shows

	cats      []spotify.Category               // the tiles of the browse page
	catPages  map[string]*spotify.CategoryPage // by URI
	users     map[string]*spotify.UserPage     // profiles, by username
	shelfOpen map[string]bool                  // a category's rows shown whole
	loading   map[string]bool                  // what fetch loads, by key
	loadErr   map[string]string                // why it did not, by key
	trackList ui.ListState
	// chosen are the songs of the list shown picked with Cmd- or
	// Shift-click, by chosenKey; chosenFrom is the one Shift chooses from.
	chosen     ui.Selection[string]
	chosenFrom string
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	navScroll  ui.ScrollState

	query     string
	searched  string
	results   []spotify.Track
	found     []spotify.ArtistCard // the artists matching the search
	songsOpen bool                 // the search lists all its songs, not the first few
	searching bool
	searchErr string
	searchBox ui.Handle
	nextFocus bool // the search field takes the focus once the frame is built
	sideOpen  bool // the sidebar shows over the page, too narrow for both

	plFilter       string    // the playlist filter as typed in its field
	filterBox      ui.Handle // the playlist filter's field, for focusing it
	filterOpen     bool      // the filter shows its field, rather than its icon
	filterHadFocus bool      // the field has had the focus since it opened
	plSort         sortKey   // how the playlist's songs are ordered
	plDesc         bool      // the sort runs from last to first
	plOrder        sortCache // the order last worked out, kept while it holds

	nowPlaying    bool
	npOpen        bool      // Now Playing as it last showed: open or not
	npChangedAt   time.Time // when it last opened or closed
	npFrom        float32   // how far into the cover it was then (genieAmount)
	npPane        int       // paneLyrics, paneQueue or paneStage
	npPaneTop     float32   // how far the cover beside the pane starts below its top
	lyricScroll   ui.ScrollState
	lyricGlide    lyricGlide
	lyricAt       int
	lyricTrack    string
	lyricRows     lyricRows
	queueList     ui.ListState
	queueAt       int // the row of the queue pane last scrolled to, -1 while it is hidden
	queueOpen     bool
	sideQueueList ui.ListState
	sideQueueAt   int // the row of the queue sidebar last scrolled to, -1 while closed

	scrub          float64
	scrubbing      bool
	volume         float64
	localVolume    float64
	hasLocalVolume bool
	volumeOpen     bool      // the volume popover of the player bar shows
	volumeTurned   bool      // the wheel turned the speaker since the last frame
	volumeScrolled time.Time // when the wheel last turned the speaker
	mutedFrom      float64

	rowBars  barState
	homeBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	sig                   playerSig
	dockSig               string           // what the Dock's menu was last set for
	traySig               string           // what the notification area's menu was last set for
	thumbSig              string           // what the taskbar preview's buttons were last set for
	thumbDark             bool             // whether the taskbar, and so its previews, is dark
	progress              mygo.ProgressBar // what the taskbar button's progress was last set to
	quitting              bool

	// How the music video shows (mvInCover, mvTheater, mvFullScreen), and
	// the way it showed before full screen, which leaving it goes back to.
	mvMode, mvFrom int
	mvMadeFull     bool      // the window went full screen for the video, to leave with it
	mvShown        bool      // the video filled Now Playing in the last frame
	mvMoved        bool      // the pointer moved over the video since the last frame
	mvMovedAt      time.Time // when the pointer last moved over the video
	lyricsToast    string    // how far the lyrics over a video were moved, to show
	undo           undoToast // a toast with an Undo button, to show

	pendingPlay      *playRequest // the choice awaiting local playback
	plays            *historyLog
	exporting        *history.Export
	importing        *importJob
	batches          []history.Batch
	cliPath          string // installed alongside the player or inside the Mac app
	cliRevokePending bool

	hear            hearing   // the song playing, and how long it was heard, for the stats
	fading          hearing   // the preceding song until its output falls silent
	historyDir      string    // user data directory, "" to keep no history
	statsGen        int       // only the latest stats read may update the page
	statsDate       time.Time // date of the most recent request, including an in-flight read
	statsIncomplete bool      // a local log or import could not be read
	statsScope      int       // current account or unassigned local plays
	unassignedStats []stats
	statsSpan       int     // the span the stats page shows, of statsSpans
	statsOf         []stats // the stats of each span, nil till added up

	statsYear int // the year of the all-time calendar, zero for this year

	// Keep the visible weeks when returning from a day's songs.
	weekYear               int
	weekX                  float32 // last position set by the layout, before scrolling
	weekBrowsing           bool    // the listener has scrolled away from the latest week
	weekScroll, halfScroll ui.ScrollState
	weekPitch, halfPitch   float32

	settings    settings
	proxyText   string          // the proxy as typed in the settings, till it is set
	proxyErr    string          // why what was typed cannot be set
	proxyTyping bool            // the proxy's field had the focus last frame
	eqName      string          // the name typed for the equalizer's curve, to save it as a preset
	recording   string          // the action whose global shortcut the settings wait for
	recFocused  bool            // and its button has had the focus since
	eqDrag      eqDrag          // the band of the equalizer's curve being dragged
	listen      listening       // the song recognition page's recording and what it found
	hotkeyErr   map[string]bool // the actions whose shortcut the system would not take
	cacheUsed   int64           // the bytes the cache of tracks takes, -1 until measured
	cacheDirErr string          // why the folder chosen for it was not taken
	upd         updates         // a newer version, looked for and installed

	restored     bool   // playback picked up where it was left
	playRestored bool   // it plays once picked up, as the jump list asked
	accountGen   int    // signed in or out how many times: a sign-in asked before is no one's
	savedSession string // the session as last kept
	sessionDue   bool   // a save of the session is due
	sessionTrack string // the track the session was last kept of
	homeFile     string // where what the home page shows is kept, "" to keep none
	loud         loudness
}

// playbackChanged follows what the player did to what plays.
func (a *app) playbackChanged() {
	a.notePlayed()
	a.heardNow()
	// The app may be killed before any timer comes due: the track playing
	// is kept as it changes, so that a start made after finds it; the
	// position is kept every little while instead.
	if cur := a.pl.Current(); cur != nil && cur.ID != a.sessionTrack {
		a.sessionTrack = cur.ID
		a.saveSession()
	}
	a.keepSession()
	a.controller().Report()
	// Here, not as a window draws: with the main window hidden and the desk
	// lyrics hidden by a pause, no window draws to bring them back.
	a.syncDesk()
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	if a.win != nil {
		a.win.Invalidate()
		a.syncDockMenu()
		a.syncThumbBar()
		a.syncProgress()
	}
	a.syncTrayMenu()
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
	if a.desk != nil && a.desk.win != nil && a.settings.DeskLyrics {
		a.desk.win.Invalidate()
	}
}

// readsTraditional reports whether the first Chinese among the listener's
// languages is written in traditional characters (zh-Hant, zh-TW, zh-HK).
// The script wins over the region: zh-Hans-TW is simplified Chinese read
// by someone whose region is Taiwan.
func readsTraditional(langs []string) bool {
	for _, l := range langs {
		if strings.HasPrefix(l, "zh") {
			if strings.Contains(l, "Hans") {
				return false
			}
			return strings.Contains(l, "Hant") || strings.Contains(l, "TW") || strings.Contains(l, "HK") || strings.Contains(l, "MO")
		}
	}
	return false
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if a.win != nil {
		a.win.Show()
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Focus()
	}
}

// Run runs the app until it quits.
// appName is the name the app shows.
const appName = "MySpotify"

func (a *app) isRemote() bool {
	if state := a.connect; state != nil && state.IsRemoteActive() {
		return true
	}
	return a.pl != nil && a.pl.IsRemote()
}

func (a *app) restoreLocalVolume() {
	if a.hasLocalVolume || a.localVolume > 0 {
		a.volume = a.localVolume
	} else {
		a.volume = a.settings.Volume
		a.localVolume = a.volume
	}
	if a.connect != nil {
		a.connect.VolLocal = time.Time{}
	}
	if a.pl != nil && !a.isRemote() {
		a.controller().Here(func() { a.pl.SetVolume(a.volume) })
	}
}

func (a *app) syncLocalVolume(v float64) {
	a.localVolume = v
	a.hasLocalVolume = true
	a.settings.Volume = v
}

func (a *app) setVolume(v float64) {
	a.volume = v
	if !a.isRemote() {
		a.syncLocalVolume(v)
	}
	a.pl.SetVolume(v)
}

func (a *app) syncVolumeBeforeQuit() {
	if !a.isRemote() {
		a.settings.Volume = a.volume
	} else if a.hasLocalVolume || a.localVolume > 0 {
		a.settings.Volume = a.localVolume
	}
}

func Run() error {
	a := &app{
		playlists:   map[string]*spotify.Playlist{},
		loadingPl:   map[string]bool{},
		plErr:       map[string]string{},
		artists:     map[string]*spotify.ArtistPage{},
		loadingAr:   map[string]bool{},
		arErr:       map[string]string{},
		loadingRel:  map[string]bool{},
		lyricAt:     -1,
		cacheUsed:   -1,
		queueAt:     -1,
		sideQueueAt: -1,
	}
	// Cast discovery starts when the device picker first opens (it asks
	// macOS for the local network, which shouldn't be asked at launch).
	defer a.closeCastResources()
	// Its data, the web player's sign-in among it, lives under this name,
	// whatever the executable is called.
	// Vinyl names where the app keeps its data (settings, the log, the
	// sign-in in WebView2), as before it was MySpotify: appName is what it
	// shows.
	mygo.App.SetName("Vinyl")
	// One runs: launched again, it shows the window of the one running,
	// hidden in the notification area perhaps. The scenes run beside it.
	if shotHook == nil && !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		log.SetOutput(io.MultiWriter(&logFile{path: filepath.Join(dir, "vinyl.log")}, os.Stderr))
		spotify.OpsFile = filepath.Join(dir, "queries.json")
		spotify.LoadOps()
		spotify.ClientTokenFile = filepath.Join(dir, "client-token")
	}
	log.Printf("start, pid %d", os.Getpid())
	// MyGo's updater asks GitHub with http.DefaultClient: through the
	// proxy the requests to Spotify go through.
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.Proxy = spotify.Proxy
	}
	// The app shows Windows what plays itself (mygo.NowPlaying): the page
	// showed it too, as a second media session of msedgewebview2.exe titled
	// Vinyl, which could take the media keys.
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", strings.TrimSpace(os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")+" --autoplay-policy=no-user-gesture-required --in-process-gpu --disable-gpu --disable-features=HardwareMediaKeyHandling,MediaSessionService"))
	// What decoding a page of covers takes goes back to the system after,
	// rather than staying in the heap (20 MB).
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(64 << 20)
	}
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		if os.Getenv("MYGO_LOCALE") == "" {
			mygo.App.SetLocale(a.settings.Language)
		}
		a.settings.applyAppearance()
		// Before anything asks Spotify, or a web page loads.
		a.applyProxy()
		a.npPane = a.lyricsPaneChosen()
		a.mvMode = a.mvModeChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		if dir, err := mygo.App.Path(mygo.PathCache); err == nil {
			a.art.dir = filepath.Join(dir, "covers")
			go pruneCovers(a.art.dir, coversMax)
		}
		player.SimplifyLyrics = !readsTraditional(mygo.App.PreferredLanguages())
		a.pl = player.New(a.post)
		a.pl.Leads = a.mvLead
		a.loud = loadLoudness()
		a.pl.Loudness, a.pl.HeardLoudness = a.loudnessOf, a.heardLoudness
		a.pl.Cache = newPartCache(a.settings.CacheMB, a.settings.CacheDir)
		a.pl.NewWeb = func() (*player.Web, error) {
			web, err := player.NewWeb()
			if err == nil {
				web.Cache = a.pl.Cache
			}
			return web, err
		}
		configureNativeAudio(a.pl)
		a.pl.Changed = a.playbackChanged
		a.pl.Cued = a.trackCued
		a.pl.Finished = a.finishPlay
		a.pl.SoundChanged = a.soundChanged
		a.pl.Fading = a.beginFade
		a.pl.FadeChanged = a.fadeChanged
		a.pl.RepeatCycled = a.repeatCycled
		a.serveScripts()
		a.applyHotkeys()
		a.played, a.playedFrom = loadPlayed()
		a.searches = loadSearches()
		a.volume = a.settings.Volume
		a.syncLocalVolume(a.volume)
		a.pl.SetVolume(a.volume)
		a.pl.SetRate(a.settings.PodcastRate)
		spotify.SetHighQuality(a.settings.HighQuality)
		a.applyEqualizer()
		a.applyNormalize()
		if crossfadeHere {
			a.pl.SetCrossfade(a.settings.Crossfade)
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         appName,
			Width:         1180,
			Height:        780,
			MinWidth:      minWidth,
			MinHeight:     minHeight,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             sidebarVibrancy(),
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
		})
		// Music videos play in a web view of the window, which Now Playing
		// shows where the cover goes.
		a.pl.NewVideo = func() (*player.Web, error) { return player.NewVideoWeb(a.win) }
		// Full screen left with the system's own button or keys: the video
		// shows as it did before.
		a.win.OnLeaveFullScreen(func() {
			a.post(func() {
				if a.mvMadeFull {
					a.mvMadeFull = false
					if a.mvMode == mvFullScreen {
						a.mvMode = a.mvFrom
					}
				}
			})
		})
		// What the home page and the sidebar showed last time shows at
		// once, while the app signs in and loads them again. Not before the
		// window: their covers, from disk, would load as it lays out its
		// content, before a.win is set, and post would drop them. The
		// scenes show what loads.
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && shotHook == nil {
			a.homeFile = filepath.Join(dir, "home.json")
			a.historyDir = dir
			a.cliPath = bundledCLI()
			a.restoreHome()
			a.redraw()
		}
		a.win.OnFocus(func() { a.refreshMine(time.Now()) })
		a.scheduleMine()
		a.tickProgress()
		a.upd = myGoUpdates(a.post)
		a.setMenu()
		a.setJumpList()
		mygo.App.OnLocaleChanged(func(string) { a.languageChanged() })
		a.boot()
		a.startTask()
		if shotHook == nil {
			a.watchUpdates()
		}
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box, and the app sits in
		// the notification area instead.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		} else {
			a.tray = a.newTray()
		}
		if deskHere {
			a.desk = newDesk(a)
		}
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// (macOS) or the one in the notification area brings it back.
		// Without either, nothing would bring it back, so closing it quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			if !a.settings.QuitOnClose && (runtime.GOOS == "darwin" || a.tray != nil) {
				a.win.Hide()
			} else {
				mygo.App.Quit()
			}
		})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.cancelExport()
		a.cancelImports()
		if a.cliRevokePending {
			a.setCLIAccount("")
		}
		a.closeSignin()
		a.stopConnect()
		if a.mineTimer != nil {
			a.mineTimer.Stop()
		}
		a.syncVolumeBeforeQuit()
		a.settings.save()
		a.saveSession()
		a.finishPlay()
		if a.plays != nil {
			a.plays.StopExports()
			a.plays.local.Wait()
		}
		if a.pl != nil {
			a.pl.CloseWeb()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	mygo.App.OnSecondInstance(func(args []string, _ string) { a.runTask(args) })
	defer qtweb.Shutdown()
	return mygo.App.Run()
}

// sidebarVibrancy is the material behind the sidebar: macOS's. Windows'
// stays light under a dark theme, the sidebar's text unreadable on it, so
// the sidebar is painted there. So it is for the README's screenshots too:
// a capture holds only what the app paints, the material none of it, and
// the sidebar would come out black.
func sidebarVibrancy() mygo.Vibrancy {
	if runtime.GOOS == "darwin" && os.Getenv("NM_SCENE") != "readme" {
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}
