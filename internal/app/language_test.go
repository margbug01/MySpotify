package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Headless testers have no application locale event loop.
func testLanguage(t *testing.T, tag string) {
	t.Helper()
	previous := i18n.Locale()
	t.Setenv("MYGO_LOCALE", tag)
	i18n.SetLocaleFunc(func() string {
		if locale := os.Getenv("MYGO_LOCALE"); locale != "" {
			return locale
		}
		return "zh-Hans"
	})
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return previous }) })
}

// Selecting a language applies its tag and persists it without changing other choices.
func TestLanguageSelection(t *testing.T) {
	testLanguage(t, "zh-Hans")
	old := setLocale
	oldPreferred := preferredLanguages
	defer func() { setLocale = old; preferredLanguages = oldPreferred }()
	var tags []string
	setLocale = func(tag string) { tags = append(tags, tag); t.Setenv("MYGO_LOCALE", tag) }
	preferredLanguages = func() []string { return []string{"fr-FR"} }
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Volume = 0.37
	a.open(route{page: pageSettings})
	tt := ui.NewTester(a.view, 1180, 1000)
	tt.Frame()
	readSaved := func() settings {
		t.Helper()
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err := json.Unmarshal(b, &saved); err != nil {
			t.Fatal(err)
		}
		return saved
	}
	selectLanguage := func(trigger, option string) {
		t.Helper()
		if err := tt.Click(trigger); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		if option == "" {
			tt.Key(0, ui.KeyHome)
			tt.Key(0, ui.KeyEnter)
		} else if err := tt.Click(option); err != nil {
			t.Fatalf("%v; shows %q", err, tt.Texts())
		}
		tt.Frame()
		tt.Frame()
	}

	selectLanguage("界面语言", "English")
	if a.settings.Language != "en" || len(tags) != 1 || tags[0] != "en" {
		t.Fatalf("language %q, applied %v", a.settings.Language, tags)
	}
	if saved := readSaved(); saved.Language != "en" || saved.Volume != 0.37 {
		t.Fatalf("saved language %q, volume %v", saved.Language, saved.Volume)
	}
	selectLanguage("Interface language", "Español")
	if a.settings.Language != "es" || len(tags) != 2 || tags[1] != "es" {
		t.Fatalf("Spanish choice %q, applied %v", a.settings.Language, tags)
	}
	if saved := readSaved(); saved.Language != "es" || saved.Volume != 0.37 {
		t.Fatalf("saved language %q, volume %v", saved.Language, saved.Volume)
	}
	// Following an unsupported system language (fr-FR) shows Spanish.
	selectLanguage("Idioma de la interfaz", "")
	if a.settings.Language != "" || len(tags) != 3 || tags[2] != "es" {
		t.Fatalf("system choice %q, applied %v", a.settings.Language, tags)
	}
	if saved := readSaved(); saved.Language != "" {
		t.Fatalf("saved system language %q, want empty", saved.Language)
	}
	selectLanguage("Idioma de la interfaz", "繁體中文")
	if a.settings.Language != "zh-Hant" || len(tags) != 4 || tags[3] != "zh-Hant" {
		t.Fatalf("traditional choice %q, applied %v", a.settings.Language, tags)
	}
	if saved := readSaved(); saved.Language != "zh-Hant" {
		t.Fatalf("saved language %q, want zh-Hant", saved.Language)
	}
}

// loadSettings keeps valid language tags including zh-Hant and falls back to
// following the system on unknown tags.
func TestLoadSettingsLanguageValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"language":"zh-Hant"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings().Language; got != "zh-Hant" {
		t.Fatalf("valid zh-Hant loaded as %q", got)
	}
	if err := os.WriteFile(path, []byte(`{"language":"xx-Invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings().Language; got != "" {
		t.Fatalf("invalid tag loaded as %q, want empty", got)
	}
}

// Traditional Chinese dates, compact counts, and media actions keep Chinese formatting with zh-Hant terms.
func TestTraditionalChineseFormatting(t *testing.T) {
	testLanguage(t, "zh-Hant")
	day := time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ got, want string }{
		{shortDate(day, false), "11月10日"}, {shortDate(day, true), "2026年11月10日"},
		{dailyMonth(day), "11月 · 星期二"}, {dailyDate(day), "11月10日 星期二"},
		{plays(12000), "1萬"}, {plays(120000000), "1.2億"},
		{mvAction("播放", "影片"), "播放影片"}, {mvAction("播放", "MV"), "播放 MV"},
		{dailyArtists([]spotify.Track{
			{Artists: []spotify.Artist{{Name: "周杰倫"}}},
			{Artists: []spotify.Artist{{Name: "林俊傑"}}},
		}), "周杰倫、林俊傑 等 2 首"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// English dates and compact counts keep their values, and media actions keep their names.
func TestEnglishFormatting(t *testing.T) {
	testLanguage(t, "en")
	day := time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ got, want string }{
		{shortDate(day, false), "Nov 10"}, {shortDate(day, true), "Nov 10, 2026"},
		{dailyMonth(day), "Nov · Tue"}, {dailyDate(day), "Tue, Nov 10"},
		{plays(12000), "12K"}, {plays(120000000), "120M"},
		{mvAction("Show", "Lyrics"), "Show Lyrics"}, {mvAction("Play", "Video"), "Play Video"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// Spanish dates, compact counts and media actions use Spanish conventions.
func TestSpanishFormatting(t *testing.T) {
	testLanguage(t, "es")
	day := time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ got, want string }{
		{shortDate(day, false), "10 nov"}, {shortDate(day, true), "10 nov 2026"},
		{dailyMonth(day), "nov · martes"}, {dailyDate(day), "martes 10/11"},
		{mvAction("Reproducir", "Letra"), "Reproducir Letra"},
		{dailyArtists([]spotify.Track{
			{Artists: []spotify.Artist{{Name: "Bad Bunny"}}},
			{Artists: []spotify.Artist{{Name: "Quevedo"}}},
		}), "Bad Bunny, Quevedo y más · 2 canciones"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
	if got := plays(12000); got != "12\u00a0mil" {
		t.Errorf("plays(12000) = %q, want Spanish compact number", got)
	}
}

// Japanese dates and counts read as Japanese, media actions put the name
// before the verb, and artists are joined with 、.
func TestJapaneseFormatting(t *testing.T) {
	testLanguage(t, "ja")
	day := time.Date(2026, time.November, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ got, want string }{
		{shortDate(day, false), "11月10日"}, {shortDate(day, true), "2026年11月10日"},
		{dailyMonth(day), "11月 · 火曜日"}, {dailyDate(day), "11月10日 火曜日"},
		{plays(12000), "1.2万"}, {plays(120000000), "1.2億"},
		{mvAction("再生", "MV"), "MVを再生"}, {mvAction("閉じる", "動画"), "動画を閉じる"},
		{dailyArtists([]spotify.Track{
			{Artists: []spotify.Artist{{Name: "米津玄師"}}},
			{Artists: []spotify.Artist{{Name: "YOASOBI"}}},
		}), "米津玄師、YOASOBI など · 2 曲"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// A cached home in another language keeps account data but cannot restore its old headings.
func TestHomeCacheLanguage(t *testing.T) {
	testLanguage(t, "zh-Hans")
	a := newTestApp()
	a.homeFile = filepath.Join(t.TempDir(), "home.json")
	a.homeSections = testSections(1)
	a.mine = []spotify.Playlist{{ID: "spotify:playlist:mine", Name: "我的原名"}}
	a.keepHome()
	testLanguage(t, "en")
	b := newTestApp()
	b.homeFile = a.homeFile
	b.restoreHome()
	if b.profile == nil || len(b.mine) != 1 || b.mine[0].Name != "我的原名" {
		t.Fatal("account data was lost or renamed")
	}
	if len(b.homeSections) != 0 {
		t.Fatal("restored headings from the previous language")
	}

	// Legacy empty-language home snapshots only restore headings under zh-CN,
	// never under zh-TW, while preserving account profile and library lists.
	legacy, err := json.Marshal(homeSnapshot{
		Profile:  a.profile,
		Sections: testSections(1),
		Mine:     []spotify.Playlist{{ID: "spotify:playlist:mine", Name: "我的原名"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.homeFile, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	testLanguage(t, "zh-Hant")
	tw := newTestApp()
	tw.homeFile = a.homeFile
	tw.restoreHome()
	if tw.profile == nil || len(tw.mine) != 1 || tw.mine[0].Name != "我的原名" {
		t.Fatal("account data was lost or renamed on legacy cache under zh-TW")
	}
	if len(tw.homeSections) != 0 {
		t.Fatal("restored legacy empty-language headings under zh-TW")
	}
	testLanguage(t, "zh-Hans")
	cn := newTestApp()
	cn.homeFile = a.homeFile
	cn.restoreHome()
	if len(cn.homeSections) != 1 {
		t.Fatalf("legacy empty-language headings under zh-CN: got %d, want 1", len(cn.homeSections))
	}
}

// Switching languages reloads a selected home facet instead of leaving its skeleton forever.
func TestLanguageRefreshKeepsChosenFacet(t *testing.T) {
	testLanguage(t, "en")
	oldFeed := homeFeed
	defer func() { homeFeed = oldFeed }()
	asked := make(chan string, 1)
	homeFeed = func(id string) (*spotify.Home, error) {
		asked <- id
		return &spotify.Home{}, nil
	}
	a := newTestApp()
	a.route = route{page: pageSettings}
	a.homeFacet = "music-chip"
	a.facets = map[string][]spotify.HomeSection{"music-chip": testSections(1)}
	a.loading = map[string]bool{"home:music-chip": true}
	a.languageGen = 4
	a.reloadLocalizedPages()
	select {
	case id := <-asked:
		if id != "music-chip" {
			t.Fatalf("reloaded facet %q", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("selected facet was not reloaded")
	}
	if a.homeFacet != "music-chip" || a.languageGen != 5 || a.facets != nil || a.profile == nil {
		t.Fatal("language refresh lost the selection or kept the old localized data")
	}
}

// With NM_FRAMES set, save English and Italian pages at normal and minimum widths for visual review.
func TestEnglishFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, lang := range []string{"en", "es", "it", "zh-Hant", "ja"} {
		t.Run(lang, func(t *testing.T) { languageFrames(t, dir, lang) })
	}
}

func languageFrames(t *testing.T, dir, lang string) {
	testLanguage(t, lang)
	for _, width := range []int{880, 1180} {
		a := editTestApp()
		a.profile.Nickname = "Alex"
		a.settings = defaultSettings()
		a.settings.Language = lang
		tt := ui.NewTester(a.view, width, 780)
		save := func(name string) {
			t.Helper()
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			file, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%s-%d.png", lang, name, width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, tt.Image())
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, page := range []struct {
			name  string
			route route
		}{
			{"playlist", a.route}, {"settings", route{page: pageSettings}},
		} {
			a.route = page.route
			a.pageScroll = ui.ScrollState{}
			save(page.name)
		}
		tt.SetDark(true)
		save("settings-dark")
		a.pl.Cue([]spotify.Track{{ID: "preview", Name: "A song with a longer title", Artists: []spotify.Artist{{Name: "Original Artist"}}, Duration: 200000}})
		a.nowPlaying, a.npPane = true, paneLyrics
		tt.Move(float32(width)/2, 300)
		save("now-playing")
	}
}

// Lyrics stay traditional only for listeners whose first Chinese is written
// that way; zh-Hans-TW (simplified, region Taiwan) used to count as
// traditional because of its region (#21).
func TestReadsTraditional(t *testing.T) {
	for langs, want := range map[string]bool{
		"zh-Hans-TW":    false,
		"zh-Hans-HK":    false,
		"zh-Hans-CN":    false,
		"zh-Hant-TW":    true,
		"zh-TW":         true,
		"zh-HK":         true,
		"en-US":         false,
		"en-US zh-Hant": true,
	} {
		if got := readsTraditional(strings.Fields(langs)); got != want {
			t.Errorf("readsTraditional(%s) = %v, want %v", langs, got, want)
		}
	}
}
