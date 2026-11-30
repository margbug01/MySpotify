package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"vinyl/internal/l10n"
	"vinyl/internal/shazam"
	"vinyl/internal/spotify"
)

// listenFor is how long a recording takes: as long as a signature.
const listenFor = shazam.Seconds * time.Second

// listenPhase is where recognizing a song is.
type listenPhase int

const (
	listenIdle      listenPhase = iota
	listenRecording             // hearing what plays
	listenMatching              // asking Shazam, then Spotify
	listenDone                  // with a song, or with why there is none
)

// listening is the state of the song recognition page.
type listening struct {
	source  int // 0, what the computer plays; 1, the microphone
	phase   listenPhase
	gen     int // counts recordings, so one cancelled doesn't land
	started time.Time
	cancel  context.CancelFunc
	level   *atomic.Uint32 // the loudness of the last packet heard, float32 bits
	match   *shazam.Match
	tracks  []spotify.Track // Spotify's tracks of the match, the likeliest first
	exact   bool            // the first of tracks is the song Shazam named
	err     string
}

// heard is what one recognition came to.
type heard struct {
	match  *shazam.Match
	tracks []spotify.Track
	err    error
}

// errSilent is a recording that heard next to nothing.
var errSilent = errors.New("silent")

// errRecording is the recording failing: the device busy, gone, or in a
// format it can't be read in.
var errRecording = errors.New("recording")

// record is shazam.Record; a variable, for the tests.
var record = shazam.Record

// recognize records from src, has Shazam say what song it is, and looks
// for it on Spotify. recorded is called as the recording ends. A variable,
// so tests can do without the microphone and the network.
var recognize = func(ctx context.Context, src shazam.Source, level func(float32), recorded func()) heard {
	samples, rate, channels, err := record(ctx, src, listenFor, level)
	if err != nil {
		return heard{err: fmt.Errorf("%w: %w", errRecording, err)}
	}
	if ctx.Err() != nil {
		return heard{err: ctx.Err()}
	}
	recorded()
	pcm := shazam.Mono16k(samples, rate, channels)
	if shazam.Silent(pcm) {
		return heard{err: errSilent}
	}
	m, err := shazam.Recognize(ctx, shazam.Generate(pcm))
	if err != nil {
		return heard{err: err}
	}
	tracks, err := findOnSpotify(m)
	return heard{match: m, tracks: tracks, err: err}
}

// findOnSpotify searches Spotify for m's song, by its title and artist and
// by its title alone, together: Shazam often names an artist as Spotify
// doesn't, sodagreen for 蘇打綠, which the first search then misses. It
// fails only if both searches do.
func findOnSpotify(m *shazam.Match) ([]spotify.Track, error) {
	var byArtist, byTitle []spotify.Track
	var errArtist, errTitle error
	var wg sync.WaitGroup
	wg.Go(func() { byArtist, errArtist = searchTracks(m.Title+" "+leadArtist(m.Artist), 20) })
	wg.Go(func() { byTitle, errTitle = searchTracks(m.Title, 20) })
	wg.Wait()
	if errArtist != nil && errTitle != nil {
		return nil, errArtist
	}
	seen := map[string]bool{}
	var out []spotify.Track
	for _, t := range append(byArtist, byTitle...) {
		if !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// searchTracks is Spotify's search for songs; a variable, for the tests.
var searchTracks = spotify.Search

// busy is whether a recording, or what it heard, is being recognized.
func (l *listening) busy() bool { return l.phase == listenRecording || l.phase == listenMatching }

// listenFromTray is the tray's song recognition: the window shows on the
// page, which starts listening at once, for a song playing in another app;
// or, listening already, stops.
func (a *app) listenFromTray() {
	if !a.listen.busy() {
		a.showMain()
		a.open(route{page: pageListen})
	}
	a.startListening()
}

// startListening records anew, or stops the recording under way.
func (a *app) startListening() {
	l := &a.listen
	if l.busy() {
		l.cancel()
		l.gen++
		l.phase, l.cancel = listenIdle, nil
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.gen++
	gen := l.gen
	l.phase, l.started, l.cancel = listenRecording, time.Now(), cancel
	l.match, l.tracks, l.exact, l.err = nil, nil, false, ""
	l.level = new(atomic.Uint32)
	meter := l.level
	src := shazam.System
	if l.source == 1 {
		src = shazam.Microphone
	}
	go func() {
		level := func(v float32) { meter.Store(math.Float32bits(v)) }
		recorded := func() {
			a.post(func() {
				if l.gen == gen && l.phase == listenRecording {
					l.phase = listenMatching
				}
			})
		}
		h := recognize(ctx, src, level, recorded)
		a.post(func() { a.heard(gen, src, h) })
	}()
}

// heard shows what recognition gen came to, unless another took its place.
func (a *app) heard(gen int, src shazam.Source, h heard) {
	l := &a.listen
	if gen != l.gen {
		return
	}
	if l.cancel != nil {
		l.cancel()
	}
	l.phase, l.cancel = listenDone, nil
	switch {
	case h.err != nil:
		log.Printf("listen: %v", h.err)
	case h.match != nil:
		log.Printf("listen: %q by %q, %d on Spotify", h.match.Title, h.match.Artist, len(h.tracks))
	}
	l.match = h.match
	if h.match != nil {
		l.tracks = rankMatches(h.match, h.tracks)
		l.exact = len(l.tracks) > 0 && matchScore(h.match, &l.tracks[0]) >= exactScore
		if h.err != nil {
			l.err = l10n.T("在 Spotify 上查找失败，请稍后再试")
		}
		return
	}
	l.err = listenError(h.err, src)
}

// listenError is what the page says of err, recognizing from src.
func listenError(err error, src shazam.Source) string {
	var busy *shazam.BusyError
	switch {
	case errors.Is(err, shazam.ErrNoMatch):
		return l10n.T("没有识别出这首歌，换一段再试试")
	case errors.Is(err, errSilent) && src == shazam.Microphone:
		return l10n.T("没有听到声音，请检查麦克风是否打开、是否允许使用")
	case errors.Is(err, errSilent):
		return l10n.T("没有听到声音，请先在其他应用里播放音乐")
	case errors.Is(err, shazam.ErrNoDevice) && src == shazam.Microphone:
		return l10n.T("没有找到麦克风")
	case errors.Is(err, shazam.ErrNoDevice):
		return l10n.T("没有找到播放设备")
	case errors.Is(err, shazam.ErrNoRecording):
		return l10n.T("这个系统暂不支持录音")
	case errors.Is(err, errRecording):
		return l10n.T("录音失败，请检查声音设备后再试")
	case errors.As(err, &busy):
		return l10n.T("Shazam 暂时繁忙，请稍后再试")
	}
	return l10n.T("识别失败，请检查网络后再试")
}

// exactScore is the score of a track whose title and artist are the
// match's.
const exactScore = 7

// rankMatches orders Spotify's tracks by how surely each is the song
// Shazam named, keeping Spotify's order among the equally sure, and leaves
// out those that share nothing with it.
func rankMatches(m *shazam.Match, tracks []spotify.Track) []spotify.Track {
	type scored struct {
		t     spotify.Track
		score int
	}
	var out []scored
	for _, t := range tracks {
		if s := matchScore(m, &t); s > 0 {
			out = append(out, scored{t, s})
		}
	}
	slices.SortStableFunc(out, func(x, y scored) int { return y.score - x.score })
	ranked := make([]spotify.Track, len(out))
	for i := range out {
		ranked[i] = out[i].t
	}
	return ranked
}

// matchScore is how surely t is the song of m: its title the same, 4, or
// one holding the other, 2; an artist of it among m's, 3; the same album,
// 3 too, as the same title on the same album is the same song whatever
// name the artist goes by; and Spotify not playing it, less 5.
func matchScore(m *shazam.Match, t *spotify.Track) int {
	score := 0
	title, name := songTitle(m.Title), songTitle(t.Name)
	switch {
	case title == "" || name == "":
	case title == name:
		score += 4
	case strings.Contains(title, name) || strings.Contains(name, title):
		score += 2
	}
	credits := fold(m.Artist)
	for _, ar := range t.Artists {
		if n := fold(ar.Name); n != "" && strings.Contains(credits, n) {
			score += 3
			break
		}
	}
	if m.Album != "" && songTitle(m.Album) == songTitle(t.Album.Name) {
		score += 3
	}
	if score > 0 && t.Unplayable {
		score -= 5
	}
	return score
}

// songTitle is a title without what versions of a song add to it: what is
// in brackets, as "(feat. X)" or "[Live]", and what follows " - ", as
// " - Remastered 2011".
func songTitle(s string) string {
	if i := strings.Index(s, " - "); i > 0 {
		s = s[:i]
	}
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '(', '[', '（', '【':
			depth++
		case ')', ']', '）', '】':
			depth = max(0, depth-1)
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return fold(b.String())
}

// fold is s in lower case with only its letters and digits, so names
// compare whatever their spacing and punctuation.
func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// leadArtist is the first of the artists Shazam credits together, as "A
// & B" or "A feat. B": a search for all of them finds less.
func leadArtist(credits string) string {
	cut := len(credits)
	for _, sep := range []string{" & ", ", ", " feat. ", " Feat. ", " ft. ", " x ", " X ", "、"} {
		if i := strings.Index(credits, sep); i > 0 {
			cut = min(cut, i)
		}
	}
	return strings.TrimSpace(credits[:cut])
}
