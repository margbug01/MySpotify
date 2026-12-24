package app

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/spotify"
)

func readActions(t *testing.T, a *app) []actionNote {
	t.Helper()
	f, err := os.Open(filepath.Join(filepath.Dir(a.playsFile), "actions.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var notes []actionNote
	d := json.NewDecoder(f)
	for {
		var n actionNote
		if err := d.Decode(&n); err == io.EOF {
			return notes
		} else if err != nil {
			t.Fatal(err)
		}
		if n.ID == "" || n.At.IsZero() || n.Account == "" {
			t.Fatalf("missing action identity: %+v", n)
		}
		notes = append(notes, n)
	}
}

// Clearing activity leaves listening intact and late replies cannot rewrite forgotten actions.
func TestClearActionHistory(t *testing.T) {
	a := newTestApp()
	a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
	if err := writePlay(a.playsFile, playNote{Track: spotify.Track{ID: "song"}}); err != nil {
		t.Fatal(err)
	}
	n := a.newAction("track_liked", "song", "Song")
	n.record(nil)
	late := a.newAction("track_unliked", "song", "Song")
	if err := a.actionHistory().clear(); err != nil {
		t.Fatal(err)
	}
	late.record(nil)
	if got := readActions(t, a); len(got) != 0 {
		t.Fatalf("late reply wrote %v", got)
	}
	if plays, err := readPlays(a.playsFile); err != nil || len(plays) != 1 {
		t.Fatalf("lost play %v, error %v", plays, err)
	}
	current := a.newAction("track_liked", "song", "Song")
	a.profile.UserID = "another"
	current.record(nil)
	a.newAction("track_liked", "song", "Song").record(nil)
	if got := readActions(t, a); len(got) != 2 || got[0].Account != "listener" || got[1].Account != "another" || got[0].ID == got[1].ID {
		t.Fatalf("account changed under a pending action: %v", got)
	}
}

// A paused song used to reappear on quit even after clearing listening history.
func TestClearPausedPlay(t *testing.T) {
	a := newTestApp()
	a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
	tr := statsSong("a", "A", "1", "x")
	at := time.Unix(1000, 0)
	a.listenAt(at, &tr, true)
	a.listenAt(at.Add(time.Minute), &tr, false)
	before := a.hear.note
	a.newAction("track_liked", tr.ID, tr.Name, tr).record(nil)
	if err := a.playHistory().clear(); err != nil {
		t.Fatal(err)
	}
	// A write already queued or flushed by OnBeforeQuit must be discarded.
	if err := writePlay(a.playsFile, before); err != nil {
		t.Fatal(err)
	}
	a.listenAt(at.Add(time.Hour), &tr, true)
	a.listenAt(at.Add(time.Hour+31*time.Second), nil, false)
	a.plays.local.Wait()
	plays, err := readPlays(a.playsFile)
	if err != nil || len(plays) != 1 || plays[0].Heard != 31*time.Second || plays[0].ID == before.ID || len(readActions(t, a)) != 1 {
		t.Fatalf("plays after clear: %v, error %v", plays, err)
	}
}

// Only entering or leaving repeat-one on a song records an action.
func TestLocalRepeatHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
		a.pl.RepeatCycled = a.repeatCycled
		a.pl.Cue([]spotify.Track{{ID: "track", Name: "Song"}})
		for range 3 {
			a.pl.CycleRepeat()
			synctest.Wait()
		}
		got := readActions(t, a)
		if len(got) != 2 || got[0].Event != "repeat_one_on" || got[1].Event != "repeat_one_off" || got[0].TargetID != "track" {
			t.Fatalf("repeat actions: %v", got)
		}
	})
}

// Connect can show a rejected repeat change briefly, or drop it when another device takes over.
func TestConnectRepeatHistory(t *testing.T) {
	a := testConnectApp(t)
	a.pl.RepeatCycled = a.repeatCycled
	a.playsFile = filepath.Join(t.TempDir(), "plays.jsonl")
	old := connectCommand
	defer func() { connectCommand = old }()
	var result error
	connectCommand = func(*spotify.Connect, string, string, map[string]any) error { return result }
	cluster(a, false, true, false)
	a.pl.CycleRepeat()
	if got := readActions(t, a); len(got) != 0 {
		t.Fatalf("recorded before confirmation: %v", got)
	}
	if err := (<-a.connect.jobs)(); err != nil {
		t.Fatal(err)
	}
	took(a)
	result = errors.New("rejected")
	a.pl.CycleRepeat()
	if err := (<-a.connect.jobs)(); err == nil {
		t.Fatal("expected rejection")
	}
	result = nil
	cluster(a, false, true, false)
	a.pl.ConnectOptions(spotify.ConnectOptions{RepeatContext: new(true), RepeatTrack: new(false)})
	a.pl.CycleRepeat()
	a.connect.mu.Lock()
	a.connect.setActiveLocked("phone")
	a.connect.mu.Unlock()
	if err := (<-a.connect.jobs)(); err != nil {
		t.Fatal(err)
	}
	if got := readActions(t, a); len(got) != 1 || got[0].Event != "repeat_one_on" || got[0].TargetID != "one" {
		t.Fatalf("unexpected Connect actions %v", got)
	}
}
