package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// listeningDayApp opens a day's songs in the order they were heard.
func listeningDayApp(day time.Time, tracks ...spotify.Track) *app {
	plays := make([]statsPlay, len(tracks))
	for i, track := range tracks {
		plays[i] = statsPlay{At: day.Add(time.Duration(i) * time.Minute), Heard: time.Minute, Track: track}
	}
	a := listeningApp(day.Add(12*time.Hour), plays)
	a.route.day = day
	return a
}

// Adding a song to the queue used to mark every occurrence of the current song as playing.
func TestListeningDayQueue(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	repeat := one
	repeat.Name = "Four Seasons" // Same ID, different title when recorded again.
	a := listeningDayApp(day, one, two, repeat)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// A pending playlist with the same first song and length must not get credit.
	a.queuedFrom = &queued{from: spotify.HomeItem{List: &spotify.Playlist{ID: "old"}}, first: one.ID, n: 3}
	click(t, tt, repeat.Name)
	a.notePlayedFrom()
	if len(a.playedFrom) != 0 {
		t.Fatal("playing a day put the previous playlist in recently played")
	}
	tracks := a.statsOf[2].days[day].songs
	row := func(want int) {
		t.Helper()
		if got := a.playingDayRow(tracks, a.pl.Current().ID); got != want {
			t.Fatalf("playing row %d, want %d", got, want)
		}
	}
	row(2)
	if !a.pl.AddToQueue(statsSong("c", "晴天", "3", "z")) {
		t.Fatal("could not append to the queue")
	}
	a.pl.ToggleShuffle()
	row(2)
	tracks = append(tracks, one)
	row(2)
	a.pl.ConnectQueue([]spotify.Track{one})
	row(-1)
	a.playQueue(tracks, 0) // Identical songs, unrelated source.
	row(-1)
	a.playQueue([]spotify.Track{two}, 0)
	row(1)
}

// A missing URI must not shift the selected repeat, become actionable
// through Select All or change the number of listens on a day.
func TestListeningDayMixedQueue(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageStats}
	var rows []history.Play
	for i, tr := range []spotify.Track{
		{ID: "a", Name: "四季"}, {Name: "普通包", Artists: []spotify.Artist{{Name: "无编号的歌手"}}},
		{ID: "b", Name: "宝船"}, {ID: "a", Name: "重听四季"},
	} {
		rows = append(rows, history.LocalPlay(tr.Name, "listener", day, day.Add(time.Minute), time.Minute, tr, history.Origin{}))
		if i == 1 || i == 2 {
			rows[i].MySpotify.StartedAt = time.Time{}
			rows[i].TS = day
		}
	}
	a.statsOf = statsFor(rows, day.Add(time.Hour))
	d := a.statsOf[0].days[day]
	if d == nil || len(d.songs) != 4 || d.heard != 4*time.Minute || d.top == nil || d.top.ID != "a" {
		t.Fatalf("lost a listen or ranked the wrong song: %+v", d)
	}
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	click(t, tt, shortDate(day, true))
	click(t, tt, "普通包")
	if a.pl.Current() != nil || a.pendingPlay != nil {
		t.Fatal("a display-only listen started playback")
	}
	saveTestFrame(t, tt, "listening-mixed.png")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	if got := a.chosenSongs(d.songs); len(got) != 3 || got[1].ID != "b" {
		t.Fatalf("Select All included the row without a URI: %+v", got)
	}
	click(t, tt, "重听四季")
	if q := a.pl.Queue(); len(q) != 3 || q[0].ID != "a" || q[1].ID != "b" || q[2].ID != "a" || a.playingDayRow(d.songs, "a") != 3 {
		t.Fatalf("selected the wrong repeat in %+v", q)
	}
	if req := a.pendingPlay; req == nil || req.Selection != "track" || req.SourceType != "history" {
		t.Fatalf("row click lost the play origin: %+v", req)
	}
	click(t, tt, "播放全部")
	if q := a.pl.Queue(); len(q) != 3 || a.playingDayRow(d.songs, "a") != 0 || a.pendingPlay == nil || a.pendingPlay.Selection != "collection" {
		t.Fatalf("Play All lost the queue or source: %+v, %+v", q, a.pendingPlay)
	}
}

// A late insert reused the selected row numbers for different songs,
// including a song with no URI, when adding the selection to the queue.
func TestListeningDaySelectionRefresh(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	missing := spotify.Track{Name: "无编号"}
	a := listeningDayApp(day, one, missing, two)
	a.pl.Cue([]spotify.Track{{ID: "start", Name: "开头"}})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.ClickWith(ui.Cmd, two.Name); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	if a.chosen.Len() != 2 {
		t.Fatal("expected both playable rows to be selected")
	}
	updated := listeningDayApp(day, one, statsSong("x", "迟到", "1", "x"), missing, two)
	a.showStats(a.statsGen, a.historyAccount(), history.Stamp{}, updated.statsOf, nil, false)
	tt.Frame()
	if err := tt.RightClick(one.Name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到待播清单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if q := a.pl.Queue(); len(q) != 2 || q[1].ID != "a" || a.chosenFrom != "" {
		t.Fatalf("stale selection after insert: queue %+v, anchor %q", q, a.chosenFrom)
	}
}

// A full day's queue survived sign-out and could also be restored by a different account.
func TestListeningDayQueueAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(was func() (string, error)) { sessionPath = was }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	tracks := []spotify.Track{one, two, one}
	a := listeningDayApp(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), tracks...)
	defer func(after func(time.Duration, func())) { sessionAfter = after }(sessionAfter)
	sessionAfter = func(time.Duration, func()) {}
	a.pl.Changed = a.playbackChanged
	a.playDay(tracks, 2)
	a.playbackChanged() // The test player drops asynchronous media callbacks.
	if a.savedSession == "" {
		t.Fatal("playback did not save the day as it began")
	}
	checkOther := func() {
		t.Helper()
		b := newTestApp()
		b.profile.UserID = "other"
		b.restoreSession()
		if b.pl.Current() != nil || len(b.pl.Queue()) != 0 {
			t.Error("another account restored the day's songs")
		}
	}
	checkOther()
	a.playsCleared()
	checkOther()
	a.leaveHistory()
	a.profile.UserID = "other"
	a.saveSession()
	if a.pl.Current() != nil || len(a.pl.Queue()) != 0 {
		t.Error("another account could still browse the old queue")
	}
	checkOther()
	a.route = route{page: pageStats, day: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}
	a.playDay(tracks, 0)
	pl := &spotify.Playlist{ID: "spotify:playlist:test", Tracks: tracks}
	a.playPlaylistFrom(pl, tracks, 1)
	a.saveSession()
	a.leaveHistory()
	if len(a.pl.Queue()) != 3 {
		t.Fatal("an ordinary queue was discarded")
	}
	b := newTestApp()
	b.restoreSession()
	if len(b.pl.Queue()) != 3 || b.pl.Current() == nil || b.pl.Current().ID != two.ID || b.activeSourceID() != pl.ID {
		t.Fatal("an ordinary playlist session no longer restores")
	}
}

// The day and ranking menus used to create queues that another listener could open.
func TestListeningDayMenuAccount(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		existing, all, next, ranking bool
		want                         int
	}{
		{name: "new", all: true, want: 2},
		{name: "append", existing: true, all: true, want: 3},
		{name: "single", existing: true, want: 2},
		{name: "next", existing: true, next: true, want: 2},
		{name: "ranking", all: true, ranking: true, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "session.json")
			defer func(was func() (string, error)) { sessionPath = was }(sessionPath)
			sessionPath = func() (string, error) { return path, nil }
			one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
			a := listeningDayApp(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), one, spotify.Track{Name: "无编号"}, two)
			if tc.ranking {
				a.route.day = time.Time{}
			}
			if tc.existing {
				a.pl.Cue([]spotify.Track{{ID: "start", Name: "开头"}})
			}
			tt := ui.NewTester(a.view, 1200, 1300)
			tt.Frame()
			if tc.all {
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Frame()
			}
			if err := tt.RightClick(one.Name); err != nil {
				t.Fatal(err)
			}
			item := "添加到待播清单"
			if tc.next {
				item = "下一首播放"
			}
			if err := tt.ChooseMenuItem(item); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if q := a.pl.Queue(); len(q) != tc.want || tc.all && !tc.ranking && (q[len(q)-2].ID != "a" || q[len(q)-1].ID != "b") {
				t.Fatalf("unexpected menu queue: %+v", q)
			}
			a.saveSession()
			own := newTestApp()
			own.restoreSession()
			if len(own.pl.Queue()) != tc.want {
				t.Fatal("the owner lost the queue on restart")
			}
			a.leaveHistory()
			if a.pl.Current() != nil || len(a.pl.Queue()) != 0 {
				t.Error("history menu left songs on sign-out")
			}
			other := newTestApp()
			other.profile.UserID = "other"
			other.restoreSession()
			if len(other.pl.Queue()) != 0 {
				t.Error("another account restored the menu queue")
			}
		})
	}
}

// A rejected Connect play used to hide an ordinary playlist, and a confirmed
// playlist replacing the day was still treated as the private queue.
func TestListeningDayConnectAccount(t *testing.T) {
	songs := []spotify.Track{{ID: "a", Name: "四季"}, {ID: "b", Name: "宝船"}}
	pl := &spotify.Playlist{ID: "spotify:playlist:regular", Tracks: []spotify.Track{{ID: "one", Name: "开头"}}}
	for _, step := range []string{"reconnecting", "pending", "rejected", "accepted", "in flight", "both confirmed", "replaced"} {
		t.Run(step, func(t *testing.T) {
			a := listeningConnect(t)
			a.here(func() { a.playPlaylistFrom(pl, pl.Tracks, 0) })
			a.connect.ref = &spotify.ConnectRef{}
			if step == "reconnecting" {
				a.connect.observer = false
			}
			a.playDay(songs, 0)
			if step == "rejected" {
				cmd, post := connectCommand, connectPost
				defer func() { connectCommand, connectPost = cmd, post }()
				connectPost = func(_ *app, f func()) { f() }
				connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return fmt.Errorf("rejected") }
				if len(a.connect.jobs) != 1 || (<-a.connect.jobs)() == nil {
					t.Fatal("play did not get rejected")
				}
			}
			replace := func(id string) {
				data := fmt.Sprintf(`{"type":"replace_state","state_ref":{"state_index":0},"state_machine":{"state_machine_id":"m-%s","states":[{"state_id":"s","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:%s","name":"Song"}}]}}`, id, id)
				a.connectEvent(spotify.ConnectEvent{Kind: "command", Data: []byte(data)})
			}
			if step == "in flight" || step == "both confirmed" {
				// The day can still arrive before a second, ordinary request.
				a.playPlaylistFrom(pl, pl.Tracks, 0)
			}
			if step == "accepted" || step == "in flight" || step == "both confirmed" || step == "replaced" {
				replace("a")
				if a.pl.Current() == nil || a.pl.Current().ID != "a" {
					t.Fatal("missing day confirmation")
				}
			}
			if step == "replaced" {
				a.playPlaylistFrom(pl, pl.Tracks, 0)
			}
			if step == "replaced" || step == "both confirmed" {
				replace("one")
			}
			a.saveSession()
			a.leaveHistory()
			for _, app := range []*app{a, otherSession()} {
				cur := app.pl.Current()
				if step == "accepted" || step == "in flight" {
					if cur != nil {
						t.Errorf("accepted day exposed %s", cur.ID)
					}
				} else if cur == nil || cur.ID != "one" {
					t.Errorf("ordinary playlist lost on %s: %+v", step, cur)
				}
			}
		})
	}
}

// Remote requests must leave the current session alone until the device
// publishes the new queue, including an addition to a playing playlist.
func TestListeningDayConnectMirror(t *testing.T) {
	const list = "spotify:playlist:regular"
	for _, add := range []bool{false, true} {
		a := listeningConnect(t)
		cluster := func(context, next, provider string) {
			data := fmt.Sprintf(`{"active_device_id":"phone","player_state":{"is_playing":true,"context_uri":%q,"track":{"uri":"spotify:track:a","metadata":{"title":"A","artist_name":"One"}},"next_tracks":[{"uri":"spotify:track:%s","provider":%q,"metadata":{"title":"Song","artist_name":"Two"}}]}}`, context, next, provider)
			a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: []byte(data)})
		}
		cluster(list, "c", "context")
		songs := []spotify.Track{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}
		if add {
			a.pl.QueueTrack(songs[1], false, a.historyAccount())
		} else {
			a.playDay(songs, 0)
		}
		cluster(list, "c", "context")
		if a.pl.PrivateQueue() {
			t.Fatal("the unchanged queue was made private")
		}
		if add {
			cluster(list, "b", "queue")
		} else {
			cluster("", "b", "context")
		}
		if !a.pl.PrivateQueue() || len(a.pl.Queue()) != 2 || a.pl.Queue()[1].ID != "b" {
			t.Fatal("remote day songs were not protected")
		}
		pl := &spotify.Playlist{ID: list, Tracks: []spotify.Track{{ID: "a"}, {ID: "c"}}}
		a.playPlaylistFrom(pl, pl.Tracks, 0)
		if !a.pl.PrivateQueue() {
			t.Fatal("playlist request made the old day public")
		}
		cluster(list, "c", "context")
		if a.pl.PrivateQueue() || len(a.pl.Queue()) != 2 || a.pl.Queue()[1].ID != "c" {
			t.Fatal("remote playlist did not replace the day")
		}
	}
}

// listeningConnect uses the real synchronous session save, with the
// periodic save disabled so an early unprotected snapshot cannot be hidden.
func listeningConnect(t *testing.T) *app {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.json")
	old, after := sessionPath, sessionAfter
	t.Cleanup(func() { sessionPath, sessionAfter = old, after })
	sessionPath = func() (string, error) { return path, nil }
	sessionAfter = func(time.Duration, func()) {}
	a := testConnectApp(t)
	a.pl.Changed = a.playbackChanged
	a.route = route{page: pageStats, day: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)}
	return a
}

func listeningSnapshot(a *app, device, current, provider, next string) {
	data := fmt.Sprintf(`{"active_device_id":%q,"player_state":{"is_playing":true,"track":{"uri":"spotify:track:%s","provider":%q,"metadata":{"title":"Song","artist_name":"One"}},"next_tracks":[%s]}}`, device, current, provider, next)
	a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: []byte(data)})
}

func listeningNext(id, provider, uid string) string {
	return fmt.Sprintf(`{"uri":"spotify:track:%s","provider":%q,"uid":%q,"metadata":{"title":"Next","artist_name":"Two"}}`, id, provider, uid)
}

func listeningMachine(a *app, id, next string) {
	data := fmt.Sprintf(`{"type":"replace_state","state_ref":{"state_index":0},"state_machine":{"state_machine_id":%q,"states":[{"state_id":"s","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"t","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:a","name":"Song","authors":[{"name":"One"}]}},{"metadata":{"uri":"spotify:track:%s","name":"Next","authors":[{"name":"Two"}]}}]}}`, id, next)
	a.connectEvent(spotify.ConnectEvent{Kind: "command", Data: []byte(data)})
}

func otherSession() *app {
	b := newTestApp()
	b.profile.UserID = "other"
	b.restoreSession()
	return b
}

// Replaying an unchanged queue without UIDs used to retain every request indefinitely.
func TestListeningDayConnectRepeatedRequest(t *testing.T) {
	a := listeningConnect(t)
	sent := captureConnectCommands(t)
	snapshot := func() { listeningSnapshot(a, "phone", "a", "context", listeningNext("b", "context", "")) }
	snapshot()
	day := []spotify.Track{{ID: "a"}, {ID: "b"}}
	for range 50 {
		a.playDay(day, 0)
		drainConnectJobs(a)
		snapshot()
	}
	if len(*sent) != 50 || len(a.connect.queueChanges) != 1 || a.pl.PrivateQueue() {
		t.Fatalf("sent %d, pending %d, private %v", len(*sent), len(a.connect.queueChanges), a.pl.PrivateQueue())
	}
	a.playDay([]spotify.Track{{ID: "a"}, {ID: "c"}}, 0)
	drainConnectJobs(a)
	listeningSnapshot(a, "phone", "a", "context", listeningNext("c", "context", ""))
	if !a.pl.PrivateQueue() || len(a.connect.queueChanges) != 0 {
		t.Fatal("a different tail did not confirm the new day")
	}
}

// Missing queue updates must neither block a fresh play nor expose a late private one.
func TestListeningDayConnectMissingUpdates(t *testing.T) {
	a := listeningConnect(t)
	sent := captureConnectCommands(t)
	post := connectPost
	defer func() { connectPost = post }()
	connectPost = func(_ *app, f func()) { f() }
	listeningSnapshot(a, "phone", "original", "context", "")
	a.pl.QueueTrack(spotify.Track{ID: "extra"}, false, a.historyAccount())
	for i := range maxQueueChanges + 10 {
		a.playDay([]spotify.Track{{ID: fmt.Sprint(i)}}, 0)
		drainConnectJobs(a)
	}
	listeningSnapshot(a, "phone", "original", "context", "")
	if a.pl.PrivateQueue() || len(a.connect.queueChanges) > maxQueueChanges {
		t.Fatal("lost the unchanged public queue or retained every request")
	}
	a.plFilter = "filtered"
	pl := &spotify.Playlist{ID: "spotify:playlist:normal", Tracks: []spotify.Track{{ID: "public"}}}
	// The first private reply arrives before a matching public request fails.
	a.playPlaylistFrom(pl, []spotify.Track{{ID: "0"}}, 0)
	listeningSnapshot(a, "phone", "0", "context", "")
	accept := connectCommand
	connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return fmt.Errorf("rejected") }
	drainConnectJobs(a)
	connectCommand = accept
	if !a.pl.PrivateQueue() {
		t.Fatal("the first private reply was made public")
	}
	a.playPlaylistFrom(pl, pl.Tracks, 0)
	drainConnectJobs(a)
	listeningSnapshot(a, "phone", "public", "context", "")
	if len(*sent) != maxQueueChanges+12 || a.pl.PrivateQueue() {
		t.Fatal("a new ordinary playlist could not replace the old requests")
	}
	listeningSnapshot(a, "phone", "public", "context", listeningNext("extra", "queue", "late"))
	if !a.pl.PrivateQueue() {
		t.Fatal("an earlier private addition arrived after the playlist")
	}
	own := newTestApp()
	own.restoreSession()
	if q := own.pl.Queue(); len(q) != 2 || q[1].ID != "extra" || otherSession().pl.Current() != nil {
		t.Fatal("the late addition wasn't saved for its owner alone")
	}
	listeningSnapshot(a, "speaker", "next", "context", "")
	if a.connect.awaitingQueue() {
		t.Fatal("old confirmations survived a device switch")
	}
}

// A failed replay must only withdraw its own attempt, even if the other reply is late.
func TestListeningDayConnectRepeatedFailure(t *testing.T) {
	cmd, post := connectCommand, connectPost
	defer func() { connectCommand, connectPost = cmd, post }()
	connectPost = func(_ *app, f func()) { f() }
	for _, success := range []int{0, 1, 2} {
		a := listeningConnect(t)
		listeningSnapshot(a, "phone", "x", "context", "")
		attempt := 0
		connectCommand = func(*spotify.Connect, string, string, map[string]any) error {
			attempt++
			if attempt != success {
				return fmt.Errorf("rejected")
			}
			return nil
		}
		for range 2 {
			a.playDay([]spotify.Track{{ID: "a"}}, 0)
		}
		drainConnectJobs(a)
		listeningSnapshot(a, "phone", "a", "context", "")
		if attempt != 2 || a.pl.PrivateQueue() != (success != 0) || len(a.connect.queueChanges) != 0 {
			t.Errorf("wrong queue ownership after successful attempt %d", success)
		}
	}
}

// A replacement starting with the same song used to make the old day's
// tail public while the cluster still supplied that tail to the new machine.
func TestListeningDayConnectOldTail(t *testing.T) {
	for _, step := range []string{"machine first", "cluster caught up"} {
		t.Run(step, func(t *testing.T) {
			a := listeningConnect(t)
			a.playDay([]spotify.Track{{ID: "a"}, {ID: "b"}}, 0)
			listeningMachine(a, "day", "b")
			listeningSnapshot(a, "local", "a", "context", listeningNext("b", "context", "b"))
			a.plFilter = "filtered"
			pl := &spotify.Playlist{ID: "spotify:playlist:normal", Tracks: []spotify.Track{{ID: "a"}, {ID: "c"}}}
			a.playPlaylistFrom(pl, pl.Tracks, 0)
			listeningMachine(a, "list", "c")
			if step == "cluster caught up" {
				listeningSnapshot(a, "local", "a", "context", listeningNext("c", "context", "c"))
			}
			a.saveSession()
			a.leaveHistory()
			b := otherSession()
			for _, app := range []*app{a, b} {
				q := app.pl.Queue()
				if step == "machine first" && len(q) != 0 || step == "cluster caught up" && (len(q) != 2 || q[1].ID != "c") {
					t.Fatalf("wrong queue after account switch: %+v", q)
				}
			}
		})
	}
}

// The first mirror update can already be playing the addition. Its
// synchronous save used to precede the account check.
func TestListeningDayConnectImmediateSave(t *testing.T) {
	a := listeningConnect(t)
	listeningSnapshot(a, "phone", "a", "context", "")
	a.pl.QueueTrack(spotify.Track{ID: "b"}, false, a.historyAccount())
	listeningSnapshot(a, "phone", "b", "queue", "")
	a.leaveHistory()
	own := newTestApp()
	own.restoreSession()
	if own.pl.Current() == nil || own.pl.Current().ID != "b" {
		t.Fatal("the immediate save missed B")
	}
	if otherSession().pl.Current() != nil {
		t.Fatal("B was saved without its account before the timer")
	}
}

// A machine can publish a private addition before the cluster lists it.
func TestListeningDayConnectMachineAddition(t *testing.T) {
	a := listeningConnect(t)
	listeningMachine(a, "ordinary", "c")
	a.pl.QueueTrack(spotify.Track{ID: "b"}, false, a.historyAccount())
	listeningMachine(a, "addition", "b")
	if q := a.pl.Queue(); len(q) != 2 || q[1].ID != "b" {
		t.Fatalf("no machine tail: %+v", q)
	}
	a.saveSession()
	a.leaveHistory()
	if len(a.pl.Queue()) != 0 || otherSession().pl.Current() != nil {
		t.Fatal("the machine's unconfirmed day addition escaped")
	}
}

// An unchanged snapshot of a previously queued song is not confirmation
// of a second addition, especially when that command fails.
func TestListeningDayConnectDuplicateAddition(t *testing.T) {
	for _, step := range []string{"rejected", "added", "new uid"} {
		t.Run(step, func(t *testing.T) {
			a := listeningConnect(t)
			prev := listeningNext("b", "queue", "old")
			listeningSnapshot(a, "phone", "a", "context", prev)
			a.pl.QueueTrack(spotify.Track{ID: "b"}, false, a.historyAccount())
			listeningSnapshot(a, "phone", "a", "context", prev)
			if a.pl.PrivateQueue() {
				t.Error("unchanged queue became private")
			}
			switch step {
			case "rejected":
				cmd, post := connectCommand, connectPost
				defer func() { connectCommand, connectPost = cmd, post }()
				connectPost = func(_ *app, f func()) { f() }
				connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return fmt.Errorf("rejected") }
				if len(a.connect.jobs) != 1 || (<-a.connect.jobs)() == nil {
					t.Fatal("addition did not get rejected")
				}
			case "added":
				listeningSnapshot(a, "phone", "a", "context", prev+","+listeningNext("b", "queue", ""))
			case "new uid":
				listeningSnapshot(a, "phone", "a", "context", listeningNext("b", "queue", "new"))
			}
			a.saveSession()
			a.leaveHistory()
			for _, app := range []*app{a, otherSession()} {
				q := app.pl.Queue()
				if step == "rejected" && len(q) != 2 || step != "rejected" && len(q) != 0 {
					t.Fatalf("wrong queue after sign-out: %+v", q)
				}
			}
		})
	}
}

// The old cluster can supply a suffix of the previous day, including
// duplicates, even when every ID appears in the new filtered list.
func TestListeningDayConnectTruncatedTail(t *testing.T) {
	for _, step := range []string{"stale", "replaced"} {
		t.Run(step, func(t *testing.T) {
			a := listeningConnect(t)
			day := []spotify.Track{{ID: "x"}, {ID: "a"}, {ID: "b"}, {ID: "b"}}
			a.here(func() { a.playDay(day, 0) })
			listeningSnapshot(a, "local", "x", "context", listeningNext("a", "context", "a")+","+listeningNext("b", "context", "b1")+","+listeningNext("b", "context", "b2"))
			a.plFilter = "filtered"
			pl := &spotify.Playlist{ID: "spotify:playlist:normal", Tracks: []spotify.Track{{ID: "a"}, {ID: "c"}, {ID: "b"}}}
			a.playPlaylistFrom(pl, pl.Tracks, 0)
			listeningMachine(a, "list", "c")
			if step == "replaced" {
				listeningSnapshot(a, "local", "a", "context", listeningNext("c", "context", "c")+","+listeningNext("b", "context", "b"))
			}
			if q := a.pl.Queue(); len(q) != 3 || q[0].ID != "a" {
				t.Fatalf("missing published tail: %+v", q)
			}
			a.saveSession()
			a.leaveHistory()
			for _, app := range []*app{a, otherSession()} {
				q := app.pl.Queue()
				if step == "stale" && len(q) != 0 || step == "replaced" && (len(q) != 3 || q[1].ID != "c") {
					t.Fatalf("wrong tail after account switch: %+v", q)
				}
			}
		})
	}
}

// A new day machine can move to its second song while the cluster still
// shows the older playlist that started on the same song.
func TestListeningDayConnectEarlyAdvance(t *testing.T) {
	a := listeningConnect(t)
	listeningMachine(a, "ordinary", "c")
	listeningSnapshot(a, "local", "a", "context", listeningNext("c", "context", "c"))
	a.playDay([]spotify.Track{{ID: "a"}, {ID: "b"}}, 0)
	listeningMachine(a, "day", "b")
	a.applyConnect(&spotify.ConnectRef{Index: 1}, nil)
	if cur := a.pl.Current(); cur == nil || cur.ID != "b" {
		t.Fatal("the machine did not advance to B")
	}
	a.saveSession()
	a.leaveHistory()
	if len(a.pl.Queue()) != 0 || otherSession().pl.Current() != nil {
		t.Error("second song escaped while waiting for the day snapshot")
	}
}

// A playlist replay requested after a day addition used to consume
// the addition's acknowledgement before the replay itself was accepted.
func TestListeningDayConnectAddThenReplay(t *testing.T) {
	for _, step := range []string{"rejected", "replaced"} {
		t.Run(step, func(t *testing.T) {
			a := listeningConnect(t)
			pl := &spotify.Playlist{ID: "spotify:playlist:normal", Tracks: []spotify.Track{{ID: "a"}, {ID: "c"}}}
			cluster := func(added bool) {
				next := listeningNext("c", "context", "c")
				if added {
					next = listeningNext("b", "queue", "b") + "," + next
				}
				data := fmt.Sprintf(`{"active_device_id":"phone","player_state":{"context_uri":%q,"track":{"uri":"spotify:track:a","metadata":{"title":"A","artist_name":"One"}},"next_tracks":[%s]}}`, pl.ID, next)
				a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: []byte(data)})
			}
			cluster(false)
			a.pl.QueueTrack(spotify.Track{ID: "b"}, false, a.historyAccount())
			a.playPlaylistFrom(pl, pl.Tracks, 0)
			cluster(true)
			cluster(true)
			if !a.pl.PrivateQueue() {
				t.Error("the replay consumed the addition's confirmation")
			}
			if step == "rejected" {
				cmd, post := connectCommand, connectPost
				defer func() { connectCommand, connectPost = cmd, post }()
				connectPost = func(_ *app, f func()) { f() }
				connectCommand = func(_ *spotify.Connect, _, action string, _ map[string]any) error {
					if action == "play" {
						return fmt.Errorf("rejected")
					}
					return nil
				}
				if len(a.connect.jobs) != 2 || (<-a.connect.jobs)() != nil || (<-a.connect.jobs)() == nil {
					t.Fatal("expected only the replay to fail")
				}
			} else {
				cluster(false)
			}
			a.saveSession()
			a.leaveHistory()
			for _, app := range []*app{a, otherSession()} {
				q := app.pl.Queue()
				if step == "rejected" && len(q) != 0 || step == "replaced" && (len(q) != 2 || q[1].ID != "c") {
					t.Fatalf("wrong replay result after account switch: %+v", q)
				}
			}
		})
	}
}

// A single mirror snapshot may confirm both day playback and a normal
// queue insertion. Save all entries, with the day owner's restriction.
func TestListeningDayConnectMergedMirror(t *testing.T) {
	for _, tc := range []struct {
		day, want string
		shuffle   bool
	}{
		{"ab", "adb", false},
		{"aba", "adba", false},
		{"abac", "adacb", true},
		{"ab", "dab", false},
	} {
		t.Run(fmt.Sprintf("%s-shuffle-%v", tc.want, tc.shuffle), func(t *testing.T) {
			a := listeningConnect(t)
			listeningSnapshot(a, "phone", "x", "context", "")
			if tc.shuffle {
				a.here(func() { a.pl.ToggleShuffle() })
			}
			var day []spotify.Track
			for _, id := range tc.day {
				day = append(day, spotify.Track{ID: string(id)})
			}
			var rows []string
			for i, id := range tc.want[1:] {
				provider := "context"
				if id == 'd' {
					provider = "queue"
				}
				rows = append(rows, listeningNext(string(id), provider, fmt.Sprint(i+1)))
			}
			a.playDay(day, 0)
			if tc.shuffle {
				// AAAB has the right length but one more A than the requested ABAC.
				extra := listeningNext("a", "context", "1") + "," + listeningNext("a", "context", "2") + "," + listeningNext("b", "context", "3")
				listeningSnapshot(a, "phone", "a", "context", extra)
				if a.pl.PrivateQueue() {
					t.Fatal("shuffle accepted more copies than requested")
				}
			}
			a.pl.AddToQueue(spotify.Track{ID: "d"})
			current := "context"
			if tc.want[0] == 'd' {
				current = "queue"
			}
			listeningSnapshot(a, "phone", tc.want[:1], current, strings.Join(rows, ","))
			check := func(app *app) {
				t.Helper()
				q := app.pl.Queue()
				if len(q) != len(tc.want) || !app.pl.PrivateQueue() {
					t.Fatalf("unprotected or incomplete queue: %+v", q)
				}
				for i := range q {
					if q[i].ID != tc.want[i:i+1] {
						t.Fatalf("changed order: %+v", q)
					}
				}
			}
			check(a)
			own := newTestApp()
			own.restoreSession()
			check(own)
			a.leaveHistory()
			if len(a.pl.Queue()) != 0 || otherSession().pl.Current() != nil {
				t.Fatal("the merged mirror escaped on sign-out")
			}
		})
	}
}

// The first snapshot of a new playlist is the baseline for a later
// addition, even if the old playlist already had the same queued song.
func TestListeningDayConnectReplaceThenAdd(t *testing.T) {
	a := listeningConnect(t)
	next := listeningNext("c", "context", "")
	listeningSnapshot(a, "phone", "a", "context", next)
	b := spotify.Track{ID: "b"}
	a.pl.QueueTrack(b, false, a.historyAccount())
	listeningSnapshot(a, "phone", "a", "context", listeningNext("b", "queue", "")+","+next)
	if !a.pl.PrivateQueue() {
		t.Fatal("missing first addition")
	}
	pl := &spotify.Playlist{ID: "spotify:playlist:other", Tracks: []spotify.Track{{ID: "d"}, {ID: "e"}}}
	a.playPlaylistFrom(pl, pl.Tracks, 0)
	a.pl.QueueTrack(b, false, a.historyAccount())
	list := func(extra string) {
		data := fmt.Sprintf(`{"active_device_id":"phone","player_state":{"context_uri":%q,"track":{"uri":"spotify:track:d","metadata":{"title":"D","artist_name":"One"}},"next_tracks":[%s%s]}}`, pl.ID, extra, listeningNext("e", "context", ""))
		a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: []byte(data)})
	}
	list("")
	if a.pl.PrivateQueue() {
		t.Fatal("the ordinary replacement was not confirmed")
	}
	list(listeningNext("b", "queue", "") + ",")
	a.saveSession()
	a.leaveHistory()
	if len(a.pl.Queue()) != 0 || otherSession().pl.Current() != nil {
		t.Fatal("the old B hid the addition to the new playlist")
	}
}

// Only the requested replacement may change ownership. An older machine
// extending its tail, or a replay sharing just the first track, used to do so.
func TestListeningDayConnectUnrelatedMachine(t *testing.T) {
	for _, step := range []string{"old report", "ordinary replay"} {
		t.Run(step, func(t *testing.T) {
			a := listeningConnect(t)
			pl := &spotify.Playlist{ID: "spotify:playlist:regular", Tracks: []spotify.Track{{ID: "a"}, {ID: "c"}}}
			songs := []spotify.Track{{ID: "a"}, {ID: "b"}}
			cmd, post, report := connectCommand, connectPost, connectReport
			defer func() { connectCommand, connectPost, connectReport = cmd, post, report }()
			connectPost = func(_ *app, f func()) { f() }
			connectReport = func(*spotify.Connect, any, int64, int64, float64) error { return nil }
			rejected := false
			connectCommand = func(_ *spotify.Connect, _, action string, body map[string]any) error {
				if action == "play" && (body["context"].(map[string]any)["uri"] == pl.ID) == (step == "old report") {
					rejected = true
					return fmt.Errorf("rejected")
				}
				return nil
			}
			if step == "old report" {
				a.playDay(songs, 0)
				a.connectEvent(spotify.ConnectEvent{Kind: "command", Data: []byte(`{"type":"replace_state","state_ref":{"state_index":0},"state_machine":{"state_machine_id":"day","states":[{"state_id":"s","track":0}],"tracks":[{"metadata":{"uri":"spotify:track:a","name":"Song"}}]}}`)})
				if !a.pl.PrivateQueue() {
					t.Fatal("the day was not accepted")
				}
				a.playPlaylistFrom(pl, pl.Tracks, 0)
				a.connectEvent(spotify.ConnectEvent{Kind: "report", Data: []byte(`{"state_machine":{"state_machine_id":"day","states":[{"state_id":"s","track":0,"transitions":{"advance":{"state_index":1}}},{"state_id":"t","track":1}],"tracks":[{"metadata":{"uri":"spotify:track:a","name":"Song"}},{"metadata":{"uri":"spotify:track:b","name":"Next"}}]}}`)})
				if q := a.pl.Queue(); len(q) != 2 || q[1].ID != "b" {
					t.Fatal("missing day report")
				}
			} else {
				listeningMachine(a, "initial", "c")
				a.playPlaylistFrom(pl, pl.Tracks, 0)
				a.playDay(songs, 0)
				listeningMachine(a, "replay", "c")
			}
			drainConnectJobs(a)
			if !rejected {
				t.Fatal("expected command rejection")
			}
			a.saveSession()
			a.leaveHistory()
			for _, app := range []*app{a, otherSession()} {
				q := app.pl.Queue()
				if step == "old report" && len(q) != 0 || step == "ordinary replay" && (len(q) != 2 || q[1].ID != "c") {
					t.Fatalf("unrelated machine changed ownership: %+v", q)
				}
			}
		})
	}
}

// The new UIDs prove a playlist restarted at C, even when C and D
// were also the tail of the previous queue containing a day addition.
func TestListeningDayConnectReplaySuffix(t *testing.T) {
	a := listeningConnect(t)
	pl := &spotify.Playlist{ID: "spotify:playlist:normal", Tracks: []spotify.Track{{ID: "a"}, {ID: "c"}, {ID: "d"}}}
	snapshot := func(track, uid, next string) {
		data := fmt.Sprintf(`{"active_device_id":"phone","player_state":{"context_uri":%q,"track":{"uri":"spotify:track:%s","uid":%q,"metadata":{"title":"Song","artist_name":"One"}},"next_tracks":[%s]}}`, pl.ID, track, uid, next)
		a.connectEvent(spotify.ConnectEvent{Kind: "cluster", Data: []byte(data)})
	}
	tail := listeningNext("c", "context", "old-c") + "," + listeningNext("d", "context", "old-d")
	snapshot("a", "old-a", tail)
	a.pl.QueueTrack(spotify.Track{ID: "b"}, false, a.historyAccount())
	a.playPlaylistFrom(pl, pl.Tracks, 1)
	snapshot("a", "old-a", listeningNext("b", "queue", "b")+","+tail)
	if !a.pl.PrivateQueue() {
		t.Fatal("missing addition")
	}
	snapshot("c", "new-c", listeningNext("d", "context", "new-d"))
	a.saveSession()
	a.leaveHistory()
	for _, app := range []*app{a, otherSession()} {
		if q := app.pl.Queue(); len(q) != 2 || q[0].ID != "c" || q[1].ID != "d" {
			t.Fatalf("lost the confirmed ordinary tail: %+v", q)
		}
	}
}

// Asking for the very next song must leave the ordinary play order
// alone even if the same ID also occurs earlier in the queue.
func TestListeningDayNextAlreadyNext(t *testing.T) {
	for _, tc := range []struct {
		ids string
		at  int
	}{{"ab", 0}, {"babc", 1}} {
		t.Run(tc.ids, func(t *testing.T) {
			a := listeningConnect(t)
			var tracks []spotify.Track
			for _, id := range tc.ids {
				tracks = append(tracks, spotify.Track{ID: string(id)})
			}
			a.pl.Control = nil
			a.pl.PlayQueue(tracks, tc.at)
			a.pl.QueueTrack(spotify.Track{ID: "b"}, true, a.historyAccount())
			a.saveSession()
			a.leaveHistory()
			for _, app := range []*app{a, otherSession()} {
				order, at := app.pl.PlayOrder()
				if at != tc.at || len(order) != len(tracks) || app.pl.PrivateQueue() {
					t.Fatalf("ordinary queue changed: %v at %v", order, at)
				}
				for i, k := range order {
					if k != i || app.pl.Queue()[k].ID != tracks[i].ID {
						t.Fatalf("order changed to %v", order)
					}
				}
			}
		})
	}
}

// Restarting used to lose the playing repeat even when only one day's queue matched.
func TestListeningDayRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	defer func(was func() (string, error)) { sessionPath = was }(sessionPath)
	sessionPath = func() (string, error) { return path, nil }
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	one, two := statsSong("a", "四季", "1", "x"), statsSong("b", "宝船", "2", "y")
	tracks := []spotify.Track{one, two, one}
	a := newTestApp()
	a.route = route{page: pageStats, day: day}
	a.playDay(tracks, 2)
	a.pl.AddToQueue(statsSong("c", "晴天", "3", "z"))
	a.saveSession()
	days := map[time.Time]*listeningDay{day: {songs: tracks}}
	restore := func(want int) {
		t.Helper()
		b := newTestApp()
		b.settings = defaultSettings()
		b.route = route{page: pageStats, day: day}
		b.statsOf = []stats{{days: days}}
		b.restoreSession()
		tt := ui.NewTester(b.view, 1200, 800)
		tt.Frame()
		if cur := b.pl.Current(); cur == nil || b.playingDayRow(tracks, cur.ID) != want {
			t.Fatalf("wrong restored play, want row %d", want)
		}
	}
	restore(2)
	other := day.AddDate(0, 0, -1)
	days[other] = days[day]
	restore(-1) // Two identical days cannot be distinguished.
	delete(days, other)
	a.playsCleared()
	restore(-1) // The same songs reappearing must not revive a cleared day.
	a.playQueue(tracks, 2)
	a.saveSession()
	restore(-1) // An anonymous queue from another page.
}

// Clicking the video of a later repeat used to leave the queue at its first occurrence.
func TestListeningDayVideoRepeat(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	song := statsSong("a", "四季", "1", "x")
	video := song
	video.Video = true
	a := listeningDayApp(day, song, statsSong("b", "宝船", "2", "y"), video)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click(t, tt, song.Name)
	click(t, tt, mvAction(l10n.T("播放"), "MV"))
	order, pos := a.pl.PlayOrder()
	if !a.nowPlaying || pos < 0 || order[pos] != 2 {
		t.Fatalf("MV opened at %d in %v, want the last play", pos, order)
	}
}

// Play All on a day used to start at row zero even when shuffle was on.
func TestListeningDayShuffle(t *testing.T) {
	was := randomPick
	randomPick = func(int) int { return 1 }
	defer func() { randomPick = was }()

	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	unplayable := spotify.Track{ID: "b", Name: "哑曲", Unplayable: true}
	a := listeningDayApp(day, statsSong("a", "四季", "1", "x"), unplayable, statsSong("c", "晴天", "2", "y"))
	a.pl.ToggleShuffle()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click(t, tt, "播放全部")
	if cur := a.pl.Current(); !a.pl.Shuffle() || cur == nil || cur.ID != "c" {
		t.Fatalf("shuffled day started at %v, want the second playable track", cur)
	}
}
