package app

import (
	"log"
	"math/rand"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/shazam"
	"vinyl/internal/spotify"
)

const sidebarWidth = 232

const (
	queueSidebarWidth = 300
	queueDockMinMain  = 760
)

// queueDockedWidth returns the width of the docked queue sidebar when the
// main area has enough room beside it, or 0 when it should open as a drawer.
func queueDockedWidth(w float32) float32 {
	if w-sideWidth(w) < queueDockMinMain {
		return 0
	}
	return queueSidebarWidth
}

// pageWidth returns the width available to the active page after accounting
// for the left sidebar and, when docked, the right queue sidebar.
func (a *app) pageWidth(w float32) float32 {
	out := w - sideWidth(w)
	if a.queueOpen {
		out -= queueDockedWidth(w)
	}
	return out
}

// appFont is the interface's font. Han characters are in YaHei: left to
// the system, they fall back by the language, and outside Chinese ones a
// word mixes a Japanese font's with YaHei's, of other weights. A Japanese
// interface draws them in Yu Gothic, as YaHei's are Chinese shapes.
func appFont() string {
	switch {
	case runtime.GOOS == "darwin":
		return "system-ui"
	case l10n.Language() == l10n.LangJA:
		return "Yu Gothic UI, Meiryo UI, system-ui"
	}
	return "MiSans, system-ui, Microsoft YaHei UI"
}

func (a *app) view(c *ui.Context) {
	t := *c.Theme()
	a.pal = paletteForTheme(a.settings.Theme, &t)
	p := a.pal
	if p.popFill != (ui.Color{}) {
		// A color theme's: MyGo's own controls take it on too.
		t.Dark = p.dark
		t.Text = p.text
		t.Background = p.bg
		t.TextMuted = p.muted
		t.Border = p.hairline
		t.Surface = p.popFill
		t.SurfaceHover = p.hover
		t.SurfacePressed = p.press
		t.Focus = p.accent
		t.AccentHover = p.accent.Mix(white, 0.12)
		t.AccentPressed = p.accent.Mix(ui.RGB(0, 0, 0), 0.12)
	}
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	t.Font = appFont()
	// The zoom makes all of the window as large as the system has text, not
	// what takes the theme's size alone.
	t.FontSize /= c.Preferences().TextScale
	c.SetTheme(&t)
	c.SetZoom(a.zoom(c))

	a.shortcuts(c)

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	if !c.Focused(a.searchBox) && !c.Focused(a.filterBox) {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen, npSettled := a.npState(c)
	a.syncFullScreen(npOpen)
	w, _ := c.Size()
	narrow := sideWidth(w) == 0
	if !narrow || npOpen {
		a.sideOpen = false
	}
	root.Children(func() {
		page := ui.Row(c).Fill().AlignItems(ui.Stretch)
		page.Children(func() {
			if npOpen && npSettled {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			if !narrow {
				side := ui.Column(c).Width(sidebarWidth)
				if !c.Vibrancy() || a.settings.Theme != "" {
					side.Background(p.sidebar)
				}
				side.Children(func() { a.sidebar(c) })
			}
			border := p.hairline
			if narrow {
				border = ui.Transparent // along the window's edge, not a sidebar
			}
			if !a.queueOpen {
				a.sideQueueAt = -1
			}
			dockW := queueDockedWidth(w)
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			ui.Box(c.Key("main")).Grow(1).Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(border).Children(func() {
				ui.Row(c.Key("main-row")).Fill().AlignItems(ui.Stretch).Children(func() {
					ui.Box(c.Key("page-area")).Grow(1).MinWidth(0).Children(func() {
						a.content(c)
						// The bars float over the page, which scrolls under them:
						// positioned, they paint over it.
						a.pageTop(c)
					})
					if a.queueOpen && dockW > 0 {
						a.queueSidebar(c, dockW, false)
					}
				})
				if a.queueOpen && dockW == 0 {
					a.queueDrawer(c)
				}
				a.playerBar(c)
			})
		})
		if a.sideOpen {
			a.sideDrawer(c)
		}
		a.nowPlayingLayer(c, npOpen, npSettled)
		a.playlistNameDialog(c)
		a.deletePlaylistDialog(c)
		a.creditsDialogView(c)
	})
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	if a.lyricsToast != "" {
		c.AddToast(ui.Toast{ID: "lyrics-nudge", Title: a.lyricsToast})
		a.lyricsToast = ""
	}
	if u := a.undo; u.undo != nil {
		c.ToastAction(u.message, l10n.T("撤销"), u.undo)
		a.undo = undoToast{}
	}
	if r := a.next; r != nil {
		a.next = nil
		a.open(*r)
		c.AnimationFrame()
	}
	if a.nextFocus {
		a.nextFocus = false
		a.focusSearch(c)
		c.AnimationFrame()
	}
	if q := a.nextSearch; q != "" {
		a.nextSearch = ""
		a.search(q)
		c.AnimationFrame()
	}
	a.syncWindows()
}

// sideDrawer shows the sidebar over a page too narrow to have it beside. A
// press outside it or Escape closes it, as opening a page from it does.
func (a *app) sideDrawer(c *ui.Context) {
	shut := func() { a.sideOpen = false }
	c.OnShortcut(0, ui.KeyEscape, shut)
	scrim := ui.ButtonBase(c.Key("side-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		FocusRing(false).Label(l10n.T("关闭")).Background(ui.RGBA(0, 0, 0, 0.28))
	if scrim.Clicked() {
		shut()
	}
	ui.Column(c.Key("side-drawer")).Absolute().Top(0).Left(0).Bottom(0).Width(sidebarWidth).
		Background(a.pal.sidebar).Shadow(0, 0, 32, 0, ui.RGBA(0, 0, 0, 0.3)).
		Children(func() { a.sidebar(c) })
}

// queueDrawer shows the queue over a window too narrow to dock it beside the
// page. A press outside it or Escape closes it.
func (a *app) queueDrawer(c *ui.Context) {
	shut := func() {
		a.queueOpen = false
		a.sideQueueAt = -1
	}
	scrim := ui.ButtonBase(c.Key("queue-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(playerBarHeight).
		FocusRing(false).Label(l10n.T("关闭")).Background(ui.RGBA(0, 0, 0, 0.28))
	if scrim.Clicked() {
		shut()
	}
	w, _ := c.Size()
	a.queueSidebar(c, min(queueSidebarWidth, max(240, w*0.75)), true)
}

// queueSidebar displays the playback queue in a right-hand panel using the
// active theme palette, either docked beside the page or overlaid as a drawer.
func (a *app) queueSidebar(c *ui.Context, width float32, overlay bool) {
	p := a.pal
	top, _ := a.insets(c)
	panel := ui.Column(c.Key("queue-sidebar")).Width(width).Background(p.sidebar).
		BorderWidth(0, 0, 0, 1).BorderColor(p.hairline)
	if overlay {
		panel.Absolute().Top(0).Right(0).Bottom(playerBarHeight).Shadow(0, 0, 32, 0, ui.RGBA(0, 0, 0, 0.3))
	} else {
		panel.Padding(0, 0, playerBarHeight, 0)
	}
	panel.Children(func() {
		ui.Row(c).Padding(top+4, 12, 8, 16).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Text(c, l10n.T("播放队列")).FontSize(15).FontWeight(700).TextColor(p.text).Grow(1)
			if iconButton(c.Key("close-queue-sidebar"), iconX, 16, p.muted, l10n.T("收起待播清单")).Clicked() {
				a.queueOpen = false
				a.sideQueueAt = -1
			}
		})
		if len(a.pl.Queue()) == 0 {
			ui.Column(c).Grow(1).Center().Padding(0, 16, 24, 16).Children(func() {
				ui.Text(c, l10n.T("未在播放")).FontSize(13).TextColor(p.muted)
			})
			return
		}
		a.renderQueueList(c, &a.sideQueueList, &a.sideQueueAt, false, 16)
	})
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	a.zoomShortcuts(c)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		if !a.nowPlaying && a.route.page == pagePlaylist && a.filterable(a.playlists[a.route.playlist]) {
			a.filterOpen = true
			a.filterBox.Focus(c)
			return
		}
		a.focusSearch(c)
	})
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, a.npEscape)
		if a.pl.ShowsVideo() && a.mvPage() != nil {
			c.OnShortcut(0, ui.KeyF, a.toggleMVFullScreen)
			c.OnShortcut(0, ui.KeyBracketLeft, func() { a.nudgeLyrics(-lyricsNudge) })
			c.OnShortcut(0, ui.KeyBracketRight, func() { a.nudgeLyrics(lyricsNudge) })
		}
	} else if a.queueOpen {
		w, _ := c.Size()
		if queueDockedWidth(w) == 0 {
			c.OnShortcut(0, ui.KeyEscape, func() {
				a.queueOpen = false
				a.sideQueueAt = -1
			})
		}
	}
}

// focusSearch has the search field ready to type in, out from under Now
// Playing and with the sidebar open where it doesn't show.
func (a *app) focusSearch(c *ui.Context) {
	a.nowPlaying = false
	w, _ := c.Size()
	a.sideOpen = sideWidth(w) == 0
	a.searchBox.Focus(c)
}

// filterable reports whether the filter has a place in the playlist: a
// list long enough to be worth finding a song in, or one a word already
// narrows. One not yet in, as while its page loads, has nothing to
// measure.
func (a *app) filterable(pl *spotify.Playlist) bool {
	return pl != nil && (len(pl.Tracks) > filterMinTracks || a.plFilter != "")
}

// go opens a page, remembering the one before for the back button. The
// page open already is shown too, from under Now Playing.
func (a *app) open(r route) {
	a.nowPlaying, a.sideOpen = false, false
	if r == a.route {
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

// pageSpot is where a page is scrolled.
type pageSpot struct {
	list   ui.ListState
	scroll ui.ScrollState
}

// leave keeps where the page is scrolled, for going back to it, and has the
// next start at its top.
func (a *app) leave() {
	a.sideOpen = false
	// A hotkey left waiting for its keys will not see its button lose the
	// focus again: the page it sat on is not built once left. Leaving a
	// page gives the recording up, and the global shortcuts, unregistered
	// while the keys were waited for, come back.
	if a.recording != "" {
		a.stopRecording()
	}
	if a.spots == nil {
		a.spots = map[route]pageSpot{}
	}
	a.spots[a.route] = pageSpot{a.trackList, a.pageScroll}
	a.trackList, a.pageScroll = ui.ListState{}, ui.ScrollState{}
	a.chosen.Clear()
	// A page left is found unfiltered, its filter closed, the next time:
	// the filter was for finding songs there and then, not a habit of
	// the page; so is the sort.
	a.plFilter = ""
	a.filterOpen, a.filterHadFocus = false, false
	a.plSort, a.plDesc = sortNone, false
}

// showAgain shows the page of r, one of the history, where it was left.
func (a *app) showAgain(r route) {
	a.show(r)
	if s, ok := a.spots[r]; ok {
		a.trackList, a.pageScroll = s.list, ui.ScrollState{Y: s.scroll.Y}
	}
}

// show shows the page of r.
func (a *app) show(r route) {
	a.leave()
	if a.route.page == pageStats && r.page != pageStats {
		// Release the songs of past days once outside the stats.
		a.statsGen++
		a.statsOf, a.unassignedStats = nil, nil
	}
	a.route = r
	switch r.page {
	case pageSettings:
		// What opening did while the settings were a window of their own:
		// the proxy as saved, its error dropped, and the cache's size for
		// the page to show.
		a.proxyText, a.proxyErr, a.proxyTyping = a.settings.Proxy, "", false
		a.measureCache()
	case pagePlaylist:
		a.loadPlaylist(r.playlist, false)
	case pageArtist:
		a.loadArtist(r.artist)
	case pageRecent:
		a.loadRecent()
	case pageStats:
		if !r.day.IsZero() {
			a.statsScope = 0
			if r.unassigned {
				a.statsScope = 1
			}
		}
		if a.statsOf == nil {
			a.loadStats()
		}
	case pageTrack:
		a.loadTrack(r.track)
		a.loadCredits(r.track)
	case pageBrowse:
		a.loadCategories()
	case pageCategory:
		a.loadCategory(r.category)
	case pageUser:
		a.loadUser(r.user)
	case pageSection:
		a.loadSection(r.section)
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.showAgain(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.showAgain(r)
}

func (a *app) sidebar(c *ui.Context) {
	p := a.pal
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		// The search field.
		field := ui.Row(c).Height(32).PaddingX(10).Gap(7).Radius(9).AlignItems(ui.Center).Margin(0, 0, 14, 0)
		focused := c.Focused(a.searchBox)
		if focused {
			field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
		} else {
			field.Background(p.hover).Border(1, p.hairline)
		}
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.muted)
			a.searchField(c)
		})

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4).Children(func() {
			a.navItem(c, iconHome, l10n.T("为你推荐"), route{page: pageHome})
			a.navItem(c, iconDaily, l10n.T("每日推荐"), route{page: pageDaily})
			a.navItem(c, iconCharts, l10n.T("排行榜"), route{page: pageCharts})
			a.navItem(c, iconBrowse, l10n.T("浏览"), route{page: pageBrowse})
			a.navItem(c, iconRecent, l10n.T("最近播放"), route{page: pageRecent})
			if a.searched != "" {
				a.navItem(c, iconSearch, l10n.T("搜索结果"), route{page: pageSearch})
			}
			if shazam.CanRecord {
				a.navItem(c, iconListen, l10n.T("听歌识曲"), route{page: pageListen})
			}
			a.myPlaylists(c, l10n.T("我的歌单"), a.mine, true)
			a.myPlaylists(c, l10n.T("我的收藏"), a.saved, false)
			a.followedArtists(c)
		})

		a.updateBadge(c)
		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	b := ui.ButtonBase(c.Key(label)).Height(34).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case selected:
		bg = p.press
	case b.Hovered():
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(color)
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs. They keep their size as the view zooms.
		return max(c.TitleBar().Height, buttonsHeight)
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the button of the sidebar where that is away, and the back button once
// there is a page to go back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	edge.Opacity(edgeShown(edge, a.underTop))
	w, _ := c.Size()
	narrow := sideWidth(w) == 0
	left := float32(20)
	if narrow && c.TitleBar().Left > 0 {
		left = c.TitleBar().Left + 8 // clear of the traffic lights
	}
	if narrow || len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(left).Height(topBar(c)).AlignItems(ui.Center).Children(func() {
			if narrow && iconButton(c.Key("side"), iconSidebar, 18, a.pal.muted, l10n.T("侧边栏")).Clicked() {
				a.sideOpen = true
			}
			if len(a.history) == 0 && len(a.forward) == 0 {
				return
			}
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, l10n.T("返回")).Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, l10n.T("前进")).Clicked() {
				a.goForward()
			}
		})
	}
}

func (a *app) content(c *ui.Context) {
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	// Signed out, the pages everyone's are still there, browsed as an
	// anonymous visitor: only a page that has nothing to show says to sign
	// in, and it says so itself.
	if a.profile == nil && !a.homeLoading && a.homeErr != "" && a.route.page == pageHome {
		a.signedOutPage(c)
		return
	}
	switch a.route.page {
	case pageHome:
		a.homePage(c)
	case pageDaily:
		a.dailyPage(c)
	case pageCharts:
		a.chartsPage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		a.searchPage(c)
	case pageArtist:
		a.artistPage(c)
	case pageRecent:
		a.recentPage(c)
	case pageTrack:
		a.trackPage(c)
	case pageBrowse:
		a.browsePage(c)
	case pageCategory:
		a.categoryPage(c)
	case pageUser:
		a.userPage(c)
	case pageSection:
		a.sectionPage(c)
	case pageSettings:
		a.settingsPage(c)
	case pageListen:
		a.listenPage(c)
	case pageStats:
		a.statsPage(c)
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, l10n.T("重试")).Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

// loadHome refreshes the home feed, the daily mix and the charts in the
// background. The chips' feeds stay: one loaded before this ends would be gone
// with nothing to load it again, and its page would stay on the skeleton.
func (a *app) loadHome() {
	gen := a.languageGen
	a.homeLoading, a.homeErr, a.dailyErr = true, "", ""
	go func() {
		var (
			wg     sync.WaitGroup
			charts []spotify.Playlist
			err2   error
		)
		wg.Add(1)
		go func() {
			defer wg.Done()
			charts, err2 = spotify.Charts()
		}()
		home, err1 := homeFeed("")
		var daily []spotify.Track
		dailyOK := err1 == nil
		if dailyOK && home.Daily != "" {
			if pl, err := spotify.PlaylistDetail(home.Daily); err == nil {
				daily = pl.Tracks
			} else {
				log.Printf("home: daily %s: %v", home.Daily, err)
				dailyOK = false
			}
		} else if dailyOK {
			log.Printf("home: no daily mix")
		}
		wg.Wait()
		a.post(func() {
			if gen != a.languageGen {
				return
			}
			a.homeLoading = false
			// What failed to load again shows as it did, as restoreHome
			// had it.
			if home != nil {
				a.homeSections, a.homeShortcuts = home.Sections, home.Shortcuts
				// The sections' pages load again as asked.
				a.sectionAll = nil
			}
			if err2 == nil {
				a.charts = charts
			}
			if dailyOK {
				a.daily = daily
			} else {
				a.dailyErr = l10n.T("加载失败，请稍后再试")
			}
			if err1 != nil && err2 != nil {
				log.Printf("home: %v; charts: %v", err1, err2)
				a.homeErr = l10n.T("无法连接 Spotify，请检查网络")
			}
			a.keepHome()
		})
	}()
}

func (a *app) loadPlaylist(id string, thenPlay bool) {
	if pl := a.playlists[id]; pl != nil {
		if thenPlay {
			a.playFrom(spotify.HomeItem{List: pl}, pl.Tracks, a.playStart(pl.Tracks))
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	asked := time.Now()
	go func() {
		pl, err := spotify.PlaylistDetail(id)
		a.post(func() { a.receivePlaylist(id, pl, err, thenPlay, asked) })
	}()
}

// receivePlaylist takes the playlist id as asked for at asked.
func (a *app) receivePlaylist(id string, pl *spotify.Playlist, err error, thenPlay bool, asked time.Time) {
	delete(a.loadingPl, id)
	if err != nil {
		a.plErr[id] = l10n.T("歌单加载失败")
		return
	}
	a.playlists[id] = pl
	if id == spotify.LikedURI && a.profile != nil {
		// The liked songs as they are now: hearts went by the ones at sign
		// in, empty for songs liked elsewhere since, and for all if that
		// failed.
		ids := make([]string, len(pl.Tracks))
		for i, t := range pl.Tracks {
			ids[i] = t.ID
		}
		a.likedFrom(ids, asked)
	}
	if thenPlay {
		a.playFrom(spotify.HomeItem{List: pl}, pl.Tracks, a.playStart(pl.Tracks))
	}
}

// playStart picks the start of a list being played without selecting a track.
func (a *app) playStart(tracks []spotify.Track) int {
	if a.pl.Shuffle() {
		return randomPlayable(tracks)
	}
	return firstPlayable(tracks)
}

// shuffleSwitch is the shuffle button of a page of songs, a switch as in
// Spotify's client: it turns shuffling on or off, and the play button next
// to it plays as it says (playStart). Its label says what a click does.
func (a *app) shuffleSwitch(c *ui.Context) {
	p := a.pal
	colour, label := p.muted, l10n.T("开启随机播放")
	if a.pl.Shuffle() {
		colour, label = p.accent, l10n.T("关闭随机播放")
	}
	if iconButton(c.Key("shuffle"), iconShuffle, 24, colour, label).Clicked() {
		a.pl.ToggleShuffle()
	}
}

func firstPlayable(tracks []spotify.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}

// randomPick chooses an index below n; a variable, so tests can fix it.
var randomPick = rand.Intn

// randomPlayable picks a playable track to start a shuffled queue from, 0
// if none of them plays. First, where nothing is shuffled from, would play
// the list's first track every time.
func randomPlayable(tracks []spotify.Track) int {
	var playable []int
	for i := range tracks {
		if tracks[i].Playable() {
			playable = append(playable, i)
		}
	}
	if len(playable) == 0 {
		return 0
	}
	return playable[randomPick(len(playable))]
}

func (a *app) search(q string) {
	a.history, a.forward = append(a.history, a.route), nil
	a.show(route{page: pageSearch})
	a.nowPlaying = false
	a.noteSearch(q)
	startSearch(a, q)
}

// runSearch loads the results of q, wherever the listener is.
func (a *app) runSearch(q string) {
	a.searched, a.searching, a.searchErr, a.results, a.found, a.songsOpen = q, true, "", nil, nil, false
	a.foundAlbums, a.foundLists, a.foundShows = nil, nil, nil
	go func() {
		var found []spotify.ArtistCard
		var albums, lists, shows []spotify.Playlist
		var wg sync.WaitGroup
		wg.Go(func() { found, _ = spotify.SearchArtists(q, 12) })
		wg.Go(func() { albums, lists, shows, _ = spotify.SearchLists(q, 12) })
		res, err := spotify.Search(q, 60)
		wg.Wait()
		a.post(func() {
			if q != a.searched {
				return
			}
			a.searching = false
			a.results, a.found = res, found
			a.foundAlbums, a.foundLists, a.foundShows = albums, lists, shows
			if err != nil {
				a.searchErr = l10n.T("搜索失败，请稍后再试")
			}
		})
	}()
}
