package app

import (
	"fmt"
	"image/color"
	"os"
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

func listeningApp(now time.Time, plays []statsPlay) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageStats}
	a.statsOf = calendarStats(plays, now)
	return a
}

func calendarTarget(t *testing.T, tt *ui.Tester, day time.Time) ui.Rect {
	t.Helper()
	r, ok := tt.Find(shortDate(day, true))
	if !ok {
		t.Fatalf("missing day %v", day)
	}
	return r
}

func hoverCalendar(t *testing.T, tt *ui.Tester, day time.Time) ui.Rect {
	t.Helper()
	r := calendarTarget(t, tt, day)
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	return r
}

func scrollCalendar(tt *ui.Tester, r ui.Rect, dx float32) {
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, dx, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// Keep the grid, tooltip and song list offline, with a visible cover.
func cacheDayCover(a *app, url string) {
	bmp := ui.NewBitmap(paintCover(func(x, y int) color.RGBA {
		return color.RGBA{uint8(x * 2), uint8(y * 2), 120, 255}
	}))
	for _, size := range []int{96, 120, dayCoverSize, 400} {
		a.art.art[spotify.Sized(url, size)] = &artwork{bmp: bmp}
	}
}

// The totals and the days have the same local boundaries, including a
// play that crossed midnight on the last day of February in a leap year.
func TestListeningDays(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	today := time.Date(2024, 3, 1, 0, 0, 0, 0, zone)
	first := today.AddDate(0, 0, -27)
	song := statsSong("a", "宝船", "1", "x")
	plays := []statsPlay{
		{Heard: time.Hour, Track: song},
		{At: today.AddDate(0, 0, 1), Heard: time.Hour, Track: song},
		{At: first.Add(-time.Second), Heard: time.Minute, Track: song},
		{At: first, Heard: 2 * time.Minute, Track: song},
		{At: today.Add(-time.Minute).UTC(), Heard: 4 * time.Minute, Track: song},
		{At: today.UTC(), Heard: 3 * time.Minute, Track: song},
		{At: today.Add(time.Hour), Heard: 30 * time.Second, Track: song},
	}
	spans := calendarStats(plays, today.Add(12*time.Hour))
	s := spans[0]
	march := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	if len(s.days) != 3 || s.plays != 4 || s.heard != 9*time.Minute+30*time.Second || s.days[march.AddDate(0, 0, -27)] == nil {
		t.Fatalf("four weeks: %d days, %d plays, %v heard", len(s.days), s.plays, s.heard)
	}
	if d := s.days[march.AddDate(0, 0, -1)]; d == nil || d.heard != 4*time.Minute || len(d.songs) != 1 {
		t.Fatalf("leap day: %+v", d)
	}
	if d := s.days[march]; d == nil || d.heard != 3*time.Minute+30*time.Second || len(d.songs) != 2 {
		t.Fatalf("today: %+v", d)
	}
	if len(spans[1].days) != 4 || spans[1].plays != 5 {
		t.Fatal("the longer span lost the play just before the four weeks")
	}
	if spans[2].plays != 5 || s.first != march.AddDate(0, 0, -28) {
		t.Fatal("an invalid date changed the calendar bounds or all-time total")
	}
}

// A local play spanning midnight belongs to its first sound, while an
// end-only play on the same timeline belongs to its reported end date.
func TestListeningDayDateBasis(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	day := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 1, 3, 16, 2, 0, 0, time.UTC)
	rows := []history.Play{
		history.LocalPlay("cross", "one", end.Add(-270*time.Second), end, 90*time.Second, statsSong("a", "跨夜", "1", "x"), history.Origin{}),
		{MSPlayed: new(int64(18000)), TrackName: "旧记录", MySpotify: history.Details{RecordSource: "legacy", LegacyAt: end.Add(-3 * time.Minute)}},
		{TS: end, MSPlayed: new(int64(61346)), TrackName: "普通包", MySpotify: history.Details{TimePrecision: "minute"}},
		{TS: end, MSPlayed: new(int64(0)), TrackName: "普通包"},
		{TS: end, MSPlayed: new(int64(21000)), TrackName: "曲长未知"},
		{TS: end, MSPlayed: new(int64(21000)), TrackURI: "spotify:track:s", MySpotify: history.Details{DurationMS: 40000}},
	}
	s := statsFor(rows, end.In(zone))[0]
	before, after := s.days[day.AddDate(0, 0, -1)], s.days[day]
	if s.plays != 4 || len(s.songs) != 2 || before == nil || after == nil ||
		before.heard != 108*time.Second || after.heard != 82346*time.Millisecond ||
		len(before.songs) != 2 || len(after.songs) != 2 ||
		!slices.Equal(before.byEnd, []bool{false, false}) || !slices.Equal(after.byEnd, []bool{true, true}) ||
		after.songs[0].Name != "普通包" || after.songs[1].ID != "s" {
		t.Fatalf("local days: %+v, %+v, totals: %+v", before, after, s)
	}
}

// Restored artwork can reach the cover cache from a day even when its song never ranks in a span.
func TestListeningCalendarImportedCovers(t *testing.T) {
	day := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	for cover, keep := range map[string]bool{
		"https://i.scdn.co/image/cover":                   true,
		"https://image-cdn-ak.spotifycdn.com/image/cover": true,
		"https://i.scdn.co.example.org/image/cover":       false,
		"http://i.scdn.co/image/cover":                    false,
		"https://example.org/?x=.scdn.co":                 false,
	} {
		rows := []history.Play{{TS: day, MSPlayed: new(int64(30000)), TrackURI: "spotify:track:a",
			MySpotify: history.Details{ImportBatchID: "batch", AlbumCover: cover}}}
		s := statsFor(rows, day)[0]
		if (s.days[day].top.Album.PicURL != "") != keep || rows[0].MySpotify.AlbumCover != cover {
			t.Fatalf("unexpected restored artwork for %q", cover)
		}
	}
}

// In Newfoundland a rollback crossed midnight, splitting both local dates into two ranges of instants.
func TestListeningCalendarRepeatedMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/St_Johns")
	if err != nil {
		t.Fatal(err)
	}
	nov := time.Date(2009, 11, 1, 0, 0, 0, 0, time.UTC)
	var rows []history.Play
	for i, at := range []time.Duration{149 * time.Minute, 150*time.Minute + 30*time.Second, 160 * time.Minute, 211 * time.Minute} {
		rows = append(rows, history.Play{TS: nov.Add(at), MSPlayed: new(int64(30000)), TrackName: fmt.Sprint(i)})
	}
	s := statsFor(rows, nov.AddDate(0, 0, 27).Add(12*time.Hour).In(zone))
	if s[0].plays != 2 || len(s[0].days) != 1 || s[2].plays != 4 {
		t.Fatalf("unexpected totals over rollback: %+v", s)
	}
	for i, date := range []time.Time{nov.AddDate(0, 0, -1), nov} {
		d := s[2].days[date]
		if d == nil || len(d.songs) != 2 || d.songs[0].Name != fmt.Sprint(i) || d.songs[1].Name != fmt.Sprint(i+2) || d.top != nil {
			t.Fatalf("day %v lost its earlier plays or ranked an unlocatable song: %+v", date, d)
		}
	}
}

// A skipped midnight in Santiago used to blank 27 of the 28 days and repeat the previous date.
func TestListeningCalendarSkippedMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 9, 8, 23, 0, 0, 0, zone)
	today := time.Date(2024, 9, 8, 0, 0, 0, 0, time.UTC)
	var plays []statsPlay
	for i := -1; i <= 28; i++ {
		// Each play at 23:00 local time has the following date in UTC.
		at := now.AddDate(0, 0, -i).UTC()
		plays = append(plays, statsPlay{At: at, Heard: time.Minute, Track: statsSong("a", "四季", "1", "x")})
	}
	a := listeningApp(now, plays)
	s := a.statsOf[0]
	if s.plays != 28 || len(s.days) != 28 || s.today != today {
		t.Fatalf("%v: %d plays over %d days", s.today, s.plays, len(s.days))
	}
	for i := range 28 {
		if d := s.days[today.AddDate(0, 0, -i)]; d == nil || len(d.songs) != 1 {
			t.Fatalf("lost or duplicated a play %d days ago", i)
		}
	}
	tt := ui.NewTester(a.view, 1200, 820)
	tt.Frame()
	click(t, tt, shortDate(now, true))
	if a.route.day != today {
		t.Fatalf("opened %v, want %v", a.route.day, today)
	}
}

// Scrolling to leap day replays just its songs, including repeats, and
// Back and Forward preserve the selected year and visible weeks.
func TestListeningCalendarReplay(t *testing.T) {
	today := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	day := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "一张相片", "1", "x"), statsSong("b", "宝船", "2", "y")
	a := listeningApp(today.Add(time.Hour), []statsPlay{
		{At: day, Track: one, Heard: time.Minute},
		{At: day.Add(2 * time.Hour), Track: one, Heard: 30 * time.Second},
		{At: day.Add(time.Hour), Track: two, Heard: time.Minute},
		{At: today, Track: statsSong("c", "晴天", "3", "z"), Heard: time.Hour},
	})
	tt := ui.NewTester(a.view, 880, 780)
	tt.Frame()
	click(t, tt, "全部")
	if a.weekScroll.X != 0 {
		t.Fatal("early in the year the calendar should start in January")
	}
	click(t, tt, "上一年")
	// A past year opens at its last week, even in a narrow window.
	end := calendarTarget(t, tt, time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC))
	if a.weekScroll.X <= 0 || a.weekScroll.MaxX-a.weekScroll.X > 1 {
		t.Fatal("the calendar did not open at the end of 2024")
	}
	scrollCalendar(tt, end, -a.weekScroll.MaxX)
	click(t, tt, shortDate(day, true))
	if a.route.day != day || a.pl.Current() != nil {
		t.Fatal("opening the day should show its songs without starting playback")
	}
	click(t, tt, two.Name)
	q := a.pl.Queue()
	order, at := a.pl.PlayOrder()
	if len(q) != 3 || q[0].ID != "a" || q[1].ID != "b" || q[2].ID != "a" || !slices.Equal(order, []int{0, 1, 2}) || at != 1 {
		t.Fatalf("day's queue %+v, order %v, start %d", q, order, at)
	}
	click(t, tt, "播放全部")
	if _, at = a.pl.PlayOrder(); at != 0 || a.pl.Current().ID != one.ID {
		t.Fatal("play all did not start with the first play")
	}
	click(t, tt, "返回")
	if !a.route.day.IsZero() || a.statsYear != 2024 {
		t.Fatal("back lost the calendar year")
	}
	click(t, tt, "前进")
	if a.route.day != day {
		t.Fatal("forward lost the selected day")
	}
	click(t, tt, "返回")
	// Returning used to jump to December, leaving February off screen.
	click(t, tt, shortDate(day, true))
	if a.route.day != day {
		t.Fatal("back lost the visible weeks")
	}
	click(t, tt, "返回")
	click(t, tt, "下一年")
	click(t, tt, shortDate(today, true))
	click(t, tt, "晴天")
	if q := a.pl.Queue(); len(q) != 1 || q[0].ID != "c" {
		t.Fatalf("today's queue: %+v", q)
	}
}

// Moving across the grid shows minutes and plays immediately, with the
// same empty tip after scrolling to the padding at either end of a year.
func TestListeningCalendarHover(t *testing.T) {
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	song := statsSong("a", "宝船", "1", "x")
	a := listeningApp(today.Add(2*time.Hour), []statsPlay{
		// A real play in a padding cell used to leak into the next year.
		{At: time.Date(2025, 12, 29, 0, 0, 0, 0, time.Local), Track: song, Heard: time.Minute},
		{At: today.AddDate(0, 0, -2), Track: song, Heard: 30 * time.Second},
		{At: today, Track: song, Heard: 35 * time.Minute},
		{At: today.Add(time.Hour), Track: song, Heard: 40 * time.Minute},
	})
	a.statsSpan = 2
	tt := ui.NewTester(a.view, 1200, 720)
	tt.Frame()
	hasTip := func() bool {
		for _, node := range tt.AccessAll() {
			if node.Role == ui.RoleTooltip {
				return true
			}
		}
		return false
	}
	hover := func(day time.Time) ui.Rect {
		t.Helper()
		r := hoverCalendar(t, tt, day)
		if !hasTip() {
			t.Fatalf("no immediate response on %v", day)
		}
		switch day {
		case today:
			if !tt.HasText(fmt.Sprintf(l10n.T("%d 分钟"), 75)) || !tt.HasText(l10n.Count("playCount", 2)) {
				t.Fatal("the tip lost the total minutes or the repeat play")
			}
		case today.AddDate(0, 0, -2):
			if !tt.HasText(l10n.T("不足 1 分钟")) || !tt.HasText(l10n.Count("playCount", 1)) {
				t.Fatal("a short play should still count")
			}
		default:
			if !tt.HasText(l10n.T("暂无数据")) || tt.HasText(l10n.Count("playCount", 0)) {
				t.Fatalf("empty day %v should have the no-data tip", day)
			}
		}
		return r
	}
	// Even on a wide screen, the initial window ends with this week.
	if a.weekScroll.X <= 0 || a.weekScroll.X >= a.weekScroll.MaxX {
		t.Fatal("the calendar should have weeks on both sides of the current window")
	}
	here := hover(today)
	for _, offset := range []int{-1, -2, -3, 1} {
		hover(today.AddDate(0, 0, offset))
	}
	scrollCalendar(tt, here, -a.weekScroll.MaxX)
	first := hover(time.Date(2025, 12, 29, 0, 0, 0, 0, time.Local))
	scrollCalendar(tt, first, a.weekScroll.MaxX)
	hover(time.Date(2027, 1, 3, 0, 0, 0, 0, time.Local))
	tt.Move(1, 1)
	tt.Frame()
	if hasTip() {
		t.Fatal("tooltip stuck after leaving the calendar")
	}
}

// Across spans the preview follows the hovered day, even outside the
// last four weeks, and clears its song when the pointer reaches a gap.
func TestListeningCalendarPreview(t *testing.T) {
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	one := statsSong("one", "四季", "1", "a")
	two := statsSong("two", "宝船", "2", "b")
	one.Artists = append(one.Artists, spotify.Artist{ID: "3", Name: "歌手3"})
	a := newTestApp()
	var plays []statsPlay
	for _, ago := range []int{0, 75} {
		day := today.AddDate(0, 0, -ago)
		plays = append(plays,
			statsPlay{At: day, Heard: time.Minute, Track: one},
			statsPlay{At: day.Add(time.Hour), Heard: time.Minute, Track: one},
			statsPlay{At: day.Add(2 * time.Hour), Heard: 9 * time.Minute, Track: two},
			statsPlay{At: day.AddDate(0, 0, -1), Heard: time.Minute, Track: two})
	}
	spans := calendarStats(plays, today.Add(3*time.Hour))
	for i, s := range spans {
		a.statsSpan = i
		// Isolate the calendar so a title in the rankings cannot pass the test.
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.listeningCalendar(c, s, calendarMaxWidth)
		}, 800, 480)
		tt.Frame()
		day := today
		if i != 0 {
			day = day.AddDate(0, 0, -75)
		}
		for j, song := range []*spotify.Track{&one, &two, nil} {
			hoverCalendar(t, tt, day.AddDate(0, 0, -j))
			if song == nil {
				if tt.HasText(one.Name) || tt.HasText(two.Name) || !tt.HasText(l10n.T("暂无数据")) {
					t.Fatalf("span %d retained a song over an empty day", i)
				}
			} else if !tt.HasText(song.Name) || !tt.HasText(song.ArtistNames()) {
				t.Fatalf("span %d: moving to day %d did not update the top song and its artists", i, j)
			}
		}
	}
}

// Opening a day from its cover or a scrolled year still queues every
// play in that day, including repeats beyond the top 50.
func TestListeningCalendarSpans(t *testing.T) {
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	song := statsSong("a", "宝船", "1", "x")
	song.Album.PicURL = "cover"
	var plays []statsPlay
	ages := []int{27, 181, 240}
	for i, ago := range ages {
		day := today.AddDate(0, 0, -ago)
		for j := range maxTopSongs + 1 + i {
			plays = append(plays, statsPlay{At: day.Add(time.Duration(j) * time.Minute), Heard: time.Minute, Track: song})
		}
	}
	a := listeningApp(today, plays)
	cacheDayCover(a, song.Album.PicURL)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for span, label := range []string{"最近 4 周", "最近 6 个月", "全部"} {
		click(t, tt, label)
		if n := statsSpans[span]; n > 0 {
			if _, ok := tt.Find(shortDate(today.AddDate(0, 0, -n), true)); ok {
				t.Fatalf("a day outside the last %d days is still present", n)
			}
		}
		day := today.AddDate(0, 0, -ages[span])
		if span == 0 {
			// The background and its tint must not intercept the day's click.
			r := calendarTarget(t, tt, day)
			x, y := r.X+r.W-22, r.Y+r.H/2
			tt.Move(x, y)
			tt.Frame()
			if !a.route.day.IsZero() || a.pl.Current() != nil || !tt.HasText(l10n.Count("playCount", maxTopSongs+1)) {
				t.Fatal("hover should preview the day without navigation or playback")
			}
			tt.ClickAt(x, y)
			tt.Frame()
		} else {
			if span == 2 {
				// The play 240 days ago starts outside the visible 26 weeks.
				r := calendarTarget(t, tt, today)
				if a.weekScroll.X <= 0 {
					t.Fatal("the year should open on recent weeks")
				}
				scrollCalendar(tt, r, -a.weekScroll.MaxX)
			}
			click(t, tt, shortDate(day, true))
		}
		if a.route.day != day {
			t.Fatalf("span %d opened %v, want %v", span, a.route.day, day)
		}
		click(t, tt, "播放全部")
		if len(a.pl.Queue()) != maxTopSongs+1+span {
			t.Fatalf("span %d: queued %d plays", span, len(a.pl.Queue()))
		}
		click(t, tt, "返回")
	}
}

// With NM_FRAMES set, save the same day in each span and open its songs.
func TestListeningCalendarFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip()
	}
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	one.Album.PicURL = "cover"
	var plays []statsPlay
	for i := range 320 {
		day := today.AddDate(0, 0, -i)
		for j := range (i*11 + 6) % 45 {
			song := one
			if j%3 == 1 {
				song = two
			}
			plays = append(plays, statsPlay{At: day.Add(time.Duration(j) * 3 * time.Minute), Heard: 3 * time.Minute, Track: song})
		}
	}
	a := listeningApp(today.Add(12*time.Hour), plays)
	cacheDayCover(a, one.Album.PicURL)
	tt := ui.NewTester(a.view, 1200, 760)
	tt.Frame()
	for i, name := range []string{"month", "half", "year"} {
		a.statsSpan = i
		tt.Frame()
		hoverCalendar(t, tt, today)
		tt.Advance(time.Second)
		tt.Frame()
		saveTestFrame(t, tt, "listening-"+name+".png")
	}
	click(t, tt, shortDate(today, true))
	saveTestFrame(t, tt, "listening-day.png")
}
