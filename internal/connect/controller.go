// Package connect coordinates Spotify's two dealer sessions with a player.
package connect

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Controller runs on the player loop. Jobs run serially off it and post
// their answers back. Current belongs to the host so late answers can be
// discarded after a change of account.
type Controller struct {
	Current             **State
	Player              *player.Player
	Post                func(func())
	Volume, LocalVolume *float64
	RestoreVolume       func()
	SetVolume           func(float64)
	Notify              func(string)
	Desktop             *Desktop
}

// Desktop tracks listening history and the originating view.
type Desktop struct {
	ClearChoice  func(bool)
	CancelChoice func() func()
	ResetSource  func(bool)
	SyncSource   func(spotify.Track, string)
	HasSource    func() bool
	ContextURI   func() string
	Cue          func(spotify.Track, bool, string, *spotify.ConnectCommand)
	Repeat       func(player.RepeatMode) func()
}

func (a Controller) clearChoice() {
	if a.Desktop != nil {
		a.Desktop.ClearChoice(true)
	}
}

func (a Controller) resetSource(keepList bool) {
	if a.Desktop != nil {
		a.Desktop.ResetSource(keepList)
	}
}

func (a Controller) syncConnectSource(t spotify.Track, uri string) {
	if a.Desktop != nil {
		a.Desktop.SyncSource(t, uri)
	}
}

func (a Controller) isRemote() bool {
	return (*a.Current).IsRemoteActive() || a.Player != nil && a.Player.IsRemote()
}

type State struct {
	User                         string
	Client                       *spotify.Connect
	Mu                           sync.RWMutex
	Cluster                      spotify.ConnectCluster
	activeGen                    uint64 // under mu, changes even on a round trip to another device
	pendingPlay                  *bool  // under mu, latest queued or in-flight remote play/pause
	Machine                      spotify.ConnectMachine
	Ref                          *spotify.ConnectRef
	Observer, Receiver, applying bool
	// lost tells that Spotify turned down the state this device reported and
	// gave no other: it plays on here, on its own, until Spotify gives one.
	Lost bool
	// missed tells that Spotify has this device playing, but its word of
	// what to play came while the link was down (pickUp).
	missed     bool
	registered bool // since it started: an app just opened never plays by itself
	Err        string
	Known      map[string]spotify.Track // what Decorate named, by URI
	Decorating bool
	timer      *time.Timer
	Jobs       chan func() error
	Done       chan struct{}
	stopOnce   sync.Once
	// The volume asked of a device, sent once the request before it is
	// done: a drag turns it a percent at a time, which one by one would
	// walk the device there long after the drag.
	volume    float64
	volQueued bool
	// volLocal is when the listener last turned the volume here: Spotify
	// sends what it was told back, a step behind.
	VolLocal time.Time
	// handed are the songs that play here already and Spotify was asked to
	// play too, oldest first: the states that come back are of what plays, or
	// played, here, and only say what Spotify calls it. asked is the last one
	// handed over as Spotify had no state of it (hereRef), which is done once.
	handed []handedSong
	asked  string
	// mine says the queue here was changed here since Spotify last listed the
	// same song next: a shorter list of Spotify's may be the one before.
	mine bool
	// options are shuffle and repeat as Spotify last said; shuffle and
	// repeat what the listener set since, which it may not say yet.
	options spotify.ConnectOptions
	Shuffle held[bool]
	Repeat  held[player.RepeatMode]
	// Keep a confirmed mode across rejected commands and UI rollbacks.
	// Only the serial worker mutates its value. The UI replaces the
	// pointer on local changes, device changes and fresh unheld state.
	ConfirmedRepeat *player.RepeatMode
}

// handedSong is a song Spotify was asked to play on from here, and when.
type handedSong struct {
	track spotify.Track
	at    time.Time
}

// handedFor is how long a state answering a handed song is waited for: past
// it, the same song coming is someone else picking it.
const handedFor = 15 * time.Second

// Hand notes that Spotify is asked to play track, which plays here.
func (s *State) Hand(track *spotify.Track) {
	if track == nil {
		return
	}
	s.handed = slices.DeleteFunc(s.handed, func(h handedSong) bool { return time.Since(h.at) >= handedFor })
	s.handed = append(s.handed, handedSong{*track, time.Now()})
}

// isHanded reports whether track was handed over and is yet to come back.
func (s *State) isHanded(track *spotify.Track) bool {
	return slices.ContainsFunc(s.handed, func(h handedSong) bool {
		return h.track.Same(track) && time.Since(h.at) < handedFor
	})
}

// handedBack takes a state of track as the answer to handing it over, if it
// was: those handed before it have been passed over.
func (s *State) handedBack(track *spotify.Track) bool {
	if !s.isHanded(track) {
		return false
	}
	i := slices.IndexFunc(s.handed, func(h handedSong) bool { return h.track.Same(track) })
	s.handed = s.handed[i+1:]
	return true
}

// SetActiveLocked retires controls for the previous device. Until the
// first cluster arrives, controls already target this computer.
func (s *State) SetActiveLocked(id string) {
	if id == s.Cluster.Active {
		return
	}
	if s.Cluster.Active != "" || id != s.Client.ID {
		s.retireControlsLocked()
	}
	s.Cluster.Active = id
}

func (s *State) retireControlsLocked() {
	s.activeGen++
	s.pendingPlay, s.volQueued = nil, false
	s.Shuffle.on, s.Repeat.on = false, false
	s.ConfirmedRepeat = nil
}

func (s *State) currentDevice(gen uint64) bool {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return s.activeGen == gen
}

func (s *State) IsRemoteActive() bool {
	if s == nil {
		return false
	}
	s.Mu.RLock()
	active := s.Cluster.Active
	s.Mu.RUnlock()
	var clientID string
	if s.Client != nil {
		clientID = s.Client.ID
	}
	return active != "" && active != clientID
}

// held is a setting changed here, shown as changed while what Spotify says
// is from before it took the change: until, having taken it, it says the
// same, or a while after it took it, or it would not take it. Pressed
// twice, a button can ask for what Spotify said before: that is not
// Spotify having taken it, nor is its answer to the first press, which
// comes after. Nor, as it may take the presses out of order, is its saying
// the same before it took the latest, if it said otherwise since.
type held[T comparable] struct {
	value T
	on    bool
	Ask   int       // counts the changes
	until time.Time // zero while Spotify is asked
	said  bool      // the latest Spotify said, since the change, is value
}

// heldFor is how long after Spotify took a change it is held at most.
const heldFor = 10 * time.Second

// set holds v, which Spotify is asked for, and returns which change it is.
func (h *held[T]) set(v T) int {
	h.Ask++
	h.value, h.on, h.until, h.said = v, true, time.Time{}, false
	return h.Ask
}

// Answered takes Spotify's answer to change ask, if it is the latest: it
// took it, or would not, which lets go of it.
func (h *held[T]) Answered(ask int, took bool) {
	switch {
	case ask != h.Ask:
	case took:
		h.until = time.Now().Add(heldFor)
	default:
		h.on = false
	}
}

// show returns what to show of the setting, got as Spotify said it last,
// if known: fresh if Spotify says it now. The value held shows until
// Spotify, having taken it, last said the same, or the hold is over.
func (h *held[T]) show(got T, known, fresh bool) (T, bool) {
	if h.on && fresh {
		h.said = got == h.value
	}
	if h.on && !h.until.IsZero() && (h.said || known && time.Now().After(h.until)) {
		h.on = false
	}
	if h.on {
		return h.value, true
	}
	return got, known
}

// Options shows shuffle and repeat as Spotify says, o: but those the
// listener just set as they set them. What Spotify said meanwhile, from
// before, undid the button pressed, as much as a few seconds. Empty, it
// shows again what Spotify said last.
func (a Controller) Options(o spotify.ConnectOptions) {
	state := *a.Current
	shuffleSaid := o.Shuffle != nil
	if shuffleSaid {
		state.options.Shuffle = o.Shuffle
	}
	_, repeatSaid := player.RepeatOf(o)
	if repeatSaid {
		state.options.RepeatContext, state.options.RepeatTrack = o.RepeatContext, o.RepeatTrack
	}
	o = state.options
	if v, ok := state.Shuffle.show(o.Shuffle != nil && *o.Shuffle, o.Shuffle != nil, shuffleSaid); ok {
		o.Shuffle = &v
	}
	mode, known := player.RepeatOf(o)
	if mode, ok := state.Repeat.show(mode, known, repeatSaid); ok {
		all, one := mode == player.RepeatAll, mode == player.RepeatOne
		o.RepeatContext, o.RepeatTrack = &all, &one
	}
	if repeatSaid && !state.Repeat.on {
		state.ConfirmedRepeat = new(mode)
	}
	a.Player.ConnectOptions(o)
}

// Command is (*spotify.Connect).Command; tests swap it.
var Command = (*spotify.Connect).Command

// ReportState is (*spotify.Connect).Report; tests swap it.
var ReportState = (*spotify.Connect).Report

// TransferRequest is (*spotify.Connect).Transfer; tests swap it.
var TransferRequest = (*spotify.Connect).Transfer

func (a Controller) Stop() {
	state := *a.Current
	if state == nil {
		return
	}
	state.stopOnce.Do(func() {

		if state.timer != nil {
			state.timer.Stop()
			state.timer = nil
		}
		if state.Done != nil {
			close(state.Done)
		}
		if state.Client != nil {
			go state.Client.Close()
		}
		if a.Player != nil {
			a.Player.Control = nil
		}
		if a.isRemote() {
			if a.Player != nil {
				a.Player.StopConnect()
			}
			a.resetSource(false)
			state.Mu.Lock()
			state.SetActiveLocked("")
			state.Mu.Unlock()
			a.RestoreVolume()
		}

		if *a.Current == state {
			*a.Current = nil
		}
	})
}

func (a Controller) Start(user, installation, name, kind string, adjustable bool) {
	if *a.Current != nil && (*a.Current).User == user {
		return
	}
	a.Stop()
	sum := sha256.Sum256([]byte("Vinyl/" + user + "/" + installation))
	state := &State{User: user, Jobs: make(chan func() error, 32), Done: make(chan struct{})}
	state.Client = spotify.NewConnect(hex.EncodeToString(sum[:20]), name, func(event spotify.ConnectEvent) {
		a.Post(func() {
			if *a.Current == state {
				a.Event(event)
			}
		})
	})
	state.Client.DeviceType = kind
	state.Client.FixedVolume.Store(!adjustable)
	state.Client.SetInitialVolume(int(min(max(*a.Volume, 0), 1) * 65535))
	*a.Current = state
	a.Player.Control = a.Control
	go func() {
		for {
			select {
			case <-state.Done:
				return
			case job := <-state.Jobs:
				select {
				case <-state.Done:
					return
				default:
				}
				if err := job(); err != nil {
					log.Printf("connect: %v", err)
					a.Post(func() {
						if *a.Current == state {
							state.Err = connectMessage(err)
							a.Notify(state.Err)
						}
					})
				}
			}
		}
	}()
	state.Client.Start()

	a.connectTick(state)
}

func (a Controller) Job(job func() error) bool {
	if *a.Current == nil {
		return false
	}
	select {
	case (*a.Current).Jobs <- job:
		return true
	default:
		a.Notify(l10n.T("Connect 操作正在排队，请稍后再试"))
		return false
	}
}

// VolumeRequest is (*spotify.Connect).Volume; tests swap it.
var VolumeRequest = (*spotify.Connect).Volume

// SystemVolume publishes a system mixer change without changing player gain.
func (a Controller) SystemVolume(v float64) {
	s := *a.Current
	s.VolLocal = time.Now()
	a.sendVolume(s, s.Client.ID, s.activeGen, v)
}

// sendVolume asks target for volume v, or has the request already waiting
// ask for it instead.
func (a Controller) sendVolume(state *State, target string, gen uint64, v float64) {
	state.Mu.Lock()
	defer state.Mu.Unlock()
	state.volume = v
	if state.volQueued {
		return
	}
	state.volQueued = a.Job(func() error {
		state.Mu.Lock()
		if state.activeGen != gen {
			state.Mu.Unlock()
			return nil
		}
		v := state.volume
		state.volQueued = false
		state.Mu.Unlock()
		return VolumeRequest(state.Client, target, v)
	})
}

// Here does to the player what fn does, as playing here, not through
// Connect.
func (a Controller) Here(fn func()) {
	control := a.Player.Control
	a.Player.Control = nil
	defer func() { a.Player.Control = control }()
	fn()
}

func (a Controller) connectTick(state *State) {
	state.timer = time.AfterFunc(5*time.Second, func() {
		a.Post(func() {
			if *a.Current != state {
				return
			}
			a.Report()
			a.connectTick(state)
		})
	})
}

// connectSpeed is how fast what plays here moves, for Connect: 0 paused.
func (a Controller) connectSpeed() float64 {
	if !a.Player.Playing() {
		return 0
	}
	return a.Player.Rate()
}

func (a Controller) Report() {
	state := *a.Current
	if state == nil || state.applying || !state.Receiver || state.Ref == nil || a.Player.IsRemote() || a.Player.Loading() {
		return
	}
	if state.Ref.Index < 0 || state.Ref.Index >= len(state.Machine.States) || !a.hereRef(state) {
		return
	}
	index := state.Ref.Index
	paused := !a.Player.Playing()
	state.Ref.Paused = paused
	sent := state.Machine.States[index].ID
	ref := map[string]any{"state_machine_id": state.Machine.ID, "state_id": sent, "paused": paused}
	pos, duration := a.Player.Position().Milliseconds(), a.Player.Duration().Milliseconds()
	if duration > 0 {
		// A player's clock can run a little past the end of the song.
		pos = min(pos, duration)
	}
	speed := a.connectSpeed()
	format, bitrate, quality := a.Player.MediaInfo()
	a.Job(func() error {
		// Nothing the listener did: what goes wrong goes to the log, not to a
		// toast that would come back every five seconds.
		state.Client.SetMediaInfo(spotify.SubStateMedia{Format: format, Bitrate: bitrate, AudioQuality: quality, MediaType: "AUDIO"})
		err := ReportState(state.Client, ref, pos, duration, speed)
		if err != nil {
			log.Printf("connect: %v (state %s, %d of %d ms)", err, sent, pos, duration)
		}
		var turned *spotify.ConnectError
		if errors.As(err, &turned) && turned.Status == http.StatusBadRequest {
			a.Post(func() { a.TurnedDown(state, sent) })
		}
		return nil
	})
}

// pickUp has Spotify and a phone agree on what plays here once both links
// are back: a suspension or another network takes them, and the state with
// them. What plays on here Spotify is told of, or its other devices show the
// phone as paused; what it handed over meanwhile is asked for again.
func (a Controller) pickUp() {
	state := *a.Current
	if a.Desktop != nil || !state.Observer || !state.Receiver || state.Ref != nil || a.isRemote() {
		return
	}
	missed := state.missed
	state.missed = false
	state.Mu.RLock()
	gen := state.activeGen
	state.Mu.RUnlock()
	switch cur := a.Player.Current(); {
	case cur != nil && a.Player.Playing():
		state.asked = cur.URI()
		state.Hand(cur)
		body := a.resumeBody(state, false)
		a.Job(func() error { return state.command(gen, state.Client.ID, "play", body) })
	case missed:
		a.Job(func() error {
			if !state.currentDevice(gen) {
				return nil
			}
			return a.Transfer(state, state.Client.ID)
		})
	}
}

// hereRef points state.Ref at the state of the song playing here, which
// Next, Prev and a song's end change without asking Spotify, and reports
// whether there is one. Where the machine has none, as it holds only the song
// and the one after, Spotify is handed the queue from the song on, once, and
// answers with a state of it. Told the old state instead, Spotify went on
// showing the old song elsewhere, and its next answer, as to a shuffle, put
// that song back on here.
func (a Controller) hereRef(state *State) bool {
	cur := a.Player.Current()
	if cur == nil {
		return true
	}
	is := func(index int) bool {
		track, err := state.Machine.Track(index)
		return err == nil && track.Same(cur)
	}
	if is(state.Ref.Index) {
		return true
	}
	if next := state.Machine.States[state.Ref.Index].Transitions.Advance; next != nil && is(next.Index) {
		state.Ref.Index = next.Index
		return true
	}
	for i := range state.Machine.States {
		if is(i) {
			state.Ref.Index = i
			return true
		}
	}
	if state.asked == cur.URI() || state.isHanded(cur) || !state.Observer {
		return false
	}
	state.Mu.RLock()
	gen := state.activeGen
	state.Mu.RUnlock()
	state.asked = cur.URI()
	state.Hand(cur)
	body := a.resumeBody(state, !a.Player.Playing())
	a.Job(func() error { return state.command(gen, state.Client.ID, "play", body) })
	return false
}

// resumeBody is the command that has Spotify play, on this computer, the
// queue here from the song playing and where it is.
func (a Controller) resumeBody(state *State, paused bool) map[string]any {
	queue := append([]spotify.Track(nil), a.Player.Queue()...)
	order, at := a.Player.PlayOrder()
	start := 0
	if at >= 0 && at < len(order) {
		start = order[at]
	}
	body := a.connectQueueBody(state, state.Client.ID, player.QueueRequest{Tracks: queue, Start: start, ContextURI: a.resumeContextURI()})
	options := body["options"].(map[string]any)
	options["seek_to"] = a.Player.Position().Milliseconds()
	options["initially_paused"] = paused
	return body
}

// TurnedDown takes Spotify's refusal of the state sent, which it would
// refuse each time after: unless a newer state has come since, this device
// stops reporting, and its controls act here, as Spotify turns those down too.
func (a Controller) TurnedDown(state *State, sent string) {
	if *a.Current != state || state.Ref == nil || state.Machine.States[state.Ref.Index].ID != sent {
		return
	}
	log.Printf("connect: state %s refused, playing on here", sent)
	state.Ref, state.Lost = nil, true
}

func (a Controller) Event(event spotify.ConnectEvent) {
	state := *a.Current
	if event.Err != nil {
		state.Err = event.Err.Error()
		log.Printf("connect: %s: %v", event.Kind, event.Err)
	}
	switch event.Kind {
	// Ready is logged too: without it, a log with no Connect in it could
	// not tell one that never started from one that never failed.
	case "observer_ready":
		log.Printf("connect: observer ready")
		state.Observer = true
		if state.Receiver {
			state.Err = ""
		}
		a.pickUp()
	case "receiver_ready":
		log.Printf("connect: ready, as %q", state.Client.Name)
		state.Receiver, state.registered = true, true
		state.Lost = false
		if state.Observer {
			state.Err = ""
		}
		a.pickUp()
	case "observer_offline":
		state.Observer = false
	case "receiver_offline":
		state.Receiver = false
		// Not Spotify taking the music away, as a replace_state with no ref
		// is: the dealer dropped, as a link or a proxy drops it now and then.
		// Stopped then, the song went silent where it was with nothing in
		// the log (at 3:54 of one, 2026-11-10). It plays on here, as one
		// whose state Spotify turned down does; the cluster, once back, says
		// if another device took it meanwhile.
		state.Ref = nil
	case "cluster":
		cluster, err := spotify.ParseConnectCluster(event.Data)
		if err != nil {
			return
		}
		state.Mu.Lock()
		if cluster.Timestamp > 0 && cluster.Timestamp < state.Cluster.Timestamp {
			state.Mu.Unlock()
			return
		}
		oldActive := state.Cluster.Active
		wasPlaying := state.Cluster.Player.Playing && !state.Cluster.Player.Paused
		playing := cluster.Player.Playing && !cluster.Player.Paused
		state.SetActiveLocked(cluster.Active)
		// The device saying the asked play or pause took effect settles it:
		// a change made there afterwards is news, not a duplicate.
		if state.pendingPlay != nil && *state.pendingPlay == playing {
			state.pendingPlay = nil
		}
		state.Cluster = cluster
		state.missed = state.registered && cluster.Active == state.Client.ID && state.Ref == nil && !state.Receiver || state.missed && cluster.Active == ""
		gen := state.activeGen
		state.Mu.Unlock()
		if cluster.Active != oldActive || wasPlaying != playing {
			log.Printf("connect: cluster generation=%d active=%t remote=%t playing=%t", gen, cluster.Active != "", state.IsRemoteActive(), playing)
		}
		if cluster.Active != "" && cluster.Active != oldActive {
			state.Err = ""
		}
		// Playing here, shuffle and repeat are those of the state Spotify
		// gave this device: the cluster's are what it reported, a step
		// behind, and set the buttons back after the state had moved on.
		if cluster.Active != state.Client.ID || state.Ref == nil {
			options := cluster.Player.Options
			if (cluster.Active == "" || cluster.Active == state.Client.ID) && state.Ref == nil && a.Player.Current() != nil && !a.Player.IsRemote() {
				// Until Spotify gives this queue a state, its shuffle is local.
				options.Shuffle, state.options.Shuffle = nil, nil
			}
			a.Options(options)
		}
		if cluster.Active != "" && cluster.Active != state.Client.ID {
			a.clearChoice()
			if oldActive == state.Client.ID || oldActive == "" {
				*a.LocalVolume = *a.Volume
			}
			if dev, ok := cluster.Devices[cluster.Active]; ok {
				remoteVol := float64(min(max(int(dev.Volume), 0), 65535)) / 65535
				if cluster.Active != oldActive || time.Since(state.VolLocal) > 2*time.Second {
					*a.Volume = remoteVol
					if cluster.Active != oldActive {
						state.VolLocal = time.Time{}
					}
				}
			}
			state.Ref, state.Lost = nil, false
			track := cluster.Track()
			if track.ID != "" {
				position := int64(cluster.Player.Position)
				if playing && cluster.Timestamp > cluster.Player.Timestamp && cluster.Player.Timestamp > 0 {
					position += int64(cluster.Timestamp - cluster.Player.Timestamp)
				}
				state.applying = true
				if a.Desktop == nil && !a.Player.IsRemote() && a.Player.Web != nil {
					a.Player.CloseWeb()
				}
				a.Player.MirrorConnect(track, time.Duration(max(0, position))*time.Millisecond, playing)
				state.applying = false
				a.syncConnectSource(track, cluster.Player.ContextURI)
				a.showConnectQueue(cluster.Queue(), true)
			} else {
				a.Player.StopConnect()
				a.resetSource(false)
			}
		} else if cluster.Active == state.Client.ID || cluster.Active == "" {
			wasRemote := a.isRemote() || (oldActive != "" && oldActive != state.Client.ID)
			if a.Player.IsRemote() {
				a.Player.StopConnect()
				a.resetSource(false)
			}
			if wasRemote {
				a.RestoreVolume()
			}
			if cluster.Active == state.Client.ID && state.Ref != nil {
				if track := a.Player.Current(); track != nil && track.URI() == cluster.Player.Track.URI {
					a.syncConnectSource(*track, cluster.Player.ContextURI)
				}
				a.connectQueue(state.Ref.Index)
			}
		}
	case "report":
		if state.Ref == nil {
			return
		}
		var response struct {
			Machine spotify.ConnectMachine `json:"state_machine"`
			Updated *spotify.ConnectRef    `json:"updated_state_ref"`
		}
		if json.Unmarshal(event.Data, &response) != nil || response.Machine.ID == "" {
			return
		}
		currentID := state.Machine.States[state.Ref.Index].ID
		for index, next := range response.Machine.States {
			if response.Updated != nil && response.Updated.Index == index || response.Updated == nil && next.ID == currentID {
				track, err := response.Machine.Track(index)
				if next := next.Transitions.Advance; err == nil && next != nil && a.Player.Current() != nil && track.URI() != a.Player.Current().URI() {
					// The answer to a report from before the song ended: the
					// song now is the one after. Dropped, this device went on
					// reporting states Spotify had replaced, each turned down.
					index = next.Index
					track, err = response.Machine.Track(index)
				}
				if err == nil && a.Player.Current() != nil && track.URI() == a.Player.Current().URI() {
					state.Machine = response.Machine
					state.Ref.Index = index
					a.connectQueue(index)
				}
				break
			}
		}
	case "command":
		var command spotify.ConnectCommand
		if json.Unmarshal(event.Data, &command) != nil {
			return
		}
		switch command.Type {
		case "replace_state":
			if command.Ref == nil {
				a.clearChoice()
				hadRef := state.Ref != nil
				state.Ref = nil
				if !a.isRemote() {
					// Revocation can arrive before the cluster names the new
					// device. A late revocation must leave its controls alone.
					if hadRef {
						state.Mu.Lock()
						state.retireControlsLocked()
						state.Mu.Unlock()
					}
					a.Player.StopConnect()
					a.resetSource(false)
				}
				a.Job(func() error { return state.Client.Report(nil, 0, 0, 0) })
				return
			}
			if len(command.Previous) > 0 && string(command.Previous) != "null" && state.Ref != nil {
				var previous struct {
					Machine string `json:"state_machine_id"`
					State   string `json:"state_id"`
					Paused  bool   `json:"paused"`
				}
				if json.Unmarshal(command.Previous, &previous) == nil && (previous.Machine != state.Machine.ID || previous.State != state.Machine.States[state.Ref.Index].ID || previous.Paused != state.Ref.Paused) {
					state.Err = l10n.T("Connect 状态冲突，正在重新同步")
					current := map[string]any{"state_machine_id": state.Machine.ID, "state_id": state.Machine.States[state.Ref.Index].ID, "paused": state.Ref.Paused}
					position, duration, speed := a.Player.Position().Milliseconds(), a.Player.Duration().Milliseconds(), a.connectSpeed()
					format, bitrate, quality := a.Player.MediaInfo()
					a.Job(func() error {
						state.Client.SetMediaInfo(spotify.SubStateMedia{Format: format, Bitrate: bitrate, AudioQuality: quality, MediaType: "AUDIO"})
						return state.Client.Reject(command.Machine, command.Ref, current, position, duration, speed)
					})
					return
				}
			}
			// The command can arrive before the cluster that names its source.
			if a.Player.IsRemote() || state.Machine.ID != command.Machine.ID {
				a.resetSource(true)
			}
			// A same-song selection can reuse the current output just like
			// a seek. Only a choice or a move to another queue entry is
			// evidence of a new play. A queue update keeps its position.
			tr, err := command.Machine.Track(command.Ref.Index)
			if cur := a.Player.Current(); err == nil && cur != nil && tr.URI() == cur.URI() && !a.Player.IsRemote() && !state.isHanded(&tr) {
				moved := state.Ref != nil && state.Machine.ID == command.Machine.ID && state.Ref.Index != command.Ref.Index
				if a.Desktop != nil {
					a.Desktop.Cue(tr, moved, state.Machine.ID, &command)
				}
			}
			state.Machine = command.Machine
			a.applyConnect(command.Ref, command.Seek)
		case "set_volume":
			if command.Volume != nil && !state.Client.FixedVolume.Load() && !a.isRemote() && time.Since(state.VolLocal) > 2*time.Second {
				state.applying = true
				v := float64(min(max(*command.Volume, 0), 65535)) / 65535
				*a.Volume = v
				a.SetVolume(v)
				if a.Desktop != nil {
					a.Player.SetVolume(v)
				}
				state.applying = false
			}
		case "log_out":
			a.clearChoice()
			state.Ref = nil
			a.Player.StopConnect()
			a.resetSource(false)
		case "ping":
			a.Report()
		}
	}
}

func (a Controller) applyConnect(ref *spotify.ConnectRef, seek *int64) {
	state := *a.Current
	track, err := state.Machine.Track(ref.Index)
	if err != nil {
		state.Err = err.Error()
		a.Notify(state.Err)
		state.Ref = nil
		a.Player.StopConnect()
		a.resetSource(false)
		return
	}
	state.Err = ""
	copyRef := *ref
	state.Ref, state.Lost = &copyRef, false
	if !a.isRemote() && a.Player.Current() != nil && state.handedBack(&track) {
		// What plays here already, as Spotify has it: it plays on where it
		// is, or the one the listener has gone on to does, which Spotify
		// hears next. Put on again, it undid a Next pressed meanwhile.
		state.applying = true
		a.Options(state.Machine.Attributes.Options)
		if a.Player.Shuffle() {
			state.mine = false // the order is Spotify's to say
		}
		a.connectQueue(ref.Index)
		state.applying = false
		a.Report()
		return
	}
	state.mine = false
	wasRemote := a.isRemote()
	state.Mu.Lock()
	cluster := state.Cluster
	if cluster.Active != state.Client.ID {
		state.Cluster.Player.ContextURI = ""
	}
	state.SetActiveLocked(state.Client.ID)
	state.Mu.Unlock()
	position := time.Duration(-1)
	if seek != nil {
		position = time.Duration(max(0, *seek)) * time.Millisecond
	}
	state.applying = true
	a.Options(state.Machine.Attributes.Options)
	a.Player.ApplyConnect(track, position, ref.Paused)
	if a.Desktop != nil && !a.Desktop.HasSource() && cluster.Active == state.Client.ID && cluster.Player.Track.URI == track.URI() {
		a.syncConnectSource(track, cluster.Player.ContextURI)
	}
	a.connectQueue(ref.Index)
	state.applying = false
	if wasRemote {
		log.Printf("connect: transferred here paused=%t", ref.Paused)
		a.RestoreVolume()
	}
	a.Report()
}

// Prefer the full cluster queue once it catches up with the receiver.
func (a Controller) connectQueue(index int) {
	state := *a.Current
	cur := a.Player.Current()
	if cur == nil {
		return
	}
	state.Mu.RLock()
	cluster := state.Cluster
	state.Mu.RUnlock()
	queue := cluster.Queue()
	// From what is actually playing here, never from a machine state that
	// lagged behind or ran ahead of local playback.
	if i := slices.IndexFunc(queue, func(t spotify.Track) bool { return t.Same(cur) }); i >= 0 {
		if a.Player.NextIs(queue[i:]) {
			state.mine = false
		}
		// One from before shuffle was pressed is not Spotify's latest word.
		shuffled := cluster.Player.Options.Shuffle
		a.showConnectQueue(queue[i:], !state.mine && (shuffled == nil || *shuffled == a.Player.Shuffle()))
		return
	}
	// Until the cluster comes to the song, the machine's two, which never
	// cut a fuller queue.
	a.Player.ConnectQueue(state.Machine.Queue(index), false)
}

// showConnectQueue shows queue, naming the tracks the cluster gives only
// the URIs of: from what Spotify said before, or once it says. latest says
// it is Spotify's latest word on it (ConnectQueue).
func (a Controller) showConnectQueue(queue []spotify.Track, latest bool) {
	state := *a.Current
	missing := false
	for i, t := range queue {
		if !t.Unnamed() {
			continue
		}
		if known, ok := state.Known[t.URI()]; ok {
			known.UID, known.Queued = t.UID, t.Queued
			queue[i] = known
		} else {
			missing = true
		}
	}
	a.Player.ConnectQueue(queue, latest)
	if !missing || state.Decorating {
		return
	}
	state.Decorating = true
	go func() {
		named, err := spotify.Decorate(queue)
		a.Post(func() {
			if *a.Current != state {
				return
			}
			state.Decorating = false
			if err != nil {
				log.Printf("connect: queue: %v", err)
				return
			}
			if state.Known == nil || len(state.Known) > 2000 {
				state.Known = map[string]spotify.Track{}
			}
			// Those Spotify does not name either are kept as they are, not
			// asked of again.
			for i, t := range queue {
				if t.Unnamed() {
					state.Known[t.URI()] = named[i]
				}
			}
			if state.Ref != nil || a.Player.IsRemote() {
				queue := a.Player.Queue()
				order, at := a.Player.PlayOrder()
				var rest []spotify.Track
				for _, i := range order[max(at, 0):] {
					rest = append(rest, queue[i])
				}
				a.showConnectQueue(rest, false)
			}
		})
	}()
}

// command rechecks the device when the worker gets to a control. An
// answer from a device we have left no longer calls for a retry or toast.
func (s *State) command(gen uint64, target, action string, extra map[string]any) error {
	if !s.currentDevice(gen) {
		log.Printf("connect: dropped stale %s generation=%d", action, gen)
		return nil
	}
	err := Command(s.Client, target, action, extra)
	if action == "pause" || action == "resume" {
		log.Printf("connect: %s generation=%d remote=%t accepted=%t", action, gen, target != s.Client.ID, err == nil)
	}
	if err != nil && !s.currentDevice(gen) {
		return nil
	}
	return err
}

// sendPlayback combines repeated system requests while one is pending.
// A button press, unlike an explicit play or pause, reverses the latest
// request even if Spotify has not yet sent the new state.
func (a Controller) sendPlayback(s *State, target string, gen uint64, value any) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	playing := a.Player.Playing()
	if s.pendingPlay != nil {
		playing = *s.pendingPlay
	}
	want, explicit := value.(bool)
	if !explicit {
		want = !playing
	}
	if want == playing {
		if s.pendingPlay != nil {
			log.Printf("connect: merged remote play=%t generation=%d", want, gen)
		}
		return
	}
	action := "pause"
	if want {
		action = "resume"
	}
	if a.Job(func() error {
		defer func() {
			s.Mu.Lock()
			// A newer request may have the same direction again.
			if s.pendingPlay == &want {
				s.pendingPlay = nil
			}
			s.Mu.Unlock()
		}()
		return s.command(gen, target, action, nil)
	}) {
		s.pendingPlay = &want
	}
}

func (a Controller) Control(action string, value any) bool {
	state := *a.Current
	if action == "skip_prev" || action == "skip_next" {
		if a.Desktop != nil {
			a.Desktop.ClearChoice(false)
		}
	}
	if state == nil || state.applying || state.Lost {
		return false
	}
	if !state.Observer || !state.Receiver {
		if a.isRemote() || state.Ref != nil {
			if action == "play" || action == "jump" {
				if a.Desktop != nil {
					a.Desktop.ClearChoice(false)
				}
			}
			a.Notify(l10n.T("Connect 正在重连，请稍后"))
			return true
		}
		return false
	}
	state.Mu.RLock()
	target, gen := state.Cluster.Active, state.activeGen
	state.Mu.RUnlock()
	if target == "" {
		target = state.Client.ID
	}
	var fallback *player.QueueRequest
	var choice func()
	extra := map[string]any{}
	if action == "toggle" && target == state.Client.ID && state.Ref == nil && a.Player.Current() != nil {
		extra = a.resumeBody(state, a.Player.Playing())
		a.Job(func() error { return state.command(gen, target, "play", extra) })
		return true
	}
	switch action {
	case "play":
		if a.Desktop != nil {
			choice = a.Desktop.CancelChoice()
		}
		extra = a.connectQueueBody(state, target, value.(player.QueueRequest))
		if target == state.Client.ID && !a.isRemote() {
			// Play locally on the full track list right away rather than
			// leaving p.queue to a two-state machine or a later cluster
			// message; the Connect job below still syncs server state_ref.
			req := value.(player.QueueRequest)
			if len(req.Tracks) > 0 {
				a.Here(func() { a.Player.StartQueue(req.Tracks, req.Start, req.Account) })
				state.Hand(a.Player.Current())
				state.mine = true
			}
		}
	case "toggle", "set_playing":
		if target != state.Client.ID {
			a.sendPlayback(state, target, gen, value)
			return true
		}
		if a.Player.Playing() {
			action = "pause"
		} else {
			action = "resume"
		}
	case "seek":
		if state.Ref != nil && state.Machine.States[state.Ref.Index].NoSeek {
			a.Notify(l10n.T("当前内容不支持拖动进度"))
			return true
		}
		if target == state.Client.ID && !a.isRemote() {
			// Playing here: it jumps at once and Spotify hears where it
			// is after, rather than being asked to say so, a trip through
			// its servers that took seconds behind a proxy.
			a.Here(func() { a.Player.Seek(value.(time.Duration)) })
			a.Report()
			return true
		}
		action = "seek_to"
		extra["value"] = max(0, value.(time.Duration).Milliseconds())
	case "advance":
		if value == nil && target == state.Client.ID && !a.isRemote() {
			// Natural end here: advance the full local queue locally (the
			// machine only holds two states and could stop us on next==nil).
			return false
		}
		if state.Ref == nil {
			return false
		}
		next := state.Machine.States[state.Ref.Index].Transitions.Advance
		if uri, overlapping := value.(string); overlapping {
			// Keep playing to the end if Connect can't advance to the prepared song.
			if next == nil {
				return true
			}
			track, err := state.Machine.Track(next.Index)
			if err != nil || track.URI() != uri {
				return true
			}
		}
		if next == nil {
			a.Player.StopConnect()
			a.resetSource(false)
			return true
		}
		zero := int64(0)
		a.applyConnect(next, &zero)
		return true
	case "shuffle", "repeat":
		// Shown at once, as Spotify is asked.
		var note func()
		var confirmed *player.RepeatMode
		answered := func(took bool) {}
		if action == "shuffle" {
			v := value.(bool)
			ask := state.Shuffle.set(v)
			answered = func(took bool) { state.Shuffle.Answered(ask, took) }
			action, extra["value"] = "set_shuffling_context", v
			if target == state.Client.ID && !a.isRemote() {
				// The queue here is what Next steps through: shuffled at
				// once, until Spotify lists the order it picked.
				a.Here(a.Player.ToggleShuffle)
			}
		} else {
			mode := value.(player.RepeatMode)
			if a.Desktop != nil {
				note = a.Desktop.Repeat(mode)
			}
			if state.ConfirmedRepeat == nil {
				state.ConfirmedRepeat = new(a.Player.Repeat())
			}
			confirmed = state.ConfirmedRepeat
			ask := state.Repeat.set(mode)
			answered = func(took bool) { state.Repeat.Answered(ask, took) }
			action = "set_options"
			extra["repeating_context"] = mode == player.RepeatAll
			extra["repeating_track"] = mode == player.RepeatOne
		}
		a.Options(spotify.ConnectOptions{})
		sent := a.Job(func() error {
			err := state.command(gen, target, action, extra)
			if confirmed != nil && err == nil && state.currentDevice(gen) {
				before, after := *confirmed, value.(player.RepeatMode)
				*confirmed = after
				if (before == player.RepeatOne) != (after == player.RepeatOne) {
					if note != nil {
						note()
					}
				}
			}
			a.Post(func() {
				if *a.Current == state && state.currentDevice(gen) {
					answered(err == nil)
					a.Options(spotify.ConnectOptions{})
				}
			})
			return err
		})
		if !sent {
			answered(false)
			a.Options(spotify.ConnectOptions{})
		}
		return true
	case "volume":
		volume := value.(float64)
		if target == state.Client.ID && !a.isRemote() {
			// Playing here: heard at once, not when Spotify sends it back.
			a.Here(func() { a.Player.SetVolume(volume) })
			state.VolLocal = time.Now()
			*a.Volume = volume
			a.SetVolume(volume)
		} else {
			state.VolLocal = time.Now()
		}
		a.sendVolume(state, target, gen, volume)
		return true
	case "jump":
		// A track of the queue Spotify gave is skipped to where it is, as
		// Spotify's apps do, rather than played as a queue of its own.
		queue, i := a.Player.Queue(), value.(int)
		if state.Ref == nil && !a.Player.IsRemote() || queue[i].UID == "" {
			return false
		}
		track := map[string]string{"uri": queue[i].URI(), "uid": queue[i].UID}
		if a.Desktop != nil {
			choice = a.Desktop.CancelChoice()
		}
		fallback = &player.QueueRequest{Tracks: append([]spotify.Track(nil), queue...), Start: i}
		action, extra = "skip_next", map[string]any{"track": track}
	case "queue":
		// Played through Connect, Spotify holds the queue and says what
		// plays next: a song only put in Vinyl's was dropped at its next
		// word. It is put in Spotify's, as phones queue one.
		if state.Ref == nil && !a.Player.IsRemote() {
			return false
		}
		action = "add_to_queue"
		req := value.(player.QueueRequest)
		track := req.Tracks[0]
		extra["track"] = map[string]any{"uri": track.URI(), "metadata": map[string]string{"is_queued": "true"}, "provider": "queue"}
		if target == state.Client.ID && !a.isRemote() {
			// Next steps through the queue here, which Spotify's list may
			// come late to, or be too short to replace.
			a.Player.QueueUp(track, req.Account)
			state.mine = true
		}
	case "upnext":
		// Played through Connect, what comes next is Spotify's: a radio's
		// songs, or none on leaving it, made the queue here only were put
		// back at its next word. Spotify is given the song playing, on from
		// where it is, with them after.
		if state.Ref == nil && !a.Player.IsRemote() || a.Player.Current() == nil {
			return false
		}
		queue := append([]spotify.Track{*a.Player.Current()}, value.([]spotify.Track)...)
		if target == state.Client.ID && !a.isRemote() {
			// Show the queue at once: connect-state next_tracks can lag the
			// play command by tens of seconds (only catching up on pause).
			// Spotify is given the exact same queue below, so its later
			// snapshot agrees; stale smaller ones fail ConnectQueue's guard.
			a.Player.ApplyUpNext(queue)
			state.mine = true
		}
		action, extra = "play", PlayBody(player.QueueRequest{Tracks: queue})
		options := extra["options"].(map[string]any)
		options["seek_to"] = a.Player.Position().Milliseconds()
		options["initially_paused"] = !a.Player.Playing()
		if !a.Player.IsRemote() {
			state.Hand(&queue[0])
		}
	case "reorder":
		// Played through Connect, the queue is Spotify's: moved here, it
		// would be put back at its next word. Spotify is given the queue as
		// it should be, and says so to everyone.
		if state.Ref == nil && !a.Player.IsRemote() {
			return false
		}
		state.Mu.RLock()
		cluster := state.Cluster
		state.Mu.RUnlock()
		order, at := a.Player.PlayOrder()
		move := value.(player.QueueMove)
		body := ReorderedQueue(cluster, a.Player.Queue(), order, at, move)
		if body == nil && target == state.Client.ID && !a.isRemote() {
			// Longer than Spotify lists, or ahead of it: moved here, and
			// Spotify given the queue as it is then.
			tracks := []spotify.Track{}
			for _, i := range player.MovedOrder(order, at, move.From, move.To)[max(at, 0):] {
				tracks = append(tracks, a.Player.Queue()[i])
			}
			body := PlayBody(player.QueueRequest{Tracks: tracks})
			options := body["options"].(map[string]any)
			options["seek_to"] = a.Player.Position().Milliseconds()
			options["initially_paused"] = !a.Player.Playing()
			state.Hand(a.Player.Current())
			state.mine = true
			a.Job(func() error { return state.command(gen, target, "play", body) })
			return false
		}
		if body == nil {
			a.Notify(l10n.T("这个播放队列无法调整顺序"))
			return true
		}
		action, extra = "set_queue", body
	case "skip_next", "skip_prev":
		if target == state.Client.ID && !a.isRemote() {
			// Next/prev on this computer: step our own full queue locally.
			// A bare REST skip_next/skip_prev to ourselves had no track and
			// Spotify answered 403; Report publishes the new state.
			return false
		}
	default:
		return false
	}
	sent := a.Job(func() error {
		err := state.command(gen, target, action, extra)
		if err != nil && fallback != nil {
			log.Printf("connect: jump: %v; playing the queue from there instead", err)
			err = state.command(gen, target, "play", PlayBody(*fallback))
		}
		if err != nil && choice != nil {
			a.Post(choice)
		}
		return err
	})
	if !sent && choice != nil {
		choice()
	}
	if sent && (action == "play" || action == "skip_next" || action == "skip_prev") {
		// A pause after starting another song is a new request.
		state.Mu.Lock()
		state.pendingPlay = nil
		state.Mu.Unlock()
	}
	return true
}

// connectMessage is err as the listener reads it: a request Spotify turned
// down says only so, what Spotify said of why going to the log.
func connectMessage(err error) string {
	var turned *spotify.ConnectError
	if errors.As(err, &turned) {
		return fmt.Sprintf(l10n.T("Spotify 没有接受这个操作（%d），原因已写进日志"), turned.Status)
	}
	return err.Error()
}

// ReorderedQueue is the body of the command that gives Spotify the queue
// with the move made (set_queue): what is to come, in the new order, and
// what played, as the cluster has them, each track as Spotify gave it. It
// is nil when the queue shown is not the cluster's, as the places of the
// move would not be its places.
func ReorderedQueue(cluster spotify.ConnectCluster, queue []spotify.Track, order []int, at int, move player.QueueMove) map[string]any {
	// The places in Next of the songs the queue shows (ConnectCluster.Queue):
	// not its hidden repeats, nor the delimiters between them, which stay
	// where they are.
	var shown []int
	for k, next := range cluster.Player.Next {
		if next.Metadata["hidden"] != "true" && next.URI != "" && !strings.HasPrefix(next.URI, "spotify:delimiter") {
			shown = append(shown, k)
		}
	}
	// What played before the song now stays: the places from it on.
	if at < 0 || at >= len(order) || len(order)-at != len(shown)+1 {
		return nil
	}
	order = order[at:]
	from := make([]int, len(move.From))
	for i, k := range move.From {
		from[i] = k - at
	}
	move.From, move.To = from, move.To-at
	at = 0
	for k := 1; k < len(order); k++ {
		if queue[order[k]].URI() != cluster.Player.Next[shown[k-1]].URI {
			return nil
		}
	}
	places := make([]int, len(order))
	for k := range places {
		places[k] = k
	}
	moved := player.MovedOrder(places, at, move.From, move.To)
	if moved == nil {
		return nil
	}
	next := slices.Clone(cluster.Player.Next)
	// As the web player does, a song of the context moved in among the
	// listener's queued songs at the head of what is to come is queued
	// itself: provider queue and is_queued, its uid and metadata kept. A
	// queued song moved down among the context's stays queued.
	var landed []int
	head := true
	for j, k := range moved[1:] {
		tr := cluster.Player.Next[shown[k-1]]
		switch {
		case slices.Contains(move.From, k):
			if tr.Provider == "context" && head {
				landed = append(landed, shown[j])
			}
		case tr.Provider == "queue" && head:
			for _, l := range landed {
				q := next[l]
				q.Provider, q.Metadata = "queue", maps.Clone(q.Metadata)
				if q.Metadata == nil {
					q.Metadata = map[string]string{}
				}
				q.Metadata["is_queued"] = "true"
				next[l] = q
			}
			landed = nil
		default:
			head = false
		}
		next[shown[j]] = tr
	}
	prev := cluster.Player.Prev
	if prev == nil {
		prev = []spotify.ConnectTrack{}
	}
	id := make([]byte, 16)
	rand.Read(id)
	return map[string]any{
		"next_tracks":    next,
		"prev_tracks":    prev,
		"queue_revision": cluster.Player.QueueRevision,
		"logging_params": map[string]any{"command_id": hex.EncodeToString(id)},
	}
}

func (a Controller) connectQueueBody(state *State, target string, request player.QueueRequest) map[string]any {
	body := PlayBody(request)
	if target == state.Client.ID && state.Ref == nil {
		body["options"].(map[string]any)["player_options_override"] = map[string]any{"shuffling_context": a.Player.Shuffle()}
	}
	return body
}

func (a Controller) resumeContextURI() string {
	if a.Desktop == nil {
		return ""
	}
	return a.Desktop.ContextURI()
}
func PlayBody(request player.QueueRequest) map[string]any {
	if request.ContextURI != "" {
		options := map[string]any{"license": "on-demand"}
		if request.Start >= 0 && request.Start < len(request.Tracks) {
			track := request.Tracks[request.Start]
			// The context lists the song asked for, not the one Spotify
			// plays in its place.
			if track.LinkedFrom != "" {
				track.ID = track.LinkedFrom
			}
			if track.ID != "" {
				skipTo := map[string]any{"track_uri": track.URI()}
				if track.UID != "" && strings.HasPrefix(request.ContextURI, "spotify:playlist:") {
					skipTo["track_uid"] = track.UID
				}
				options["skip_to"] = skipTo
			}
		}
		return map[string]any{
			"context":     map[string]any{"uri": request.ContextURI, "url": "context://" + request.ContextURI, "metadata": map[string]any{}},
			"play_origin": map[string]any{},
			"options":     options,
		}
	}
	tracks := make([]map[string]string, 0, len(request.Tracks))
	for _, track := range request.Tracks {
		tracks = append(tracks, map[string]string{"uri": track.URI()})
	}
	return map[string]any{"context": map[string]any{"uri": "", "url": "", "metadata": map[string]any{}, "pages": []any{map[string]any{"tracks": tracks}}}, "play_origin": map[string]any{}, "options": map[string]any{"license": "on-demand", "skip_to": map[string]any{"track_index": request.Start}}}
}

func Playable(id, clientID string, dev spotify.ConnectDevice) bool {
	if id == clientID {
		return false
	}
	if dev.Capabilities.Hidden || (dev.Capabilities.CanPlay != nil && !*dev.Capabilities.CanPlay) {
		return false
	}
	return true
}

func (a Controller) Transfer(state *State, targetID string) error {
	if err := TransferRequest(state.Client, targetID); err != nil {
		return err
	}
	a.Post(func() {
		if *a.Current == state {
			state.Err = ""
		}
	})
	return nil
}
