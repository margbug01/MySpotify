package app

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

// maxSearches is how many of the listener's searches the search field
// offers again.
const maxSearches = 10

// clearSearches is the value of the option that forgets them all; no
// search starts with a NUL.
const clearSearches = "\x00clear"

// startSearch runs a search; tests replace it, to search nothing.
var startSearch = (*app).runSearch

// loadSearches reads the searches kept in searches.json, the latest first.
func loadSearches() (searches []string) {
	if path, err := playedPath("searches.json"); err == nil {
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &searches)
		}
	}
	return searches
}

// noteSearch puts q first among the searches, once, case aside.
func (a *app) noteSearch(q string) {
	rest := slices.DeleteFunc(slices.Clone(a.searches), func(s string) bool { return strings.EqualFold(s, q) })
	a.searches = append([]string{q}, rest[:min(len(rest), maxSearches-1)]...)
	a.keepPlayed("searches.json", a.searches)
}

// searchField is the sidebar's search field. Clicked, or Down pressed,
// it offers the latest searches again, as Spotify's apps do, and a way to
// forget them, as it does once emptied; while it holds what the listener
// typed, it offers nothing, so Enter searches that.
func (a *app) searchField(c *ui.Context) {
	p := a.pal
	cb := ui.ComboboxBase(c.Key("search"), &a.query)
	cb.Input.Bind(&a.searchBox).Grow(1).Placeholder(l10n.T("搜索歌曲、歌手")).FontSize(13).Label(l10n.T("搜索"))
	if cb.Input.Submitted() && strings.TrimSpace(a.query) != "" {
		cb.SetOpen(false)
		a.search(strings.TrimSpace(a.query))
	}
	// Built while typing too, with no options, so that the options of
	// before are gone and Enter can't choose one.
	cb.Popup(func(panel ui.Element) {
		if len(a.searches) == 0 || cb.Filtering() && a.query != "" {
			return
		}
		panel.Padding(4).Radius(9).Background(p.bg).
			Border(1, p.hairline).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.18))
		item := func(value, label string, icon *ui.SVG) {
			row := cb.Item(value).Row().Height(30).PaddingX(8).Gap(8).Radius(6).AlignItems(ui.Center)
			if row.Highlighted() {
				row.Background(p.hover)
			}
			row.Children(func() {
				ui.Icon(c, icon).Size(14, 14).TextColor(p.muted)
				ui.Text(c, label).FontSize(13).TextColor(p.text).Grow(1).MaxLines(1)
			})
		}
		for _, s := range a.searches {
			item(s, s, iconRecent)
		}
		item(clearSearches, l10n.T("清除搜索记录"), iconX)
	})
	switch v, ok := cb.Chosen(); {
	case !ok:
	case v == clearSearches:
		a.searches = nil
		a.keepPlayed("searches.json", []string{})
	default:
		a.query = v
		a.search(v)
	}
}
