package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// menuBuilder is the subset of ui.Menu used by songItems and playlistItems,
// shared by the native menu and Now Playing's Liquid Glass menu.
type menuBuilder struct {
	item      func(label string) bool
	separator func()
	submenu   func(label string, fn func(menuBuilder))
}

func nativeMenu(m *ui.Menu) menuBuilder {
	return menuBuilder{
		item:      func(label string) bool { return m.Item(label).Chosen() },
		separator: m.Separator,
		submenu: func(label string, fn func(menuBuilder)) {
			m.Submenu(label, func(sub *ui.Menu) { fn(nativeMenu(sub)) })
		},
	}
}

type glassMenuKey struct {
	sub   bool
	label string
	dup   int
}

func newGlassMenuBuilder(c *ui.Context, m ui.MenuParts, tint ui.Color, panel ui.Element, submenu bool) menuBuilder {
	panel.Padding(6).Gap(2).Radius(16).Material(nowPlayingGlass(tint)).TextColor(npGlassText)
	if submenu {
		panel.MinWidth(180).MaxWidth(260).Margin(-6, 0, 0, 4).
			Transition(ui.ElementTransition{Duration: 140 * time.Millisecond, Enter: &ui.Motion{Scale: 0.96}})
	} else {
		panel.MinWidth(216).MaxWidth(280).Margin(6, 0, 0, 0).Label(l10n.T("更多")).
			Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Enter: &ui.Motion{Scale: 0.96}})
	}
	var hasItem, needSep bool
	seen := map[string]int{}
	nextKey := func(sub bool, label string) glassMenuKey {
		dup := seen[label]
		seen[label] = dup + 1
		return glassMenuKey{sub: sub, label: label, dup: dup}
	}
	flushSep := func() {
		if needSep {
			ui.Divider(c).Background(npGlassDivider).Margin(4, 6).Shrink(0)
			needSep = false
		}
	}
	styleRow := func(row ui.Element, label string, isSub bool) {
		row.Label(label).Padding(7, 10).Radius(8).AlignItems(ui.Center).Gap(8).Shrink(0)
		bg := ui.Transparent
		if row.Highlighted() {
			bg = npGlassHover
		}
		row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
		row.Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(npGlassText).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			if isSub {
				ui.Icon(c, iconForward).Size(13, 13).TextColor(npGlassMuted).Shrink(0)
			}
		})
	}
	return menuBuilder{
		separator: func() {
			if hasItem {
				needSep = true
			}
		},
		item: func(label string) bool {
			flushSep()
			hasItem = true
			c.Key(nextKey(false, label))
			row := m.Item()
			styleRow(row, label, false)
			return row.Clicked()
		},
		submenu: func(label string, fn func(menuBuilder)) {
			flushSep()
			hasItem = true
			c.Key(nextKey(true, label))
			row := m.SubmenuItem()
			styleRow(row, label, true)
			m.Submenu(row, func(subPanel ui.Element) {
				fn(newGlassMenuBuilder(c, m, tint, subPanel, true))
			})
		},
	}
}

// songMenu is three dots that open the menu of tr.
func (a *app) songMenu(c *ui.Context, tr *spotify.Track, size float32, color ui.Color) ui.Element {
	b := iconButton(c, iconMore, size, color, l10n.T("更多"))
	b.Menu(a.songItems(tr, ""))
	return b
}

// nowPlayingSongMenu opens the song's menu in Now Playing over a dark Liquid
// Glass surface matching the Connect device popover.
func (a *app) nowPlayingSongMenu(c *ui.Context, tr *spotify.Track, size float32, color, tint ui.Color) ui.Element {
	// Keep Now Playing's Liquid Glass dark in light mode while preserving appFont.
	wrap := ui.Themed(c, nowPlayingDarkTheme()).Background(ui.Transparent)
	wrap.Children(func() {
		m := ui.MenuBase(c.Key("np-song-menu"), &a.npSongMenuOpen)
		styleRoundButton(m.Trigger, size, color, l10n.T("更多"), m.Open()).FocusRing(false).
			Children(func() { ui.Icon(c, iconMore).Size(size, size) })
		m.Popup(func(panel ui.Element) {
			a.buildSongItems(newGlassMenuBuilder(c, m, tint, panel, false), tr, "", "")
		})
	})
	return wrap
}

// songItems builds the menu of what can be done with tr, behind its dots
// or a right click on its row: playing it next or queueing it; copying its
// title, its title with its artists, the link to its page or, while it
// plays, its lyrics; going to its artists or album; and, signed in, adding
// it to a playlist or taking it out of pid, the playlist it is listed in,
// if set.
func (a *app) songItems(tr *spotify.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		a.buildSongItems(nativeMenu(m), tr, pid, "")
	}
}

func (a *app) buildSongItems(b menuBuilder, tr *spotify.Track, pid, account string) {
	if tr.Playable() {
		// With nothing playing, either plays it: no toast needed. Nor
		// when Spotify Connect could not take it and said why, such as
		// while it reconnects: saying it was queued hid that it was not.
		queued := a.pl.Current() != nil
		if b.item(l10n.T("下一首播放")) {
			a.pl.QueueTrack(*tr, true, account)
			if queued && a.toast == "" {
				a.toast = l10n.T("将在下一首播放")
			}
		}
		if b.item(l10n.T("添加到待播清单")) {
			switch {
			case !a.pl.QueueTrack(*tr, false, account):
				a.toast = l10n.T("歌曲已在待播清单中")
			case queued && a.toast == "":
				a.toast = l10n.T("已添加到待播清单")
			}
		}
		if !tr.Episode && b.item(l10n.T("开启电台")) {
			a.startRadio(tr.URI(), tr.Name)
		}
		b.separator()
	}
	if b.item(l10n.T("复制歌名")) {
		copyText(tr.Name)
	}
	if b.item(l10n.T("复制歌名和歌手")) {
		copyText(tr.Name + " - " + tr.ArtistNames())
	}
	b.separator()
	if b.item(l10n.T("复制链接")) {
		copyText(tr.URL())
	}
	// The lyrics are the playing song's alone: only it has them loaded.
	if cur := a.pl.Current(); cur != nil && cur.ID == tr.ID {
		if lines, _ := a.pl.Lyrics(); len(lines) > 0 {
			name := "复制歌词"
			if tr.Episode {
				name = "复制字幕"
			}
			if b.item(l10n.T(name)) {
				copyText(lyricsText(lines))
			}
		}
	}
	b.separator()
	if here := (route{page: pageTrack, track: tr.ID}); !tr.Episode && a.route != here && b.item(l10n.T("查看歌曲")) {
		a.goTo(here)
	}
	if !tr.Episode && tr.ID != "" && b.item(l10n.T("查看制作人员")) {
		a.showCredits(tr)
	}
	for _, ar := range tr.Artists {
		if ar.ID != "" && b.item(l10n.T("查看歌手：")+ar.Name) {
			a.openArtist(ar.ID)
		}
	}
	album := l10n.T("查看专辑：")
	if tr.Episode {
		album = l10n.T("查看播客：")
	}
	if tr.Album.ID != "" && a.route != (route{page: pagePlaylist, playlist: tr.Album.ID}) && b.item(album+tr.Album.Name) {
		a.goTo(route{page: pagePlaylist, playlist: tr.Album.ID})
	}
	a.buildPlaylistItems(b, []spotify.Track{*tr}, pid)
}

// lyricsText is the lyrics as the lyrics pane shows them, in plain text: a
// line to a line with its translation under it, no times, and the pauses
// between stanzas kept as one blank line each.
func lyricsText(lines []lyrics.Line) string {
	var b strings.Builder
	blank := false
	for _, l := range lines {
		t := strings.TrimSpace(l.Text)
		if t == "" {
			blank = b.Len() > 0
			continue
		}
		if blank {
			b.WriteString("\n")
			blank = false
		}
		b.WriteString(t)
		b.WriteString("\n")
		if tl := strings.TrimSpace(l.Translation); tl != "" {
			b.WriteString(tl)
			b.WriteString("\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}
