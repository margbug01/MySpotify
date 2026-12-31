package history

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

// Both kinds of records carry their version and source, including the original date basis.
func TestArchiveProvenance(t *testing.T) {
	dir := t.TempDir()
	files := Paths(dir)
	for path, line := range map[string]string{
		files.LegacyPlays:   `{"account_id":"a","at":"2026-12-01T01:00:00Z","heard":35000000000,"track":{"id":"s"}}`,
		files.LegacyActions: `{"account_id":"a","at":"2026-12-01T01:01:00Z","event_id":"edit","event":"track_liked","target_id":"s"}`,
	} {
		if err := os.WriteFile(path, []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
	}
	end := time.Date(2026, 12, 1, 1, 2, 0, 0, time.UTC)
	l := Log{Dir: dir}
	p := Play{TS: end, TrackName: "No URI", MySpotify: Details{
		ID: "later", Account: "a", SchemaVersion: 1, RecordSource: "spotify_account", ImportBatchID: "batch", TimePrecision: "minute",
	}}
	if err := l.Stamp().Write(p); err != nil {
		t.Fatal(err)
	}
	h, err := Read(dir, "a")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := WriteJSONL(&b, h.Records(false), nil); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for line := range bytes.Lines(b.Bytes()) {
		var row map[string]any
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if len(rows) != 3 || rows[0]["type"] != "play" || rows[0]["ms_played"] != 35000.0 ||
		rows[1]["type"] != "action" || rows[1]["record_source"] != "legacy" || rows[1]["schema_version"] != 1.0 {
		t.Fatalf("legacy records: %s", &b)
	}
	old, newer := rows[0]["myspotify"].(map[string]any), rows[2]["myspotify"].(map[string]any)
	if old["date_basis"] != "legacy_at" || old["record_source"] != "legacy" || old["schema_version"] != 1.0 ||
		newer["date_basis"] != "ts" || newer["record_source"] != "spotify_account" || newer["import_batch_id"] != "batch" ||
		newer["time_precision"] != "minute" || rows[2]["ms_played"] != nil || newer["started_at"] != nil {
		t.Fatalf("changed provenance: %s", &b)
	}
}

// Saving a regular file as history/v1 before the first new play used to block all future writes.
func TestExportBeforeFirstWrite(t *testing.T) {
	l := Log{Dir: t.TempDir()}
	v1 := filepath.Dir(Paths(l.Dir).Plays)
	if err := os.Mkdir(filepath.Dir(v1), 0700); err != nil {
		t.Fatal(err)
	}
	if err := l.NewExport("me").Write(v1, []Record{Action{ID: "a"}}); err == nil {
		t.Fatal("created a regular file in place of v1")
	}
	if err := l.Stamp().Write(Play{TrackName: "first"}); err != nil {
		t.Fatal(err)
	}
}

// Neither existing logs nor empty slots for future logs may become an export.
func TestExportDestination(t *testing.T) {
	l := Log{Dir: t.TempDir()}
	f := Paths(l.Dir)
	batch := filepath.Join(filepath.Dir(f.Plays), "imports", "sample")
	if err := os.MkdirAll(batch, 0700); err != nil {
		t.Fatal(err)
	}
	job := l.NewExport("me")
	rows := []Record{Action{ID: "a"}}
	for _, path := range []string{f.LegacyPlays, f.LegacyActions, f.Plays, f.Actions, filepath.Join(batch, "plays.jsonl")} {
		if err := job.Write(path, rows); err == nil {
			t.Fatalf("created source log %s", path)
		}
		if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := job.Write(path, rows); err == nil {
			t.Fatalf("replaced %s", path)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
			t.Fatalf("changed %s: %q, %v", path, got, err)
		}
	}
	alias := filepath.Join(t.TempDir(), "alias.jsonl")
	if err := os.Link(f.Plays, alias); err == nil && job.Write(alias, rows) == nil {
		t.Fatal("accepted another name for a source log")
	}
}

// Cancelling used to wait on the UI thread for a complete log snapshot or another rename.
func TestExportCancelDuringIO(t *testing.T) {
	l := Log{Dir: t.TempDir()}
	job := l.NewExport("me")
	filesMu.Lock()
	l.publish.Lock()
	job.Cancel()
	l.publish.Unlock()
	filesMu.Unlock()
	if job.Check() == nil {
		t.Fatal("cancelled export can still publish")
	}
}

// Quit used to return with private data in a temporary file beside the destination.
func TestExportShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Log{Dir: t.TempDir()}
		job, dialog := l.NewExport("one"), l.NewExport("two")
		dir := t.TempDir()
		path := filepath.Join(dir, "archive.jsonl")
		if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
			t.Fatal(err)
		}
		written, resume := make(chan struct{}), make(chan struct{})
		var writeErr error
		go func() {
			writeErr = job.write(path, func(w io.Writer) error {
				_, err := io.WriteString(w, "private")
				close(written)
				<-resume
				return err
			})
		}()
		<-written
		job.Cancel()
		stopped := false
		go func() {
			l.StopExports()
			stopped = true
		}()
		synctest.Wait()
		if stopped {
			t.Fatal("quit before the writer cleaned up")
		}
		close(resume)
		synctest.Wait()
		if !stopped || writeErr == nil || dialog.Write(path, nil) == nil {
			t.Fatalf("stopped %v, write error %v, or late dialog saved", stopped, writeErr)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
			t.Fatalf("temporary data at quit: %v, %v", files, err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "previous" {
			t.Fatalf("previous archive %q, error %v", b, err)
		}
	})
}

// Cancellation, clearing and even a late encoding failure leave an earlier archive intact.
func TestExportAtomicFailure(t *testing.T) {
	l := Log{Dir: t.TempDir()}
	dir := t.TempDir()
	path := filepath.Join(dir, "previous.jsonl")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	job := l.NewExport("me")
	rows := []Record{Action{ID: "a"}}
	bad := Action{At: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}
	if err := job.Write(path, append(rows, bad)); err == nil {
		t.Fatal("published a partial archive")
	}
	job.Cancel()
	if err := job.Write(path, rows); err == nil {
		t.Fatal("published a cancelled archive")
	}
	job = l.NewExport("me")
	if err := l.ClearPlays(); err != nil {
		t.Fatal(err)
	}
	if err := job.Write(path, rows); err == nil {
		t.Fatal("published a cleared archive")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "previous" {
		t.Fatalf("earlier archive %q, error %v", got, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("left temporary data: %v, %v", files, err)
	}
}
