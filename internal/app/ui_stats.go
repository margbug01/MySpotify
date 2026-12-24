package app

import (
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

// loadStats adds up the plays kept, for each span the stats page shows.
func (a *app) loadStats() {
	path := a.playsFile
	if path == "" {
		a.statsOf = make([]stats, len(statsSpans))
		return
	}
	stamp := a.playHistory().stamp()
	go func() {
		plays, err := readPlays(path)
		if err != nil {
			log.Printf("plays: %v", err)
		}
		now := time.Now()
		of := make([]stats, len(statsSpans))
		for i, span := range statsSpans {
			since := time.Time{}
			if span > 0 {
				since = now.Add(-span)
			}
			of[i] = tally(plays, since)
		}
		a.post(func() {
			if !stamp.expired() {
				a.statsOf = of
			}
		})
	}()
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
		err = h.clear()
		a.post(func() {
			a.statsOf = nil
			if err != nil {
				log.Printf("plays: %v", err)
				a.toast = l10n.T("清除失败，请稍后再试")
				return
			}
			a.toast = l10n.T("已清除听歌统计")
			a.heardNow()
		})
	}()
}

// forgetActions leaves both the listening stats and the Spotify library alone.
func (a *app) forgetActions() {
	h := a.actionHistory()
	if h == nil {
		return
	}
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: a.win, Type: mygo.MessageWarning, Message: l10n.T("清除操作记录？"),
			Detail:  l10n.T("本机所有账号的操作记录将永久删除。听歌统计和 Spotify 音乐库不受影响。"),
			Buttons: []string{l10n.T("取消"), l10n.T("清除")}, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err != nil || res.Button != 1 {
			return
		}
		err = h.clear()
		a.post(func() {
			if err != nil {
				log.Printf("actions: %v", err)
				a.toast = l10n.T("清除失败，请稍后再试")
				return
			}
			a.toast = l10n.T("已清除操作记录")
		})
	}()
}

// listened says how long, as hours and minutes.
func listened(d time.Duration) string {
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf(l10n.T("%d 分钟"), m)
	}
	return fmt.Sprintf(l10n.T("%d 小时 %d 分钟"), h, m)
}

// statsPage shows what was played most here, over the last four weeks, six
// months or all time: how long, the artists, the albums, and the songs,
// which play from there as any list does.
func (a *app) statsPage(c *ui.Context) {
	p := a.pal
	var s stats
	if a.statsSpan < len(a.statsOf) {
		s = a.statsOf[a.statsSpan]
	}
	header := func(c *ui.Context) {
		a.heading(c, l10n.T("听歌统计"), fmt.Sprintf(l10n.T("在%s里"), appName))
		ui.Column(c).PaddingX(12).Margin(0, 0, 8, 0).Children(func() {
			ui.Row(c).Children(func() {
				segmented(c.Key("span"), &a.statsSpan, l10n.T("最近 4 周"), l10n.T("最近 6 个月"), l10n.T("全部"))
			})
			if s.plays == 0 {
				return
			}
			ui.Row(c).Gap(48).Margin(24, 0, 0, 0).Children(func() {
				for _, it := range [][2]string{{listened(s.heard), l10n.T("收听时长")}, {strconv.Itoa(s.plays), l10n.T("播放次数")}} {
					ui.Column(c).Gap(4).Children(func() {
						ui.Text(c, it[0]).FontSize(26).FontWeight(700).FontFeatures("tnum").LetterSpacing(-0.4)
						ui.Text(c, it[1]).FontSize(12.5).TextColor(p.muted)
					})
				}
			})
			if len(s.artists) > 0 {
				a.section(c, l10n.T("最常听的歌手"))
				ui.Grid(c).Columns(a.columns(c, 200)).GapX(20).GapY(6).Children(func() {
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
				cols := a.columns(c, 150)
				ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
					for i := range s.albums[:min(len(s.albums), cols)] {
						a.playlistCard(c.Key(s.albums[i].ID), &s.albums[i])
					}
				})
			}
			a.section(c, l10n.T("最常听的歌曲"))
		})
	}
	if s.plays == 0 {
		top, bottom := a.insets(c)
		ui.Column(c).Grow(1).Padding(top+pageGap, pagePad, bottom, pagePad).Children(func() {
			header(c)
			if a.statsOf != nil {
				a.centered(c, fmt.Sprintf(l10n.T("听歌统计说明"), appName), nil)
			}
		})
		return
	}
	a.trackRows(c, s.songs, true, header, nil, nil)
}
