package app

import (
	"crypto/rand"
	"log"
	"path/filepath"
	"slices"
	"time"

	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Workers receive a snapshot made at the time of the user's action. They
// need neither the current account nor a live view to record the result.
type actionNote struct {
	ID       string        `json:"event_id"`
	Account  string        `json:"account_id"`
	At       time.Time     `json:"at"`
	Event    string        `json:"event"`
	TargetID string        `json:"target_id"`
	Name     string        `json:"name,omitempty"`
	OldName  string        `json:"old_name,omitempty"`
	Tracks   []actionTrack `json:"tracks,omitempty"`
	UndoOf   string        `json:"undo_of,omitempty"`

	path string
}

type actionTrack struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Artists []spotify.Artist `json:"artists,omitempty"`
}

func (a *app) actionsPath() string {
	if a.playsFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.playsFile), "actions.jsonl")
}

func (a *app) newAction(event, id, name string, songs ...spotify.Track) actionNote {
	path := a.actionsPath()
	if path == "" || a.profile == nil || a.profile.UserID == "" {
		return actionNote{}
	}
	n := actionNote{
		ID: rand.Text(), Account: a.profile.UserID, At: time.Now(), Event: event,
		TargetID: id, Name: name, path: path,
	}
	for _, t := range songs {
		n.Tracks = append(n.Tracks, actionTrack{ID: t.ID, Name: t.Name, Artists: slices.Clone(t.Artists)})
	}
	return n
}

// record runs off the app thread, only after the requested change succeeds.
func (n actionNote) record(err error) {
	if err != nil || n.path == "" || n.TargetID == "" {
		return
	}
	if err := appendNote(n.path, n, logStamp{}); err != nil {
		log.Printf("actions: %v", err)
	}
}

// Only a user transition into or out of repeat-one belongs in the history.
// Incoming device state, restored settings and the repeats themselves do not.
func (a *app) repeatAction(before, after player.RepeatMode) actionNote {
	tr := a.pl.Current()
	if tr == nil || tr.Episode || a.isRemote() || (before == player.RepeatOne) == (after == player.RepeatOne) {
		return actionNote{}
	}
	event := "repeat_one_off"
	if after == player.RepeatOne {
		event = "repeat_one_on"
	}
	return a.newAction(event, libraryID(tr), tr.Name, *tr)
}

func (a *app) repeatCycled(before, after player.RepeatMode) {
	n := a.repeatAction(before, after)
	if n.path != "" {
		a.playHistory().local.Go(func() { n.record(nil) })
	}
}
