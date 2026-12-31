package mobile

import (
	"vinyl/internal/spotify"
)

// SetCDNDirect has songs and pictures come past the proxy, straight from
// Spotify's CDNs, while everything else still takes it.
func SetCDNDirect(on bool) { spotify.SetCDNDirect(on) }

// CreatePlaylist makes a playlist of the listener's own named name, and
// returns it as spotify.Playlist's JSON.
func CreatePlaylist(name string) (string, error) {
	user := signedIn()
	if user == "" {
		return "", errNobody
	}
	return asJSON(spotify.CreatePlaylist(user, name))
}

// RenamePlaylist names the listener's playlist uri name.
func RenamePlaylist(uri, name string) error { return spotify.RenamePlaylist(uri, name) }

// DeletePlaylist takes the playlist uri out of the listener's library, as
// Spotify deletes one.
func DeletePlaylist(uri string) error {
	user := signedIn()
	if user == "" {
		return errNobody
	}
	return spotify.DeletePlaylist(user, uri)
}

// RemoveFromPlaylist takes the entry uid, a track's "uid" as Detail lists it,
// out of the listener's playlist uri.
func RemoveFromPlaylist(uri, uid string) error { return spotify.RemoveFromPlaylist(uri, uid) }

// MoveInPlaylist moves one entry after another, or to the top when after is empty.
func MoveInPlaylist(uri, uid, after string) error {
	return spotify.MoveInPlaylist(uri, []string{uid}, after)
}

// PutInPlaylist restores a removed song by track ID, not its expired entry UID.
func PutInPlaylist(uri, id, after string) error {
	return spotify.PutInPlaylist(uri, []string{id}, after)
}

// SetRate plays podcasts at rate times their speed, 1 as they are; songs
// keep theirs.
func SetRate(rate float64) { loop.do(func() { pl.SetRate(rate) }) }

// MoveInQueue moves the track at from in the play order, as Queue lists it,
// to before the one at to. Only those still to come move.
func MoveInQueue(from, to int) {
	loop.do(func() { pl.MoveInQueue([]int{from}, to) })
}
