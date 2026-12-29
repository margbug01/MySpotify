// Package spotifyimport reads song plays from Spotify data downloads.
package spotifyimport

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"math/big"
	"strings"
	"time"
)

const (
	Extended = "spotify_extended"
	Account  = "spotify_account"
)

var (
	ErrNoHistory = errors.New("spotifyimport: no streaming history")
	ErrAccount   = errors.New("spotifyimport: different account")
	ErrInvalid   = errors.New("spotifyimport: invalid history")
	ErrLimit     = errors.New("spotifyimport: input too large")
)

// Field distinguishes an absent key from explicit null (Present with nil
// Value) and from values such as false, "" and "unknown".
type Field[T any] struct {
	Present bool
	Value   *T
}

func (f *Field[T]) read(v jsontext.Value) bool {
	f.Present = v != nil
	return !f.Present || json.Unmarshal(v, &f.Value) == nil
}

// Play contains only the fields suitable for history. TS is the UTC end
// time, with the source's resolution. MSPlayed is not a track duration.
type Play struct {
	Source    string
	TS        time.Time
	Precision time.Duration
	MSPlayed  int64

	TrackURI, TrackName, ArtistName, AlbumName Field[string]
	Platform, ReasonStart, ReasonEnd           Field[string]
	Shuffle, Skipped, Offline, IncognitoMode   Field[bool]
}

// Summary counts each history row once. Only Songs reach the callback.
type Summary struct {
	Shards, Songs, Private, Podcasts, Videos, Audiobooks, Unknown int
}

// Decode only the fields we need, after distinguishing streaming history
// from other arrays in the account download.
type row map[string]jsontext.Value

func (r row) has(keys ...string) bool {
	for _, k := range keys {
		if r[k] != nil {
			return true
		}
	}
	return false
}

func (r row) populated(keys ...string) bool {
	for _, k := range keys {
		if v := r[k]; v != nil && v.Kind() != 'n' && string(v) != `""` {
			return true
		}
	}
	return false
}

func (r row) history() bool {
	// A partial row with matching metadata still needs validation. Don't
	// pair, for example, a search event's ts with an account trackName.
	return r.has("ts") && r.has("ms_played") ||
		r.has("ts", "ms_played") && r.has("spotify_track_uri", "master_metadata_track_name", "episode_name") ||
		r.has("endTime") && r.has("msPlayed") ||
		r.has("endTime", "msPlayed") && r.has("trackName", "episodeName")
}

func (r row) checkAccount(accountID string) error {
	if v := r["username"]; v != nil {
		var id string
		if json.Unmarshal(v, &id) != nil {
			return ErrInvalid
		}
		if id != "" && id != accountID {
			return ErrAccount
		}
	}
	return nil
}

func (r row) play() (Play, error) {
	var p Play
	var end string
	var ms jsontext.Value
	var err error
	switch {
	case r.has("ms_played") && !r.has("msPlayed", "endTime"):
		p.Source, ms = Extended, r["ms_played"]
		if json.Unmarshal(r["ts"], &end) != nil ||
			!p.TrackURI.read(r["spotify_track_uri"]) ||
			!p.TrackName.read(r["master_metadata_track_name"]) ||
			!p.ArtistName.read(r["master_metadata_album_artist_name"]) ||
			!p.AlbumName.read(r["master_metadata_album_album_name"]) ||
			!p.Platform.read(r["platform"]) ||
			!p.ReasonStart.read(r["reason_start"]) ||
			!p.ReasonEnd.read(r["reason_end"]) ||
			!p.Shuffle.read(r["shuffle"]) ||
			!p.Skipped.read(r["skipped"]) ||
			!p.Offline.read(r["offline"]) {
			return Play{}, ErrInvalid
		}
		p.TS, err = time.Parse(time.RFC3339Nano, end)
		// time.Parse's fallback accepts zone hours of 24 and minutes of 60.
		if err == nil && !strings.HasSuffix(end, "Z") {
			zone := end[len(end)-5:]
			if zone[:2] > "23" || zone[3:] > "59" {
				return Play{}, ErrInvalid
			}
		}
		p.Precision = time.Second
		if i := strings.IndexAny(end, ".,"); i >= 0 {
			for _, c := range end[i+1:] {
				if c < '0' || c > '9' {
					break
				}
				p.Precision /= 10
			}
		}
	case r.has("msPlayed") && !r.has("ms_played", "ts"):
		p.Source, ms = Account, r["msPlayed"]
		if json.Unmarshal(r["endTime"], &end) != nil ||
			!p.TrackName.read(r["trackName"]) || !p.ArtistName.read(r["artistName"]) {
			return Play{}, ErrInvalid
		}
		p.TS, err = time.Parse("2006-01-02 15:04", end)
		p.Precision = time.Minute
	default:
		return Play{}, ErrInvalid
	}
	if err != nil || p.Precision == 0 || ms.Kind() != '0' ||
		json.Unmarshal(ms, &p.MSPlayed) != nil || p.MSPlayed < 0 {
		return Play{}, ErrInvalid
	}
	for _, key := range []string{"incognito_mode", "incognitoMode", "private_session", "privateSession"} {
		if v := r[key]; v != nil && (p.IncognitoMode.Present || !p.IncognitoMode.read(v)) {
			return Play{}, ErrInvalid
		}
	}
	p.TS = p.TS.UTC()
	return p, nil
}

// TrackID returns only a 128-bit Spotify ID encoded in 22 base-62 digits.
// Keep the original field even when a song is identifiable by title alone.
func (p Play) TrackID() string {
	if p.TrackURI.Value == nil {
		return ""
	}
	id, ok := strings.CutPrefix(*p.TrackURI.Value, "spotify:track:")
	if !ok || len(id) != 22 || id[0] == '-' || id[0] == '+' {
		return ""
	}
	n, ok := new(big.Int).SetString(id, 62)
	if !ok || n.BitLen() > 128 {
		return ""
	}
	return id
}

func (s *reader) consume(r row, hint string) error {
	if err := r.checkAccount(s.accountID); err != nil {
		return err
	}
	p, err := r.play()
	if err != nil {
		return err
	}
	var uri string
	if p.TrackURI.Value != nil {
		uri = *p.TrackURI.Value
	}
	var media string
	for _, key := range []string{"media_type", "mediaType"} {
		if v := r[key]; v != nil && json.Unmarshal(v, &media) != nil {
			return ErrInvalid
		}
	}
	media = strings.ToLower(media)
	switch {
	case p.IncognitoMode.Value != nil && *p.IncognitoMode.Value:
		s.Private++
	case hint == "video" || media == "video" || strings.HasPrefix(uri, "spotify:video:") ||
		r.populated("spotify_video_uri", "video_uri", "video_name", "videoName", "video_title", "videoTitle"):
		s.Videos++
	case hint == "podcast" || media == "podcast" || media == "episode" || strings.HasPrefix(uri, "spotify:episode:") ||
		r.populated("spotify_episode_uri", "episode_name", "episode_show_name", "podcastName", "episodeName"):
		s.Podcasts++
	case media == "audiobook" || strings.HasPrefix(uri, "spotify:chapter:") ||
		r.populated("audiobook_title", "audiobook_uri", "audiobook_chapter_uri", "audiobook_chapter_title", "audiobookName"):
		s.Audiobooks++
	case media != "" && media != "audio" && media != "track" && media != "music":
		s.Unknown++
	case uri != "" && !strings.HasPrefix(uri, "spotify:track:"):
		s.Unknown++
	case (p.TrackName.Value == nil || strings.TrimSpace(*p.TrackName.Value) == "") && p.TrackID() == "":
		s.Unknown++
	default:
		s.Songs++
		if s.yield != nil {
			return s.yield(p)
		}
	}
	return nil
}
