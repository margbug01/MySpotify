package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// The ways a music video shows in Now Playing: where the cover goes,
// beside the lyrics; filling the window, the controls over it; and filling
// the screen.
const (
	mvInCover = iota
	mvTheater
	mvFullScreen
)

// mvIdle is how long the pointer rests over a video filling Now Playing
// before the controls, and the pointer, go.
const mvIdle = 3 * time.Second

// buttonGap is the air between the ways to show a video and the window's
// buttons, kept once the queue beside it is closed.
const buttonGap = 12

var black = ui.RGB(0, 0, 0)

// mvButton plays the song's music video instead of it, or the song again:
// shown for a song that has one. Once on, the songs after it that have one
// play theirs too, as in Spotify.
func (a *app) mvButton(c *ui.Context) {
	on, name := a.pl.VideoOn(), mvName(a.pl.Current())
	label := mvAction(l10n.T("播放"), name)
	if on {
		label = mvAction(l10n.T("关闭"), name)
	}
	if badge(c.Key("mv"), name, label, on, white, ink) {
		a.pl.SetVideo(!on)
	}
}

// ink is the text of a badge filled white.
var ink = ui.Hex("#0b0b0d")

// badge is a little button of text in color, filled with it, its text
// in ink, while what it turns on is; it reports whether it was clicked.
func badge(c *ui.Context, text, label string, on bool, color, ink ui.Color) bool {
	b := ui.ButtonBase(c).Padding(2, 6, 2, 6).Radius(5).AlignItems(ui.Center).FocusRing(false).Label(label).Tooltip(label)
	edge, bg, fg := color.Alpha(0.45), ui.Transparent, color.Alpha(0.7)
	switch {
	case on:
		edge, bg, fg = color.Alpha(0.9), color.Alpha(0.9), ink
	case b.Hovered():
		edge, fg = color.Alpha(0.8), color
	}
	b.Border(1, edge).Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	b.Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(800).LetterSpacing(0.4).NoWrap()
	})
	return b.Clicked()
}

// mvPage is the web view music videos play in, nil before one has played.
func (a *app) mvPage() *mygo.WebView {
	if a.pl.Video == nil {
		return nil
	}
	return a.pl.Video.View()
}

// theater reports whether the music video fills Now Playing: it plays, or
// the next one loads, and the listener chose a way that fills it.
func (a *app) theater() bool {
	pl := a.pl
	return a.mvMode != mvInCover && a.mvPage() != nil && (pl.ShowsVideo() || pl.VideoOn() && pl.Loading())
}

// mvModeChosen is the way the listener last had music videos show: full
// screen is not kept, which a video would go into by itself next time.
func (a *app) mvModeChosen() int {
	if a.settings.MVFill {
		return mvTheater
	}
	return mvInCover
}

// showMV shows the music video the way m says, its controls with it, and
// keeps whether it fills Now Playing for the next time.
func (a *app) showMV(m int) {
	a.mvMode, a.mvMoved = m, true
	if m == mvFullScreen {
		return
	}
	if fill := m == mvTheater; a.settings.MVFill != fill {
		a.settings.MVFill = fill
		a.settings.save()
	}
}

// toggleMVFullScreen has the video fill the screen, or show again as it
// did before it did.
func (a *app) toggleMVFullScreen() {
	if a.mvMode == mvFullScreen {
		a.showMV(a.mvFrom)
		return
	}
	a.mvFrom = a.mvMode
	a.showMV(mvFullScreen)
}

// npEscape steps back: from full screen to the way the video showed
// before, from the video filling Now Playing to its place by the lyrics,
// and from Now Playing to the page under it.
func (a *app) npEscape() {
	switch {
	case !a.theater():
		a.nowPlaying = false
	case a.mvMode == mvFullScreen:
		a.showMV(a.mvFrom)
	default:
		a.showMV(mvInCover)
	}
}

// syncFullScreen has the window fill the screen while the video does, and
// leave it once the video no longer does: closed, or a song without one
// playing. A window the listener put in full screen stays there.
func (a *app) syncFullScreen(npOpen bool) {
	want := npOpen && a.mvMode == mvFullScreen && a.theater()
	if !want && a.mvMode == mvFullScreen {
		a.mvMode = a.mvFrom
	}
	if a.win == nil || want == a.mvMadeFull {
		return
	}
	if !want {
		a.mvMadeFull = false
		a.win.SetFullScreen(false)
		return
	}
	if !a.win.IsFullScreen() {
		a.mvMadeFull = true
		a.win.SetFullScreen(true)
	}
}

// npVideo shows the music video where the cover goes: as wide as the
// column, as tall as the picture. The ways to fill the window or the
// screen show over it as the pointer does; double-clicked, it fills the
// screen.
func (a *app) npVideo(c *ui.Context, width, size float32) {
	h := width * 9 / 16
	ui.Column(c.Key("mv-place")).Size(width, size).Justify(ui.Center).AlignSelf(ui.Center).Children(func() {
		frame := ui.Box(c.Key("mv-frame")).Size(width, h).Radius(10).Background(black)
		frame.Children(func() {
			ui.WebView(c, a.mvPage()).Size(width, h).Radius(10).Label("MV")
			// Over the video, which would take the pointer itself.
			over := ui.Box(c.Key("mv-over")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(10).Label(l10n.T("MV 画面"))
			if over.DoubleClicked() {
				a.toggleMVFullScreen()
			}
			ways := ui.Row(c.Key("mv-ways")).Absolute().Right(8).Bottom(8).Gap(2).Padding(3).Radius(8).Background(black.Alpha(0.45))
			reveal(ways, frame.Hovered()).Children(func() {
				if iconButton(c.Key("theater"), iconExpand, 17, white.Alpha(0.9), l10n.T("铺满窗口")).Clicked() {
					a.showMV(mvTheater)
				}
				if iconButton(c.Key("full"), iconFullScreen, 17, white.Alpha(0.9), l10n.T("全屏")).Clicked() {
					a.toggleMVFullScreen()
				}
			})
		})
	})
}

// npTheater fills Now Playing with the music video, the controls over it
// while the pointer moves or the video is paused. Still for a few seconds
// as it plays, they go, and so does the pointer. Double-clicked, the video
// fills the screen, or leaves it.
func (a *app) npTheater(c *ui.Context, tr *spotify.Track, art *artwork, accent ui.Color) {
	now := c.Now()
	if !a.mvShown {
		// Come to fill it: the controls show at first.
		a.mvShown, a.mvMoved = true, true
	}
	if a.mvMoved {
		a.mvMoved, a.mvMovedAt = false, now
	}
	side := a.mvQueueWidth(c)
	if side == 0 {
		a.queueAt = -1 // shown again, the queue shows the track playing at its top
	}
	root := ui.Box(c.Key("theater")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(black).TextColor(white)
	root.Children(func() {
		if side > 0 {
			a.mvQueue(c, side)
		}
		// The video, its controls over it, beside the queue.
		ui.Box(c.Key("mv-stage")).Absolute().Top(0).Left(0).Bottom(0).Right(side).Children(func() {
			a.mvStage(c, tr, art, accent, now, side)
		})
	})
}

// mvStage is the music video filling Now Playing, its controls over it.
// side is the width of the queue beside the video, which the stage stops
// short of.
func (a *app) mvStage(c *ui.Context, tr *spotify.Track, art *artwork, accent ui.Color, now time.Time, side float32) {
	pl := a.pl
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
		ui.WebView(c, a.mvPage()).Grow(1).Label("MV")
	})
	// Over the video, which would take the pointer itself: here its
	// moves show the controls.
	over := ui.Box(c.Key("mv-over")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Label(l10n.T("MV 画面"))
	over.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerMove {
			return false
		}
		a.mvMoved = true
		return true
	})
	if over.DoubleClicked() {
		a.toggleMVFullScreen()
	}
	head := ui.Column(c.Key("mv-head")).Absolute().Top(0).Left(0).Right(0).Padding(0, 0, 28, 0).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: black.Alpha(0.6), At: 0},
			{Color: black.Alpha(0), At: 1},
		}})
	foot := ui.Column(c.Key("mv-foot")).Absolute().Left(0).Right(0).Bottom(0).Padding(56, 0, 0, 0).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: black.Alpha(0), At: 0},
			{Color: black.Alpha(0.7), At: 1},
		}})
	idle := now.Sub(a.mvMovedAt)
	held := head.Hovered() || foot.Hovered()
	shown := !pl.Playing() || held || idle < mvIdle
	if shown && pl.Playing() && !held {
		// Built again as they go.
		c.After(mvIdle - idle)
	}
	if !shown {
		// Gone, they let the pointer through to the video, whose moves
		// bring them back.
		over.Cursor(ui.CursorNone)
		head.PassThrough()
		foot.PassThrough()
	}
	if a.settings.MVLyrics {
		a.mvLyrics(c, shown)
	}
	reveal(head, shown).Children(func() {
		// The top strip drags the window and holds the back button in the
		// top-left corner, the ways to show the video on its right. The
		// queue beside the video covers the window's buttons (Windows);
		// with it closed, the ways leave them their room plus buttonGap.
		bar := c.TitleBar()
		left := float32(20)
		if bar.Left > 0 {
			left = bar.Left + 8
		}
		right := float32(28)
		if room := bar.Right - side + buttonGap; room > right {
			right = room
		}
		ui.Row(c).Height(topBar(c)).Padding(0, right, 0, left).AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {
			if iconButton(c.Key("close"), iconBack, 18, white.Alpha(0.8), l10n.T("返回")).Clicked() {
				a.nowPlaying = false
			}
			ui.Spacer(c)
			if lines, _ := pl.Lyrics(); timed(lines) {
				tr := pl.Current()
				name := lyricsName(tr)
				label := mvAction(l10n.T("显示"), name)
				if a.settings.MVLyrics {
					label = mvAction(l10n.T("隐藏"), name)
				}
				// An episode's transcript keeps its time, as its video does:
				// there is nothing to move it by.
				nudge := a.settings.MVLyrics && (tr == nil || !tr.Episode)
				// The lyrics, and on either side, earlier and later.
				ui.Row(c.Key("lyrics")).Gap(2).AlignItems(ui.Center).Margin(0, 6, 0, 0).Children(func() {
					if nudge {
						if iconButton(c.Key("earlier"), iconMinus, 15, white.Alpha(0.75), l10n.T("歌词提前 0.5 秒 ([)")).Clicked() {
							a.nudgeLyrics(-lyricsNudge)
						}
					}
					if badge(c.Key("on"), name, label, a.settings.MVLyrics, white, ink) {
						a.settings.MVLyrics = !a.settings.MVLyrics
						a.settings.save()
					}
					if nudge {
						if iconButton(c.Key("later"), iconPlus, 15, white.Alpha(0.75), l10n.T("歌词延后 0.5 秒 (])")).Clicked() {
							a.nudgeLyrics(lyricsNudge)
						}
					}
				})
			}
			if len(pl.Queue()) > 1 {
				color, label := white.Alpha(0.85), l10n.T("显示待播清单")
				if a.settings.MVQueue {
					color, label = white, l10n.T("收起待播清单")
				}
				if iconButton(c.Key("queue"), iconQueue, 18, color, label).Clicked() {
					a.setMVQueue(!a.settings.MVQueue)
				}
			}
			a.mvButton(c)
			if iconButton(c.Key("shrink"), iconShrink, 20, white.Alpha(0.85), l10n.T("还原")).Clicked() {
				a.showMV(mvInCover)
			}
			icon, label := iconFullScreen, l10n.T("全屏")
			if a.mvMode == mvFullScreen {
				icon, label = iconExitFullScreen, l10n.T("退出全屏")
			}
			if iconButton(c.Key("full"), icon, 20, white.Alpha(0.85), label).Clicked() {
				a.toggleMVFullScreen()
			}
		})
	})
	reveal(foot, shown).Children(func() { a.stageBar(c, tr, art, ui.Hex("#101014"), accent) })
}

// mvQueueWidth is how wide the queue beside a music video filling Now
// Playing is: 0 with it closed, nothing after the track playing, or the
// window too narrow for both.
func (a *app) mvQueueWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	if !a.settings.MVQueue || w < 900 || len(a.pl.Queue()) < 2 {
		return 0
	}
	return min(360, w*0.28)
}

// mvQueue is the queue beside the music video: what plays next, and
// what played.
func (a *app) mvQueue(c *ui.Context, width float32) {
	ui.Column(c.Key("mv-queue")).Absolute().Top(0).Right(0).Bottom(0).Width(width).Padding(topBar(c), 0, 0, 10).
		Background(ui.RGB(18, 18, 20)).BorderWidth(0, 0, 0, 1).BorderColor(white.Alpha(0.08)).Children(func() {
		ui.Row(c).Padding(4, 14, 8, 10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, l10n.T("待播清单")).FontSize(15).FontWeight(700).Grow(1)
			if iconButton(c.Key("close-queue"), iconX, 16, white.Alpha(0.6), l10n.T("收起待播清单")).Clicked() {
				a.setMVQueue(false)
			}
		})
		a.queuePane(c)
	})
}

// setMVQueue shows the queue beside music videos or not, kept for the
// next time.
func (a *app) setMVQueue(on bool) {
	a.settings.MVQueue = on
	a.settings.save()
	a.mvMoved = true
}

// timed reports whether lines are lyrics with their times, which can show
// as they are sung.
func timed(lines []lyrics.Line) bool {
	return len(lines) > 0 && !lines[0].Unsynced
}

// mvLyrics shows the line sung over the music video, its translation under
// it, as subtitles: above the controls while they show, lower once they
// go. Nothing shows before the first line, in a long break between lines
// or after the last.
func (a *app) mvLyrics(c *ui.Context, controls bool) {
	pl := a.pl
	lines, _ := pl.Lyrics()
	if !timed(lines) {
		return
	}
	pos := pl.SongPosition()
	if pl.Playing() {
		if wait := lyricChange(lines, lyrics.Index(lines, pos), pos); wait > 0 {
			c.After(wait)
		}
	}
	cur := sungLine(lines, pos)
	if cur < 0 {
		return
	}
	l := &lines[cur]
	w, _ := c.Size()
	f := min(34, max(20, w*0.022))
	pose := ui.Pose{}
	if controls {
		pose.Y = -64 // clear of the bar at the foot
	}
	// Under the pointer, it lets it through to the video, which watches
	// its moves.
	ui.Column(c.Key("mv-lyrics")).Absolute().Left(48).Right(48).Bottom(48).AlignItems(ui.Center).Gap(6).PassThrough().
		AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond}).Children(func() {
		caption := func(text string, size float32, color ui.Color) {
			ui.Box(c).Padding(4, 12).Radius(8).Background(black.Alpha(0.55)).PassThrough().Children(func() {
				ui.Text(c, text).FontSize(size).FontWeight(700).TextColor(color).TextAlign(ui.Center).PassThrough()
			})
		}
		caption(l.Text, f, white)
		if l.Translation != "" {
			caption(l.Translation, f*0.62, white.Alpha(0.85))
		}
	})
}

// sungLine returns the line of timed lines sung at pos: the last begun,
// held through a short pause, but -1 before the first, in a break of more
// than 4 seconds or after the last, once a second past its end.
func sungLine(lines []lyrics.Line, pos time.Duration) int {
	cur := lyrics.Index(lines, pos)
	if cur < 0 || lines[cur].Text == "" {
		return -1
	}
	l := &lines[cur]
	if pos > l.End+time.Second && (cur+1 == len(lines) || lines[cur+1].At-l.End > 4*time.Second) {
		return -1
	}
	return cur
}

// lyricChange returns how long from pos the subtitles change: the next
// line comes, or a break begins. 0 when they no longer do.
func lyricChange(lines []lyrics.Line, cur int, pos time.Duration) time.Duration {
	next := time.Duration(0)
	at := func(t time.Duration) {
		if t > pos && (next == 0 || t-pos < next) {
			next = t - pos
		}
	}
	if cur+1 < len(lines) {
		at(lines[cur+1].At)
	}
	if cur >= 0 {
		at(lines[cur].End + time.Second)
	}
	return next
}

// wordsWait is how long from pos, played at rate, the words of l, lit as
// they are sung, are next redrawn: at 25 frames a second, smooth enough,
// while they are, and shown ahead through a break, when the first comes.
// false once the last is sung: they rest.
func wordsWait(l *lyrics.Line, pos time.Duration, rate float64) (time.Duration, bool) {
	if pos >= l.Words[len(l.Words)-1].End {
		return 0, false
	}
	return max(40*time.Millisecond, time.Duration(float64(l.Words[0].Start-pos)/rate)), true
}

// lyricsNudge is how far a press moves the lyrics over a music video.
const lyricsNudge = 500 * time.Millisecond

// mvLead is how far the listener has the music video of the song id run
// ahead of it, if they set it.
func (a *app) mvLead(id string) (time.Duration, bool) {
	ms, ok := a.settings.MVLeads[id]
	return time.Duration(ms) * time.Millisecond, ok
}

// nudgeLyrics has the lyrics of the song whose music video plays come d
// later, as its video runs further ahead of it, for this song from now on.
func (a *app) nudgeLyrics(d time.Duration) {
	pl := a.pl
	tr := pl.Current()
	if tr == nil || !pl.ShowsVideo() {
		return
	}
	lead := pl.VideoLead() + d
	if a.settings.MVLeads == nil {
		a.settings.MVLeads = map[string]int64{}
	}
	a.settings.MVLeads[tr.ID] = lead.Milliseconds()
	a.settings.save()
	way := l10n.T("延后")
	if d < 0 {
		way, d = l10n.T("提前"), -d
	}
	// One toast, changing as the lyrics move, rather than one a press.
	a.lyricsToast = fmt.Sprintf(l10n.T("歌词%s %.1f 秒（偏移 %+.1f 秒）"), way, d.Seconds(), lead.Seconds())
	a.mvMoved = true
}

// barMVButton plays the song's music video in Now Playing from the player
// bar, or the song again: shown for a song that has one.
func (a *app) barMVButton(c *ui.Context) {
	pl := a.pl
	on, name := pl.VideoOn(), mvName(pl.Current())
	label := mvAction(l10n.T("播放"), name)
	if on {
		label = mvAction(l10n.T("关闭"), name)
	}
	if badge(c.Key("mv"), name, label, on, a.pal.text, a.pal.bg) {
		pl.SetVideo(!on)
		if !on {
			a.nowPlaying = true
		}
	}
}

// mvName is what a track's video is called: a song's music video, MV; a
// video podcast's episode, 视频, as Spotify calls it.
func mvName(tr *spotify.Track) string {
	if tr != nil && tr.Episode {
		return l10n.T("视频")
	}
	return "MV"
}

// lyricsName is what a track's lyrics are called: an episode's, its
// transcript, 字幕.
func lyricsName(tr *spotify.Track) string {
	if tr != nil && tr.Episode {
		return l10n.T("字幕")
	}
	return l10n.T("歌词")
}

// mvAction is verb and name together: a space between Chinese and MV,
// and in Japanese the name first, as MVを再生.
func mvAction(verb, name string) string {
	if l10n.Language() == l10n.LangJA {
		return name + "を" + verb
	}
	if name == "MV" || !l10n.Chinese() {
		return verb + " " + name
	}
	return verb + name
}

// mvTag marks a track of a list that has a music video, and plays it.
func (a *app) mvTag(c *ui.Context, tr *spotify.Track) ui.Element {
	p := a.pal
	name := mvName(tr)
	b := ui.ButtonBase(c).Padding(0, 4).Radius(3).FocusRing(false).Label(mvAction(l10n.T("播放"), name)).Tooltip(mvAction(l10n.T("播放"), name))
	color := p.muted
	if b.Hovered() {
		color = p.text
	}
	b.Border(1, color.Alpha(0.6)).Children(func() {
		ui.Text(c, name).FontSize(9).FontWeight(800).TextColor(color)
	})
	return b
}

// playMV plays tracks from i as a list does, the music video of the one at
// i rather than it, and shows it in Now Playing.
func (a *app) playMV(from spotify.HomeItem, tracks []spotify.Track, i int) {
	id := from.ID()
	if from.Artist != nil && id != "" {
		id = artistURI(id)
	}
	a.playMVContext(from, connectContextURI(id), tracks, i)
}

func (a *app) playMVContext(from spotify.HomeItem, contextURI string, tracks []spotify.Track, i int) {
	if cur := a.pl.Current(); cur != nil && cur.ID == tracks[i].ID {
		a.pl.SetVideo(true)
	} else {
		a.pl.VideoNext()
		a.playFromContext(from, contextURI, tracks, i)
	}
	a.nowPlaying = true
}

func trackContextURI(tr *spotify.Track) string {
	if tr == nil || tr.ID == "" {
		return ""
	}
	return tr.URI()
}
