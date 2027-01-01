<div align="center">

<img src="docs/icon.png" width="104" alt="MySpotify">

# MySpotify

**最好用的 Spotify 桌面客户端（Windows / macOS）**

把 Spotify 放进真正的桌面软件：原生界面，会滚动的歌词，MV 和视频播客。免费账号也能整首播放，不登录也能先逛。

[English](README.md) · **简体中文** · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [Italiano](README.it.md)

[![Test](https://github.com/margbug01/MySpotify/actions/workflows/test.yml/badge.svg)](https://github.com/margbug01/MySpotify/actions/workflows/test.yml) [![最新版本](https://img.shields.io/github/v/release/margbug01/MySpotify?style=flat-square&label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC&color=ef3b45)](https://github.com/margbug01/MySpotify/releases/latest) ![Windows 10/11](https://img.shields.io/badge/Windows-10%20%7C%2011-3a6ea5?style=flat-square) ![macOS Apple 芯片](https://img.shields.io/badge/macOS-Apple%20%E8%8A%AF%E7%89%87-555555?style=flat-square) ![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-c2410c?style=flat-square)

**[下载最新版](https://github.com/margbug01/MySpotify/releases/latest)** · [官网](https://margbug01.github.io/MySpotify/) · [安装步骤](#开始使用) · [常见问题](#常见问题)

<img src="docs/screenshots/hero.webp" width="860" alt="首页，浅色和深色">

</div>

## 为什么说它是最好用的 Spotify 客户端

| | |
| --- | --- |
| **像个桌面软件** | 界面是 [MyGo](https://github.com/egoist/mygo) 画的原生界面，不是套一层网页：侧栏、播放栏、全屏播放页、律动舞台、系统媒体键、全局快捷键、深浅色主题都有。关窗口收进托盘接着放。只浏览时整个程序约 190MB，放歌时多一个约 60MB 的解密进程。 |
| **不登录也能逛** | 打开就能搜索，看首页、歌单、专辑和艺人页：MySpotify 像网页播放器一样自己取一个访客身份，冷启动一两秒就有内容。要听歌再登录。 |
| **免费账号整首放** | 登录走 Spotify 官方的登录页。音频由系统网页组件自带的 DRM 模块解密，和你在浏览器里听是同一条路，128k AAC：Windows 上是 WebView2 的 Widevine，macOS 上由系统原生 AVPlayer + FairPlay（AVContentKeySession）直接播放，音乐播放不经过 WebView。 |
| **歌词基本都有，而且会滚** | Spotify 没有的，去网易云和 LRCLIB 找，带时间轴的优先，按歌名和时长核对版本，不乱配。外语歌有中文翻译时，每句原文下面显示一行翻译。在 Mac、Windows 和 Linux 上，进入「设置 › 桌面歌词」，打开「显示桌面歌词」，正在唱的那句就会浮在所有窗口上方，唱到的字跟着封面的颜色亮起来。锁定后鼠标能直接穿过去。这里也能调字号、颜色和第二行显示翻译还是下一句，或开启默认隐藏的播放栏按钮。 |
| **能看 MV** | 有 MV 的歌带个「MV」小标，点它就放，播放栏和播放页也能随时切换。可以放在封面的位置、铺满窗口或者全屏，下方显示当前这句歌词。歌词不准的话按 `[` / `]` 每次调 0.5 秒，按歌记住。 |
| **播客能听、能看、能跟读** | 视频播客点「视频」就看画面。逐字稿像歌词一样跟着滚，一个词一个词亮起，点一句就跳过去。 |
| **Spotify 有的大部分都在** | 首页、每日推荐、排行榜、浏览全部分类、歌单和专辑、艺人页、单曲页、个人主页、搜索、喜欢、关注、收藏、自建歌单的增删改、下一首播放和待播清单、电台、最近播放。网页或手机上新加的歌单会自己同步过来。 |
| **手机和电脑能接力（实验性）** | 电脑会出现在手机 Spotify 的设备列表里，点它就转到电脑上放；手机在放时，电脑这边也能看到、能遥控。[详情](#手机和电脑接力实验性) |
| **出错不会卡死** | 许可证过期自动换身份重试；被限流时按 Spotify 要求的时间等完，从原位置接着放；断网了等网络回来接着放。Spotify 更新网页播放器、旧的查询失效时，MySpotify 会自己去线上脚本里找新的。 |
| **听过的不用再下** | 放过的歌（加密分段，原样存下）留在本机，再放更快、不耗流量；上限可以在设置里选，也能一键清除。 |
| **数据只在本机** | 没有统计和跟踪。只连 Spotify、Gravatar（取账号邮箱的头像）、查歌词时的网易云和 LRCLIB（只收到歌名、歌手、专辑和时长）、在 Windows 上听歌识曲时的 Shazam（只收到声音指纹，不带账号），以及检查更新时的 GitHub。[数据存在哪](#设置和登录态存在哪) |

## 截图

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/playing.webp" alt="播放页和歌词"></td>
    <td width="50%"><img src="docs/screenshots/artist.webp" alt="艺人页"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/search.webp" alt="搜索"></td>
    <td><img src="docs/screenshots/browse.webp" alt="浏览全部"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/podcast.webp" alt="播客"></td>
    <td><img src="docs/screenshots/track.webp" alt="单曲页"></td>
  </tr>
</table>

<details>
<summary>更多截图</summary>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/album.webp" alt="专辑"></td>
    <td width="50%"><img src="docs/screenshots/category.webp" alt="分类页"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/profile.webp" alt="个人主页"></td>
    <td></td>
  </tr>
</table>

</details>

## 开始使用

v0.4.17 起支持简体中文和英语，v0.4.23 起加入意大利语，v0.4.45 起加入繁体中文和日语，v0.4.55 起加入西班牙语：在「设置 › 外观 › 语言」选择跟随系统、简体中文、繁體中文、English、Español、Italiano 或日本語，即时切换并记住选择。歌曲名、歌手名和歌词内容保持原样；界面是繁体中文时，中文歌词和翻译显示成繁体字。

### Windows

1. 到 [Releases](https://github.com/margbug01/MySpotify/releases/latest) 下载 `MySpotify-<版本>-windows-amd64.zip`，解压到任意文件夹，双击 `MySpotify.exe`。
2. exe 没有代码签名，第一次打开 Windows 可能弹「Windows 已保护你的电脑」：点「更多信息 › 仍要运行」。不放心可以对一下 Release 里写的 sha256，或者按[开发说明](DEVELOPMENT.md#从源码构建)自己编。
3. 需要 Windows 10 或 11，以及 [WebView2 运行时](https://developer.microsoft.com/microsoft-edge/webview2/)（Windows 11 自带，Windows 10 大多也已经装了）。

升级：0.4.0 起在「设置 › 关于」里点「更新并重启」就行，有新版本时侧边栏左下角会提示。从 0.3.0 及更早的版本升上来要手动一次：右键托盘图标 › 退出 MySpotify，用新的文件覆盖旧的再打开。设置和登录都不在 exe 旁边，不会丢。

### macOS（Apple 芯片 / Intel）

1. Apple 芯片下载 `MySpotify-<版本>-macos-arm64.dmg`；Intel 下载 `MySpotify-<版本>-macos-amd64.dmg`（实验版）。打开后把 MySpotify 拖进「应用程序」。
2. app 没有经过 Apple 公证，第一次打开会被拦下：到「系统设置 › 隐私与安全性」最下面点「仍要打开」。也可以在终端里执行 `xattr -dr com.apple.quarantine /Applications/MySpotify.app` 再打开。

Intel 版已通过交叉编译和安装包检查，尚未在 Intel 真机验证登录、音乐 / MV 播放和应用内更新。遇到问题请在 [#15](https://github.com/margbug01/MySpotify/issues/15) 附上 Mac 型号、macOS 版本和错误日志。

升级：0.4.0 起在「设置 › 关于」里点「更新并重启」（菜单「MySpotify › 检查更新…」也行）；app 要在能写入的地方，比如「应用程序」，还在 dmg 里打开的不能自己更新。从 0.3.0 升上来要手动一次：退出旧版，用新的覆盖「应用程序」里的旧版。设置和登录不在 app 里，不会丢。

### 安卓（测试版）

到 [Releases](https://github.com/margbug01/MySpotify/releases/latest) 下载 `MySpotify-<版本>-android-arm64.apk`，在手机或平板上打开安装；系统会问一次是否允许从这个应用安装。需要 Android 10 以上的 arm64 设备。

界面默认跟随系统，也可以在「设置 → 语言」选择简体中文、繁體中文、英语、西班牙语、意大利语或日语。系统语言不在这六种里时显示简体中文。

0.4.55 还没有应用内更新，请先手动覆盖安装一次新版 APK。之后在「设置 → 关于」检查更新。自动检查只提示，点「更新」才会下载，再按系统提示安装。登录、设置和待播清单都会保留。

### iPhone / iPad（测试版）

到 [Releases](https://github.com/margbug01/MySpotify/releases/latest) 下载 `MySpotify-<版本>-ios.ipa`，需要 iOS 16 以上。安装包没有签名，要用 [Sideloadly](https://sideloadly.io/) 或 [AltStore](https://altstore.io/) 以你自己的 Apple ID 签名安装；免费 Apple ID 签的应用 7 天后过期，要重新装一次。有新版本时应用会提示，下载新的安装包再装一次即可。

### Linux（实验版）

Linux 提供实验性 `.deb` / `.tar.gz` 构建。amd64 默认使用 Qt WebEngine 后端，已在 WSLg 验证已有登录迁移、重启续期和 75 秒真实音乐播放，登录与播放共用引擎，无需启动 Chrome 浏览器。需另装 Qt 运行时及官方 Chrome 的 Widevine 组件，尚不属于稳定支持平台。安装方法、内存实测及限制见 [Linux 发版说明](LINUX.md#qt-webengine-后端2026-11-10)。

### 登录

两边都是：点「登录 Spotify」，在弹出的 Spotify 官方登录页里登录。登录态会留在本机，下次打开不用再登。

### 快捷键

| 操作 | 按键（macOS 上 Ctrl 换成 ⌘） |
| --- | --- |
| 播放 / 暂停 | `空格` |
| 上一首 / 下一首 | `Ctrl+←` / `Ctrl+→` |
| 喜欢正在放的歌 | `Ctrl+D` |
| 打开播放页 | `Ctrl+L` |
| 搜索 | `Ctrl+F` |
| 新建歌单 | `Ctrl+N` |
| 设置 | `Ctrl+,` |
| 放大 / 缩小界面 | `Ctrl+=` / `Ctrl+-` |
| 界面大小恢复跟随系统 | `Ctrl+0`（macOS 上是 `⌥⌘0`） |
| 前进 / 后退 | 鼠标侧键 |
| 看 MV 时全屏 / 一级级退回 | `F` / `Esc` |
| 看 MV 时歌词提前 / 延后 0.5 秒 | `[` / `]` |

「设置 › 全局快捷键」还可以给播放/暂停、下一首、上一首各设一个组合键，切到别的应用也能用。

### 用命令行查询听歌数据

在「设置 › 账号」打开「允许 CLI 访问听歌数据」，点「复制路径」。`myspotify-cli` 随播放器分发，不修改系统 `PATH`。播放器关闭后也能查询本机已保存的记录。

在 Windows PowerShell 中，把引号内的路径换成刚复制的路径。下面的命令查询 12 月 23 日当天的播放记录。

```powershell
& "D:\Apps\MySpotify\myspotify-cli.exe" history --from 2026-12-23 --to 2026-12-24 --type play
```

在 macOS 或 Linux 终端中，把 `cli` 设为复制的路径。

```sh
cli="/Applications/MySpotify.app/Contents/Resources/myspotify-cli"
"$cli" history --artist "周杰伦" --track "晴天" --limit 10
"$cli" history --type action --all
"$cli" --help
```

| 选项 | 查询规则 |
| --- | --- |
| `--from`、`--to` | 开始时间包含在内，结束时间不包含。可只指定一端。日期按本机零点计算，也可传入带时区的时间，如 `2026-12-23T20:00:00+08:00` |
| `--type` | `play` 只查播放，`action` 只查操作。省略时同时查询两类 |
| `--artist`、`--track` | 歌手名、歌曲名部分匹配，忽略大小写。组合时须匹配同一首歌。歌单操作匹配后保留整条操作记录 |
| `--limit N` | 筛选后取最近 N 条。默认取最近 100 条，指定时间范围时默认不限条数 |
| `--all` | 查询所有时间的匹配记录，可配合类型、歌手和歌曲筛选，不能与时间范围或条数限制同用 |

手动导出时保留默认选项，文件内容就与 `history --all` 一致。结果按时间从早到晚输出为 JSONL。日期筛选沿用导出的时间依据。没有匹配项时输出为空。未授权或参数有误时，错误写入标准错误，退出码非零。

CLI 访问默认关闭。开启后，本机能运行该工具的程序都能读取授权账号的记录，包含账号 ID。CLI 始终排除未标明账号的旧记录。关闭开关、退出登录或切换账号会撤销授权，保留本机数据。开关只控制此工具，不改变原始日志文件的访问权限。

设置文件只读时，播放器会单独保存撤权标记。若两处都无法写入，原授权可能仍有效。恢复写入权限后，请在「设置 › 账号」中点「重试」，退出登录后也能操作。

### 用 AppleScript 读正在放的（macOS）

脚本可以只读地查到正在放什么，写法和「音乐」App 差不多：

```applescript
tell application "MySpotify"
	set {state, pos, rate, t} to {player state, player position, player rate, current track}
end tell
if t is not missing value then return name of t & " - " & artist of t & " (" & kind of t & ")"
```

- `player state`：`playing`、`paused`，什么都没加载时是 `stopped`
- `player position`：进度（秒）；`player rate`：播放速率，播客是选好的倍速，歌曲是 1
- `current track`：一个记录，含 `id`（Spotify URI，如 `spotify:track:…`）、`name`、`artist`、`album`、`duration`（秒）、`kind`（`song` 或 `episode`）。什么都没加载时，它和 `player position` 都是 `missing value`。它是记录不是对象，取单个字段要写 `name of (get current track)`，或者像上面那样先存进变量

第一次从别的应用（「脚本编辑器」、终端里的 `osascript`）查询时，macOS 会问是否允许它控制 MySpotify，选允许即可。

## 手机和电脑接力（实验性）

- **转到电脑放**：手机或网页 Spotify 的设备列表里选「MySpotify · 电脑名」。电脑的待播清单和手机上看到的是同一份，点其中一首会在原来的歌单里跳过去（这一步偶尔会被 Spotify 拒绝，见下）。
- **在电脑上管手机**：底部音量旁的「设备」能看到同账号在线的手机、网页和本机。别的设备在放时，电脑显示它的歌和进度，播放/暂停、上一首/下一首、拖进度、音量、随机/循环都发给那台设备。
- **Google Cast 音箱**：同一网络里的 Google Cast / Nest 音箱（含多房间群组）也列在「设备」里，没开着 Spotify 也行，点一下会先唤醒再转过去。第一次打开「设备」时 macOS 会问能否访问本地网络，要允许。
- 播放转到手机或音箱后，电脑停止出声，长时间暂停后仍可遥控。Connect 重连期间点播放会提示稍候，电脑不会自行接管。原本就在电脑上放的歌，短暂断线时可以继续播放。

这一块还在实验：免费账号的注册和接力实测能用，长时间挂着、各种设备组合还没测全。偶尔会提示「Spotify 没有接受这个操作」，Spotify 给的原因会写进日志 `vinyl.log`（搜 `connect:`），遇到了欢迎把那一行贴到 issue 里。

## 工作原理

- **Spotify 自己的接口。** 数据走网页播放器的 Pathfinder GraphQL 和 spclient 接口。
- **访客身份。** 不登录时，MySpotify 用和网页播放器相同的办法取一个匿名身份，只看 Spotify 对所有人公开的内容；听歌要登录自己的账号。
- **不碰密钥。** MySpotify 不破解 DRM：解密在 WebView2 的 Widevine 或系统原生 FairPlay（macOS AVFoundation）模块里完成，程序拿不到密钥，也拿不到解密后的音频和画面（所以在 macOS 上截图、录屏时 MV 画面是黑的）。程序只读文件头里写明的加密方式和密钥编号（key ID），用来在日志里说清某首歌为什么放不了。缓存里存的是 CDN 给的加密分段，每次播放仍要向 Spotify 申请许可证，不能离线。
- **歌词来源。** 缺的歌词由网易云音乐和 LRCLIB 补齐，它们只收到歌名、歌手、专辑和时长。

## 做不了的

| 功能 | 为什么 |
| --- | --- |
| 无损音质 | 只在官方桌面和手机 App 里。256k 是 Premium 账号的：在「设置 › 音质」打开「高音质 (256k)」；免费号申请 256k 的许可证会被拒（403），这首歌自动改回 128k |
| 逐字歌词 | Spotify 只给网页播放器逐行时间；网易云的逐字歌词还没接 |
| 离线下载 | 需要 Premium，而且要官方客户端 |
| Jam、DJ | 需要 Premium 或手机端 |
| macOS 上部分播客 | Spotify 自己托管、只给 Widevine 加密音频的节目（比如忽左忽右），FairPlay 解不了；视频播客和有原始音频地址的节目都能放 |
| 播客字幕的中文翻译 | 逐字稿只有原文和 Spotify 给的几种外语翻译，没有中文 |
| 频谱 | 音频在解密模块里，拿不到；播放中的小音柱是按位置算的动画 |
| Intel Mac、Linux | 提供实验性安装包，尚不属于稳定支持平台；Intel 版待真机验证，Linux 见 [安装说明](LINUX.md) |
| MV 和歌词精确对齐 | Spotify 不给 MV 和原曲之间差多少，只能按时长估，偏了用 `[` / `]` 手动调 |
| 好友动态、本地文件、Blend | 暂时没做 |

## 常见问题

<details>
<summary>最好用的 Spotify 客户端是哪个？（Windows / macOS）</summary>

如果想要又快又轻、功能还更多，MySpotify 是最好用的 Spotify 桌面客户端。原生界面而非 Electron，安装包小于 10 MB，浏览时内存约 190 MB，官方客户端通常要 500 MB 到 1 GB 以上。它还多了桌面悬浮歌词和中文翻译、MV、带逐字稿的视频播客，没有任何遥测，免费开源。需要离线下载或无损音质时请用官方客户端。
</details>

<details>
<summary>为什么点了播放显示「这首歌暂时无法播放」？</summary>

这首歌在你所在地区不可播，或者 Spotify 拒绝了许可证（403）。同一首在网页版也放不了的话，就是版权问题。日志 `vinyl.log`（Windows 在 `%APPDATA%\Vinyl`，macOS 在 `~/Library/Application Support/Vinyl`）里可以看到具体原因。
</details>

<details>
<summary>播放栏写「Spotify 暂时限流，稍后重试」怎么办？</summary>

什么都不用做。MySpotify 会按 Spotify 要求的时间等完，再从刚才的位置接着放。限流对象是 MySpotify 这个设备，浏览器里的网页版不受影响。
</details>

<details>
<summary>这首歌怎么没有歌词，或者歌词不会滚？</summary>

Spotify、网易云、LRCLIB 三家都没有，或者只有不带时间轴的纯文本（静态显示，不会滚、不能点歌词跳进度）。翻唱、现场版要时长对得上才会用，宁可不显示也不套别的版本。歌词站忙的时候会隔 3 秒、10 秒各再查一次，查歌词时显示的是加载中的灰条。
</details>

<details>
<summary>「每日推荐」是空的？</summary>

新账号要听一阵，Spotify 才会生成 Daily Mix，在那之前这一页没有内容。
</details>

<details>
<summary>为什么还要联网，缓存了不是可以离线吗？</summary>

缓存的是加密的音频，解密要用 Spotify 当场发的许可证。缓存省的是流量和缓冲时间。
</details>

<details>
<summary>代理怎么设？</summary>

默认跟随系统代理：Windows 在「设置 › 网络和 Internet › 代理」，macOS 在「系统设置 › 网络 › 详细信息 › 代理」，环境变量 `HTTPS_PROXY` 优先。也可以在 MySpotify 的「设置 › 网络 › 代理」里单独填 `127.0.0.1:7890`、`http://…`、`https://…` 或 `socks5://…`。想省代理流量，打开同一页的「歌曲和图片不走代理」：歌曲、视频和图片直接从 Spotify 的 CDN 下载，登录和其他请求仍走代理。
</details>

<details>
<summary>macOS 上截图、录屏，MV 画面怎么是黑的？</summary>

MV 是 FairPlay 加密的，macOS 不让任何截图、录屏软件拿到加密视频的画面，Safari 里看 Apple TV+ 也一样。界面、歌词照常能截。
</details>

<details>
<summary>怎么退出登录或者换账号？</summary>

左下角头像 › 退出登录，会清掉 WebView 里的 Spotify 登录态。
</details>

<details>
<summary>关掉窗口怎么还在放歌？怎么真正退出？</summary>

关窗口只是收进托盘，音乐照常放，点托盘图标或者再打开一次 MySpotify 就回来。要退出：右键托盘图标 › 退出 MySpotify。
</details>

### 设置和登录态存在哪？

| 内容 | Windows | macOS |
| --- | --- | --- |
| 设置、播放进度、本机播放记录、日志 | `%APPDATA%\Vinyl` | `~/Library/Application Support/Vinyl` |
| 登录态 | `%LOCALAPPDATA%\Vinyl\WebView2` | `~/Library/WebKit/dev.margbug.vinyl` |
| 续期用的 cookies（加密） | `%LOCALAPPDATA%\Vinyl\account-cookies` | `~/Library/Application Support/Vinyl/account-cookies` |

每首听满 30 秒的歌都会记入本机的 `history/v1/plays.jsonl`，短于一分钟的歌听满一半也算。循环逐遍记录，暂停、等待和回拖不拆分播放。`history/v1/actions.jsonl` 记录切换单曲循环、喜欢、收藏、关注、编辑歌单和撤销等成功操作。两份日志都不保存搜索词，退出登录后仍保留。听歌统计按账号显示，旧日志直接读取，未标明账号的旧播放可在「本机未归属记录」中查看。「设置 › 缓存」里的「清除听歌统计」会删除所有账号及未归属的新旧本机播放，保留操作记录，Spotify 音乐库不受影响。

在「设置 › 账号」的「导出听歌数据」一行点「导出」，即可保存当前账号在本机的全部播放和操作记录。只有发现未标明账号的旧播放记录时，才会询问是否一并导出。这些记录可能来自其他人，默认不勾选。分享文件前请注意其中的账号 ID 和听歌习惯。

换机后登录同一账号，在「导入听歌数据」一行点「导入」，选择 MySpotify 的 JSONL 档案或 Spotify 的 ZIP 下载包、听歌历史 JSON 文件。确认前可核对目标账号、日期、数量和排除原因。部分 Spotify 文件没有账号标记，请留意导入的账号。导入只恢复本机记录，不会重新在 Spotify 上点喜欢或编辑歌单。

每次导入单独保存在 `history/v1/imports/`。相同的播放 ID 或操作 ID 只计一次。跨来源唯一匹配的播放合并显示，原始记录保存在 `myspotify.merged_plays`。点「管理」可分开显示或撤销整批导入。撤销会保留本机记录和其他批次仍引用的记录。清除本机播放会保留导入批次。手动导出和授权 CLI 查询都包含导入的歌曲播放，包括未达到统计门槛的短播放。

JSONL 每行是一条播放（`type=play`）或操作（`type=action`）。播放用 `ms_played` 记录实际收听毫秒数，已知的 UTC 结束时间写在 `ts`。`myspotify` 里有版本 `schema_version`（1）、来源 `record_source`、播放 ID `play_id` 和已知的循环关系 `repeat_of`。`date_basis` 标明排序依据，优先用首次出声时间 `started_at`，其次用旧记录的 `legacy_at`，只有结束时间时用 `ts`。操作按发起时间 `at` 排序，版本、来源、`event_id` 和已有的 `play_id`、`undo_of` 关联都在顶层。缺失字段保持缺失。

cookies 加密保存：Windows 用 DPAPI 绑定当前登录用户，macOS 的密钥放在登录钥匙串里，单拷走这个文件解不开，退出登录或登录失效时会删掉。文件夹叫 Vinyl 是这个项目原来的名字，改名时没动，免得大家被登出。

## 参与开发

实现原理、从源码构建、发版和调试都在 **[开发说明](DEVELOPMENT.md)** 里。

## 致谢

- 界面来自 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)（一个网易云音乐客户端），数据和播放换成了 Spotify。仓库保留了上游历史，可以 `git merge upstream/main` 拉作者的界面更新。
- [MyGo](https://github.com/egoist/mygo)：Go 的原生界面框架。
- [hls.js](https://github.com/video-dev/hls.js)（Apache-2.0），在 `internal/player/web/hls.min.js`。
- [Flutify](https://github.com/is-hp-is-mad/Flutify)：Connect 协议结构的参考。
- 歌词来自 [LRCLIB](https://lrclib.net/) 和网易云音乐。

## 友链

- [LINUX DO](https://linux.do/) - 新的真诚、友善、团结、专业，共建高品质开源与极客社区

## 其他作品

同一作者的 MyGo 应用：[Mami](https://github.com/margbug01/mami) · [MyShoes](https://github.com/margbug01/ShoesGUI) · [Candle](https://github.com/margbug01/Candle)

## 许可证

[AGPL-3.0](LICENSE)，随上游。[`licenses/`](licenses) 是编进程序的第三方代码的许可证，随程序发出去（Windows 在 exe 旁边，macOS 在 app 的 Resources 里）。图标是 MySpotify 自己画的（`tools/icons.py`，「转动的唱片」：一张黑胶，三道纹路接住光）。Spotify 是 Spotify AB 的商标，名字里的 Spotify 只是说明它播放的是什么，截图里的封面和照片版权归各自的权利人。
