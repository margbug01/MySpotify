package spotify

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// An album of several discs says which one each of its songs is on, and the
// year it came out.
func TestAlbumKnowsItsDiscs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"albumUnion":{"__typename":"Album","uri":"spotify:album:a","name":"A","date":{"isoString":"2014-12-23T00:00:00Z"},
			"tracksV2":{"totalCount":2,"items":[
				{"track":{"uri":"spotify:track:x","name":"X","discNumber":1,"playability":{"playable":true}}},
				{"track":{"uri":"spotify:track:y","name":"Y","discNumber":2,"playability":{"playable":true}}}]}}}}`)
	}))
	defer srv.Close()
	pf := pathfinderURL
	pathfinderURL = srv.URL
	SetIdentity(Identity{Token: "t", Expires: time.Now().Add(time.Hour)})
	defer func() { pathfinderURL = pf; SetIdentity(Identity{}) }()
	pl, err := PlaylistDetail("spotify:album:a")
	if err != nil {
		t.Fatal(err)
	}
	if len(pl.Tracks) != 2 || pl.Tracks[0].DiscNumber != 1 || pl.Tracks[1].DiscNumber != 2 || pl.Year != 2014 {
		t.Fatalf("album: %+v", *pl)
	}
}
