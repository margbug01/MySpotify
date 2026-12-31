package mobile

import (
	"testing"

	"vinyl/internal/player"
)

// The last ten distinct searches can be forgotten separately and leave with the listener.
func TestRecentSearches(t *testing.T) {
	dir = t.TempDir()
	loop.do(func() { pl = player.New(loop.post) })
	for _, q := range []string{"old", "jazz", "2", "3", "4", "5", "6", "7", "8", "9", "10", " Jazz ", " "} {
		NoteSearch(q)
	}
	if got := RecentSearches(); got != `["Jazz","10","9","8","7","6","5","4","3","2"]` {
		t.Fatal(got)
	}
	ForgetSearch("jazz")
	if got := RecentSearches(); got != `["10","9","8","7","6","5","4","3","2"]` {
		t.Fatal(got)
	}
	ForgetSearch("")
	if got := RecentSearches(); got != `[]` {
		t.Fatal(got)
	}
	NoteSearch("再见")
	SignOut()
	if got := RecentSearches(); got != `[]` {
		t.Fatal(got)
	}
}
