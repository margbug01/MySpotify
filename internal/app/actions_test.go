package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

func historyApp(t *testing.T) *app {
	t.Helper()
	a := editTestApp()
	a.historyDir = t.TempDir()
	return a
}

// Check the file itself, including one event per line and no extra writes.
func wantActions(t *testing.T, a *app, events ...string) []actionNote {
	t.Helper()
	b, err := os.ReadFile(history.Paths(a.historyDir).Actions)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var notes []actionNote
	var got []string
	seen := map[string]bool{}
	for line := range bytes.Lines(b) {
		var n actionNote
		if err := json.Unmarshal(line, &n); err != nil {
			t.Fatal(err)
		}
		if n.ID == "" || seen[n.ID] || n.At.IsZero() || n.Account == "" || n.TargetID == "" {
			t.Fatalf("invalid or duplicate action: %+v", n)
		}
		seen[n.ID] = true
		got = append(got, n.Event)
		notes = append(notes, n)
	}
	if !slices.Equal(got, events) {
		t.Fatalf("got actions %v, want %v", got, events)
	}
	return notes
}

// Clearing listening stats discards late plays but preserves past and pending library edits.
func TestClearHistory(t *testing.T) {
	a := historyApp(t)
	tr := statsSong("a", "A", "1", "x")
	at := time.Unix(1000, 0)
	a.listenAt(at, &tr, true)
	a.listenAt(at.Add(time.Minute), &tr, false)
	before := a.hear.note
	a.newAction("track_liked", tr.ID, tr.Name, tr).record(nil)
	late := a.newAction("track_unliked", tr.ID, tr.Name)
	if err := a.playHistory().ClearPlays(); err != nil {
		t.Fatal(err)
	}
	// A write already queued or flushed by OnBeforeQuit must be discarded.
	a.notePlay(before)
	a.listenAt(at.Add(time.Hour), &tr, true)
	a.listenAt(at.Add(time.Hour+31*time.Second), nil, false)
	a.plays.local.Wait()
	late.record(nil)
	wantActions(t, a, "track_liked", "track_unliked")
	plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
	if err != nil || len(plays) != 1 || plays[0].Heard() != 31*time.Second || plays[0].MySpotify.ID == before.ID {
		t.Fatalf("plays after clear: %v, error %v", plays, err)
	}
}

// Only entering or leaving repeat-one on a song records an action.
func TestLocalRepeatHistory(t *testing.T) {
	a := historyApp(t)
	a.pl.RepeatCycled = a.repeatCycled
	a.pl.Cue(a.playlists[pl10].Tracks)
	for range 3 {
		a.pl.CycleRepeat()
		a.playHistory().local.Wait()
	}
	for _, n := range wantActions(t, a, "repeat_one_on", "repeat_one_off") {
		if n.TargetID != "1" {
			t.Fatalf("wrong song: %+v", n)
		}
	}
}

// Connect can show a rejected repeat change briefly, or drop it when another device takes over.
func TestConnectRepeatHistory(t *testing.T) {
	a := testConnectApp(t)
	a.pl.RepeatCycled = a.repeatCycled
	a.historyDir = t.TempDir()
	old := connectCommand
	defer func() { connectCommand = old }()
	var result error
	connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return result }
	reply := func(err error) {
		t.Helper()
		result = err
		if len(a.connect.jobs) != 1 || !errors.Is((<-a.connect.jobs)(), err) {
			t.Fatalf("expected one repeat command returning %v", err)
		}
	}
	cluster(a, false, true, false)
	a.pl.CycleRepeat()
	wantActions(t, a)
	reply(nil)
	took(a)
	a.pl.CycleRepeat()
	reply(errors.New("rejected"))
	cluster(a, false, true, false)
	a.pl.ConnectOptions(spotify.ConnectOptions{RepeatContext: new(true), RepeatTrack: new(false)})
	a.pl.CycleRepeat()
	a.connect.mu.Lock()
	a.connect.setActiveLocked("phone")
	a.connect.mu.Unlock()
	reply(nil)
	if n := wantActions(t, a, "repeat_one_on")[0]; n.TargetID != "one" {
		t.Fatalf("wrong song: %+v", n)
	}
}

// A heart records the song as it was clicked and only after Spotify accepts it.
func TestHeartHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		accepted := make(chan struct{})
		old := likeSong
		defer func() { likeSong = old }()
		likeSong = func(string, bool) error { <-accepted; return nil }
		// Joining the credits into one string used to lose each artist's ID.
		artists := []spotify.Artist{{ID: "1", Name: "周杰伦"}, {ID: "2", Name: "温岚"}}
		tr := spotify.Track{ID: "played", LinkedFrom: "asked", Name: "屋顶", Artists: slices.Clone(artists)}
		a.toggleLike(&tr)
		synctest.Wait()
		wantActions(t, a)
		a.profile.UserID = "second"
		a.liked = map[string]bool{"asked": true}
		tr.Name, tr.Artists[0].Name = "other", "other"
		close(accepted)
		synctest.Wait()
		a.toggleLike(&tr)
		synctest.Wait()
		a.toggleLike(&spotify.Track{ID: "episode", Episode: true})
		likeSong = func(string, bool) error { return errors.New("refused") }
		a.toggleLike(&tr)
		synctest.Wait()
		got := wantActions(t, a, "track_liked", "track_unliked")
		n := got[0]
		if n.Account != "1" || got[1].Account != "second" || n.TargetID != "asked" ||
			n.Name != "屋顶" || len(n.Tracks) != 1 || !slices.Equal(n.Tracks[0].Artists, artists) {
			t.Fatalf("wrong account or song: %+v", got)
		}
	})
}

// Saved albums and playlists and followed artists have distinct histories, excluding podcasts and failed edits.
func TestSavedMusicHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		oldSave, oldFollow := saveToLibrary, followPlaylist
		defer func() { saveToLibrary, followPlaylist = oldSave, oldFollow }()
		var result error
		saveToLibrary = func(string, bool) error { return result }
		followPlaylist = func(string, string, bool) error { return result }
		artist := &spotify.ArtistPage{ArtistCard: spotify.ArtistCard{ID: "spotify:artist:1", Name: "歌手"}}
		album := &spotify.Playlist{ID: "spotify:album:2", Name: "专辑"}
		list := &spotify.Playlist{ID: "spotify:playlist:3", Name: "歌单"}
		h := historyApp(t)
		h.toggleSaved(&spotify.Playlist{ID: "spotify:show:4"})
		synctest.Wait()
		wantActions(t, h)
		for _, tc := range []struct {
			id, added, removed string
			toggle             func(*app)
		}{
			{artist.ID, "artist_followed", "artist_unfollowed", func(a *app) { a.toggleFollow(artist) }},
			{album.ID, "album_saved", "album_unsaved", func(a *app) { a.toggleSaved(album) }},
			{list.ID, "playlist_saved", "playlist_unsaved", func(a *app) { a.toggleSaved(list) }},
		} {
			a := historyApp(t)
			for _, reply := range []error{nil, nil, errors.New("refused")} {
				result = reply
				tc.toggle(a)
				synctest.Wait()
			}
			got := wantActions(t, a, tc.added, tc.removed)
			if got[0].TargetID != tc.id || got[1].TargetID != tc.id {
				t.Errorf("wrong target for %s: %+v", tc.id, got)
			}
		}
	})
}

// Creation keeps Spotify's new ID, renaming keeps both names, and removing the list keeps its last name.
func TestPlaylistNameActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		createPlaylist = func(user, name string) (*spotify.Playlist, error) {
			return &spotify.Playlist{ID: pl12, Name: name}, nil
		}
		renamePlaylist = func(string, string) error { return nil }
		deletePlaylist = func(string, string) error { return nil }
		defer func() {
			createPlaylist, renamePlaylist, deletePlaylist = spotify.CreatePlaylist, spotify.RenamePlaylist, spotify.DeletePlaylist
		}()
		a := historyApp(t)
		a.naming = nameDialog{name: "Weekend"}
		a.submitName()
		synctest.Wait()
		before := a.editable(pl11).Name
		a.naming = nameDialog{rename: pl11, name: "Night"}
		a.submitName()
		synctest.Wait()
		a.confirmDelete(a.editable(pl11))
		a.deleteChosen()
		synctest.Wait()
		notes := wantActions(t, a, "playlist_created", "playlist_renamed", "playlist_removed")
		created, renamed, removed := notes[0], notes[1], notes[2]
		if created.TargetID != pl12 || created.Name != "Weekend" ||
			renamed.TargetID != pl11 || renamed.OldName != before || renamed.Name != "Night" ||
			removed.TargetID != pl11 || removed.Name != "Night" {
			t.Fatalf("playlist names: %+v", notes)
		}
	})
}

// Only songs actually added count, and the playlist name belongs to the time of the request.
func TestPlaylistAddActions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		addToPlaylist = func(id string, songs ...string) error {
			if id == pl11 {
				return errors.New("refused")
			}
			if len(songs) != 1 || songs[0] != "3" {
				t.Errorf("sent %v", songs)
			}
			return nil
		}
		defer func() { addToPlaylist = spotify.AddToPlaylist }()
		song := spotify.Track{ID: "3", Name: "Replay", Artists: []spotify.Artist{{Name: "Artist"}}}
		before := a.playlists[pl10].Name
		a.addTo(pl10, []spotify.Track{a.playlists[pl10].Tracks[0], song, song})
		a.setPlaylistName(pl10, "Renamed")
		a.addTo(pl11, []spotify.Track{song})
		synctest.Wait()
		n := wantActions(t, a, "playlist_tracks_added")[0]
		if n.TargetID != pl10 || n.Name != before || len(n.Tracks) != 1 ||
			n.Tracks[0].ID != song.ID || n.Tracks[0].Name != song.Name || !slices.Equal(n.Tracks[0].Artists, song.Artists) {
			t.Fatalf("wrong addition: %+v", n)
		}
	})
}

// Undo links only the successfully restored batch to the removal and cannot run from a second account.
func TestPlaylistUndoHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		removeFromPlaylist = func(string, ...string) error { return nil }
		puts := 0
		putInPlaylist = func(pid string, ids []string, after string) error {
			puts++
			if after != "" {
				return errors.New("refused")
			}
			return nil
		}
		defer func() { removeFromPlaylist, putInPlaylist = spotify.RemoveFromPlaylist, spotify.PutInPlaylist }()
		pl := a.playlists[pl10]
		pl.Tracks = append(pl.Tracks, spotify.Track{ID: "3", UID: "u3"})
		a.removeFrom(pl10, []spotify.Track{pl.Tracks[0], pl.Tracks[2]})
		a.undo.undo()
		synctest.Wait()
		a.removeFrom(pl10, pl.Tracks[:1])
		a.profile = &spotify.Profile{UserID: "second"}
		a.undo.undo()
		synctest.Wait()
		notes := wantActions(t, a, "playlist_tracks_removed", "playlist_tracks_restored", "playlist_tracks_removed")
		n := notes[1]
		if puts != 2 || len(notes[0].Tracks) != 2 || n.UndoOf != notes[0].ID ||
			len(n.Tracks) != 1 || n.Tracks[0].ID != "1" || notes[2].Account != "1" {
			t.Fatalf("undo after %d calls: %+v", puts, notes)
		}
	})
}

// One selection and two loops keep three clocks and link a delayed heart to the second.
func TestRepeatedPlayHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		songs := a.playlists[pl10].Tracks
		a.pl.Cue(songs)
		a.pl.RepeatCycled = a.repeatCycled
		a.expectPlay(songs, 0, spotify.HomeItem{}, "daily", "track")
		a.trackCued(songs[0], false)
		time.Sleep(time.Minute) // a licence isn't sound
		if a.hear.note.ID != "" {
			t.Fatal("counted a request before it played")
		}
		start := time.Now()
		a.listenAt(start, &songs[0], true)
		a.pl.CycleRepeat()
		a.pl.CycleRepeat()
		time.Sleep(31 * time.Second)
		a.trackCued(songs[0], true)
		time.Sleep(time.Second)
		a.listenAt(time.Now(), &songs[0], true)
		time.Sleep(10 * time.Second)
		a.listenAt(time.Now(), &songs[0], false)
		time.Sleep(time.Minute)
		a.listenAt(time.Now(), &songs[0], true)
		at := time.Now()
		accept := make(chan struct{})
		old := likeSong
		defer func() { likeSong = old }()
		likeSong = func(string, bool) error { <-accept; return nil }
		a.toggleLike(&songs[0])
		time.Sleep(21 * time.Second)
		a.trackCued(songs[0], true)
		a.listenAt(time.Now(), &songs[0], true)
		close(accept)
		synctest.Wait()
		if n := a.newAction("track_liked", songs[1].ID, "", songs[1]); n.PlayID != "" {
			t.Fatal("associated a different song")
		}
		time.Sleep(31 * time.Second)
		a.finishPlay()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != 3 {
			t.Fatalf("got %d plays: %v", len(plays), err)
		}
		seen := map[string]bool{}
		for i, p := range plays {
			d := p.MySpotify
			if d.ID == "" || seen[d.ID] || p.Heard() != 31*time.Second || d.SourceType != "daily" {
				t.Fatalf("pass %d: %+v", i, p)
			}
			seen[d.ID] = true
			if i == 0 && (d.Selection != "track" || !d.StartedAt.Equal(start)) ||
				i > 0 && (d.Selection != "repeat" || d.RepeatOf != plays[i-1].MySpotify.ID) {
				t.Fatalf("pass %d origin: %+v", i, d)
			}
		}
		notes := wantActions(t, a, "repeat_one_on", "track_liked")
		if notes[0].PlayID != plays[0].MySpotify.ID || notes[1].PlayID != plays[1].MySpotify.ID || !notes[1].At.Equal(at) {
			t.Fatalf("wrong pass or time: %+v", notes)
		}
	})
}

// A manual replay and an adjacent copy each need a fresh threshold, even with the same URI.
func TestConsecutiveCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		tr := a.playlists[pl10].Tracks[0]
		a.pl.Cue([]spotify.Track{tr, tr})
		a.listenAt(time.Now(), &tr, true)
		time.Sleep(20 * time.Second)
		a.trackCued(tr, true)
		a.listenAt(time.Now(), &tr, true)
		time.Sleep(20 * time.Second)
		a.expectPlay([]spotify.Track{tr}, 0, spotify.HomeItem{}, "search", "track")
		a.trackCued(tr, false)
		a.listenAt(time.Now(), &tr, true)
		time.Sleep(35 * time.Second)
		a.finishPlay()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != 1 || plays[0].Heard() != 35*time.Second || plays[0].MySpotify.SourceType != "search" {
			t.Fatalf("replayed copies: %+v, %v", plays, err)
		}
	})
}

// A phone taking over the same short song used to leave it open until another track played.
func TestLocalPlayEndsOnTransfer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := testConnectApp(t)
		a.historyDir = t.TempDir()
		a.pl.Changed = a.heardNow
		a.pl.SoundChanged = a.heardNow
		a.pl.Finished = a.finishPlay
		a.connect.decorating = true // no catalogue lookups on handoff
		a.pl.Current().Duration = 40000
		a.listenAt(time.Now(), a.pl.Current(), true)
		time.Sleep(21 * time.Second)
		a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"phone","player_state":{"is_playing":true,"track":{"uri":"spotify:track:one"}}}`)})
		time.Sleep(time.Hour)
		a.heardNow()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != 1 || plays[0].Heard() != 21*time.Second || a.hear.note.ID != "" {
			t.Fatalf("local part: %+v, %v", plays, err)
		}
	})
}

// Reordering a playlist records only the tracks the service actually moved.
func TestPlaylistMoveHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		old := moveInPlaylist
		defer func() { moveInPlaylist = old }()
		var result error
		moveInPlaylist = func(string, []string, string) error { return result }
		a.moveTracks(pl10, []int{2}, 1)
		synctest.Wait()
		result = errors.New("refused")
		a.moveTracks(pl10, []int{1}, 3)
		synctest.Wait()
		n := wantActions(t, a, "playlist_tracks_moved")[0]
		if len(n.Tracks) != 1 || n.Tracks[0].ID != "2" {
			t.Fatalf("moved: %+v", n)
		}
	})
}

// A pending Connect pause must not carry the previous listener's sound, choice or stats across sign-out.
func TestLeaveHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		songs := a.playlists[pl10].Tracks
		a.pl.Cue(songs)
		a.pl.ShowVideo(nil)
		a.pl.Control = func(string, any) bool { return true } // sent, still waiting
		a.listenAt(time.Now(), &songs[0], true)
		a.statsOf = []stats{{plays: 1}}
		a.expectPlay(songs, 1, spotify.HomeItem{}, "daily", "track")
		time.Sleep(time.Minute)
		a.leaveHistory()
		a.profile = &spotify.Profile{UserID: "second"}
		a.heardNow()
		if a.pl.Playing() || a.hear.note.ID != "" || a.pendingPlay != nil || a.statsOf != nil {
			t.Fatal("prior playback or stats crossed accounts")
		}
		a.plays.local.Wait()
		for account, want := range map[string]int{"1": 1, "second": 0, "": 0} {
			got, old, err := history.ReadPlays(a.historyDir, account)
			if err != nil || len(got) != want || len(old) != 0 {
				t.Fatalf("account %q: %+v, %+v, %v", account, got, old, err)
			}
		}
	})
}
