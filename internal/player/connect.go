package player

import (
	"slices"
	"time"

	"vinyl/internal/spotify"
)

type QueueRequest struct {
	Tracks     []spotify.Track
	Start      int
	ContextURI string
	Account    string // whose the queue is (PlayAccountQueue), never sent in a Connect body
}

// PrivateQueue reports whether the current queue is restricted to an account.
func (p *Player) PrivateQueue() bool { return p.queueAccount != "" }

// ConnectQueue shows tracks, the queue as Spotify lists it, around the song
// playing; a list without that song in it changes nothing. What played
// before stays before it, for Prev, which steps through the queue here.
//
// Spotify lists only so many songs ahead (its machine one, its cluster some
// eighty): where those are the ones to come here too, they only name them
// better and the rest stays. Otherwise the list replaces what is to come,
// but a shorter one only if latest: else it may be from before the queue
// here, and cut a playlist down to two songs.
func (p *Player) ConnectQueue(tracks []spotify.Track, latest bool) {
	if p.track == nil {
		return
	}
	pos := slices.IndexFunc(tracks, func(t spotify.Track) bool { return t.Same(p.track) })
	if pos == -1 {
		return
	}
	next, rest := tracks[pos:], []spotify.Track(nil)
	if p.at >= 0 && p.at < len(p.order) {
		rest = p.ordered(p.order[p.at:])
	}
	if len(next) < len(rest) {
		if startsWith(rest, next) {
			next = append(slices.Clone(next), rest[len(next):]...)
		} else if !latest {
			return
		}
	}
	before := tracks[:pos]
	if pos == 0 {
		before = p.ordered(p.order[:max(p.at, 0)])
	}
	renamed := p.track.ArtistNames() != next[0].ArtistNames()
	p.setQueue(before, next)
	if renamed {
		// Its artist named only now: the system, and what was played, hear.
		p.announce(p.track, p.cover)
		p.sync()
	}
	// What comes next may be known only now.
	p.lyricsAhead()
	p.refill()
}

// NextIs reports whether next, the queue as Spotify lists it from the song
// playing on, agrees with the one here on the song after.
func (p *Player) NextIs(next []spotify.Track) bool {
	rest := p.ordered(p.order[min(p.at+1, len(p.order)):])
	if len(rest) == 0 || len(next) < 2 {
		return len(rest) == 0 && len(next) < 2
	}
	return rest[0].Same(&next[1])
}

// startsWith reports whether tracks starts with the songs of head.
func startsWith(tracks, head []spotify.Track) bool {
	for i := range head {
		if !tracks[i].Same(&head[i]) {
			return false
		}
	}
	return true
}

// ordered is the queue's songs at the indices order.
func (p *Player) ordered(order []int) []spotify.Track {
	out := make([]spotify.Track, len(order))
	for i, k := range order {
		out[i] = p.queue[k]
	}
	return out
}

// setQueue makes before, the first of next, playing, and the rest of next
// the queue, in that order.
func (p *Player) setQueue(before, next []spotify.Track) {
	p.queue = slices.Concat(before, next)
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	p.at = len(before)
	p.track = &p.queue[p.at]
}

// StartQueue plays tracks here from the one at start, as PlayQueue does, but
// leaves a radio playing be: whoever starts something else ends it. account
// is whose the queue is, "" for anyone's (PlayAccountQueue).
func (p *Player) StartQueue(tracks []spotify.Track, start int, account string) {
	p.queueAccount = account
	p.playQueue(tracks, start)
}

// QueueUp puts tr after the song playing and those the listener queued
// before it, where Spotify plays a song added to its queue. account is as
// QueueTrack takes it.
func (p *Player) QueueUp(tr spotify.Track, account string) {
	if p.at < 0 || p.at >= len(p.order) {
		return
	}
	if account != "" {
		p.queueAccount = account
	}
	at := p.at + 1
	for at < len(p.order) && p.queue[p.order[at]].Queued {
		at++
	}
	tr.Queued = true
	p.order = slices.Insert(p.order, at, len(p.queue))
	p.queue = append(p.queue, tr)
	p.sync()
}

// ApplyUpNext puts tracks (whose first is the song playing) as the queue to
// show now, without restarting what plays or moving its position. The
// caller sends the same tracks to Spotify Connect alongside, so screen and
// Spotify name one queue instead of waiting on a later cluster push.
func (p *Player) ApplyUpNext(tracks []spotify.Track) {
	if len(tracks) == 0 || p.track == nil || tracks[0].URI() != p.track.URI() {
		return
	}
	p.setQueue(p.ordered(p.order[:max(p.at, 0)]), tracks)
	p.sync()
}

func (p *Player) ConnectOptions(options spotify.ConnectOptions) {
	if options.Shuffle != nil {
		p.shuffle = *options.Shuffle
	}
	if mode, ok := RepeatOf(options); ok {
		p.repeat = mode
	}
}

// RepeatOf is the repeat options say, if they say.
func RepeatOf(options spotify.ConnectOptions) (RepeatMode, bool) {
	switch {
	case options.RepeatContext == nil || options.RepeatTrack == nil:
		return RepeatOff, false
	case *options.RepeatTrack:
		return RepeatOne, true
	case *options.RepeatContext:
		return RepeatAll, true
	}
	return RepeatOff, true
}

func (p *Player) control(action string, value any) bool {
	return p.Control != nil && p.Control(action, value)
}

func (p *Player) ApplyConnect(track spotify.Track, position time.Duration, paused bool) {
	control := p.Control
	p.Control = nil
	defer func() { p.Control = control }()
	_, remote := p.out.(*remoteOutput)
	same := p.track != nil && p.track.Same(&track) && !remote
	if same && (p.out != nil || p.loading) {
		if p.advancing {
			p.cued(track)
		}
		if position >= 0 {
			p.Seek(position)
		}
		if p.playing == paused {
			p.TogglePlay()
		} else if !paused && p.out != nil && !p.seeking && !p.out.Playing() {
			// Ended, and Spotify's next state is the same track, as it is
			// repeating it: still playing as far as Vinyl knows, it plays
			// again from where the seek put it.
			p.out.Play()
		}
		return
	}
	if position < 0 && p.track != nil && p.track.Same(&track) {
		// Its page let go after a long pause, or it was mirrored from the
		// device handing it over: it goes on from where it was.
		position = p.Position()
	}
	p.endRadioUnless(track)
	if at := p.find(track); at >= 0 && !remote {
		// A song of the queue here: it goes on from there, those before and
		// after it still around it for Next and Prev.
		p.loadSkipping(at, 0, !paused, max(0, position), !same || p.advancing)
		return
	}
	p.queueAccount = ""
	p.queue = []spotify.Track{track}
	p.order = []int{0}
	p.loadSkipping(0, 0, !paused, max(0, position), !same || p.advancing)
}

// find is where in the play order track is: from the one playing on, or else
// before it; -1 for nowhere.
func (p *Player) find(track spotify.Track) int {
	is := func(k int) bool { return p.queue[k].Same(&track) }
	at := min(max(p.at, 0), len(p.order))
	if i := slices.IndexFunc(p.order[at:], is); i >= 0 {
		return at + i
	}
	return slices.IndexFunc(p.order[:at], is)
}

func (p *Player) MirrorConnect(track spotify.Track, position time.Duration, playing bool) {
	output, remote := p.out.(*remoteOutput)
	if !remote || p.track == nil || p.track.URI() != track.URI() {
		p.endRadioUnless(track)
		p.queueAccount = ""
		p.queue = []spotify.Track{track}
		p.order = []int{0}
		p.cue(0, false, 0)
		output = &remoteOutput{duration: track.Length()}
		p.out = output
		p.mirroredQueue = true
	}
	output.position, output.at, output.playing = position, time.Now(), playing
	p.playing, p.loading = playing, false
	p.sync()
}

func (p *Player) StopConnect() {
	p.playing = false
	p.stop()
	p.finishPlay()
	p.sync()
}

// MirroredQueue also covers the interval between losing a device and receiving a local state.
func (p *Player) MirroredQueue() bool { return p.mirroredQueue }

func (p *Player) IsRemote() bool { _, ok := p.out.(*remoteOutput); return ok }

type remoteOutput struct {
	position, duration time.Duration
	at                 time.Time
	playing            bool
}

func (o *remoteOutput) Play()                   {}
func (o *remoteOutput) Pause()                  {}
func (o *remoteOutput) Seek(time.Duration)      {}
func (o *remoteOutput) SetVolume(float64)       {}
func (o *remoteOutput) Close()                  {}
func (o *remoteOutput) Playing() bool           { return o.playing }
func (o *remoteOutput) Duration() time.Duration { return o.duration }
func (o *remoteOutput) OnEnd(func()) func()     { return func() {} }
func (o *remoteOutput) Position() time.Duration {
	position := o.position
	if o.playing {
		position += time.Since(o.at)
	}
	return min(max(0, position), o.duration)
}
