package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"vinyl/internal/connect"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// connectQueueApp is filterApp's playlist wired for Connect, whose cluster
// says another device, phone, is the active one, playing nothing.
func connectQueueApp(t *testing.T) *app {
	t.Helper()
	a := filterApp()
	a.connect = &connect.State{Client: spotify.NewConnect("local", "Vinyl", nil), Observer: true, Receiver: true, Jobs: make(chan func() error, 32), Done: make(chan struct{})}
	t.Cleanup(a.connect.Client.Close)
	a.pl.Control = a.controller().Control
	a.pl.Cue([]spotify.Track{{ID: "one", Name: "One", Duration: 200000}})
	a.controller().Event(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","server_timestamp_ms":"1000"}`)})
	return a
}

// The matches of a filter played while another device is the cluster's
// active one go to it as Spotify's play command: the matches in the
// playlist's order on the command's track page, at the track asked, with
// no context of their own, so the device plays the few and not the
// playlist whole again.
func TestConnectFilteredQueuePlaysInOrder(t *testing.T) {
	defer func(old func(*spotify.Connect, string, string, map[string]any) error) { connect.Command = old }(connect.Command)
	var sent []struct {
		target, endpoint string
		extra            map[string]any
	}
	connect.Command = func(_ *spotify.Connect, target, endpoint string, extra map[string]any) error {
		sent = append(sent, struct {
			target, endpoint string
			extra            map[string]any
		}{target, endpoint, extra})
		return nil
	}
	a := connectQueueApp(t)
	pl := a.playlists["42"]
	matches := tracksAt(pl.Tracks, filterTracks(pl.Tracks, "叶"))
	a.pl.PlayQueue(matches, firstPlayable(matches))
	for len(a.connect.Jobs) > 0 {
		(<-a.connect.Jobs)()
	}
	if len(sent) != 1 || sent[0].endpoint != "play" || sent[0].target != "phone" {
		t.Fatalf("the filtered queue went as %v", sent)
	}
	body := sent[0].extra
	if body["play_origin"] == nil {
		t.Fatal("the play command carried no origin")
	}
	ctx := body["context"].(map[string]any)
	if ctx["uri"] != "" {
		t.Fatalf("the play command carried a context %q, which the device would read the playlist whole from", ctx["uri"])
	}
	tracks := ctx["pages"].([]any)[0].(map[string]any)["tracks"].([]map[string]string)
	if len(tracks) != len(matches) {
		t.Fatalf("the track page held %d of the %d matches", len(tracks), len(matches))
	}
	for i, tr := range tracks {
		if tr["uri"] != matches[i].URI() {
			t.Fatalf("the track page held %q where the playlist's order has %q", tr["uri"], matches[i].URI())
		}
	}
	skipTo := body["options"].(map[string]any)["skip_to"].(map[string]any)
	if skipTo["track_index"] != firstPlayable(matches) {
		t.Fatalf("the play started at %v, want the first playable %d", skipTo["track_index"], firstPlayable(matches))
	}
}

// Shuffled, the shuffle is asked of the device before the queue, whose
// command starts where the shuffle picked: the device shuffles the matches
// itself, from that one.
func TestConnectFilteredQueuePlaysShuffled(t *testing.T) {
	defer func(old func(*spotify.Connect, string, string, map[string]any) error) { connect.Command = old }(connect.Command)
	var asked []string
	var startIndex any
	connect.Command = func(_ *spotify.Connect, _, endpoint string, extra map[string]any) error {
		asked = append(asked, endpoint)
		if endpoint == "play" {
			startIndex = extra["options"].(map[string]any)["skip_to"].(map[string]any)["track_index"]
		}
		return nil
	}
	defer func(old func(int) int) { randomPick = old }(randomPick)
	randomPick = func(int) int { return 1 }
	a := connectQueueApp(t)
	pl := a.playlists["42"]
	matches := tracksAt(pl.Tracks, filterTracks(pl.Tracks, "叶"))
	a.pl.ToggleShuffle()
	a.pl.PlayQueue(matches, randomPlayable(matches))
	for len(a.connect.Jobs) > 0 {
		(<-a.connect.Jobs)()
	}
	if len(asked) != 2 || asked[0] != "set_shuffling_context" || asked[1] != "play" {
		t.Fatalf("asked %v, want the shuffle before the queue", asked)
	}
	if startIndex != randomPlayable(matches) {
		t.Fatalf("the play started at %v, want where the shuffle picked %d", startIndex, randomPlayable(matches))
	}
}

type capturedConnectCmd struct {
	target, endpoint string
	extra            map[string]any
}

func captureConnectCommands(t *testing.T) *[]capturedConnectCmd {
	t.Helper()
	old := connect.Command
	t.Cleanup(func() { connect.Command = old })
	var sent []capturedConnectCmd
	connect.Command = func(_ *spotify.Connect, target, endpoint string, extra map[string]any) error {
		sent = append(sent, capturedConnectCmd{target: target, endpoint: endpoint, extra: extra})
		return nil
	}
	return &sent
}

func drainConnectJobs(a *app) {
	for len(a.connect.Jobs) > 0 {
		(<-a.connect.Jobs)()
	}
}

// Playing an artist or picking one of their top tracks sends the artist's
// real Spotify Connect context URI without truncated pages.
func TestConnectArtistPlaySendsArtistContext(t *testing.T) {
	sent := captureConnectCommands(t)
	a := testConnectApp(t)
	a.profile = &spotify.Profile{UserID: "u1"}
	artistID := "spotify:artist:ar1"
	a.artists[artistID] = &spotify.ArtistPage{
		ArtistCard: spotify.ArtistCard{ID: artistID, Name: "Artist One"},
		TopTracks: []spotify.Track{
			{ID: "t1", Name: "Song 1", Duration: 200000},
			{ID: "t2", Name: "Song 2", Duration: 210000},
		},
	}
	a.route = route{page: pageArtist, artist: artistID}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	drainConnectJobs(a)
	if len(*sent) != 1 || (*sent)[0].endpoint != "play" {
		t.Fatalf("artist Play sent %v", *sent)
	}
	check := func(body map[string]any, wantURI string) {
		t.Helper()
		ctx := body["context"].(map[string]any)
		if ctx["uri"] != artistID || ctx["url"] != "context://"+artistID {
			t.Fatalf("context = %v, want %q", ctx, artistID)
		}
		if _, hasPages := ctx["pages"]; hasPages {
			t.Fatalf("artist context should not send truncated pages: %v", ctx)
		}
		skip := body["options"].(map[string]any)["skip_to"].(map[string]any)
		if skip["track_uri"] != wantURI {
			t.Fatalf("skip_to = %v, want track_uri %q", skip, wantURI)
		}
	}
	check((*sent)[0].extra, "spotify:track:t1")

	if err := tt.Click("Song 2"); err != nil {
		t.Fatal(err)
	}
	drainConnectJobs(a)
	if len(*sent) != 2 || (*sent)[1].endpoint != "play" {
		t.Fatalf("artist track click sent %v", *sent)
	}
	check((*sent)[1].extra, "spotify:track:t2")
}

// Playing an album or a middle track of it sends the album's context URI and
// starts at the clicked track.
func TestConnectAlbumPlaySendsAlbumContext(t *testing.T) {
	sent := captureConnectCommands(t)
	a := testConnectApp(t)
	a.profile = &spotify.Profile{UserID: "u1"}
	album := &spotify.Playlist{
		ID:   "spotify:album:alb1",
		Name: "Album One",
		Tracks: []spotify.Track{
			{ID: "a1", Name: "Track A", Duration: 180000},
			{ID: "a2", Name: "Track B", Duration: 190000},
			{ID: "a3", Name: "Track C", Duration: 200000},
		},
	}
	a.playlists[album.ID] = album
	a.route = route{page: pagePlaylist, playlist: album.ID}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Track B"); err != nil {
		t.Fatal(err)
	}
	drainConnectJobs(a)
	if len(*sent) != 1 || (*sent)[0].endpoint != "play" {
		t.Fatalf("album click sent %v", *sent)
	}
	body := (*sent)[0].extra
	ctx := body["context"].(map[string]any)
	if ctx["uri"] != album.ID || ctx["url"] != "context://"+album.ID {
		t.Fatalf("context = %v, want %q", ctx, album.ID)
	}
	if _, hasPages := ctx["pages"]; hasPages {
		t.Fatalf("album context should not include pages: %v", ctx)
	}
	skip := body["options"].(map[string]any)["skip_to"].(map[string]any)
	if skip["track_uri"] != "spotify:track:a2" {
		t.Fatalf("skip_to = %v, want track_uri spotify:track:a2", skip)
	}
}

// Unfiltered, unsorted playlists send their real context URI and track UID;
// filtered or sorted playlists keep anonymous pages with only matching tracks.
func TestConnectFilteredPlaylistKeepsAnonymousPages(t *testing.T) {
	sent := captureConnectCommands(t)
	a := testConnectApp(t)
	a.profile = &spotify.Profile{UserID: "u1"}
	pl := &spotify.Playlist{
		ID:   "spotify:playlist:pl1",
		Name: "My Mix",
		Tracks: []spotify.Track{
			{ID: "p1", UID: "uid1", Name: "Alpha", Duration: 180000},
			{ID: "p2", UID: "uid2", Name: "Beta", Duration: 190000},
		},
	}
	a.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, playlist: pl.ID}

	a.playPlaylistFrom(pl, pl.Tracks, 1)
	drainConnectJobs(a)
	if len(*sent) != 1 {
		t.Fatalf("unfiltered play sent %d commands", len(*sent))
	}
	ctx := (*sent)[0].extra["context"].(map[string]any)
	skip := (*sent)[0].extra["options"].(map[string]any)["skip_to"].(map[string]any)
	if ctx["uri"] != pl.ID || skip["track_uri"] != "spotify:track:p2" || skip["track_uid"] != "uid2" {
		t.Fatalf("unfiltered playlist got ctx=%v skip=%v", ctx, skip)
	}

	a.plFilter = "Beta"
	a.playPlaylistFrom(pl, pl.Tracks[1:2], 0)
	drainConnectJobs(a)
	ctx = (*sent)[1].extra["context"].(map[string]any)
	tracks := ctx["pages"].([]any)[0].(map[string]any)["tracks"].([]map[string]string)
	if ctx["uri"] != "" || len(tracks) != 1 || tracks[0]["uri"] != "spotify:track:p2" {
		t.Fatalf("filtered playlist should use anonymous pages, got ctx=%v", ctx)
	}

	a.plFilter, a.plSort = "", sortTitle
	a.playPlaylistFrom(pl, pl.Tracks, 0)
	drainConnectJobs(a)
	ctx = (*sent)[2].extra["context"].(map[string]any)
	if ctx["uri"] != "" || ctx["pages"] == nil {
		t.Fatalf("sorted playlist should use anonymous pages, got ctx=%v", ctx)
	}
}

// Without Connect or when Connect is lost, artist and album playback fall back
// to loading tracks into the local player queue.
func TestLocalPlaybackFallbackWithoutConnect(t *testing.T) {
	tracks := []spotify.Track{
		{ID: "l1", Name: "Local 1", Duration: 180000},
		{ID: "l2", Name: "Local 2", Duration: 190000},
	}
	album := &spotify.Playlist{ID: "spotify:album:loc1", Name: "Local Album", Tracks: tracks}
	artist := &spotify.ArtistCard{ID: "spotify:artist:locA", Name: "Local Artist"}

	a := newTestApp()
	a.playFrom(spotify.HomeItem{List: album}, tracks, 1)
	if cur := a.pl.Current(); cur == nil || cur.ID != "l2" || len(a.pl.Queue()) != 2 {
		t.Fatalf("offline album fallback failed: cur=%v queue=%d", cur, len(a.pl.Queue()))
	}

	b := testConnectApp(t)
	b.profile = &spotify.Profile{UserID: "u1"}
	b.connect.Lost = true
	b.playFrom(spotify.HomeItem{Artist: artist}, tracks, 0)
	if cur := b.pl.Current(); cur == nil || cur.ID != "l1" || len(b.pl.Queue()) != 2 {
		t.Fatalf("lost-Connect artist fallback failed: cur=%v queue=%d", cur, len(b.pl.Queue()))
	}
}

// resumeBody is what pressing play sends for a queue left paused here.
func resumeBody(t *testing.T, a *app, sent *[]capturedConnectCmd) (ctx, options map[string]any) {
	t.Helper()
	n := len(*sent)
	a.pl.TogglePlay()
	drainConnectJobs(a)
	if len(*sent) != n+1 || (*sent)[n].endpoint != "play" {
		t.Fatalf("resuming sent %v", (*sent)[n:])
	}
	body := (*sent)[n].extra
	return body["context"].(map[string]any), body["options"].(map[string]any)
}

// A paused album resumes in its own context, but one with a song the
// listener queued after it sends the queue, before and after a restart: the
// album's context alone would drop that song.
func TestConnectResumeKeepsQueuedSongs(t *testing.T) {
	sent := captureConnectCommands(t)
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(old func() (string, error)) { sessionPath = old }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }

	album := []spotify.Track{{ID: "a1", Name: "A", Duration: 180000}, {ID: "a2", Name: "B", Duration: 190000}}
	a := testConnectApp(t)
	a.pl.Cue(album)
	a.setPlaySource("spotify:album:alb1", album, "", sortNone, false)
	if ctx, _ := resumeBody(t, a, sent); ctx["uri"] != "spotify:album:alb1" {
		t.Fatalf("the album resumed in %v", ctx)
	}

	a.pl.AddToQueue(spotify.Track{ID: "mine", Name: "Mine", Duration: 200000})
	a.saveSession()
	b := testConnectApp(t)
	b.pl = player.New(func(func()) {})
	b.pl.Control = b.controller().Control
	b.restoreSession()
	for name, app := range map[string]*app{"paused": a, "restarted": b} {
		ctx, _ := resumeBody(t, app, sent)
		if ctx["uri"] != "" {
			t.Fatalf("%s: resumed in %v, without the song queued", name, ctx)
		}
		tracks := ctx["pages"].([]any)[0].(map[string]any)["tracks"].([]map[string]string)
		if len(tracks) != 3 || tracks[2]["uri"] != "spotify:track:mine" {
			t.Fatalf("%s: sent %v, want the song queued last", name, tracks)
		}
	}
}

// A song Spotify plays another of resumes at the one its context lists:
// the other is not in it to skip to.
func TestConnectResumeFindsRelinkedSong(t *testing.T) {
	sent := captureConnectCommands(t)
	a := testConnectApp(t)
	album := []spotify.Track{{ID: "played", LinkedFrom: "listed", Name: "A", Duration: 180000}}
	a.pl.Cue(album)
	a.setPlaySource("spotify:album:alb1", album, "", sortNone, false)
	_, options := resumeBody(t, a, sent)
	if skip := options["skip_to"].(map[string]any); skip["track_uri"] != "spotify:track:listed" {
		t.Fatalf("skips to %v, want the song the album lists", skip)
	}
}
