package mobile

import (
	"errors"
	"sync"

	"vinyl/internal/spotify"
)

// errNobody is what the listener's own pages fail with signed out.
var errNobody = errors.New("signed out")

// Home returns the home page, spotify.Home's JSON.
func Home() (string, error) { return asJSON(spotify.HomeFeed("")) }

// HomeFacet returns the home page narrowed to a facet ("", "music-chip", "podcasts-chip").
func HomeFacet(facet string) (string, error) { return asJSON(spotify.HomeFeed(facet)) }

// HomeSection returns all cards in a home section ("show all"), as []spotify.HomeItem JSON.
func HomeSection(uri string) (string, error) { return asJSON(spotify.HomeSectionItems(uri)) }

// Categories returns the browse page's genre/mood tiles, as []spotify.Category JSON.
func Categories() (string, error) { return asJSON(spotify.Categories()) }

// Category returns the shelves and playlists of a browse category page (including Made For You).
func Category(uri string) (string, error) { return asJSON(spotify.CategoryDetail(uri)) }

// Library returns what the listener made, saved and follows, as
// spotify.Library's JSON.
func Library() (string, error) {
	user := signedIn()
	if user == "" {
		return "", errNobody
	}
	return asJSON(spotify.UserLibrary(user))
}

// Charts returns Spotify's chart playlists, as the desktop's charts page has
// them.
func Charts() (string, error) { return asJSON(spotify.Charts()) }

// Recent returns what the listener played in Spotify's own apps, the latest
// first: {"lists": [spotify.Playlist], "artists": [spotify.ArtistCard]}.
func Recent() (string, error) {
	user := signedIn()
	if user == "" {
		return "", errNobody
	}
	lists, artists, err := spotify.RecentlyPlayed(user)
	return asJSON(struct {
		Lists   []spotify.Playlist   `json:"lists"`
		Artists []spotify.ArtistCard `json:"artists"`
	}{lists, artists}, err)
}

// Detail returns the playlist, album, podcast or liked songs uri names, as
// spotify.Playlist's JSON with its tracks.
func Detail(uri string) (string, error) { return asJSON(spotify.PlaylistDetail(uri)) }

// EpisodeDetail returns one podcast episode as a track.
func EpisodeDetail(id string) (string, error) { return asJSON(spotify.EpisodeDetail(id)) }

// Artist returns the artist uri names, spotify.ArtistPage's JSON.
func Artist(uri string) (string, error) {
	a, err := spotify.ArtistDetail(uri)
	if err == nil {
		for _, releases := range [][]spotify.Playlist{a.Popular, a.Albums.Items, a.Singles.Items, a.Compilations.Items} {
			for i := range releases {
				releases[i].Note = releases[i].DisplayNote()
			}
		}
	}
	return asJSON(a, err)
}

// ArtistReleases returns the whole section, newest first, with localized notes.
func ArtistReleases(uri, name, kind string) (string, error) {
	r, err := spotify.ArtistReleases(uri, name, spotify.ReleaseKind(kind))
	if err != nil {
		return "", err
	}
	for i := range r.Items {
		r.Items[i].Note = r.Items[i].DisplayNote()
	}
	return asJSON(r, nil)
}

// found is what a search finds, of every kind.
type found struct {
	Tracks    []spotify.Track      `json:"tracks"`
	Artists   []spotify.ArtistCard `json:"artists"`
	Albums    []spotify.Playlist   `json:"albums"`
	Playlists []spotify.Playlist   `json:"playlists"`
	Podcasts  []spotify.Playlist   `json:"podcasts"`
}

// Search returns what q finds: songs, artists, albums, playlists and
// podcasts, asked for at once. It fails only if the songs could not be had.
func Search(q string) (string, error) {
	var f found
	var wg sync.WaitGroup
	var err error
	wg.Add(3)
	go func() { defer wg.Done(); f.Tracks, err = spotify.Search(q, 30) }()
	go func() { defer wg.Done(); f.Artists, _ = spotify.SearchArtists(q, 10) }()
	go func() { defer wg.Done(); f.Albums, f.Playlists, f.Podcasts, _ = spotify.SearchLists(q, 10) }()
	wg.Wait()
	return asJSON(f, err)
}

// LikedIDs returns the IDs of the songs the listener likes, as JSON.
func LikedIDs() (string, error) {
	if signedIn() == "" {
		return "[]", nil
	}
	return asJSON(spotify.LikedIDs())
}

// Like likes the song of id, or stops liking it.
func Like(id string, like bool) error { return spotify.Like(id, like) }

// Save saves an album, playlist or podcast to the library, or follows an
// artist; or takes it out, unfollows.
func Save(uri string, save bool) error { return spotify.Save(uri, save) }

// AddToPlaylist adds the song of id to the end of the playlist uri names.
func AddToPlaylist(uri, id string) error { return spotify.AddToPlaylist(uri, id) }
