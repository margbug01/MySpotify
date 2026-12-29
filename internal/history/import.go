package history

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"vinyl/internal/history/spotifyimport"
)

const (
	maxArchiveSize = 512 << 20
	maxArchiveLine = 32 << 20 // a playlist edit may name thousands of tracks
	maxBatchRows   = 500_000
)

// Import stages a snapshot, including every source of a combined play.
// The caller's confirmation must return on cancellation (including quit).
// A nil error with a zero Batch means nothing was published.
func (l *Log) Import(ctx context.Context, filename, account string, confirm func(Preview) bool) (Batch, error) {
	if account == "" || confirm == nil {
		return Batch{}, errInvalidBatch
	}
	if !l.beginImport(ctx) {
		return Batch{}, context.Canceled
	}
	defer l.writes.Done()

	root := importsDir(l.Dir)
	if err := os.MkdirAll(root, 0700); err != nil {
		return Batch{}, err
	}
	tmp, err := os.MkdirTemp(root, ".import-")
	if err != nil {
		return Batch{}, err
	}
	defer os.RemoveAll(tmp)
	b, err := stage(ctx, tmp, filename, account)
	if err != nil {
		return Batch{}, err
	}
	preview := Preview{Batch: b}
	dst := filepath.Join(root, b.ID)
	if _, err := os.Lstat(dst); err == nil {
		preview.AlreadyImported = true
	} else if !os.IsNotExist(err) {
		return Batch{}, err
	}
	if !preview.AlreadyImported && b.Plays+b.Actions != 0 {
		if err := preview.overlap(ctx, l.Dir, tmp); err != nil {
			return Batch{}, err
		}
	}
	if ctx.Err() != nil || !confirm(preview) || preview.AlreadyImported || b.Plays+b.Actions == 0 {
		return Batch{}, ctx.Err()
	}
	b.ImportedAt = time.Now().UTC()
	if err := writeManifest(tmp, b); err != nil {
		return Batch{}, err
	}
	batchesMu.Lock()
	defer batchesMu.Unlock()
	if _, err := os.Lstat(dst); err == nil {
		return Batch{}, nil // another import won while the preview was open
	} else if !os.IsNotExist(err) {
		return Batch{}, err
	}
	if err := l.publishBatch(ctx, tmp, dst); err != nil {
		return Batch{}, err
	}
	return b, nil
}

type staging struct {
	Batch
	dir                string
	plays, actions     *os.File
	playBuf, actionBuf *bufio.Writer
	hashes             [][32]byte
	digest             hash.Hash
	part               batchPart
	size               int
}

func stage(ctx context.Context, dir, filename, account string) (Batch, error) {
	s := staging{Batch: Batch{Version: 1, Account: account}, dir: dir, digest: sha256.New()}
	var err error
	if strings.EqualFold(filepath.Ext(filename), ".jsonl") {
		s.Source = "myspotify"
		s.digest.Write([]byte(s.Source))
		err = s.archive(ctx, filename)
	} else {
		s.Source = "spotify"
		s.digest.Write([]byte(s.Source))
		seen := make(map[[32]byte]int)
		s.Spotify, err = spotifyimport.Read(ctx, filename, account, func(raw spotifyimport.Play) error {
			p := spotifyPlay(raw, account, seen)
			return s.play(p)
		})
		// Spotify shard order can change between downloads.
		slices.SortFunc(s.hashes, func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) })
		for _, sum := range s.hashes {
			s.digest.Write(sum[:])
		}
	}
	if err := errors.Join(err, s.finishPart()); err != nil {
		return Batch{}, err
	}
	s.ID = accountPrefix(account) + fmt.Sprintf("%x", s.digest.Sum(nil))
	return s.Batch, ctx.Err()
}

// A full archive can span many prior downloads. Close each bounded
// pair of files before starting another, all in the same staging directory.
func (s *staging) finishPart() error {
	var err error
	for _, out := range []struct {
		f   *os.File
		buf *bufio.Writer
	}{{s.plays, s.playBuf}, {s.actions, s.actionBuf}} {
		if out.f != nil {
			err = errors.Join(err, out.buf.Flush(), out.f.Sync(), out.f.Close())
		}
	}
	if s.size > 0 {
		s.Parts = append(s.Parts, s.part)
	}
	s.part, s.size = batchPart{}, 0
	s.plays, s.actions, s.playBuf, s.actionBuf = nil, nil, nil, nil
	return err
}

func (s *staging) write(name string, file **os.File, buf **bufio.Writer, row Record) error {
	line, err := json.Marshal(row)
	if err != nil {
		return errInvalidBatch
	}
	if s.part.Plays+s.part.Actions >= maxBatchRows || s.size+len(line)+1 > maxArchiveSize {
		if s.Source != "myspotify" {
			return spotifyimport.ErrLimit
		}
		if err := s.finishPart(); err != nil {
			return err
		}
	}
	if *file == nil {
		f, err := os.OpenFile(partPath(s.dir, name, len(s.Parts)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		*file = f
		*buf = bufio.NewWriterSize(f, 64<<10)
	}
	if _, err := (*buf).Write(append(line, '\n')); err != nil {
		return err
	}
	s.size += len(line) + 1
	if name == "plays.jsonl" {
		s.part.Plays++
	} else {
		s.part.Actions++
	}
	sum := sha256.Sum256(line)
	if s.Source == "myspotify" {
		s.digest.Write(sum[:])
	} else {
		s.hashes = append(s.hashes, sum)
	}
	at := row.OccurredAt()
	if s.From.IsZero() || at.Before(s.From) {
		s.From = at
	}
	if at.After(s.To) {
		s.To = at
	}
	return nil
}

func validPlay(p *Play, account string) bool {
	d := &p.MySpotify
	return d.SchemaVersion == 1 && d.ID != "" && d.RecordSource != "" &&
		(d.Account == account || d.Account == "" && d.RecordSource == "legacy") &&
		(!p.OccurredAt().IsZero() || d.RecordSource == "legacy") &&
		(p.MSPlayed == nil || *p.MSPlayed >= 0 && *p.MSPlayed <= int64((1<<63-1)/time.Millisecond)) &&
		(p.Incognito == nil || !*p.Incognito)
}

func validAction(a *Action, account string) bool {
	return a.Account == account && a.ID != "" && a.Event != "" && a.TargetID != "" && !a.At.IsZero()
}

func (s *staging) play(p Play) error {
	d := &p.MySpotify
	if d.Account != "" && d.Account != s.Account {
		return spotifyimport.ErrAccount
	}
	if !validPlay(&p, s.Account) || len(d.Merged) != 0 {
		return errInvalidBatch
	}
	if d.Account == "" {
		s.Unassigned++
	}
	s.Plays++
	return s.write("plays.jsonl", &s.plays, &s.playBuf, p)
}

func (s *staging) archive(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return spotifyimport.ErrLimit
	}
	scan := bufio.NewScanner(io.NewSectionReader(f, 0, info.Size()))
	scan.Buffer(nil, maxArchiveLine)
	for scan.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := bytes.TrimSpace(scan.Bytes())
		if len(line) == 0 {
			continue
		}
		// Decode strictly, including nested accounts and versions. In
		// particular a damaged tail must not yield a successful prefix.
		var header struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(line, &header) != nil {
			return errInvalidBatch
		}
		switch header.Type {
		case "play":
			var r archivePlay
			if json.Unmarshal(line, &r, json.RejectUnknownMembers(true)) != nil {
				return errInvalidBatch
			}
			p := r.Play
			p.MySpotify = r.MySpotify.Details
			parts := p.MySpotify.Merged
			p.MySpotify.Merged = nil
			if err := s.play(p); err != nil {
				return err
			}
			for _, part := range parts {
				if part.MySpotify.Account != p.MySpotify.Account {
					return spotifyimport.ErrAccount
				}
				if err := s.play(part); err != nil {
					return err
				}
			}
		case "action":
			var r archiveAction
			if json.Unmarshal(line, &r, json.RejectUnknownMembers(true)) != nil || r.SchemaVersion != 1 {
				return errInvalidBatch
			}
			if r.Account != s.Account {
				return spotifyimport.ErrAccount
			}
			if !validAction(&r.Action, s.Account) {
				return errInvalidBatch
			}
			s.Actions++
			if err := s.write("actions.jsonl", &s.actions, &s.actionBuf, r.Action); err != nil {
				return err
			}
		default:
			return errInvalidBatch
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if s.Plays+s.Actions == 0 {
		return spotifyimport.ErrNoHistory
	}
	return nil
}

func spotifyPlay(raw spotifyimport.Play, account string, seen map[[32]byte]int) Play {
	d := Details{SchemaVersion: 1, Account: account, RecordSource: raw.Source}
	switch raw.Precision {
	case time.Minute:
		d.TimePrecision = "minute"
	case time.Second:
		d.TimePrecision = "second"
	default:
		d.TimePrecision = raw.Precision.String()
	}
	// The common log uses omitempty. Keep the distinction between
	// null, absent and explicitly empty even after a JSONL round trip.
	str := func(name string, f spotifyimport.Field[string]) string {
		if f.Value == nil {
			if f.Present {
				d.NullFields = append(d.NullFields, name)
			}
			return ""
		}
		if *f.Value == "" {
			d.EmptyFields = append(d.EmptyFields, name)
		}
		return *f.Value
	}
	flag := func(name string, f spotifyimport.Field[bool]) *bool {
		if f.Present && f.Value == nil {
			d.NullFields = append(d.NullFields, name)
		}
		return f.Value
	}
	p := Play{
		TS: raw.TS, MSPlayed: &raw.MSPlayed,
		TrackURI: str("spotify_track_uri", raw.TrackURI), TrackName: str("master_metadata_track_name", raw.TrackName),
		AlbumArtistName: str("master_metadata_album_artist_name", raw.ArtistName), AlbumName: str("master_metadata_album_album_name", raw.AlbumName),
		Platform: str("platform", raw.Platform), ReasonStart: str("reason_start", raw.ReasonStart), ReasonEnd: str("reason_end", raw.ReasonEnd),
		Shuffle: flag("shuffle", raw.Shuffle), Skipped: flag("skipped", raw.Skipped), Offline: flag("offline", raw.Offline),
		Incognito: flag("incognito_mode", raw.IncognitoMode),
	}
	// Catalogue titles may change. Keep the event evidence so two devices
	// logging the same song in the same second aren't a single occurrence.
	song := []string{p.TrackName, p.AlbumArtistName, p.AlbumName}
	if id := raw.TrackID(); id != "" {
		song = []string{id}
	}
	key, _ := json.Marshal([]any{raw.Source, raw.TS, d.TimePrecision, raw.MSPlayed, song,
		p.Platform, p.ReasonStart, p.ReasonEnd, p.Shuffle, p.Skipped, p.Offline})
	sum := sha256.Sum256(key)
	seen[sum]++
	d.ID = fmt.Sprintf("spotify-%x-%d", sum, seen[sum])
	p.MySpotify = d
	return p
}
