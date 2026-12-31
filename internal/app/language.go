package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/l10n"
)

var setLocale = mygo.App.SetLocale

// preferredLanguages is swapped in tests so the system fallback is stable.
var preferredLanguages = mygo.App.PreferredLanguages

// effectiveLanguage returns the tag to apply for a language choice: the
// choice itself, or Spanish when following a system language the app does
// not ship, instead of MyGo's fallback to the source language.
func effectiveLanguage(tag string) string {
	if tag == "" && !l10n.Supported(preferredLanguages()) {
		return "es"
	}
	return tag
}

var languageOptions = []struct {
	tag   string
	label string
}{
	{"", ""},
	{"zh-Hans", "简体中文"},
	{"zh-Hant", "繁體中文"},
	{"en", "English"},
	{"es", "Español"},
	{"it", "Italiano"},
	{"ja", "日本語"},
}

func supportedLanguage(tag string) bool {
	for _, opt := range languageOptions {
		if opt.tag == tag {
			return true
		}
	}
	return false
}

// chooseLanguage keeps the choice, while MyGo saves and applies its locale.
func (a *app) chooseLanguage(tag string) {
	if !supportedLanguage(tag) {
		return
	}
	a.settings.Language = tag
	a.settings.save()
	setLocale(effectiveLanguage(tag))
}

// languageChanged rebuilds native menus and refreshes Spotify's headings.
func (a *app) languageChanged() {
	a.setMenu()
	a.setJumpList()
	a.dockSig = ""
	a.traySig = ""
	a.syncDockMenu()
	a.syncTrayMenu()
	if a.signin.win != nil {
		a.signin.win.SetTitle(l10n.T("登录 Spotify"))
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.SetTitle(appName + " · " + l10n.T("迷你播放器"))
	}
	if a.desk != nil && a.desk.win != nil {
		a.desk.win.SetTitle(l10n.T("桌面歌词"))
	}
	a.reloadLocalizedPages()
	if a.pl != nil {
		a.pl.ReloadLyrics()
	}
	a.redraw()
}

// reloadLocalizedPages keeps the selected facet while replacing localized data.
func (a *app) reloadLocalizedPages() {
	reloadHome := len(a.homeSections) > 0 || a.homeLoading
	a.languageGen++
	a.homeSections, a.homeShortcuts, a.charts = nil, nil, nil
	a.facets, a.sectionAll = nil, nil
	a.cats, a.catPages = nil, nil
	a.loading, a.loadErr = nil, nil
	a.credits, a.loadingCr, a.crErr = nil, nil, nil
	a.toast, a.proxyErr, a.upd.err = "", "", ""
	if reloadHome {
		a.loadHome()
	}
	if a.homeFacet != "" {
		a.loadFacet(a.homeFacet)
	}
	switch a.route.page {
	case pageBrowse:
		a.loadCategories()
	case pageCategory:
		a.loadCategory(a.route.category)
	case pageUser:
		a.loadUser(a.route.user)
	case pageSection:
		a.loadSection(a.route.section)
	case pageTrack:
		a.loadCredits(a.route.track)
	}
	if a.creditsOf.open {
		a.loadCredits(a.creditsOf.track.ID)
	}
}

// spanishMonths are the abbreviated month names used in short Spanish dates.
var spanishMonths = [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}

func shortDate(day time.Time, year bool) string {
	if l10n.Language() == l10n.LangES {
		if year {
			return fmt.Sprintf("%d %s %d", day.Day(), spanishMonths[day.Month()-1], day.Year())
		}
		return fmt.Sprintf("%d %s", day.Day(), spanishMonths[day.Month()-1])
	}
	return day.Format(shortDateLayout(year))
}

func shortDateLayout(year bool) string {
	switch l10n.Language() {
	case l10n.LangIT:
		if year {
			return "2/1/2006"
		}
		return "2/1"
	case l10n.LangEN:
		if year {
			return "Jan 2, 2006"
		}
		return "Jan 2"
	}
	if year {
		return "2006年1月2日"
	}
	return "1月2日"
}

func shortMonth(day time.Time) string {
	if l10n.Language() == l10n.LangES {
		return spanishMonths[day.Month()-1]
	}
	if l10n.Language() == l10n.LangIT {
		return [...]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"}[day.Month()-1]
	}
	if l10n.English() {
		return day.Format("Jan")
	}
	return fmt.Sprintf("%d月", day.Month())
}

func dailyMonth(day time.Time) string {
	if l10n.English() {
		return day.Format("Jan · Mon")
	}
	return shortMonth(day) + " · " + weekday(day)
}

func dailyDate(day time.Time) string {
	if l10n.Language() == l10n.LangES || l10n.Language() == l10n.LangIT {
		return fmt.Sprintf("%s %d/%d", weekday(day), day.Day(), day.Month())
	}
	if l10n.English() {
		return day.Format("Mon, Jan 2")
	}
	return fmt.Sprintf("%d月%d日 %s", day.Month(), day.Day(), weekday(day))
}
