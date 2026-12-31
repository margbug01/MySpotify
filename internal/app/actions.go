package app

import (
	"crypto/rand"
	"log"
	"slices"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Workers receive a snapshot made at the time of the user's action. They
// need neither the current account nor a live view to record the result.
type actionNote struct {
	history.Action
	dir string
}

func (a *app) newAction(event, id, name string, songs ...spotify.Track) actionNote {
	account := a.historyAccount()
	if a.historyDir == "" || account == "" {
		return actionNote{}
	}
	n := actionNote{dir: a.historyDir, Action: history.Action{
		ID: rand.Text(), Account: account, At: time.Now().UTC(), Event: event,
		TargetID: id, Name: name,
	}}
	for _, t := range songs {
		n.Tracks = append(n.Tracks, history.ActionTrack{ID: t.ID, Name: t.Name, Artists: slices.Clone(t.Artists)})
	}
	// Snapshot the link now. By the time the service answers, a different
	// pass through the same song (or a different account) may be playing.
	p := &a.hear.note
	if len(songs) == 1 && !songs[0].Episode && p.ID != "" && p.Account == account && !p.Expired() && !a.isRemote() &&
		(songs[0].ID == p.Track.ID || libraryID(&songs[0]) == libraryID(&p.Track)) {
		n.PlayID = p.ID
	}
	return n
}

// record runs off the app thread, only after the requested change succeeds.
func (n actionNote) record(err error) {
	if err != nil || n.dir == "" || n.TargetID == "" {
		return
	}
	if err := history.AppendAction(n.dir, n.Action); err != nil {
		log.Printf("actions: %v", err)
	}
}

// Only a user transition into or out of repeat-one belongs in the history.
// Incoming device state, restored settings and the repeats themselves do not.
func (a *app) repeatAction(after player.RepeatMode) actionNote {
	tr := a.pl.Current()
	if tr == nil || tr.Episode || a.isRemote() {
		return actionNote{}
	}
	event := "repeat_one_off"
	if after == player.RepeatOne {
		event = "repeat_one_on"
	}
	return a.newAction(event, libraryID(tr), tr.Name, *tr)
}

func (a *app) repeatCycled(before, after player.RepeatMode) {
	// During a receiver outage this player owns repeat changes. Connect
	// can accept another press before it sends any fresh options.
	if state := a.connect; state != nil && !a.isRemote() {
		state.ConfirmedRepeat = new(after)
	}
	if (before == player.RepeatOne) == (after == player.RepeatOne) {
		return
	}
	n := a.repeatAction(after)
	if n.dir != "" {
		a.playHistory().local.Go(func() { n.record(nil) })
	}
}
