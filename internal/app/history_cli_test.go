package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/spotify"
)

// The switch persists only the current account and the copy button reveals the installed executable.
func TestHistoryCLISettings(t *testing.T) {
	a := historyApp(t)
	dir := a.historyDir
	a.settings.path = filepath.Join(dir, "settings.json")
	a.cliPath = filepath.Join(dir, "My Spotify", "myspotify-cli")
	a.route = route{page: pageSettings}
	var copied string
	old := copyText
	defer func() { copyText = old }()
	copyText = func(path string) error { copied = path; return nil }
	tt := ui.NewTester(a.view, 880, 720)
	tt.Frame()
	// The descriptive row and the switch share a label.
	toggle := func() {
		sw, ok := tt.AccessByRole(ui.RoleSwitch, "允许 CLI 访问听歌数据")
		if !ok || sw.Offscreen {
			t.Fatal("no visible CLI switch")
		}
		r := sw.Bounds
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
	}
	toggle()
	if id, err := history.AuthorizedAccount(dir); err != nil || id != a.profile.UserID {
		t.Fatalf("grant %q: %v", id, err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	saveTestFrame(t, tt, "settings-cli.png")
	click(t, tt, "复制路径")
	if copied != a.cliPath {
		t.Fatalf("copied %q", copied)
	}
	toggle()
	if _, err := history.AuthorizedAccount(dir); err == nil {
		t.Fatal("CLI remained enabled")
	}
	a.settings.path = dir // No settings can be written over a directory.
	toggle()
	if a.settings.CLIAccount != "" {
		t.Fatal("showed access as enabled after a failed save")
	}
}

// An unrelated setting with the wrong type must not leave a CLI grant behind on sign-out.
func TestRevokeWithMalformedSettings(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, dir)
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"volume":"bad","cliHistoryAccount":"previous"}`), 0600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.settings = loadSettings()
	a.checkCLIAccount(nil)
	if _, err := history.AuthorizedAccount(filepath.Dir(path)); err == nil {
		t.Fatal("previous account still authorized")
	}
}

// Signing out with a read-only settings file used to leave the last account's grant on disk.
func TestRevokeReadOnlySettings(t *testing.T) {
	a := historyApp(t)
	path := filepath.Join(a.historyDir, "settings.json")
	a.settings.path = path
	a.setCLIAccount(a.historyAccount())
	if _, err := history.AuthorizedAccount(a.historyDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0600)
	a.checkCLIAccount(&spotify.Profile{UserID: "other"})
	if id, err := history.AuthorizedAccount(a.historyDir); err == nil {
		t.Fatalf("grant survived switch: %q", id)
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	a.setCLIAccount("other")
	if id, err := history.AuthorizedAccount(a.historyDir); err != nil || id != "other" {
		t.Fatalf("explicit new grant %q, %v", id, err)
	}
}

// When both writes fail, a signed-out listener can retry revocation without signing back in.
func TestHistoryCLIRetryRevocation(t *testing.T) {
	a := historyApp(t)
	dir := a.historyDir
	path := filepath.Join(dir, "settings.json")
	a.settings.path = path
	a.setCLIAccount(a.historyAccount())
	// Make both targets unwritable without changing the original grant.
	a.settings.path, a.historyDir = dir, path
	a.profile = nil
	a.checkCLIAccount(nil)
	if !a.cliRevokePending {
		t.Fatal("lost the pending revocation")
	}
	a.settings.path, a.historyDir = path, dir
	a.route = route{page: pageSettings}
	tt := ui.NewTester(a.view, 880, 720)
	tt.Frame()
	saveTestFrame(t, tt, "settings-revoke.png")
	click(t, tt, "重试")
	if _, err := history.AuthorizedAccount(dir); err == nil || a.cliRevokePending {
		t.Fatal("retry did not revoke the old grant")
	}
}

// Reopening with the same account keeps access, but signing out or switching revokes it on disk.
func TestHistoryCLIAccountChange(t *testing.T) {
	for _, next := range []*spotify.Profile{nil, {UserID: "other"}} {
		a := historyApp(t)
		a.restored = true
		a.route = route{page: pageSettings}
		dir := a.historyDir
		a.settings.path = filepath.Join(dir, "settings.json")
		a.setCLIAccount(a.profile.UserID)
		job := a.playHistory().NewExport(a.historyAccount())
		a.exporting = job
		a.signedIn(&spotify.Profile{UserID: a.profile.UserID})
		if _, err := history.AuthorizedAccount(dir); err != nil || job.Check() != nil {
			t.Fatalf("same account lost access: %v", err)
		}
		a.signedIn(next)
		if _, err := history.AuthorizedAccount(dir); err == nil || job.Check() == nil || a.exporting != nil {
			t.Fatalf("grant or pending export survived switch to %v", next)
		}
	}
}
