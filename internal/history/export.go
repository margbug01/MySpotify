package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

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
			type details struct {
				Details
				DateBasis string `json:"date_basis"`
			}
			err = enc.Encode(struct {
				Type string `json:"type"`
				Play
				MySpotify details `json:"myspotify"`
			}{"play", r, details{r.MySpotify, basis}})
		case Action:
			err = enc.Encode(struct {
				Type          string `json:"type"`
				SchemaVersion int    `json:"schema_version"`
				Action
			}{"action", 1, r})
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
	account   string
	stamp     Stamp
	cancelled atomic.Bool
}

func (l *Log) NewExport(account string) *Export {
	return &Export{account: account, stamp: l.Stamp()}
}

func (e *Export) Read() (*Timeline, error) {
	h, err := Read(e.stamp.log.Dir, e.account)
	if err != nil {
		return nil, err
	}
	return h, e.Check()
}

func (e *Export) Check() error {
	if e.cancelled.Load() || e.stamp.Expired() {
		return errors.New("history changed during export")
	}
	return nil
}

func (e *Export) Cancel() {
	filesMu.Lock()
	defer filesMu.Unlock()
	e.cancelled.Store(true)
}

// Encode beside the destination. Only the final rename is serialized
// against account switches and ClearPlays, never the long write.
func (e *Export) Write(path string, rows []Record) error {
	if err := e.Check(); err != nil {
		return err
	}
	path = filepath.Clean(path)
	if err := checkDestination(e.stamp.log.Dir, path); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".listening-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = WriteJSONL(f, rows, e.Check)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	filesMu.Lock()
	defer filesMu.Unlock()
	if err := e.Check(); err != nil {
		return err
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
		for _, reserved := range []string{filepath.Base(files.LegacyPlays), filepath.Base(files.LegacyActions), "history", "settings.json"} {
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
	v1, err := os.Stat(filepath.Dir(files.Plays))
	if os.IsNotExist(err) {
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
