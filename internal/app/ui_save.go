package app

import (
	"slices"
	"strings"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// followPlaylist keeps a playlist in the listener's library or not; tests
// replace it. Albums and podcasts go through saveToLibrary.
var followPlaylist = spotify.FollowPlaylist

// libraryEvent names the change requested by a heart, save or follow button.
func libraryEvent(adding bool, added, removed string) string {
	if adding {
		return added
	}
	return removed
}

// isSaved reports whether the listener keeps the album, playlist or
// podcast id in their library, as the sidebar lists it.
func (a *app) isSaved(id string) bool {
	return slices.ContainsFunc(a.saved, func(p spotify.Playlist) bool { return p.ID == id })
}

// toggleSaved keeps pl in the listener's library, or takes it out: at once
// in the sidebar, then with Spotify, which may refuse: it goes back then.
func (a *app) toggleSaved(pl *spotify.Playlist) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	save := !a.isSaved(pl.ID)
	uri, user := pl.ID, a.profile.UserID
	kept := *pl
	kept.Tracks = nil
	if save {
		a.saved = append([]spotify.Playlist{kept}, a.saved...)
	} else {
		a.saved = slices.DeleteFunc(slices.Clone(a.saved), func(p spotify.Playlist) bool { return p.ID == uri })
	}
	playlist := strings.HasPrefix(uri, "spotify:playlist:")
	var note actionNote
	switch {
	case playlist:
		note = a.newAction(libraryEvent(save, "playlist_saved", "playlist_unsaved"), uri, kept.Name)
	case strings.HasPrefix(uri, "spotify:album:"):
		note = a.newAction(libraryEvent(save, "album_saved", "album_unsaved"), uri, kept.Name)
	}
	follow, send := followPlaylist, saveToLibrary
	go func() {
		var err error
		if playlist {
			err = follow(user, uri, save)
		} else {
			err = send(uri, save)
		}
		note.record(err)
		a.post(func() {
			if err != nil {
				if save {
					a.saved = slices.DeleteFunc(slices.Clone(a.saved), func(p spotify.Playlist) bool { return p.ID == uri })
				} else if !a.isSaved(uri) {
					a.saved = append([]spotify.Playlist{kept}, a.saved...)
				}
				a.toast = l10n.T("操作失败，请稍后再试")
				return
			}
			if save {
				a.toast = l10n.T("已收藏")
			} else {
				a.toast = l10n.T("已取消收藏")
			}
		})
	}()
}
