package app

import (
	"fmt"
	"log"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/l10n"
)

// Tests can deliver an older read after a batch change.
var statsPost func(*app, func())
var statsNow = time.Now

func init() { statsPost = (*app).post }

func (a *app) resetStats() {
	a.statsGen++
	a.statsDate = time.Time{}
	a.statsIncomplete = false
	a.statsOf, a.unassignedStats = nil, nil
	if a.route.page == pageStats {
		a.chosen.Clear()
		a.chosenFrom = ""
	}
}

// loadStats adds up the two scopes separately, off the UI thread.
func (a *app) loadStats() {
	h := a.playHistory()
	now := statsNow()
	a.statsDate = calendarDate(now)
	a.statsGen++
	if h == nil {
		a.statsOf = statsFor(nil, now)
		return
	}
	gen, account, stamp, post := a.statsGen, a.historyAccount(), h.Stamp(), statsPost
	if a.statsOf == nil {
		a.statsIncomplete = false
	}
	go func() {
		own, unassigned, err := history.ReadPlays(h.Dir, account)
		if err != nil {
			log.Printf("plays: %v", err)
		}
		var of, old []stats
		// A damaged import can leave usable records in the other logs.
		if err == nil || own != nil || unassigned != nil {
			of = statsFor(own, now)
			if len(unassigned) > 0 {
				old = statsFor(unassigned, now)
			}
		}
		post(a, func() { a.showStats(gen, account, stamp, of, old, err != nil) })
	}()
}

func (a *app) showStats(gen int, account string, stamp history.Stamp, of, old []stats, incomplete bool) {
	if stamp.Expired() || a.statsGen != gen || a.historyAccount() != account {
		return
	}
	// Selection keys on this page are row numbers. A late local write
	// can insert a song between two previously selected rows.
	if a.route.page == pageStats {
		a.chosen.Clear()
		a.chosenFrom = ""
	}
	a.statsOf, a.unassignedStats, a.statsIncomplete = of, old, incomplete
	if len(old) == 0 {
		a.statsScope = 0
	}
	if !incomplete {
		a.dropMissingDays()
	}
}

// forgetPlays clears the stats kept, from the settings, once the listener
// says so: there is no getting them back.
func (a *app) forgetPlays() {
	h := a.playHistory()
	if h == nil {
		return
	}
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
		err = h.ClearPlays()
		a.post(func() {
			a.heardNow()
			a.playsCleared()
			if err != nil {
				log.Printf("plays: %v", err)
				a.toast = l10n.T("清除失败，请稍后再试")
				return
			}
			a.toast = l10n.T("已清除听歌统计")
		})
	}()
}

// Even a partial clear invalidates reads. Reload the surviving logs and
// imports without stopping playback or changing a playlist's source.
func (a *app) playsCleared() {
	a.resetStats()
	a.resetCalendar()
	if a.route.page == pageStats {
		a.loadStats()
	}
}

func (a *app) resetCalendar() {
	a.statsScope, a.statsYear, a.weekYear = 0, 0, 0
	a.halfPitch, a.halfScroll = 0, ui.ScrollState{}
	if a.playSource.dayLen != 0 {
		a.playSource = playSource{}
		if a.savedSession != "" {
			a.saveSession()
		}
	}
	a.dropMissingDays()
}

func allDays(of []stats) map[time.Time]*listeningDay {
	if len(of) == 0 {
		return nil
	}
	return of[len(of)-1].days
}

func (a *app) dayAt(r route) *listeningDay {
	if r.unassigned {
		return allDays(a.unassignedStats)[r.day]
	}
	return allDays(a.statsOf)[r.day]
}

// dropMissingDays removes visits to days that have lost their plays.
// If one is open, replace it with the overview just once in either direction.
func (a *app) dropMissingDays() {
	missing := func(r route) bool { return !r.day.IsZero() && a.dayAt(r) == nil }
	if missing(a.route) {
		a.route = route{page: pageStats}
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
func (a *app) matchRestoredDay() {
	n := a.playSource.dayLen
	if n == 0 || !a.playSource.day.IsZero() {
		return
	}
	queue := a.pl.Queue()
	a.playSource = playSource{}
	for scope, of := range [][]stats{a.statsOf, a.unassignedStats} {
		for date, d := range allDays(of) {
			if dayQueueRow(queue, d.songs, n, 0) < 0 {
				continue
			}
			if !a.playSource.day.IsZero() {
				a.playSource = playSource{}
				return
			}
			a.playSource = playSource{day: date, dayLen: n, unassigned: scope == 1}
		}
	}
}

func (a *app) statsWarning(c *ui.Context) {
	if a.statsIncomplete {
		ui.Text(c, l10n.T("部分听歌数据无法读取，请在「设置 › 账号」检查导入批次")).TextColor(a.pal.accent).FontSize(13).Margin(0, 12, 12, 12)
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
func (a *app) statsWidth(w float32) float32 {
	return min(a.pageWidth(w)-2*pagePad-2, calendarMaxWidth)
}

// Wake at local midnight or an earlier offset change. A zone can skip
// midnight or even cross back into yesterday. Recompute on every wake.
func (a *app) refreshCalendar(c *ui.Context) {
	if a.statsDate.IsZero() {
		return
	}
	now := statsNow()
	date := calendarDate(now)
	if date != a.statsDate {
		a.loadStats()
	}
	_, offset := now.Zone()
	next := date.AddDate(0, 0, 1).Add(-time.Duration(offset) * time.Second)
	if _, end := now.ZoneBounds(); !end.IsZero() && end.Before(next) {
		next = end
	}
	c.After(next.Sub(now))
}

// The selected span determines totals and rankings. Browsing years
// only changes the days shown on the all-time calendar.
func (a *app) statsPage(c *ui.Context) {
	a.refreshCalendar(c)
	p := a.pal
	if len(a.statsOf) == 0 {
		if a.statsIncomplete {
			a.centered(c, l10n.T("加载失败，请稍后再试"), a.loadStats)
			return
		}
		// A list with no songs would reset the place restored by Back.
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) {
			a.heading(c, l10n.T("听歌统计"), fmt.Sprintf(l10n.T("在%s里"), appName))
		})
		return
	}
	if !a.statsIncomplete {
		a.matchRestoredDay()
	}
	if day := a.route.day; !day.IsZero() {
		if d := a.dayAt(a.route); d != nil {
			a.listeningDayPage(c, day, d)
			return
		}
		if a.statsIncomplete {
			a.centered(c, l10n.T("部分听歌数据无法读取，请在「设置 › 账号」检查导入批次"), a.loadStats)
			return
		}
		a.dropMissingDays()
	}
	of := a.statsOf
	if len(a.unassignedStats) > 0 && (a.statsScope == 1 || a.historyAccount() == "") {
		of = a.unassignedStats
	}
	all := of[len(of)-1]
	s := of[a.statsSpan]
	header := func(c *ui.Context) {
		w, h := c.Size()
		width := a.statsWidth(w)
		ui.Column(c).PaddingX(12).Margin(0, 0, 8, 0).Children(func() {
			topGap := float32(20)
			if h < 658 {
				topGap = 10
				ui.Text(c, l10n.T("听歌统计")).FontSize(30).FontWeight(700).LetterSpacing(-0.6).Margin(0, 0, 9, 0)
			} else {
				a.heading(c, l10n.T("听歌统计"), fmt.Sprintf(l10n.T("在%s里"), appName))
			}
			a.statsWarning(c)
			ui.Row(c).Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
				if segmented(c.Key("span"), &a.statsSpan, l10n.T("最近 4 周"), l10n.T("最近 6 个月"), l10n.T("全部")) {
					a.chosen.Clear()
				}
				if len(a.unassignedStats) > 0 {
					if a.historyAccount() == "" {
						ui.Text(c, l10n.T("本机未归属记录")).TextColor(p.muted)
					} else if segmented(c.Key("scope"), &a.statsScope, l10n.T("当前账号"), l10n.T("本机未归属记录")) {
						a.chosen.Clear()
						a.statsYear, a.weekYear = 0, 0
					}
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
				if all.plays == 0 && !a.statsIncomplete {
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
			if len(s.songs) > 0 {
				a.section(c, l10n.T("最常听的歌曲"))
			}
		})
	}
	a.trackRows(c, s.songs, true, header, nil, nil)
}
