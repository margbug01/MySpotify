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
	if s.CLIAccount == "" {
		return "", errors.New("未授权读取听歌数据，请在 MySpotify 的「设置 → 账号」中开启 CLI 访问")
	}
	return s.CLIAccount, nil
}
