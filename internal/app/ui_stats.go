package app

import (
	"fmt"
	"log"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

// loadStats adds up the plays kept, for each span the stats page shows.
func (a *app) loadStats() {
	path := a.playsFile
	a.statsFailed = false
	a.statsGen++
	gen := a.statsGen
	if path == "" {
		a.statsOf = statsFor(nil, time.Now())
		return
	}
	go func() {
		plays, err := readPlays(path)
		var of []stats
		if err == nil {
			of = statsFor(plays, time.Now())
		}
		a.post(func() { a.receiveStats(gen, of, err) })
	}()
}

// A failed read tells us nothing about which days are still on disk.
func (a *app) receiveStats(gen int, of []stats, err error) {
	if gen != a.statsGen {
		return
	}
	a.statsFailed = err != nil
	if err != nil {
		log.Printf("plays: %v", err)
		return
	}
	a.statsOf = of
}

// forgetPlays clears the stats kept, from the settings, once the listener
// says so: there is no getting them back.
func (a *app) forgetPlays() {
	path := a.playsFile
	go func() {
		// Message blocks until the listener answers, waiting on the main
		// thread.
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: a.win, Type: mygo.MessageWarning, Message: l10n.T("清除听歌统计？"),
			Detail:  l10n.T("本机记下的听歌记录会全部删除，无法恢复。"),
			Buttons: []string{l10n.T("取消"), l10n.T("清除")}, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err != nil || res.Button != 1 {
			return
		}
		err = clearPlays(path)
		a.post(func() {
			if err != nil {
				log.Printf("plays: %v", err)
				a.toast = l10n.T("清除失败，请稍后再试")
				return
			}
			a.playsCleared()
			a.toast = l10n.T("已清除听歌统计")
		})
	}()
}

// After a successful clear, forget the old calendar and its queue's origin
// without stopping playback or changing a playlist's source.
func (a *app) playsCleared() {
	a.statsGen++
	a.statsOf = nil
	a.statsYear, a.weekYear = 0, 0
	a.halfPitch, a.halfScroll = 0, ui.ScrollState{}
	if a.playSource.dayLen != 0 {
		a.playSource = playSource{}
		if a.savedSession != "" {
			a.saveSession()
		}
	}
	a.dropMissingDays(nil)
	if a.route.page == pageStats {
		a.loadStats()
	}
}

// dropMissingDays removes visits to days that have lost their plays.
// If one is open, replace it with the overview just once in either direction.
func (a *app) dropMissingDays(days map[time.Time]*listeningDay) {
	missing := func(r route) bool { return !r.day.IsZero() && days[r.day] == nil }
	if missing(a.route) {
		a.route.day = time.Time{}
		a.trackList = ui.ListState{}
		a.chosen.Clear()
	}
	prune := func(stack []route) []route {
		stack = slices.DeleteFunc(stack, missing)
		for len(stack) > 0 && stack[len(stack)-1] == a.route {
			stack = stack[:len(stack)-1]
		}
		return stack
	}
	a.history, a.forward = prune(a.history), prune(a.forward)
	for r := range a.spots {
		if missing(r) {
			delete(a.spots, r)
		}
	}
}

// Once the history is available, identify a restored day only if the
// original sequence belongs to exactly one date.
func (a *app) matchRestoredDay(days map[time.Time]*listeningDay) {
	n := a.playSource.dayLen
	if n == 0 || !a.playSource.day.IsZero() {
		return
	}
	queue := a.pl.Queue()
	a.playSource = playSource{}
	for date, d := range days {
		if !dayQueueMatches(queue, d.songs, n) {
			continue
		}
		if !a.playSource.day.IsZero() {
			a.playSource = playSource{}
			return
		}
		a.playSource = playSource{day: date, dayLen: n}
	}
}

// listened includes seconds for a play shorter than a minute.
func listened(d time.Duration) string {
	if d > 0 && d < time.Minute {
		return fmt.Sprintf(l10n.T("%d 秒"), int(d.Seconds()))
	}
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf(l10n.T("%d 分钟"), m)
	}
	return fmt.Sprintf(l10n.T("%d 小时 %d 分钟"), h, m)
}

// Keep the whole stats overview aligned with the calendar at its widest.
func statsWidth(w float32) float32 {
	return min(w-sideWidth(w)-2*pagePad-2, calendarMaxWidth)
}

// The selected span determines totals and rankings. Browsing years
// only changes the days shown on the all-time calendar.
func (a *app) statsPage(c *ui.Context) {
	p := a.pal
	if len(a.statsOf) == 0 {
		if a.statsFailed {
			a.centered(c, l10n.T("加载失败，请稍后再试"), a.loadStats)
			return
		}
		// A list with no songs would reset the place restored by Back.
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) {
			a.heading(c, l10n.T("听歌统计"), fmt.Sprintf(l10n.T("在%s里"), appName))
		})
		return
	}
	all := a.statsOf[len(a.statsOf)-1]
	a.matchRestoredDay(all.days)
	if day := a.route.day; !day.IsZero() {
		if d := all.days[day]; d != nil {
			a.listeningDayPage(c, day, d)
			return
		}
		a.dropMissingDays(all.days)
	}
	s := a.statsOf[a.statsSpan]
	header := func(c *ui.Context) {
		w, h := c.Size()
		width := statsWidth(w)
		ui.Column(c).PaddingX(12).Margin(0, 0, 8, 0).Children(func() {
			topGap := float32(20)
			if h < 658 {
				topGap = 10
				ui.Text(c, l10n.T("听歌统计")).FontSize(30).FontWeight(700).LetterSpacing(-0.6).Margin(0, 0, 9, 0)
			} else {
				a.heading(c, l10n.T("听歌统计"), fmt.Sprintf(l10n.T("在%s里"), appName))
			}
			ui.Row(c).Children(func() {
				if segmented(c.Key("span"), &a.statsSpan, l10n.T("最近 4 周"), l10n.T("最近 6 个月"), l10n.T("全部")) {
					a.chosen.Clear()
				}
			})
			ui.Row(c).Gap(48).Margin(topGap, 0, 0, 0).Children(func() {
				for _, it := range [][2]string{
					{listened(s.heard), l10n.T("收听时长")},
					{strconv.Itoa(s.plays), l10n.T("播放次数")},
					{strconv.Itoa(len(s.days)), l10n.T("听歌天数")},
				} {
					ui.Column(c).Gap(4).Children(func() {
						ui.Text(c, it[0]).FontSize(26).FontWeight(700).FontFeatures("tnum").LetterSpacing(-0.4).SingleLine()
						ui.Text(c, it[1]).FontSize(12.5).TextColor(p.muted).SingleLine()
					})
				}
			})
			a.listeningCalendar(c, s, width)
			if s.plays == 0 {
				if all.plays == 0 {
					ui.Text(c, fmt.Sprintf(l10n.T("听歌统计说明"), appName)).Margin(24, 0, 0, 0).TextColor(p.muted).FontSize(13)
				}
				return
			}
			if len(s.artists) > 0 {
				a.section(c, l10n.T("最常听的歌手"))
				ui.Grid(c).Columns(gridColumns(width, 180)).GapX(20).GapY(6).Children(func() {
					for i, ar := range s.artists {
						ui.Row(c.Key(ar.ID)).Gap(12).AlignItems(ui.Center).Height(32).Children(func() {
							ui.Textf(c, "%d", i+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint).Width(20)
							if link(c.Key("name"), ar.Name, 14, p.text, p.accent).Clicked() {
								a.openArtist(ar.ID)
							}
						})
					}
				})
			}
			if len(s.albums) > 0 {
				a.section(c, l10n.T("最常听的专辑"))
				cols := gridColumns(width, 135)
				ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
					for i := range s.albums[:min(len(s.albums), cols)] {
						a.playlistCard(c.Key(s.albums[i].ID), &s.albums[i])
					}
				})
			}
			a.section(c, l10n.T("最常听的歌曲"))
		})
	}
	a.trackRows(c, s.songs, true, header, nil, nil)
}
