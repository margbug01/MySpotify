package app

import (
	"crypto/rand"
	"strings"
	"time"

	"vinyl/internal/history"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

type playRequest struct {
	TrackID, LinkedFrom string
	skip                *connectSkip    // original entry, even before the cluster supplies a UID
	tracks              map[string]bool // only for local lists without a Spotify context URI
	history.Origin
}

func (a *app) originOf(from spotify.HomeItem, id string) history.Origin {
	o := history.Origin{SourceID: spotify.NormalizeSourceID(id)}
	switch {
	case o.SourceID == spotify.LikedURI:
		o.SourceType = "liked"
	case strings.HasPrefix(id, "spotify:artist:") || from.Artist != nil:
		o.SourceType, o.SourceID = "artist", artistURI(id)
		if from.Artist != nil {
			o.SourceName = from.Artist.Name
		} else if pg := a.artists[o.SourceID]; pg != nil {
			o.SourceName = pg.Name
		}
		return o
	case strings.HasPrefix(id, "spotify:album:"):
		o.SourceType = "album"
	case strings.HasPrefix(id, "spotify:playlist:") || from.List != nil:
		o.SourceType = "playlist"
	default:
		return history.Origin{}
	}
	pl := from.List
	if pl == nil {
		pl = a.playlists[o.SourceID]
	}
	if own := a.editable(o.SourceID); own != nil {
		pl = own
		o.IsOwnPlaylist = new(true)
	}
	if pl != nil {
		o.SourceName = pl.Name
		if o.SourceType == "playlist" && o.IsOwnPlaylist == nil && pl.Owner != "" && a.profile != nil {
			o.IsOwnPlaylist = new(pl.Owner == a.profile.UserID)
		}
	}
	return o
}

// expectPlay remembers a choice, never a play: Connect may refuse it,
// another device may take over, or loading may skip the requested song.
func (a *app) expectPlay(tracks []spotify.Track, start int, from spotify.HomeItem, kind, selection string) {
	a.pendingPlay = nil
	if start < 0 || start >= len(tracks) || tracks[start].Episode || a.isRemote() {
		return
	}
	o := a.originOf(from, from.ID())
	if kind != "" {
		o.SourceType = kind
	}
	o.Selection = selection
	tr := tracks[start]
	a.pendingPlay = &playRequest{TrackID: tr.ID, LinkedFrom: tr.LinkedFrom, Origin: o}
	switch kind {
	case "daily", "recent", "history":
		a.pendingPlay.tracks = trackIDs(tracks)
	}
}

func (p *playRequest) matches(tr *spotify.Track) bool {
	if p == nil {
		return false
	}
	matches := func(id string) bool { return id != "" && (id == tr.ID || id == tr.LinkedFrom) }
	return matches(p.TrackID) || matches(p.LinkedFrom)
}

// A new cue ends the previous play even if the queue repeats a URI.
// The next clock starts only when the output actually plays.
func (a *app) trackCued(tr spotify.Track, automatic bool) {
	a.pl.FlushSound()
	now := time.Now()
	if automatic {
		o := history.Origin{Selection: "auto"}
		n := &a.hear.note
		if n.ID != "" && n.Track.ID == tr.ID && !n.Expired() && n.Account == a.historyAccount() &&
			(a.pl.Repeat() == player.RepeatOne || a.pl.Repeat() == player.RepeatAll && len(a.pl.Queue()) == 1) {
			o = n.Origin
			o.Selection, o.RepeatOf = "repeat", n.ID
		}
		a.pendingPlay = &playRequest{TrackID: tr.ID, LinkedFrom: tr.LinkedFrom, Origin: o}
	} else if !a.pendingPlay.matches(&tr) || a.pendingPlay.skip != nil {
		a.pendingPlay = nil
	}
	if n, ok := a.hear.hear(now, nil, false); ok {
		a.notePlay(n)
	}
	a.listenAt(now, &tr, false)
}

func (a *app) finishPlay() {
	if a.pl != nil {
		a.pl.FlushSound()
	}
	now := time.Now()
	a.fadeChanged(now, false, true)
	a.pendingPlay = nil
	a.listenAt(now, nil, false)
}

func (a *app) listenAt(now time.Time, tr *spotify.Track, sounding bool) {
	var stamp history.Stamp
	if h := a.playHistory(); h != nil {
		stamp = h.Stamp()
	}
	cut := stamp.ClearedAt()
	if now.Before(cut) {
		// Of the edges queued before clear, only whether sound was
		// running at the cutoff can affect the next listen.
		if a.hear.note.At.After(cut) {
			return
		}
		a.hear = hearing{}
		if !sounding {
			return
		}
		now = cut
	} else if prev := a.hear; prev.note.ID != "" && prev.note.Stamp != stamp {
		a.hear = hearing{}
		if !prev.since.IsZero() && prev.note.Account == a.historyAccount() {
			a.listenStamped(cut, &prev.note.Track, true, stamp)
		}
	}
	a.listenStamped(now, tr, sounding, stamp)
}

func (a *app) listenStamped(now time.Time, tr *spotify.Track, sounding bool, stamp history.Stamp) {
	if n, ok := a.hear.hear(now, tr, sounding); ok {
		a.notePlay(n)
	}
	if tr == nil || tr.Episode {
		a.hear.list = nil
		return
	}
	var o history.Origin
	if p := a.pendingPlay; p.matches(tr) && p.skip == nil && a.hear.note.ID == "" {
		// The queue takes over at cue, even if its first song never
		// sounds. Jumps inside that queue keep the list it came from.
		if p.tracks != nil {
			a.hear.list = p
		} else if p.Selection != "auto" && p.Selection != "repeat" && p.SourceType != "queue" {
			a.hear.list = nil
		}
		if sounding {
			o, a.pendingPlay = p.Origin, nil
		}
	}
	n := &a.hear.note
	if !sounding || n.ID != "" {
		return
	}
	n.ID = rand.Text()
	n.Stamp = stamp
	n.Account = a.historyAccount()
	if o.Selection == "" {
		o.Selection = "unknown"
	}
	switch {
	case o.Selection == "repeat":
		// Keep the source of this exact playback, including a queued song.
	case tr.Queued && o.Selection != "track":
		o = history.Origin{SourceType: "queue", Selection: o.Selection}
	case a.pl.Radio() != "" && (o.SourceType == "" || o.Selection == "auto" || o.SourceType == "radio"):
		id, label, _ := strings.Cut(strings.TrimPrefix(a.pl.Radio(), "radio:"), "#")
		o = history.Origin{SourceType: "radio", SourceID: id, SourceName: label, Selection: o.Selection}
	case o.SourceType == "":
		src := a.originOf(spotify.HomeItem{}, a.activeSourceID())
		if list := a.hear.list; src.SourceType == "" && list != nil && (list.tracks[tr.ID] || list.tracks[tr.LinkedFrom]) {
			src.SourceType = list.SourceType
		}
		src.Selection = o.Selection
		o = src
	}
	if o.SourceType == "" {
		o.SourceType = "unknown"
	}
	n.Origin = o
}
