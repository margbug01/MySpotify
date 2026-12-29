// Command myspotify-cli queries the local history without starting the player.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/history"
)

func main() {
	// Match MyGo's PathUserData, including the original name of the player.
	dir, err := os.UserConfigDir()
	if err == nil {
		err = run(filepath.Join(dir, "Vinyl"), os.Args[1:], os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "myspotify-cli:", err)
		os.Exit(1)
	}
}

func run(dir string, args []string, out io.Writer) error {
	var q query
	var all bool
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Func("from", "开始时间（含）", dateFlag(&q.from))
	fs.Func("to", "结束时间（不含）", dateFlag(&q.to))
	fs.Func("type", "记录类型 play 或 action", func(s string) error {
		if s != "play" && s != "action" {
			return errors.New("请指定 play 或 action")
		}
		q.kind = s
		return nil
	})
	fs.Func("artist", "歌手名（部分匹配）", nameFlag(&q.artist))
	fs.Func("track", "歌曲名（部分匹配）", nameFlag(&q.track))
	fs.Func("limit", "仅返回最近 N 条匹配记录", func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return errors.New("请指定正整数")
		}
		q.limit = n
		return nil
	})
	fs.BoolVar(&all, "all", false, "所有时间的全部匹配记录，不能与 --limit、--from 或 --to 同用")
	help := func() {
		fmt.Fprintln(out, "用法：myspotify-cli history [选项]")
		fmt.Fprintln(out, "按时间从早到晚输出当前授权账号的 JSONL。默认返回最近 100 条，指定时间范围时默认不限条数。")
		fmt.Fprintln(out, "时间可用本地日期 YYYY-MM-DD 或带时区的 RFC 3339 时间。")
		fs.SetOutput(out)
		fs.PrintDefaults()
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		help()
		return nil
	}
	if args[0] != "history" {
		return fmt.Errorf("未知命令 %q，请使用 myspotify-cli --help", args[0])
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			help()
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("多余的参数 %q", fs.Arg(0))
	}
	if !q.from.IsZero() && !q.to.IsZero() && !q.from.before(q.to) {
		return errors.New("--from 必须早于 --to")
	}
	hasRange := !q.from.IsZero() || !q.to.IsZero()
	if all && (hasRange || q.limit != 0) {
		return errors.New("--all 不能与 --limit、--from 或 --to 同用")
	}
	if !all && !hasRange && q.limit == 0 {
		q.limit = 100
	}
	return q.write(dir, out)
}

func (q query) write(dir string, out io.Writer) error {
	account, err := history.AuthorizedAccount(dir)
	if err != nil {
		return err
	}
	h, err := history.Read(dir, account)
	if err != nil {
		return err
	}
	rows := slices.DeleteFunc(h.Records(false), func(r history.Record) bool { return !q.matches(r) })
	if q.limit > 0 && len(rows) > q.limit {
		rows = rows[len(rows)-q.limit:]
	}
	// Recheck after scanning and before each buffered write, including
	// when the consumer of a long query blocks partway through.
	return history.WriteJSONL(out, rows, func() error {
		current, err := history.AuthorizedAccount(dir)
		if err != nil {
			return err
		}
		if current != account {
			return errors.New("授权账号已变更，请重新查询")
		}
		return nil
	})
}

func nameFlag(dst *string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("名称不能为空")
		}
		*dst = strings.TrimSpace(s)
		return nil
	}
}

func dateFlag(dst *bound) func(string) error {
	return func(s string) error {
		t, err := time.Parse(time.DateOnly, s)
		dateOnly := err == nil
		if err != nil {
			t, err = time.Parse(time.RFC3339, s)
		}
		if err != nil || t.IsZero() {
			return errors.New("请使用 YYYY-MM-DD 或 RFC 3339 时间")
		}
		*dst = bound{Time: t, dateOnly: dateOnly}
		return nil
	}
}
