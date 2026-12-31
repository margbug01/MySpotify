// Package history reads the listening history kept on this computer.
package history

import (
	"strings"
	"time"

	"vinyl/internal/history/spotifyimport"
	"vinyl/internal/spotify"
)

// Play uses Spotify's song fields and units. An absent flag isn't false.
type Play struct {
	TS              time.Time `json:"ts,omitzero"`
	MSPlayed        *int64    `json:"ms_played,omitempty"`
	TrackURI        string    `json:"spotify_track_uri,omitempty"`
	TrackName       string    `json:"master_metadata_track_name,omitempty"`
	AlbumArtistName string    `json:"master_metadata_album_artist_name,omitempty"`
	AlbumName       string    `json:"master_metadata_album_album_name,omitempty"`
	Platform        string    `json:"platform,omitempty"`
	ReasonStart     string    `json:"reason_start,omitempty"`
	ReasonEnd       string    `json:"reason_end,omitempty"`
	Shuffle         *bool     `json:"shuffle,omitempty"`
	Skipped         *bool     `json:"skipped,omitempty"`
	Offline         *bool     `json:"offline,omitempty"`
	Incognito       *bool     `json:"incognito_mode,omitempty"`
	MySpotify       Details   `json:"myspotify"`
}

type Details struct {
	SchemaVersion int              `json:"schema_version"`
	ID            string           `json:"play_id"`
	Account       string           `json:"account_id,omitempty"`
	RecordSource  string           `json:"record_source"`
	SourceOrder   int              `json:"source_order,omitempty"`
	OrderAfter    []string         `json:"order_after,omitempty"`
	ImportBatchID string           `json:"import_batch_id,omitempty"`
	OtherBatches  []string         `json:"other_batch_ids,omitempty"`
	Merged        []Play           `json:"merged_plays,omitempty"`
	Separate      bool             `json:"keep_separate,omitempty"`
	NullFields    []string         `json:"null_fields,omitempty"`
	EmptyFields   []string         `json:"empty_fields,omitempty"`
	StartedAt     time.Time        `json:"started_at,omitzero"`
	LegacyAt      time.Time        `json:"legacy_at,omitzero"`
	TimePrecision string           `json:"time_precision,omitempty"`
	DurationMS    int64            `json:"duration_ms,omitempty"`
	RequestedID   string           `json:"requested_id,omitempty"`
	Artists       []spotify.Artist `json:"artists,omitempty"`
	AlbumID       string           `json:"album_id,omitempty"`
	AlbumCover    string           `json:"album_cover,omitempty"`
	Video         bool             `json:"video,omitempty"`
	Origin
}

type Origin struct {
	SourceType    string `json:"source_type,omitempty"`
	SourceID      string `json:"source_id,omitempty"`
	SourceName    string `json:"source_name,omitempty"`
	IsOwnPlaylist *bool  `json:"is_own_playlist,omitempty"`
	Selection     string `json:"selection_type,omitempty"`
	RepeatOf      string `json:"repeat_of,omitempty"`
}

type Action struct {
	ImportBatchID string        `json:"import_batch_id,omitempty"`
	OtherBatches  []string      `json:"other_batch_ids,omitempty"`
	RecordSource  string        `json:"record_source,omitempty"`
	ID            string        `json:"event_id"`
	Account       string        `json:"account_id"`
	At            time.Time     `json:"at"`
	Event         string        `json:"event"`
	TargetID      string        `json:"target_id"`
	Name          string        `json:"name,omitempty"`
	OldName       string        `json:"old_name,omitempty"`
	Tracks        []ActionTrack `json:"tracks,omitempty"`
	UndoOf        string        `json:"undo_of,omitempty"`
	PlayID        string        `json:"play_id,omitempty"`
}

type ActionTrack struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Artists []spotify.Artist `json:"artists,omitempty"`
	Artist  string           `json:"artist,omitempty"` // early versions kept one credit, possibly with commas
}

// LocalPlay keeps the catalogue ID that actually played and, separately,
// the one requested. Track credits don't establish the album artist.
func LocalPlay(id, account string, start, end time.Time, heard time.Duration, tr spotify.Track, origin Origin) Play {
	p := Play{
		TS: end.UTC(), MSPlayed: new(heard.Milliseconds()), TrackName: tr.Name, AlbumName: tr.Album.Name,
		MySpotify: Details{
			SchemaVersion: 1, ID: id, Account: account, RecordSource: "local", StartedAt: start.UTC(),
			DurationMS: tr.Duration, RequestedID: tr.LinkedFrom, Artists: tr.Artists, AlbumID: tr.Album.ID,
			AlbumCover: tr.Album.PicURL, Video: tr.Video, Origin: origin,
		},
	}
	if tr.ID != "" {
		p.TrackURI = "spotify:track:" + strings.TrimPrefix(tr.ID, "spotify:track:")
	}
	return p
}

// Track returns a displayable song even when it cannot be queued or ranked.
func (p *Play) Track() spotify.Track {
	d := &p.MySpotify
	tr := spotify.Track{
		Name: p.TrackName, Artists: d.Artists, Duration: d.DurationMS, LinkedFrom: d.RequestedID, Video: d.Video,
		Album: spotify.Album{ID: d.AlbumID, Name: p.AlbumName, PicURL: d.AlbumCover},
	}
	if id, ok := strings.CutPrefix(p.TrackURI, "spotify:track:"); ok && !strings.ContainsAny(id, ":/ \t\r\n") {
		tr.ID = id
	}
	if d.RecordSource == spotifyimport.Extended || d.RecordSource == spotifyimport.Account {
		tr.ID = (spotifyimport.Play{TrackURI: spotifyimport.Field[string]{Value: &p.TrackURI}}).TrackID()
	}
	if len(tr.Artists) == 0 && p.AlbumArtistName != "" {
		tr.Artists = []spotify.Artist{{Name: p.AlbumArtistName}}
	}
	return tr
}

type Record interface {
	OccurredAt() time.Time
}

func (a Action) OccurredAt() time.Time { return a.At }

func (p Play) OccurredAt() time.Time {
	at, _ := p.DateBasis()
	return at
}

// DateBasis returns the instant to convert to the listener's time zone
// and the field it came from. Pauses make an inferred start unreliable.
func (p *Play) DateBasis() (time.Time, string) {
	if !p.MySpotify.StartedAt.IsZero() {
		return p.MySpotify.StartedAt, "started_at"
	}
	if !p.MySpotify.LegacyAt.IsZero() {
		return p.MySpotify.LegacyAt, "legacy_at"
	}
	if p.TS.IsZero() {
		return time.Time{}, "unknown"
	}
	return p.TS, "ts"
}

func (p *Play) Heard() time.Duration {
	if p.MSPlayed == nil {
		return 0
	}
	return time.Duration(*p.MSPlayed) * time.Millisecond
}

// Counts takes milliseconds. Round half a millisecond up, never down.
func Counts(heard, duration int64) bool {
	return heard >= 30000 || duration > 0 && duration < 60000 && heard >= (duration+1)/2
}

func (p *Play) Counts() bool {
	// The old file already contained only qualifying plays. It could
	// lose a short song's duration during a handoff.
	return p.MSPlayed != nil && *p.MSPlayed > 0 &&
		(p.MySpotify.RecordSource == "legacy" || Counts(*p.MSPlayed, p.MySpotify.DurationMS))
}
