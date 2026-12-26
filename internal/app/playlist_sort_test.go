package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// sortTracks puts the tracks in the order asked, letters' case aside, keeps
// those that tie in the order they are listed in, even last first, and
// orders only the matches of a filter when it has any.
func TestSortTracks(t *testing.T) {
	tr := func(name, artist, album string, ms int64) spotify.Track {
		t := spotify.Track{Name: name, Album: spotify.Album{Name: album}, Duration: ms}
		if artist != "" {
			t.Artists = []spotify.Artist{{Name: artist}}
		}
		return t
	}
	tracks := []spotify.Track{
		tr("beta", "Zed", "Two", 200),
		tr("Alpha", "amy", "One", 300),
		tr("alpha", "", "One", 100),
		tr("Gamma", "Zed", "Three", 100),
	}
	for _, it := range []struct {
		by   sortKey
		desc bool
		orig []int
		want []int
	}{
		{sortTitle, false, nil, []int{1, 2, 0, 3}},  // Alpha and alpha tie: listed order
		{sortTitle, true, nil, []int{3, 0, 1, 2}},   // the tie keeps listed order here too
		{sortArtist, false, nil, []int{2, 1, 0, 3}}, // no artist first, amy before Zed
		{sortAlbum, false, nil, []int{1, 2, 3, 0}},  // One, One, Three, Two
		{sortLength, false, nil, []int{2, 3, 0, 1}},
		{sortLength, true, nil, []int{1, 0, 2, 3}},
		{sortTitle, false, []int{3, 0, 2}, []int{2, 0, 3}}, // the matches only
	} {
		orig := slices.Clone(it.orig)
		got := sortTracks(tracks, orig, it.by, it.desc)
		if !slices.Equal(got, it.want) {
			t.Errorf("sortTracks(by %d, desc %v, %v) = %v, want %v", it.by, it.desc, it.orig, got, it.want)
		}
		if !slices.Equal(orig, it.orig) {
			t.Errorf("sortTracks changed the matches it was given: %v, was %v", orig, it.orig)
		}
	}
}

// The sort button puts a playlist's songs in order and the play button's
// queue follows it; "Reverse order" turns it round, "Original order" gives
// the playlist's own back, and leaving the page leaves the sort.
func TestPlaylistSortRows(t *testing.T) {
	a := filterApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	pick := func(button, item string) {
		t.Helper()
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
	}
	queued := func() (first, last string) {
		t.Helper()
		if err := tt.Click("播放"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		q := a.pl.Queue()
		if len(q) != len(a.playlists["42"].Tracks) {
			t.Fatalf("play queued %d songs, want all %d", len(q), len(a.playlists["42"].Tracks))
		}
		return q[0].Name, q[len(q)-1].Name
	}

	pick("排序", "歌名")
	if first, last := queued(); first != "Track 10" || last != "晴天" {
		t.Errorf("sorted by name the queue runs from %q to %q, want Track 10 to 晴天", first, last)
	}
	pick("排序", "倒序")
	if first, last := queued(); first != "晴天" || last != "Track 10" {
		t.Errorf("sorted last first the queue runs from %q to %q, want 晴天 to Track 10", first, last)
	}
	pick("排序", "原顺序")
	if first, _ := queued(); first != "晴天" {
		t.Errorf("with the sort off the queue starts at %q, want the playlist's first, 晴天", first)
	}
	pick("排序", "时长")
	pick("排序", "倒序")
	a.leave()
	if a.plSort != sortNone || a.plDesc {
		t.Errorf("the sort stayed after the page was left: %v, last first %v", a.plSort, a.plDesc)
	}
}

// Sorted, the rows keep the numbers of their places in the playlist, and a
// click on one plays the songs in the order shown, from that one.
func TestPlaylistSortKeepsNumbersAndPlaysAsShown(t *testing.T) {
	a := filterApp()
	tt := ui.NewTester(a.view, 1200, 1200)
	tt.Frame()
	if err := tt.Click("排序"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("歌名"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	// A row's label comes first among its texts, then its number.
	texts := tt.Texts()
	at := slices.Index(texts, "Under the Weather")
	if at < 0 || at+1 >= len(texts) || texts[at+1] != "3" {
		t.Fatalf("the row of the third song does not say 3: %q", texts)
	}
	if err := tt.Click("Under the Weather"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pl := a.playlists["42"]
	want := tracksAt(pl.Tracks, sortTracks(pl.Tracks, nil, sortTitle, false))
	q := a.pl.Queue()
	if len(q) != len(want) {
		t.Fatalf("the click queued %d songs, want %d", len(q), len(want))
	}
	for i := range q {
		if q[i].ID != want[i].ID {
			t.Fatalf("the queue's song %d is %q, want %q as the rows show", i, q[i].Name, want[i].Name)
		}
	}
	if cur := a.pl.Current(); cur == nil || cur.Name != "Under the Weather" {
		t.Errorf("the click played %v, want the song clicked", cur)
	}
}

// Albums keep the order they have: their page has no sort.
func TestAlbumHasNoSort(t *testing.T) {
	a := filterApp()
	pl := a.playlists["42"]
	pl.ID = "spotify:album:9"
	a.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, playlist: pl.ID}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("排序"); ok {
		t.Error("an album's page offers a sort")
	}
}
