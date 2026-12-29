package app

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"vinyl/internal/history"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// MyGo places platform resources beside the executable, or in Contents/Resources.
func bundledCLI() string {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return ""
	}
	name := "myspotify-cli"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	return ""
}

func (a *app) setCLIAccount(id string) {
	before := a.settings.CLIAccount
	a.settings.CLIAccount = id
	err := a.settings.save()
	if id == "" {
		// Never restore the previous grant on the next settings save.
		if err != nil {
			log.Printf("save CLI revocation: %v", err)
			err = history.SetCLIRevoked(a.historyDir, true)
		}
		a.cliRevokePending = err != nil
		if err != nil {
			log.Printf("revoke CLI access: %v", err)
			a.toast = l10n.T("CLI 仍可能读取之前的账号，请检查文件权限后重试撤权")
		}
		return
	}
	if err == nil {
		err = history.SetCLIRevoked(a.historyDir, false)
	}
	if err != nil {
		a.settings.CLIAccount = before
		log.Printf("save CLI access: %v", err)
		a.toast = l10n.T("无法保存 CLI 访问设置，请检查设置文件权限")
	}
}

// Closing the player keeps the grant. Signing out or changing accounts revokes it.
func (a *app) checkCLIAccount(prof *spotify.Profile) {
	if id := a.settings.CLIAccount; a.cliRevokePending || id != "" && (prof == nil || prof.UserID != id) {
		a.setCLIAccount("")
	}
}
