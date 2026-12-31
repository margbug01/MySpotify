package mobile

import "vinyl/internal/spotify"

// TrackDetail returns spotify.TrackPage JSON for a bare track ID.
func TrackDetail(id string) (string, error) { return asJSON(spotify.TrackDetail(id)) }

// TrackCredits returns spotify.Credits JSON in Spotify's group order.
func TrackCredits(id string) (string, error) { return asJSON(spotify.TrackCredits(id)) }

// TrackLyrics returns plain text independently of the playing song.
func TrackLyrics(id string) string {
	text, _ := spotify.PlainLyrics(id)
	return text
}

// UserProfile returns spotify.UserPage JSON for a username.
func UserProfile(username string) (string, error) { return asJSON(spotify.UserProfile(username)) }
