package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/player"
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
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		tr := statsSong("a", "A", "1", "x")
		at := time.Now().Add(-time.Minute)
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
	})
}

func listeningPage(t *testing.T, a *app) (func(string, time.Duration), func()) {
	t.Helper()
	posted := make(chan func(), 16)
	a.pl = player.New(func(fn func()) { posted <- fn })
	a.pl.Cue([]spotify.Track{{ID: "one", UID: "old", Duration: 200000}})
	a.pl.Changed = a.heardNow
	a.pl.SoundChanged = a.soundChanged
	a.pl.Cued = a.trackCued
	a.pl.Finished = a.finishPlay
	event := a.pl.PlayPageForTest()
	next := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
		case <-time.After(time.Second):
			t.Fatal("no page callback")
		}
	}
	event("playing", 0)
	event("time", time.Second)
	next()
	return event, next
}

// A queued resume used to create a fresh write stamp for time heard before clearing.
func TestClearHistoryQueuedSound(t *testing.T) {
	for _, duration := range []time.Duration{29500 * time.Millisecond, 30 * time.Second} {
		synctest.Test(t, func(t *testing.T) {
			a := historyApp(t)
			event, next := listeningPage(t, a)
			first := a.hear.note.ID
			time.Sleep(time.Minute)
			event("waiting", time.Minute)
			next()
			event("playing", time.Minute) // delivered after clear
			time.Sleep(time.Second)
			cut := time.Now()
			if err := a.playHistory().ClearPlays(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Second)
			next()
			a.heardNow()
			time.Sleep(duration - time.Second)
			a.finishPlay()
			a.plays.local.Wait()
			plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
			if err != nil {
				t.Fatal(err)
			}
			if duration < 30*time.Second {
				if len(plays) != 0 {
					t.Fatalf("time before clear returned: %+v", plays)
				}
			} else if len(plays) != 1 || plays[0].Heard() != duration || !plays[0].MySpotify.StartedAt.Equal(cut) || plays[0].MySpotify.ID == first {
				t.Fatalf("post-clear listen: %+v", plays)
			}
		})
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

// A rejected request to enter repeat-one used to produce a spurious off on the next press.
func TestConnectRepeatHistoryBurst(t *testing.T) {
	old := connectCommand
	defer func() { connectCommand = old }()
	for _, refused := range []bool{true, false} {
		a := testConnectApp(t)
		a.historyDir = t.TempDir()
		cluster(a, false, true, false)
		var calls int
		connectCommand = func(*spotify.Connect, string, string, map[string]any) error {
			calls++
			if calls == 1 && refused {
				return errors.New("rejected")
			}
			return nil
		}
		a.pl.CycleRepeat()
		a.pl.CycleRepeat()
		if len(a.connect.jobs) != 2 {
			t.Fatal("missing repeat commands")
		}
		(<-a.connect.jobs)()
		(<-a.connect.jobs)()
		if calls != 2 {
			t.Fatalf("sent %d repeat commands", calls)
		}
		if refused {
			wantActions(t, a)
		} else {
			wantActions(t, a, "repeat_one_on", "repeat_one_off")
		}
	}
}

// Rolling a rejected off back to the old UI value must not log another on before a device update.
func TestConnectRepeatHistoryAfterRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := testConnectApp(t)
		a.historyDir = t.TempDir()
		old, post := connectCommand, connectPost
		defer func() { connectCommand, connectPost = old, post }()
		connectPost = func(_ *app, fn func()) { fn() }
		var calls int
		connectCommand = func(*spotify.Connect, string, string, map[string]any) error {
			calls++
			if calls == 2 {
				return errors.New("off rejected")
			}
			return nil
		}
		cluster(a, false, true, false)
		a.pl.CycleRepeat()
		a.pl.CycleRepeat()
		if len(a.connect.jobs) != 2 {
			t.Fatal("missing repeat commands")
		}
		(<-a.connect.jobs)()
		(<-a.connect.jobs)()
		if a.pl.Repeat() != player.RepeatAll {
			t.Fatal("did not reproduce optimistic rollback")
		}
		a.pl.CycleRepeat()
		if len(a.connect.jobs) != 1 {
			t.Fatal("missing retry")
		}
		(<-a.connect.jobs)()
		if calls != 3 {
			t.Fatalf("sent %d commands", calls)
		}
		wantActions(t, a, "repeat_one_on")
		// After the hold settles, a fresh device change is a new baseline.
		cluster(a, false, false, true)
		cluster(a, false, true, false)
		a.pl.CycleRepeat()
		if len(a.connect.jobs) != 1 {
			t.Fatal("missing request after fresh state")
		}
		(<-a.connect.jobs)()
		wantActions(t, a, "repeat_one_on", "repeat_one_on")
	})
}

// A local repeat change while disconnected used to leave the next Connect command with a stale mode.
func TestConnectRepeatHistoryAfterReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := testConnectApp(t)
		a.historyDir = t.TempDir()
		a.pl.RepeatCycled = a.repeatCycled
		old := connectCommand
		defer func() { connectCommand = old }()
		connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return nil }
		cluster(a, false, true, false)
		a.connectEvent(spotify.ConnectEvent{Kind: "receiver_offline"})
		a.pl.CycleRepeat()
		a.playHistory().local.Wait()
		wantActions(t, a, "repeat_one_on")
		a.connectEvent(spotify.ConnectEvent{Kind: "receiver_ready"})
		a.pl.CycleRepeat()
		if len(a.connect.jobs) != 1 || (<-a.connect.jobs)() != nil {
			t.Fatal("missing accepted repeat command after reconnect")
		}
		wantActions(t, a, "repeat_one_on", "repeat_one_off")
	})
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

// A delayed playlist creation used to attach its initial addition to the next repeat.
func TestPlaylistCreationActionsAcrossRepeat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		a.route = route{page: pagePlaylist, playlist: pl12}
		tr := a.playlists[pl10].Tracks[0]
		a.pl.Cue([]spotify.Track{tr})
		a.listenAt(time.Now(), &tr, true)
		requested, play := time.Now(), a.hear.note.ID
		a.naming = nameDialog{name: "Weekend", add: []spotify.Track{tr, tr}}
		oldCreate, oldAdd, oldPost := createPlaylist, addToPlaylist, playlistCreatedPost
		defer func() { createPlaylist, addToPlaylist, playlistCreatedPost = oldCreate, oldAdd, oldPost }()
		reply := make(chan func(), 1)
		playlistCreatedPost = func(_ *app, fn func()) { reply <- fn }
		createPlaylist = func(user, name string) (*spotify.Playlist, error) {
			return &spotify.Playlist{ID: pl12, Name: name}, nil
		}
		addToPlaylist = func(id string, songs ...string) error {
			if id != pl12 || !slices.Equal(songs, []string{tr.ID}) {
				t.Errorf("added %v to %s", songs, id)
			}
			return nil
		}
		a.submitName()
		resume := <-reply
		time.Sleep(time.Second)
		a.trackCued(tr, true)
		a.listenAt(time.Now(), &tr, true)
		resume()
		synctest.Wait()
		n := wantActions(t, a, "playlist_created", "playlist_tracks_added")[1]
		if play == "" || a.hear.note.ID == play || n.PlayID != play || !n.At.Equal(requested) || n.TargetID != pl12 || len(n.Tracks) != 1 {
			t.Fatalf("addition %v for play %s at %v", n, play, requested)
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

// Buffering time must not promote a 29.5-second listen even when both events reach the app late.
func TestHearingStallBelowThreshold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		a.pl.Cue([]spotify.Track{{ID: "short", Duration: 60000}})
		a.soundChanged(time.Now(), true)
		time.Sleep(29 * time.Second)
		stall := time.Now()
		time.Sleep(2 * time.Second)
		resume := time.Now()
		time.Sleep(500 * time.Millisecond)
		a.soundChanged(stall, false)
		a.soundChanged(resume, true)
		a.finishPlay()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != 0 {
			t.Fatalf("short play: %+v, %v", plays, err)
		}
	})
}

// The old song still sounds while a crossfade waits for the next decoder.
func TestHearingDelayedCrossfade(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := historyApp(t)
		old, next := spotify.Track{ID: "old", Duration: 60000}, spotify.Track{ID: "next", Duration: 60000}
		start := time.Now()
		a.listenAt(start, &old, true)
		time.Sleep(22 * time.Second)
		a.beginFade()
		a.trackCued(next, true)
		time.Sleep(9 * time.Second)
		a.listenAt(time.Now(), &next, true)
		time.Sleep(time.Second)
		a.fadeChanged(time.Now(), false, true)
		time.Sleep(5 * time.Second)
		a.finishPlay()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != 1 || plays[0].Track().ID != old.ID || plays[0].Heard() != 32*time.Second || !plays[0].TS.Equal(start.Add(32*time.Second)) {
			t.Fatalf("crossfade: %+v, %v", plays, err)
		}
	})
}

func connectListen(t *testing.T) (*app, func(string, time.Duration), func()) {
	t.Helper()
	a := testConnectApp(t)
	a.historyDir = t.TempDir()
	a.connect.decorating = true // never fetch track metadata
	a.connect.cluster.Active = "local"
	a.connect.cluster.Player.Track.URI = "spotify:track:one"
	a.connect.cluster.Player.Track.UID = "old"
	a.connect.ref = &spotify.ConnectRef{}
	a.connect.machine.ID = "m"
	event, next := listeningPage(t, a)
	a.pl.Control = a.connectControl
	return a, event, next
}

func replaceSong(a *app, machine string, paused bool, seek ...int64) {
	var pos *int64
	if len(seek) > 0 {
		pos = &seek[0]
	}
	at, _ := json.Marshal(pos)
	cmd := fmt.Sprintf(`{"type":"replace_state","seek_to":%s,"state_ref":{"state_index":0,"paused":%t},"state_machine":{"state_machine_id":%q,"states":[{"state_id":"s","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:one","name":"One","duration":200000,"authors":[{"name":"Artist"}]}}]}}`, at, paused, machine)
	a.connectEvent(spotify.ConnectEvent{Kind: "command", Data: json.RawMessage(cmd)})
}

// A pause before Connect rejected a same-song selection used to split a qualifying play in two.
func TestConnectRejectedSelectionHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, event, next := connectListen(t)
		id := a.hear.note.ID
		time.Sleep(20 * time.Second)
		a.expectPlay(a.pl.Queue(), 0, spotify.HomeItem{}, "daily", "track")
		a.pl.PlayQueue(a.pl.Queue(), 0)
		if len(a.connect.jobs) != 1 {
			t.Fatal("missing play command")
		}
		job := <-a.connect.jobs
		replaceSong(a, "m", true)
		old, post := connectCommand, connectPost
		defer func() { connectCommand, connectPost = old, post }()
		connectPost = func(_ *app, fn func()) { fn() }
		connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return errors.New("rejected") }
		if job() == nil || a.pendingPlay != nil || a.pl.Playing() {
			t.Fatal("play was not rejected while paused")
		}
		time.Sleep(2 * time.Second)
		next() // the pause reached the output
		replaceSong(a, "m", false)
		event("playing", 20*time.Second)
		next()
		time.Sleep(15 * time.Second)
		a.finishPlay()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != 1 || plays[0].MySpotify.ID != id || plays[0].Heard() != 35*time.Second {
			t.Fatalf("play after rejection: %+v, %v", plays, err)
		}
	})
}

// A skip to another copy on a fresh machine used to merge two short listens; a seek must not split one.
func TestConnectSkipHistory(t *testing.T) {
	for _, queueFirst := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			a, event, next := connectListen(t)
			id := a.hear.note.ID
			time.Sleep(10 * time.Second)
			replaceSong(a, "m", false)
			a.pl.Seek(0)
			next()
			event("playing", 0)
			next()
			if id == "" || a.hear.note.ID != id {
				t.Fatal("seek split the first listen")
			}
			time.Sleep(10 * time.Second)
			a.pl.Next()
			queue := func() {
				a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","player_state":{"is_playing":true,"track":{"uri":"spotify:track:one","uid":"new"}}}`)})
			}
			if queueFirst {
				queue()
			}
			replaceSong(a, "new", false)
			if !queueFirst {
				queue()
			}
			if a.pl.Current().UID != "new" || a.hear.note.ID == id || a.hear.note.ID == "" {
				t.Fatal("same-song skip did not start a fresh listen")
			}
			time.Sleep(20 * time.Second)
			a.finishPlay()
			a.plays.local.Wait()
			plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
			if err != nil || len(plays) != 0 {
				t.Fatalf("combined adjacent copies: %+v, %v", plays, err)
			}
		})
	}
}

// A delayed queue UID used to add part of the second listen to the first and mislink a like.
func TestConnectSkipHistoryTimed(t *testing.T) {
	for _, tc := range []struct{ queueFirst, paused bool }{{true, false}, {false, false}, {false, true}} {
		queueFirst := tc.queueFirst
		synctest.Test(t, func(t *testing.T) {
			a, event, next := connectListen(t)
			replaceSong(a, "m", false)
			first := a.hear.note.ID
			queue := func() {
				a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: json.RawMessage(`{"active_device_id":"local","player_state":{"is_playing":true,"track":{"uri":"spotify:track:one","uid":"new"}}}`)})
			}
			time.Sleep(27 * time.Second)
			if tc.paused {
				time.Sleep(2 * time.Second)
				replaceSong(a, "m", true)
				next() // let the real pause reach the output
			}
			a.pl.Next()
			if queueFirst {
				queue()
			}
			time.Sleep(2 * time.Second)
			if a.hear.note.ID != first || first == "" {
				t.Fatal("queue cut off the old output early")
			}
			replaceSong(a, "next", tc.paused, 0)
			if a.pl.Sounding() {
				t.Fatal("still sounding during the seek")
			}
			if tc.paused {
				time.Sleep(time.Second)
				replaceSong(a, "next", false)
			} else {
				next() // resume the real player after its seek timer
			}
			time.Sleep(500 * time.Millisecond)
			start := time.Now()
			event("playing", 0)
			next()
			time.Sleep(time.Second)
			like := a.newAction("track_liked", "one", "One", *a.pl.Current())
			like.record(nil)
			time.Sleep(time.Second)
			if !queueFirst {
				queue()
			}
			time.Sleep(28 * time.Second)
			a.finishPlay()
			a.plays.local.Wait()
			plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
			n := wantActions(t, a, "track_liked")[0]
			if err != nil || len(plays) != 1 || plays[0].Heard() != 30*time.Second || !plays[0].MySpotify.StartedAt.Equal(start) ||
				n.PlayID == "" || n.PlayID == first || n.PlayID != plays[0].MySpotify.ID {
				t.Fatalf("queue first %v, plays %+v, like %+v, error %v", queueFirst, plays, n, err)
			}
		})
	}
}

// The machine may arrive before any queue UID. A user skip still restarts a copy, but a seek does not.
func TestConnectSkipHistoryWithoutUID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, event, next := connectListen(t)
		a.connect.cluster.Player.Track = spotify.ConnectTrack{}
		replaceSong(a, "m", false)
		first := a.hear.note.ID
		if first == "" || a.pl.Current().UID != "" {
			t.Fatal("expected a machine-only listen")
		}
		time.Sleep(10 * time.Second)
		a.pl.Seek(0)
		next()
		event("playing", 0)
		next()
		if a.hear.note.ID != first {
			t.Fatal("ordinary seek split the first listen")
		}
		time.Sleep(10 * time.Second)
		a.pl.Next()
		replaceSong(a, "next", false, 0)
		next()
		event("playing", 0)
		next()
		second := a.hear.note.ID
		time.Sleep(20 * time.Second)
		a.finishPlay()
		a.plays.local.Wait()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || first == second || second == "" || len(plays) != 0 {
			t.Fatalf("merged two copies without UIDs: %+v, %v", plays, err)
		}
	})
}

// A phone taking over the same short song used to leave it open until another track played.
func TestLocalPlayEndsOnTransfer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := testConnectApp(t)
		a.historyDir = t.TempDir()
		a.pl.Changed = a.heardNow
		a.pl.SoundChanged = a.soundChanged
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
