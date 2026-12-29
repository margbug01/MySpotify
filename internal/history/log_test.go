package history

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// Opening the same mixed log twice and adding a play must leave both old files untouched.
func TestUpgradeInPlace(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	f := Paths(l.Dir)
	old := `{"at":"2026-10-01T23:58:00+08:00","heard":35000000000,"track":{"id":"a","name":"Old"}}` + "\n"
	trial := `{"play_id":"trial","account_id":"me","at":"2026-10-01T23:58:00+08:00","ended_at":"2026-10-02T00:10:00+08:00","heard":95000500000,"track":{"id":"a","linkedFrom":"original","duration":41000,"artists":[{"id":"b","name":"B"}],"album":{"id":"spotify:album:c","picUrl":"cover"}},"source_type":"playlist","is_own_playlist":false,"selection_type":"track"}` + "\n"
	other := `{"play_id":"other","account_id":"you","at":"2026-10-01T17:00:00Z","heard":42000000000,"track":{"id":"a"}}` + "\n"
	plays := old + trial + "{torn\n" + old + other
	actions := `{"event_id":"undo","account_id":"me","at":"2026-10-01T15:59:00Z","event":"playlist_tracks_restored","target_id":"p","tracks":[{"id":"a","artist":"A, B"}],"undo_of":"remove"}` + "\n" +
		`{"event_id":"x","account_id":"you","at":"2026-10-01T15:59:00Z","event":"track_liked","target_id":"a"}`
	for path, rows := range map[string]string{f.LegacyPlays: plays, f.LegacyActions: actions} {
		if err := os.WriteFile(path, []byte(rows), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() []Record {
		t.Helper()
		h, err := Read(l.Dir, "me")
		if err != nil {
			t.Fatal(err)
		}
		if !h.HasUnassigned() || len(h.Records(false)) != len(h.Records(true))-2 {
			t.Fatal("unassigned plays leaked into the account")
		}
		return h.Records(true)
	}
	rows := read()
	if len(rows) != 4 || !reflect.DeepEqual(rows, read()) {
		t.Fatalf("unstable upgrade: %+v", rows)
	}
	a, b, c, undo := rows[0].(Play), rows[1].(Play), rows[2].(Play), rows[3].(Action)
	if a.MySpotify.ID == "" || a.MySpotify.ID == c.MySpotify.ID || !a.TS.IsZero() || !a.MySpotify.StartedAt.IsZero() ||
		a.MySpotify.LegacyAt.Hour() != 23 || *a.MSPlayed != 35000 || a.MySpotify.Account != "" {
		t.Fatalf("old plays: %+v %+v", a, c)
	}
	if b.MySpotify.ID != "trial" || b.MySpotify.Account != "me" || b.MySpotify.Selection != "track" ||
		b.MySpotify.IsOwnPlaylist == nil || *b.MySpotify.IsOwnPlaylist || b.Track().LinkedFrom != "original" ||
		b.Track().Album.PicURL != "cover" || b.Track().Artists[0].ID != "b" || *b.MSPlayed != 95000 ||
		b.MySpotify.StartedAt.IsZero() || b.TS.Sub(b.OccurredAt()) != 12*time.Minute ||
		undo.UndoOf != "remove" || undo.Tracks[0].Artist != "A, B" {
		t.Fatalf("trial play/action: %+v %+v", b, undo)
	}
	start := b.TS.Add(time.Minute)
	n := LocalPlay("new", "me", start, start.Add(time.Minute), 35*time.Second, spotify.Track{ID: "a"}, Origin{})
	if err := l.Stamp().Write(n); err != nil {
		t.Fatal(err)
	}
	after := read()
	if len(after) != 5 || !reflect.DeepEqual(after[:4], rows) || after[4].(Play).MySpotify.ID != "new" {
		t.Fatalf("after upgrade: %+v", after)
	}
	for path, want := range map[string]string{f.LegacyPlays: plays, f.LegacyActions: actions} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("changed %s: %v", path, err)
		}
	}
	got, err := os.ReadFile(f.Plays)
	if err != nil || bytes.Count(got, []byte("\n")) != 1 || bytes.Contains(got, []byte(`"heard"`)) ||
		!bytes.Contains(got, []byte(`"ms_played":35000`)) || !bytes.Contains(got, []byte(`"spotify_track_uri":"spotify:track:a"`)) {
		t.Fatalf("new log: %s, %v", got, err)
	}
	if _, err := Read(l.Dir, ""); err == nil {
		t.Fatal("empty account read a timeline")
	}
}

// Sharing a minute, lacking a URI or falling short of the threshold doesn't erase a record.
func TestDateAndValidity(t *testing.T) {
	log := &Log{Dir: t.TempDir()}
	at := time.Date(2026, 12, 1, 0, 2, 0, 0, time.FixedZone("east", 8*3600))
	for i, ms := range []int64{0, 61346, 21000} {
		n := Play{TS: at.UTC(), MSPlayed: &ms, TrackName: "A", MySpotify: Details{
			SchemaVersion: 1, ID: []string{"zero", "heard", "short"}[i], RecordSource: "spotify_account", Account: "me", TimePrecision: "minute",
		}}
		if i == 0 {
			n.Skipped = new(false)
			n.ReasonEnd = "unknown"
		}
		if err := log.Stamp().Write(n); err != nil {
			t.Fatal(err)
		}
	}
	plays, unassigned, err := ReadPlays(log.Dir, "me")
	if err != nil || len(plays) != 3 || len(unassigned) != 0 {
		t.Fatalf("got %+v, %+v, %v", plays, unassigned, err)
	}
	if plays[0].Counts() || !plays[1].Counts() || plays[2].Counts() || plays[1].Track().ID != "" || plays[0].Skipped == nil ||
		*plays[0].Skipped || plays[0].ReasonEnd != "unknown" || plays[1].Skipped != nil || plays[0].MSPlayed == nil || *plays[0].MSPlayed != 0 {
		t.Fatalf("lost evidence or invented a value: %+v", plays)
	}
	if got, basis := plays[0].DateBasis(); !got.Equal(at) || basis != "ts" {
		t.Fatalf("dated %v by %s", got, basis)
	}
	plays[2].MySpotify.StartedAt = at.Add(-5 * time.Minute)
	if got, basis := plays[2].DateBasis(); got.In(at.Location()).Day() != 30 || basis != "started_at" {
		t.Fatalf("dated %v by %s", got, basis)
	}
	if Counts(0, 1) || Counts(20000, 40001) || !Counts(21000, 40000) || Counts(29999, 0) || !Counts(30000, 0) {
		t.Fatal("threshold changed")
	}
}

// A late worker must not recreate a cleared play, even when an action finishes later.
func TestClearLocalPlays(t *testing.T) {
	log := &Log{Dir: t.TempDir()}
	stamp := log.Stamp()
	f := Paths(log.Dir)
	at := time.Unix(1, 0)
	action := Action{ID: "new", Account: "me", At: at, Event: "track_liked", TargetID: "a"}
	b, _ := json.Marshal(action)
	for _, path := range []string{f.LegacyPlays, f.LegacyActions} {
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := LocalPlay("id", "other", at, at.Add(time.Minute), time.Minute, spotify.Track{ID: "a"}, Origin{})
	if err := stamp.Write(p); err != nil {
		t.Fatal(err)
	}
	if err := log.ClearPlays(); err != nil {
		t.Fatal(err)
	}
	if err := stamp.Write(p); err != nil {
		t.Fatal(err)
	}
	if err := AppendAction(log.Dir, action); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{f.Plays, f.LegacyPlays} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s returned after clear: %v", path, err)
		}
	}
	for _, path := range []string{f.Actions, f.LegacyActions} {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(bytes.TrimSpace(got), b) {
			t.Fatalf("%s lost: %v", path, err)
		}
	}
}
