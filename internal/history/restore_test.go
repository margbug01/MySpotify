package history

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Two versions with no URI used to share an ID and lose the second album after a restore.
func TestImportAlbumIdentity(t *testing.T) {
	song := func(album string) string {
		return strings.Replace(extended, `"spotify_track_uri":"`+testURI+`"`, `"master_metadata_album_album_name":"`+album+`"`, 1)
	}
	for _, firstSmall := range []bool{true, false} {
		for _, undoSmall := range []bool{true, false} {
			small := fileWith(t, "a.json", "["+song("A")+"]")
			large := fileWith(t, "both.json", "["+song("B")+","+song("A")+"]")
			l := &Log{Dir: t.TempDir()}
			var one, two Batch
			if firstSmall {
				one, two = importFile(t, l, small), importFile(t, l, large)
			} else {
				two, one = importFile(t, l, large), importFile(t, l, small)
			}
			check := func(l *Log, want int) []Record {
				t.Helper()
				rows := readRows(t, l, want)
				seen := map[string]int{}
				for _, r := range rows {
					seen[r.(Play).AlbumName]++
				}
				if seen["A"] != 1 || seen["B"] != want-1 {
					t.Fatalf("albums %v", seen)
				}
				return rows
			}
			restored := &Log{Dir: t.TempDir()}
			importFile(t, restored, archiveWith(t, check(l, 2)))
			check(restored, 2)
			id, count := two.ID, 1
			if undoSmall {
				id, count = one.ID, 2
			}
			if err := l.UndoImport(t.Context(), "me", id); err != nil {
				t.Fatal(err)
			}
			check(l, count)
		}
	}
}

// An earlier subset used to pin X to first place when a later file put Y before X in the same second.
func TestImportOverlappingOrder(t *testing.T) {
	x, y := extended, strings.Replace(extended, "61346", "5000", 1)
	for _, reverse := range []bool{false, true} {
		l := &Log{Dir: t.TempDir()}
		small := fileWith(t, "part.json", "["+x+"]")
		full := fileWith(t, "both.json", "["+y+","+x+"]")
		var part, all Batch
		if reverse {
			all, part = importFile(t, l, full), importFile(t, l, small)
		} else {
			part, all = importFile(t, l, small), importFile(t, l, full)
		}
		check := func(l *Log) []Record {
			t.Helper()
			rows := readRows(t, l, 2)
			if *rows[0].(Play).MSPlayed != 5000 || *rows[1].(Play).MSPlayed != 61346 {
				t.Fatal("lost the larger source's order")
			}
			return rows
		}
		moved := &Log{Dir: t.TempDir()}
		importFile(t, moved, archiveWith(t, check(l)))
		check(moved)
		if err := l.UndoImport(t.Context(), "me", part.ID); err != nil {
			t.Fatal(err)
		}
		check(l)
		if err := l.UndoImport(t.Context(), "me", all.ID); err != nil {
			t.Fatal(err)
		}
		readRows(t, l, 0)
	}
}

// X's position in [A,B,X] must carry through the shared X in [X,Y], even when the latter file starts earlier.
func TestImportTransitiveOrder(t *testing.T) {
	row := func(ms string) string { return strings.Replace(extended, "61346", ms, 1) }
	first := fileWith(t, "abc.json", "["+row("1")+","+row("2")+","+row("3")+"]")
	earlier := strings.Replace(row("0"), "00:02:23", "00:01:23", 1)
	last := fileWith(t, "xy.json", "["+earlier+","+row("3")+","+row("4")+"]")
	for _, reverse := range []bool{false, true} {
		for _, undoFirst := range []bool{false, true} {
			l := &Log{Dir: t.TempDir()}
			var a, b Batch
			if reverse {
				b, a = importFile(t, l, last), importFile(t, l, first)
			} else {
				a, b = importFile(t, l, first), importFile(t, l, last)
			}
			check := func(l *Log, want string) []Record {
				t.Helper()
				rows := readRows(t, l, len(want))
				var got string
				for _, r := range rows {
					got += fmt.Sprint(*r.(Play).MSPlayed)
				}
				if got != want {
					t.Fatalf("got %s, want %s", got, want)
				}
				return rows
			}
			restored := &Log{Dir: t.TempDir()}
			importFile(t, restored, archiveWith(t, check(l, "01234")))
			check(restored, "01234")
			id, want := b.ID, "123"
			if undoFirst {
				id, want = a.ID, "034"
			}
			if err := l.UndoImport(t.Context(), "me", id); err != nil {
				t.Fatal(err)
			}
			check(l, want)
		}
	}
}

// A same-time singleton in a different file must retain its place on restore alongside ranked peers.
func TestImportOrderWithIndependentPlay(t *testing.T) {
	a, b := &Log{Dir: t.TempDir()}, &Log{Dir: t.TempDir()}
	row := func(ms string) string { return strings.Replace(extended, "61346", ms, 1) }
	importFile(t, a, fileWith(t, "first.json", "["+row("1")+","+row("2")+"]"))
	importFile(t, a, fileWith(t, "third.json", "["+row("3")+"]"))
	before := readRows(t, a, 3)
	importFile(t, b, archiveWith(t, before))
	for i, r := range readRows(t, b, 3) {
		if r.(Play).MySpotify.ID != before[i].(Play).MySpotify.ID {
			t.Fatal("independent play moved after restore")
		}
	}
}

// Opposite evidence for two peers must not move the uncontested prefix behind them or discard any play.
func TestImportContradictoryOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &Log{Dir: t.TempDir()}
		row := func(ms string) string { return strings.Replace(extended, "61346", ms, 1) }
		importFile(t, l, fileWith(t, "first.json", "["+row("1")+","+row("2")+","+row("3")+"]"))
		time.Sleep(time.Second) // Advance the synthetic import clock.
		importFile(t, l, fileWith(t, "later.json", "["+row("3")+","+row("2")+"]"))
		for i, r := range readRows(t, l, 3) {
			if *r.(Play).MSPlayed != int64(i+1) {
				t.Fatal("lost original order at a conflict")
			}
		}
	})
}

// A conflict between B and C must not move the matched A behind them on restore and split.
func TestImportConflictSplitOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := &Log{Dir: t.TempDir()}, &Log{Dir: t.TempDir()}
		zero, one := strings.Replace(regular, "61346", "0", 1), strings.Replace(regular, "61346", "1", 1)
		importFile(t, a, fileWith(t, "one.json", "["+regular+","+zero+","+one+"]"))
		time.Sleep(time.Second)
		importFile(t, a, fileWith(t, "two.json", "["+one+","+zero+"]"))
		time.Sleep(time.Second)
		ext := importFile(t, a, fileWith(t, "three.json", "["+extended+"]"))
		moved := importFile(t, b, archiveWith(t, readRows(t, a, 3)))
		for l, id := range map[*Log]string{a: ext.ID, b: moved.ID} {
			if err := l.SetSeparate(t.Context(), "me", id, true); err != nil {
				t.Fatal(err)
			}
			for i, r := range readRows(t, l, 4) {
				if *r.(Play).MSPlayed != []int64{61346, 0, 1, 61346}[i] {
					t.Fatalf("row %d moved after split: %d", i, *r.(Play).MSPlayed)
				}
			}
		}
	})
}

// Independent files establish display order only, so adding a complete source must work identically after a move.
func TestImportIndependentThenComplete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := &Log{Dir: t.TempDir()}, &Log{Dir: t.TempDir()}
		x, y := extended, strings.Replace(extended, "61346", "5000", 1)
		importFile(t, a, fileWith(t, "one.json", "["+y+"]"))
		time.Sleep(time.Second)
		importFile(t, a, fileWith(t, "two.json", "["+x+"]"))
		importFile(t, b, archiveWith(t, readRows(t, a, 2)))
		time.Sleep(time.Second)
		full := fileWith(t, "full.json", "["+x+","+y+"]")
		for _, l := range []*Log{a, b} {
			check := func(ms int64) {
				t.Helper()
				if first := *readRows(t, l, 2)[0].(Play).MSPlayed; first != ms {
					t.Fatalf("first %d, want %d", first, ms)
				}
			}
			check(5000)
			added := importFile(t, l, full)
			check(61346)
			if err := l.UndoImport(t.Context(), "me", added.ID); err != nil {
				t.Fatal(err)
			}
			check(5000)
		}
	})
}

// A torn manifest used to block management of every batch and hide healthy local plays.
func TestImportBrokenManifest(t *testing.T) {
	l := &Log{Dir: t.TempDir()}
	if err := l.Stamp().Write(testPlay(1)); err != nil {
		t.Fatal(err)
	}
	bad := importFile(t, l, archiveWith(t, []Record{testPlay(2)}))
	good := importFile(t, l, archiveWith(t, []Record{testPlay(3)}))
	if err := os.WriteFile(filepath.Join(importsDir(l.Dir), bad.ID, "manifest.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.NewExport("me").Read(); err == nil {
		t.Fatal("silent partial export")
	}
	bs, err := Batches(l.Dir, "me")
	if err != nil || len(bs) != 2 || !bs[0].Damaged || bs[0].ID != bad.ID || bs[1].Damaged {
		t.Fatalf("cannot manage valid batch: %v, %v", bs, err)
	}
	plays, _, err := ReadPlays(l.Dir, "me")
	if err == nil || len(plays) != 2 {
		t.Fatalf("expected warning and two healthy plays, got %d, %v", len(plays), err)
	}
	if l.UndoImport(t.Context(), "other", bad.ID) == nil || l.SetSeparate(t.Context(), "me", bad.ID, true) == nil {
		t.Fatal("unsafe change to unknown data")
	}
	if err := l.UndoImport(t.Context(), "me", good.ID); err != nil {
		t.Fatal(err)
	}
	if err := l.UndoImport(t.Context(), "me", bad.ID); err != nil {
		t.Fatal(err)
	}
	if p := readRows(t, l, 1)[0].(Play); p.MySpotify.ID != "1" {
		t.Fatal(p)
	}
}

// The archive line limit applies across buffer boundaries and resets after a complete record.
func TestExportArchiveRecordLimit(t *testing.T) {
	w := archiveWriter{Writer: io.Discard, line: maxArchiveLine - 2}
	if _, err := w.Write([]byte("}\nnext")); err != nil || w.line != 4 {
		t.Fatal(w.line, err)
	}
	w.line = maxArchiveLine - 1
	if _, err := w.Write([]byte("}\n")); err == nil {
		t.Fatal("published an unreadable record")
	}
}

// A full export larger than one Spotify download must restore, including the trailing linked action, as one batch.
func BenchmarkRestoreLargeArchive(b *testing.B) {
	const n = 500000
	path := filepath.Join(b.TempDir(), "full.jsonl")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	w := bufio.NewWriter(f)
	rows := make([]Record, 0, 1000)
	for i := range n {
		p := testPlay(i)
		rows = append(rows, p)
		if len(rows) == cap(rows) {
			if err := WriteJSONL(w, rows, nil); err != nil {
				b.Fatal(err)
			}
			rows = rows[:0]
		}
	}
	last := fmt.Sprint(n - 1)
	a := Action{ID: "like", At: testPlay(n).TS, Account: "me", PlayID: last, Event: "track_liked", TargetID: "song", RecordSource: "local"}
	if err := errors.Join(WriteJSONL(w, []Record{a}, nil), w.Flush(), f.Close()); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		l := &Log{Dir: b.TempDir()}
		batch := importFile(b, l, path)
		if batch.Plays != n || batch.Actions != 1 || batch.To.Sub(batch.From) < time.Hour || len(batch.Parts) != 2 {
			b.Fatal(batch)
		}
		got := readRows(b, l, n+1)
		if got[n].(Action).PlayID != last || got[n-1].(Play).MySpotify.ID != last {
			b.Fatal("lost link")
		}
		if err := l.UndoImport(b.Context(), "me", batch.ID); err != nil {
			b.Fatal(err)
		}
		readRows(b, l, 0)
	}
}
