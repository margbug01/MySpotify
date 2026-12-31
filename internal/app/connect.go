package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// startsReplacement reports whether cmd, a state of the song already
// playing, is the answer to choosing it again: a pause or seek of the old
// state can arrive while the choice is pending.
func (p *playRequest) startsReplacement(tr *spotify.Track, old string, cmd *spotify.ConnectCommand) bool {
	restart := cmd.Seek != nil && *cmd.Seek == 0
	return p.matches(tr) && old != cmd.Machine.ID && (!cmd.Ref.Paused || restart)
}

type connectState struct {
	user                         string
	client                       *spotify.Connect
	mu                           sync.RWMutex
	cluster                      spotify.ConnectCluster
	activeGen                    uint64 // under mu, changes even on a round trip to another device
	pendingPlay                  *bool  // under mu, latest queued or in-flight remote play/pause
	machine                      spotify.ConnectMachine
	ref                          *spotify.ConnectRef
	observer, receiver, applying bool
	// lost tells that Spotify turned down the state this device reported and
	// gave no other: it plays on here, on its own, until Spotify gives one.
	lost       bool
	err        string
	open       bool
	known      map[string]spotify.Track // what Decorate named, by URI
	decorating bool
	castUnsub  func()
	timer      *time.Timer
	jobs       chan func() error
	done       chan struct{}
	stopOnce   sync.Once
	// The volume asked of a device, sent once the request before it is
	// done: a drag turns it a percent at a time, which one by one would
	// walk the device there long after the drag.
	volume    float64
	volQueued bool
	// volLocal is when the listener last turned the volume here: Spotify
	// sends what it was told back, a step behind.
	volLocal time.Time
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
	shuffle held[bool]
	repeat  held[player.RepeatMode]
	// Keep a confirmed mode across rejected commands and UI rollbacks.
	// Only the serial worker mutates its value. The UI replaces the
	// pointer on local changes, device changes and fresh unheld state.
	confirmedRepeat *player.RepeatMode
}

// handedSong is a song Spotify was asked to play on from here, and when.
type handedSong struct {
	track spotify.Track
	at    time.Time
}

// handedFor is how long a state answering a handed song is waited for: past
// it, the same song coming is someone else picking it.
const handedFor = 15 * time.Second

// hand notes that Spotify is asked to play track, which plays here.
func (s *connectState) hand(track *spotify.Track) {
	if track == nil {
		return
	}
	s.handed = slices.DeleteFunc(s.handed, func(h handedSong) bool { return time.Since(h.at) >= handedFor })
	s.handed = append(s.handed, handedSong{*track, time.Now()})
}

// isHanded reports whether track was handed over and is yet to come back.
func (s *connectState) isHanded(track *spotify.Track) bool {
	return slices.ContainsFunc(s.handed, func(h handedSong) bool {
		return h.track.Same(track) && time.Since(h.at) < handedFor
	})
}

// handedBack takes a state of track as the answer to handing it over, if it
// was: those handed before it have been passed over.
func (s *connectState) handedBack(track *spotify.Track) bool {
	if !s.isHanded(track) {
		return false
	}
	i := slices.IndexFunc(s.handed, func(h handedSong) bool { return h.track.Same(track) })
	s.handed = s.handed[i+1:]
	return true
}

// setActiveLocked retires controls for the previous device. Until the
// first cluster arrives, controls already target this computer.
func (s *connectState) setActiveLocked(id string) {
	if id == s.cluster.Active {
		return
	}
	if s.cluster.Active != "" || id != s.client.ID {
		s.retireControlsLocked()
	}
	s.cluster.Active = id
}

func (s *connectState) retireControlsLocked() {
	s.activeGen++
	s.pendingPlay, s.volQueued = nil, false
	s.shuffle.on, s.repeat.on = false, false
	s.confirmedRepeat = nil
}

func (s *connectState) currentDevice(gen uint64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeGen == gen
}

func (s *connectState) isRemoteActive() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	active := s.cluster.Active
	s.mu.RUnlock()
	var clientID string
	if s.client != nil {
		clientID = s.client.ID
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
	ask   int       // counts the changes
	until time.Time // zero while Spotify is asked
	said  bool      // the latest Spotify said, since the change, is value
}

// heldFor is how long after Spotify took a change it is held at most.
const heldFor = 10 * time.Second

// set holds v, which Spotify is asked for, and returns which change it is.
func (h *held[T]) set(v T) int {
	h.ask++
	h.value, h.on, h.until, h.said = v, true, time.Time{}, false
	return h.ask
}

// answered takes Spotify's answer to change ask, if it is the latest: it
// took it, or would not, which lets go of it.
func (h *held[T]) answered(ask int, took bool) {
	switch {
	case ask != h.ask:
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

// connectOptions shows shuffle and repeat as Spotify says, o: but those the
// listener just set as they set them. What Spotify said meanwhile, from
// before, undid the button pressed, as much as a few seconds. Empty, it
// shows again what Spotify said last.
func (a *app) connectOptions(o spotify.ConnectOptions) {
	state := a.connect
	shuffleSaid := o.Shuffle != nil
	if shuffleSaid {
		state.options.Shuffle = o.Shuffle
	}
	_, repeatSaid := player.RepeatOf(o)
	if repeatSaid {
		state.options.RepeatContext, state.options.RepeatTrack = o.RepeatContext, o.RepeatTrack
	}
	o = state.options
	if v, ok := state.shuffle.show(o.Shuffle != nil && *o.Shuffle, o.Shuffle != nil, shuffleSaid); ok {
		o.Shuffle = &v
	}
	mode, known := player.RepeatOf(o)
	if mode, ok := state.repeat.show(mode, known, repeatSaid); ok {
		all, one := mode == player.RepeatAll, mode == player.RepeatOne
		o.RepeatContext, o.RepeatTrack = &all, &one
	}
	if repeatSaid && !state.repeat.on {
		state.confirmedRepeat = new(mode)
	}
	a.pl.ConnectOptions(o)
}

// connectCommand is (*spotify.Connect).Command; tests swap it.
var connectCommand = (*spotify.Connect).Command

// connectReport is (*spotify.Connect).Report; tests swap it.
var connectReport = (*spotify.Connect).Report

// connectTransfer is (*spotify.Connect).Transfer; tests swap it.
var connectTransfer = (*spotify.Connect).Transfer

// connectPost is (*app).post; tests swap it.
var connectPost = (*app).post

var (
	castWakeTimeout  = 7 * time.Second
	castPollInterval = 250 * time.Millisecond
	castStateMu      sync.Mutex
)

func (a *app) speakersRegistry() *spotify.SpeakerRegistry {
	castStateMu.Lock()
	defer castStateMu.Unlock()
	if a.castRegistry == nil {
		a.castRegistry = spotify.NewSpeakerRegistry()
	}
	return a.castRegistry
}

func (a *app) castWakeupClient() *spotify.CastWakeupClient {
	castStateMu.Lock()
	defer castStateMu.Unlock()
	if a.castWakeup == nil {
		a.castWakeup = spotify.NewCastWakeupClient()
	}
	return a.castWakeup
}

func (a *app) closeCastResources() {
	castStateMu.Lock()
	reg := a.castRegistry
	wu := a.castWakeup
	a.castWakeup = nil
	castStateMu.Unlock()
	if reg != nil {
		reg.Stop()
	}
	if wu != nil {
		wu.Close()
	}
}

func (a *app) connectToCastSpeaker(ctx context.Context, spk *spotify.CastSpeaker) (string, error) {
	var (
		spotifyDevID string
		err          error
	)
	if a.castConnect != nil {
		spotifyDevID, err = a.castConnect(ctx, spk)
	} else {
		spotifyDevID, err = a.castWakeupClient().ConnectSpeaker(ctx, spk)
	}
	if err == nil && spotifyDevID != "" && spk != nil {
		a.speakersRegistry().SetSpotifyDeviceID(spk.ID, spotifyDevID)
	}
	return spotifyDevID, err
}

func connectDoneContext(done <-chan struct{}) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	if done == nil {
		return ctx, cancel
	}
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

func (a *app) stopConnect() {
	state := a.connect
	if state == nil {
		return
	}
	state.stopOnce.Do(func() {
		if state.castUnsub != nil {
			state.castUnsub()
			state.castUnsub = nil
		}
		if state.timer != nil {
			state.timer.Stop()
			state.timer = nil
		}
		if state.done != nil {
			close(state.done)
		}
		if state.client != nil {
			go state.client.Close()
		}
		if a.pl != nil {
			a.pl.Control = nil
		}
		if a.isRemote() {
			if a.pl != nil {
				a.pl.StopConnect()
			}
			a.playSource = playSource{}
			state.mu.Lock()
			state.setActiveLocked("")
			state.mu.Unlock()
			a.restoreLocalVolume()
		}
		a.closeCastResources()
		if a.connect == state {
			a.connect = nil
		}
	})
}

func (a *app) startConnect() {
	if a.connect != nil && a.profile != nil && a.connect.user == a.profile.UserID {
		return
	}
	a.stopConnect()
	if a.profile == nil || shotHook != nil || a.quitting {
		return
	}
	hostname, _ := os.Hostname()
	sum := sha256.Sum256([]byte("Vinyl/" + a.profile.UserID + "/" + hostname))
	state := &connectState{user: a.profile.UserID, jobs: make(chan func() error, 32), done: make(chan struct{})}
	state.client = spotify.NewConnect(hex.EncodeToString(sum[:20]), appName+" · "+hostname, func(event spotify.ConnectEvent) {
		a.post(func() {
			if a.connect == state {
				a.connectEvent(event)
			}
		})
	})
	state.client.SetInitialVolume(int(min(max(a.volume, 0), 1) * 65535))
	a.connect = state
	a.pl.Control = a.connectControl
	go func() {
		for {
			select {
			case <-state.done:
				return
			case job := <-state.jobs:
				select {
				case <-state.done:
					return
				default:
				}
				if err := job(); err != nil {
					log.Printf("connect: %v", err)
					a.post(func() {
						if a.connect == state {
							state.err = connectMessage(err)
							a.toast = state.err
						}
					})
				}
			}
		}
	}()
	state.client.Start()
	state.castUnsub = a.speakersRegistry().Subscribe(func() {
		a.post(func() {})
	})
	a.connectTick(state)
}

func (a *app) connectJob(job func() error) bool {
	if a.connect == nil {
		return false
	}
	select {
	case a.connect.jobs <- job:
		return true
	default:
		a.toast = l10n.T("Connect 操作正在排队，请稍后再试")
		return false
	}
}

// connectVolume is (*spotify.Connect).Volume; tests swap it.
var connectVolume = (*spotify.Connect).Volume

// sendVolume asks target for volume v, or has the request already waiting
// ask for it instead.
func (a *app) sendVolume(state *connectState, target string, gen uint64, v float64) {
	state.mu.Lock()
	defer state.mu.Unlock()
	state.volume = v
	if state.volQueued {
		return
	}
	state.volQueued = a.connectJob(func() error {
		state.mu.Lock()
		if state.activeGen != gen {
			state.mu.Unlock()
			return nil
		}
		v := state.volume
		state.volQueued = false
		state.mu.Unlock()
		return connectVolume(state.client, target, v)
	})
}

// here does to the player what fn does, as playing here, not through
// Connect.
func (a *app) here(fn func()) {
	control := a.pl.Control
	a.pl.Control = nil
	defer func() { a.pl.Control = control }()
	fn()
}

func (a *app) connectTick(state *connectState) {
	state.timer = time.AfterFunc(5*time.Second, func() {
		a.post(func() {
			if a.connect != state || a.quitting {
				return
			}
			a.reportConnect()
			a.connectTick(state)
		})
	})
}

// connectSpeed is how fast what plays here moves, for Connect: 0 paused.
func (a *app) connectSpeed() float64 {
	if !a.pl.Playing() {
		return 0
	}
	return a.pl.Rate()
}

func (a *app) reportConnect() {
	state := a.connect
	if state == nil || state.applying || !state.receiver || state.ref == nil || a.pl.IsRemote() || a.pl.Loading() {
		return
	}
	if state.ref.Index < 0 || state.ref.Index >= len(state.machine.States) || !a.hereRef(state) {
		return
	}
	index := state.ref.Index
	paused := !a.pl.Playing()
	state.ref.Paused = paused
	sent := state.machine.States[index].ID
	ref := map[string]any{"state_machine_id": state.machine.ID, "state_id": sent, "paused": paused}
	pos, duration := a.pl.Position().Milliseconds(), a.pl.Duration().Milliseconds()
	if duration > 0 {
		// A player's clock can run a little past the end of the song.
		pos = min(pos, duration)
	}
	speed := a.connectSpeed()
	format, bitrate, quality := a.pl.MediaInfo()
	a.connectJob(func() error {
		// Nothing the listener did: what goes wrong goes to the log, not to a
		// toast that would come back every five seconds.
		state.client.SetMediaInfo(spotify.SubStateMedia{Format: format, Bitrate: bitrate, AudioQuality: quality, MediaType: "AUDIO"})
		err := connectReport(state.client, ref, pos, duration, speed)
		if err != nil {
			log.Printf("connect: %v (state %s, %d of %d ms)", err, sent, pos, duration)
		}
		var turned *spotify.ConnectError
		if errors.As(err, &turned) && turned.Status == http.StatusBadRequest {
			a.post(func() { a.connectTurnedDown(state, sent) })
		}
		return nil
	})
}

// hereRef points state.ref at the state of the song playing here, which
// Next, Prev and a song's end change without asking Spotify, and reports
// whether there is one. Where the machine has none, as it holds only the song
// and the one after, Spotify is handed the queue from the song on, once, and
// answers with a state of it. Told the old state instead, Spotify went on
// showing the old song elsewhere, and its next answer, as to a shuffle, put
// that song back on here.
func (a *app) hereRef(state *connectState) bool {
	cur := a.pl.Current()
	if cur == nil {
		return true
	}
	is := func(index int) bool {
		track, err := state.machine.Track(index)
		return err == nil && track.Same(cur)
	}
	if is(state.ref.Index) {
		return true
	}
	if next := state.machine.States[state.ref.Index].Transitions.Advance; next != nil && is(next.Index) {
		state.ref.Index = next.Index
		return true
	}
	for i := range state.machine.States {
		if is(i) {
			state.ref.Index = i
			return true
		}
	}
	if state.asked == cur.URI() || state.isHanded(cur) || !state.observer {
		return false
	}
	state.mu.RLock()
	gen := state.activeGen
	state.mu.RUnlock()
	state.asked = cur.URI()
	state.hand(cur)
	body := a.resumeBody(state, !a.pl.Playing())
	a.connectJob(func() error { return state.command(gen, state.client.ID, "play", body) })
	return false
}

// resumeBody is the command that has Spotify play, on this computer, the
// queue here from the song playing and where it is.
func (a *app) resumeBody(state *connectState, paused bool) map[string]any {
	queue := append([]spotify.Track(nil), a.pl.Queue()...)
	order, at := a.pl.PlayOrder()
	start := 0
	if at >= 0 && at < len(order) {
		start = order[at]
	}
	body := a.connectQueueBody(state, state.client.ID, player.QueueRequest{Tracks: queue, Start: start, ContextURI: a.resumeContextURI()})
	options := body["options"].(map[string]any)
	options["seek_to"] = a.pl.Position().Milliseconds()
	options["initially_paused"] = paused
	return body
}

// connectTurnedDown takes Spotify's refusal of the state sent, which it would
// refuse each time after: unless a newer state has come since, this device
// stops reporting, and its controls act here, as Spotify turns those down too.
func (a *app) connectTurnedDown(state *connectState, sent string) {
	if a.connect != state || state.ref == nil || state.machine.States[state.ref.Index].ID != sent {
		return
	}
	log.Printf("connect: state %s refused, playing on here", sent)
	state.ref, state.lost = nil, true
}

func (a *app) connectEvent(event spotify.ConnectEvent) {
	state := a.connect
	if event.Err != nil {
		state.err = event.Err.Error()
		log.Printf("connect: %s: %v", event.Kind, event.Err)
	}
	switch event.Kind {
	// Ready is logged too: without it, a log with no Connect in it could
	// not tell one that never started from one that never failed.
	case "observer_ready":
		log.Printf("connect: observer ready")
		state.observer = true
		state.err = ""
	case "receiver_ready":
		log.Printf("connect: ready, as %q", state.client.Name)
		state.receiver = true
		state.lost = false
		state.err = ""
	case "observer_offline":
		state.observer = false
	case "receiver_offline":
		state.receiver = false
		// Not Spotify taking the music away, as a replace_state with no ref
		// is: the dealer dropped, as a link or a proxy drops it now and then.
		// Stopped then, the song went silent where it was with nothing in
		// the log (at 3:54 of one, 2026-11-10). It plays on here, as one
		// whose state Spotify turned down does; the cluster, once back, says
		// if another device took it meanwhile.
		state.ref = nil
	case "cluster":
		cluster, err := spotify.ParseConnectCluster(event.Data)
		if err != nil {
			return
		}
		state.mu.Lock()
		if cluster.Timestamp > 0 && cluster.Timestamp < state.cluster.Timestamp {
			state.mu.Unlock()
			return
		}
		oldActive := state.cluster.Active
		wasPlaying := state.cluster.Player.Playing && !state.cluster.Player.Paused
		playing := cluster.Player.Playing && !cluster.Player.Paused
		state.setActiveLocked(cluster.Active)
		// The device saying the asked play or pause took effect settles it:
		// a change made there afterwards is news, not a duplicate.
		if state.pendingPlay != nil && *state.pendingPlay == playing {
			state.pendingPlay = nil
		}
		state.cluster = cluster
		gen := state.activeGen
		state.mu.Unlock()
		if cluster.Active != oldActive || wasPlaying != playing {
			log.Printf("connect: cluster generation=%d active=%t remote=%t playing=%t", gen, cluster.Active != "", state.isRemoteActive(), playing)
		}
		if cluster.Active != "" && cluster.Active != oldActive {
			state.err = ""
		}
		// Playing here, shuffle and repeat are those of the state Spotify
		// gave this device: the cluster's are what it reported, a step
		// behind, and set the buttons back after the state had moved on.
		if cluster.Active != state.client.ID || state.ref == nil {
			options := cluster.Player.Options
			if (cluster.Active == "" || cluster.Active == state.client.ID) && state.ref == nil && a.pl.Current() != nil && !a.pl.IsRemote() {
				// Until Spotify gives this queue a state, its shuffle is local.
				options.Shuffle, state.options.Shuffle = nil, nil
			}
			a.connectOptions(options)
		}
		if cluster.Active != "" && cluster.Active != state.client.ID {
			a.pendingPlay = nil
			a.hear.list = nil
			if oldActive == state.client.ID || oldActive == "" {
				a.localVolume = a.volume
			}
			if dev, ok := cluster.Devices[cluster.Active]; ok {
				remoteVol := float64(min(max(int(dev.Volume), 0), 65535)) / 65535
				if cluster.Active != oldActive || time.Since(state.volLocal) > 2*time.Second {
					a.volume = remoteVol
					if cluster.Active != oldActive {
						state.volLocal = time.Time{}
					}
				}
			}
			state.ref, state.lost = nil, false
			track := cluster.Track()
			if track.ID != "" {
				position := int64(cluster.Player.Position)
				if playing && cluster.Timestamp > cluster.Player.Timestamp && cluster.Player.Timestamp > 0 {
					position += int64(cluster.Timestamp - cluster.Player.Timestamp)
				}
				state.applying = true
				a.pl.MirrorConnect(track, time.Duration(max(0, position))*time.Millisecond, playing)
				state.applying = false
				a.syncConnectSource(track, cluster.Player.ContextURI)
				a.showConnectQueue(cluster.Queue(), true)
			} else {
				a.pl.StopConnect()
				a.playSource = playSource{}
			}
		} else if cluster.Active == state.client.ID || cluster.Active == "" {
			wasRemote := a.isRemote() || (oldActive != "" && oldActive != state.client.ID)
			if a.pl.IsRemote() {
				a.pl.StopConnect()
				a.playSource = playSource{}
			}
			if wasRemote {
				a.restoreLocalVolume()
			}
			if cluster.Active == state.client.ID && state.ref != nil {
				if track := a.pl.Current(); track != nil && track.URI() == cluster.Player.Track.URI {
					a.syncConnectSource(*track, cluster.Player.ContextURI)
				}
				a.connectQueue(state.ref.Index)
			}
		}
	case "report":
		if state.ref == nil {
			return
		}
		var response struct {
			Machine spotify.ConnectMachine `json:"state_machine"`
			Updated *spotify.ConnectRef    `json:"updated_state_ref"`
		}
		if json.Unmarshal(event.Data, &response) != nil || response.Machine.ID == "" {
			return
		}
		currentID := state.machine.States[state.ref.Index].ID
		for index, next := range response.Machine.States {
			if response.Updated != nil && response.Updated.Index == index || response.Updated == nil && next.ID == currentID {
				track, err := response.Machine.Track(index)
				if next := next.Transitions.Advance; err == nil && next != nil && a.pl.Current() != nil && track.URI() != a.pl.Current().URI() {
					// The answer to a report from before the song ended: the
					// song now is the one after. Dropped, this device went on
					// reporting states Spotify had replaced, each turned down.
					index = next.Index
					track, err = response.Machine.Track(index)
				}
				if err == nil && a.pl.Current() != nil && track.URI() == a.pl.Current().URI() {
					state.machine = response.Machine
					state.ref.Index = index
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
				a.pendingPlay = nil
				a.hear.list = nil
				hadRef := state.ref != nil
				state.ref = nil
				if !a.isRemote() {
					// Revocation can arrive before the cluster names the new
					// device. A late revocation must leave its controls alone.
					if hadRef {
						state.mu.Lock()
						state.retireControlsLocked()
						state.mu.Unlock()
					}
					a.pl.StopConnect()
					a.playSource = playSource{}
				}
				a.connectJob(func() error { return state.client.Report(nil, 0, 0, 0) })
				return
			}
			if len(command.Previous) > 0 && string(command.Previous) != "null" && state.ref != nil {
				var previous struct {
					Machine string `json:"state_machine_id"`
					State   string `json:"state_id"`
					Paused  bool   `json:"paused"`
				}
				if json.Unmarshal(command.Previous, &previous) == nil && (previous.Machine != state.machine.ID || previous.State != state.machine.States[state.ref.Index].ID || previous.Paused != state.ref.Paused) {
					state.err = l10n.T("Connect 状态冲突，正在重新同步")
					current := map[string]any{"state_machine_id": state.machine.ID, "state_id": state.machine.States[state.ref.Index].ID, "paused": state.ref.Paused}
					position, duration, speed := a.pl.Position().Milliseconds(), a.pl.Duration().Milliseconds(), a.connectSpeed()
					format, bitrate, quality := a.pl.MediaInfo()
					a.connectJob(func() error {
						state.client.SetMediaInfo(spotify.SubStateMedia{Format: format, Bitrate: bitrate, AudioQuality: quality, MediaType: "AUDIO"})
						return state.client.Reject(command.Machine, command.Ref, current, position, duration, speed)
					})
					return
				}
			}
			// The command can arrive before the cluster that names its source.
			if a.playSource.tracks == nil && (a.pl.IsRemote() || state.machine.ID != command.Machine.ID) {
				a.playSource = playSource{}
			}
			// A same-song selection can reuse the current output just like
			// a seek. Only a choice or a move to another queue entry is
			// evidence of a new play. A queue update keeps its position.
			tr, err := command.Machine.Track(command.Ref.Index)
			if cur := a.pl.Current(); err == nil && cur != nil && tr.URI() == cur.URI() && !a.pl.IsRemote() && !state.isHanded(&tr) {
				moved := state.ref != nil && state.machine.ID == command.Machine.ID && state.ref.Index != command.Ref.Index
				if moved || a.pendingPlay.startsReplacement(&tr, state.machine.ID, &command) {
					a.trackCued(tr, false)
				}
			}
			state.machine = command.Machine
			a.applyConnect(command.Ref, command.Seek)
		case "set_volume":
			if command.Volume != nil && !a.isRemote() && time.Since(state.volLocal) > 2*time.Second {
				state.applying = true
				v := float64(min(max(*command.Volume, 0), 65535)) / 65535
				a.volume = v
				a.syncLocalVolume(v)
				a.pl.SetVolume(v)
				state.applying = false
			}
		case "log_out":
			a.pendingPlay = nil
			a.hear.list = nil
			state.ref = nil
			a.pl.StopConnect()
			a.playSource = playSource{}
		case "ping":
			a.reportConnect()
		}
	}
}

func (a *app) applyConnect(ref *spotify.ConnectRef, seek *int64) {
	state := a.connect
	track, err := state.machine.Track(ref.Index)
	if err != nil {
		state.err = err.Error()
		a.toast = state.err
		state.ref = nil
		a.pl.StopConnect()
		a.playSource = playSource{}
		return
	}
	state.err = ""
	copyRef := *ref
	state.ref, state.lost = &copyRef, false
	if !a.isRemote() && a.pl.Current() != nil && state.handedBack(&track) {
		// What plays here already, as Spotify has it: it plays on where it
		// is, or the one the listener has gone on to does, which Spotify
		// hears next. Put on again, it undid a Next pressed meanwhile.
		state.applying = true
		a.connectOptions(state.machine.Attributes.Options)
		if a.pl.Shuffle() {
			state.mine = false // the order is Spotify's to say
		}
		a.connectQueue(ref.Index)
		state.applying = false
		a.reportConnect()
		return
	}
	state.mine = false
	wasRemote := a.isRemote()
	state.mu.Lock()
	cluster := state.cluster
	if cluster.Active != state.client.ID {
		state.cluster.Player.ContextURI = ""
	}
	state.setActiveLocked(state.client.ID)
	state.mu.Unlock()
	position := time.Duration(-1)
	if seek != nil {
		position = time.Duration(max(0, *seek)) * time.Millisecond
	}
	state.applying = true
	a.connectOptions(state.machine.Attributes.Options)
	a.pl.ApplyConnect(track, position, ref.Paused)
	if a.playSource.id == "" && cluster.Active == state.client.ID && cluster.Player.Track.URI == track.URI() {
		a.syncConnectSource(track, cluster.Player.ContextURI)
	}
	a.connectQueue(ref.Index)
	state.applying = false
	if wasRemote {
		log.Printf("connect: transferred to this computer paused=%t", ref.Paused)
		a.restoreLocalVolume()
	}
	a.reportConnect()
}

// syncConnectSource keeps playSource aligned with Connect state: a non-empty
// context URI takes over when it differs or the track no longer belongs to the
// local source, while an empty context URI preserves a local source whose track
// list contains track and clears anything else.
func (a *app) syncConnectSource(track spotify.Track, contextURI string) {
	inTracks := func() bool {
		return a.playSource.tracks != nil &&
			(a.playSource.tracks[track.ID] || (track.LinkedFrom != "" && a.playSource.tracks[track.LinkedFrom]))
	}
	if ctx := spotify.NormalizeSourceID(contextURI); ctx != "" {
		if a.playSource.id != ctx || (a.playSource.tracks != nil && !inTracks()) {
			a.playSource = playSource{id: ctx}
		}
		return
	}
	if a.playSource.tracks != nil {
		if !inTracks() {
			a.playSource = playSource{}
		}
		return
	}
	if a.playSource.id != "" {
		a.playSource = playSource{}
	}
}

// connectQueue shows what follows the machine's state index as Spotify's
// apps do, from the cluster: the machine holds only the track and the one
// after. Until the cluster has come to the track, the machine's two.
func (a *app) connectQueue(index int) {
	state := a.connect
	cur := a.pl.Current()
	if cur == nil {
		return
	}
	state.mu.RLock()
	cluster := state.cluster
	state.mu.RUnlock()
	queue := cluster.Queue()
	// From what is actually playing here, never from a machine state that
	// lagged behind or ran ahead of local playback.
	if i := slices.IndexFunc(queue, func(t spotify.Track) bool { return t.Same(cur) }); i >= 0 {
		if a.pl.NextIs(queue[i:]) {
			state.mine = false
		}
		// One from before shuffle was pressed is not Spotify's latest word.
		shuffled := cluster.Player.Options.Shuffle
		a.showConnectQueue(queue[i:], !state.mine && (shuffled == nil || *shuffled == a.pl.Shuffle()))
		return
	}
	// Until the cluster comes to the song, the machine's two, which never
	// cut a fuller queue.
	a.pl.ConnectQueue(state.machine.Queue(index), false)
}

// showConnectQueue shows queue, naming the tracks the cluster gives only
// the URIs of: from what Spotify said before, or once it says. latest says
// it is Spotify's latest word on it (ConnectQueue).
func (a *app) showConnectQueue(queue []spotify.Track, latest bool) {
	state := a.connect
	missing := false
	for i, t := range queue {
		if !t.Unnamed() {
			continue
		}
		if known, ok := state.known[t.URI()]; ok {
			known.UID, known.Queued = t.UID, t.Queued
			queue[i] = known
		} else {
			missing = true
		}
	}
	a.pl.ConnectQueue(queue, latest)
	if !missing || state.decorating {
		return
	}
	state.decorating = true
	go func() {
		named, err := spotify.Decorate(queue)
		a.post(func() {
			if a.connect != state {
				return
			}
			state.decorating = false
			if err != nil {
				log.Printf("connect: queue: %v", err)
				return
			}
			if state.known == nil || len(state.known) > 2000 {
				state.known = map[string]spotify.Track{}
			}
			// Those Spotify does not name either are kept as they are, not
			// asked of again.
			for i, t := range queue {
				if t.Unnamed() {
					state.known[t.URI()] = named[i]
				}
			}
			if state.ref != nil || a.pl.IsRemote() {
				queue := a.pl.Queue()
				order, at := a.pl.PlayOrder()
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
func (s *connectState) command(gen uint64, target, action string, extra map[string]any) error {
	if !s.currentDevice(gen) {
		log.Printf("connect: dropped stale %s generation=%d", action, gen)
		return nil
	}
	err := connectCommand(s.client, target, action, extra)
	if action == "pause" || action == "resume" {
		log.Printf("connect: %s generation=%d remote=%t accepted=%t", action, gen, target != s.client.ID, err == nil)
	}
	if err != nil && !s.currentDevice(gen) {
		return nil
	}
	return err
}

// sendPlayback combines repeated system requests while one is pending.
// A button press, unlike an explicit play or pause, reverses the latest
// request even if Spotify has not yet sent the new state.
func (a *app) sendPlayback(s *connectState, target string, gen uint64, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	playing := a.pl.Playing()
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
	if a.connectJob(func() error {
		defer func() {
			s.mu.Lock()
			// A newer request may have the same direction again.
			if s.pendingPlay == &want {
				s.pendingPlay = nil
			}
			s.mu.Unlock()
		}()
		return s.command(gen, target, action, nil)
	}) {
		s.pendingPlay = &want
	}
}

func (a *app) connectControl(action string, value any) bool {
	state := a.connect
	if action == "skip_prev" || action == "skip_next" {
		a.pendingPlay = nil
	}
	if state == nil || state.applying || state.lost {
		return false
	}
	if !state.observer || !state.receiver {
		if a.isRemote() || state.ref != nil {
			if action == "play" || action == "jump" {
				a.pendingPlay = nil
			}
			a.toast = l10n.T("Connect 正在重连，请稍后")
			return true
		}
		return false
	}
	state.mu.RLock()
	target, gen := state.cluster.Active, state.activeGen
	state.mu.RUnlock()
	if target == "" {
		target = state.client.ID
	}
	var fallback *player.QueueRequest
	var choice *playRequest
	extra := map[string]any{}
	if action == "toggle" && target == state.client.ID && state.ref == nil && a.pl.Current() != nil {
		extra = a.resumeBody(state, a.pl.Playing())
		a.connectJob(func() error { return state.command(gen, target, "play", extra) })
		return true
	}
	switch action {
	case "play":
		choice = a.pendingPlay
		extra = a.connectQueueBody(state, target, value.(player.QueueRequest))
		if target == state.client.ID && !a.isRemote() {
			// Play locally on the full track list right away rather than
			// leaving p.queue to a two-state machine or a later cluster
			// message; the Connect job below still syncs server state_ref.
			req := value.(player.QueueRequest)
			if len(req.Tracks) > 0 {
				a.here(func() { a.pl.StartQueue(req.Tracks, req.Start, req.Account) })
				state.hand(a.pl.Current())
				state.mine = true
			}
		}
	case "toggle", "set_playing":
		if target != state.client.ID {
			a.sendPlayback(state, target, gen, value)
			return true
		}
		if a.pl.Playing() {
			action = "pause"
		} else {
			action = "resume"
		}
	case "seek":
		if state.ref != nil && state.machine.States[state.ref.Index].NoSeek {
			a.toast = l10n.T("当前内容不支持拖动进度")
			return true
		}
		if target == state.client.ID && !a.isRemote() {
			// Playing here: it jumps at once and Spotify hears where it
			// is after, rather than being asked to say so, a trip through
			// its servers that took seconds behind a proxy.
			a.here(func() { a.pl.Seek(value.(time.Duration)) })
			a.reportConnect()
			return true
		}
		action = "seek_to"
		extra["value"] = max(0, value.(time.Duration).Milliseconds())
	case "advance":
		if value == nil && target == state.client.ID && !a.isRemote() {
			// Natural end here: advance the full local queue locally (the
			// machine only holds two states and could stop us on next==nil).
			return false
		}
		if state.ref == nil {
			return false
		}
		next := state.machine.States[state.ref.Index].Transitions.Advance
		if uri, overlapping := value.(string); overlapping {
			// Keep playing to the end if Connect can't advance to the prepared song.
			if next == nil {
				return true
			}
			track, err := state.machine.Track(next.Index)
			if err != nil || track.URI() != uri {
				return true
			}
		}
		if next == nil {
			a.pl.StopConnect()
			a.playSource = playSource{}
			return true
		}
		zero := int64(0)
		a.applyConnect(next, &zero)
		return true
	case "shuffle", "repeat":
		// Shown at once, as Spotify is asked.
		var note actionNote
		var confirmed *player.RepeatMode
		answered := func(took bool) {}
		if action == "shuffle" {
			v := value.(bool)
			ask := state.shuffle.set(v)
			answered = func(took bool) { state.shuffle.answered(ask, took) }
			action, extra["value"] = "set_shuffling_context", v
			if target == state.client.ID && !a.isRemote() {
				// The queue here is what Next steps through: shuffled at
				// once, until Spotify lists the order it picked.
				a.here(a.pl.ToggleShuffle)
			}
		} else {
			mode := value.(player.RepeatMode)
			note = a.repeatAction(mode)
			if state.confirmedRepeat == nil {
				state.confirmedRepeat = new(a.pl.Repeat())
			}
			confirmed = state.confirmedRepeat
			ask := state.repeat.set(mode)
			answered = func(took bool) { state.repeat.answered(ask, took) }
			action = "set_options"
			extra["repeating_context"] = mode == player.RepeatAll
			extra["repeating_track"] = mode == player.RepeatOne
		}
		a.connectOptions(spotify.ConnectOptions{})
		sent := a.connectJob(func() error {
			err := state.command(gen, target, action, extra)
			if confirmed != nil && err == nil && state.currentDevice(gen) {
				before, after := *confirmed, value.(player.RepeatMode)
				*confirmed = after
				if (before == player.RepeatOne) != (after == player.RepeatOne) {
					note.record(nil)
				}
			}
			connectPost(a, func() {
				if a.connect == state && state.currentDevice(gen) {
					answered(err == nil)
					a.connectOptions(spotify.ConnectOptions{})
				}
			})
			return err
		})
		if !sent {
			answered(false)
			a.connectOptions(spotify.ConnectOptions{})
		}
		return true
	case "volume":
		volume := value.(float64)
		if target == state.client.ID && !a.isRemote() {
			// Playing here: heard at once, not when Spotify sends it back.
			a.here(func() { a.pl.SetVolume(volume) })
			state.volLocal = time.Now()
			a.volume = volume
			a.syncLocalVolume(volume)
		} else {
			state.volLocal = time.Now()
		}
		a.sendVolume(state, target, gen, volume)
		return true
	case "jump":
		// A track of the queue Spotify gave is skipped to where it is, as
		// Spotify's apps do, rather than played as a queue of its own.
		queue, i := a.pl.Queue(), value.(int)
		if state.ref == nil && !a.pl.IsRemote() || queue[i].UID == "" {
			return false
		}
		track := map[string]string{"uri": queue[i].URI(), "uid": queue[i].UID}
		choice = a.pendingPlay
		fallback = &player.QueueRequest{Tracks: append([]spotify.Track(nil), queue...), Start: i}
		action, extra = "skip_next", map[string]any{"track": track}
	case "queue":
		// Played through Connect, Spotify holds the queue and says what
		// plays next: a song only put in Vinyl's was dropped at its next
		// word. It is put in Spotify's, as phones queue one.
		if state.ref == nil && !a.pl.IsRemote() {
			return false
		}
		action = "add_to_queue"
		req := value.(player.QueueRequest)
		track := req.Tracks[0]
		extra["track"] = map[string]any{"uri": track.URI(), "metadata": map[string]string{"is_queued": "true"}, "provider": "queue"}
		if target == state.client.ID && !a.isRemote() {
			// Next steps through the queue here, which Spotify's list may
			// come late to, or be too short to replace.
			a.pl.QueueUp(track, req.Account)
			state.mine = true
		}
	case "upnext":
		// Played through Connect, what comes next is Spotify's: a radio's
		// songs, or none on leaving it, made the queue here only were put
		// back at its next word. Spotify is given the song playing, on from
		// where it is, with them after.
		if state.ref == nil && !a.pl.IsRemote() || a.pl.Current() == nil {
			return false
		}
		queue := append([]spotify.Track{*a.pl.Current()}, value.([]spotify.Track)...)
		if target == state.client.ID && !a.isRemote() {
			// Show the queue at once: connect-state next_tracks can lag the
			// play command by tens of seconds (only catching up on pause).
			// Spotify is given the exact same queue below, so its later
			// snapshot agrees; stale smaller ones fail ConnectQueue's guard.
			a.pl.ApplyUpNext(queue)
			state.mine = true
		}
		action, extra = "play", connectPlayBody(player.QueueRequest{Tracks: queue})
		options := extra["options"].(map[string]any)
		options["seek_to"] = a.pl.Position().Milliseconds()
		options["initially_paused"] = !a.pl.Playing()
		if !a.pl.IsRemote() {
			state.hand(&queue[0])
		}
	case "reorder":
		// Played through Connect, the queue is Spotify's: moved here, it
		// would be put back at its next word. Spotify is given the queue as
		// it should be, and says so to everyone.
		if state.ref == nil && !a.pl.IsRemote() {
			return false
		}
		state.mu.RLock()
		cluster := state.cluster
		state.mu.RUnlock()
		order, at := a.pl.PlayOrder()
		move := value.(player.QueueMove)
		body := reorderedQueue(cluster, a.pl.Queue(), order, at, move)
		if body == nil && target == state.client.ID && !a.isRemote() {
			// Longer than Spotify lists, or ahead of it: moved here, and
			// Spotify given the queue as it is then.
			tracks := []spotify.Track{}
			for _, i := range player.MovedOrder(order, at, move.From, move.To)[max(at, 0):] {
				tracks = append(tracks, a.pl.Queue()[i])
			}
			body := connectPlayBody(player.QueueRequest{Tracks: tracks})
			options := body["options"].(map[string]any)
			options["seek_to"] = a.pl.Position().Milliseconds()
			options["initially_paused"] = !a.pl.Playing()
			state.hand(a.pl.Current())
			state.mine = true
			a.connectJob(func() error { return state.command(gen, target, "play", body) })
			return false
		}
		if body == nil {
			a.toast = l10n.T("这个播放队列无法调整顺序")
			return true
		}
		action, extra = "set_queue", body
	case "skip_next", "skip_prev":
		if target == state.client.ID && !a.isRemote() {
			// Next/prev on this computer: step our own full queue locally.
			// A bare REST skip_next/skip_prev to ourselves had no track and
			// Spotify answered 403; reportConnect publishes the new state.
			return false
		}
	default:
		return false
	}
	sent := a.connectJob(func() error {
		err := state.command(gen, target, action, extra)
		if err != nil && fallback != nil {
			log.Printf("connect: jump: %v; playing the queue from there instead", err)
			err = state.command(gen, target, "play", connectPlayBody(*fallback))
		}
		if err != nil && choice != nil {
			connectPost(a, func() {
				if a.pendingPlay == choice {
					a.pendingPlay = nil
				}
			})
		}
		return err
	})
	if !sent && choice != nil {
		a.pendingPlay = nil
	}
	if sent && (action == "play" || action == "skip_next" || action == "skip_prev") {
		// A pause after starting another song is a new request.
		state.mu.Lock()
		state.pendingPlay = nil
		state.mu.Unlock()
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

// reorderedQueue is the body of the command that gives Spotify the queue
// with the move made (set_queue): what is to come, in the new order, and
// what played, as the cluster has them, each track as Spotify gave it. It
// is nil when the queue shown is not the cluster's, as the places of the
// move would not be its places.
func reorderedQueue(cluster spotify.ConnectCluster, queue []spotify.Track, order []int, at int, move player.QueueMove) map[string]any {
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

func (a *app) connectQueueBody(state *connectState, target string, request player.QueueRequest) map[string]any {
	body := connectPlayBody(request)
	if target == state.client.ID && state.ref == nil {
		body["options"].(map[string]any)["player_options_override"] = map[string]any{"shuffling_context": a.pl.Shuffle()}
	}
	return body
}

// resumeContextURI is the context the queue here goes on in, or "" for its
// songs to be sent themselves: narrowed or sorted, or with songs the
// listener queued still to play, which the context does not have.
func (a *app) resumeContextURI() string {
	if a.playSource.filter != "" || a.playSource.sort != sortNone {
		return ""
	}
	queue := a.pl.Queue()
	order, at := a.pl.PlayOrder()
	for _, i := range order[max(at, 0):] {
		if queue[i].Queued {
			return ""
		}
	}
	return connectContextURI(a.activeSourceID())
}

func connectPlayBody(request player.QueueRequest) map[string]any {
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

func isPlayableClusterDevice(id, clientID string, dev spotify.ConnectDevice) bool {
	if id == clientID {
		return false
	}
	if dev.Capabilities.Hidden || (dev.Capabilities.CanPlay != nil && !*dev.Capabilities.CanPlay) {
		return false
	}
	return true
}

func matchCastClusterDevice(devices map[string]spotify.ConnectDevice, spotifyDevID, clientID, spkName string, playableOnly bool) string {
	eligible := func(id string, dev spotify.ConnectDevice) bool {
		if playableOnly {
			return isPlayableClusterDevice(id, clientID, dev)
		}
		return id != clientID
	}
	if spotifyDevID != "" {
		if dev, ok := devices[spotifyDevID]; ok && eligible(spotifyDevID, dev) {
			return spotifyDevID
		}
	}
	matchedID := ""
	for id, dev := range devices {
		if !eligible(id, dev) {
			continue
		}
		if strings.EqualFold(dev.Name, spkName) && (matchedID == "" || id < matchedID) {
			matchedID = id
		}
	}
	return matchedID
}

func (s *connectState) matchCastDevice(spotifyDevID, clientID, spkName string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return matchCastClusterDevice(s.cluster.Devices, spotifyDevID, clientID, spkName, false)
}

func (a *app) transferToDevice(state *connectState, targetID string) error {
	if err := connectTransfer(state.client, targetID); err != nil {
		return err
	}
	connectPost(a, func() {
		if a.connect == state {
			state.err = ""
		}
	})
	return nil
}

func (a *app) wakeAndTransferCast(state *connectState, spk *spotify.CastSpeaker) error {
	if state == nil || spk == nil {
		return nil
	}
	select {
	case <-state.done:
		return nil
	default:
	}
	var clientID string
	if state.client != nil {
		clientID = state.client.ID
	}
	connectPost(a, func() {
		if a.connect == state {
			state.err = fmt.Sprintf(l10n.T("正在唤醒 %s…"), spk.Name)
		}
	})
	ctx, cancel := connectDoneContext(state.done)
	defer cancel()
	spotifyDevID, err := a.connectToCastSpeaker(ctx, spk)
	if err != nil {
		select {
		case <-state.done:
			return nil
		default:
		}
		return fmt.Errorf(l10n.T("唤醒 %s 失败: %w"), spk.Name, err)
	}

	targetID := state.matchCastDevice(spotifyDevID, clientID, spk.Name)
	if targetID == "" {
		deadline := time.NewTimer(castWakeTimeout)
		defer deadline.Stop()
		ticker := time.NewTicker(castPollInterval)
		defer ticker.Stop()
	wait:
		for {
			select {
			case <-state.done:
				return nil
			case <-deadline.C:
				break wait
			case <-ticker.C:
				if id := state.matchCastDevice(spotifyDevID, clientID, spk.Name); id != "" {
					targetID = id
					break wait
				}
			}
		}
	}

	select {
	case <-state.done:
		return nil
	default:
	}
	if targetID == "" {
		return fmt.Errorf(l10n.T("已唤醒 %s，等待 Spotify 连接超时"), spk.Name)
	}

	return a.transferToDevice(state, targetID)
}
