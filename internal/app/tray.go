package app

import (
	_ "embed"
	"fmt"
	"log"

	"github.com/egoist/mygo"

	"vinyl/internal/l10n"
	"vinyl/internal/shazam"
)

// trayIcon is the record, as small as the notification area shows it, and
// as a template: black and clear, which Windows draws white on a dark
// taskbar and macOS tints as its menu bar is (tools/icons.py draws it).
//
//go:embed tray.png
var trayIcon []byte

// newTray puts the app in the notification area, where it stays while its
// window is closed: a click shows the window, a right click the player's
// controls and a way to quit. It returns nil where there is none.
func (a *app) newTray() *mygo.Tray {
	name := appName
	t, err := mygo.NewTray(mygo.TrayOptions{ID: "main", Icon: trayIcon, IconIsTemplate: true, ToolTip: name})
	if err != nil {
		log.Printf("tray: %v", err)
		return nil
	}
	// The taskbar preview's buttons are drawn for the taskbar's mode.
	a.thumbDark = t.Dark()
	t.OnAppearanceChange(func() {
		a.thumbDark = t.Dark()
		a.redraw()
	})
	t.OnClick(a.showMain)
	t.OnRightClick(func() {
		run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
			return func(*mygo.MenuItem, *mygo.Window) {
				fn()
				a.redraw()
			}
		}
		toggle := l10n.T("播放")
		if a.pl.Playing() {
			toggle = l10n.T("暂停")
		}
		idle := a.pl.Current() == nil
		items := []*mygo.MenuItem{
			{Label: fmt.Sprintf(l10n.T("打开 %s"), name), Click: run(a.showMain)},
			mygo.Separator(),
			{Label: toggle, Disabled: idle, Click: run(func() { a.pl.TogglePlay() })},
			{Label: l10n.T("上一首"), Disabled: idle, Click: run(func() { a.pl.Prev() })},
			{Label: l10n.T("下一首"), Disabled: idle, Click: run(func() { a.pl.Next() })},
			mygo.Separator(),
		}
		if shazam.CanRecord {
			listen := l10n.T("听歌识曲")
			if a.listen.busy() {
				listen = l10n.T("停止识别")
			}
			items = append(items, &mygo.MenuItem{Label: listen, Click: run(a.listenFromTray)}, mygo.Separator())
		}
		if desk := a.deskMenu(run); desk != nil {
			items = append(append(items, desk...), mygo.Separator())
		}
		items = append(items, &mygo.MenuItem{Label: fmt.Sprintf(l10n.T("退出 %s"), name), Click: run(mygo.App.Quit)})
		t.SetMenu(mygo.NewMenu(items))
		// Without a menu, a click reaches OnClick.
		defer t.SetMenu(nil)
		t.PopUpMenu()
	})
	return t
}
