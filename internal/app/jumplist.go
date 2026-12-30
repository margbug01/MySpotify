package app

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// The arguments the tasks of the jump list launch the app with.
const (
	argPlay   = "--play-pause"
	argSearch = "--search"
	argLiked  = "--liked"
)

// setJumpList gives the menu of the taskbar button its tasks (Windows).
// Windows keeps them once the app quits, and shows them for as long as the
// app is pinned: a task then starts the app.
func (a *app) setJumpList() {
	if runtime.GOOS != "windows" || a.win == nil || shotHook != nil {
		return
	}
	liked := spotify.Playlist{ID: spotify.LikedURI}
	if err := mygo.App.JumpList.SetTasks([]mygo.JumpListTask{
		{Title: l10n.T("播放/暂停"), Args: []string{argPlay}},
		{Title: l10n.T("搜索"), Args: []string{argSearch}},
		{Title: liked.DisplayName(), Args: []string{argLiked}},
	}); err != nil {
		log.Printf("jump list: %v", err)
	}
}

// startTask does the task the app was started with, if any.
func (a *app) startTask() {
	if len(os.Args) < 2 || shotHook != nil {
		return
	}
	a.runTask(os.Args[1:])
	// Done once: an update relaunches the app with the same arguments.
	os.Args = os.Args[:1]
}

// runTask does what a launch with args asks for. Without a task of the jump
// list among them, it shows the window.
func (a *app) runTask(args []string) {
	task := ""
	if len(args) > 0 {
		task = args[0]
	}
	switch {
	case task == argPlay && a.pl.Current() != nil:
		// As the key of a keyboard does, the window left as it is.
		a.pl.TogglePlay()
	case task == argPlay:
		// Just started, there is something to play once the session is back.
		a.playRestored = !a.restored
		a.showMain()
	case task == argSearch:
		a.nextFocus = true
		a.showMain()
	case task == argLiked && a.profile == nil:
		a.showMain()
		a.openLogin()
	case task == argLiked:
		a.goTo(route{page: pagePlaylist, playlist: spotify.LikedURI})
		a.showMain()
	default:
		a.showMain()
	}
	a.redraw()
}
