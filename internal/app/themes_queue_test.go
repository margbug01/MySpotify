package app

import (
	"fmt"
	"image/color"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Selecting a custom theme applies its palette and popover colors, and unknown
// theme IDs fall back cleanly to the default appearance palette.
func TestThemeSelectionAndFallback(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.homeSections = testSections(2)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()

	defaultPal := paletteFor(ui.LightTheme())
	if a.pal.bg != defaultPal.bg {
		t.Fatalf("default bg = %v, want %v", a.pal.bg, defaultPal.bg)
	}

	for _, tc := range []struct {
		id   string
		dark bool
	}{
		{"catppuccin-mocha", true},
		{"catppuccin-latte", false},
		{"gruvbox-dark", true},
		{"tokyo-night", true},
		{"nord", true},
	} {
		a.settings.Theme = tc.id
		tt.Frame()
		want, ok := lookupTheme(tc.id)
		if !ok {
			t.Fatalf("missing theme %q", tc.id)
		}
		if a.pal.bg != want.pal.bg || a.pal.accent != want.pal.accent || a.pal.dark != tc.dark {
			t.Errorf("theme %q: got bg=%v accent=%v dark=%v, want bg=%v accent=%v dark=%v",
				tc.id, a.pal.bg, a.pal.accent, a.pal.dark, want.pal.bg, want.pal.accent, tc.dark)
		}
		pop := popoverColorsFor(a.pal)
		if pop.fill != want.pal.popFill {
			t.Errorf("theme %q: popover fill = %v, want %v", tc.id, pop.fill, want.pal.popFill)
		}
	}

	a.settings.Theme = "no-such-theme"
	tt.Frame()
	if a.pal.bg != defaultPal.bg {
		t.Errorf("unknown theme did not fall back: got %v, want %v", a.pal.bg, defaultPal.bg)
	}
}

// Choosing a custom appearance mode in settings clears an active color theme
// so the user returns to the default light, dark, or system palette.
func TestAppearanceModeClearsCustomTheme(t *testing.T) {
	var gotSource mygo.ThemeSource
	prev := setThemeSource
	setThemeSource = func(s mygo.ThemeSource) { gotSource = s }
	defer func() { setThemeSource = prev }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Theme = "nord"
	a.settings.applyAppearance()
	if gotSource != mygo.ThemeDark {
		t.Fatalf("nord theme polarity = %v, want dark", gotSource)
	}
	a.route = route{page: pageSettings}
	tt := ui.NewTester(a.view, 1200, 1200)
	tt.Frame()

	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.Theme != "" {
		t.Errorf("expected custom theme cleared, got %q", a.settings.Theme)
	}
	if a.settings.Appearance != "light" {
		t.Errorf("appearance = %q, want light", a.settings.Appearance)
	}
	if gotSource != mygo.ThemeLight {
		t.Errorf("light appearance polarity = %v, want light", gotSource)
	}
}

// Disabling Now Playing animations opens and closes immediately with no
// transition frames left pending, while speed options scale duration.
func TestNowPlayingAnimationModes(t *testing.T) {
	a, tt := genieApp(t, 1180, 780)
	a.settings.NPAnim = npAnimNone
	tt.Frame()

	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	open, settled := a.npOpen, a.npSettleDuration() == 0
	if !open || !settled {
		t.Fatalf("none mode: open=%v settled=%v", open, settled)
	}
	if got := a.genieAmount(tt.Now()); got != 0 {
		t.Errorf("none mode open amount = %v, want 0", got)
	}

	a.back()
	tt.Frame()
	if a.npOpen || a.backdropCache.canvas != nil {
		t.Errorf("none mode did not close and release backdrop immediately: open=%v canvas=%v", a.npOpen, a.backdropCache.canvas)
	}
	if got := a.genieAmount(tt.Now()); got != 1 {
		t.Errorf("none mode closed amount = %v, want 1", got)
	}
	// The page underneath may finish its scroll-edge fade after remounting,
	// so verify the rest state settles promptly without any Now Playing delay.
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Error("none mode still asks for frames after closing")
	}

	a.settings.NPAnim = npAnimGenie
	a.settings.NPAnimSpeed = "fast"
	fast := a.npDuration()
	a.settings.NPAnimSpeed = ""
	normal := a.npDuration()
	a.settings.NPAnimSpeed = "slow"
	slow := a.npDuration()
	if !(fast < normal && normal < slow) {
		t.Errorf("expected fast < normal < slow durations, got %v, %v, %v", fast, normal, slow)
	}
}

// Slide and fade transitions animate Now Playing without leaving the layer
// open once settled.
func TestNowPlayingAlternativeAnimations(t *testing.T) {
	for _, style := range []string{npAnimSlide, npAnimFade} {
		t.Run(style, func(t *testing.T) {
			a, tt := genieApp(t, 1180, 780)
			a.settings.NPAnim = style
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			// Unposed while closed, it once opened at once, without its way in.
			middle := func() color.Color { return tt.Image().At(590, 300) }
			page := middle()
			if err := tt.Click("打开正在播放"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if middle() != page {
				t.Error("Now Playing covers the page as soon as it is clicked")
			}
			if !a.npOpen {
				t.Fatal("Now Playing did not open")
			}
			tt.Advance(a.npSettleDuration() + 50*time.Millisecond)
			tt.Frame()
			if middle() == page {
				t.Error("Now Playing does not cover the page once open")
			}
			a.back()
			tt.Frame()
			tt.Advance(a.npSettleDuration() + 50*time.Millisecond)
			tt.Frame()
			if a.npOpen {
				t.Fatal("Now Playing did not close")
			}
			if tt.FramePending() {
				t.Errorf("%s: still asking for frames after settling closed", style)
			}
		})
	}
}

// Clicking the player bar's queue button toggles the right-hand queue sidebar
// without opening full-screen Now Playing, lets tracks be played from it, and
// closes from its close button.
func TestQueueSidebarToggleAndPlay(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.homeSections = testSections(2)
	var tracks []spotify.Track
	for i := range 8 {
		tracks = append(tracks, spotify.Track{ID: strconv.Itoa(i + 1), Name: fmt.Sprintf("队列歌曲%02d", i), Duration: 200000})
	}
	a.pl.Cue(tracks)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("播放队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.queueOpen {
		t.Fatal("queue sidebar did not open")
	}
	if a.nowPlaying {
		t.Fatal("queue button should open the sidebar, not full-screen Now Playing")
	}
	if err := tt.Click("队列歌曲03"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "队列歌曲03" {
		t.Fatalf("playing %q, want 队列歌曲03", got)
	}
	if !a.queueOpen {
		t.Fatal("queue sidebar closed after selecting a track")
	}
	if err := tt.Click("收起待播清单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.queueOpen {
		t.Fatal("queue sidebar did not close from close button")
	}
}

// On a narrow window the queue opens as a drawer that Escape closes.
func TestQueueDrawerEscapeOnNarrowWindow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.homeSections = testSections(2)
	a.pl.Cue([]spotify.Track{{ID: "1", Name: "窄窗歌曲", Duration: 180000}})
	tt := ui.NewTester(a.view, 880, 620)
	tt.Frame()

	if err := tt.Click("播放队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.queueOpen {
		t.Fatal("queue drawer did not open")
	}
	if queueDockedWidth(880) != 0 {
		t.Fatalf("expected drawer mode at width 880, got docked width %v", queueDockedWidth(880))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.queueOpen {
		t.Fatal("Escape did not close the queue drawer")
	}
}
