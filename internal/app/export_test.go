package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
)

// Exporting from Account goes straight to Save even for plays older than the stats span.
func TestExportFromAccount(t *testing.T) {
	a := historyApp(t)
	a.route = route{page: pageSettings}
	at := time.Unix(1000, 0)
	p := history.LocalPlay("p", a.historyAccount(), at, at.Add(time.Minute), time.Minute, statsSong("s", "Song", "a", "b"), history.Origin{})
	if err := a.playHistory().Stamp().Write(p); err != nil {
		t.Fatal(err)
	}
	saved := make(chan bool, 1)
	ask, save := askHistoryExport, saveHistoryAs
	defer func() { askHistoryExport, saveHistoryAs = ask, save }()
	askHistoryExport = func(o mygo.MessageOptions) (mygo.MessageResult, error) {
		saved <- false
		return mygo.MessageResult{Button: o.CancelButton}, nil
	}
	saveHistoryAs = func(mygo.SaveDialogOptions) (string, error) {
		saved <- true
		return "", nil
	}
	tt := ui.NewTester(a.view, 880, 720)
	tt.Frame()
	saveTestFrame(t, tt, "settings-export.png")
	click(t, tt, "导出")
	if a.exporting == nil || !<-saved {
		t.Fatal("expected a save dialog for this account's full history")
	}
}

// An export keeps playback and undo links and includes unassigned plays only by explicit choice.
func TestExportListeningData(t *testing.T) {
	a := historyApp(t)
	at := time.Unix(1000, 0)
	song := statsSong("played", "屋顶", "a", "album")
	song.LinkedFrom = "requested"
	p := history.LocalPlay("p", a.historyAccount(), at, at.Add(time.Minute), 42*time.Second, song,
		history.Origin{SourceType: "playlist", SourceID: pl10, IsOwnPlaylist: new(false), RepeatOf: "first"})
	if err := a.playHistory().Stamp().Write(p); err != nil {
		t.Fatal(err)
	}
	action := a.newAction("playlist_tracks_restored", pl10, "通勤", song)
	action.At, action.PlayID, action.UndoOf = at.Add(time.Second), "p", "remove"
	action.record(nil)
	const older = `{"at":"1970-01-01T00:10:00Z","heard":35000000000,"track":{"id":"old"}}
{"account_id":"another","at":"1970-01-01T00:10:00Z","heard":35000000000,"track":{"id":"other"}}`
	if err := os.WriteFile(history.Paths(a.historyDir).LegacyPlays, []byte(older), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "music.jsonl")
	ask, save := askHistoryExport, saveHistoryAs
	defer func() { askHistoryExport, saveHistoryAs = ask, save }()
	include := false
	askHistoryExport = func(o mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.MessageResult{CheckboxChecked: include || o.CheckboxChecked}, nil
	}
	saveHistoryAs = func(mygo.SaveDialogOptions) (string, error) { return path, nil }
	export := func() [][]byte {
		t.Helper()
		if _, err := saveHistory(a.playHistory().NewExport(a.historyAccount()), nil); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Split(bytes.TrimSpace(b), []byte{'\n'})
	}
	lines := export()
	var play history.Play
	var edit history.Action
	if len(lines) != 2 || json.Unmarshal(lines[0], &play) != nil || json.Unmarshal(lines[1], &edit) != nil ||
		play.MySpotify.ID != "p" || play.MySpotify.RepeatOf != "first" || play.MySpotify.RequestedID != "requested" ||
		play.MySpotify.IsOwnPlaylist == nil || *play.MySpotify.IsOwnPlaylist || play.Heard() != 42*time.Second ||
		edit.PlayID != play.MySpotify.ID || edit.UndoOf != "remove" || len(edit.Tracks) != 1 || edit.Tracks[0].ID != "played" {
		t.Fatalf("exported %s", lines)
	}
	include = true
	more := export()
	var old history.Play
	if len(more) != 3 || json.Unmarshal(more[0], &old) != nil || old.MySpotify.Account != "" ||
		old.MySpotify.ID == "" || old.MySpotify.LegacyAt.IsZero() || !old.TS.IsZero() ||
		!bytes.Equal(more[1], lines[0]) || !bytes.Equal(more[2], lines[1]) {
		t.Fatalf("including unassigned plays: %s", more)
	}
}
