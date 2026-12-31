package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// A given shade means the same amount of listening in every span.
func listeningLevel(heard time.Duration) int {
	switch {
	case heard >= 2*time.Hour:
		return 4
	case heard >= time.Hour:
		return 3
	case heard >= 30*time.Minute:
		return 2
	case heard > 0:
		return 1
	}
	return 0
}

func (d *listeningDay) summary() string {
	if d == nil || len(d.songs) == 0 {
		return l10n.T("暂无数据")
	}
	duration := l10n.T("不足 1 分钟")
	if d.heard >= time.Minute {
		duration = fmt.Sprintf(l10n.T("%d 分钟"), d.heard/time.Minute)
	}
	return duration + " · " + l10n.Count("playCount", len(d.songs))
}

// The totals describe the whole day. Only the song below the rule is
// the day's most played track, the same one shown in the four-week grid.
func (a *app) listeningTip(c *ui.Context, tip ui.Element, day time.Time, d *listeningDay) {
	white := ui.RGB(255, 255, 255)
	secondary := white.Alpha(0.78)
	tip.Margin(0, 0, 6, 0).Padding(10, 11).Radius(9).MaxWidth(268).
		Background(ui.Hex("#17181a")).Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, 0.23))
	if d != nil && d.top != nil {
		tip.MinWidth(196)
	}
	tip.Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, shortDate(day, true)+" · "+weekday(day)).FontSize(12).TextColor(secondary)
			ui.Text(c, d.summary()).FontSize(15).FontWeight(650).TextColor(white)
		})
		if d == nil || d.top == nil {
			return
		}
		tr := d.top
		ui.Divider(c).Margin(10, 0).Background(white.Alpha(0.2))
		ui.Row(c).Gap(11).AlignItems(ui.Center).Children(func() {
			if tr.Album.PicURL != "" {
				px := 96
				if a.statsSpan == 0 {
					px = dayCoverSize // reuse the background, including while it loads
				}
				a.cover(c, tr.Album.PicURL, px, 46, 5).Shrink(0)
			} else {
				ui.Box(c).Size(46, 46).Radius(5).Background(white.Alpha(0.1)).Center().Children(func() {
					ui.Icon(c, iconNote).Size(18, 18).TextColor(secondary)
				})
			}
			ui.Column(c).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, tr.Name).FontSize(14).FontWeight(650).TextColor(white).SingleLine()
				if artists := tr.ArtistNames(); artists != "" {
					ui.Text(c, artists).FontSize(12.5).TextColor(secondary).SingleLine()
				}
			})
		})
	})
}

const (
	captionHeight    = 23
	legendHeight     = 26
	dayCoverSize     = 240
	dayRadius        = 7
	weekTile         = 20
	calendarGap      = 10
	weekStep         = weekTile + calendarGap
	calendarMaxWidth = calendarWeeks*weekStep - calendarGap
)

// Keep the day's colour behind the date and let the cover show through
// toward the right. The plain colour stays in place until the art arrives.
func (a *app) dayBackground(c *ui.Context, box ui.Element, url string, shade ui.Color) {
	bmp := bitmap(a.art.get(spotify.Sized(url, dayCoverSize), false))
	in := artIn(box, bmp)
	if in <= 0 {
		return
	}
	// Crop slightly above centre for portraits. Blend a little of the
	// original colour back in so vivid covers don't dominate the scale.
	cover := func() ui.Element {
		return ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Fit(ui.Cover).ObjectPosition(0.5, 0.24).Radius(dayRadius)
	}
	cover().Grayscale().Opacity(in)
	cover().Opacity(0.27 * in)
	tint := shade.Over(a.pal.bg)
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(dayRadius).
		LinearGradient(ui.LinearGradient{Angle: 106, Stops: []ui.GradientStop{
			{Color: tint.Alpha(0.96), At: 0},
			{Color: tint.Alpha(0.90), At: 0.22},
			{Color: tint.Alpha(0.47), At: 0.68},
			{Color: tint.Alpha(0.57), At: 1},
		}})
}

// The coloured cells occupy the same rectangle for all three spans.
// All use the same gutters, including a half-gap around the outer edges.
func (a *app) listeningCalendar(c *ui.Context, s stats, width float32) {
	p := a.pal
	shades := [...]ui.Color{
		p.text.Alpha(0.085), p.accent.Alpha(0.32), p.accent.Alpha(0.53), p.accent.Alpha(0.76), p.accent,
	}
	year := 0
	if statsSpans[a.statsSpan] == 0 {
		year = a.statsYear
		if year < s.first.Year() || year > s.today.Year() {
			year = s.today.Year()
		}
	}
	before := float32(26)
	if _, h := c.Size(); h < 658 {
		before = 6
	}
	ui.Row(c).Width(width).Height(30).AlignItems(ui.Center).Margin(before, 0, 8, 0).Children(func() {
		ui.Text(c, l10n.T("听歌足迹")).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Grow(1)
		if year == 0 {
			return
		}
		if iconButton(c.Key("prev-year"), iconBack, 14, p.muted, l10n.T("上一年")).Disabled(year <= s.first.Year()).Clicked() {
			a.statsYear = year - 1
		}
		ui.Textf(c, "%d", year).FontSize(14).FontWeight(600).FontFeatures("tnum")
		if iconButton(c.Key("next-year"), iconForward, 14, p.muted, l10n.T("下一年")).Disabled(year >= s.today.Year()).Clicked() {
			a.statsYear = year + 1
		}
	})

	// Show whole weeks, distributing the spare width between square cells.
	cols := min(calendarWeeks, max(2, int((width+calendarGap)/weekStep+0.5)))
	gapX := float32(calendarGap)
	if a.statsSpan != 0 {
		gapX = (width-weekTile)/float32(cols-1) - weekTile
	}
	width += gapX
	height := float32(7 * weekStep)
	layout := shortDateLayout(true)
	cell := func(day time.Time, w, h float32) {
		d := s.days[day]
		// Padding weeks can contain real plays from a neighbouring year.
		if year != 0 && day.Year() != year {
			d = nil
		}
		var tile ui.Element
		level := 0
		if d == nil {
			tile = ui.Box(c.Key(day))
		} else {
			level = listeningLevel(d.heard)
			tile = ui.ButtonBase(c.Key(day))
			if tile.Clicked() {
				a.goTo(route{page: pageStats, day: day, unassigned: a.statsScope == 1 || a.historyAccount() == ""})
			}
		}
		// The gutters are part of the hit targets, even on empty days.
		tile.Label(day.Format(layout)).Size(w, h).Center()
		hovered := tile.Hovered() || tile.FocusVisible()
		tile.Children(func() {
			box := ui.Box(c).IgnoreInput(true).Size(w-gapX, h-calendarGap).Radius(min(4, (h-calendarGap)/4)).Background(shades[level])
			if a.statsSpan != 0 {
				if hovered {
					box.Border(1.5, p.text.Alpha(0.72))
				}
				return
			}
			ink := p.text
			if d == nil {
				ink = p.muted
			} else if level == 4 {
				ink = p.bg
			}
			box.Radius(dayRadius).Children(func() {
				if d != nil && d.top != nil && d.top.Album.PicURL != "" {
					a.dayBackground(c, box, d.top.Album.PicURL, shades[level])
				}
				ui.Textf(c, "%d", day.Day()).Absolute().Top(min(8, (h-calendarGap)/6)).Left(min(11, (w-gapX)/10)).
					FontSize(15).FontWeight(600).FontFeatures("tnum").TextColor(ink)
				if hovered {
					// An inset border on the parent would shift the date and crop.
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(dayRadius).Border(1.5, p.text.Alpha(0.72))
				}
			})
		})
		ui.TooltipBase(c, tile, func(tip ui.Element) {
			a.listeningTip(c, tip, day, d)
		})
	}

	theme := *c.Theme()
	theme.TooltipDelay = -1
	ui.Themed(c.Key(a.statsSpan), &theme).Background(ui.Transparent).Margin(0, -gapX/2).Size(width, height+captionHeight+legendHeight).Children(func() {
		if a.statsSpan == 0 {
			// The weekday captions start with the first of the 28 days,
			// so today always fits without adding a fifth calendar row.
			first := s.today.AddDate(0, 0, 1-statsSpans[0])
			for row := range 4 {
				ui.Row(c.Key(row)).Children(func() {
					for col := range 7 {
						cell(first.AddDate(0, 0, row*7+col), width/7, height/4)
					}
				})
			}
			ui.Row(c).Height(captionHeight).Children(func() {
				for i := range 7 {
					ui.Box(c).Width(width / 7).Center().Children(func() {
						ui.Text(c, weekday(first.AddDate(0, 0, i))).FontSize(12).TextColor(p.muted).SingleLine()
					})
				}
			})
		} else {
			a.listeningWeeks(c, s.today, year, width, cols, cell)
		}
		ui.Row(c).Absolute().Right(gapX / 2).Bottom(0).Height(legendHeight).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, l10n.T("少")).FontSize(12).TextColor(p.muted)
			for _, color := range shades {
				ui.Box(c).Size(12, 12).Radius(3).Background(color)
			}
			ui.Text(c, l10n.T("多")).FontSize(12).TextColor(p.muted)
		})
	})
}

// A rolling half year has 26 weeks. A calendar year includes both
// bordering weeks, with no plays from the adjacent years.
func (a *app) listeningWeeks(c *ui.Context, today time.Time, year int, width float32, cols int, cell func(time.Time, float32, float32)) {
	first := today.AddDate(0, 0, 1-statsSpans[1])
	weeks, latest := calendarWeeks, calendarWeeks
	if year != 0 {
		jan := time.Date(year, 1, 1, 0, 0, 0, 0, today.Location())
		leading := (int(jan.Weekday()) + 6) % 7
		first = jan.AddDate(0, 0, -leading)
		weekOf := func(day time.Time) int { return (leading + day.YearDay() + 6) / 7 }
		weeks = weekOf(time.Date(year, 12, 31, 0, 0, 0, 0, today.Location()))
		latest = weeks
		if year == today.Year() {
			latest = weekOf(today)
		}
	}

	pitch := width / float32(cols)
	var offset float32
	content := func() {
		ui.Column(c).Width(float32(weeks) * pitch).Shrink(0).Children(func() {
			ui.Row(c).Children(func() {
				for i := range weeks {
					week := first.AddDate(0, 0, 7*i)
					ui.Column(c.Key(week)).SnapAlignX(ui.Start).Children(func() {
						for j := range 7 {
							cell(week.AddDate(0, 0, j), pitch, weekStep)
						}
					})
				}
			})
			// Keep the first and last month names inside the viewport, even
			// when just a few weeks of a month are visible.
			ui.Box(c).Width(float32(weeks) * pitch).Height(captionHeight).Children(func() {
				end := offset + width
				for i := 0; i < weeks; {
					day := first.AddDate(0, 0, i*7+3)
					next := i + 1
					for next < weeks && first.AddDate(0, 0, next*7+3).Month() == day.Month() {
						next++
					}
					left, right := max(offset, float32(i)*pitch), min(end, float32(next)*pitch)
					if right-left >= pitch/2 && (year == 0 || day.Year() == year) {
						x := max(offset, min((left+right)/2-16, end-32))
						ui.Box(c).Absolute().Left(x).Top(0).Size(32, captionHeight).Center().Children(func() {
							ui.Text(c, shortMonth(day)).FontSize(12).TextColor(a.pal.muted).SingleLine()
						})
					}
					i = next
				}
			})
		})
	}
	if weeks == cols {
		// Zooming can briefly show all weeks. Keep the user's position
		// for when the available space narrows again.
		content()
		return
	}
	// Follow today until the listener scrolls away. January may fit beside
	// today at one width and be a deliberate choice at another.
	scroll, prev := &a.halfScroll, &a.halfPitch
	target := float32(max(0, latest-cols)) * pitch
	follow := *prev == 0
	if year != 0 {
		scroll, prev = &a.weekScroll, &a.weekPitch
		if a.weekYear != year {
			a.weekYear, a.weekBrowsing = year, false
			*scroll = ui.ScrollState{X: target}
		} else if scroll.X != a.weekX {
			a.weekBrowsing = scroll.X < target-0.5 || scroll.X > target+0.5
		}
		follow = !a.weekBrowsing
	}
	maxX := float32(weeks-cols) * pitch
	resized := scroll.MaxX > 0 && (*prev != pitch || scroll.MaxX > maxX+1 || scroll.MaxX < maxX-1)
	if follow && (scroll.X < target-0.5 || scroll.X > target+0.5) {
		scroll.X = target
	} else if !follow && resized && (year == 0 || scroll.X > 0.5) {
		// Preserve the week at the right, or the start of a year.
		back := int((scroll.MaxX-scroll.X) / *prev + 0.5)
		scroll.X = max(0, min(maxX, maxX-float32(back)*pitch))
	}
	if resized && scroll.Scrolling() {
		// A suspended arrow animation would resume at the old pixel
		// position when returning from another span.
		*scroll = ui.ScrollState{X: scroll.X}
	}
	*prev = pitch
	if year != 0 {
		a.weekX = scroll.X
	}
	offset = min(scroll.X, maxX)
	// Leave the end of the scrollbar row for the legend in all languages.
	ui.ScrollHorizontal(c.Key(year)).Size(width, 7*weekStep+captionHeight+legendHeight).
		KeepScrollbars(true).ScrollbarInsets(0, 178, 6, 30).Focusable().
		ScrollSnap(ui.SnapMandatory).TrackScroll(scroll).AlignItems(ui.Start).Children(content)
	ui.Box(c).Absolute().Left(0).Bottom(0).Size(28, legendHeight).Center().Children(func() {
		if iconButton(c.Key("older"), iconBack, 12, a.pal.muted, l10n.T("听歌足迹")+l10n.T("：向左滑动")).Disabled(offset <= 0.5).Clicked() {
			scroll.ScrollTo(max(0, offset-4*pitch), 0, ui.Smooth)
		}
	})
	ui.Box(c).Absolute().Right(148).Bottom(0).Size(28, legendHeight).Center().Children(func() {
		if iconButton(c.Key("newer"), iconForward, 12, a.pal.muted, l10n.T("听歌足迹")+l10n.T("：向右滑动")).Disabled(offset >= maxX-0.5).Clicked() {
			scroll.ScrollTo(min(maxX, offset+4*pitch), 0, ui.Smooth)
		}
	})
}

func (a *app) listeningDayPage(c *ui.Context, day time.Time, d *listeningDay) {
	p := a.pal
	a.trackRows(c, d.songs, true, func(c *ui.Context) {
		title := l10n.T("听歌足迹")
		if a.route.unassigned {
			title = l10n.T("本机未归属记录")
		}
		a.heading(c, shortDate(day, true), title+" · "+weekday(day))
		a.statsWarning(c)
		ui.Row(c).PaddingX(12).Gap(18).AlignItems(ui.Center).Children(func() {
			if d.top != nil && pillButton(c, iconPlay, l10n.T("播放全部"), p.accent, p.onAccent).Clicked() {
				a.playDay(d.songs, -1)
			}
			ui.Text(c, d.summary()).FontSize(14).TextColor(p.muted)
		})
		a.section(c, l10n.T("当天听过的歌"))
	}, nil, nil)
}

// Only end-dated listens need a qualifier; a legacy cue is not an end.
func (d *listeningDay) dateBasis(c *ui.Context, at int, muted ui.Color) {
	if d != nil && at < len(d.byEnd) && d.byEnd[at] {
		ui.Text(c, l10n.T("按结束时间归日")).FontSize(11).TextColor(muted).SingleLine().Shrink(0)
	}
}

// A title from an account export can be read without inventing a track
// ID for playback, likes, playlist actions or the context menu.
func (a *app) unavailableListen(c *ui.Context, at int, tr *spotify.Track, day *listeningDay) {
	p := a.pal
	ui.Row(c).Height(54).PaddingX(12).Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "%d", at+1).Width(26).TextAlign(ui.Center).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
		a.cover(c, tr.Album.PicURL, 96, 38, 6)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, tr.Name).FontWeight(500).TextColor(p.text).FontSize(14).SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				day.dateBasis(c, at, p.muted)
				ui.Text(c, tr.ArtistNames()).FontSize(12.5).TextColor(p.muted).SingleLine()
			})
		})
		ui.Text(c, l10n.T("不可播放")).FontSize(12.5).TextColor(p.muted)
	})
}
