package mobile

import (
	"testing"

	"vinyl/internal/lyrics"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// The song page showed who wrote a song where its first words belong.
func TestTrackLyricsSkipsCredits(t *testing.T) {
	defer player.SetLyricsFetcherForTest(func(spotify.Track) []lyrics.Line {
		return []lyrics.Line{{Text: "制作人 : Max Martin"}, {Text: "作词：Abel"}, {Text: "I've been tryna call"}, {Text: "♪"}, {Text: "作曲: sung later"}}
	})()
	if got := TrackLyrics("1"); got != "I've been tryna call\n作曲: sung later" {
		t.Fatalf("%q", got)
	}
}
