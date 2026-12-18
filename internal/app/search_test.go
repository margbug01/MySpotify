package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// searchApp is on the results of a search that found 25 songs, an artist,
// and an album, a playlist and a podcast.
func searchApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageSearch}
	a.searched = "陈奕迅"
	for i := range 25 {
		a.results = append(a.results, spotify.Track{ID: fmt.Sprint(i), Name: fmt.Sprint("歌", i+1),
			Artists: []spotify.Artist{{ID: "1", Name: "陳奕迅"}}, Album: spotify.Album{Name: "U87"}, Duration: 200000})
	}
	a.found = []spotify.ArtistCard{{ID: "spotify:artist:1", Name: "陳奕迅"}}
	a.foundAlbums = []spotify.Playlist{{ID: "spotify:album:1", Name: "U87", Note: "专辑"}}
	a.foundLists = []spotify.Playlist{{ID: "spotify:playlist:1", Name: "陈奕迅精选"}}
	a.foundShows = []spotify.Playlist{{ID: "spotify:show:1", Name: "粤语时光"}}
	return a
}

// A search lists its first ten songs, which a click plays; "show all"
// lists the rest, and "show less" folds them again.
func TestSearchFoldsSongs(t *testing.T) {
	a := searchApp()
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if _, ok := tt.Find("歌10"); !ok {
		t.Fatal("the tenth song does not show")
	}
	if _, ok := tt.Find("歌11"); ok {
		t.Fatal("the eleventh song shows before asking")
	}
	if err := tt.Click("歌3"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" || len(a.pl.Queue()) != 1 {
		t.Fatalf("playing %v of %d, want 歌3 alone", cur, len(a.pl.Queue()))
	}

	if err := tt.Click("显示全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("歌11"); !ok {
		t.Fatal("the eleventh song does not show after asking")
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("歌11"); ok {
		t.Error("the eleventh song still shows after folding")
	}
}

// With NM_FRAMES set, saves a search's results, folded and in full, light
// and dark.
func TestSearchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := searchApp()
		tt := ui.NewTester(a.view, 1200, 1500)
		tt.SetDark(dark)
		tt.Advance(time.Second)
		tt.Frame()
		mode := "light"
		if dark {
			mode = "dark"
		}
		f, _ := os.Create(filepath.Join(dir, "search-"+mode+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
}

func searchMixedTracks() []spotify.Track {
	return []spotify.Track{
		{ID: "tA1", Name: "Artist A One", Duration: 180000, Artists: []spotify.Artist{{ID: "arA", Name: "Artist A"}}},
		{ID: "tA2", Name: "Artist A Two", Duration: 190000, Artists: []spotify.Artist{{ID: "arA", Name: "Artist A"}}},
		{ID: "tA3", Name: "Artist A Three", Duration: 200000, Artists: []spotify.Artist{{ID: "spotify:artist:arA", Name: "Artist A"}}},
		{ID: "tB1", Name: "Artist B One", Duration: 210000, Artists: []spotify.Artist{{ID: "arB", Name: "Artist B"}}},
		{ID: "tB2", Name: "Artist B Two", Duration: 220000, Artists: []spotify.Artist{{ID: "arB", Name: "Artist B"}}},
		{ID: "tC1", Name: "Artist C One", Duration: 230000, Artists: []spotify.Artist{{ID: "arC", Name: "Artist C"}}},
	}
}

// Clicking a track in search results queues only that single track locally,
// without pulling in other songs by the same or different artists.
func TestSearchTrackClickPlaysSingleTrackLocally(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageSearch}
	a.searched = "mixed"
	a.results = searchMixedTracks()

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Artist A Two"); err != nil {
		t.Fatal(err)
	}

	cur := a.pl.Current()
	if cur == nil || cur.ID != "tA2" {
		t.Fatalf("current track = %v, want tA2", cur)
	}
	queue := a.pl.Queue()
	if len(queue) != 1 || queue[0].ID != "tA2" {
		t.Fatalf("queue = %v, want single track tA2", queue)
	}
	if got := a.activeSourceID(); got != "" {
		t.Fatalf("activeSourceID = %q, want empty", got)
	}
}

func assertSingleTrackContextPlay(t *testing.T, body map[string]any, wantURI string) {
	t.Helper()
	ctx := body["context"].(map[string]any)
	if ctx["uri"] != wantURI || ctx["url"] != "context://"+wantURI {
		t.Fatalf("context = %v, want %q", ctx, wantURI)
	}
	if _, hasPages := ctx["pages"]; hasPages {
		t.Fatalf("single-track context should not send pages: %v", ctx)
	}
	skip := body["options"].(map[string]any)["skip_to"].(map[string]any)
	if skip["track_uri"] != wantURI {
		t.Fatalf("skip_to = %v, want track_uri %q", skip, wantURI)
	}
	if _, hasUID := skip["track_uid"]; hasUID {
		t.Fatalf("single-track skip_to should not include track_uid: %v", skip)
	}
}

// Clicking a track in search results queues only that single track and sends
// its own spotify:track:<ID> URI as the Connect playback context.
func TestSearchTrackClickSendsTrackContextOnConnect(t *testing.T) {
	sent := captureConnectCommands(t)
	a := testConnectApp(t)
	a.profile = &spotify.Profile{UserID: "u1"}
	a.route = route{page: pageSearch}
	a.searched = "mixed"
	a.results = searchMixedTracks()

	var playReqs []player.QueueRequest
	origControl := a.pl.Control
	a.pl.Control = func(action string, value any) bool {
		if action == "play" {
			playReqs = append(playReqs, value.(player.QueueRequest))
		}
		return origControl(action, value)
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Artist A Two"); err != nil {
		t.Fatal(err)
	}
	drainConnectJobs(a)

	if len(playReqs) != 1 || len(playReqs[0].Tracks) != 1 || playReqs[0].Tracks[0].ID != "tA2" || playReqs[0].ContextURI != "spotify:track:tA2" {
		t.Fatalf("play requests = %+v, want single track tA2 with context spotify:track:tA2", playReqs)
	}
	if len(*sent) != 1 || (*sent)[0].endpoint != "play" {
		t.Fatalf("search track click sent %v, want single play command", *sent)
	}
	assertSingleTrackContextPlay(t, (*sent)[0].extra, "spotify:track:tA2")
	if got := a.activeSourceID(); got != "" {
		t.Fatalf("activeSourceID = %q, want empty", got)
	}
}

// Clicking a search result without a primary artist ID plays only that single
// track locally and sends its own spotify:track:<ID> context URI to Connect.
func TestSearchTrackClickWithoutArtistIDPlaysSingleTrack(t *testing.T) {
	results := []spotify.Track{
		{ID: "tNoAr", Name: "No Artist Track", Duration: 180000},
		{ID: "tBlank", Name: "Blank Artist ID Track", Duration: 190000, Artists: []spotify.Artist{{ID: "", Name: "Unknown"}}},
		{ID: "tOther", Name: "Other Artist Track", Duration: 200000, Artists: []spotify.Artist{{ID: "arB", Name: "Artist B"}}},
	}

	a := newTestApp()
	a.route = route{page: pageSearch}
	a.searched = "solo"
	a.results = results

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, tc := range []struct {
		label string
		id    string
	}{
		{"No Artist Track", "tNoAr"},
		{"Blank Artist ID Track", "tBlank"},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		if cur := a.pl.Current(); cur == nil || cur.ID != tc.id {
			t.Fatalf("%s: current = %v, want %q", tc.label, cur, tc.id)
		}
		queue := a.pl.Queue()
		if len(queue) != 1 || queue[0].ID != tc.id {
			t.Fatalf("%s: queue = %v, want single track %q", tc.label, queue, tc.id)
		}
		if got := a.activeSourceID(); got != "" {
			t.Fatalf("%s: activeSourceID = %q, want empty", tc.label, got)
		}
	}

	sent := captureConnectCommands(t)
	b := testConnectApp(t)
	b.profile = &spotify.Profile{UserID: "u1"}
	b.route = route{page: pageSearch}
	b.searched = "solo"
	b.results = results

	bt := ui.NewTester(b.view, 1200, 800)
	bt.Frame()
	for idx, tc := range []struct {
		label string
		uri   string
	}{
		{"No Artist Track", "spotify:track:tNoAr"},
		{"Blank Artist ID Track", "spotify:track:tBlank"},
	} {
		if err := bt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		drainConnectJobs(b)
		if len(*sent) != idx+1 || (*sent)[idx].endpoint != "play" {
			t.Fatalf("%s: Connect commands = %v", tc.label, *sent)
		}
		assertSingleTrackContextPlay(t, (*sent)[idx].extra, tc.uri)
	}
}

// Clicking a search result's MV tag opens Now Playing and plays only that
// single track locally and with its spotify:track:<ID> context on Connect.
func TestSearchMVClickPlaysSingleTrack(t *testing.T) {
	results := []spotify.Track{
		{ID: "tA1", Name: "Artist A One", Duration: 180000, Artists: []spotify.Artist{{ID: "arA", Name: "Artist A"}}},
		{ID: "tA2", Name: "Artist A Video", Duration: 190000, Video: true, Artists: []spotify.Artist{{ID: "arA", Name: "Artist A"}}},
		{ID: "tB1", Name: "Artist B One", Duration: 210000, Artists: []spotify.Artist{{ID: "arB", Name: "Artist B"}}},
	}

	a := newTestApp()
	a.route = route{page: pageSearch}
	a.searched = "mv"
	a.results = results

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(mvAction(l10n.T("播放"), "MV")); err != nil {
		t.Fatal(err)
	}

	if !a.nowPlaying {
		t.Fatal("expected MV click to open Now Playing")
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "tA2" {
		t.Fatalf("current track = %v, want tA2", cur)
	}
	queue := a.pl.Queue()
	if len(queue) != 1 || queue[0].ID != "tA2" {
		t.Fatalf("MV queue = %v, want single track [tA2]", queue)
	}
	if got := a.activeSourceID(); got != "" {
		t.Fatalf("activeSourceID = %q, want empty", got)
	}

	sent := captureConnectCommands(t)
	b := testConnectApp(t)
	b.profile = &spotify.Profile{UserID: "u1"}
	b.route = route{page: pageSearch}
	b.searched = "mv"
	b.results = results

	bt := ui.NewTester(b.view, 1200, 800)
	bt.Frame()
	var mvReqs []player.QueueRequest
	origControl := b.pl.Control
	b.pl.Control = func(action string, value any) bool {
		if action == "play" {
			mvReqs = append(mvReqs, value.(player.QueueRequest))
		}
		return origControl(action, value)
	}
	if err := bt.Click(mvAction(l10n.T("播放"), "MV")); err != nil {
		t.Fatal(err)
	}
	drainConnectJobs(b)

	if !b.nowPlaying {
		t.Fatal("expected Connect MV click to open Now Playing")
	}
	if len(mvReqs) != 1 || len(mvReqs[0].Tracks) != 1 || mvReqs[0].Tracks[0].ID != "tA2" || mvReqs[0].ContextURI != "spotify:track:tA2" {
		t.Fatalf("Connect MV play requests = %+v, want single track tA2 with context spotify:track:tA2", mvReqs)
	}
	if len(*sent) != 1 || (*sent)[0].endpoint != "play" {
		t.Fatalf("Connect MV click sent %v, want single play command", *sent)
	}
	assertSingleTrackContextPlay(t, (*sent)[0].extra, "spotify:track:tA2")
}
