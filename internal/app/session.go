package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Where playback was left is kept in session.json in the user data
// directory: on quitting, and every little while as it plays, in case the
// app does not get to quit.

var sessionPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

type playbackSession struct {
	player.Session
	Source string  `json:"source,omitempty"`
	Filter string  `json:"source_filter,omitempty"`
	Sort   sortKey `json:"source_sort,omitempty"`
	Desc   bool    `json:"source_desc,omitempty"`
	DayLen int     `json:"source_day_len,omitempty"` // original queue length, without the date
}

// saveSession keeps where playback is, if it moved on since last kept.
func (a *app) saveSession() {
	if state := a.connect; state != nil && state.applying && len(state.queueChanges) != 0 {
		state.saveAfterQueue = true
		return
	}
	s, ok := a.pl.Session()
	if !ok {
		return
	}
	saved := playbackSession{Session: s, Source: a.activeSourceID()}
	if saved.Source != "" {
		saved.Filter, saved.Sort, saved.Desc = a.playSource.filter, a.playSource.sort, a.playSource.desc
	} else if s.QueueAccount != "" && s.Radio == "" && a.playSource.dayLen <= len(s.Queue) {
		saved.DayLen = a.playSource.dayLen
	}
	b, err := json.Marshal(saved)
	if err != nil || string(b) == a.savedSession {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if os.WriteFile(path+".part", b, 0o600) == nil && os.Rename(path+".part", path) == nil {
		a.savedSession = string(b)
	}
}

// sessionEvery is how long after playback changed, and how often as it
// plays, the session is kept.
const sessionEvery = 30 * time.Second

// keepSession saves the session a while after playback changed, and every
// while again as it plays. Paused, nothing is due, and the app sleeps.
func (a *app) keepSession() {
	if a.sessionDue {
		return
	}
	a.sessionDue = true
	sessionAfter(sessionEvery, func() {
		a.sessionDue = false
		a.saveSession()
		if a.pl.Playing() {
			a.keepSession()
		}
	})
}

// sessionAfter runs fn on the main thread after d, without redrawing a
// window as Update would.
var sessionAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// restoreSession picks up playback where it was left, paused, once the
// listener's session is back: the songs they may play depend on it.
func (a *app) restoreSession() {
	if a.restored {
		return
	}
	a.restored = true
	// Something plays already: the listener chose it while the app could
	// not sign in, and it stays.
	if a.pl.Current() != nil {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s playbackSession
	if json.Unmarshal(b, &s) != nil {
		return
	}
	// Earlier calendar builds kept just the length. There is no safe
	// account to restore those unidentified queues to.
	if s.QueueAccount != "" && s.QueueAccount != a.historyAccount() || s.DayLen > 0 && s.QueueAccount == "" {
		return
	}
	a.savedSession = string(b)
	if s.Source == "" && s.Radio == "" && s.DayLen > 0 && s.DayLen <= len(s.Queue) {
		// Restore can notify the session saver as it cues the track.
		a.playSource = playSource{dayLen: s.DayLen}
	}
	a.pl.Restore(s.Session)
	if s.Source != "" && a.pl.Current() != nil {
		a.setPlaySource(s.Source, a.pl.Queue(), s.Filter, s.Sort, s.Desc)
	} else if a.pl.Current() == nil {
		a.playSource = playSource{}
	}
	if s.Radio != "" && a.pl.Current() != nil {
		a.pl.AttachRadio(s.Radio, a.radioFeed())
	}
}

// homeSnapshot is what the home page and the sidebar showed, kept in
// home.json to show at once as the app starts again, while it signs in and
// loads them anew: that takes seconds, ten and more on the first start of
// the web player.
type homeSnapshot struct {
	Profile   *spotify.Profile
	Sections  []spotify.HomeSection
	Shortcuts []spotify.HomeItem
	Charts    []spotify.Playlist
	Daily     []spotify.Track
	Mine      []spotify.Playlist
	Saved     []spotify.Playlist
	Followed  []spotify.ArtistCard
	Language  string
}

// keepHome saves what the home page and the sidebar show; signed out, it
// forgets what they showed.
func (a *app) keepHome() {
	if a.homeFile == "" {
		return
	}
	if a.profile == nil {
		os.Remove(a.homeFile)
		return
	}
	b, err := json.Marshal(homeSnapshot{a.profile, a.homeSections, a.homeShortcuts, a.charts, a.daily, a.mine, a.saved, a.followed, l10n.Language()})
	if err != nil {
		return
	}
	if os.WriteFile(a.homeFile+".part", b, 0o600) == nil {
		os.Rename(a.homeFile+".part", a.homeFile)
	}
}

// restoreHome shows what keepHome saved, until it loads again.
func (a *app) restoreHome() {
	b, err := os.ReadFile(a.homeFile)
	if err != nil {
		return
	}
	var s homeSnapshot
	if json.Unmarshal(b, &s) != nil || s.Profile == nil {
		return
	}
	a.profile = s.Profile
	a.checkCLIAccount(a.profile)
	a.mine, a.saved, a.followed = s.Mine, s.Saved, s.Followed
	// Older snapshots were always Chinese. Keep account data across languages,
	// but wait for fresh localized headings rather than showing the old ones.
	if s.Language == l10n.Language() || s.Language == "" && l10n.Language() == l10n.LangZHCN {
		a.homeSections, a.homeShortcuts = s.Sections, s.Shortcuts
		a.charts, a.daily = s.Charts, s.Daily
	}
}
