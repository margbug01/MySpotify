package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// The home page, as Spotify's: chips to narrow it to music or podcasts,
// a grid of what the listener played lately, then Spotify's sections, a
// row of cards each, in its order and under its titles.

// homeFacets are the chips over the home page: all of it, its music, its
// podcasts.
var homeFacets = []struct{ id, label string }{{"", "全部"}, {"music-chip", "音乐"}, {"podcasts-chip", "播客"}}

// What the home page loads, which tests replace.
var (
	homeFeed         = spotify.HomeFeed
	homeSectionItems = spotify.HomeSectionItems
)

// homeBarsRate caps the home shortcut wave animation to 30 fps so it looks
// smooth without waking high-refresh displays on every frame.
const homeBarsRate = 30

// homeCardMin is how narrow a card of the home page gets, without its
// padding.
const homeCardMin = 150

// shortcutsMax is how many the grid over the sections shows.
const shortcutsMax = 8

func (a *app) homePage(c *ui.Context) {
	if len(a.homeSections) == 0 && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets(c)
	page := ui.Scroll(c.Key("home")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0)
	a.homeWash(c, page, top)
	page.Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.homeChips(c)
		if len(a.homeSections) == 0 {
			a.homeSkeleton(c, a.pageShimmer(c))
			return
		}
		sections := a.withPlayedFrom(a.homeSections)
		if a.homeFacet != "" {
			sections = a.facets[a.homeFacet]
			if sections == nil {
				key := "home:" + a.homeFacet
				if err := a.loadErr[key]; err != "" && !a.loading[key] {
					ui.Column(c).Padding(80, 0).Center().Gap(12).Children(func() {
						ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
						if ui.Button(c, l10n.T("重试")).Clicked() {
							a.loadFacet(a.homeFacet)
						}
					})
					return
				}
				a.shelvesSkeleton(c, a.pageShimmer(c), 3)
				return
			}
		} else {
			a.shortcutGrid(c)
		}
		for i := range sections {
			a.shelf(c.Key(sectionKey(&sections[i])), &sections[i])
		}
	})
}

// homeWash colors the top of page, as Spotify's, with the cover pointed at
// in the grid, else the first's: it fades as the page scrolls. It is the
// page's background, under what scrolls, which an element over it would
// tint, and take the pointer from.
func (a *app) homeWash(c *ui.Context, page ui.Element, top float32) {
	if a.homeTint == (ui.Color{}) {
		return
	}
	tint := page.AnimateColor("tint", a.homeTint, ui.Animation{Duration: 600 * time.Millisecond})
	strength := float32(0.2)
	if a.pal.dark {
		strength = 0.42
	}
	strength *= max(0, 1-a.pageScroll.Y/400)
	_, h := c.Size()
	page.LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
		{Color: tint.Alpha(strength), At: 0},
		{Color: tint.Alpha(0), At: min(1, (top+340)/max(h, 1))},
	}})
}

// homeChips narrow the home page to music or podcasts, as Spotify's: the
// chip chosen again goes back to all of it.
func (a *app) homeChips(c *ui.Context) {
	p := a.pal
	ui.Row(c).Gap(8).Margin(0, 0, 22, 0).Children(func() {
		for _, f := range homeFacets {
			on := a.homeFacet == f.id
			b := ui.ButtonBase(c.Key(f.label)).Height(32).PaddingX(14).Radius(999).Center().FocusRing(false).Label(l10n.T(f.label))
			bg, fg := p.text.Alpha(0.07), p.text
			switch {
			case on:
				bg, fg = p.text, p.bg
			case b.Hovered():
				bg = p.text.Alpha(0.13)
			}
			b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
			b.Children(func() {
				ui.Text(c, l10n.T(f.label)).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
			})
			if b.Clicked() {
				a.chooseFacet(f.id)
			}
		}
	})
}

func (a *app) chooseFacet(id string) {
	if id == a.homeFacet {
		id = ""
	}
	a.homeFacet = id
	a.pageScroll = ui.ScrollState{}
	if id != "" && a.facets[id] == nil {
		a.loadFacet(id)
	}
}

// loadFacet loads the home with the chip id chosen.
func (a *app) loadFacet(id string) {
	fetch(a, "home:"+id, l10n.T("加载失败，请稍后再试"), func() (*spotify.Home, error) { return homeFeed(id) }, func(h *spotify.Home) {
		if a.facets == nil {
			a.facets = map[string][]spotify.HomeSection{}
		}
		a.facets[id] = h.Sections
	})
}

// gridItems are what the grid over the sections shows, as Spotify's: what
// the listener played lately, their liked songs and lists, the artists
// they follow, and as long as there is room, the lists of the sections.
func (a *app) gridItems() []spotify.HomeItem {
	var out []spotify.HomeItem
	seen := map[string]bool{}
	add := func(it spotify.HomeItem) {
		if id := it.ID(); len(out) < shortcutsMax && id != "" && !seen[id] {
			seen[id] = true
			out = append(out, it)
		}
	}
	for _, played := range [][]spotify.HomeItem{a.playedFrom, a.homeShortcuts} {
		for _, it := range played {
			add(it)
		}
	}
	for _, lists := range [][]spotify.Playlist{a.mine, a.saved} {
		for i := range lists {
			add(spotify.HomeItem{List: &lists[i]})
		}
	}
	for i := range a.followed {
		add(spotify.HomeItem{Artist: &a.followed[i]})
	}
	for _, s := range a.homeSections {
		for _, it := range s.Items {
			if it.List != nil {
				add(it)
			}
		}
	}
	return out
}

func (a *app) shortcutGrid(c *ui.Context) {
	items := a.gridItems()
	if len(items) == 0 {
		return
	}
	var tint ui.Color
	ui.Grid(c).Columns(a.shortcutColumns(c)).Gap(8).Margin(0, 0, 8, 0).Children(func() {
		for i := range items {
			if t, hovered := a.shortcutTile(c.Key(items[i].ID()), &items[i]); hovered || i == 0 && tint == (ui.Color{}) {
				tint = cmp.Or(t, tint)
			}
		}
	})
	if tint != (ui.Color{}) {
		a.homeTint = tint
	}
}

// shortcutColumns is how many columns the grid has: four where they fit.
func (a *app) shortcutColumns(c *ui.Context) int {
	w, _ := c.Size()
	if w-sidebarWidth-2*pagePad >= 4*190 {
		return 4
	}
	return 2
}

// shortcutTile is a cover and a name, in a row of the grid: it returns the
// cover's color, once loaded, and whether the pointer is on it.
func (a *app) shortcutTile(c *ui.Context, it *spotify.HomeItem) (ui.Color, bool) {
	name := itemName(it)
	b := ui.ButtonBase(c).Height(56).Radius(6).Gap(12).Padding(0, 10, 0, 0).AlignItems(ui.Center).FocusRing(false).Label(name)
	hovered := b.Hovered()
	bg := a.pal.text.Alpha(0.06)
	if hovered {
		bg = a.pal.text.Alpha(0.12)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
	var tint ui.Color
	ours, playing := a.itemPlayback(it)
	b.Children(func() {
		ui.Box(c).Size(56, 56).Shrink(0).Radius(6).Shadow(0, 4, 12, -4, a.pal.cardShade).Children(func() {
			tint = a.itemArt(c, it, 120, 6)
		})
		ui.Text(c, name).FontSize(14).FontWeight(700).MaxLines(2).LineHeight(1.3).Grow(1).Shrink(1).MinWidth(0)
		slot := ui.Box(c.Key("status")).Size(32, 32).Shrink(0).Center()
		showBars := playing && !hovered
		barsAlpha := slot.AnimateTo("bars", b2f(showBars), ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseInOut, NonMotion: true})
		slot.Children(func() {
			if barsAlpha > 0.01 {
				a.homePlayingBars(c, barsAlpha)
			}
			a.homePlayButton(c, ui.ButtonBase(c.Key("play")).Absolute().Top(0).Left(0), it, 32, hovered, ours, playing)
		})
	})
	if b.Clicked() {
		a.openItem(it)
	}
	return tint, hovered
}

// shelf shows a section's cards in an independently scrolling row.
func (a *app) shelf(c *ui.Context, s *spotify.HomeSection) {
	cols := a.columns(c, homeCardMin)
	width, _ := c.Size()
	cardWidth := max(float32(homeCardMin), (width-sidebarWidth-2*pagePad+24)/float32(cols))
	key := a.homeFacet + ":" + sectionKey(s)
	if a.homeShelves == nil {
		a.homeShelves = map[string]*ui.ScrollState{}
	}
	state := a.homeShelves[key]
	if state == nil {
		state = &ui.ScrollState{}
		a.homeShelves[key] = state
	}
	items := s.Items
	if all := a.sectionAll[sectionKey(s)]; len(all) > len(items) {
		items = all
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).Margin(26, 0, 6, 0).Children(func() {
		ui.Text(c, l10n.T(s.Title)).FontSize(22).FontWeight(700).LetterSpacing(-0.4).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if len(items) > cols {
			step := cardWidth * float32(max(1, cols-1))
			if iconButton(c.Key("left"), iconBack, 16, a.pal.muted, s.Title+l10n.T("：向左滑动")).Disabled(state.X <= 0).Clicked() {
				state.ScrollTo(max(0, state.X-step), 0, ui.Smooth)
			}
			if iconButton(c.Key("right"), iconForward, 16, a.pal.muted, s.Title+l10n.T("：向右滑动")).Disabled(state.X >= state.MaxX && state.MaxX > 0).Clicked() {
				state.ScrollTo(min(state.MaxX, state.X+step), 0, ui.Smooth)
			}
		}
		if max(s.Total, len(items)) > cols && link(c.Key("all"), l10n.T("显示全部"), 13, a.pal.muted, a.pal.text).Clicked() {
			a.goTo(route{page: pageSection, section: sectionKey(s)})
		}
	})
	ui.ScrollHorizontal(c.Key("shelf:"+key)).TrackScroll(state).Height(cardWidth+80).Margin(0, -12, 0, -12).AlignItems(ui.Start).Children(func() {
		for i := range items {
			ui.Column(c.Key(items[i].ID())).Width(cardWidth).Shrink(0).Children(func() {
				a.homeCard(c.Key("card"), &items[i])
			})
		}
	})
}

// withPlayedFrom returns sections with what Vinyl played from first in
// the recently played, as Spotify hears nothing of it: in Spotify's, or in
// one of its own first if Spotify's home has none.
func (a *app) withPlayedFrom(sections []spotify.HomeSection) []spotify.HomeSection {
	if len(a.playedFrom) == 0 {
		return sections
	}
	out := slices.Clone(sections)
	for i := range out {
		if s := &out[i]; s.Recent {
			s.Items = firstThen(a.playedFrom, s.Items)
			return out
		}
	}
	return append([]spotify.HomeSection{{Title: l10n.T("最近播放"), Recent: true, Total: len(a.playedFrom), Items: a.playedFrom}}, out...)
}

// firstThen returns front, then those of rest it lacks.
func firstThen(front, rest []spotify.HomeItem) []spotify.HomeItem {
	out := slices.Clone(front)
	for _, it := range rest {
		if !slices.ContainsFunc(out, func(o spotify.HomeItem) bool { return o.ID() == it.ID() }) {
			out = append(out, it)
		}
	}
	return out
}

// sectionKey names s for its page: its URI, or its title if it has none.
func sectionKey(s *spotify.HomeSection) string { return cmp.Or(s.URI, s.Title) }

// findSection returns the section of the home named key, of all of it or
// with a chip chosen.
func (a *app) findSection(key string) *spotify.HomeSection {
	all := [][]spotify.HomeSection{a.withPlayedFrom(a.homeSections)}
	for _, f := range homeFacets {
		all = append(all, a.facets[f.id])
	}
	for _, sections := range all {
		for i := range sections {
			if sectionKey(&sections[i]) == key {
				return &sections[i]
			}
		}
	}
	return nil
}

// loadSection loads all the cards of the section key, if Spotify lists
// them.
func (a *app) loadSection(key string) {
	if !strings.HasPrefix(key, "spotify:section:") || a.sectionAll[key] != nil {
		return
	}
	fetch(a, key, l10n.T("加载失败，请稍后再试"), func() ([]spotify.HomeItem, error) { return homeSectionItems(key) }, func(items []spotify.HomeItem) {
		if a.sectionAll == nil {
			a.sectionAll = map[string][]spotify.HomeItem{}
		}
		a.sectionAll[key] = items
	})
}

// sectionPage is all of a section's cards, as its "show all" opens them.
func (a *app) sectionPage(c *ui.Context) {
	s := a.findSection(a.route.section)
	if s == nil {
		a.centered(c, l10n.T("这一栏已经不在首页了"), nil)
		return
	}
	items := s.Items
	if all := a.sectionAll[a.route.section]; len(all) > len(items) {
		items = all
		if s.Recent {
			items = firstThen(a.playedFrom, all)
		}
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("section")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.heading(c, l10n.T(s.Title), "")
		ui.Grid(c).Columns(a.columns(c, homeCardMin)).GapY(6).Margin(0, -12, 0, -12).Children(func() {
			for i := range items {
				a.homeCard(c.Key(items[i].ID()), &items[i])
			}
		})
	})
}

// homeCard is a card of a section, as Spotify's: a cover, round for an
// artist, its name and a line or two about it; pointed at, its background
// lightens and an accent play/pause button rises over the cover.
func (a *app) homeCard(c *ui.Context, it *spotify.HomeItem) {
	p := a.pal
	name := itemName(it)
	// Justify(Start) resets ButtonBase's centering, which in a grid pushes
	// the cover down beside a taller card.
	card := ui.ButtonBase(c).Column().Gap(4).Padding(12).Radius(8).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	hovered := card.Hovered()
	ours, playing := a.itemPlayback(it)
	bg := p.text.Alpha(0)
	if hovered {
		bg = p.text.Alpha(0.06)
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 160 * time.Millisecond}))
	card.Children(func() {
		radius := float32(6)
		if it.Artist != nil {
			radius = 999
		}
		ui.Box(c).AspectRatio(1).Radius(radius).Margin(0, 0, 6, 0).Shadow(0, 8, 22, -8, p.cardShade).Children(func() {
			if it.List != nil && it.List.Liked() {
				likedArt(c, radius, 50)
			} else {
				a.coverFill(c, itemCover(it), 300, radius)
			}
			a.homePlayButton(c, ui.ButtonBase(c.Key("play")).Absolute().Bottom(8).Right(8), it, 46, hovered || playing, ours, playing)
		})
		ui.Text(c, name).FontSize(14).FontWeight(600).SingleLine()
		if note := a.itemNote(it, c.Now()); note != "" {
			ui.Text(c, note).FontSize(13).TextColor(p.muted).MaxLines(2).LineHeight(1.35)
		}
	})
	if card.Clicked() {
		a.openItem(it)
	}
}

// itemArt fills its parent with the cover of it, and returns the cover's
// color once it has loaded.
func (a *app) itemArt(c *ui.Context, it *spotify.HomeItem, px int, radius float32) ui.Color {
	if it.List != nil && it.List.Liked() {
		likedArt(c, radius, float32(px)/6)
		return ui.Hex("#5038a0")
	}
	url := itemCover(it)
	art := a.art.getTint(spotify.Sized(url, px))
	a.coverFillBitmap(c, bitmap(art), radius)
	if art != nil && !art.failed {
		return art.tint
	}
	return ui.Color{}
}

// likedArt is the cover of the liked songs, as Spotify's: a heart on violet
// fading to mint, the heart icon DIPs across.
func likedArt(c *ui.Context, radius, icon float32) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).Center().TextColor(ui.RGB(255, 255, 255)).
		LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
			{Color: ui.Hex("#450af5"), At: 0},
			{Color: ui.Hex("#c4efd9"), At: 1},
		}}).
		Children(func() { ui.Icon(c, iconHeartFill).Size(icon, icon) })
}

// homePlayingBars draws the four bottom-aligned accent equalizer bars on a
// playing home shortcut tile, throttled to homeBarsRate and still under Reduce
// Motion.
func (a *app) homePlayingBars(c *ui.Context, opacity float32) {
	color := a.pal.accent
	still := c.Preferences().ReduceMotion
	ui.Box(c).Size(16, 15).Opacity(clamp01(opacity)).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		if still {
			drawStaticBars(p, r, color)
			return
		}
		lv, live := a.pl.Levels()
		a.homeBars.step(p.Now(), lv, live)
		drawBottomBars(p, r, &a.homeBars, 4, color, 3)
		if live || a.homeBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrameRate(homeBarsRate)
		}
	})
}

// homePlayButton styles b as the accent circular play/pause button on a home
// tile or card: it rises into view as shown turns true and toggles playback
// when it is already active.
func (a *app) homePlayButton(c *ui.Context, b ui.Element, it *spotify.HomeItem, size float32, shown, ours, playing bool) {
	label := l10n.T("播放")
	if playing {
		label = l10n.T("暂停")
	}
	b.Size(size, size).Radius(999).Center().FocusRing(false).Label(label).TextColor(a.pal.onAccent).
		Shadow(0, 8, 16, -6, ui.RGBA(0, 0, 0, 0.35))
	fill := a.pal.accent
	pose := ui.Pose{Fade: 1, Scale: 0.9, Y: 6}
	if shown || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			fill = a.pal.accent.Mix(ui.RGB(255, 255, 255), 0.12)
			pose.Scale = 1.05
		}
	}
	b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { playPause(c, b, playing, size*0.42) })
	if b.Clicked() {
		if ours {
			a.pl.TogglePlay()
		} else {
			a.playItem(it)
		}
	}
}

func itemName(it *spotify.HomeItem) string {
	switch {
	case it.List != nil:
		return it.List.DisplayName()
	case it.Artist != nil:
		return it.Artist.Name
	case it.Episode != nil:
		return it.Episode.Name
	}
	return ""
}

func itemCover(it *spotify.HomeItem) string {
	switch {
	case it.List != nil:
		return it.List.Cover()
	case it.Artist != nil:
		return it.Artist.Avatar
	case it.Episode != nil:
		return it.Episode.Album.PicURL
	}
	return ""
}

// itemNote is the line under a card's name, as Spotify's: who made a list,
// or what it is about, and when an episode came out, and how long it is.
func (a *app) itemNote(it *spotify.HomeItem, now time.Time) string {
	switch {
	case it.Artist != nil:
		return l10n.T("艺人")
	case it.Episode != nil:
		var parts []string
		if day, err := time.ParseInLocation(time.DateOnly, cmp.Or(it.Released, it.Episode.Released), time.Local); err == nil {
			switch {
			case inCurrentWeek(day, now):
				parts = append(parts, weekday(day))
			case day.Year() == now.Year():
				parts = append(parts, shortDate(day, false))
			default:
				parts = append(parts, shortDate(day, true))
			}
		}
		if m := (it.Episode.Duration + 30000) / 60000; m >= 60 {
			parts = append(parts, fmt.Sprintf(l10n.T("%d 小时 %d 分钟"), m/60, m%60))
		} else if m > 0 {
			parts = append(parts, fmt.Sprintf(l10n.T("%d 分钟"), m))
		}
		return strings.Join(parts, " · ")
	case it.List != nil:
		pl := it.List
		switch {
		case pl.Liked():
			return l10n.T("歌单")
		case strings.HasPrefix(pl.ID, "spotify:playlist:") && strings.TrimSpace(pl.Description) != "":
			return strings.TrimSpace(pl.Description)
		}
		return cmp.Or(pl.DisplayNote(), pl.Creator.Nickname)
	}
	return ""
}

// openItem opens the page of what it stands for: an episode, its podcast's.
func (a *app) openItem(it *spotify.HomeItem) {
	switch {
	case it.List != nil:
		a.goTo(route{page: pagePlaylist, playlist: it.List.ID})
	case it.Artist != nil:
		a.openArtist(it.Artist.ID)
	case it.Episode != nil && it.Episode.Album.ID != "":
		a.goTo(route{page: pagePlaylist, playlist: it.Episode.Album.ID})
	}
}

// playItem plays what it stands for: an artist, their popular songs.
func (a *app) playItem(it *spotify.HomeItem) {
	switch {
	case it.List != nil:
		a.loadPlaylist(it.List.ID, true)
	case it.Artist != nil:
		a.playArtist(artistURI(it.Artist.ID))
	case it.Episode != nil:
		ep := it.Episode
		show := spotify.Playlist{ID: ep.Album.ID, Name: ep.Album.Name, CoverURL: ep.Album.PicURL}
		if len(ep.Artists) > 0 {
			show.Creator.Nickname = ep.Artists[0].Name
		}
		a.playFrom(spotify.HomeItem{List: &show}, []spotify.Track{*ep}, 0)
	}
}

// playArtist plays the popular songs of the artist uri, loading their page
// first if it has not.
func (a *app) playArtist(uri string) {
	if pg := a.artists[uri]; pg != nil {
		a.playFrom(spotify.HomeItem{Artist: &pg.ArtistCard}, pg.TopTracks, a.playStart(pg.TopTracks))
		return
	}
	go func() {
		pg, err := spotify.ArtistDetail(uri)
		a.post(func() {
			if err != nil {
				a.toast = l10n.T("艺人加载失败")
				return
			}
			a.artists[uri] = pg
			a.playFrom(spotify.HomeItem{Artist: &pg.ArtistCard}, pg.TopTracks, a.playStart(pg.TopTracks))
		})
	}()
}

// homeSkeleton stands in for the grid and the sections as they load.
func (a *app) homeSkeleton(c *ui.Context, s shimmer) {
	ui.Grid(c.Key("grid")).Columns(a.shortcutColumns(c)).Gap(8).Margin(0, 0, 8, 0).Children(func() {
		for i := range shortcutsMax {
			ui.Row(c.Key(i)).Height(56).Radius(6).Gap(12).AlignItems(ui.Center).Background(a.pal.text.Alpha(0.04)).Children(func() {
				s.bone(c, 6).Size(56, 56)
				s.text(c, 14, 1.3).WidthPercent(boneWidth(i) / 2)
			})
		}
	})
	a.shelvesSkeleton(c, s, 2)
}

// shelvesSkeleton stands in for n sections.
func (a *app) shelvesSkeleton(c *ui.Context, s shimmer, n int) {
	cols := a.columns(c, homeCardMin)
	for k := range n {
		ui.Column(c.Key(k)).Children(func() {
			s.text(c, 22, 1.3).WidthPercent(24).Margin(26, 0, 12, 0)
			ui.Grid(c).Columns(cols).Margin(0, -12, 0, -12).Children(func() {
				for i := range cols {
					ui.Column(c.Key(i)).Padding(12).Gap(8).Children(func() {
						s.bone(c, 6).AspectRatio(1)
						s.text(c, 14, 1.3).WidthPercent(70)
						s.text(c, 13, 1.35).WidthPercent(boneWidth(k*cols + i))
					})
				}
			})
		})
	}
}
