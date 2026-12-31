package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"vinyl/internal/history"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	history.CLISettings
	// Language is empty to follow the system, or zh-Hans / zh-Hant / en / es / it / ja.
	Language string `json:"language,omitempty"`
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual bool `json:"notchVirtual"`
	// NotchWidth is the open notch player's width in points, 0 for the
	// default (notchOpenW).
	NotchWidth float64 `json:"notchWidth,omitempty"`
	// NotchWing is how far the notch reaches out on each side as music
	// plays, in points, 0 for just enough for the cover and the levels.
	NotchWing float64 `json:"notchWing,omitempty"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// DeskLyrics floats the line sung over every app (desk); DeskLocked
	// lets clicks through it, but for the key that unlocks it.
	DeskLyrics bool `json:"deskLyrics"`
	DeskLocked bool `json:"deskLocked"`
	// DeskBarButton adds a shortcut to the player bar, independent of the window.
	DeskBarButton bool `json:"deskBarButton,omitempty"`
	// DeskHidePaused hides the desk lyrics while paused and shows them
	// again as the music plays.
	DeskHidePaused bool `json:"deskHidePaused,omitempty"`
	// DeskSize is "small" or "large", empty for the middle size; DeskColor
	// the id of the color words sung take (deskColors), empty for the
	// cover's; DeskUnder what shows under the line (deskUnders), empty for
	// its translation, else the next line.
	DeskSize  string `json:"deskSize,omitempty"`
	DeskColor string `json:"deskColor,omitempty"`
	DeskUnder string `json:"deskUnder,omitempty"`
	// DeskStyle is the id of the way the desktop lyrics show the line sung
	// (deskStyles), empty for words rising and dissolving.
	DeskStyle string `json:"deskStyle,omitempty"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// Theme is the id of a built-in color theme (colorThemes), empty for
	// the default palette following Appearance.
	Theme string `json:"theme,omitempty"`
	// NPAnim is how Now Playing opens and closes (npAnimOptions): empty or
	// "genie", "slide", "fade", or "none" to disable animation.
	NPAnim string `json:"npAnim,omitempty"`
	// NPAnimSpeed adjusts Now Playing's animation duration: "fast",
	// empty/"normal", or "slow".
	NPAnimSpeed string `json:"npAnimSpeed,omitempty"`
	// Zoom is how many times larger than usual the main window shows, 0 to
	// follow the system's text size.
	Zoom float64 `json:"zoom,omitempty"`
	// MyPlaylistGrid shows the listener's own and saved playlists in the
	// sidebar as a two-column grid of covers rather than a list.
	MyPlaylistGrid bool `json:"myPlaylistGrid"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// HighQuality plays tracks at the highest bitrate, 256k, where the
	// account is licensed to: Premium.
	HighQuality bool `json:"highQuality"`
	// EQ turns the equalizer on; EQGains is the gain of each of its six
	// bands, in dB.
	EQ      bool       `json:"eq,omitempty"`
	EQGains [6]float64 `json:"eqGains,omitempty"`
	// EQSaved are the curves the listener saved as presets of their own,
	// by the names they gave them.
	EQSaved []savedEQ `json:"eqSaved,omitempty"`
	// Normalize brings every song to the same loudness: "quiet", "normal"
	// or "loud" (normalizeLevels); "" plays them as they are.
	Normalize string `json:"normalize,omitempty"`
	// Crossfade is how many seconds a song overlaps the next, 0 for none.
	Crossfade float64 `json:"crossfade,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// PodcastRate is how fast episodes play, 0 at their own pace.
	PodcastRate float64 `json:"podcastRate,omitempty"`
	// Fog fills Now Playing's backdrop with fog of the cover's color,
	// rising and swelling with the bass: an experiment the listener turns
	// on.
	Fog bool `json:"fog"`
	// MVFill has music videos fill Now Playing, rather than show where
	// the cover goes; and MVLyrics shows the lines sung over them then.
	MVFill   bool `json:"mvFill"`
	MVLyrics bool `json:"mvLyrics"`
	// MVLeads is how many milliseconds the listener has the music videos
	// of songs, by their IDs, run ahead of them: the lyrics follow.
	MVLeads map[string]int64 `json:"mvLeads,omitempty"`
	// MVQueue shows the queue beside music videos filling Now Playing.
	MVQueue bool `json:"mvQueue"`
	// QuitOnClose quits the app as its window closes, rather than hiding
	// it as music plays on.
	QuitOnClose bool `json:"quitOnClose"`

	// CacheMB is how many megabytes the parts of tracks kept on disk may
	// take; 0 keeps none.
	CacheMB int `json:"cacheMB"`
	// CacheDir is the folder the listener chose for them, empty for the
	// app's cache directory.
	CacheDir string `json:"cacheDir,omitempty"`

	// AutoUpdate looks for a new version on opening and twice a day.
	AutoUpdate bool `json:"autoUpdate"`

	// Proxy is the proxy the listener set, as spotify.ParseProxy reads
	// it; empty goes by the system's.
	Proxy string `json:"proxy,omitempty"`
	// CDNDirect has songs, videos and pictures come past the proxy.
	CDNDirect bool `json:"cdnDirect,omitempty"`
	// Hotkeys are the global shortcuts the listener set, accelerators by
	// what they do (hotkeyActions).
	Hotkeys map[string]string `json:"hotkeys,omitempty"`

	path string // where they were loaded from, and are saved to
}

func defaultSettings() settings {
	return settings{NotchActivity: true, Appearance: "system", Volume: 0.8, CacheMB: 1024, MVLyrics: true, MVQueue: true, AutoUpdate: true}
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	s := defaultSettings()
	if path, err := settingsPath(); err == nil {
		if b, err := os.ReadFile(path); err == nil {
			if json.Unmarshal(b, &s) != nil {
				// An unrelated malformed setting mustn't hide a grant
				// the CLI can still read, or sign-out wouldn't revoke it.
				var access history.CLISettings
				if json.Unmarshal(b, &access) != nil {
					s.CLIAccount = ""
				}
			}
		}
		if s.CLIAccount != "" && history.CLIRevoked(filepath.Dir(path)) {
			s.CLIAccount = ""
		}
		s.path = path
	}
	if !supportedLanguage(s.Language) {
		s.Language = ""
	}
	if s.Theme != "" {
		if _, ok := lookupTheme(s.Theme); !ok {
			s.Theme = ""
		}
	}
	if !validNPAnim(s.NPAnim) {
		s.NPAnim = ""
	}
	if !validNPAnimSpeed(s.NPAnimSpeed) {
		s.NPAnimSpeed = ""
	}
	return s
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// setThemeSource sets the native window theme polarity; tests swap it out
// because mygo.Theme.SetSource requires the app event loop.
var setThemeSource = mygo.Theme.SetSource

// applyAppearance makes the windows light, dark, or follow the system. A
// custom color theme sets the window polarity to match its palette.
func (s settings) applyAppearance() {
	if th, ok := lookupTheme(s.Theme); ok {
		if th.dark {
			setThemeSource(mygo.ThemeDark)
		} else {
			setThemeSource(mygo.ThemeLight)
		}
		return
	}
	switch s.Appearance {
	case "light":
		setThemeSource(mygo.ThemeLight)
	case "dark":
		setThemeSource(mygo.ThemeDark)
	default:
		setThemeSource(mygo.ThemeSystem)
	}
}
