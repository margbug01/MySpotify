package mobile

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// The Android library links none of MyGo's phone runtime: its JNI_OnLoad
// wants MyGo's Java host, and with it in, the app crashed as it loaded the
// library (2026-12-27).
func TestAndroidLinksNoMyGoRuntime(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", ".")
	cmd.Env = append(os.Environ(), "GOOS=android", "GOARCH=arm64", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(strings.Fields(string(out)), "github.com/egoist/mygo/internal/mobile") {
		t.Fatal("mobile/ links MyGo's phone runtime: go through internal/player/desktop, not MyGo itself")
	}
}
