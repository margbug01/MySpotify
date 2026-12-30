package spotify

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// harmonyTaggedFromJS and clientVersionFromHTML read the live web player's
// Harmony and client versions, tolerating missing or differently ordered
// fields.
func TestLiveWebVersionExtraction(t *testing.T) {
	if got := harmonyTaggedFromJS(`A:{tagged:"4.83.0-2ceb6ec9e",version:"4.83.0",revision:"2ceb6ec9e"}`); got != "4.83.0-2ceb6ec9e" {
		t.Errorf("tagged-first = %q", got)
	}
	if got := harmonyTaggedFromJS(`A:{version:"4.84.0",tagged:"4.84.0-abcdef123",revision:"abcdef123"}`); got != "4.84.0-abcdef123" {
		t.Errorf("version-first = %q", got)
	}
	if got := harmonyTaggedFromJS(`tagged:"4.85.0-123456789"`); got != "4.85.0-123456789" {
		t.Errorf("bare tagged = %q", got)
	}
	if got := harmonyTaggedFromJS(`nothing here`); got != "" {
		t.Errorf("absent tagged = %q, want empty", got)
	}

	b64 := base64.StdEncoding.EncodeToString([]byte(`{"clientVersion":"1.3.17.472.gfb79b4220c5a","buildVersion":"x"}`))
	if got := clientVersionFromHTML(`<script id="appServerConfig" type="text/plain">` + b64 + `</script>`); got != "1.3.17.472.gfb79b4220c5a" {
		t.Errorf("base64 appServerConfig clientVersion = %q", got)
	}
	if got := clientVersionFromHTML(`<script type="application/json" id="appServerConfig">{"clientVersion":"1.3.18.1"}</script>`); got != "1.3.18.1" {
		t.Errorf("raw JSON appServerConfig clientVersion = %q", got)
	}
	if got := clientVersionFromHTML(`<script id="appServerConfig">not-base64-not-json</script>`); got != "" {
		t.Errorf("garbage appServerConfig = %q, want empty", got)
	}
	if got := clientVersionFromHTML(`<html>no config</html>`); got != "" {
		t.Errorf("missing appServerConfig = %q, want empty", got)
	}
}

// LoadOps reads both legacy bare-map files and the version-carrying format,
// applying stored web versions only from the latter.
func TestLoadOpsReadsVersionsAndLegacyHashes(t *testing.T) {
	opsMu.RLock()
	oldOps := maps.Clone(ops)
	opsMu.RUnlock()
	oldFile := OpsFile
	_, oldSDK, oldClient := CurrentHarmonyVersion(), CurrentHarmonySDKID(), CurrentClientVersion()
	defer func() {
		opsMu.Lock()
		ops = oldOps
		opsMu.Unlock()
		OpsFile = oldFile
		setWebVersions(strings.TrimPrefix(oldSDK, "harmony:"), oldClient)
	}()

	h := strings.Repeat("d", 64)
	OpsFile = filepath.Join(t.TempDir(), "queries.json")
	os.WriteFile(OpsFile, []byte(`{"searchTracks":"`+h+`"}`), 0o600)
	LoadOps()
	if opHash("searchTracks") != h {
		t.Fatal("legacy ops map hash not loaded")
	}

	b, _ := json.Marshal(opsFileData{
		Queries:       map[string]string{"home": h},
		ClientVersion: "1.3.99.test",
		HarmonyTagged: "4.99.0-deadbeef0",
	})
	os.WriteFile(OpsFile, b, 0o600)
	LoadOps()
	if opHash("home") != h || CurrentClientVersion() != "1.3.99.test" ||
		CurrentHarmonySDKID() != "harmony:4.99.0-deadbeef0" || CurrentHarmonyVersion() != "4.99.0" {
		t.Fatalf("struct ops load: home=%q client=%q sdk=%q ver=%q", opHash("home"), CurrentClientVersion(), CurrentHarmonySDKID(), CurrentHarmonyVersion())
	}
}
