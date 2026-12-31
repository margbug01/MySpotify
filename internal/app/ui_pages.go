package app

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	w, _ := c.Size()
	return gridColumns(a.pageWidth(w)-2*pagePad, min)
}

// gridColumns fits cards and their 20 DIP gaps within the available width.
func gridColumns(width, minWidth float32) int {
	return max(2, int((width+20)/(minWidth+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

func (a *app) section(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

func weekday(t time.Time) string {
	return [...]string{l10n.T("星期日"), l10n.T("星期一"), l10n.T("星期二"), l10n.T("星期三"), l10n.T("星期四"), l10n.T("星期五"), l10n.T("星期六")}[t.Weekday()]
}

// inCurrentWeek reports whether day falls between the Monday of now's calendar
// week and today.
func inCurrentWeek(day, now time.Time) bool {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	return !day.Before(monday) && !day.After(today)
}

// episodeDate is a release date, as 2006-01-02, as an episode's row shows it:
// its weekday within this week, mm-dd within this year, yyyy-mm-dd before.
func episodeDate(released string, now time.Time) string {
	day, err := time.ParseInLocation(time.DateOnly, released, time.Local)
	if err != nil {
		return ""
	}
	if inCurrentWeek(day, now) {
		return weekday(day)
	}
	if day.Year() == now.Year() {
		return day.Format("01-02")
	}
	return day.Format(time.DateOnly)
}

func (a *app) chartsPage(c *ui.Context) {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("charts")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.heading(c, l10n.T("排行榜"), l10n.T("Spotify 官方榜单"))
		if loading {
			s := a.pageShimmer(c)
			a.chartCardsSkeleton(c, s)
			a.section(c, l10n.T("全部榜单"))
			a.playlistCardsSkeleton(c, s, a.columns(c, 150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(c, 260)))
		ui.Grid(c).Columns(cols).Gap(20).Children(func() {
			for i := range official {
				a.chartCard(c.Key(official[i].ID), &official[i])
			}
		})
		if len(a.charts) > 4 {
			a.section(c, l10n.T("全部榜单"))
			rest := a.charts[4:]
			ui.Grid(c).Columns(a.columns(c, 150)).GapX(20).GapY(28).Children(func() {
				for i := range rest {
					a.playlistCard(c.Key(rest[i].ID), &rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(c *ui.Context, pl *spotify.Playlist) {
	p := a.pal
	// Justify(Start) resets ButtonBase's centering, which in a grid pushes
	// the cover down beside a taller card.
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(pl.DisplayName())
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			a.listArt(c, pl, 400, 10)
			a.coverPlayButton(c, pl.ID, hovered)
		})
		ui.Text(c, pl.DisplayName()).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		if note := cmp.Or(pl.DisplayNote(), pl.Creator.Nickname); note != "" {
			ui.Text(c, note).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
		}
	})
	if card.Clicked() {
		a.goTo(route{page: pagePlaylist, playlist: pl.ID})
	}
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	bmp := bitmap(a.art.get(spotify.Sized(url, px), false))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// listArt fills its parent with pl's cover, the liked songs' drawn as
// everywhere else.
func (a *app) listArt(c *ui.Context, pl *spotify.Playlist, px int, radius float32) {
	if pl.Liked() {
		likedArt(c, radius, float32(px)/6)
		return
	}
	a.coverFill(c, pl.Cover(), px, radius)
}

// coverPlayButton plays or pauses a playlist from its card, without opening it.
func (a *app) coverPlayButton(c *ui.Context, id string, shown bool) {
	ours, playing := a.sourcePlayback(id)
	label := l10n.T("播放")
	if playing {
		label = l10n.T("暂停")
	}
	b := ui.ButtonBase(c.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(999).Center().
		Background(a.pal.accent).TextColor(a.pal.onAccent).Label(label).FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	if shown || playing || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { playPause(c, b, playing, 15) })
	if b.Clicked() {
		if ours {
			a.pl.TogglePlay()
		} else {
			a.loadPlaylist(id, true)
		}
	}
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(c *ui.Context, pl *spotify.Playlist) {
	p := a.pal
	card := ui.ButtonBase(c).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(pl.DisplayName())
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
	card.Children(func() {
		ui.Box(c).Size(84, 84).Radius(9).Shadow(0, 3, 10, -2, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 200, 9)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, pl.DisplayName()).FontSize(14).FontWeight(700).SingleLine()
			for i, line := range pl.Preview {
				ui.Row(c).Gap(7).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(12).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.muted)
					ui.RichText(c,
						ui.Span{Text: line.First, Weight: 500},
						ui.Span{Text: "  " + line.Second, Color: p.muted},
					).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
	if card.Clicked() {
		a.open(route{page: pagePlaylist, playlist: pl.ID})
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.playlist
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	// The filter's matches, in the order sorted, as the indexes in the
	// playlist they sit at, so that the rows keep the positions they have
	// there; nil leaves the playlist whole, as when the filter holds
	// nothing and the sort is off.
	orig := a.sortedOrder(pl.Tracks, filterTracks(pl.Tracks, a.plFilter))
	var footer func(c *ui.Context)
	if orig != nil && len(orig) == 0 {
		footer = func(c *ui.Context) {
			ui.Column(c).Padding(20, 12, 0, 12).Children(func() {
				ui.Text(c, l10n.T("没有匹配的歌曲")).TextColor(a.pal.muted).FontSize(13)
			})
		}
	}
	a.trackRows(c, pl.Tracks, false, func(c *ui.Context) { a.playlistHeader(c, pl, orig) }, footer, orig)
}

func (a *app) playlistHeader(c *ui.Context, pl *spotify.Playlist, orig []int) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.listArt(c, pl, 600, 14)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			kind, countKey := l10n.T("歌单"), "songCount"
			switch {
			case strings.HasPrefix(pl.ID, "spotify:album:"):
				kind = l10n.T("专辑")
			case strings.HasPrefix(pl.ID, "spotify:show:"):
				kind, countKey = l10n.T("播客"), "episodeCount"
			}
			ui.Text(c, kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.DisplayName()).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if len(pl.Artists) > 0 {
					a.artistLinks(c.Key("by"), pl.Artists, 13, p.muted, p.text)
					ui.Text(c, " · ").FontSize(13).TextColor(p.muted)
				} else if pl.Owner != "" {
					if link(c.Key("owner"), pl.Creator.Nickname, 13, p.muted, p.text).Clicked() {
						a.goTo(route{page: pageUser, user: pl.Owner})
					}
					ui.Text(c, " · ").FontSize(13).TextColor(p.muted).Shrink(0)
				} else if pl.Creator.Nickname != "" {
					ui.Text(c, pl.Creator.Nickname+" · ").FontSize(13).TextColor(p.muted)
				}
				n := len(pl.Tracks)
				if countKey == "episodeCount" {
					// The latest episodes list; the podcast has them all.
					n = max(n, pl.TrackCount)
				}
				ui.Text(c, l10n.Count(countKey, n)).FontSize(13).TextColor(p.muted).Shrink(0)
			})
			if d := strings.TrimSpace(pl.Description); d != "" {
				ui.Text(c, strings.ReplaceAll(d, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			// It wraps where the window is too narrow for the filter's field
			// beside the pills, which the field covered.
			ui.Row(c).Wrap().Gap(10).Margin(10, 0, 0, 0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				// The pills play the playlist or just the matches of a filter.
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					list := pl.Tracks
					if orig != nil {
						list = tracksAt(pl.Tracks, orig)
					}
					ours, playing := a.playlistViewPlayback(pl.ID)
					if playPillButton(c.Key("play"), playing, p.accent, p.onAccent).Clicked() {
						if ours {
							a.pl.TogglePlay()
						} else {
							a.playPlaylistFrom(pl, list, a.playStart(list))
						}
					}
					a.shuffleSwitch(c)
					if a.profile != nil && !pl.Liked() && a.editable(pl.ID) == nil {
						icon, label := iconPlus, l10n.T("收藏")
						if a.isSaved(pl.ID) {
							icon, label = iconCheck, l10n.T("已收藏")
						}
						if pillButton(c.Key("save"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
							a.toggleSaved(pl)
						}
					}
					if mine := a.editable(pl.ID); mine != nil {
						more := iconButton(c.Key("more"), iconMore, 18, p.muted, l10n.T("更多"))
						more.Menu(func(m *ui.Menu) {
							if m.Item(l10n.T("重命名…")).Chosen() {
								a.startRename(mine)
							}
							m.Separator()
							if m.Item(l10n.T("删除歌单…")).Chosen() {
								a.confirmDelete(mine)
							}
						})
					}
				})
				// The sort and the filter are the row's last: quiet icons as
				// high as the pills beside it.
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					a.sortButton(c, pl)
					// The filter is the row's last: a quiet icon as high as the
					// pills beside it, which opens its field in place. Left
					// empty, the field closes as the focus leaves it, the row
					// going back to its icon.
					if a.filterable(pl) {
						if a.filterOpen {
							if c.FocusWithin(a.filterBox) {
								a.filterHadFocus = true
							} else if a.filterHadFocus && a.plFilter == "" {
								a.filterOpen, a.filterHadFocus = false, false
							}
						}
						if !a.filterOpen {
							if iconButton(c.Key("filter"), iconSearch, 18, p.muted, l10n.T("筛选")).Clicked() {
								a.filterOpen = true
								a.filterBox.Focus(c)
							}
						} else {
							ui.SearchField(c.Key("filterbox"), &a.plFilter).
								Label(l10n.T("筛选")).
								Placeholder(l10n.T("筛选")).Bind(&a.filterBox).
								Radius(999).Height(32).Padding(6, 14, 6, 14).
								Width(200).Shrink(1).MinWidth(86)
						}
					}
				})
			})
		})
	})
}

// sortKey is what a playlist's songs are put in order by.
type sortKey int

const (
	sortNone   sortKey = iota // the order Spotify lists them in
	sortTitle                 // by song name
	sortArtist                // by the first artist's name
	sortAlbum                 // by album name
	sortLength                // by how long they play
)

// sortKeys are the ways to sort, as the menu lists them.
var sortKeys = []struct {
	key   sortKey
	label string
}{
	{sortNone, "原顺序"},
	{sortTitle, "歌名"},
	{sortArtist, "歌手"},
	{sortAlbum, "专辑"},
	{sortLength, "时长"},
}

// sortButton opens the menu to put the songs of pl in order. It only
// changes how the page lists them: the playlist keeps its own order, which
// the songs' numbers go on showing. Albums and podcasts have an order of
// their own, which Spotify's client does not sort either: only playlists
// and the liked songs get it.
func (a *app) sortButton(c *ui.Context, pl *spotify.Playlist) {
	if len(pl.Tracks) < 2 || strings.HasPrefix(pl.ID, "spotify:album:") || strings.HasPrefix(pl.ID, "spotify:show:") {
		return
	}
	color := a.pal.muted
	if a.plSort != sortNone {
		color = a.pal.accent
	}
	b := iconButton(c.Key("sort"), iconSort, 18, color, l10n.T("排序"))
	b.Menu(func(m *ui.Menu) {
		for _, o := range sortKeys {
			if m.Item(l10n.T(o.label)).Radio(a.plSort == o.key).Chosen() {
				a.plSort = o.key
				if o.key == sortNone {
					a.plDesc = false
				}
			}
		}
		m.Separator()
		if m.Item(l10n.T("倒序")).Checked(a.plDesc).Disabled(a.plSort == sortNone).Chosen() {
			a.plDesc = !a.plDesc
		}
	})
}

// sortCache keeps the order worked out for a playlist, while the playlist,
// the filter and the sort stay as they were: a long list is not sorted
// again with every frame.
type sortCache struct {
	of  sortedOf
	out []int
}

// sortedOf is what an order was worked out for.
type sortedOf struct {
	first  *spotify.Track
	n      int
	filter string
	by     sortKey
	desc   bool
}

// sortedOrder puts the tracks in the order the sort asks, among the matches
// of the filter, orig, which nil makes all of them. With no sort it returns
// orig itself.
func (a *app) sortedOrder(tracks []spotify.Track, orig []int) []int {
	if a.plSort == sortNone || len(tracks) < 2 || (orig != nil && len(orig) < 2) {
		return orig
	}
	of := sortedOf{&tracks[0], len(tracks), a.plFilter, a.plSort, a.plDesc}
	if a.plOrder.out == nil || a.plOrder.of != of {
		a.plOrder = sortCache{of, sortTracks(tracks, orig, a.plSort, a.plDesc)}
	}
	return a.plOrder.out
}

// sortTracks returns the indexes of the tracks orig keeps, nil for all of
// them, in the order by asks, last first if desc. Songs that tie stay in the
// order they are listed in.
func sortTracks(tracks []spotify.Track, orig []int, by sortKey, desc bool) []int {
	if orig == nil {
		orig = make([]int, len(tracks))
		for i := range orig {
			orig[i] = i
		}
	} else {
		orig = slices.Clone(orig)
	}
	slices.SortStableFunc(orig, func(x, y int) int {
		tx, ty := &tracks[x], &tracks[y]
		var c int
		switch by {
		case sortTitle:
			c = foldCompare(tx.Name, ty.Name)
		case sortArtist:
			c = foldCompare(firstArtist(tx), firstArtist(ty))
		case sortAlbum:
			c = foldCompare(tx.Album.Name, ty.Album.Name)
		case sortLength:
			c = cmp.Compare(tx.Duration, ty.Duration)
		}
		if desc {
			return -c
		}
		return c
	})
	return orig
}

// firstArtist is the name of the track's first artist, empty with none.
func firstArtist(t *spotify.Track) string {
	if len(t.Artists) == 0 {
		return ""
	}
	return t.Artists[0].Name
}

// foldCompare orders x and y, case aside. Both fold as their runes pass,
// without a copy.
func foldCompare(x, y string) int {
	for x != "" && y != "" {
		rx, nx := utf8.DecodeRuneInString(x)
		ry, ny := utf8.DecodeRuneInString(y)
		if rx, ry = unicode.ToLower(rx), unicode.ToLower(ry); rx != ry {
			return cmp.Compare(rx, ry)
		}
		x, y = x[nx:], y[ny:]
	}
	return cmp.Compare(len(x), len(y))
}

// filterMinTracks is the length from which a list is worth filtering: a
// screenful and more, where finding a song by name pays.
const filterMinTracks = 12

func (a *app) searchPage(c *ui.Context) {
	if len(a.results) == 0 && a.searching {
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) {
			a.heading(c, "“"+a.searched+"”", l10n.T("搜索"))
		})
		return
	}
	if len(a.results) == 0 {
		msg := a.searchErr
		if msg == "" {
			msg = l10n.T("没有找到相关歌曲")
		}
		top, bottom := a.insets(c)
		ui.Column(c).Grow(1).Padding(top+pageGap, pagePad, bottom, pagePad).Children(func() {
			a.heading(c, "“"+a.searched+"”", l10n.T("搜索"))
			a.centered(c, msg, nil)
		})
		return
	}
	// The artists first, then the songs, the most relevant few of them
	// unless asked for all, then a row of albums, playlists and podcasts.
	// Clicking a song plays that single track.
	songs := a.results
	if !a.songsOpen {
		songs = songs[:min(len(songs), searchSongs)]
	}
	title := func(s string) {
		ui.Text(c, s).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(4, 0, 14, 0)
	}
	var footer func(c *ui.Context)
	if len(a.foundAlbums)+len(a.foundLists)+len(a.foundShows) > 0 {
		footer = func(c *ui.Context) {
			// A row of each, the best: the rest a search more precise finds.
			cols := a.columns(c, 150)
			ui.Column(c).PaddingX(12).Margin(30, 0, 0, 0).Children(func() {
				for _, s := range []struct {
					name  string
					lists []spotify.Playlist
				}{{l10n.T("专辑"), a.foundAlbums}, {l10n.T("歌单"), a.foundLists}, {l10n.T("播客"), a.foundShows}} {
					if len(s.lists) == 0 {
						continue
					}
					title(s.name)
					ui.Grid(c.Key(s.name)).Columns(cols).GapX(20).Margin(0, 0, 26, 0).Children(func() {
						for i := range s.lists[:min(len(s.lists), cols)] {
							a.playlistCard(c.Key(s.lists[i].ID), &s.lists[i])
						}
					})
				}
			})
		}
	}
	a.trackRows(c, songs, true, func(c *ui.Context) {
		a.heading(c, "“"+a.searched+"”", l10n.T("搜索"))
		ui.Column(c).PaddingX(12).Margin(0, 0, 8, 0).Children(func() {
			if len(a.found) > 0 {
				title(l10n.T("艺人"))
				a.artistRow(c, a.found)
				ui.Box(c).Height(26)
			}
			ui.Row(c).AlignItems(ui.Center).Margin(4, 0, 6, 0).Children(func() {
				ui.Text(c, l10n.T("歌曲")).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Grow(1)
				if len(a.results) > searchSongs {
					label := l10n.T("显示全部")
					if a.songsOpen {
						label = l10n.T("收起")
					}
					if ui.Button(c.Key("songs"), label).Clicked() {
						a.songsOpen = !a.songsOpen
					}
				}
			})
		})
	}, footer, nil)
}

// searchSongs is how many songs a search lists until asked for all of them.
const searchSongs = 10

// Both lists can grow after playback starts. Match the original queue
// against playable rows only and map its position back to the day.
func dayQueueRow(queue, tracks []spotify.Track, n, pos int) int {
	if pos < 0 || pos >= n || n > len(queue) || n > len(tracks) {
		return -1
	}
	row, at := -1, 0
	for i := range tracks {
		tr := &tracks[i]
		if tr.ID == "" || !tr.Playable() {
			continue
		}
		if tr.ID != queue[at].ID {
			return -1
		}
		if at == pos {
			row = i
		}
		at++
		if at == n {
			return row
		}
	}
	return -1
}

// PlayOrder indexes the original queue even after shuffling or queuing a song.
// From another source only a song heard once identifies a particular row.
func (a *app) playingDayRow(tracks []spotify.Track, id string) int {
	if n := a.playSource.dayLen; n > 0 && a.playSource.day == a.route.day && a.playSource.unassigned == a.route.unassigned {
		order, pos := a.pl.PlayOrder()
		if pos >= 0 && pos < len(order) {
			if row := dayQueueRow(a.pl.Queue(), tracks, n, order[pos]); row >= 0 {
				return row
			}
		}
	}
	row := -1
	for i := range tracks {
		if tracks[i].ID == id {
			if row >= 0 {
				return -1
			}
			row = i
		}
	}
	return row
}

// trackRows lists tracks under a header, and over a footer if any, which
// scroll with them; a click plays the list from the track clicked. A filter
// passes orig, the indexes of its matches: the rows show those tracks only,
// numbered by where they sit in the list, and a click plays the matches from
// the track clicked, as the playlist's play button plays them all.
func (a *app) trackRows(c *ui.Context, tracks []spotify.Track, covers bool, header, footer func(c *ui.Context), orig []int) {
	p := a.pal
	shown := func() []spotify.Track {
		if orig == nil {
			return tracks
		}
		return tracksAt(tracks, orig)
	}
	cur := a.pl.Current()
	day := a.dayAt(a.route)
	byDay := day != nil
	dayRow := -1
	if byDay && cur != nil {
		dayRow = a.playingDayRow(tracks, cur.ID)
	}
	w, _ := c.Size()
	wide := a.pageWidth(w) > 820
	pad := float32(pagePad - 12)
	if a.route.page == pageStats && a.route.day.IsZero() {
		pad = (a.pageWidth(w)-a.statsWidth(w))/2 - 12
	}
	top, bottom := a.insets(c)
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	// The playlist the tracks are listed in, if any, which they can be
	// taken out of.
	var pid string
	if a.route.page == pagePlaylist {
		pid = a.route.playlist
	}
	isShow := strings.HasPrefix(pid, "spotify:show:")
	// The songs of the listener's own playlist are dragged to where they
	// should be, when nothing narrows or sorts the list: its rows are then
	// the playlist's, in its order.
	a.trackList.Reorder = nil
	if pid != "" && orig == nil && a.editable(pid) != nil {
		a.trackList.Reorder = func(rows []int, to int) { a.moveTracks(pid, a.chosenRows(tracks, rows), to) }
	}
	timeWidth := float32(44)
	if isShow {
		timeWidth = 148
	}
	// The header, footer and end mark follow the rows the filter leaves.
	rows := len(tracks)
	if orig != nil {
		rows = len(orig)
	}
	n := rows + 1
	if footer != nil {
		n++
	}
	// The keys of the rows shown, in order, for choosing a run of them or
	// all: made then only, not every frame.
	keys := func() []string {
		keys := make([]string, 0, rows)
		for i := range rows {
			at := i
			if orig != nil {
				at = orig[i]
			}
			if !byDay || tracks[at].ID != "" {
				keys = append(keys, chosenKey(&tracks[at], at))
			}
		}
		return keys
	}
	a.chooseKeys(c, keys)
	ui.List(c.Key(a.route), &a.trackList, n, func(i int) {
		if i == 0 {
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows+1 {
			ui.Column(c).Children(func() {
				footer(c)
				a.endMark(c)
			})
			return
		}
		if i == rows && footer == nil {
			defer a.endMark(c)
		}
		i--
		// Filtered, the row shows the track sitting where orig says, which
		// its number keeps: it reads as where it is in the list, however
		// few the matches are.
		at := i
		if orig != nil {
			at = orig[i]
		}
		tr := &tracks[at]
		if byDay && tr.ID == "" {
			a.unavailableListen(c, at, tr, day)
			return
		}
		playing := cur != nil && cur.ID == tr.ID && (!byDay || at == dayRow)
		key := chosenKey(tr, at)
		chosen := a.chosen.Has(key)
		row := ui.ButtonBase(c.Key(tr.ID)).Height(54).PaddingX(12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
			ContextMenu(a.rowItems(tracks, pid, at, key))
		hovered := row.Hovered()
		bg := ui.Transparent
		switch {
		case chosen:
			bg = p.accent.Alpha(0.16)
		case playing:
			bg = p.accent.Alpha(0.09)
		case hovered:
			bg = p.hover
		}
		row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
		if !tr.Playable() {
			row.Opacity(0.42)
		}
		row.Children(func() {
			ui.Box(c).Width(26).Center().Children(func() {
				switch {
				case playing:
					a.nowPlayingBars(c)
				case hovered && tr.Playable():
					ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
				default:
					ui.Textf(c, "%d", at+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
				}
			})
			if covers {
				a.cover(c, tr.Album.PicURL, 96, 38, 6)
			}
			ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
				name := p.text
				if playing {
					name = p.accent
				}
				ui.Text(c, tr.Name).FontWeight(500).TextColor(name).FontSize(14).SingleLine()
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if !tr.Playable() {
						ui.Text(c, l10n.T("不可播放")).FontSize(9).FontWeight(800).TextColor(p.accent).Padding(0, 4).Radius(3).Border(1, p.accent.Alpha(0.6))
					} else if tr.Video && a.mvTag(c.Key("mv"), tr).Clicked() {
						if byDay && !a.canPlay() {
							return
						}
						if byDay && (!playing || a.playSource.day != a.route.day || a.playSource.unassigned != a.route.unassigned) {
							// Two plays of the same video have different next songs.
							a.pl.VideoNext()
							a.playDay(tracks, at)
							a.nowPlaying = true
						} else if a.route.page == pageSearch {
							a.playMVContext(spotify.HomeItem{}, trackContextURI(tr), []spotify.Track{*tr}, 0)
						} else {
							a.playMV(a.routeItem(), shown(), i)
						}
					}
					day.dateBasis(c, at, p.muted)
					a.artistLinks(c.Key("by"), tr.Artists, 12.5, p.muted, p.text)
				})
			})
			if wide {
				ui.Row(c).Grow(2).Basis(0).MinWidth(0).Children(func() {
					if tr.Album.ID == "" {
						ui.Text(c, tr.Album.Name).FontSize(12.5).TextColor(p.muted).SingleLine()
					} else if link(c.Key("album"), tr.Album.Name, 12.5, p.muted, p.text).Clicked() {
						a.goTo(route{page: pagePlaylist, playlist: tr.Album.ID})
					}
				})
			}
			// A liked song's heart shows; the others' as the pointer is on them.
			ui.Box(c).Size(32, 32).Center().Children(func() {
				if a.liked[libraryID(tr)] || hovered {
					a.likeButton(c.Key("like"), tr, 15, p.muted)
				}
			})
			ui.Row(c).Width(timeWidth).Gap(6).AlignItems(ui.Center).Justify(ui.End).Shrink(0).Children(func() {
				if isShow && tr.Episode {
					if date := episodeDate(tr.Released, c.Now()); date != "" {
						ui.Text(c, date).FontSize(12.5).FontFeatures("tnum").TextColor(p.faint)
						ui.Text(c, "·").FontSize(12.5).TextColor(p.accent)
					}
				}
				if a.route.page != pageStats || tr.Duration > 0 {
					ui.Text(c, clock(tr.Length())).FontSize(12.5).FontFeatures("tnum").TextColor(p.faint)
				}
			})
		})
		if row.Clicked() && a.pick(row.ClickModifiers(), key, keys) && tr.Playable() {
			if byDay {
				a.playDay(tracks, at)
				return
			}
			switch a.route.page {
			case pageStats:
				a.playContext("", shown(), i, spotify.HomeItem{}, "history", "track")
				return
			case pagePlaylist:
				if pl := a.playlists[a.route.playlist]; pl != nil {
					a.playPlaylistSelection(pl, shown(), i, "track")
					return
				}
			case pageSearch:
				a.playFromContext(spotify.HomeItem{}, trackContextURI(tr), []spotify.Track{*tr}, 0, "track")
				return
			}
			from := a.routeItem()
			a.playFromContext(from, itemContextURI(from), shown(), i, "track")
		}
	}).Grow(1).Padding(top+pageGap, pad, bottom+32, pad).ScrollbarInsets(top, 0, bottom, 0)
}

// filterTracks returns the indexes of the tracks the query's words all
// match, a word matching a track's name, an artist or its album where it
// shows there whole, case aside: a subsequence, as a fuzzy finder reads a
// word, let "love" match "Lose Over Everything", and most of a long list in
// Latin letters with it. Words of their own do what skipping did: "叶 美"
// finds 叶惠美. Empty of words,
// it leaves the playlist whole, as nil; a query with no matches keeps an
// empty but non-nil set, so the two never read as one another.
func filterTracks(tracks []spotify.Track, query string) []int {
	words := strings.Fields(query)
	if len(words) == 0 {
		return nil
	}
	// The words fold once here, and the tracks fold as their runes pass,
	// so the filter, which runs every frame, allocates nothing per track.
	terms := make([][]rune, len(words))
	for i, w := range words {
		terms[i] = []rune(w)
		for j, r := range terms[i] {
			terms[i][j] = unicode.ToLower(r)
		}
	}
	out := make([]int, 0)
	for i := range tracks {
		tr := &tracks[i]
		matched := true
		for _, t := range terms {
			hit := containsFold(tr.Name, t) || containsFold(tr.Album.Name, t)
			for j := 0; j < len(tr.Artists) && !hit; j++ {
				hit = containsFold(tr.Artists[j].Name, t)
			}
			if !hit {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, i)
		}
	}
	return out
}

// containsFold reports whether term, folded, shows in s as a run, case
// aside. s folds as its runes pass, without a copy of it. Term is never
// empty, the words of a query being all that Fields lets through.
func containsFold(s string, term []rune) bool {
	for start := range s {
		j := 0
		for _, r := range s[start:] {
			if unicode.ToLower(r) != term[j] {
				break
			}
			if j++; j == len(term) {
				return true
			}
		}
	}
	return false
}

// tracksAt gathers the tracks sitting at the indexes orig keeps, in the
// order they are listed in, which the filter's matches keep of the playlist.
func tracksAt(tracks []spotify.Track, orig []int) []spotify.Track {
	out := make([]spotify.Track, len(orig))
	for j, i := range orig {
		out[j] = tracks[i]
	}
	return out
}

// rowItems is the menu of the song at the place at of tracks, listed in the
// playlist pid and keyed key: that of the songs chosen, if it is one of
// several (chosenItems), else the song's own (songItems), and, where the
// songs can be dragged, moving it up or down. A song not chosen is the one
// the menu is for: the choice is over.
func (a *app) rowItems(tracks []spotify.Track, pid string, at int, key string) func(m *ui.Menu) {
	tr, n := &tracks[at], len(tracks)
	history := a.route.page == pageStats
	day := !a.route.day.IsZero()
	var account string
	if history {
		account = a.historyAccount()
	}
	items := func(m *ui.Menu) { a.buildSongItems(nativeMenu(m), tr, pid, account) }
	return func(m *ui.Menu) {
		if history && (account != a.historyAccount() || day && account == "") {
			return
		}
		if a.chosen.Has(key) && a.chosen.Len() > 1 {
			a.chosenItems(a.chosenSongs(tracks), pid, account)(m)
			return
		}
		a.chosen.Clear()
		if a.trackList.Reorder == nil {
			items(m)
			return
		}
		if at > 0 && m.Item(l10n.T("上移")).Chosen() {
			a.moveTracks(pid, []int{at + 1}, at)
		}
		if at+1 < n && m.Item(l10n.T("下移")).Chosen() {
			a.moveTracks(pid, []int{at + 1}, at+3)
		}
		if at > 0 || at+1 < n {
			m.Separator()
		}
		items(m)
	}
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
