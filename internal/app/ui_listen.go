package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// listenPage recognizes the song playing: a button that listens for 12
// seconds, from what the computer plays or the microphone; then the song
// Shazam named, and Spotify's tracks of it, which play, and like and go
// into playlists from their menu, as any list's do.
func (a *app) listenPage(c *ui.Context) {
	l := &a.listen
	if l.phase == listenDone && len(l.tracks) > 0 {
		a.trackRows(c, l.tracks, true, a.listenHeader, nil, nil)
		return
	}
	top, bottom := a.insets(c)
	// Inset as trackRows insets its header, so nothing moves as songs come.
	ui.Scroll(c.Key("listen")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom, pagePad-12).Children(func() {
		a.listenHeader(c)
	})
}

// listenHeader is the page over the tracks found: the heading, where to
// listen from, the button, and the song recognized.
func (a *app) listenHeader(c *ui.Context) {
	p, l := a.pal, &a.listen
	busy := l.busy()
	a.heading(c, l10n.T("听歌识曲"), "Shazam")
	ui.Column(c).AlignItems(ui.Center).Gap(14).Margin(0, 0, 24, 0).Children(func() {
		segmented(c.Key("listen-source"), &l.source, l10n.T("电脑播放的声音"), l10n.T("麦克风"))
		a.listenButton(c, busy)
		status := ""
		switch l.phase {
		case listenIdle:
			status = l10n.T("点一下，识别正在播放的歌")
		case listenRecording:
			status = l10n.T("正在聆听…")
		case listenMatching:
			status = l10n.T("正在识别…")
		case listenDone:
			status = l.err
			if l.match != nil && l.err == "" && !l.exact {
				status = l10n.T("Spotify 上没有找到完全对应的版本")
			}
		}
		if status != "" {
			ui.Text(c, status).FontSize(13).TextColor(p.muted).SingleLine()
		}
	})
	if l.phase != listenDone || l.match == nil {
		return
	}
	a.listenMatch(c)
	if len(l.tracks) > 0 {
		title := l10n.T("Spotify 上的版本")
		if !l.exact {
			title = l10n.T("相近的结果")
		}
		ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(30, 12, 6, 12)
	}
}

// listenButton is the round button that starts listening, and stops it,
// with rings that swell with what it hears as it listens.
func (a *app) listenButton(c *ui.Context, busy bool) {
	p, l := a.pal, &a.listen
	const size, room = 112, 196
	label := l10n.T("开始识别")
	if busy {
		label = l10n.T("停止识别")
	}
	still := c.Preferences().ReduceMotion
	ui.Box(c).Size(room, room).Center().Draw(func(pt *ui.Painter, r ui.Rect) {
		if !busy {
			return
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		level := float32(0)
		if l.phase == listenRecording && l.level != nil {
			level = min(1, math.Float32frombits(l.level.Load())*4)
		}
		t := float32(pt.Now().Sub(l.started).Seconds())
		for i := range 3 {
			phase := float32(math.Mod(float64(t/1.8+float32(i)/3), 1))
			if still {
				phase = float32(i+1) / 4
			}
			rad := size/2 + phase*(room-size)/2*(0.6+0.4*level)
			pt.Stroke(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, p.accent.Alpha(0.45*(1-phase)), rad, 2)
		}
		if !still {
			pt.AnimationFrameRate(60)
		}
	}).Children(func() {
		b := ui.ButtonBase(c.Key("listen-button")).Size(size, size).Radius(999).Center().Label(label).TextColor(p.onAccent)
		fill := p.accent
		if b.Hovered() {
			fill = fill.Mix(ui.RGB(255, 255, 255), 0.12)
		}
		b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
		pose := ui.Pose{}
		if b.Pressed() {
			pose.Scale = 0.95
		}
		b.AnimatePose(pose, ui.Snappy)
		b.Children(func() {
			icon := iconListen
			if busy {
				icon = iconStop
			}
			ui.Icon(c, icon).Size(40, 40)
		})
		if b.Clicked() {
			a.startListening()
		}
	})
}

// listenMatch is the song Shazam named: its cover, as Spotify has it or
// else as Shazam does, its title and artists, and buttons to play it and
// open its page.
func (a *app) listenMatch(c *ui.Context) {
	p, l := a.pal, &a.listen
	m := l.match
	var best *spotify.Track
	if l.exact {
		best = &l.tracks[0]
	}
	ui.Row(c).Gap(20).Padding(16).Radius(14).Background(p.hover).AlignItems(ui.Center).Margin(0, 12, 0, 12).Children(func() {
		url := m.Cover
		if best != nil {
			url = best.Album.PicURL
		}
		a.cover(c, url, 300, 120, 10)
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, m.Title).FontSize(24).FontWeight(700).LetterSpacing(-0.4).MaxLines(2)
			ui.Text(c, m.Artist).FontSize(14).TextColor(p.text).SingleLine()
			about := m.Album
			if m.Year != "" {
				if about != "" {
					about += " · "
				}
				about += m.Year
			}
			if about != "" {
				ui.Text(c, about).FontSize(13).TextColor(p.muted).SingleLine()
			}
			ui.Row(c).Gap(10).Margin(8, 0, 0, 0).Children(func() {
				if best != nil {
					if pillButton(c.Key("listen-play"), iconPlay, l10n.T("播放"), p.accent, p.onAccent).Clicked() {
						a.playQueue([]spotify.Track{*best}, 0)
					}
					if pillButton(c.Key("listen-open"), iconNote, l10n.T("查看歌曲"), p.bg, p.text).Clicked() {
						a.goTo(route{page: pageTrack, track: best.ID})
					}
					return
				}
				if pillButton(c.Key("listen-search"), iconSearch, l10n.T("在 Spotify 上搜索"), p.bg, p.text).Clicked() {
					// Once the frame is built: the card heads the list of
					// close matches, which searching at once would reset
					// as it is being built.
					a.query = m.Title + " " + leadArtist(m.Artist)
					a.nextSearch = a.query
				}
			})
		})
	})
}
