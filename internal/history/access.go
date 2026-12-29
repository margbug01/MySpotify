package history

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// CLISettings is the only part of settings.json the standalone reader needs.
// Absence of an explicit account grants no access, including to older logs.
type CLISettings struct {
	CLIAccount string `json:"cliHistoryAccount,omitempty"`
}

// A read-only settings.json can leave the old account on disk. A separate
// veto survives restart and takes precedence until an explicit new grant.
const cliVeto = "cli-history.revoked"

func CLIRevoked(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, cliVeto))
	return !os.IsNotExist(err)
}

func SetCLIRevoked(dir string, revoked bool) error {
	path := filepath.Join(dir, cliVeto)
	if !revoked {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func AuthorizedAccount(dir string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	var s CLISettings
	if err == nil {
		if err := json.Unmarshal(b, &s); err != nil {
			return "", err
		}
	}
	if s.CLIAccount == "" || CLIRevoked(dir) {
		return "", errors.New("未授权读取听歌数据，请在 MySpotify 的「设置 → 账号」中开启 CLI 访问")
	}
	return s.CLIAccount, nil
}
