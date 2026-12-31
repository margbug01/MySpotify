package mobile

import (
	"bytes"
	"fmt"
	"testing"
)

// Free-form failures, including multiline responses, never reach the shared file.
func TestDiagnosticLog(t *testing.T) {
	var out bytes.Buffer
	w := diagnosticWriter{&out}
	for _, line := range []string{"Cookie: private", "connect: access_token=private", "player: https://name:private@example.test", "app: failed: search for private", "app: signed in\nprivate"} {
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w, "app: request failed: 42")
	if out.String() != "app: request failed: 42\n" {
		t.Fatal("log contains a private value or lost the safe error code")
	}
}
