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

	logStamp
}

type actionTrack struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Artists []spotify.Artist `json:"artists,omitempty"`
}

// actionHistory runs on the app thread, including for a clear before the
// first action of this run. Scenes and tests without a data path keep none.
func (a *app) actionHistory() *historyLog {
	if a.actions == nil && a.playsFile != "" {
		a.actions = &historyLog{path: filepath.Join(filepath.Dir(a.playsFile), "actions.jsonl")}
	}
	return a.actions
}

func (a *app) newAction(event, id, name string, songs ...spotify.Track) actionNote {
	h := a.actionHistory()
	if h == nil || a.profile == nil || a.profile.UserID == "" {
		return actionNote{}
	}
	n := actionNote{
		ID: rand.Text(), Account: a.profile.UserID, At: time.Now(), Event: event,
		TargetID: id, Name: name, logStamp: h.stamp(),
	}
	for _, t := range songs {
		n.Tracks = append(n.Tracks, actionTrack{ID: t.ID, Name: t.Name, Artists: slices.Clone(t.Artists)})
	}
	return n
}

// record runs off the app thread, only after the requested change succeeds.
// A request sent before a clear must not put the cleared history back.
func (n actionNote) record(err error) {
	h := n.log
	if err != nil || h == nil || n.TargetID == "" {
		return
	}
	if err := n.appendTo(h.path, n); err != nil {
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
	if n.log != nil {
		n.log.local.Go(func() { n.record(nil) })
	}
}
