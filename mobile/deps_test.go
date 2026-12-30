package mobile

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// The phones' libraries link none of MyGo's phone runtime: on Android its
// JNI_OnLoad wants MyGo's Java host, and with it in, the app crashed as it
// loaded the library (2026-12-27); on iOS it is an app of its own.
func TestPhonesLinkNoMyGoRuntime(t *testing.T) {
	for goos, cgo := range map[string]string{"android": "0", "ios": "1"} {
		cmd := exec.Command("go", "list", "-deps", ".")
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=arm64", "CGO_ENABLED="+cgo)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(strings.Fields(string(out)), "github.com/egoist/mygo/internal/mobile") {
			t.Errorf("on %s mobile/ links MyGo's phone runtime: go through internal/player/desktop, not MyGo itself", goos)
		}
	}
}
