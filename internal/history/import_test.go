package history

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"vinyl/internal/history/spotifyimport"
	"vinyl/internal/spotify"
)

const (
	testURI  = "spotify:track:1234567890123456789012"
	regular  = `{"endTime":"2026-01-02 00:02","artistName":"Artist","trackName":"Song","msPlayed":61346}`
	extended = `{"ts":"2026-01-02T00:02:23Z","ms_played":61346,"spotify_track_uri":"` + testURI + `","master_metadata_track_name":"Song","master_metadata_album_artist_name":"Artist","platform":null,"reason_end":"unknown","skipped":false,"ip_addr":"secret"}`
)

func fileWith(t testing.TB, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func archiveWith(t testing.TB, rows []Record) string {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteJSONL(&buf, rows, nil); err != nil {
		t.Fatal(err)
	}
	return fileWith(t, "archive.jsonl", buf.String())
}

func accept(Preview) bool { return true }

func importFile(t testing.TB, l *Log, path string) Batch {
	t.Helper()
	b, err := l.Import(t.Context(), path, "me", accept)
	if err != nil || b.ID == "" {
		t.Fatalf("import: %+v, %v", b, err)
	}
	return b
}

func readRows(t testing.TB, l *Log, count int) []Record {
	t.Helper()
	h, err := Read(l.Dir, "me")
	if err != nil {
		t.Fatal(err)
	}
	rows := h.Records(false)
	if len(rows) != count {
		t.Fatalf("want %d records, got %d", count, len(rows))
	}
	return rows
}

func testPlay(i int) Play {
	at := time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC)
	return LocalPlay(fmt.Sprint(i), "me", at, at.Add(time.Minute), time.Minute, spotify.Track{ID: "song", Name: "Song"}, Origin{})
}

// Restoring an overlapping archive twice and undoing once keeps all local plays, including a later one.
func TestMoveHistory(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	for i := range 100 {
		if err := l.Stamp().Write(testPlay(i)); err != nil {
			t.Fatal(err)
		}
	}
	var input []Record
	for i := 80; i < 1080; i++ {
		input = append(input, testPlay(i))
	}
	path := archiveWith(t, input)
	b, err := l.Import(t.Context(), path, "me", func(p Preview) bool {
		readRows(t, l, 100)
		return p.Duplicates == 20 && p.Plays == 1000 && p.From.Equal(testPlay(80).OccurredAt()) && p.To.Equal(testPlay(1079).OccurredAt())
	})
	if err != nil || b.ID == "" {
		t.Fatal(b, err)
	}
	readRows(t, l, 1080)
	if again, err := l.Import(t.Context(), path, "me", accept); err != nil || again.ID != "" {
		t.Fatal(again, err)
	}
	if bs, err := Batches(l.Dir, "me"); err != nil || len(bs) != 1 {
		t.Fatal(bs, err)
	}
	readRows(t, l, 1080)
	active := l.Stamp()
	if err := active.Write(testPlay(2000)); err != nil {
		t.Fatal(err)
	}
	local := Paths(l.Dir).Plays
	before, _ := os.ReadFile(local)
	stale := l.NewExport("me")
	if err := l.UndoImport(t.Context(), "me", b.ID); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(local)
	if err != nil || !bytes.Equal(before, after) || active.Expired() || stale.Check() == nil {
		t.Fatal("undo changed local data, interrupted playback or left a stale export")
	}
	if last := readRows(t, l, 101)[100].(Play); last.MySpotify.ID != "2000" {
		t.Fatal(last)
	}
}

// Reference counts come from full immutable batches, independent of which batch was imported first.
func TestSpotifyMultiplicity(t *testing.T) {
	for _, undoNew := range []bool{false, true} {
		l := &Log{Dir: t.TempDir()}
		old := importFile(t, l, fileWith(t, "one.json", "["+regular+","+regular+"]"))
		newer := importFile(t, l, fileWith(t, "two.json", "["+regular+","+regular+","+regular+"]"))
		rows := readRows(t, l, 3)
		a, b := rows[0].(Play), rows[1].(Play)
		if a.MySpotify.ID == b.MySpotify.ID || len(a.MySpotify.OtherBatches) != 1 || !a.MySpotify.StartedAt.IsZero() ||
			a.MySpotify.TimePrecision != "minute" || a.Heard() != 61346*time.Millisecond || a.Track().ID != "" {
			t.Fatalf("lost ordinal, batch, time or credits: %+v", a)
		}
		if err := l.ClearPlays(); err != nil {
			t.Fatal(err)
		}
		id, want := old.ID, 3
		if undoNew {
			id, want = newer.ID, 2
		}
		if err := l.UndoImport(t.Context(), "me", id); err != nil {
			t.Fatal(err)
		}
		plays, _, err := ReadPlays(l.Dir, "me")
		if err != nil || len(plays) != want || plays[0].MySpotify.ID != a.MySpotify.ID || len(plays[0].MySpotify.OtherBatches) != 0 {
			t.Fatal(plays, err)
		}
	}
}

// Cross-source matches retain every original on a new computer without replaying any actions.
func TestRestoreCombinedSources(t *testing.T) {
	a, b := &Log{Dir: t.TempDir()}, &Log{Dir: t.TempDir()}
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for i, body := range []string{"[" + regular + "]", "[" + extended + ", " + strings.Replace(extended, "61346", "0", 1) + "]", `[{"query":"secret"}]`} {
		w, err := z.Create(fmt.Sprintf("data/%d.json", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	path := fileWith(t, "data.zip", data.String())
	// The account row has two candidates in the same download. Count each row once.
	var possible int
	first, err := a.Import(t.Context(), path, "me", func(p Preview) bool {
		possible = p.Possible
		return true
	})
	if err != nil || first.ID == "" || first.Plays != 3 || first.Spotify.Shards != 2 || possible != 3 {
		t.Fatalf("import: %+v, possible %d, err %v", first, possible, err)
	}
	end := time.Date(2026, 1, 2, 0, 2, 23, 456000000, time.UTC)
	local := LocalPlay("linked", "me", end.Add(-5*time.Minute), end, 61346*time.Millisecond, spotify.Track{
		ID: strings.TrimPrefix(testURI, "spotify:track:"), Name: "Song", Artists: []spotify.Artist{{Name: "Artist"}},
	}, Origin{RepeatOf: "first"})
	if err := a.Stamp().Write(local); err != nil {
		t.Fatal(err)
	}
	edit := Action{At: end.Add(time.Minute), Account: "me", ID: "edit", Event: "playlist_tracks_restored", PlayID: "linked", TargetID: "list", UndoOf: "remove", Tracks: []ActionTrack{{ID: "song", Name: "Song"}}}
	if err := AppendAction(a.Dir, edit); err != nil {
		t.Fatal(err)
	}
	check := func(l *Log) []Record {
		t.Helper()
		rows := readRows(t, l, 3)
		p, zero, op := rows[0].(Play), rows[1].(Play), rows[2].(Action)
		if p.MySpotify.ID != op.PlayID || p.MySpotify.RepeatOf != "first" || op.UndoOf != "remove" || op.Tracks[0].Name != "Song" ||
			p.OccurredAt().Day() != 1 || len(p.MySpotify.Merged) != 2 || !p.Counts() || zero.Counts() || zero.MSPlayed == nil || *zero.MSPlayed != 0 ||
			zero.Skipped == nil || *zero.Skipped || zero.ReasonEnd != "unknown" || !slices.Contains(zero.MySpotify.NullFields, "platform") {
			t.Fatal(rows)
		}
		return rows
	}
	archive := archiveWith(t, check(a))
	raw, _ := os.ReadFile(archive)
	if bytes.Contains(raw, []byte("secret")) {
		t.Fatal("copied unrelated data")
	}
	restore := importFile(t, b, archive)
	check(b)
	second := importFile(t, b, path)
	check(b)
	if _, err := os.Stat(Paths(b.Dir).Actions); !os.IsNotExist(err) {
		t.Fatal("restored an edit to the live action log")
	}
	if err := b.SetSeparate(t.Context(), "me", second.ID, true); err != nil {
		t.Fatal(err)
	}
	split := archiveWith(t, readRows(t, b, 5))
	// A restored split used to be permanent even after asking to combine the batch.
	c := &Log{Dir: t.TempDir()}
	moved := importFile(t, c, split)
	readRows(t, c, 5)
	if err := c.SetSeparate(t.Context(), "me", moved.ID, false); err != nil {
		t.Fatal(err)
	}
	check(c)
	if err := b.SetSeparate(t.Context(), "me", second.ID, false); err != nil {
		t.Fatal(err)
	}
	check(b)
	if err := b.UndoImport(t.Context(), "me", restore.ID); err != nil {
		t.Fatal(err)
	}
	remaining := readRows(t, b, 2)
	if p := remaining[0].(Play); p.MySpotify.RecordSource != spotifyimport.Extended || p.MySpotify.ImportBatchID != second.ID || len(p.MySpotify.Merged) != 1 {
		t.Fatalf("lost independently imported originals: %+v", p)
	}
}

// A minute row nested in a later second used to move behind its next peer when split after a restore.
func TestRestoreMinuteOrder(t *testing.T) {
	a, b := &Log{Dir: t.TempDir()}, &Log{Dir: t.TempDir()}
	zero := strings.Replace(regular, "61346", "0", 1)
	importFile(t, a, fileWith(t, "songs.json", "["+regular+","+zero+","+extended+"]"))
	moved := importFile(t, b, archiveWith(t, readRows(t, a, 2)))
	if err := b.SetSeparate(t.Context(), "me", moved.ID, true); err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, b, 3)
	if *rows[0].(Play).MSPlayed != 61346 || *rows[1].(Play).MSPlayed != 0 {
		t.Fatal(rows)
	}
}

// Events with different platforms can overlap to the second, even when their song and duration agree.
func TestSpotifyDeviceOverlap(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	for _, platform := range []string{"phone", "desktop"} {
		row := strings.Replace(extended, `"platform":null`, `"platform":"`+platform+`"`, 1)
		importFile(t, l, fileWith(t, "history.json", "["+row+"]"))
	}
	readRows(t, l, 2)
}

// A coarse timestamp cannot consume two identical candidates, nor can a title alone establish a recording.
func TestAmbiguousOverlap(t *testing.T) {
	for _, other := range []string{extended + "," + extended, strings.Replace(extended, "Artist", "", 1), strings.Replace(extended, "61346", "61347", 1)} {
		l := &Log{Dir: t.TempDir()}
		importFile(t, l, fileWith(t, "one.json", "["+other+"]"))
		var possible int
		_, err := l.Import(t.Context(), fileWith(t, "two.json", "["+regular+"]"), "me", func(p Preview) bool {
			possible = p.Possible
			return true
		})
		if err != nil || possible != 1 {
			t.Fatal(possible, err)
		}
		readRows(t, l, 1+strings.Count(other, `"ms_played"`))
	}
}

// A foreign row, cancellation at confirmation, or a failed publication must discard even the valid prefix.
func TestImportAtomic(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	good := testPlay(1)
	foreign := testPlay(2)
	foreign.MySpotify.Account = "other"
	nested := good
	nested.MySpotify.Merged = []Play{foreign}
	for _, path := range []string{
		archiveWith(t, []Record{good, foreign}), archiveWith(t, []Record{nested}),
		archiveWith(t, []Record{good, Action{ID: "a", Account: "other", At: good.TS, Event: "track_liked", TargetID: "song"}}),
		fileWith(t, "bad.json", "["+regular+",{}]"), fileWith(t, "broken.jsonl", `{"type":"play"}`),
		fileWith(t, "bad.json", "["+regular+","+strings.Replace(extended, "{", `{"username":"other",`, 1)+"]"),
	} {
		if _, err := l.Import(t.Context(), path, "me", func(Preview) bool { t.Fatal("previewed invalid batch"); return true }); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
	path := archiveWith(t, []Record{good})
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := l.Import(ctx, path, "me", func(Preview) bool { cancel(); return true }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := l.Import(t.Context(), path, "me", func(Preview) bool { return false }); err != nil {
		t.Fatal(err)
	}
	_, err := l.Import(t.Context(), path, "me", func(Preview) bool {
		// Simulate a write failure between staging and publication.
		entries, _ := os.ReadDir(importsDir(l.Dir))
		if len(entries) != 1 || os.Mkdir(filepath.Join(importsDir(l.Dir), entries[0].Name(), "manifest.json"), 0700) != nil {
			t.Fatal("couldn't block manifest")
		}
		return true
	})
	if entries, _ := os.ReadDir(importsDir(l.Dir)); err == nil || len(entries) != 0 {
		t.Fatalf("partial publication %v, %v", entries, err)
	}
	readRows(t, l, 0)
}

// Unassigned legacy records stay outside both account timelines and only the owner can manage a batch.
func TestRestoreScopes(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	old := testPlay(1)
	old.MySpotify.Account, old.MySpotify.RecordSource = "", "legacy"
	p := testPlay(1)
	b := importFile(t, l, archiveWith(t, []Record{old, p}))
	h, err := Read(l.Dir, "me")
	if err != nil || !h.HasUnassigned() || len(h.Records(false)) != 1 || len(h.Records(true)) != 2 {
		t.Fatal(h, err)
	}
	if rows, old, err := ReadPlays(l.Dir, "other"); err != nil || len(rows)+len(old) != 0 {
		t.Fatal(rows, old, err)
	}
	if bs, err := Batches(l.Dir, "other"); err != nil || len(bs) != 0 {
		t.Fatal(bs, err)
	}
	for _, id := range []string{b.ID, "..", filepath.Join("..", "..", "v1")} {
		if l.UndoImport(t.Context(), "other", id) == nil || l.SetSeparate(t.Context(), "other", id, true) == nil {
			t.Fatal("managed a foreign batch")
		}
	}
	readRows(t, l, 1)
}

// Identical operation IDs survive undo while any local or imported copy remains.
func TestImportedActionReferences(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	a := Action{ID: "liked", Account: "me", Event: "track_liked", TargetID: "s", At: testPlay(0).TS, RecordSource: "local"}
	b := a
	b.ID, b.Event, b.UndoOf = "unliked", "track_unliked", a.ID
	if err := AppendAction(l.Dir, a); err != nil {
		t.Fatal(err)
	}
	first := importFile(t, l, archiveWith(t, []Record{a, b}))
	second := importFile(t, l, archiveWith(t, []Record{b}))
	if rows := readRows(t, l, 2); rows[1].(Action).UndoOf != a.ID || len(rows[1].(Action).OtherBatches) != 1 {
		t.Fatal(rows)
	}
	if err := l.UndoImport(t.Context(), "me", first.ID); err != nil {
		t.Fatal(err)
	}
	readRows(t, l, 2)
	if err := l.UndoImport(t.Context(), "me", second.ID); err != nil {
		t.Fatal(err)
	}
	if left := readRows(t, l, 1)[0].(Action); left.ID != a.ID || left.ImportBatchID != "" {
		t.Fatal(left)
	}
}

// Cancel while publication is blocked, after the user already confirmed the preview.
func TestImportCancelledBeforeRename(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &Log{Dir: t.TempDir()}
		path := archiveWith(t, []Record{testPlay(1)})
		ctx, cancel := context.WithCancel(t.Context())
		ready := make(chan struct{})
		var err error
		go func() {
			_, err = l.Import(ctx, path, "me", func(Preview) bool {
				l.publish.Lock()
				close(ready)
				return true
			})
		}()
		<-ready
		cancel()
		l.publish.Unlock()
		l.StopExports()
		synctest.Wait()
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if entries, err := os.ReadDir(importsDir(l.Dir)); err != nil || len(entries) != 0 {
			t.Fatal(entries, err)
		}
	})
}

// Exercise the whole path on a synthetic download the size of a multi-year history.
func BenchmarkImportAndRead(b *testing.B) {
	const n = 149860
	path := filepath.Join(b.TempDir(), "songs.json")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	w := bufio.NewWriter(f)
	w.WriteString("[")
	start := time.Date(2013, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := range n {
		if i != 0 {
			w.WriteString(",")
		}
		w.WriteString(strings.Replace(extended, "2026-01-02T00:02:23Z", start.Add(time.Duration(i)*3*time.Minute).Format(time.RFC3339), 1))
	}
	w.WriteString("]")
	if err := errors.Join(w.Flush(), f.Close()); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		l := &Log{Dir: b.TempDir()}
		before := time.Now()
		importFile(b, l, path)
		after := time.Now()
		readRows(b, l, n)
		b.ReportMetric(float64(after.Sub(before).Milliseconds()), "ms/import")
		b.ReportMetric(float64(time.Since(after).Milliseconds()), "ms/read")
	}
}
