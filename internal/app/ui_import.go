package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/history"
	"vinyl/internal/history/spotifyimport"
	"vinyl/internal/l10n"
)

var openHistoryFile = mygo.Dialog.Open
var askUndoImport = mygo.Dialog.Message
var importPost = (*app).post

// The UI owns preview. A worker may wait for the user's answer, but never
// needs a view or the UI thread to clean up on sign-out or quit.
type importJob struct {
	cancel  context.CancelFunc
	preview *history.Preview
	confirm chan struct{}
}

func (a *app) cancelImports() {
	if a.importing != nil {
		a.importing.cancel()
		a.importing = nil
	}
	a.batches = nil
}

type batchTask func(context.Context, *history.Log, string, *importJob) (string, bool, error)

func (a *app) runBatchTask(task batchTask) {
	if a.importing != nil {
		return
	}
	h, account := &a.playHistory().Log, a.historyAccount()
	ctx, cancel := context.WithCancel(context.Background())
	job := &importJob{cancel: cancel, confirm: make(chan struct{}, 1)}
	a.importing = job
	go func() {
		defer cancel()
		message, changed, err := task(ctx, h, account, job)
		var batches []history.Batch
		if !changed && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			batches, err = history.Batches(h.Dir, account)
		}
		importPost(a, func() {
			if a.importing != job || account != a.historyAccount() {
				return
			}
			a.importing = nil
			if changed {
				a.resetStats()
				if a.route.page == pageStats {
					a.loadStats()
				}
			}
			switch {
			case errors.Is(err, context.Canceled):
				return
			case errors.Is(err, spotifyimport.ErrAccount):
				a.toast = l10n.T("文件属于其他账号，无法导入")
			case errors.Is(err, spotifyimport.ErrLimit):
				a.toast = l10n.T("文件过大，请分批导入")
			case err != nil:
				a.toast = l10n.T("处理听歌数据失败，请检查文件和权限")
			default:
				a.batches = batches
				if len(batches) == 0 && message == "" {
					message = l10n.T("没有已导入的批次")
				}
				a.toast = message
			}
		})
	}()
}

func (a *app) chooseHistoryFile() {
	win := a.win
	a.runBatchTask(func(ctx context.Context, h *history.Log, account string, job *importJob) (string, bool, error) {
		paths, err := openHistoryFile(mygo.OpenDialogOptions{
			Parent: win, Title: l10n.T("导入听歌数据"),
			Filters: []mygo.FileFilter{{Name: "MySpotify / Spotify", Extensions: []string{"jsonl", "zip", "json"}}},
		})
		if err != nil {
			return "", false, err
		}
		if len(paths) == 0 {
			return "", false, context.Canceled
		}
		b, err := h.Import(ctx, paths[0], account, func(p history.Preview) bool {
			importPost(a, func() {
				if a.importing == job && ctx.Err() == nil {
					job.preview = &p
				}
			})
			select {
			case <-ctx.Done():
				return false
			case <-job.confirm:
				return true
			}
		})
		if err != nil || b.ID == "" {
			return "", false, err
		}
		return l10n.T("已导入听歌数据"), true, nil
	})
}

func (a *app) editBatch(b history.Batch, undo bool) {
	win := a.win
	a.runBatchTask(func(ctx context.Context, h *history.Log, account string, job *importJob) (string, bool, error) {
		if !undo {
			err := h.SetSeparate(ctx, account, b.ID, !b.Separate)
			return "", err == nil, err
		}
		result, err := askUndoImport(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageWarning, Message: l10n.T("撤销这次导入？"),
			Detail:  batchLabel(b) + "\n" + l10n.T("保留本机记录和其他批次中的记录。"),
			Buttons: []string{l10n.T("取消"), l10n.T("撤销")}, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err != nil {
			return "", false, err
		}
		if result.Button != 1 {
			return "", false, context.Canceled
		}
		err = h.UndoImport(ctx, account, b.ID)
		return l10n.T("已撤销导入"), err == nil, err
	})
}

func batchLabel(b history.Batch) string {
	if b.Damaged {
		return l10n.T("导入清单损坏") + " · " + b.ID[max(0, len(b.ID)-10):]
	}
	name := "Spotify"
	if b.Source == "myspotify" {
		name = "MySpotify"
	}
	if !b.ImportedAt.IsZero() {
		name += " · " + b.ImportedAt.Local().Format(time.DateTime)
	}
	return name
}

func batchDetail(b history.Batch) string {
	if b.Damaged {
		return l10n.T("撤销这批数据后，可从原文件重新导入。")
	}
	counts := fmt.Sprintf(l10n.T("播放 %d 条，操作 %d 条，未归属播放 %d 条"), b.Plays, b.Actions, b.Unassigned)
	if b.From.IsZero() {
		return counts
	}
	return b.From.Local().Format(time.DateOnly) + " – " + b.To.Local().Format(time.DateOnly) + "\n" + counts
}

func previewDetail(p history.Preview) string {
	lines := []string{batchDetail(p.Batch)}
	if p.AlreadyImported {
		lines = append(lines, l10n.T("已导入相同的档案"))
	} else if p.Plays+p.Actions > 0 {
		lines = append(lines, fmt.Sprintf(l10n.T("相同记录 %d 条，跨来源疑似重合 %d 条"), p.Duplicates, p.Possible))
	}
	if p.Source == "spotify" {
		s := p.Spotify
		lines = append(lines, fmt.Sprintf(l10n.T("已排除私密播放 %d 条、播客 %d 条、视频 %d 条、有声书 %d 条、未知内容 %d 条"), s.Private, s.Podcasts, s.Videos, s.Audiobooks, s.Unknown))
	}
	return strings.Join(lines, "\n")
}

func (a *app) importRows(c *ui.Context, row func(string, string, func())) {
	job := a.importing
	if job == nil {
		row(l10n.T("导入听歌数据"), l10n.T("选择 MySpotify 档案（JSONL）或 Spotify 下载包（ZIP、JSON），预览后合并"), func() {
			label := l10n.T("管理")
			if len(a.batches) > 0 {
				label = l10n.T("收起")
			}
			ui.Button(c.Key("imports"), label).OnClick(func() {
				if len(a.batches) > 0 {
					a.batches = nil
					return
				}
				a.runBatchTask(func(context.Context, *history.Log, string, *importJob) (string, bool, error) { return "", false, nil })
			})
			ui.Button(c.Key("import"), l10n.T("导入")).OnClick(a.chooseHistoryFile)
		})
	} else if p := job.preview; p != nil {
		row(batchLabel(p.Batch)+" → "+l10n.T("账号")+" "+p.Account, previewDetail(*p), func() {
			canImport := !p.AlreadyImported && p.Plays+p.Actions > 0
			label := l10n.T("关闭")
			if canImport {
				label = l10n.T("取消")
			}
			ui.Button(c.Key("dismiss-import"), label).OnClick(job.cancel)
			if canImport {
				ui.PrimaryButton(c.Key("confirm-import"), l10n.T("确认导入")).OnClick(func() {
					job.preview = nil
					job.confirm <- struct{}{}
				})
			}
		})
	} else {
		row(l10n.T("正在处理听歌数据……"), "", func() {
			ui.Button(c.Key("cancel-import"), l10n.T("取消")).OnClick(job.cancel)
		})
	}
	for _, b := range a.batches {
		row(batchLabel(b), batchDetail(b), func() {
			label := l10n.T("分开显示")
			if b.Separate {
				label = l10n.T("合并显示")
			}
			if b.Plays > 0 {
				ui.Button(c.Key("split-"+b.ID), label).Disabled(job != nil).OnClick(func() { a.editBatch(b, false) })
			}
			ui.Button(c.Key("undo-"+b.ID), l10n.T("撤销")).Disabled(job != nil).OnClick(func() { a.editBatch(b, true) })
		})
	}
}
