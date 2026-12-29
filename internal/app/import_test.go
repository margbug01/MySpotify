package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

// Run each UI delivery explicitly, so cancellation can intervene even
// after a worker has posted a preview for the previous account.
func importTester(t *testing.T) (*app, *ui.Tester, func()) {
	t.Helper()
	a := historyApp(t)
	a.route = route{page: pageSettings}
	a.restored = true
	path := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(path, []byte(`[
		{"endTime":"2026-01-01 20:39","artistName":"A","trackName":"Song","msPlayed":61346},
		{"endTime":"2026-01-01 20:39","artistName":"A","trackName":"Song","msPlayed":0},
		{"ts":"2026-01-01T20:39:35Z","ms_played":61346,"master_metadata_track_name":"Song","master_metadata_album_artist_name":"A","spotify_track_uri":"spotify:track:1234567890123456789012"},
		{"ts":"2026-01-01T20:42:00Z","ms_played":60000,"master_metadata_track_name":"No URI","spotify_track_uri":"spotify:track:invalid"},
		{"ts":"2026-01-01T20:43:00Z","ms_played":5000,"master_metadata_track_name":"Short"},
		{"ts":"2026-01-01T20:44:00Z","ms_played":30000,"master_metadata_track_name":"Private","incognito_mode":true}
	]`), 0600); err != nil {
		t.Fatal(err)
	}
	open, ask, post := openHistoryFile, askUndoImport, importPost
	t.Cleanup(func() {
		a.cancelImports()
		a.playHistory().StopExports()
		openHistoryFile, askUndoImport, importPost = open, ask, post
	})
	openHistoryFile = func(mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	askUndoImport = func(mygo.MessageOptions) (mygo.MessageResult, error) { return mygo.MessageResult{Button: 1}, nil }
	queue := make(chan func(), 4)
	importPost = func(_ *app, fn func()) { queue <- fn }
	tt := ui.NewTester(a.view, 880, 720)
	tt.Frame()
	return a, tt, func() {
		t.Helper()
		(<-queue)()
		tt.Frame()
	}
}

// Confirming a preview, splitting the sources and undoing it must change stats and expire a pending export.
func TestImportFromAccount(t *testing.T) {
	a, tt, deliver := importTester(t)
	click(t, tt, "导入")
	deliver()
	job := a.importing
	if job == nil || job.preview == nil || job.preview.Plays != 5 || job.preview.Spotify.Private != 1 || job.preview.Possible == 0 {
		t.Fatalf("preview missing or wrong: %+v", job)
	}
	saveTestFrame(t, tt, "import-preview.png")
	check := func(rows, valid, songs int, duration time.Duration) {
		t.Helper()
		plays, _, err := history.ReadPlays(a.historyDir, a.historyAccount())
		if err != nil || len(plays) != rows {
			t.Fatal(plays, err)
		}
		s := statsFor(plays, time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))[2]
		if s.plays != valid || s.heard != duration || len(s.songs) != songs {
			t.Fatalf("wrong stats: %+v", s)
		}
	}
	check(0, 0, 0, 0)
	click(t, tt, "确认导入")
	deliver()
	if len(a.batches) != 1 {
		t.Fatal(a.batches)
	}
	check(4, 2, 1, 121346*time.Millisecond)
	tt.Advance(time.Second)
	tt.Frame()
	saveTestFrame(t, tt, "import-batches.png")
	click(t, tt, "分开显示")
	deliver()
	check(5, 3, 1, 182692*time.Millisecond)
	click(t, tt, "收起")
	tt.Frame()
	click(t, tt, "管理")
	deliver()
	click(t, tt, "合并显示")
	deliver()
	check(4, 2, 1, 121346*time.Millisecond)
	stale := a.playHistory().NewExport(a.historyAccount())
	a.statsOf = []stats{{plays: 2}}
	click(t, tt, "撤销")
	deliver()
	check(0, 0, 0, 0)
	if len(a.batches) != 0 || a.statsOf != nil || stale.Check() == nil {
		t.Fatal("stale batches, stats or export survived undo")
	}
}

// A dismissed preview or a queued result delivered after account switch cannot publish a batch.
func TestImportCancelAndSwitch(t *testing.T) {
	a, tt, deliver := importTester(t)
	owner := a.historyAccount()
	click(t, tt, "导入")
	deliver()
	click(t, tt, "取消")
	deliver()
	if a.importing != nil {
		t.Fatal("dialog still active")
	}
	click(t, tt, "导入")
	deliver()
	if a.importing == nil || a.importing.preview == nil {
		t.Fatal("missing preview")
	}
	a.signedIn(&spotify.Profile{UserID: "next"})
	tt.Frame()
	deliver()
	if a.importing != nil || a.batches != nil {
		t.Fatal("previous account's import still visible")
	}
	for _, account := range []string{owner, "next"} {
		if rows, _, err := history.ReadPlays(a.historyDir, account); err != nil || len(rows) > 0 {
			t.Fatal(rows, err)
		}
	}
}

// Management must still offer undo when a truncated manifest blocks a complete export.
func TestImportUndoDamagedBatch(t *testing.T) {
	a, tt, deliver := importTester(t)
	click(t, tt, "导入")
	deliver()
	click(t, tt, "确认导入")
	deliver()
	b := a.batches[0]
	path := filepath.Join(filepath.Dir(history.Paths(a.historyDir).Plays), "imports", b.ID, "manifest.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "收起")
	click(t, tt, "管理")
	deliver()
	if len(a.batches) != 1 || !a.batches[0].Damaged {
		t.Fatal(a.batches)
	}
	tt.Advance(time.Second)
	tt.Frame()
	saveTestFrame(t, tt, "import-damaged.png")
	click(t, tt, "撤销")
	deliver()
	if len(a.batches) != 0 {
		t.Fatal("did not remove broken batch")
	}
	if _, err := a.playHistory().NewExport(a.historyAccount()).Read(); err != nil {
		t.Fatal(err)
	}
}
