#!/bin/sh
# Install the tested AAC-enabled Qt WebEngine runtime for the current desktop user.
set -eu
if [ "$(uname -s)" != Linux ] || [ "$(uname -m)" != x86_64 ]; then
  printf '%s\n' '此音频组件目前只验收 Linux amd64。' >&2
  exit 1
fi
if [ "$(id -u)" = 0 ]; then
  printf '%s\n' '请以运行 MySpotify 的普通桌面用户执行；系统依赖安装会单独调用 sudo。' >&2
  exit 1
fi
# 只找 QtWebEngine 能直接加载的 Chromium 版 CDM，与 internal/qtweb/host_linux.go 的 findWidevineCDM 查找同样的位置。
# LibreWolf/Firefox 用的是 Gecko GMP CDM，ABI 不兼容，不能作为这里的来源。
cdm=''
for p in "${MYSPOTIFY_LINUX_CDM:-}" \
  "$HOME"/.cache/spotify/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  "$HOME"/.cache/spotify/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/google/chrome/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/google/chrome/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/chromium/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/chromium/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/microsoft/msedge/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/microsoft/msedge/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/brave.com/*/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/brave.com/*/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/vivaldi/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/vivaldi/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/opera/WidevineCdm/_platform_specific/linux_x64/libwidevinecdm.so \
  /opt/opera/WidevineCdm/*/_platform_specific/linux_x64/libwidevinecdm.so
do
  if [ -n "$p" ] && [ -f "$p" ] && [ -r "$p" ]; then cdm=$p; break; fi
done
if [ -z "$cdm" ]; then
  printf '%s\n' '未找到 Chromium 版 Widevine CDM（Spotify / Chrome / Chromium / Edge / Brave / Vivaldi / Opera 任一即可，或用 MYSPOTIFY_LINUX_CDM 指定）。LibreWolf/Firefox 的 GMP CDM 不兼容。' >&2
  exit 1
fi
printf '使用 Widevine CDM: %s\n' "$cdm"
if ! command -v flatpak >/dev/null 2>&1; then
  if ! command -v apt-get >/dev/null 2>&1; then
    printf '%s\n' '请先通过发行版包管理器安装 Flatpak，再运行本脚本。' >&2
    exit 1
  fi
  sudo apt-get update
  sudo apt-get install --no-install-recommends -y flatpak
fi
flatpak remote-add --user --if-not-exists flathub https://flathub.org/repo/flathub.flatpakrepo
flatpak install --user --assumeyes flathub com.riverbankcomputing.PyQt.BaseApp//6.11
printf '%s\n' 'Qt WebEngine 组件已安装。运行：./vinyl（Linux amd64 默认使用 Qt WebEngine）' '首次下载含共享运行时，约占数 GiB 磁盘空间；这不是运行内存。'
