package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

type archiveDetails struct {
	Details
	DateBasis string `json:"date_basis"`
}

type archivePlay struct {
	Type string `json:"type"`
	Play
	MySpotify archiveDetails `json:"myspotify"`
}

type archiveAction struct {
	Type          string `json:"type"`
	SchemaVersion int    `json:"schema_version"`
	Action
}

// The archive and CLI use the log fields verbatim, with a discriminator
// and the date basis used by stats and range queries. No header lines.
func WriteJSONL(dst io.Writer, rows []Record, check func() error) error {
	if check != nil {
		dst = checkedWriter{dst, check}
	}
	w := bufio.NewWriterSize(dst, 64*1024)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, row := range rows {
		var err error
		switch r := row.(type) {
		case Play:
			_, basis := r.DateBasis()
			err = enc.Encode(archivePlay{"play", r, archiveDetails{r.MySpotify, basis}})
		case Action:
			err = enc.Encode(archiveAction{"action", 1, r})
		default:
			return errors.New("unknown history record")
		}
		if err != nil {
			return err
		}
	}
	return w.Flush()
}

// Check permission once per output chunk, not once per song.
type checkedWriter struct {
	io.Writer
	check func() error
}

func (w checkedWriter) Write(b []byte) (int, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	return w.Writer.Write(b)
}

// Export captures one account and one generation before the user chooses
// a file. A clear or account switch may intervene at any dialog or write.
type Export struct {
	account string
	stamp   Stamp
	imports uint64
	done    atomic.Bool // cancellation or the commit to rename, whichever wins
}

func (l *Log) NewExport(account string) *Export {
	return &Export{account: account, stamp: l.Stamp(), imports: l.imports.Load()}
}

func (e *Export) Read() (*Timeline, error) {
	h, err := Read(e.stamp.log.Dir, e.account)
	if err != nil {
		return nil, err
	}
	return h, e.Check()
}

var errHistoryChanged = errors.New("history changed during export")

func (e *Export) Check() error {
	if e.done.Load() || e.stamp.Expired() || e.imports != e.stamp.log.imports.Load() {
		return errHistoryChanged
	}
	return nil
}

func (e *Export) Cancel() {
	e.done.Store(true)
}

// StopExports drains all file writes, including ones cancelled by earlier
// account switches. A dialog still waiting on the UI cannot start a write.
func (l *Log) StopExports() {
	l.publish.Lock()
	l.closing = true
	l.publish.Unlock()
	l.writes.Wait()
}

func (e *Export) Write(path string, rows []Record) error {
	return e.write(path, func(w io.Writer) error {
		return WriteJSONL(&archiveWriter{Writer: w}, rows, e.Check)
	})
}

// Match the importer's per-record safety limit before publishing a file.
// An output chunk can contain several lines or only part of a large edit.
type archiveWriter struct {
	io.Writer
	line int
}

func (w *archiveWriter) Write(data []byte) (int, error) {
	for part := range bytes.Lines(data) {
		w.line += len(part)
		if w.line > maxArchiveLine {
			return 0, errors.New("history record too large for an archive")
		}
		if part[len(part)-1] == '\n' {
			w.line = 0
		}
	}
	return w.Writer.Write(data)
}

// Encode beside the destination. Only publication is ordered with a clear.
// Account changes on the UI thread never wait for file I/O.
func (e *Export) write(path string, encode func(io.Writer) error) error {
	l := e.stamp.log
	l.publish.Lock()
	if l.closing || e.Check() != nil {
		l.publish.Unlock()
		return errHistoryChanged
	}
	l.writes.Add(1)
	l.publish.Unlock()
	defer l.writes.Done()
	path = filepath.Clean(path)
	if err := checkDestination(e.stamp.log.Dir, path); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".listening-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = encode(f)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	l.publish.Lock()
	defer l.publish.Unlock()
	if l.closing || e.Check() != nil || e.done.Swap(true) {
		return errHistoryChanged
	}
	return os.Rename(f.Name(), path)
}

// Protect even missing source files and directory aliases. The whole v1
// tree is storage, including any batch directories below it.
func checkDestination(dir, path string) error {
	conflict := errors.New("cannot export over listening history")
	files := Paths(dir)
	dest, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	info, err := os.Stat(parent)
	if err != nil {
		return err
	}
	root, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if os.SameFile(info, root) {
		name := strings.TrimRight(filepath.Base(path), " .")
		for _, reserved := range []string{filepath.Base(files.LegacyPlays), filepath.Base(files.LegacyActions), "history", "settings.json", cliVeto} {
			if strings.EqualFold(name, reserved) {
				return conflict
			}
		}
	}
	if dest != nil {
		for _, source := range []string{files.LegacyPlays, files.LegacyActions, files.Plays, files.Actions} {
			src, err := os.Stat(source)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			if src != nil && os.SameFile(src, dest) {
				return conflict
			}
		}
	}
	v1Path := filepath.Dir(files.Plays)
	v1, err := os.Stat(v1Path)
	if os.IsNotExist(err) {
		// An export named v1 would prevent the first append from
		// creating the directory, even through an alias of its parent.
		if strings.EqualFold(strings.TrimRight(filepath.Base(path), " ."), filepath.Base(v1Path)) {
			storage, err := os.Stat(filepath.Dir(v1Path))
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			if storage != nil && os.SameFile(info, storage) {
				return conflict
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	for {
		if os.SameFile(info, v1) {
			return conflict
		}
		next := filepath.Dir(parent)
		if next == parent {
			return nil
		}
		parent = next
		info, err = os.Stat(parent)
		if err != nil {
			return err
		}
	}
}
