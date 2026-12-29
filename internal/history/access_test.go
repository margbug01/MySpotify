package history

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A query could combine A's stale settings with B's removal of the revocation marker and send another chunk.
func TestRegrantDuringRevokedRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"cliHistoryAccount":"A"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetCLIRevoked(dir, true); err != nil {
		t.Fatal(err)
	}
	// Stop a stale read just after it sees A, until B's grant has fully
	// replaced it. The pre-read veto can also reject A without any read.
	read, resume := make(chan struct{}), make(chan struct{})
	snapshot := func(path string) ([]byte, error) {
		b, err := os.ReadFile(path)
		close(read)
		<-resume
		return b, err
	}
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- WriteJSONL(&out, []Record{Action{Account: "A", ID: "private"}}, func() error {
			if account, err := authorizedAccount(dir, snapshot); err != nil || account != "A" {
				return errors.New("no longer authorized")
			}
			return nil
		})
	}()
	var denied error
	var paused bool
	select {
	case <-read:
		paused = true
	case denied = <-done:
	}
	if err := os.WriteFile(path, []byte(`{"cliHistoryAccount":"B"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetCLIRevoked(dir, false); err != nil {
		t.Fatal(err)
	}
	close(resume)
	if paused {
		denied = <-done
	}
	if denied == nil || out.Len() != 0 {
		t.Fatalf("sent old account after regrant: %q", &out)
	}
	if account, err := AuthorizedAccount(dir); err != nil || account != "B" {
		t.Fatalf("new grant %q: %v", account, err)
	}
	// Revocation can also arrive while reading the newly authorized account.
	account, err := authorizedAccount(dir, func(path string) ([]byte, error) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := SetCLIRevoked(dir, true); err != nil {
			t.Fatal(err)
		}
		return b, nil
	})
	if err == nil || account != "" {
		t.Fatalf("revoked while reading: %q, %v", account, err)
	}
}
