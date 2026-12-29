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

type connectSkip struct{ machine, uid string }

// A command and its queue arrive separately. Connect replaces whole queue
// slices, so requests sent together can share the previous snapshot.
type queueChange struct {
	target, account, context string
	id, linked               string
	add                      bool
	before                   []spotify.Track
	priorContext             string
	machine                  string          // set only by a matching replace_state command
	requested                []spotify.Track // expected tracks starting at the requested song
	shuffle                  bool
	attempts                 int // commands sent for this change, less any rejections
	succeeded                bool
}

// Replaying the same list can leave the mirror unchanged indefinitely.
// Share its confirmation, never the commands or an intervening addition.
func (q *queueChange) sameReplay(r *queueChange) bool {
	same := func(a, b spotify.Track) bool {
		return a.ID == b.ID && a.Episode == b.Episode && a.LinkedFrom == b.LinkedFrom &&
			a.UID == b.UID && a.Queued == b.Queued
	}
	return !q.add && !r.add && q.machine == "" && r.machine == "" &&
		q.target == r.target && q.account == r.account && q.context == r.context && q.priorContext == r.priorContext &&
		q.id == r.id && q.linked == r.linked && q.shuffle == r.shuffle &&
		slices.EqualFunc(q.requested, r.requested, same) && slices.EqualFunc(q.before, r.before, same)
}

// Connect can accept commands without ever publishing their queues. Keep
// recent requests in detail. For older private ones, an unexplained change
// must stay with this listener until a later replacement is confirmed.
const maxQueueChanges = 32

type queueGuard struct {
	account, target, context string
	before                   []spotify.Track
	play, add                bool
}

func (s *connectState) rememberQueueChange(q *queueChange) {
	q.attempts++
	if q.attempts > 1 {
		return
	}
	if len(s.queueChanges) == maxQueueChanges {
		old := s.queueChanges[0]
		if old.account != "" {
			g := &s.queueGuard
			g.account, g.target, g.context, g.before = old.account, old.target, old.priorContext, old.before
			g.play, g.add = g.play || !old.add, g.add || old.add
		}
		s.queueChanges = slices.Delete(s.queueChanges, 0, 1)
	}
	s.queueChanges = append(s.queueChanges, q)
}

func (s *connectState) awaitingQueue() bool {
	return len(s.queueChanges) != 0 || s.queueGuard.account != ""
}

func (q *queueChange) matches(tr spotify.Track) bool {
	return tr.ID == q.id || tr.LinkedFrom == q.id || q.linked != "" && (tr.ID == q.linked || tr.LinkedFrom == q.linked)
}

// The machine has no provider or entry UID. A new occurrence there
// must still be protected before the cluster catches up.
func (q *queueChange) added(queue []spotify.Track, machine bool) bool {
	before, now := 0, 0
	for _, tr := range q.before {
		if q.matches(tr) && (machine || tr.Queued) {
			before++
		}
	}
	for _, tr := range queue {
		if !q.matches(tr) || !machine && !tr.Queued {
			continue
		}
		now++
		if now > before || tr.UID != "" && !slices.ContainsFunc(q.before, func(old spotify.Track) bool { return old.UID == tr.UID }) {
			return true
		}
	}
	return false
}

// A stale cluster can supply a suffix of the previous day even after a
// different machine takes over. A shorter tail is not a new playlist.
func oldTail(before, queue []spotify.Track) bool {
	if len(queue) > len(before) {
		return false
	}
	return slices.EqualFunc(before[len(before)-len(queue):], queue, func(x, y spotify.Track) bool {
		return x.URI() == y.URI() && x.Queued == y.Queued && (x.UID == "" || y.UID == "" || x.UID == y.UID)
	})
}

// A machine has no context URI and may show only the first two
// songs. Check the visible sequence, including repeated tracks.
func (q *queueChange) requestedTail(queue []spotify.Track) bool {
	if q.requested == nil {
		return true
	}
	if q.shuffle {
		counts := make(map[string]int)
		for _, tr := range q.requested {
			counts[tr.ID]++
		}
		for _, tr := range queue {
			id := tr.ID
			if counts[id] == 0 {
				id = tr.LinkedFrom
			}
			if counts[id] == 0 {
				return false
			}
			counts[id]--
		}
		return true
	}
	return len(queue) <= len(q.requested) && slices.EqualFunc(q.requested[:len(queue)], queue, func(x, y spotify.Track) bool {
		return x.ID == y.ID || x.ID == y.LinkedFrom || x.LinkedFrom != "" && x.LinkedFrom == y.ID
	})
}

// Only a replacement command can accept a new request. Reports can
// extend the current machine without changing what the listener chose.
func (s *connectState) acceptQueueMachine(m spotify.ConnectMachine, index int) {
	if len(s.queueChanges) == 0 || m.ID == "" || m.ID == s.machine.ID {
		return
	}
	queue := m.Queue(index)
	if len(queue) == 0 {
		return
	}
	for _, q := range s.queueChanges {
		if !q.add && q.target == s.client.ID && q.matches(queue[0]) && q.requestedTail(queue) {
			q.machine = m.ID
			return
		}
	}
}

// A cluster snapshot can include ordinary queue additions between the
// requested songs. Compare only the context, keeping the full queue intact.
func contextTracks(queue []spotify.Track) []spotify.Track {
	queued := func(tr spotify.Track) bool { return tr.Queued }
	if !slices.ContainsFunc(queue, queued) {
		return queue
	}
	return slices.DeleteFunc(slices.Clone(queue), queued)
}

// An accepted day can advance before its first cluster snapshot arrives.
// A public replacement needs positive evidence that the old tail is gone.
func (q *queueChange) confirms(s *connectState, queue []spotify.Track, target, ctx string, machine bool) bool {
	if q.add || q.target != target {
		return false
	}
	// After losing the exact order of older private requests, an early
	// snapshot might belong to one of them. Require a successful public
	// command and a subsequent matching update before releasing ownership.
	if s.queueGuard.play && q.account == "" && !q.succeeded {
		return false
	}
	accepted := q.machine != "" && q.machine == s.machine.ID && target == s.client.ID
	if machine && !accepted || !machine && q.context != "" && q.context != ctx {
		return false
	}
	before := q.before
	if !machine && q.account != "" {
		before, queue = contextTracks(before), contextTracks(queue)
		if len(queue) == 0 {
			return false
		}
	}
	if (machine || ctx == q.priorContext) && oldTail(before, queue) {
		return false
	}
	if accepted && q.account != "" {
		return true
	}
	if !q.matches(queue[0]) || !q.requestedTail(queue) {
		return false
	}
	return q.account != "" || !slices.ContainsFunc(queue, func(tr spotify.Track) bool { return tr.Queued })
}

func (a *app) publishConnectQueue(queue []spotify.Track, machine bool) {
	s := a.connect
	if cur := a.pl.Current(); len(queue) == 0 || cur == nil || cur.URI() != queue[0].URI() {
		return
	}
	target, ctx := s.cluster.Active, s.cluster.Player.ContextURI
	if machine {
		target, ctx = s.client.ID, ""
	}
	// A later playlist request can have the same head and context.
	// An addition confirms only itself, never that later replacement.
	wasPrivate := a.pl.PrivateQueue()
	changed := false
	s.queueChanges = slices.DeleteFunc(s.queueChanges, func(q *queueChange) bool {
		if !q.add || q.target != target || !q.added(queue, machine) {
			return false
		}
		a.pl.SetConnectQueueAccount(q.account)
		changed = true
		return true
	})
	if !changed {
		for i, q := range s.queueChanges {
			if !q.confirms(s, queue, target, ctx, machine) {
				continue
			}
			// An earlier menu addition can still be in flight.
			keep := slices.DeleteFunc(s.queueChanges[:i+1], func(p *queueChange) bool { return !p.add })
			s.queueChanges = append(keep, s.queueChanges[i+1:]...)
			changed = true
			// A menu addition can arrive even after a later playlist starts.
			if s.queueGuard.add {
				s.queueGuard.play = false
				s.queueGuard.before, s.queueGuard.context = queue, ctx
			} else {
				s.queueGuard = queueGuard{}
			}
			a.pl.SetConnectQueueAccount(q.account)
			if q.account != "" {
				a.playSource, a.queuedFrom = playSource{}, nil
			}
			break
		}
	}
	if g := &s.queueGuard; !changed && g.account != "" && g.target == target &&
		(ctx != g.context || !oldTail(g.before, queue)) &&
		(g.play || machine || slices.ContainsFunc(queue, func(tr spotify.Track) bool { return tr.Queued })) {
		a.pl.SetConnectQueueAccount(g.account)
	}
	a.pl.ConnectQueue(queue)
	if changed {
		// A second request can restore the very queue that preceded
		// the first. Compare its reply with the intervening queue.
		for _, q := range s.queueChanges {
			q.before, q.priorContext = a.pl.Queue(), ctx
		}
	}
	// A confirmed queue or a late private addition can keep the current
	// song, so playbackChanged may not have scheduled a session save.
	if (changed || wasPrivate != a.pl.PrivateQueue()) && !s.saveAfterQueue {
		a.saveSession()
	}
}

// MirrorConnect can notify the session saver as soon as the current
// song changes. Finish its queue and ownership update before writing.
func (a *app) finishConnectUpdate() {
	s := a.connect
	s.applying = false
	if s.saveAfterQueue {
		s.saveAfterQueue = false
		a.saveSession()
	}
}

// A pause or seek of the old state can arrive while a same-song choice
// is pending. After a skip, a new machine seeking to zero has already
// replaced the old play, even if it waits to resume or has no UID yet.
func (p *playRequest) startsReplacement(tr *spotify.Track, old string, cmd *spotify.ConnectCommand) bool {
	if !p.matches(tr) {
		return false
	}
	restart := cmd.Seek != nil && *cmd.Seek == 0
	if p.skip != nil {
		return p.skip.machine != cmd.Machine.ID && restart
	}
	return old != cmd.Machine.ID && (!cmd.Ref.Paused || restart)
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
	// The UI thread owns these until a matching Connect notification.
	queueChanges   []*queueChange
	queueGuard     queueGuard
	saveAfterQueue bool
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
	// handoff is the URI of the song playing here given Spotify again, to
	// play on (upnext): the state that comes back seeks to where it was
	// then, which it has played on from meanwhile.
	handoff string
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
	s.handoff = ""
	s.queueChanges = nil
	s.queueGuard = queueGuard{}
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
	index := state.ref.Index
	if index < 0 || index >= len(state.machine.States) {
		return
	}
	paused := !a.pl.Playing()
	state.ref.Paused = paused
	sent := state.machine.States[index].ID
	ref := map[string]any{"state_machine_id": state.machine.ID, "state_id": sent, "paused": paused}
	pos, duration := a.pl.Position().Milliseconds(), a.pl.Duration().Milliseconds()
	if duration > 0 {
		// The page's clock runs a little past the end of the song.
		pos = min(pos, duration)
	}
	speed := a.connectSpeed()
	a.connectJob(func() error {
		// Nothing the listener did: what goes wrong goes to the log, not to a
		// toast that would come back every five seconds.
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
				a.syncConnectSource(track, cluster.Player.ContextURI)
				a.showConnectQueue(cluster.Queue())
				a.finishConnectUpdate()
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
					a.connectJob(func() error {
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
			if cur := a.pl.Current(); err == nil && cur != nil && tr.URI() == cur.URI() && !a.pl.IsRemote() && state.handoff != tr.URI() {
				moved := state.ref != nil && state.machine.ID == command.Machine.ID && state.ref.Index != command.Ref.Index
				if moved || a.pendingPlay.startsReplacement(&tr, state.machine.ID, &command) {
					a.trackCued(tr, false)
				}
			}
			if err == nil {
				state.acceptQueueMachine(command.Machine, command.Ref.Index)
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
				a.finishConnectUpdate()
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
	if state.handoff == track.URI() {
		position = -1
	}
	state.handoff = ""
	state.applying = true
	a.connectOptions(state.machine.Attributes.Options)
	a.pl.ApplyConnect(track, position, ref.Paused)
	if a.playSource.id == "" && cluster.Active == state.client.ID && cluster.Player.Track.URI == track.URI() {
		a.syncConnectSource(track, cluster.Player.ContextURI)
	}
	a.connectQueue(ref.Index)
	a.finishConnectUpdate()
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
	track, err := state.machine.Track(index)
	if err != nil {
		return
	}
	state.mu.RLock()
	queue := state.cluster.Queue()
	state.mu.RUnlock()
	for i := range queue {
		if queue[i].URI() == track.URI() {
			track.UID, track.Queued = queue[i].UID, queue[i].Queued
			// The machine names some tracks' artists only by URI; the
			// cluster may name them.
			if track.Unnamed() && !queue[i].Unnamed() {
				track.Artists = queue[i].Artists
			}
			queue[i] = track
			a.showConnectQueue(queue[i:])
			return
		}
	}
	a.publishConnectQueue(state.machine.Queue(index), true)
}

// showConnectQueue shows queue, naming the tracks the cluster gives only
// the URIs of: from what Spotify said before, or once it says.
func (a *app) showConnectQueue(queue []spotify.Track) {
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
	// The cluster and replacement machine can arrive in either order.
	// Without a restart, wait for both the new machine and the UID.
	// A queue update alone doesn't stop the output that is still playing.
	if p := a.pendingPlay; p != nil && p.skip != nil && p.skip.machine != state.machine.ID && len(queue) > 0 && !a.isRemote() {
		tr := queue[0]
		if cur := a.pl.Current(); cur != nil && cur.URI() == tr.URI() && p.matches(&tr) && p.skip.uid != "" && tr.UID != "" && tr.UID != p.skip.uid {
			a.pendingPlay = nil
			a.trackCued(tr, false)
			a.listenAt(time.Now(), &tr, a.pl.Sounding())
		}
	}
	a.publishConnectQueue(queue, false)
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
				a.showConnectQueue(append([]spotify.Track(nil), a.pl.Queue()...))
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
	var change *queueChange
	adding := action == "queue"
	if action == "play" || adding {
		req := value.(player.QueueRequest)
		replacing := !adding && (state.awaitingQueue() || a.pl.PrivateQueue())
		if (req.Private || replacing) && req.Start >= 0 && req.Start < len(req.Tracks) {
			tr := req.Tracks[req.Start]
			change = &queueChange{
				target: target, context: req.ContextURI, id: tr.ID, linked: tr.LinkedFrom, add: adding,
				before: a.pl.Queue(), priorContext: state.cluster.Player.ContextURI,
			}
			if req.Private {
				change.account = a.historyAccount()
			}
			if !adding {
				change.requested = req.Tracks[req.Start:]
				if a.pl.Shuffle() {
					change.requested, change.shuffle = req.Tracks, true
				}
			}
			if n := len(state.queueChanges); n > 0 && state.queueChanges[n-1].sameReplay(change) {
				change = state.queueChanges[n-1]
			}
		}
	}
	extra := map[string]any{}
	if action == "toggle" && target == state.client.ID && state.ref == nil && a.pl.Current() != nil {
		queue := append([]spotify.Track(nil), a.pl.Queue()...)
		order, at := a.pl.PlayOrder()
		start := 0
		if at >= 0 && at < len(order) {
			start = order[at]
		}
		extra = a.connectQueueBody(state, target, player.QueueRequest{Tracks: queue, Start: start, ContextURI: a.resumeContextURI()})
		extra["options"].(map[string]any)["seek_to"] = a.pl.Position().Milliseconds()
		extra["options"].(map[string]any)["initially_paused"] = a.pl.Playing()
		a.connectJob(func() error { return state.command(gen, target, "play", extra) })
		return true
	}
	switch action {
	case "play":
		choice = a.pendingPlay
		extra = a.connectQueueBody(state, target, value.(player.QueueRequest))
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
		track := value.(player.QueueRequest).Tracks[0]
		extra["track"] = map[string]any{"uri": track.URI(), "metadata": map[string]string{"is_queued": "true"}, "provider": "queue"}
	case "upnext":
		// Played through Connect, what comes next is Spotify's: a radio's
		// songs, or none on leaving it, made the queue here only were put
		// back at its next word. Spotify is given the song playing, on from
		// where it is, with them after.
		if state.ref == nil && !a.pl.IsRemote() || a.pl.Current() == nil {
			return false
		}
		queue := append([]spotify.Track{*a.pl.Current()}, value.([]spotify.Track)...)
		action, extra = "play", connectPlayBody(player.QueueRequest{Tracks: queue})
		options := extra["options"].(map[string]any)
		options["seek_to"] = a.pl.Position().Milliseconds()
		options["initially_paused"] = !a.pl.Playing()
		if !a.pl.IsRemote() {
			state.handoff = queue[0].URI()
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
		body := reorderedQueue(cluster, a.pl.Queue(), order, at, value.(player.QueueMove))
		if body == nil {
			a.toast = l10n.T("这个播放队列无法调整顺序")
			return true
		}
		action, extra = "set_queue", body
	case "skip_next", "skip_prev":
		if cur := a.pl.Current(); target == state.client.ID && !a.isRemote() && cur != nil {
			choice = &playRequest{TrackID: cur.ID, LinkedFrom: cur.LinkedFrom, skip: &connectSkip{machine: state.machine.ID, uid: cur.UID}}
			a.pendingPlay = choice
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
		if err == nil && change != nil && change.account == "" {
			connectPost(a, func() { change.succeeded = true })
		} else if err != nil && (choice != nil || change != nil) {
			connectPost(a, func() {
				if a.pendingPlay == choice {
					a.pendingPlay = nil
				}
				if i := slices.Index(state.queueChanges, change); i >= 0 {
					change.attempts--
					if change.attempts == 0 {
						state.queueChanges = slices.Delete(state.queueChanges, i, i+1)
					}
				}
			})
		}
		return err
	})
	if sent && change != nil {
		state.rememberQueueChange(change)
	}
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
	if at != 0 || len(order) != len(shown)+1 {
		return nil
	}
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
