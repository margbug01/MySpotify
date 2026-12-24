package app

import (
	"crypto/rand"
	"strings"
	"time"

	"vinyl/internal/spotify"
)

// A selection describes the first start in a listening record. The same
// song can play on repeat or be sought back to the start without splitting it.
type playOrigin struct {
	SourceType    string `json:"source_type,omitempty"`
	SourceID      string `json:"source_id,omitempty"`
	SourceName    string `json:"source_name,omitempty"`
	IsOwnPlaylist *bool  `json:"is_own_playlist,omitempty"`
	Selection     string `json:"selection_type,omitempty"`
}

type playRequest struct {
	TrackID string
	playOrigin
}

func (a *app) originOf(from spotify.HomeItem, id string) playOrigin {
	o := playOrigin{SourceID: spotify.NormalizeSourceID(id)}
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
		return playOrigin{}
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
	a.pendingPlay = &playRequest{TrackID: libraryID(&tracks[start]), playOrigin: o}
}

func (p *playRequest) matches(tr *spotify.Track) bool {
	return p != nil && p.TrackID != "" && (p.TrackID == tr.ID || p.TrackID == tr.LinkedFrom)
}

// Stop the old clock at the change of output, so waiting for a licence
// doesn't add listening time to either song.
func (a *app) trackCued(tr spotify.Track, automatic bool) {
	if automatic {
		o := playOrigin{Selection: "auto"}
		// These local queues have no Spotify context URI.
		switch old := a.hear.note.SourceType; old {
		case "daily", "recent", "history":
			o.SourceType = old
		}
		a.pendingPlay = &playRequest{TrackID: libraryID(&tr), playOrigin: o}
	} else if !a.pendingPlay.matches(&tr) {
		a.pendingPlay = nil
	}
	a.listenAt(time.Now(), &tr, false)
}

func (a *app) listenAt(now time.Time, tr *spotify.Track, sounding bool) {
	if a.hear.note.expired() {
		a.hear = hearing{}
	}
	if n, ok := a.hear.hear(now, tr, sounding); ok {
		a.notePlay(n)
	}
	if !sounding || tr == nil || tr.Episode {
		return
	}
	n := &a.hear.note
	var o playOrigin
	if a.pendingPlay.matches(tr) {
		o, a.pendingPlay = a.pendingPlay.playOrigin, nil
	}
	if n.ID != "" {
		return
	}
	n.ID = rand.Text()
	if h := a.playHistory(); h != nil {
		n.logStamp = h.stamp()
	}
	if a.profile != nil {
		n.Account = a.profile.UserID
	}
	if o.Selection == "" {
		o.Selection = "unknown"
	}
	switch {
	case tr.Queued && o.Selection != "track":
		o = playOrigin{SourceType: "queue", Selection: o.Selection}
	case a.pl.Radio() != "" && (o.SourceType == "" || o.Selection == "auto" || o.SourceType == "radio"):
		id, label, _ := strings.Cut(strings.TrimPrefix(a.pl.Radio(), "radio:"), "#")
		o = playOrigin{SourceType: "radio", SourceID: id, SourceName: label, Selection: o.Selection}
	case o.SourceType == "":
		src := a.originOf(spotify.HomeItem{}, a.activeSourceID())
		src.Selection = o.Selection
		o = src
	}
	if o.SourceType == "" {
		o.SourceType = "unknown"
	}
	n.playOrigin = o
}
