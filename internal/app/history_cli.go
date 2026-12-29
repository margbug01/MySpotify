package app

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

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
	if err := a.settings.save(); err != nil {
		a.settings.CLIAccount = before
		log.Printf("save CLI access: %v", err)
		a.toast = l10n.T("无法保存 CLI 访问设置，请检查设置文件权限")
	}
}

// Closing the player keeps the grant. Signing out or changing accounts revokes it.
func (a *app) checkCLIAccount(prof *spotify.Profile) {
	if id := a.settings.CLIAccount; id != "" && (prof == nil || prof.UserID != id) {
		a.setCLIAccount("")
		// Never restore a previous account's permission on the next settings save,
		// even if this write failed.
		a.settings.CLIAccount = ""
	}
}
