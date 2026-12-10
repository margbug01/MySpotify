package qtweb

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"vinyl/internal/l10n"
)

//go:embed host.py
var hostScript []byte

func enabled() bool {
	if backend := os.Getenv("MYSPOTIFY_LINUX_WEBVIEW"); backend != "" {
		return backend == "qt"
	}
	return runtime.GOARCH == "amd64" && os.Getenv("MYSPOTIFY_LINUX_CHROME") != "1"
}

// findWidevineCDM looks for a Chromium-compatible Widevine CDM on this machine.
// QtWebEngine loads this library directly through its Chromium CDM ABI, so a
// Gecko/GMP CDM from LibreWolf or Firefox cannot be used here even if DRM is
// enabled there. Spotify's own cached CDM is byte-identical to Chrome's and is
// tried first, so Google Chrome is no longer required just to supply the CDM.
func findWidevineCDM() (string, error) {
	const name = "libwidevinecdm.so"
	if p := os.Getenv("MYSPOTIFY_LINUX_CDM"); p != "" {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, nil
		}
	}
	var patterns []string
	if home, err := os.UserHomeDir(); err == nil {
		patterns = append(patterns, filepath.Join(home, ".cache", "spotify", "WidevineCdm", "*", "_platform_specific", "linux_x64", name))
	}
	for _, base := range []string{"/opt/google/chrome", "/opt/chromium", "/opt/microsoft/msedge", "/opt/brave.com", "/opt/vivaldi", "/opt/opera"} {
		// Chrome puts the CDM directly under WidevineCdm; Spotify's cache and
		// some Chromium builds add a version directory.
		patterns = append(patterns,
			filepath.Join(base, "WidevineCdm", "*", "_platform_specific", "linux_x64", name),
			filepath.Join(base, "WidevineCdm", "_platform_specific", "linux_x64", name),
		)
	}
	tried := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		if len(matches) == 0 {
			tried = append(tried, pattern)
			continue
		}
		for _, p := range matches {
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				return p, nil
			}
			tried = append(tried, p)
		}
	}
	return "", fmt.Errorf("%s: %s", l10n.T("找不到 QtWebEngine 可用的 Widevine CDM；LibreWolf/Firefox 的 GMP CDM 不兼容，可用 MYSPOTIFY_LINUX_CDM 指定路径"), strings.Join(tried, ", "))
}

func hostCommand() (*exec.Cmd, error) {
	if runtime.GOARCH != "amd64" {
		return nil, errors.New(l10n.T("Qt WebEngine 音频后端目前仅支持已安装官方 Widevine 的 Linux amd64"))
	}
	flatpak, err := exec.LookPath("flatpak")
	if err != nil {
		return nil, errors.New(l10n.T("缺少 Qt WebEngine 运行时，请先运行 Linux 音频组件安装脚本"))
	}
	cdm, err := findWidevineCDM()
	if err != nil {
		return nil, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	profile, err := ProfileDir()
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(hostScript)
	scriptDir := filepath.Join(cache, "MySpotify", "qt-webengine", hex.EncodeToString(digest[:8]))
	for _, dir := range []string{scriptDir, profile} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		if err := os.Chmod(dir, 0700); err != nil {
			return nil, err
		}
	}
	script := filepath.Join(scriptDir, "host.py")
	kept, _ := os.ReadFile(script)
	if sha256.Sum256(kept) != digest {
		// The digest directory is owned by this user and its content is replaceable.
		if err := os.WriteFile(script, hostScript, 0600); err != nil {
			return nil, err
		}
	}
	flags := "--autoplay-policy=no-user-gesture-required --widevine-path=" + cdm
	if os.Getenv("LIBGL_ALWAYS_SOFTWARE") == "1" {
		flags += " --disable-gpu"
	}
	args := []string{
		"run", "--user", "--command=python3", "--share=network", "--share=ipc",
		"--socket=wayland", "--socket=fallback-x11", "--socket=pulseaudio", "--talk-name=org.freedesktop.Flatpak", "--talk-name=org.freedesktop.secrets",
		"--filesystem=" + scriptDir + ":ro", "--filesystem=" + profile,
		"--filesystem=" + filepath.Dir(filepath.Dir(filepath.Dir(cdm))) + ":ro",
		"--env=PYTHONPATH=/app/lib/python/site-packages", "--env=QTWEBENGINEPROCESS_PATH=/app/bin/QtWebEngineProcess",
		"--env=QTWEBENGINE_CHROMIUM_FLAGS=" + flags,
	}
	if os.Getenv("GDK_BACKEND") == "x11" {
		args = append(args, "--env=QT_QPA_PLATFORM=xcb")
	}
	if os.Getenv("LIBGL_ALWAYS_SOFTWARE") == "1" {
		args = append(args, "--env=LIBGL_ALWAYS_SOFTWARE=1", "--env=QT_QUICK_BACKEND=software")
	}
	if os.Getenv("PULSE_SERVER") == "unix:/mnt/wslg/PulseServer" {
		args = append(args, "--filesystem=/mnt/wslg:ro", "--env=PULSE_SERVER=unix:/mnt/wslg/PulseServer")
	}
	for _, name := range []string{"http_proxy", "https_proxy", "all_proxy", "no_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY"} {
		if value := os.Getenv(name); value != "" {
			args = append(args, "--env="+name+"="+value)
		}
	}
	args = append(args, "com.riverbankcomputing.PyQt.BaseApp//6.11", script, "--profile", profile)
	return exec.Command(flatpak, args...), nil
}
