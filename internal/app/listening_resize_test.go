package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

// Shrinking a year from January or crossing into Monday used to hide the latest play.
func TestListeningCalendarFollowWeek(t *testing.T) {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	today := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	plays := []statsPlay{
		{At: january, Track: statsSong("a", "四季", "1", "x"), Heard: time.Minute},
		{At: today, Track: statsSong("b", "宝船", "2", "y"), Heard: time.Minute},
	}
	a := listeningApp(today, plays)
	a.statsSpan = 2
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	open := func(day time.Time) {
		t.Helper()
		click(t, tt, shortDate(day, true))
		if a.route.day != day {
			t.Fatalf("opened %v, want %v", a.route.day, day)
		}
		click(t, tt, l10n.T("返回"))
	}
	tt.SetSize(880, 780)
	tt.Frame()
	open(today)
	today = today.AddDate(0, 0, 7)
	plays[1].At = today
	a.statsOf = calendarStats(plays, today)
	tt.Frame()
	open(today)

	// Widening the window now fits both January and today. Keep the user's
	// choice of January even when the window narrows again.
	scrollCalendar(tt, calendarTarget(t, tt, today), -a.weekScroll.MaxX)
	tt.SetSize(1200, 780)
	tt.Frame()
	tt.SetSize(880, 780)
	tt.Frame()
	open(january)
}

// A narrow six-month calendar keeps today reachable across resizes and scrolls back to the first day.
func TestListeningCalendarResize(t *testing.T) {
	today := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	first := today.AddDate(0, 0, -181)
	a := listeningApp(today.Add(time.Hour), []statsPlay{
		{At: first, Track: statsSong("a", "宝船", "1", "x"), Heard: 2 * time.Minute},
		{At: today, Track: statsSong("b", "四季", "2", "y"), Heard: 5 * time.Minute},
	})
	a.statsSpan = 1
	tt := ui.NewTester(a.view, 880, 780)
	tt.Frame()
	hover := func(day time.Time) ui.Rect {
		t.Helper()
		r := hoverCalendar(t, tt, day)
		if !tt.HasText(a.statsOf[1].days[day].summary()) || !a.route.day.IsZero() {
			t.Fatalf("hover did not preview %v at %v, scroll %v of %v", day, r, a.halfScroll.X, a.halfScroll.MaxX)
		}
		return r
	}
	open := func(day time.Time) {
		t.Helper()
		r := hover(day)
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		if a.route.day != day {
			t.Fatalf("opened %v, want %v", a.route.day, day)
		}
	}
	back := l10n.T("返回")
	open(today)
	click(t, tt, back)
	tt.SetSize(1200, 780)
	tt.Frame()
	hover(first)
	tt.SetSize(880, 780)
	tt.Frame()
	open(today)
	click(t, tt, back)
	scrollCalendar(tt, hover(today), -1200)
	if tt.HasText(a.statsOf[1].days[today].summary()) {
		t.Fatal("scrolling back left today's preview under the pointer")
	}
	open(first)
	click(t, tt, back)
	arrow := func(label string) {
		t.Helper()
		click(t, tt, l10n.T("听歌足迹")+l10n.T(label))
		tt.Advance(time.Second)
		tt.Frame()
	}
	arrow("：向右滑动")
	if a.halfScroll.X < a.halfPitch*4-1 || a.halfScroll.X > a.halfPitch*4+1 {
		t.Fatalf("arrow didn't advance four weeks: %v", a.halfScroll.X)
	}
	arrow("：向左滑动")
	open(first)
	click(t, tt, back)
	a.settings.Zoom = 1.5
	tt.SetSize(1320, 870)
	tt.Frame()
	open(first)
	click(t, tt, back)

	// The calendar used to reserve the sidebar's width even after zoom
	// tucked it away. At 125% both ends should be reachable without scrolling.
	a.settings.Zoom = 1.25
	tt.SetSize(1080, 870)
	tt.Frame()
	hover(first)
	open(today)
	click(t, tt, back)
	a.settings.Zoom = 1.5
	tt.SetSize(972, 870)
	tt.Frame()
	arrow("：向右滑动")
	arrow("：向右滑动")
	open(today)
}
