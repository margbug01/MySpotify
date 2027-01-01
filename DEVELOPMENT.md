# 开发说明

**简体中文** · [English](DEVELOPMENT.en.md)

MySpotify 的实现细节、构建、发版和调试。普通使用看 [README](README.zh-CN.md) 就够了。

## 怎么做到的

- **登录**：一个平时隐藏的窗口打开 open.spotify.com，`internal/spotify/capture.js` 记下网页播放器自己拿到的 token 和 client-token；没登录就把这个窗口显示成 Spotify 的登录页。登录后把这个窗口的 cookie 加密存一份（`internal/app/account_store.go`），token 快过期时直接拿它和一次性 TOTP 码问 `/api/token`，跟网页播放器自己续期一样，不用再开窗口；cookie 失效了才退回去重新加载那个窗口。不登录时同样问 `/api/token`，拿到的是访客身份。
- **数据**：Pathfinder GraphQL 的持久化查询（哈希在 `internal/spotify/spotify.go` 的 `ops` 里）加 spclient（歌词、播放清单、歌单改动、电台、最近播放、个人主页）。公开 Web API 对这个身份一律 429，不用。哈希失效时（412「Invalid query hash」）`internal/spotify/ops.go` 重读主脚本和按需加载的分块脚本，换上新哈希重试一次，存到 `%APPDATA%\Vinyl\queries.json`，10 分钟内不重复读。收藏列表在切回窗口时（5 秒内不重复）和每 30 秒检查一次，网络失败时保留上次的。
- **播放（macOS 默认原生，无 WebView）**：macOS 上歌曲默认走原生 `AVPlayer` + `AVContentKeySession`（FairPlay Streaming），实现在 `internal/player/avplayer_*.go`，全部用 `purego`/`purego/objc` 在纯 Go 里调 Objective-C，`CGO_ENABLED=0`，不创建任何 WebView。清单、分段仍经本机 `127.0.0.1` 的 Go 服务转发并写入磁盘缓存（键为 CDN 路径加字节范围）；FairPlay 的 SPC/CKC 和 `/application-certificate` 由 Go 的 `LicenseClient`（`internal/player/license.go`）直接交换。`AVContentKeySession` 在 App 生命周期内常驻，不按切歌或闲置重建，同一 `skd://` 的密钥由系统原生缓存。`VINYL_AUDIO_BACKEND=web` 可强制整个会话用 WebView 播放；`NewAVPlayerBackend` 初始化失败也会自动回退 WebView。EQ 与响度归一目前由 Web 播放页的 Web Audio 实现：开着其中任意一项时，`Player`（`internal/player/audiobackend.go`）自动把音频切到 WebView 后端（`internal/player/web/player.html`，WebKit 原生 HLS + FairPlay），关掉后切回原生并关掉播放 WebView。Windows/Linux 仍走 `player.html`（Windows WebView2 hls.js + Widevine；Linux 见 `LINUX.md`）。MV 仍用主窗口里可见的 WebView。播客单集按「播客」一节走。
- **出错与限流防护**：许可证 401 换身份再要一次。请求 `melody/v1/license_url` 拿分配的许可证地址并缓存到 `expires` 前 60 秒（失败回落 `fairplay-license/v1`），许可证与证书请求统一带平台一致的浏览器 UA（macOS Safari `tokenUserAgent`/`BrowserUserAgent()`）、`Origin`、`Referer`、`Accept` 和 `Sec-Fetch-*` 头。`client-token` 按 `refresh_after_seconds` 在内存和 `client-token` 文件里缓存，不再随每次 token 续期重取；`client_data.device_id` 是持久化的 UUID（`<配置目录>/device-id`），`js_sdk_data` 字段和网页 UAParser 对齐，`client_version` 与 Connect 的 `harmony:` 版本跟随线上脚本刷新（`ops.go` 提取，默认值见 `contracts.go`）。无正 `Retry-After` 的 429（常见空 body 短限流）由 `LicenseClient` 在 Go 内按 `[1.5s, 3.5s, 7s]`（±20% 抖动）透明重试最多 3 次；页面 `/license` 请求带 `AbortController`，切走即取消（同时取消 `ResolveMedia` 的 HTTP 上下文）。带正 `Retry-After` 的 429 交回播放器按 `Retry-After` 等（没给且重试仍失败则从 30 秒起翻倍），等完从原位置重来；403 先降码率再处理。`Next()` 在 `<400ms` 的连续快切里按 150ms 去抖合并，只解析并起播最后落点那首。Connect `track-playback` 的 `Report` 带合法 `debug_source`（`progress`/`pause`）及 `format`/`bitrate`/`audio_quality`/`previous_position`，`Reject` 不带 `debug_source`（曾因自造 `"vinyl"` 拿 400 `INVALID_PARAMETER` 后进入 `lost` 裸播）。macOS 音频清单优先走网页同款 `storage-resolve/v2/files/audio/interactive/...` + `seektables.spotifycdn.com/v1/seektable/...` 本地拼 byte-range m3u8，失败回落 `sneaktables` HLS。页面播放的网络/媒体错误每首各重试 2 次；结束判定保留尾部 0.25s 且约 4 秒不动的兜底（原生 `avOut` 同样处理结束与 `OnNear`/`FadeAway`/`SetLead` 交叉淡入淡出）。
- **歌词**：Spotify 的同步歌词 → 网易云（`/api/cloudsearch/pc` 按歌名和主艺人搜，取同名、时长差不超过 2 秒里最接近的一首，它的时长和 Spotify 基本精确到毫秒；文字是简体）→ LRCLIB 精确查询（歌名、主艺人、专辑、时长都要对上）→ LRCLIB 搜索同名同歌手、时长差 2 秒内带时间轴的那条 → 都没有时间轴才用纯文本。Connect 给的歌手名缺失或是外文拼写（Yitai Wang）时，先换成 Spotify 给的中文名（王以太）再查。站点忙或限流（LRCLIB 503、网易云 405/406）时隔 3 秒、10 秒各再试一次，播客不查。外语歌拿到带时间的歌词后，再问一次网易云（`tv=-1`）：它有中文翻译就换用它的原文 + 翻译（两边逐行对得上）。当有效界面语言为繁体中文（`zh-TW`）时，中文歌词与网易云翻译会通过纯 Go 实现的词组级 OpenCC `s2t`（`internal/lyrics/STPhrases.txt` 和 `internal/lyrics/STCharacters.txt`）转换为繁体字形，不做地区用词替换；其余情况下，除非系统首选中文为繁体（zh-Hant/TW/HK），中文歌词会通过 `internal/lyrics/TSCharacters.txt` 转为简体。
- **Connect**：协议结构参考 [Flutify](https://github.com/is-hp-is-mad/Flutify)，不用 Premium 才能用的 Web Playback SDK。两条 Dealer 长连接：`connect-state` 用一个隐藏的观察者设备看和遥控，`track-playback` 把本机注册成能放歌的设备并处理状态机。状态机只带当前和下一首，所以待播清单按 connect-state 的 `next_tracks` 显示（隐藏的循环副本不显示，只有 URI 的曲目用 `decorateContextTracks` 补上名字）；点其中一首发 `skip_next` 带那首的 uid。「下一首播放」「添加到待播清单」发 `add_to_queue`，排进 Spotify 的待播队列（已有手动排队的歌时排在它们后面）。电台续队还没接进 Connect。
- 遥控时，系统连续发来的相同播放或暂停命令会合并到仍在排队或发送中的请求。播放按钮按最近一次请求的方向切换，失败后可立即重试。切换设备时丢弃旧设备尚未发出的控制命令，切回原设备也不会补发。主动切换设备和状态上报独立处理。远端暂停 5 分钟后只释放遗留的本机播放页，重连时保留远端播放状态。排查时可在 `vinyl.log` 中对照 `player: native`、`connect: cluster` 和 `generation`，请求被接受不代表远端已执行。
- **MV**：`track-playback/v1/media` 多要一种 `manifest_ids_video`，返回里的 `video_version_uri` 就是这首的 MV。视频清单转成 HLS，在主窗口里一个看得见的 WebView 里放（Windows Widevine、macOS FairPlay），改放 MV 自带的音轨。原生控件盖在视频上：一层透明的框接鼠标，控制栏和字幕都画在 WebView 上面。歌单、专辑、艺人页、喜欢的歌的数据里本来就有 `associationsV3.videoAssociations`，列表的「MV」小标靠它，不用多发请求。
- **播客**：单集也走 `track-playback/v1/media`，多要一种 `file_urls_external`。平台能放的加密音频优先；macOS 上 Spotify 几乎不给单集 cbcs（只有给 Widevine 的 cenc），这时视频播客改放视频清单里的音轨——视频播客的视频不加密（H.264 + AAC 的 fMP4），两个平台都不用许可证，切到视频时时间轴完全一致，截图也不黑；纯音频的改放 `file_urls_external` 给的播客原地址（RSS 里的那个 MP3），经本机小服务按范围转发，跟完一次跳转就记住最后的地址（BBC 的要跳 3 次，每次两三秒）。只剩 Spotify 自己托管、只有 Widevine 加密音频的节目在 macOS 上放不了，会提示并停下，不再一集一集往下试。字幕是 `transcript-read-along/v2/episode/<id>` 给的逐字稿（网页播放器取逐字稿也是这个接口）：每句带开始时间，每个词带开始时间和字数；说话人、章节标题和「Music playing」不算一句；中文稿每两个字之间都有空格，显示时去掉。单集的逐字稿常有几千句，正在播放页只建看得见的几十行，其余用量过的行高（没量过的按文字长度估）占位。
- **头像**：账号的头像依次用 Spotify 上设的、账号邮箱在 Gravatar 上的、名字首字母（底色用 Spotify 给的颜色）。邮箱是带着 WebView 的 cookie 问 `www.spotify.com/api/account-settings/v1/profile` 拿的。
- **听歌识曲**（Windows）：侧边栏「听歌识曲」页和托盘菜单。WASAPI 共享模式录 12 秒，默认输出设备的回环（电脑在放的所有声音）或默认麦克风，直接调 COM，不用 cgo（`internal/shazam/capture_windows.go`）；降到 16 kHz 单声道后照 [SongRec](https://github.com/marin-m/SongRec)（GPL-3.0）算 Shazam 签名，发给 `amp.shazam.com` 的 `discovery/v5/.../tag` 接口。签名的二进制格式和 SongRec 逐字节一致（`internal/shazam/testdata/tones.sig` 是 shazamio-core 生成的）。识别出的歌名同时按「歌名 + 第一位歌手」和「歌名」两种搜 Spotify，按歌名、歌手、专辑打分；Shazam 常用歌手的英文名（sodagreen / 蘇打綠），所以歌名和专辑都对上也算同一首。只在点了识别时才连 Shazam，不传账号信息。Mac 上没有录音（WebKit 之外要 ScreenCaptureKit / AVAudioEngine），入口不显示。

- **macOS 系统媒体会话**：本机播放用 WebKit，恢复队列、起播及切歌加载期间不创建原生会话；Connect 远端播放和闲置关闭页面后的恢复用 MyGo 原生会话。`internal/player/nowplaying_darwin.go` 在 MyGo 的异步 Set/Clear 之后，用 WebKit 同样使用的 MediaRemote 私有 SPI 切换主进程的候选资格及可见性，撤下时再把默认播放器状态设为 Unknown。清空 metadata 和设为 Stopped 不足以撤下控制中心的旧卡片。异步可见性更新只应用最新一代，防止旧隐藏任务盖掉新的远端会话；API 不可用时记录日志。音频/MV 页面身份改变时重新发送当前歌曲信息，旧输出的排队事件不能作用到新输出。此机制需要在目标 macOS 上实测。

## 界面语言

文案在 `internal/l10n/zh-Hans.json`、`zh-Hant.json`、`en.json`、`es.json`、`it.json` 和 `ja.json`，通过 MyGo 的 `i18n.Catalog` 读取；应用自己写的文案用 `l10n.T`，带数量的消息用 `l10n.Count` 的 ICU 单复数。歌曲名、用户歌单名等内容不要送进翻译。语言选择保存在设置中，交给 `mygo.App.SetLocale` 应用；`MYGO_LOCALE=en` 可临时预览英文，不改保存的语言。

新增或修改文案时同步所有目录并保留格式参数；加新语言时还要加进设置里的语言选项、`settings.go` 的校验和 `mygo.json` 的 `CFBundleLocalizations`。`go test ./internal/l10n` 检查参数、数量格式，并对照 `zh-Hans.json` 校验 `zh-Hant.json` 的用语与标点（术语黑名单在 `internal/l10n/testdata/zh_hant_blacklist.json`）；`go test ./internal/app -run TestLanguageSelection -count=5` 验证语言选择；`NM_FRAMES=<目录> go test ./internal/app -run TestEnglishFrames` 保存普通与最窄窗口的实际渲染。

## 从源码构建

需要 Go 1.27.3 以上，不需要 cgo。

```
go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui -s -w" -o outputs/MySpotify.exe .
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o outputs/myspotify-cli.exe ./cmd/myspotify-cli
```

在仓库根目录运行打包脚本。脚本按目标平台编译 `myspotify-cli`，再把参数传给 `go tool mygo build`，让 CLI 随播放器打包和更新。Windows 和 Linux 把 CLI 放在主程序旁，macOS 放在 `.app/Contents/Resources/`。

Windows 包可用 Git Bash 构建。Linux 包请在 Linux 或 Mac 上构建，以保留可执行权限。macOS 的 app 和 dmg 在 Mac 上构建（例如 `build.noindex/darwin-arm64/`，加 `-skip-dmg` 只出 app）。

```
sh scripts/build.sh
```

图标都由 `tools/icons.py` 画（Windows，要 Pillow，用 Edge 无头模式渲染 SVG）：`resources/icon.svg`/`icon.png` 是程序图标，`icon-small.svg` 是 16–24 像素用的简化版（两道纹、更粗），`icon.ico` 把两者按尺寸合在一起；`internal/app/tray.png` 是托盘和 Mac 菜单栏的模板图标（只有黑色和透明，Windows 深色任务栏上自动画成白色，macOS 自己染色）；`AppIcon.icon` 是 Mac Dock 用的 Icon Composer 文档（浅色/深色两种底，`mygo.json` 的 `macos.icon`，要在装了 Xcode 26 的 Mac 上 `mygo build` 才会编进去，否则退回 `icon.png` 生成的 `.icns`）。改了图标或版本号，先跑 `python tools/icons.py`，再重新生成图标、版本信息和 manifest 所在的 `rsrc_windows_amd64.syso`（版本号同时改 `mygo.json`）：

```
go run github.com/tc-hib/go-winres@v0.3.3 simply --icon resources/icon.ico --manifest gui --product-name MySpotify --file-description MySpotify --product-version 0.4.56 --file-version 0.4.56 --original-filename MySpotify.exe --arch amd64 --out rsrc
```

### 发版

macOS arm64 / amd64、Windows amd64 和 Linux amd64 在 Mac 上一次打出来。Intel Mac 为实验支持，首次构建已通过交叉编译和安装包检查，尚待真机验证登录、音乐 / MV 播放和应用内更新；Linux 也为实验支持，依赖安装与验收范围见 [LINUX.md](LINUX.md)。应用内更新只认用更新私钥签过名的包，所以发版必须用 `mygo build` 并带上私钥；`go build` 出来的版本不能自己更新。

1. 改了 `go.mod` 的话，跟着改 `licenses/`（第三方许可证，随程序发出去）和里面的 `README.txt`；漏了的话 `go test` 会提醒。
2. 改版本号：`mygo.json` 的 `version`，上面 go-winres 命令里的两个版本号（重新生成 syso）。「设置 › 关于」显示的版本直接读 `mygo.json`。
3. 在 [`CHANGELOG.md`](CHANGELOG.md) 写好这个版本的一节，「设置 › 关于」显示的更新说明就是它；缺这一节 `mygo build` 会停下。
4. 在干净的工作区里打包：

   ```sh
   MYGO_UPDATER_PRIVATE_KEY="$(cat "$HOME/Library/Application Support/mygo/update-keys/MySpotify/mygo-update.key")" \
     sh scripts/build.sh -platform darwin/arm64,darwin/amd64,windows/amd64,linux/amd64
   ```

5. 在 GitHub 上建 `v<版本>` 的 Release，先存成草稿，把附件都传上去，确认后再发布并设为 Latest。应用读的是最新 Release 里的清单，草稿对它不可见，不会出现清单已经能读到、压缩包还没传完的情况。
   - `build.noindex/darwin-arm64/`：dmg（改名为 `MySpotify-<版本>-macos-arm64.dmg`）、`vinyl-<版本>-darwin-arm64.tar.gz`、`*.delta`、`update-darwin-arm64.json`
   - `build.noindex/darwin-amd64/`：dmg（改名为 `MySpotify-<版本>-macos-amd64.dmg`）、`vinyl-<版本>-darwin-amd64.tar.gz`、`*.delta`（有旧版时）、`update-darwin-amd64.json`
   - `build.noindex/windows-amd64/`：把这个文件夹里的程序文件和一份 `README.txt` 放进 `MySpotify-<版本>-windows-amd64/` 打成同名 zip；再加上 `vinyl-<版本>-windows-amd64.tar.gz`、`*.delta`、`update-windows-amd64.json`

安卓包另外打，要 JDK、Android SDK（带 NDK）和 `gomobile`。`android/keystore.properties` 指向签名密钥，和密钥一样不进仓库；密钥丢了，已经装上的安卓版就不能覆盖升级。版本号跟着 `mygo.json` 走。下方命令会从 `CHANGELOG.md` 取对应版本的说明，在 `android/app/build/outputs/apk/release/` 生成 `MySpotify-<版本>-android-arm64.apk` 和 `update-android-arm64.json`。把这两个文件原名上传到 `v<版本>` 草稿，再发布并设为 Latest。

```sh
ANDROID_HOME=<SDK 目录> sh android/build.sh release
```

iOS 测试版不签名：`ios/build.sh device` 后，把 `ios/build/derived/Build/Products/Release-iphoneos/MySpotify.app` 放进 `Payload/` 压成 `MySpotify-<版本>-ios.ipa`。应用按这个文件名找新版本，别改。

Linux 附件包括 `.deb`、`.tar.gz`、`update-linux-amd64.json` 及 `install-linux-webview.sh`；安装脚本也随程序资源附带。依赖组件需普通桌面用户单独安装，不在安装 deb 时自动下载。

`*.delta` 是从前几个版本到这一版的增量包，`mygo build` 会读已发布的版本自动做出来，应用更新时优先下载它。

公钥写在 `mygo.json` 的 `updates` 里。私钥只放在发版的那台 Mac 上，权限 600，不进仓库。私钥丢了，已经装上的应用就收不到后续更新；被别人拿到，他就能给所有用户推任意代码。一定要另外在密码管理器里存一份。

日志（含崩溃时的堆栈）写在设置文件夹里的 `vinyl.log`，超过 1MB 挪成 `vinyl.log.1` 重新开始。

### 调试

- `NM_SHOTS=<目录>`：走一遍首页、排行榜、歌单、播放页、待播清单、搜索，每步截图（静音）。
- `NM_SHOTS=<目录> NM_SCENE=once`：静音放排行榜里的一首歌 10 秒（`NM_PLAY=<歌单/专辑/播客 URI>` 换成放那张列表的第一首），只要一次许可证，打印播放状态和缓存大小。验证真播放先用它。加 `NM_VIDEO=1` 放有视频的那首的视频（MV、视频播客），停在正在播放页。加 `NM_RATE=2` 让播客按这个倍速放（外部托管的能放，如 `spotify:show:2MAi0BvDc6GTFvKFPXnkCL`）。
- `NM_SHOTS=<目录> NM_SCENE=play`：完整验证播放（起播、拖到结尾接下一首、暂停继续、下一首），要好几次许可证，别连着跑。
- `NM_SHOTS=<目录> NM_SCENE=readme`：用真数据截 README 里的这些图，账号名显示成 Alex（首页标题和自己歌单卡片上的也换），不播放；再跑 `python tools/readme_shots.py <目录> docs/screenshots`（其他语言输出到 `docs/screenshots/<语言>`）出圆角投影的 WebP。在 Mac 上，这个场景不用系统的侧边栏材质（截图截不到它，会变成黑底），侧边栏和 Windows 一样涂上底色。这个场景退出时会写设置和播放会话，想不碰自己的就把 `APPDATA` 指到别的目录再跑（Mac 上先备份 `~/Library/Application Support/Vinyl`）。首页上 Daily Mix 的简介，Spotify 按语言分开存，只在用那种语言打开那个歌单时才生成；还没生成的语言，首页会拿别的语言的顶上。换语言截图前，先用那个语言把首页上的 Daily Mix 打开一遍。
- `NM_SHOTS=<目录> NM_SCENE=connect`：Connect 注册探针，不放音频，结束后注销测试设备。
- `NM_SHOTS=<目录> NM_SCENE=identity`：把当前登录身份导出成 `identity.json`，给下面的 LIVE 测试用。
- `NM_SHOTS=<目录> NM_SCENE=renewal`：只验证登录迁移和续期，不导出身份、不请求媒体许可证；输出 `identity ready true` 后退出。
- `LIVE=<identity.json> go test -run TestLive ./internal/spotify`：用真身份把每个接口打一遍，只读。
- `LIVE=<identity.json> LIVE_EDIT=1 go test -run TestLiveEdit ./internal/spotify`：在这个账号上建歌单、加歌、调整顺序、删歌、改名、删歌单，收藏专辑/歌单/播客、点喜欢、关注艺人，每步读回来核对，最后全部恢复原样。会真改账号。
- `LIVE=1 go test -run TestLiveScriptHashes ./internal/spotify`：检查现在用的查询哈希是否都还能在线上脚本里找到。

不带 `-H windowsgui` 编出来的版本能在控制台看到这些场景的输出。

## 官网

官网从 `main` 分支的 `docs/` 发布，不需要构建。`docs/index.html` 是中文，`docs/en.html` 是英文，两页结构一样，共用 `docs/style.css` 和 `docs/site.js`。改功能说明时同步改页面和各语言 README（`README.md`、`README.zh-CN.md`、`README.zh-TW.md`、`README.ja.md`、`README.it.md`）。
