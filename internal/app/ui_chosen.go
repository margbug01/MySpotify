package app

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// Several songs of a list chosen at once (#72): Cmd-click (Ctrl-click off
// the Mac) adds a song or takes it out, Shift-click chooses those from the
// one last picked, Cmd+A all and Esc none. A plain click plays, as ever,
// and chooses none. The menu of a song chosen acts on all of them, and
// dragging one moves them all.

// chosenKey names the song at the place at of a list for the choice: its
// place in the playlist, which follows it as it moves, or else the place.
func chosenKey(tr *spotify.Track, at int) string {
	if tr.UID != "" {
		return tr.UID
	}
	return "#" + strconv.Itoa(at)
}

// pick does what a click with mods on the song keyed key does to the
// choice, keys returning those of the rows shown, in order; it reports
// whether it was a plain click, which plays the song.
func (a *app) pick(mods ui.Modifiers, key string, shown func() []string) bool {
	switch {
	case mods&ui.Shift != 0:
		keys := shown()
		from := slices.Index(keys, a.chosenFrom)
		to := slices.Index(keys, key)
		if from < 0 {
			from, a.chosenFrom = to, key
		}
		a.chosen.Clear()
		for _, k := range keys[min(from, to) : max(from, to)+1] {
			a.chosen.Add(k)
		}
	case mods&ui.Cmd != 0:
		if a.chosen.Has(key) {
			a.chosen.Remove(key)
		} else {
			a.chosen.Add(key)
		}
		a.chosenFrom = key
	default:
		a.chosen.Clear()
		a.chosenFrom = key
		return true
	}
	return false
}

// chooseKeys has Cmd+A choose all the rows shown, keys returning their
// keys, and Esc none.
func (a *app) chooseKeys(c *ui.Context, keys func() []string) {
	if a.nowPlaying {
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyA) {
		for _, k := range keys() {
			a.chosen.Add(k)
		}
	}
	if a.chosen.Len() > 0 && c.Shortcut(0, ui.KeyEscape) {
		a.chosen.Clear()
	}
}

// chosenSongs returns the songs of tracks chosen, in their order.
func (a *app) chosenSongs(tracks []spotify.Track) []spotify.Track {
	var songs []spotify.Track
	for i := range tracks {
		if tracks[i].ID != "" && a.chosen.Has(chosenKey(&tracks[i], i)) {
			songs = append(songs, tracks[i])
		}
	}
	return songs
}

// chosenRows returns the rows to drag, as ListState.Reorder passes them, of
// the list of tracks under its header: all those chosen, when the row
// dragged is one of them, else the rows as they are.
func (a *app) chosenRows(tracks []spotify.Track, rows []int) []int {
	if len(rows) != 1 || rows[0] < 1 || rows[0] > len(tracks) || !a.chosen.Has(chosenKey(&tracks[rows[0]-1], rows[0]-1)) {
		return rows
	}
	var all []int
	for i := range tracks {
		if a.chosen.Has(chosenKey(&tracks[i], i)) {
			all = append(all, i+1)
		}
	}
	return all
}

// chosenItems is the menu of the songs chosen: queueing them, and putting
// them in a playlist or taking them out of pid, the one they are listed in.
// The choice is over once one is chosen.
func (a *app) chosenItems(songs []spotify.Track, pid, account string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.Item(l10n.Count("chosenSongCount", len(songs))).Disabled(true)
		m.Separator()
		if m.Item(l10n.T("添加到待播清单")).Chosen() {
			queued := a.pl.Current() != nil
			if !queued && account != "" {
				// Send one play request, even if Connect has not yet supplied
				// the first song by the time we queue the second.
				tracks := slices.DeleteFunc(slices.Clone(songs), func(tr spotify.Track) bool { return !tr.Playable() })
				a.pl.PlayAccountQueue(account, tracks, 0)
			} else {
				for _, tr := range songs {
					if tr.Playable() {
						a.pl.QueueTrack(tr, false, account)
					}
				}
			}
			if queued && a.toast == "" {
				a.toast = l10n.T("已添加到待播清单")
			}
			a.chosen.Clear()
		}
		a.playlistItems(m, songs, pid)
	}
}
