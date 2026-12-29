package player

import (
	"time"
	"vinyl/internal/spotify"
)

type QueueRequest struct {
	Tracks     []spotify.Track
	Start      int
	ContextURI string
	Private    bool // local queue ownership only, never sent in a Connect body
}

// PrivateQueue reports whether the current queue is restricted to an account.
func (p *Player) PrivateQueue() bool { return p.queueAccount != "" }

// SetConnectQueueAccount records ownership when Connect confirms a queue change.
func (p *Player) SetConnectQueueAccount(account string) {
	p.queueAccount = account
}

func (p *Player) ConnectQueue(tracks []spotify.Track) {
	if len(tracks) == 0 || p.track == nil || p.track.URI() != tracks[0].URI() {
		return
	}
	renamed := p.track.ArtistNames() != tracks[0].ArtistNames()
	p.queue = append([]spotify.Track(nil), tracks...)
	p.order = make([]int, len(tracks))
	for index := range p.order {
		p.order[index] = index
	}
	p.at = 0
	p.track = &p.queue[0]
	if renamed {
		// Its artist named only now: the system, and what was played, hear.
		p.announce(p.track, p.cover)
		p.sync()
	}
	// What comes next may be known only now.
	p.lyricsAhead()
	p.refill()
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
	same := p.track != nil && p.track.URI() == track.URI() && !remote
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
	if position < 0 && p.track != nil && p.track.URI() == track.URI() {
		// Its page let go after a long pause, or it was mirrored from the
		// device handing it over: it goes on from where it was.
		position = p.Position()
	}
	p.endRadioUnless(track)
	p.queue = []spotify.Track{track}
	p.order = []int{0}
	p.loadSkipping(0, 0, !paused, max(0, position), !same || p.advancing)
}

func (p *Player) MirrorConnect(track spotify.Track, position time.Duration, playing bool) {
	output, remote := p.out.(*remoteOutput)
	if !remote || p.track == nil || p.track.URI() != track.URI() {
		p.endRadioUnless(track)
		p.queue = []spotify.Track{track}
		p.order = []int{0}
		p.cue(0, false, 0)
		output = &remoteOutput{duration: track.Length()}
		p.out = output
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
