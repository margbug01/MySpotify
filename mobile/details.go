package mobile

import (
	"strings"

	"vinyl/internal/lyrics"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// TrackDetail returns spotify.TrackPage JSON for a bare track ID.
func TrackDetail(id string) (string, error) { return asJSON(spotify.TrackDetail(id)) }

// TrackCredits returns spotify.Credits JSON in Spotify's group order.
func TrackCredits(id string) (string, error) { return asJSON(spotify.TrackCredits(id)) }

// TrackLyrics returns the words of a song that need not play, a line each: as
// the player finds them, or those Spotify has without times.
func TrackLyrics(id string) string {
	var words []string
	for _, line := range player.FindLyrics(spotify.Track{ID: id}) {
		text := strings.TrimSpace(line.Text)
		if len(words) == 0 && lyrics.IsCredit(text) { // the page has its own
			continue
		}
		if text != "" && text != "♪" {
			words = append(words, text)
		}
	}
	if len(words) == 0 {
		text, _ := spotify.PlainLyrics(id)
		return text
	}
	return strings.Join(words, "\n")
}

// UserProfile returns spotify.UserPage JSON for a username.
func UserProfile(username string) (string, error) { return asJSON(spotify.UserProfile(username)) }
