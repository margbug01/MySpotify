package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"vinyl/internal/connect"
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

func (a *app) controller() connect.Controller {
	return connect.Controller{
		Current: &a.connect, Player: a.pl,
		Post:   func(fn func()) { connectPost(a, fn) },
		Volume: &a.volume, LocalVolume: &a.localVolume,
		RestoreVolume: a.restoreLocalVolume, SetVolume: a.syncLocalVolume,
		Notify: func(s string) { a.toast = s },
		Desktop: &connect.Desktop{
			ClearChoice: func(clearList bool) {
				a.pendingPlay = nil
				if clearList {
					a.hear.list = nil
				}
			},
			CancelChoice: func() func() {
				p := a.pendingPlay
				if p == nil {
					return nil
				}
				return func() {
					if a.pendingPlay == p {
						a.pendingPlay = nil
					}
				}
			},
			ResetSource: func(keepList bool) {
				if !keepList || a.playSource.tracks == nil {
					a.playSource = playSource{}
				}
			},
			SyncSource: a.syncConnectSource,
			HasSource:  func() bool { return a.playSource.id != "" },
			ContextURI: a.resumeContextURI,
			Cue: func(tr spotify.Track, moved bool, old string, cmd *spotify.ConnectCommand) {
				if moved || a.pendingPlay.startsReplacement(&tr, old, cmd) {
					a.trackCued(tr, false)
				}
			},
			Repeat: func(mode player.RepeatMode) func() {
				n := a.repeatAction(mode)
				return func() { n.record(nil) }
			},
		},
	}
}

func (a *app) stopConnect() {
	if a.connect == nil {
		return
	}
	if a.castUnsub != nil {
		a.castUnsub()
		a.castUnsub = nil
	}
	a.controller().Stop()
	a.connectOpen = false
	a.closeCastResources()
}

func (a *app) startConnect() {
	if a.connect != nil && a.profile != nil && a.connect.User == a.profile.UserID {
		return
	}
	a.stopConnect()
	if a.profile == nil || shotHook != nil || a.quitting {
		return
	}
	hostname, _ := os.Hostname()
	a.controller().Start(a.profile.UserID, hostname, appName+" · "+hostname, "computer", true)
	a.castUnsub = a.speakersRegistry().Subscribe(func() { a.post(func() {}) })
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

func matchCastClusterDevice(devices map[string]spotify.ConnectDevice, spotifyDevID, clientID, spkName string, playableOnly bool) string {
	eligible := func(id string, dev spotify.ConnectDevice) bool {
		if playableOnly {
			return connect.Playable(id, clientID, dev)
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

func matchCastDevice(s *connect.State, spotifyDevID, clientID, spkName string) string {
	s.Mu.RLock()
	defer s.Mu.RUnlock()
	return matchCastClusterDevice(s.Cluster.Devices, spotifyDevID, clientID, spkName, false)
}

func (a *app) wakeAndTransferCast(state *connect.State, spk *spotify.CastSpeaker) error {
	if state == nil || spk == nil {
		return nil
	}
	select {
	case <-state.Done:
		return nil
	default:
	}
	var clientID string
	if state.Client != nil {
		clientID = state.Client.ID
	}
	connectPost(a, func() {
		if a.connect == state {
			state.Err = fmt.Sprintf(l10n.T("正在唤醒 %s…"), spk.Name)
		}
	})
	ctx, cancel := connectDoneContext(state.Done)
	defer cancel()
	spotifyDevID, err := a.connectToCastSpeaker(ctx, spk)
	if err != nil {
		select {
		case <-state.Done:
			return nil
		default:
		}
		return fmt.Errorf(l10n.T("唤醒 %s 失败: %w"), spk.Name, err)
	}

	targetID := matchCastDevice(state, spotifyDevID, clientID, spk.Name)
	if targetID == "" {
		deadline := time.NewTimer(castWakeTimeout)
		defer deadline.Stop()
		ticker := time.NewTicker(castPollInterval)
		defer ticker.Stop()
	wait:
		for {
			select {
			case <-state.Done:
				return nil
			case <-deadline.C:
				break wait
			case <-ticker.C:
				if id := matchCastDevice(state, spotifyDevID, clientID, spk.Name); id != "" {
					targetID = id
					break wait
				}
			}
		}
	}

	select {
	case <-state.Done:
		return nil
	default:
	}
	if targetID == "" {
		return fmt.Errorf(l10n.T("已唤醒 %s，等待 Spotify 连接超时"), spk.Name)
	}

	return a.controller().Transfer(state, targetID)
}
