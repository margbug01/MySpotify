package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// Recently played: the songs Vinyl played, which it keeps itself, as
// Spotify hears nothing of them, and what the listener played in Spotify's
// own apps.

// maxPlayed is how many songs Vinyl keeps of those it played.
const maxPlayed = 100

// recentlyPlayed loads what the listener played in Spotify's apps; tests
// replace it.
var recentlyPlayed = spotify.RecentlyPlayed

// maxPlayedFrom is how many lists, artists and podcasts Vinyl keeps of
// those it played from.
const maxPlayedFrom = 20

// played.json keeps the songs Vinyl played, played-from.json what it
// played them from.
func playedPath(name string) (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// loadPlayed reads the songs Vinyl played, and what it played them from,
// as last kept.
func loadPlayed() (played []spotify.Track, from []spotify.HomeItem) {
	for name, v := range map[string]any{"played.json": &played, "played-from.json": &from} {
		if path, err := playedPath(name); err == nil {
			if b, err := os.ReadFile(path); err == nil {
				json.Unmarshal(b, v)
			}
		}
	}
	return played, from
}

// keepPlayed writes v down as name, unless in the scenes and tests, which
// keep the listener's as it was.
func (a *app) keepPlayed(name string, v any) {
	if a.settings.path == "" {
		return
	}
	b, _ := json.Marshal(v)
	go func() {
		path, err := playedPath(name)
		if err == nil {
			err = os.WriteFile(path, b, 0o600)
		}
		if err != nil {
			log.Printf("%s: %v", name, err)
		}
	}()
}

// notePlayed puts the song playing first among those played, once it
// plays, and what the queue was played from first among those: as the
// player says something changed.
func (a *app) notePlayed() {
	tr := a.pl.Current()
	if tr == nil || !a.pl.Playing() || !a.pl.Ready() {
		return
	}
	a.notePlayedFrom()
	// Again if Connect named its artist since.
	if len(a.played) > 0 && a.played[0].ID == tr.ID && a.played[0].ArtistNames() == tr.ArtistNames() {
		return
	}
	t := *tr
	t.UID, t.Queued = "", false // its place in a playlist or the queue, not here
	played := slices.DeleteFunc(slices.Clone(a.played), func(p spotify.Track) bool { return p.ID == t.ID })
	a.played = append([]spotify.Track{t}, played[:min(len(played), maxPlayed-1)]...)
	a.keepPlayed("played.json", a.played)
}

// queued is what the queue was played from, until a song of it plays:
// the queue's first song and its length tell it again.
type queued struct {
	from  spotify.HomeItem
	first string
	n     int
}

// playSource records where the queue started, including the playlist's
// filter and sort or the size of a day's history when it was played.
type playSource struct {
	id         string
	filter     string
	sort       sortKey
	desc       bool
	tracks     map[string]bool
	day        time.Time
	dayLen     int
	unassigned bool
}

func (a *app) setPlaySource(id string, tracks []spotify.Track, filter string, sort sortKey, desc bool) {
	id = spotify.NormalizeSourceID(id)
	if id == "" {
		a.playSource = playSource{}
		return
	}
	a.playSource = playSource{
		id:     id,
		filter: strings.TrimSpace(filter),
		sort:   sort,
		desc:   desc,
		tracks: trackIDs(tracks),
	}
}

// Spotify may return the requested song or its playable replacement.
func trackIDs(tracks []spotify.Track) map[string]bool {
	set := make(map[string]bool, len(tracks))
	for _, t := range tracks {
		if t.ID != "" {
			set[t.ID] = true
		}
		if t.LinkedFrom != "" {
			set[t.LinkedFrom] = true
		}
	}
	return set
}

// activeSourceID returns the URI of the collection currently active in the
// player, or "" when playback stopped, moved to a radio, or switched away.
func (a *app) activeSourceID() string {
	if a.playSource.id == "" || a.pl.Current() == nil || a.pl.Radio() != "" {
		return ""
	}
	if a.playSource.tracks != nil {
		cur := a.pl.Current()
		if !a.playSource.tracks[cur.ID] && (cur.LinkedFrom == "" || !a.playSource.tracks[cur.LinkedFrom]) {
			return ""
		}
	}
	return a.playSource.id
}

// sourcePlayback reports whether id is the active playback source and whether
// it is currently playing (rather than paused).
func (a *app) sourcePlayback(id string) (ours, playing bool) {
	id = spotify.NormalizeSourceID(id)
	if id == "" || a.activeSourceID() != id {
		return false, false
	}
	return true, a.pl.Playing()
}

// playlistViewPlayback reports whether the playlist view's current filter and
// sort match the active playback source.
func (a *app) playlistViewPlayback(id string) (ours, playing bool) {
	ours, playing = a.sourcePlayback(id)
	if !ours {
		return false, false
	}
	if strings.TrimSpace(a.plFilter) != a.playSource.filter || a.plSort != a.playSource.sort || a.plDesc != a.playSource.desc {
		return false, false
	}
	return true, playing
}

// itemPlayback reports whether a Home item is the active playback source and
// whether it is playing.
func (a *app) itemPlayback(it *spotify.HomeItem) (ours, playing bool) {
	if it.Episode != nil {
		cur := a.pl.Current()
		if cur != nil && cur.ID == it.Episode.ID {
			return true, a.pl.Playing()
		}
		return false, false
	}
	id := it.ID()
	if it.Artist != nil && id != "" {
		id = artistURI(id)
	}
	return a.sourcePlayback(id)
}

// connectContextURI returns id when it names a Spotify Connect playback context
// (artist, album, or playlist), or "" for anonymous track pages.
func connectContextURI(id string) string {
	switch {
	case strings.HasPrefix(id, "spotify:artist:"),
		strings.HasPrefix(id, "spotify:album:"),
		strings.HasPrefix(id, "spotify:playlist:"):
		return id
	}
	return ""
}

// A day's queue is anonymous to Connect. Keep repeats, skipping rows
// without a playable ID. A negative row means Play All.
func (a *app) playDay(tracks []spotify.Track, row int) {
	queue := make([]spotify.Track, 0, len(tracks))
	start := -1
	for i, tr := range tracks {
		if tr.ID == "" || !tr.Playable() {
			continue
		}
		if i == row {
			start = len(queue)
		}
		queue = append(queue, tr)
	}
	selection := "track"
	if row < 0 && len(queue) > 0 {
		start, selection = a.playStart(queue), "collection"
	}
	if start >= 0 {
		a.playContext("", queue, start, spotify.HomeItem{}, "history", selection)
	}
}

// playFrom plays tracks from start, as from, a list, an artist or a
// podcast: once a song of them plays, from goes first among what was
// played lately, which Spotify hears nothing of.
func (a *app) playFrom(from spotify.HomeItem, tracks []spotify.Track, start int) {
	a.playFromContext(from, itemContextURI(from), tracks, start, "collection")
}

func itemContextURI(from spotify.HomeItem) string {
	id := from.ID()
	if from.Artist != nil && id != "" {
		id = artistURI(id)
	}
	return connectContextURI(id)
}

func (a *app) playFromContext(from spotify.HomeItem, contextURI string, tracks []spotify.Track, start int, selection string) {
	if !a.playContext(contextURI, tracks, start, from, "", selection) {
		return
	}
	a.queuedFrom = nil
	if id := from.ID(); id != "" && len(tracks) > 0 {
		if from.List != nil {
			// Its songs are the queue's, not to keep twice.
			pl := *from.List
			pl.Tracks, pl.Preview = nil, nil
			from.List = &pl
		}
		a.queuedFrom = &queued{from, tracks[0].ID, len(tracks)}
		if from.Artist != nil {
			id = artistURI(id)
		}
		a.setPlaySource(id, tracks, "", sortNone, false)
	}
}

// playPlaylistFrom plays tracks from pl and records the page's active filter
// and sort with the playback source.
func (a *app) playPlaylistFrom(pl *spotify.Playlist, tracks []spotify.Track, start int) {
	a.playPlaylistSelection(pl, tracks, start, "collection")
}

func (a *app) playPlaylistSelection(pl *spotify.Playlist, tracks []spotify.Track, start int, selection string) {
	filter := strings.TrimSpace(a.plFilter)
	ctxURI := ""
	if filter == "" && a.plSort == sortNone {
		ctxURI = connectContextURI(pl.ID)
	}
	a.playFromContext(spotify.HomeItem{List: pl}, ctxURI, tracks, start, selection)
	if a.playSource.id == spotify.NormalizeSourceID(pl.ID) {
		a.playSource.filter = filter
		a.playSource.sort = a.plSort
		a.playSource.desc = a.plDesc
	}
}

// notePlayedFrom puts what the queue playing was played from first among
// those: once, and only if the queue is still that one.
func (a *app) notePlayedFrom() {
	q := a.queuedFrom
	if q == nil {
		return
	}
	a.queuedFrom = nil
	if queue := a.pl.Queue(); len(queue) != q.n || queue[0].ID != q.first {
		return
	}
	id := q.from.ID()
	rest := slices.DeleteFunc(slices.Clone(a.playedFrom), func(it spotify.HomeItem) bool { return it.ID() == id })
	a.playedFrom = append([]spotify.HomeItem{q.from}, rest[:min(len(rest), maxPlayedFrom-1)]...)
	a.keepPlayed("played-from.json", a.playedFrom)
}

// routeItem is what the page shows the songs of, to play them from: a
// list or an artist, or nothing.
func (a *app) routeItem() spotify.HomeItem {
	switch a.route.page {
	case pagePlaylist:
		if pl := a.playlists[a.route.playlist]; pl != nil {
			return spotify.HomeItem{List: pl}
		}
	case pageArtist:
		if pg := a.artists[a.route.artist]; pg != nil {
			return spotify.HomeItem{Artist: &pg.ArtistCard}
		}
	}
	return spotify.HomeItem{}
}

// loadRecent loads what the listener played in Spotify's apps.
func (a *app) loadRecent() {
	if a.profile == nil || a.recentLoading {
		return
	}
	a.recentLoading = true
	user := a.profile.UserID
	go func() {
		lists, artists, err := recentlyPlayed(user)
		a.post(func() {
			a.recentLoading = false
			if err != nil {
				log.Printf("recently played: %v", err)
				return
			}
			a.recentLists, a.recentArtists = lists, artists
		})
	}()
}

// recentPage lists the songs Vinyl played, the latest first, under what
// the listener played in Spotify's apps.
func (a *app) recentPage(c *ui.Context) {
	elsewhere := len(a.recentLists) > 0 || len(a.recentArtists) > 0
	title := func(c *ui.Context, s string) {
		ui.Text(c, s).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(4, 0, 14, 0)
	}
	header := func(c *ui.Context) {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Children(func() { a.heading(c, l10n.T("最近播放"), "") })
			p := a.pal
			if pillButton(c.Key("stats"), nil, l10n.T("听歌统计"), p.hover.Over(p.bg), p.text).Margin(0, 0, 18, 0).Clicked() {
				a.goTo(route{page: pageStats})
			}
		})
		if !elsewhere {
			return
		}
		ui.Column(c).PaddingX(12).Margin(0, 0, 8, 0).Children(func() {
			title(c, l10n.T("在 Spotify 其他应用里"))
			if lists := a.recentLists; len(lists) > 0 {
				cols := a.columns(c, 150)
				ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
					for i := range lists[:min(len(lists), cols)] {
						a.playlistCard(c.Key(lists[i].ID), &lists[i])
					}
				})
			}
			if len(a.recentArtists) > 0 {
				ui.Box(c).Height(24)
				a.artistRow(c, a.recentArtists)
			}
			ui.Box(c).Height(16)
			title(c, fmt.Sprintf(l10n.T("在%s里"), appName))
		})
	}
	if len(a.played) == 0 {
		top, bottom := a.insets(c)
		ui.Column(c).Grow(1).Padding(top+pageGap, pagePad, bottom, pagePad).Children(func() {
			header(c)
			a.centered(c, fmt.Sprintf(l10n.T("本机最近播放说明"), appName), nil)
		})
		return
	}
	a.trackRows(c, a.played, true, header, nil, nil)
}
