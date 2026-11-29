package shazam

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/spotify"
)

// Match is the song Shazam says a recording is.
type Match struct {
	Title  string
	Artist string // as Shazam credits it, artists joined: "A & B", "A feat. B"
	Album  string // "" when Shazam doesn't say
	Year   string // the year it came out, "" when Shazam doesn't say
	ISRC   string // "" when Shazam doesn't say
	Cover  string // the cover's URL, "" for none
	Key    string // Shazam's own id of the song
	// Offset is where in the song the recording starts.
	Offset time.Duration
}

// ErrNoMatch is Shazam knowing no song the recording is.
var ErrNoMatch = errors.New("shazam: no match")

// BusyError is Shazam turning a request away for asking too often.
type BusyError struct{ Status int }

func (e *BusyError) Error() string { return "shazam: HTTP " + strconv.Itoa(e.Status) }

// tagURL is where a signature is sent, the two ids after it each made anew.
var tagURL = "https://amp.shazam.com/discovery/v5/en/US/android/-/tag/"

// Client is the HTTP client of the request, Spotify's, so it goes through
// the proxy the app is set to.
var Client = spotify.Client

// now is the time a request says it was recorded at.
var now = time.Now

// Recognize asks Shazam whose song sig is the signature of.
func Recognize(ctx context.Context, sig *Signature) (*Match, error) {
	ms := now().UnixMilli()
	body, _ := json.Marshal(map[string]any{
		"geolocation": map[string]int{"altitude": 300, "latitude": 45, "longitude": 2},
		"signature":   map[string]any{"samplems": sig.Duration(), "timestamp": ms, "uri": sig.URI()},
		"timestamp":   ms,
		"timezone":    "Europe/Paris",
	})
	url := tagURL + strings.ToUpper(uuid()) + "/" + uuid() +
		"?sync=true&webv3=true&sampling=true&connected=&shazamapiversion=v3&sharehub=true&video=v3"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Language", "en_US")
	req.Header.Set("User-Agent", "Dalvik/2.1.0 (Linux; U; Android 9; SM-G960F Build/PPR1.180610.011)")
	res, err := Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return nil, &BusyError{res.StatusCode}
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("shazam: HTTP %d", res.StatusCode)
	}
	return parse(io.LimitReader(res.Body, 4<<20))
}

// answer is what of Shazam's answer counts.
type answer struct {
	Matches []struct {
		Offset float64 `json:"offset"` // seconds
	} `json:"matches"`
	Track *struct {
		Key      string `json:"key"`
		Title    string `json:"title"`
		Subtitle string `json:"subtitle"`
		ISRC     string `json:"isrc"`
		Images   struct {
			Cover string `json:"coverart"`
		} `json:"images"`
		Sections []struct {
			Type     string `json:"type"`
			Metadata []struct {
				Title string `json:"title"`
				Text  string `json:"text"`
			} `json:"metadata"`
		} `json:"sections"`
	} `json:"track"`
}

// parse reads Shazam's answer: the track it found, or none.
func parse(r io.Reader) (*Match, error) {
	var a answer
	if err := json.NewDecoder(r).Decode(&a); err != nil {
		return nil, fmt.Errorf("shazam: %w", err)
	}
	if a.Track == nil || a.Track.Title == "" {
		return nil, ErrNoMatch
	}
	t := a.Track
	m := &Match{Title: t.Title, Artist: t.Subtitle, ISRC: t.ISRC, Cover: t.Images.Cover, Key: t.Key}
	if len(a.Matches) > 0 {
		m.Offset = time.Duration(a.Matches[0].Offset * float64(time.Second))
	}
	for _, s := range t.Sections {
		if s.Type != "SONG" {
			continue
		}
		for _, md := range s.Metadata {
			switch md.Title {
			case "Album":
				m.Album = md.Text
			case "Released":
				m.Year = md.Text
			}
		}
	}
	return m, nil
}

// uuid is a random version 4 UUID, in lower case.
func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
