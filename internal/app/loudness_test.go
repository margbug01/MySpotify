package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Choosing a level in the settings keeps it; a song heard is known as loud
// as measured the next time, and one never heard is guessed as loud as the
// middle of those heard, or as most are mastered before any.
func TestNormalizeLevelAndLoudness(t *testing.T) {
	defer func(was bool) { eqHere = was }(eqHere)
	eqHere = true
	a, _ := updateApp(nil, nil)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := settingsTester(a)
	if err := tt.Click("响亮"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if json.Unmarshal(b, &saved); a.settings.Normalize != "loud" || saved.Normalize != "loud" {
		t.Fatalf("chose loud: %q, saved %q", a.settings.Normalize, saved.Normalize)
	}

	if l, known := a.loudnessOf("x"); known || l != typicalLoudness {
		t.Fatalf("nothing heard: %v %v", l, known)
	}
	a.heardLoudness("a", -7.04)
	a.heardLoudness("b", -12)
	a.heardLoudness("c", -10)
	if l, known := a.loudnessOf("a"); !known || l != -7 {
		t.Fatalf("heard: %v %v", l, known)
	}
	if l, known := a.loudnessOf("x"); known || l != -10 {
		t.Fatalf("not heard: %v %v", l, known)
	}
}
