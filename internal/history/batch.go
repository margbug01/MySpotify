package history

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"vinyl/internal/history/spotifyimport"
)

// A batch owns its complete input, including records also found in another
// batch or a local log. Only the merged view has fewer rows.
type Batch struct {
	ID         string                `json:"id"`
	Version    int                   `json:"schema_version"`
	Account    string                `json:"account_id"`
	Source     string                `json:"source"`
	ImportedAt time.Time             `json:"imported_at"`
	From       time.Time             `json:"from"`
	To         time.Time             `json:"to"`
	Plays      int                   `json:"plays"`
	Actions    int                   `json:"actions"`
	Unassigned int                   `json:"unassigned"`
	Separate   bool                  `json:"keep_separate,omitempty"`
	Override   bool                  `json:"override_archive_matching,omitempty"`
	Spotify    spotifyimport.Summary `json:"spotify"`
}

type Preview struct {
	Batch
	Duplicates      int // identical play or action IDs
	Possible        int // incoming plays with a possible match from another source
	AlreadyImported bool
}

var (
	batchesMu       sync.RWMutex
	errInvalidBatch = errors.New("invalid listening history batch")
)

func importsDir(dir string) string {
	return filepath.Join(filepath.Dir(Paths(dir).Plays), "imports")
}

// Enumerate just this account's manifests, even if another account's
// directory is unreadable. Neither filenames nor IDs come from the input.
func accountPrefix(account string) string {
	return fmt.Sprintf("%x-", sha256.Sum256([]byte(account)))
}

func Batches(dir, account string) ([]Batch, error) {
	batchesMu.RLock()
	defer batchesMu.RUnlock()
	return batches(dir, account)
}

func batches(dir, account string) ([]Batch, error) {
	if account == "" {
		return nil, nil
	}
	root := importsDir(dir)
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Batch
	prefix := accountPrefix(account)
	for _, entry := range entries {
		id := entry.Name()
		if !entry.IsDir() || !strings.HasPrefix(id, prefix) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, id, "manifest.json"))
		if err != nil {
			return nil, err
		}
		var b Batch
		if json.Unmarshal(raw, &b) != nil || b.ID != id || b.Version != 1 || b.Account != account ||
			b.Plays < 0 || b.Actions < 0 || b.Plays+b.Actions <= 0 {
			return nil, errInvalidBatch
		}
		list = append(list, b)
	}
	slices.SortStableFunc(list, func(a, b Batch) int { return a.ImportedAt.Compare(b.ImportedAt) })
	return list, nil
}

// Batch files are immutable. Never skip a torn row as we would in an
// append-only log, or an export could silently lose part of an import.
func readBatchFile[T any](ctx context.Context, path string, count int, visit func(*T) error) error {
	if count == 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(bufio.NewReaderSize(f, 64<<10))
	for range count {
		if err := ctx.Err(); err != nil {
			return err
		}
		row := new(T)
		if d.Decode(row) != nil {
			return errInvalidBatch
		}
		if err := visit(row); err != nil {
			return err
		}
	}
	if d.Decode(new(T)) != io.EOF {
		return errInvalidBatch
	}
	return nil
}

func writeManifest(dir string, b Batch) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0600)
}

func (l *Log) UndoImport(ctx context.Context, account, id string) error {
	return l.changeBatch(ctx, account, id, nil)
}

// SetSeparate toggles only cross-source matching. Two references to one
// play ID still represent one play, including after a restore.
func (l *Log) SetSeparate(ctx context.Context, account, id string, separate bool) error {
	return l.changeBatch(ctx, account, id, &separate)
}

func (l *Log) changeBatch(ctx context.Context, account, id string, separate *bool) error {
	if !l.beginImport(ctx) {
		return context.Canceled
	}
	defer l.writes.Done()
	batchesMu.Lock()
	defer batchesMu.Unlock()
	list, err := batches(l.Dir, account)
	if err != nil {
		return err
	}
	for _, b := range list {
		if b.ID != id {
			continue
		}
		// Only use a directory name obtained from ReadDir and its matching
		// manifest. Never join a caller-supplied path or remove a log.
		root := importsDir(l.Dir)
		dir := filepath.Join(root, b.ID)
		tmp, err := os.MkdirTemp(root, ".change-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		src, dst := dir, filepath.Join(tmp, "removed")
		if separate != nil {
			b.Separate = *separate
			b.Override = true
			if err := writeManifest(tmp, b); err != nil {
				return err
			}
			src, dst = filepath.Join(tmp, "manifest.json"), filepath.Join(dir, "manifest.json")
		}
		return l.publishBatch(ctx, src, dst)
	}
	return os.ErrNotExist
}

func (l *Log) beginImport(ctx context.Context) bool {
	l.publish.Lock()
	defer l.publish.Unlock()
	if l.closing || ctx.Err() != nil {
		return false
	}
	l.writes.Add(1)
	return true
}

// Rename is the only visibility boundary. Exports that started before a
// batch changed must not publish a stale snapshot afterwards.
func (l *Log) publishBatch(ctx context.Context, src, dst string) error {
	l.publish.Lock()
	defer l.publish.Unlock()
	if l.closing || ctx.Err() != nil {
		return context.Canceled
	}
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	l.imports.Add(1)
	return nil
}
