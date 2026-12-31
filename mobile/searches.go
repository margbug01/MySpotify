package mobile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

var searchesMu sync.Mutex

func searchesFile() string { return filepath.Join(dir, "searches.json") }

func searches() []string {
	b, _ := os.ReadFile(searchesFile())
	var recent []string
	if json.Unmarshal(b, &recent) != nil || recent == nil {
		return []string{}
	}
	return recent
}

// RecentSearches returns a JSON array, most recent first.
func RecentSearches() string {
	searchesMu.Lock()
	defer searchesMu.Unlock()
	b, _ := json.Marshal(searches())
	return string(b)
}

// NoteSearch remembers a submitted query or one whose result was opened.
func NoteSearch(q string) {
	if q = strings.TrimSpace(q); q != "" {
		updateSearches(q, true)
	}
}

// ForgetSearch removes one query, or the entire history for an empty string.
func ForgetSearch(q string) { updateSearches(q, false) }

func updateSearches(q string, add bool) {
	searchesMu.Lock()
	defer searchesMu.Unlock()
	path := searchesFile()
	if q == "" {
		os.Remove(path)
		return
	}
	recent := slices.DeleteFunc(searches(), func(s string) bool { return strings.EqualFold(s, q) })
	if add {
		recent = append([]string{q}, recent[:min(len(recent), 9)]...)
	}
	b, _ := json.Marshal(recent)
	if os.WriteFile(path+".part", b, 0o600) == nil {
		os.Rename(path+".part", path)
	}
	os.Remove(path + ".part")
}
