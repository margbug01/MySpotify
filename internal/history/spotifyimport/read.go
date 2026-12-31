package spotifyimport

import (
	"archive/zip"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxArchive   = 512 << 20
	maxDirectory = 8 << 20
	maxEntries   = 4096
	maxTotal     = 1 << 30
	maxShard     = 256 << 20
	maxRow       = 1 << 20
	maxKeys      = 4096
	maxKeyBytes  = 256 << 10
)

type reader struct {
	Summary
	ctx       context.Context
	accountID string
	yield     func(Play) error
}

// Read visits a JSON array or all history shards in a ZIP, in input order.
// accountID is checked against explicit Spotify usernames when available.
// A nil yield just counts. Stage the results until Read succeeds: a later
// shard, account check, checksum or cancellation can invalidate the batch.
// A callback error stops the read immediately.
func Read(ctx context.Context, filename, accountID string, yield func(Play) error) (Summary, error) {
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	f, err := os.Open(filename)
	if err != nil {
		return Summary{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Summary{}, err
	}
	if !info.Mode().IsRegular() {
		return Summary{}, ErrInvalid
	}
	if info.Size() > maxArchive {
		return Summary{}, ErrLimit
	}
	s := reader{ctx: ctx, accountID: accountID, yield: yield}
	var magic [2]byte
	_, err = f.ReadAt(magic[:], 0)
	switch {
	case err != nil:
		err = ErrInvalid
	case string(magic[:]) == "PK" || strings.EqualFold(filepath.Ext(filename), ".zip"):
		err = s.archive(f, info.Size())
	case info.Size() > maxShard:
		err = ErrLimit
	default:
		err = s.shard(io.NewSectionReader(f, 0, info.Size()), info.Name())
	}
	if ctx.Err() != nil {
		return Summary{}, ctx.Err()
	}
	if err != nil {
		return Summary{}, err
	}
	if s.Shards == 0 {
		return Summary{}, ErrNoHistory
	}
	return s.Summary, nil
}

// zip.NewReader builds the directory before the caller can check its entry
// count. Bound those reads too, then check cancellation during inflation.
type archiveInput struct {
	io.ReaderAt
	ctx       context.Context
	remaining int64
}

func (a *archiveInput) ReadAt(b []byte, off int64) (int, error) {
	if err := a.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(b)) > a.remaining {
		return 0, ErrLimit
	}
	n, err := a.ReaderAt.ReadAt(b, off)
	a.remaining -= int64(n)
	return n, err
}

func (s *reader) archive(f *os.File, size int64) error {
	src := &archiveInput{f, s.ctx, maxDirectory}
	z, err := zip.NewReader(src, size)
	if err != nil {
		return err
	}
	if len(z.File) > maxEntries {
		return ErrLimit
	}
	src.remaining = maxArchive + maxDirectory
	var total uint64
	for _, file := range z.File {
		name := strings.TrimSuffix(file.Name, "/")
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") ||
			!filepath.IsLocal(name) || (!file.Mode().IsRegular() && !file.Mode().IsDir()) {
			return zip.ErrInsecurePath
		}
		if file.UncompressedSize64 > maxShard {
			return ErrLimit
		}
		total += file.UncompressedSize64
		if total > maxTotal {
			return ErrLimit
		}
	}

	// Never extract entries. archive/zip checks the actual size against
	// UncompressedSize64 and validates the checksum on the final EOF read.
	for i, file := range z.File {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		if file.Mode().IsDir() || !strings.EqualFold(path.Ext(file.Name), ".json") {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return err
		}
		err = s.shard(rc, path.Base(file.Name))
		rc.Close()
		if err != nil {
			return fmt.Errorf("entry %d: %w", i+1, err)
		}
	}
	return nil
}

// Limit a single decoder operation, including whitespace. Resetting the
// budget accounts for bytes the decoder already read ahead into the next row.
type window struct {
	io.Reader
	ctx  context.Context
	left int
}

func (w *window) Read(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if w.left <= 0 {
		return 0, ErrLimit
	}
	n, err := w.Reader.Read(b[:min(len(b), w.left)])
	w.left -= n
	return n, err
}

// Names alone never admit a row. Some video shards share the audio fields,
// so use Spotify's file names as an additional exclusion signal.
func (s *reader) shard(src io.Reader, name string) error {
	name = strings.ReplaceAll(strings.ToLower(name), "_", "")
	history := strings.HasPrefix(name, "streaminghistory") || strings.HasPrefix(name, "endsong")
	var hint string
	switch {
	case strings.HasPrefix(name, "streaminghistoryvideo"):
		hint = "video"
	case strings.HasPrefix(name, "streaminghistorypodcast"):
		hint = "podcast"
	}

	w := &window{src, s.ctx, maxRow}
	d := jsontext.NewDecoder(w)
	switch d.PeekKind() {
	case '[':
		if _, err := d.ReadToken(); err != nil {
			return invalid(err)
		}
		var found, other bool
		for i := 1; ; i++ {
			if err := s.ctx.Err(); err != nil {
				return err
			}
			w.left = maxRow - len(d.UnreadBuffer())
			if d.PeekKind() == ']' {
				break
			}
			var r row
			var err error
			if d.PeekKind() == '{' {
				err = json.UnmarshalDecode(d, &r)
			} else {
				err = d.SkipValue()
			}
			if err != nil {
				return fmt.Errorf("row %d: %w", i, invalid(err))
			}
			if !r.history() {
				if history || found {
					return fmt.Errorf("row %d: %w", i, ErrInvalid)
				}
				if name == "userdata.json" || r["email"].Kind() == '"' {
					if err := r.checkAccount(s.accountID); err != nil {
						return err
					}
				}
				other = true
				continue
			}
			if other || r.has("myspotify") {
				return fmt.Errorf("row %d: %w", i, ErrInvalid)
			}
			found = true
			if err := s.consume(r, hint); err != nil {
				return fmt.Errorf("row %d: %w", i, err)
			}
		}
		if _, err := d.ReadToken(); err != nil {
			return invalid(err)
		}
		if found {
			s.Shards++
		}
	case '{':
		if history {
			return ErrInvalid
		}
		if err := s.checkProfile(d, w, name == "userdata.json"); err != nil {
			return err
		}
	case 'n', 't', 'f', '"', '0':
		if history || name == "userdata.json" {
			return ErrInvalid
		}
		if err := d.SkipValue(); err != nil {
			return invalid(err)
		}
	default:
		return ErrInvalid
	}
	w.left = maxRow - len(d.UnreadBuffer())
	if _, err := d.ReadToken(); err != io.EOF {
		return invalid(err)
	}
	return nil
}

// A renamed account object has a top-level username and email. Don't use
// nested playlist owners as evidence, or buffer whole library snapshots.
func (s *reader) checkProfile(d *jsontext.Decoder, w *window, known bool) error {
	var accountErr error
	// jsontext keeps every name of open objects for duplicate detection.
	// Charge them together, restoring the parent's budget on close. Bound
	// depth too, since the decoder can retain buffers at each level.
	type keys struct{ count, bytes int }
	var active keys
	var parents [64]keys
	for {
		w.left = maxRow - len(d.UnreadBuffer())
		t, err := d.ReadToken()
		if err != nil {
			return invalid(err)
		}
		if d.StackDepth() == 0 {
			break
		}
		switch t.Kind() {
		case '{':
			if d.StackDepth() > len(parents) {
				return ErrLimit
			}
			parents[d.StackDepth()-1] = active
			continue
		case '}':
			active = parents[d.StackDepth()]
			continue
		case '"':
		default:
			continue
		}
		kind, n := d.StackIndex(d.StackDepth())
		if kind != '{' || n%2 == 0 { // Values have even indices, keys odd.
			continue
		}
		key := t.String()
		active.count++
		active.bytes += len(key)
		if active.count > maxKeys || active.bytes > maxKeyBytes {
			return ErrLimit
		}
		if d.StackDepth() != 1 {
			continue
		}
		switch key {
		case "email":
			known = known || d.PeekKind() == '"'
		case "username":
			if k := d.PeekKind(); k != '"' && k != 'n' {
				accountErr = ErrInvalid
				continue
			}
			v, err := d.ReadValue()
			if err != nil {
				return invalid(err)
			}
			accountErr = (row{"username": v}).checkAccount(s.accountID)
		}
	}
	if known {
		return accountErr
	}
	return nil
}

// JSON errors may quote private values or keys. Report only the location.
func invalid(err error) error {
	if errors.Is(err, ErrLimit) {
		return ErrLimit
	}
	return ErrInvalid
}
