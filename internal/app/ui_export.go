package app

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/history"
	"vinyl/internal/l10n"
)

var askHistoryExport = mygo.Dialog.Message
var saveHistoryAs = mygo.Dialog.Save

func (a *app) cancelExport() {
	if a.exporting != nil {
		a.exporting.Cancel()
		a.exporting = nil
	}
}

// Keep the account and log paths chosen before opening the save dialog.
func (a *app) exportHistory() {
	e := a.playHistory().NewExport(a.historyAccount())
	a.exporting = e
	win := a.win
	go func() {
		message, err := saveHistory(e, win)
		a.post(func() {
			if a.exporting != e {
				return
			}
			a.exporting = nil
			if err != nil {
				log.Printf("export history: %v", err)
				a.toast = l10n.T("导出失败，请重试")
			} else if message != "" {
				a.toast = message
			}
		})
	}()
}

func saveHistory(e *history.Export, win *mygo.Window) (string, error) {
	title := l10n.T("导出听歌数据")
	h, err := e.Read()
	if err != nil {
		return "", err
	}
	include := false
	if h.HasUnassigned() {
		choice, err := askHistoryExport(mygo.MessageOptions{
			Parent: win, Message: title,
			Detail:        l10n.T("本机还有一些旧播放记录，无法确定属于哪个账号。"),
			CheckboxLabel: l10n.T("包含无账号标记的旧播放记录（可能来自其他账号）"),
			Buttons:       []string{l10n.T("选择保存位置…"), l10n.T("取消")}, CancelButton: 1,
		})
		if err != nil || choice.Button != 0 {
			return "", err
		}
		include = choice.CheckboxChecked
	}
	rows := h.Records(include)
	if err := e.Check(); err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return l10n.T("没有可导出的记录"), nil
	}
	path, err := saveHistoryAs(mygo.SaveDialogOptions{
		Parent: win, Title: title, CreateDirectories: true,
		DefaultPath: appName + "-" + time.Now().Format("2006-01-02") + ".jsonl",
		Filters:     []mygo.FileFilter{{Name: "JSON Lines", Extensions: []string{"jsonl"}}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := e.Write(path, rows); err != nil {
		return "", err
	}
	return fmt.Sprintf(l10n.T("已导出 %d 条记录"), len(rows)), nil
}
