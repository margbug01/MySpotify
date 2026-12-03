package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Clicked while empty, the search field offers the latest searches again:
// choosing one searches it and moves it first, typing offers nothing so
// Enter searches what was typed, and the last option forgets them all.
func TestSearchFieldOffersRecentSearches(t *testing.T) {
	defer func(old func(*app, string)) { startSearch = old }(startSearch)
	var searched []string
	startSearch = func(a *app, q string) { a.searched = q; searched = append(searched, q) }

	a := newTestApp()
	a.searches = []string{"晴天", "陈奕迅"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("陈奕迅"); err != nil {
		t.Fatal("the field offers no recent searches: ", err)
	}
	tt.Frame()
	if !slices.Equal(searched, []string{"陈奕迅"}) || !slices.Equal(a.searches, []string{"陈奕迅", "晴天"}) {
		t.Fatalf("searched %v, recent %v", searched, a.searches)
	}

	// Typed, Enter searches the text, though a recent search starts with it.
	a.query = ""
	tt.Click("搜索")
	tt.Frame()
	tt.Type("晴")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if searched[len(searched)-1] != "晴" || a.searches[0] != "晴" {
		t.Fatalf("Enter searched %v, recent %v", searched, a.searches)
	}

	a.query = ""
	tt.Click("搜索")
	tt.Frame()
	if err := tt.Click("清除搜索记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.searches) != 0 {
		t.Errorf("recent searches %v after clearing them", a.searches)
	}
	tt.Click("搜索")
	tt.Frame()
	if tt.HasText("清除搜索记录") {
		t.Error("with nothing to offer, the field still opens a popup")
	}
}

// A search said again, in any case, moves up instead of showing twice, and
// only the latest ten are kept.
func TestNoteSearchKeepsTheLatestOnce(t *testing.T) {
	a := newTestApp()
	for _, q := range []string{"a", "b", "A"} {
		a.noteSearch(q)
	}
	if !slices.Equal(a.searches, []string{"A", "b"}) {
		t.Fatalf("recent %v", a.searches)
	}
	for i := range 20 {
		a.noteSearch(string(rune('c' + i)))
	}
	if len(a.searches) != maxSearches || a.searches[0] != "v" {
		t.Errorf("kept %d, the latest %q", len(a.searches), a.searches[0])
	}
}
