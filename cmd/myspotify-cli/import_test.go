package main

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"vinyl/internal/history"
)

// Queries and full exports share the same merged rows, without unassigned or foreign plays.
func TestImportedHistory(t *testing.T) {
	dir := t.TempDir()
	l := history.Log{Dir: dir}
	at := time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC)
	var in bytes.Buffer
	old := history.Play{TS: at, TrackName: "unknown owner", MySpotify: history.Details{SchemaVersion: 1, ID: "old", RecordSource: "legacy"}}
	act := history.Action{ID: "e", Account: "one", At: at, Event: "track_liked", TargetID: "track", PlayID: "first", RecordSource: "local"}
	if err := history.WriteJSONL(&in, []history.Record{old, act}, nil); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "a.jsonl", in.String())
	put(t, dir, "s.json", `[{"endTime":"2026-01-01 23:23","msPlayed":0,"trackName":"Zero","artistName":"AB"},{"endTime":"2026-01-01 23:23","msPlayed":61346,"trackName":"No URI","artistName":"ABC"}]`)
	accept := func(history.Preview) bool { return true }
	if _, err := l.Import(t.Context(), filepath.Join(dir, "a.jsonl"), "one", accept); err != nil {
		t.Fatal(err)
	}
	b, err := l.Import(t.Context(), filepath.Join(dir, "s.json"), "one", accept)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	all := []string{"history", "--all"}
	if err := run(dir, all, &out); err == nil || out.Len() != 0 {
		t.Fatal("import granted access")
	}
	put(t, dir, "settings.json", `{"cliHistoryAccount":"two"}`)
	if err := run(dir, all, &out); err != nil || out.Len() != 0 {
		t.Fatalf("foreign records %s, %v", &out, err)
	}
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	h, err := l.NewExport("one").Read()
	if err != nil {
		t.Fatal(err)
	}
	var manual bytes.Buffer
	if err := history.WriteJSONL(&manual, h.Records(false), nil); err != nil {
		t.Fatal(err)
	}
	if err := run(dir, all, &out); err != nil || bytes.Count(out.Bytes(), []byte("\n")) != 3 || !bytes.Equal(out.Bytes(), manual.Bytes()) || bytes.Contains(out.Bytes(), []byte("unknown owner")) {
		t.Fatal(&out, err)
	}
	out.Reset()
	if err := run(dir, []string{"history", "--type", "play", "--from", "2026-01-01T23:23:00Z", "--artist", "bc", "--track", "uri"}, &out); err != nil || bytes.Count(out.Bytes(), []byte("\n")) != 1 || !bytes.Contains(out.Bytes(), []byte("61346")) {
		t.Fatal(&out, err)
	}
	if err := l.UndoImport(t.Context(), "one", b.ID); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run(dir, all, &out); err != nil || bytes.Count(out.Bytes(), []byte("\n")) != 1 || !bytes.Contains(out.Bytes(), []byte(`"event_id":"e"`)) {
		t.Fatal(&out, err)
	}
}
