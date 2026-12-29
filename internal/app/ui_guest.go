package app

import (
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// Signed out, the pages are the visitor's pages: browsing, search and the
// public lists all work, and nothing plays. Spotify plays nothing to an
// anonymous identity, so a play button asks for a sign-in instead of
// failing at the CDN a moment later, out of sight.
//
// Every play goes through these, so that one rule holds everywhere.

// playQueue plays tracks from start, or asks for a sign-in first if nobody
// is signed in. It reports whether it played.
func (a *app) playQueue(tracks []spotify.Track, start int) bool {
	return a.playContext("", tracks, start, spotify.HomeItem{}, "", "track")
}

// playContext plays tracks from start, sending contextURI to Connect when non-empty.
func (a *app) playContext(contextURI string, tracks []spotify.Track, start int, from spotify.HomeItem, kind, selection string) bool {
	if !a.canPlay() {
		return false
	}
	oldSource, oldFrom := a.playSource, a.queuedFrom
	a.playSource = playSource{}
	// Only queues built from history belong to this listener. The visible
	// page alone doesn't identify the source of a playback command.
	historyQueue := kind == "history"
	if kind == "" && from.ID() == "" && selection == "track" {
		// These pages share the same song rows but have no collection URI.
		switch a.route.page {
		case pageSearch:
			kind = "search"
		case pageDaily:
			kind = "daily"
		case pageRecent:
			kind = "recent"
		case pageStats:
			kind = "history"
		case pageListen:
			kind = "recognition"
		case pageTrack:
			kind = "track"
		}
	}
	a.expectPlay(tracks, start, from, kind, selection)
	if historyQueue {
		// The ranking belongs to the listener too. Only a day needs row positions.
		a.queuedFrom = nil
		if !a.route.day.IsZero() {
			a.playSource = playSource{day: a.route.day, unassigned: a.route.unassigned, dayLen: len(tracks)}
		}
		if !a.pl.PlayAccountQueue(a.historyAccount(), tracks, start) {
			// A rejected or outstanding command leaves the old queue intact.
			a.playSource, a.queuedFrom = oldSource, oldFrom
			return false
		}
	} else {
		a.pl.PlayContext(contextURI, tracks, start)
	}
	return true
}

// playRadio plays the radio of name, from tracks, as playQueue does.
func (a *app) playRadio(name string, tracks []spotify.Track) bool {
	if !a.canPlay() {
		return false
	}
	a.playSource = playSource{}
	a.expectPlay(tracks, 0, spotify.HomeItem{}, "radio", "collection")
	a.pl.PlayRadio(name, tracks, a.radioFeed())
	return true
}

// askSignIn asks the listener to sign in, as the play buttons do signed
// out. Tests replace it, as the login window wants one; it is set in init,
// as the way in runs back through the pages that play.
var askSignIn func(*app)

func init() { askSignIn = signInForPlayback }

func signInForPlayback(a *app) {
	a.toast = l10n.T("登录 Spotify 就能听歌，免费账号也能完整播放")
	a.openLogin()
}

// canPlay reports whether anyone is signed in to play for, asking for a
// sign-in if not.
func (a *app) canPlay() bool {
	if a.profile != nil {
		return true
	}
	askSignIn(a)
	return false
}
