package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vinyl/internal/history"
)

func put(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

// Closed, missing or invalid settings cannot expose even one line of history.
func TestAccess(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "plays.jsonl", `{"account_id":"one","at":"2026-01-01T00:00:00Z","heard":35000000000,"track":{"id":"a"}}`)
	for _, settings := range []string{"", `{}`, `{"cliHistoryAccount":"one",`} {
		if settings != "" {
			put(t, dir, "settings.json", settings)
		}
		var out bytes.Buffer
		if err := run(dir, []string{"history", "--all"}, &out); err == nil || out.Len() != 0 {
			t.Fatalf("settings %q: output %q, error %v", settings, out.String(), err)
		}
	}
}

// The newest matching rows are returned oldest first, regardless of write order.
func TestRangeAndLimit(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	start := time.Date(2026, 1, 10, 0, 0, 0, 0, time.Local)
	var plays strings.Builder
	for i := 101; i >= 0; i-- {
		at := start.Add(time.Duration(i) * time.Minute)
		fmt.Fprintf(&plays, `{"account_id":"one","at":%q,"heard":35000000000,"track":{"id":"%d","name":"Song","artists":[{"name":"合唱"},{"name":"May Day"}]}}`+"\n", at.Format(time.RFC3339), i)
	}
	for _, other := range []string{"", "two"} {
		fmt.Fprintf(&plays, `{"account_id":%q,"at":"2026-01-11T12:00:00Z","heard":35000000000,"track":{"id":"other"}}`+"\n", other)
	}
	put(t, dir, "plays.jsonl", plays.String())
	put(t, dir, "actions.jsonl", `{"event_id":"e","account_id":"one","at":"2026-01-11T12:00:00Z","event":"track_liked","target_id":"a"}`)
	for _, c := range []struct {
		args        string
		count       int
		first, last string
	}{
		{"", 100, "3", "action"},
		{"--all", 103, "0", "action"},
		{"--from 2026-01-10 --to 2026-01-11", 102, "0", "101"},
		{"--to " + start.Add(2*time.Minute).UTC().Format(time.RFC3339), 2, "0", "1"},
		{"--type play --artist may --track ong --limit 2", 2, "100", "101"},
		{"--type action", 1, "action", "action"},
		{"--track missing", 0, "", ""},
	} {
		var out bytes.Buffer
		if err := run(dir, append([]string{"history"}, strings.Fields(c.args)...), &out); err != nil {
			t.Fatal(c.args, err)
		}
		var ids []string
		for line := range bytes.Lines(out.Bytes()) {
			var p struct {
				Type string `json:"type"`
				history.Play
			}
			if err := json.Unmarshal(line, &p); err != nil {
				t.Fatal(err)
			}
			if p.Type == "action" {
				ids = append(ids, p.Type)
			} else {
				ids = append(ids, p.Track().ID)
			}
		}
		if len(ids) != c.count || len(ids) > 0 && (ids[0] != c.first || ids[len(ids)-1] != c.last) {
			t.Errorf("%q: got %v", c.args, ids)
		}
	}
	for _, args := range []string{"--limit 0", "--all --limit 2", "--all --from 2026-01-10", "--type other", "--from yesterday", "--from 2026-01-10 --to 2026-01-10", "--track=", "--all extra"} {
		var out bytes.Buffer
		if err := run(dir, append([]string{"history"}, strings.Fields(args)...), &out); err == nil || out.Len() != 0 {
			t.Errorf("accepted %s", args)
		}
	}
}

// At the spring jump in Santiago, parsing midnight used to select 23:00 on the previous day.
func TestSkippedMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = zone
	defer func() { time.Local = old }()
	dir := t.TempDir()
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	put(t, dir, "actions.jsonl", `{"event_id":"before","account_id":"one","at":"2026-09-05T23:30:00-04:00","event":"track_liked","target_id":"a"}
{"event_id":"after","account_id":"one","at":"2026-09-06T01:00:00-03:00","event":"track_liked","target_id":"b"}`)
	for flags, want := range map[string]string{
		"--from 2026-09-06": "after",
		"--to 2026-09-06":   "before",
		"--from 2026-09-06T03:30:00Z --to 2026-09-06": "before",
		"--from 2026-09-06 --to 2026-09-06T04:00:01Z": "after",
		"--from 2026-09-06 --to 2026-09-06T04:00:00Z": "",
	} {
		var out bytes.Buffer
		err := run(dir, append([]string{"history"}, strings.Fields(flags)...), &out)
		if want == "" {
			if err == nil || out.Len() != 0 {
				t.Errorf("accepted empty range %s", flags)
			}
		} else if err != nil || bytes.Count(out.Bytes(), []byte{'\n'}) != 1 || !strings.Contains(out.String(), `"event_id":"`+want+`"`) {
			t.Errorf("%s: %v, %s", flags, err, out.String())
		}
	}
}

// A clock rollback across midnight made valid mixed date and timestamp bounds look reversed.
func TestRepeatedDateBoundary(t *testing.T) {
	zone, err := time.LoadLocation("America/St_Johns")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = zone
	defer func() { time.Local = old }()
	dir := t.TempDir()
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	put(t, dir, "actions.jsonl", `{"event_id":"nov","account_id":"one","at":"2009-11-01T02:30:30Z","event":"track_liked","target_id":"a"}
{"event_id":"oct","account_id":"one","at":"2009-11-01T02:40:00Z","event":"track_liked","target_id":"b"}`)
	for flags, want := range map[string]string{
		"--from 2009-11-01 --to 2009-11-01T02:45:00Z": "nov",
		"--from 2009-11-01T02:30:00Z --to 2009-11-01": "oct",
	} {
		var out bytes.Buffer
		err := run(dir, append([]string{"history"}, strings.Fields(flags)...), &out)
		if err != nil || bytes.Count(out.Bytes(), []byte{'\n'}) != 1 || !strings.Contains(out.String(), `"event_id":"`+want+`"`) {
			t.Errorf("%s: %v, %s", flags, err, out.String())
		}
	}
}

// The old CLI only saw the legacy log, dropping end-only plays without a URI.
func TestMixedTimeline(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	put(t, dir, "plays.jsonl", `{"account_id":"one","at":"2026-01-10T23:58:00+08:00","heard":35000000000,"track":{"name":"Legacy"}}`)
	l := history.Log{Dir: dir}
	end := time.Date(2026, 1, 10, 16, 2, 0, 0, time.UTC)
	for i, id := range []string{"before", "zero", "heard", "other"} {
		p := history.Play{TS: end, MSPlayed: new(int64(61346)), TrackName: "No URI", AlbumArtistName: "Singer",
			MySpotify: history.Details{ID: id, SchemaVersion: 1, Account: "one", RecordSource: "spotify_account", TimePrecision: "minute"}}
		switch i {
		case 0:
			p.MySpotify.StartedAt = end.Add(-5 * time.Minute)
		case 1:
			p.MSPlayed, p.Skipped = new(int64), new(bool)
		case 3:
			p.MySpotify.Account = "two"
		}
		if err := l.Stamp().Write(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		flags string
		want  string
	}{
		{"--all", "before Legacy zero heard"},
		{"--track uRi", "before zero heard"},
		{"--to 2026-01-10T16:02:00Z", "before Legacy"},
		{"--from 2026-01-11T00:02:00+08:00 --artist sin --track URI", "zero heard"},
	} {
		var out bytes.Buffer
		if err := run(dir, append([]string{"history"}, strings.Fields(tc.flags)...), &out); err != nil {
			t.Fatal(err)
		}
		var got []string
		for line := range bytes.Lines(out.Bytes()) {
			var p history.Play
			if err := json.Unmarshal(line, &p); err != nil {
				t.Fatal(err)
			}
			id := p.MySpotify.ID
			if p.MySpotify.RecordSource == "legacy" && p.Heard() == 35*time.Second {
				id = p.TrackName
			}
			if id == "zero" && (p.MSPlayed == nil || *p.MSPlayed != 0 || p.Skipped == nil || *p.Skipped) {
				t.Fatalf("lost explicit zero or false: %s", line)
			}
			got = append(got, id)
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s returned %v", tc.flags, got)
		}
	}
}

type revokeWriter struct {
	writes int
	revoke func()
}

func (w *revokeWriter) Write(b []byte) (int, error) {
	w.writes++
	w.revoke()
	return len(b), nil
}

// A long query must stop sending new chunks when another account takes over.
func TestRevokeDuringOutput(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	var actions strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&actions, `{"event_id":"a%d","account_id":"one","at":"2026-01-11T12:00:00Z","event":"track_liked","target_id":"a"}`+"\n", i)
	}
	put(t, dir, "actions.jsonl", actions.String())
	out := &revokeWriter{revoke: func() { put(t, dir, "settings.json", `{"cliHistoryAccount":"two"}`) }}
	if err := run(dir, []string{"history", "--all"}, out); err == nil || out.writes != 1 {
		t.Fatalf("writes after revocation: %d, error %v", out.writes, err)
	}
}

// A playlist title or a different song's artist must not satisfy a track filter.
func TestActionFilters(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "settings.json", `{"cliHistoryAccount":"one"}`)
	put(t, dir, "actions.jsonl", `{"event_id":"a","account_id":"one","at":"2026-02-01T12:00:00Z","event":"playlist_tracks_added","target_id":"p","name":"歌单","tracks":[{"id":"a","name":"One","artists":[{"name":"周杰伦"}]},{"id":"b","name":"Two","artist":"Earth, Wind & Fire"}]}
{"event_id":"b","account_id":"one","at":"2026-02-01T13:00:00Z","event":"artist_followed","name":"周杰伦","target_id":"s"}`)
	for args, count := range map[string]int{"--artist 周杰伦": 2, "--track One --artist 周杰伦": 1, "--artist wind --track two": 1, "--track Two --artist 周杰伦": 0, "--track 歌单": 0} {
		var out bytes.Buffer
		if err := run(dir, append([]string{"history"}, strings.Fields(args)...), &out); err != nil || bytes.Count(out.Bytes(), []byte{'\n'}) != count {
			t.Errorf("%s: %v, %s", args, err, out.String())
		}
	}
}
