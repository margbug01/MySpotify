//go:build !android && !ios

package player

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// These set a player up as it would be after loading, without loading
// anything, for the tests of the views that show it.

// Cue makes tracks the queue, in order, with the first current.
func (p *Player) Cue(tracks []spotify.Track) {
	p.queue = tracks
	p.order = make([]int, len(tracks))
	for i := range p.order {
		p.order[i] = i
	}
	p.at = 0
	p.track = &p.queue[0]
}

// SetLyrics gives the current track lines, as loaded.
func (p *Player) SetLyrics(lines []lyrics.Line) {
	p.lyrics, p.lyricsLoaded = lines, true
}

// Hold makes the player play at pos with nothing to play: its position
// stays there.
func (p *Player) Hold(pos time.Duration) {
	p.pending = pos
	p.playing = true
}

// Attach makes out the current track's audio, playing.
func (p *Player) Attach(out *audio.Player) {
	p.out = audioOut{out}
	p.playing = true
}

// audioOut is package audio's player as an Output.
type audioOut struct{ *audio.Player }

func (o audioOut) SetVolume(v float64) { o.Player.SetVolume(v) }

// SetMedia gives the current track its media, as resolved: whether it has
// a music video.
func (p *Player) SetMedia(m *spotify.Media) { p.media = m }

// ShowVideo makes the current track's music video play, in a page of
// view's, as it would once loaded.
func (p *Player) ShowVideo(view *mygo.WebView) {
	p.Video = &Web{view: view, cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.media = &spotify.Media{Video: "video"}
	p.out = &webOut{w: p.Video, dur: 3 * time.Minute, video: true}
	p.video, p.showsVideo, p.playing = true, true, true
}

// PlayPageForTest opens the cued song with a local page stand-in.
// The caller can deliver media events on either side of a real seek.
func (p *Player) PlayPageForTest() func(string, time.Duration) {
	p.Web = &Web{cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	p.playing = true
	p.open(p.gen, &spotify.Media{Duration: p.track.Length()}, nil)
	out := p.out.(*webOut)
	return func(kind string, pos time.Duration) { out.event(kind, pos, "", 0) }
}

// SetLyricsFetcherForTest swaps the lyrics lookup function used by Player and
// returns a restore function.
func SetLyricsFetcherForTest(fn func(spotify.Track) []lyrics.Line) func() {
	old := lyricsOf
	lyricsOf = fn
	return func() { lyricsOf = old }
}

// SetResolveForTest swaps media resolution for tests and returns a restore
// function, so local queue advances never reach Spotify's servers.
func SetResolveForTest(fn func(string) (*spotify.Media, error)) func() {
	old := resolve
	resolve = fn
	return func() { resolve = old }
}
