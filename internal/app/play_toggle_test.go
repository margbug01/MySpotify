package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

func attachSilentAudio(t *testing.T, a *app, pos time.Duration) *audio.Player {
	t.Helper()
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	t.Cleanup(func() { out.Close() })
	out.Seek(pos)
	a.pl.Attach(out)
	return out
}

// An album or playlist's play button turns into Pause while playing, pauses
// on click, and resumes where it paused instead of restarting from the top.
func TestPlaylistPlayButtonTogglesAndResumes(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	album1 := &spotify.Playlist{
		ID:   "spotify:album:1",
		Name: "精選華語",
		Tracks: []spotify.Track{
			{ID: "t1", Name: "暮色迴響", Duration: 200000},
			{ID: "t2", Name: "單人券", Duration: 190000},
			{ID: "t3", Name: "晴天", Duration: 210000},
		},
	}
	album2 := &spotify.Playlist{
		ID:   "spotify:album:2",
		Name: "精選老歌",
		Tracks: []spotify.Track{
			{ID: "t9", Name: "富士山下", Duration: 220000},
		},
	}
	a.playlists[album1.ID] = album1
	a.playlists[album2.ID] = album2
	a.route = route{page: pagePlaylist, playlist: album1.ID}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// Press Play: starts album 1 and transitions button to Pause.
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != "t1" {
		t.Fatalf("after play: playing=%v current=%v", a.pl.Playing(), a.pl.Current())
	}
	if texts := tt.Texts(); !slices.Contains(texts, "暂停") || slices.Contains(texts, "播放") {
		t.Fatalf("expected button text to transition to 暂停, texts=%v", texts)
	}

	// Simulate playback progressing to 42s, then pause from the album header.
	attachSilentAudio(t, a, 42*time.Second)
	tt.Frame()
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("expected Pause click to pause playback")
	}
	if texts := tt.Texts(); !slices.Contains(texts, "播放") || slices.Contains(texts, "暂停") {
		t.Fatalf("expected button text to transition back to 播放, texts=%v", texts)
	}

	// Leave and return to the same album, then press Play: resumes at 42s.
	a.open(route{page: pageHome})
	tt.Frame()
	a.open(route{page: pagePlaylist, playlist: album1.ID})
	tt.Frame()
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("expected Play click on paused album to resume playback")
	}
	if a.pl.Current() == nil || a.pl.Current().ID != "t1" {
		t.Fatalf("resumed track = %v, want t1", a.pl.Current())
	}
	if pos := a.pl.Position(); pos < 40*time.Second {
		t.Fatalf("resumed position = %v, want >= 40s (must not restart from 0)", pos)
	}

	// Clicking row 2 plays row 2 under album 1; pausing and pressing header Play resumes row 2.
	if err := tt.Click("單人券"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.pl.Current() == nil || a.pl.Current().ID != "t2" || !a.pl.Playing() {
		t.Fatalf("after clicking row 2: playing=%v cur=%v", a.pl.Playing(), a.pl.Current())
	}
	attachSilentAudio(t, a, 30*time.Second)
	tt.Frame()
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != "t2" || a.pl.Position() < 28*time.Second {
		t.Fatalf("expected header Play to resume row 2 at ~30s; playing=%v cur=%v pos=%v", a.pl.Playing(), a.pl.Current(), a.pl.Position())
	}

	// Opening another album shows Play (not Pause), and clicking it switches playback.
	a.open(route{page: pagePlaylist, playlist: album2.ID})
	tt.Frame()
	if _, ok := tt.Find("暂停"); ok {
		t.Fatal("another album should not show Pause while album 1 is playing")
	}
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.pl.Current() == nil || a.pl.Current().ID != "t9" || a.activeSourceID() != album2.ID {
		t.Fatalf("expected album 2 to play; cur=%v source=%q", a.pl.Current(), a.activeSourceID())
	}
}

// An artist page's play button turns into Pause while their tracks play and
// resumes where it paused instead of restarting.
func TestArtistPlayButtonTogglesAndResumes(t *testing.T) {
	a := artistApp()
	a.settings = defaultSettings()
	a.route = route{page: pageArtist, artist: easonURI}
	tt := ui.NewTester(a.view, 1200, 1400)
	tt.Frame()

	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.pl.Playing() || a.pl.Current() == nil || a.pl.Current().ID != "5" {
		t.Fatalf("after artist play: playing=%v cur=%v", a.pl.Playing(), a.pl.Current())
	}
	attachSilentAudio(t, a, 25*time.Second)
	tt.Frame()

	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("expected artist Pause click to pause")
	}

	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pl.Playing() || a.pl.Position() < 23*time.Second {
		t.Fatalf("expected artist Play click to resume at ~25s; playing=%v pos=%v", a.pl.Playing(), a.pl.Position())
	}
}

// A playing home shortcut tile animates equalizer bars while idle and switches
// to a Pause button on hover, which pauses and resumes without leaving Home.
func TestHomeShortcutWaveAndHoverPause(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	p1 := spotify.Playlist{
		ID:   "spotify:playlist:hot",
		Name: "精選華語",
		Tracks: []spotify.Track{
			{ID: "s1", Name: "暮色迴響", Duration: 200000},
		},
	}
	a.playlists[p1.ID] = &p1
	a.homeShortcuts = []spotify.HomeItem{{List: &p1}}
	a.homeSections = testSections(1)

	a.playFrom(spotify.HomeItem{List: &p1}, p1.Tracks, 0)
	attachSilentAudio(t, a, 15*time.Second)

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected playing home shortcut wave to request animation frames")
	}

	tile, ok := tt.Find(p1.Name)
	if !ok {
		t.Fatalf("shortcut tile %q not found", p1.Name)
	}
	// Hover the tile: wave fades out and circular Pause button appears.
	tt.Move(tile.X+tile.W/2, tile.Y+tile.H/2)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("暂停"); err != nil {
		t.Fatalf("hovering playing shortcut tile did not expose Pause button: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("clicking shortcut Pause button did not pause playback")
	}
	if a.route.page != pageHome {
		t.Fatalf("clicking shortcut Pause navigated away from Home to %+v", a.route)
	}

	// Click the circular button on the right side of the hovered tile to resume.
	bx, by := tile.X+tile.W-26, tile.Y+tile.H/2
	tt.Move(bx, by)
	tt.Frame()
	tt.Press(bx, by)
	tt.Release(bx, by)
	tt.Frame()
	if !a.pl.Playing() || a.pl.Position() < 13*time.Second {
		t.Fatalf("clicking hovered paused shortcut button did not resume at ~15s; playing=%v pos=%v", a.pl.Playing(), a.pl.Position())
	}
}

// Spotify Connect cluster context_uri keeps the active playback source in sync
// across remote devices, normalizes user collection URIs, and clears when gone.
func TestConnectContextTracksPlayingSource(t *testing.T) {
	a := testConnectApp(t)
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"2000","player_state":{"context_uri":"spotify:playlist:ctx1","is_playing":true,"is_paused":false,"position_as_of_timestamp":"5000","timestamp":"2000","duration":"200000","track":{"uri":"spotify:track:two","metadata":{"title":"Two"}}}}`)})
	if got := a.activeSourceID(); got != "spotify:playlist:ctx1" {
		t.Fatalf("activeSourceID = %q, want spotify:playlist:ctx1", got)
	}
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"3000","player_state":{"context_uri":"spotify:user:listener:collection","is_playing":true,"is_paused":false,"position_as_of_timestamp":"6000","timestamp":"3000","duration":"200000","track":{"uri":"spotify:track:three","metadata":{"title":"Three"}}}}`)})
	if got := a.activeSourceID(); got != spotify.LikedURI {
		t.Fatalf("activeSourceID = %q, want %q", got, spotify.LikedURI)
	}
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"4000","player_state":{"is_playing":true,"is_paused":false,"position_as_of_timestamp":"7000","timestamp":"4000","duration":"200000","track":{"uri":"spotify:track:four","metadata":{"title":"Four"}}}}`)})
	if got := a.activeSourceID(); got != "" {
		t.Fatalf("activeSourceID = %q, want empty when context cleared", got)
	}
}

// Saving and restoring a session remembers the playing album so Play resumes
// from the restored position after restart.
func TestSessionPreservesPlaySource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(p func() (string, error)) { sessionPath = p }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }

	a := newTestApp()
	album := &spotify.Playlist{
		ID:     "spotify:album:saved",
		Name:   "Saved Album",
		Tracks: []spotify.Track{{ID: "s1", Name: "Song 1", Duration: 200000}},
	}
	a.playFrom(spotify.HomeItem{List: album}, album.Tracks, 0)
	attachSilentAudio(t, a, 55*time.Second)
	a.saveSession()

	b := newTestApp()
	b.restoreSession()
	if got := b.activeSourceID(); got != album.ID {
		t.Fatalf("restored activeSourceID = %q, want %q", got, album.ID)
	}
	ours, playing := b.playlistViewPlayback(album.ID)
	if !ours || playing {
		t.Fatalf("restored playlistViewPlayback = (%v, %v), want (true, false)", ours, playing)
	}
}

// Reapplying a playlist's filter and descending sort after a restart resumes the saved song.
func TestFilteredPlaylistResumesAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(p func() (string, error)) { sessionPath = p }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }

	list := &spotify.Playlist{ID: "spotify:playlist:filtered", Name: "Mix", Tracks: []spotify.Track{
		{ID: "a", Name: "Match A", Duration: 200000},
		{ID: "b", Name: "Match B", Duration: 200000},
		{ID: "c", Name: "Other", Duration: 200000},
	}}
	openList := func(a *app) *ui.Tester {
		a.playlists[list.ID] = list
		a.route = route{page: pagePlaylist, playlist: list.ID}
		a.plFilter, a.plSort, a.plDesc = "Match", sortTitle, true
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt
	}
	a := newTestApp()
	if err := openList(a).Click("播放"); err != nil {
		t.Fatal(err)
	}
	attachSilentAudio(t, a, 55*time.Second)
	a.saveSession()

	b := newTestApp()
	b.restoreSession()
	if err := openList(b).Click("播放"); err != nil {
		t.Fatal(err)
	}
	if current := b.pl.Current(); current == nil || current.ID != "b" || b.pl.Position() < 55*time.Second {
		t.Fatalf("Play did not resume the filtered queue: current=%v position=%v", current, b.pl.Position())
	}
}

// Either arrival order of the Connect command and snapshot gives the current playlist control of playback.
func TestConnectSourceWaitsForMatchingCluster(t *testing.T) {
	remote := spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"2000","player_state":{"context_uri":"spotify:playlist:old","track":{"uri":"spotify:track:old"}}}`)}
	local := spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","server_timestamp_ms":"3000","player_state":{"context_uri":"spotify:playlist:new","track":{"uri":"spotify:track:new"}}}`)}
	command := spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(`{"type":"replace_state","state_ref":{"state_index":0,"paused":false},"state_machine":{"state_machine_id":"local-state","tracks":[{"metadata":{"uri":"spotify:track:new","name":"New","duration":200000}}],"states":[{"state_id":"new-state","track":0}]}}`)}
	for _, order := range []string{"command first", "snapshot first"} {
		t.Run(order, func(t *testing.T) {
			a := testConnectApp(t)
			a.controller().Event(remote)
			if order == "snapshot first" {
				a.controller().Event(local)
			}
			a.controller().Event(command)
			if ours, _ := a.sourcePlayback("spotify:playlist:old"); ours {
				t.Error("the old playlist's Play button still controls the new track")
			}
			if order == "command first" {
				a.controller().Event(local)
			}
			if ours, _ := a.sourcePlayback("spotify:playlist:new"); !ours {
				t.Error("the new playlist's Play button did not pick up the current track")
			}
		})
	}
}

// A queue with matching first and last songs must not make the daily page pause that queue.
func TestDailyPlayAllStartsTheDailyQueue(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageDaily}
	a.daily = []spotify.Track{
		{ID: "first", Name: "First", Duration: 200000},
		{ID: "daily", Name: "Daily", Duration: 200000},
		{ID: "last", Name: "Last", Duration: 200000},
	}
	other := slices.Clone(a.daily)
	other[1] = spotify.Track{ID: "other", Name: "Other", Duration: 200000}
	a.playQueue(other, 1)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("播放全部"); err != nil {
		t.Fatal(err)
	}
	if q := a.pl.Queue(); len(q) != 3 || q[1].ID != "daily" {
		t.Fatalf("Play All did not replace the unrelated queue: %v", q)
	}
	tt.Frame()
	if err := tt.Click("暂停"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() {
		t.Error("Pause did not pause the daily queue")
	}
}
