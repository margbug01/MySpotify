package mobile

import (
	"encoding/json"
	"errors"
	"hash/fnv"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/spotify"
)

// Play plays tracks, JSON of []spotify.Track as the catalogue gives them,
// from start.
func Play(tracks string, start int) error {
	list, err := trackList(tracks)
	if err != nil {
		return err
	}
	loop.do(func() { pl.PlayQueue(list, start) })
	return nil
}

func trackList(s string) ([]spotify.Track, error) {
	var list []spotify.Track
	return list, json.Unmarshal([]byte(s), &list)
}

func oneTrack(s string) (spotify.Track, error) {
	var t spotify.Track
	return t, json.Unmarshal([]byte(s), &t)
}

// PlayNext has track, spotify.Track's JSON, play after the one playing.
func PlayNext(track string) error {
	t, err := oneTrack(track)
	if err == nil {
		loop.do(func() { pl.PlayNext(t) })
	}
	return err
}

// AddToQueue has track, spotify.Track's JSON, play at the end of the queue.
func AddToQueue(track string) error {
	t, err := oneTrack(track)
	if err == nil {
		loop.do(func() { pl.AddToQueue(t) })
	}
	return err
}

// SetPlaying plays or pauses: a pause asked for while paused does nothing,
// as a play while playing does, which a toggle would not.
func SetPlaying(on bool) {
	loop.do(func() { pl.SetPlaying(on) })
}

// WidgetCommand checks the target on the player loop. A stale remote tap must
// never fall through to the local queue, even while Connect is reconnecting.
func WidgetCommand(deviceID, action string) {
	loop.do(func() {
		if pl.Current() == nil || signedIn() == "" {
			return
		}
		if deviceID != "" {
			s := phone.current
			if !s.IsRemoteActive() || s.Cluster.Active != deviceID || connecting() {
				return
			}
			switch action {
			case "toggle", "skip_next", "skip_prev":
				phone.controller.Control(action, nil)
			}
			return
		}
		if remote() || pl.MirroredQueue() {
			return
		}
		switch action {
		case "toggle":
			pl.TogglePlay()
		case "skip_next":
			pl.Next()
		case "skip_prev":
			pl.Prev()
		}
	})
}

func TogglePlay()       { loop.do(func() { pl.TogglePlay() }) }
func Next()             { loop.do(func() { pl.Next() }) }
func Prev()             { loop.do(func() { pl.Prev() }) }
func Seek(ms int64)     { loop.do(func() { pl.Seek(time.Duration(ms) * time.Millisecond) }) }
func ToggleShuffle()    { loop.do(func() { pl.ToggleShuffle() }) }
func CycleRepeat()      { loop.do(func() { pl.CycleRepeat() }) }
func EndRadio()         { loop.do(func() { pl.EndRadio() }) }
func State() (s string) { loop.do(func() { s = state() }); return }

// Release pauses and lets go of the page that plays, as the app's playback
// service, which keeps the page, ends.
func Release() {
	loop.do(func() {
		if !remote() {
			pl.Release()
		}
	})
}

// JumpTo plays the track at k in the queue's play order, as Queue lists it.
func JumpTo(k int) {
	loop.do(func() {
		if order, _ := pl.PlayOrder(); k >= 0 && k < len(order) {
			pl.Jump(order[k])
		}
	})
}

// StartRadio plays Spotify's radio of uri, a song's or an artist's, named
// label, from the song playing if it is the radio's; it goes on with songs
// like the last one queued as it nears its end.
func StartRadio(uri, label string) error {
	tracks, err := spotify.RadioTracks(uri)
	if err != nil {
		return err
	}
	if len(tracks) == 0 {
		return errors.New("no radio")
	}
	name := "radio:" + uri + "#" + label
	loop.do(func() {
		if cur := pl.Current(); cur != nil && cur.URI() == uri {
			pl.RadioFrom(name, tracks, radioFeed)
		} else {
			pl.PlayRadio(name, tracks, radioFeed)
		}
	})
	return nil
}

// radioFeed gives a radio more songs, like the last one queued: on the
// loop, none if it cannot.
func radioFeed(got func([]spotify.Track)) {
	q := pl.Queue()
	if len(q) == 0 {
		got(nil)
		return
	}
	seed := q[len(q)-1].URI()
	go func() {
		tracks, _ := spotify.RadioTracks(seed)
		loop.post(func() { got(tracks) })
	}()
}

// playback is what the app shows of what plays.
type playback struct {
	SleepSeconds int64  `json:"sleepSeconds"`
	Remote       bool   `json:"remote"`
	Device       string `json:"device"`
	DeviceID     string `json:"deviceId,omitempty"`
	ClusterKnown bool   `json:"clusterKnown,omitempty"`
	// Connecting is only for playback elsewhere: what plays here needs no link.
	Connecting  bool           `json:"connecting"`
	Track       *spotify.Track `json:"track"`
	HasVideo    bool           `json:"hasVideo"`
	VideoOn     bool           `json:"videoOn"`
	ShowsVideo  bool           `json:"showsVideo"`
	VideoLead   int64          `json:"videoLeadMs"`
	VideoFailed bool           `json:"videoFailed"`
	Playing     bool           `json:"playing"`
	Loading     bool           `json:"loading"`
	Position    int64          `json:"positionMs"`
	Duration    int64          `json:"durationMs"`
	Err         string         `json:"error"`
	Shuffle     bool           `json:"shuffle"`
	Repeat      int            `json:"repeat"` // 0 off, 1 the queue, 2 the track
	Rate        float64        `json:"rate"`   // the speed a podcast plays at
	Radio       string         `json:"radio"`  // the name of the radio playing, "" for none
	At          int            `json:"at"`     // where in the play order the track is
	Count       int            `json:"count"`
	// QueueKey changes as the queue or its order does: Queue has it then.
	QueueKey string `json:"queueKey"`
	// Lyrics says the track's lyrics are in, or that it has none: Lyrics
	// has them.
	Lyrics bool `json:"lyrics"`
}

// state is playback as JSON. It runs on the loop.
func state() string {
	order, at := pl.PlayOrder()
	_, lyricsIn := pl.Lyrics()
	radio := ""
	if name := pl.Radio(); name != "" {
		_, radio, _ = strings.Cut(name, "#")
	}
	away := remote()
	message := pl.Err()
	if pl.VideoUnavailable() {
		// A one-time notice on the phones. The song itself is playing.
		message = ""
	}
	var deviceID string
	if s := phone.current; s.IsRemoteActive() {
		deviceID = s.Cluster.Active
	}
	b, _ := json.Marshal(playback{
		SleepSeconds: sleepSeconds(),
		Remote:       away, Device: activeDevice(), Connecting: away && connecting(),
		DeviceID: deviceID, ClusterKnown: phone.current != nil && phone.current.Cluster.Devices != nil,
		HasVideo:    !away && pl.HasVideo(),
		VideoOn:     !away && pl.VideoOn(),
		ShowsVideo:  !away && pl.ShowsVideo(),
		VideoLead:   pl.VideoLead().Milliseconds(),
		Track:       pl.Current(),
		Playing:     pl.Playing(),
		Loading:     pl.Loading(),
		Position:    pl.Position().Milliseconds(),
		Duration:    pl.Duration().Milliseconds(),
		Err:         message,
		VideoFailed: !away && pl.VideoUnavailable(),
		Shuffle:     pl.Shuffle(),
		Repeat:      int(pl.Repeat()),
		Rate:        pl.Rate(),
		Radio:       radio,
		At:          at,
		Count:       len(order),
		QueueKey:    queueKey(order),
		Lyrics:      lyricsIn,
	})
	return string(b)
}

// queueKey sums up the tracks in play order. It runs on the loop.
func queueKey(order []int) string {
	h := fnv.New64a()
	q := pl.Queue()
	for _, i := range order {
		h.Write([]byte(q[i].ID))
		h.Write([]byte{0})
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

// Queue returns the tracks in the order they play, and where the one
// playing is in it, as JSON.
func Queue() string {
	var q struct {
		At     int             `json:"at"`
		Tracks []spotify.Track `json:"tracks"`
	}
	loop.do(func() {
		order, at := pl.PlayOrder()
		queue := pl.Queue()
		q.At = at
		q.Tracks = make([]spotify.Track, len(order))
		for k, i := range order {
			q.Tracks[k] = queue[i]
		}
	})
	s, _ := asJSON(q, nil)
	return s
}

// lyricLine is a line of the lyrics, its times in milliseconds.
type lyricLine struct {
	At          int64  `json:"at"`
	End         int64  `json:"end"`
	Text        string `json:"text"`
	Translation string `json:"translation,omitempty"`
}

// Lyrics returns the lyrics of the track playing as JSON: synced says
// their lines have times to follow.
func Lyrics() string {
	var l struct {
		Synced bool        `json:"synced"`
		Lines  []lyricLine `json:"lines"`
	}
	loop.do(func() {
		lines, _ := pl.Lyrics()
		l.Lines = make([]lyricLine, len(lines))
		for i, ln := range lines {
			l.Lines[i] = lyricLine{ln.At.Milliseconds(), ln.End.Milliseconds(), ln.Text, ln.Translation}
		}
		l.Synced = len(lines) > 0 && !lines[0].Unsynced
	})
	s, _ := asJSON(l, nil)
	return s
}
