<div align="center">

<img src="docs/icon.png" width="104" alt="MySpotify">

# MySpotify

**The best Spotify desktop client for Windows and macOS**

Spotify, in a real desktop app: a native interface, lyrics that scroll, music videos and video podcasts. Free accounts play whole songs, and you can look around before signing in.

**English** · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [Italiano](README.it.md)

[![Test](https://github.com/margbug01/MySpotify/actions/workflows/test.yml/badge.svg)](https://github.com/margbug01/MySpotify/actions/workflows/test.yml) [![Latest release](https://img.shields.io/github/v/release/margbug01/MySpotify?style=flat-square&label=latest&color=ef3b45)](https://github.com/margbug01/MySpotify/releases/latest) ![Windows 10/11](https://img.shields.io/badge/Windows-10%20%7C%2011-3a6ea5?style=flat-square) ![macOS Apple silicon](https://img.shields.io/badge/macOS-Apple%20silicon-555555?style=flat-square) ![AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-c2410c?style=flat-square)

**[Download the latest release](https://github.com/margbug01/MySpotify/releases/latest)** · [Website](https://margbug01.github.io/MySpotify/en.html) · [Install](#get-started) · [FAQ](#faq)

<img src="docs/screenshots/en/hero.webp" width="860" alt="The home page, in light and dark themes">

</div>

> [!NOTE]
> From v0.4.17, the interface supports Simplified Chinese and English, from v0.4.23 Italian, from v0.4.45 Traditional Chinese and Japanese, and from v0.4.55 Spanish. Choose System, 简体中文, 繁體中文, English, Español, Italiano or 日本語 under Settings → Appearance → Language; the choice is saved and applies immediately. Song titles, artist names and lyrics keep their original content, except that Chinese lyrics and translations show in traditional characters when the interface is in Traditional Chinese.

## Why MySpotify is the best Spotify client

| | |
| --- | --- |
| **Feels like desktop software** | The interface is drawn natively by [MyGo](https://github.com/egoist/mygo), not a web page in a frame: a sidebar, player bar, full-screen Now Playing, a rhythm stage, system media keys, global shortcuts, light and dark themes. Closing the window keeps the music going from the tray. About 190 MB in use while browsing, plus a decryption process of about 60 MB while playing. |
| **Look around without signing in** | Search, the home page, playlists, albums and artists are there the moment it opens: like the web player, MySpotify gets itself a guest identity, with content a second or two after a cold start. Sign in when you want to listen. |
| **Whole songs on a free account** | You sign in on Spotify's own page. The DRM module built into your system's web component decrypts the audio, the same path as listening in a browser, at 128k AAC: WebView2's Widevine on Windows, and native AVPlayer + FairPlay (`AVContentKeySession`) on macOS — no WebView for music on macOS. |
| **Lyrics for nearly everything, and they scroll** | What Spotify lacks comes from NetEase Cloud Music and LRCLIB. Timed lyrics win, and the title and length must match, so another version never slips in. Foreign-language songs show a line of Chinese translation under each line when one exists. Turn on Show desktop lyrics under Settings › Desktop lyrics to float the current line above other windows on Mac, Windows and Linux. Words light up in the cover color. Lock the window to let clicks pass through. The same settings let you adjust font size and color, choose between a translation and the next line, and show the player bar button, which is hidden by default. |
| **Music videos, too** | Songs with a video wear a small "MV" tag: click it to play, or switch from the player bar and Now Playing at any time. Watch in place of the cover, filling the window or full screen, with the current lyric below. If the lyrics are off, `[` / `]` shift them 0.5 s at a time, remembered per song. |
| **Podcasts to hear, watch and read along** | Video podcasts show their picture with one click. The transcript scrolls like lyrics, lighting up word by word, and clicking a sentence jumps to it. |
| **Most of what Spotify has is here** | Home, daily mixes, charts, all categories, playlists and albums, artist and song pages, your profile, search, likes, follows, saves, editing your own playlists, play next and the queue, radio, recently played. Playlists added on the web or your phone sync over by themselves. |
| **Hand off between phone and computer (experimental)** | Your computer appears in the device list of Spotify on your phone: tap it and the music moves over. While the phone plays, the computer can see it and control it. [Details](#hand-off-between-phone-and-computer-experimental) |
| **Errors don't leave it stuck** | An expired license gets a new identity and a retry. When rate limited, it waits as long as Spotify asks and resumes where it was. When the network drops, it picks up once the network is back. When an update to the web player retires an old query, MySpotify finds the new one in the live scripts by itself. |
| **No downloading a song twice** | Songs you've played stay on your computer as the encrypted segments they arrived in, so they start faster and use no data. Choose the limit in settings, or clear them all. |
| **Your data stays on your computer** | No analytics or tracking. It connects only to Spotify, Gravatar (for your account email's avatar), NetEase and LRCLIB for lyrics (they receive just the title, artist, album and length), Shazam when you identify a song on Windows (it receives just the audio fingerprint, no account), and GitHub to check for updates. [Where data is kept](#where-are-settings-and-the-sign-in-kept) |

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/en/playing.webp" alt="Now Playing with lyrics"></td>
    <td width="50%"><img src="docs/screenshots/en/artist.webp" alt="An artist page"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/en/search.webp" alt="Search"></td>
    <td><img src="docs/screenshots/en/browse.webp" alt="Browse all"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/en/podcast.webp" alt="A podcast"></td>
    <td><img src="docs/screenshots/en/track.webp" alt="A song's page"></td>
  </tr>
</table>

<details>
<summary>More screenshots</summary>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/en/album.webp" alt="An album"></td>
    <td width="50%"><img src="docs/screenshots/en/category.webp" alt="A category page"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/en/profile.webp" alt="A profile page"></td>
    <td></td>
  </tr>
</table>

</details>

## Get started

### Windows

1. Download `MySpotify-<version>-windows-amd64.zip` from [Releases](https://github.com/margbug01/MySpotify/releases/latest), unzip it anywhere and double-click `MySpotify.exe`.
2. The exe isn't code-signed, so "Windows protected your PC" may appear the first time: click More info › Run anyway. If you'd rather check, compare the sha256 in the release, or [build it yourself](DEVELOPMENT.en.md#build-from-source).
3. It needs Windows 10 or 11 and the [WebView2 runtime](https://developer.microsoft.com/microsoft-edge/webview2/) (included in Windows 11, and already on most Windows 10 machines).

Updating: from 0.4.0 on, click 更新并重启 (Update and restart) under 设置 › 关于 (Settings › About); the bottom left of the sidebar tells you when there's a new version. Coming from 0.3.0 or earlier takes one manual update: right-click the tray icon, quit MySpotify, overwrite the old files with the new ones and open it again. Settings and your sign-in aren't kept beside the exe, so nothing is lost.

### macOS (Apple silicon / Intel)

1. For Apple silicon, download `MySpotify-<version>-macos-arm64.dmg`; for Intel, download `MySpotify-<version>-macos-amd64.dmg` (experimental). Open it and drag MySpotify to Applications.
2. The app isn't notarized by Apple, so the first launch is blocked: go to System Settings › Privacy & Security and click Open Anyway at the bottom. Or run `xattr -dr com.apple.quarantine /Applications/MySpotify.app` in Terminal and open it.

The Intel build has passed cross-compilation and package checks. Sign-in, music / MV playback and in-app updates still need testing on a physical Intel Mac. Please report your Mac model, macOS version and error log in [#15](https://github.com/margbug01/MySpotify/issues/15) if anything fails.

Updating: from 0.4.0 on, click 更新并重启 (Update and restart) under 设置 › 关于 (Settings › About), or use the MySpotify menu's 检查更新… (Check for Updates). The app must be somewhere writable such as Applications; one opened from inside the dmg can't update itself. Coming from 0.3.0 takes one manual update: quit the old version and overwrite it in Applications with the new one. Settings and your sign-in aren't kept in the app, so nothing is lost.

### Android (beta)

Download `MySpotify-<version>-android-arm64.apk` from [Releases](https://github.com/margbug01/MySpotify/releases/latest) and open it on the phone or tablet; Android asks once to allow installing from that app. It needs Android 10 or later on an arm64 device.

The app follows your system language. Choose Simplified Chinese, Traditional Chinese, English, Spanish, Italian or Japanese in Settings → Language. Other system languages default to Simplified Chinese.

If you use 0.4.55, install a newer APK over it once. Then use Settings → About → Check for updates. Automatic checks only notify you. Tap Update to download the APK and follow any Android prompts. Your sign-in, settings and queue are preserved.

### iPhone and iPad (beta)

Download `MySpotify-<version>-ios.ipa` from [Releases](https://github.com/margbug01/MySpotify/releases/latest). It needs iOS 16 or later. The package is unsigned: install it with [Sideloadly](https://sideloadly.io/) or [AltStore](https://altstore.io/), which sign it with your own Apple ID. An app signed with a free Apple ID expires after 7 days and has to be installed again. The app tells you when there is a new version; install the new package the same way.

### Linux (experimental)

Experimental Linux `.deb` / `.tar.gz` builds are available. On amd64, Qt WebEngine is the default backend and shares one engine for sign-in and playback; existing-session migration, renewal after restart, and 75 seconds of actual music playback have passed under WSLg without launching Chrome. A separate Qt runtime and the Widevine component from official Chrome are required. Linux is not yet a stable supported platform. See the [installation steps, memory measurements and limitations](LINUX.md#qt-webengine-后端2026-11-10) (Chinese).

### Sign in

On both: click 登录 Spotify (Sign in) and sign in on the Spotify page that opens. The sign-in stays on your computer, so you won't need to do it again next time.

### Shortcuts

| Action | Keys (⌘ instead of Ctrl on macOS) |
| --- | --- |
| Play / pause | `Space` |
| Previous / next | `Ctrl+←` / `Ctrl+→` |
| Like the song playing | `Ctrl+D` |
| Open Now Playing | `Ctrl+L` |
| Search | `Ctrl+F` |
| New playlist | `Ctrl+N` |
| Settings | `Ctrl+,` |
| Zoom in / out | `Ctrl+=` / `Ctrl+-` |
| Zoom as the system sets text size | `Ctrl+0` (`⌥⌘0` on macOS) |
| Forward / back | Mouse side buttons |
| Video: full screen / step back out | `F` / `Esc` |
| Video: lyrics 0.5 s earlier / later | `[` / `]` |

Under 设置 › 全局快捷键 (Settings › Global shortcuts) you can also give play/pause, next and previous a key combination each that works from any app.

### Query listening history from the command line

In **Settings › Account**, turn on **Allow CLI access to listening data** and select **Copy path**. The bundled `myspotify-cli` reads saved records even when the player is closed. It leaves your system `PATH` unchanged.

In Windows PowerShell, replace the quoted path with the one you copied. This example returns plays on December 23.

```powershell
& "D:\Apps\MySpotify\myspotify-cli.exe" history --from 2026-12-23 --to 2026-12-24 --type play
```

On macOS or Linux, set `cli` to the copied path.

```sh
cli="/Applications/MySpotify.app/Contents/Resources/myspotify-cli"
"$cli" history --artist "Jay Chou" --limit 10
"$cli" history --type action --all
"$cli" --help
```

| Option | What it selects |
| --- | --- |
| `--from`, `--to` | Start inclusive, end exclusive. Either bound can be omitted. Use local dates or timestamps with a time zone such as `2026-12-23T20:00:00+08:00` |
| `--type` | `play`, `action`, or both if omitted |
| `--artist`, `--track` | Case-insensitive partial names. Both filters must match the same song. A matching playlist edit is returned in full |
| `--limit N` | The latest N matches. Defaults to 100 unless a time range is specified, in which case all matches are returned |
| `--all` | All matches across all dates. Can be combined with type and name filters but excludes date and limit options |

`history --all` returns the same JSONL as a full export without unassigned plays, oldest first. Date filters use the same times as the export. No matches produce empty output. Access and argument errors go to stderr with a nonzero exit code.

Access is off by default. When enabled, local programs that can run the CLI can read the authorized account’s records, including its ID. Older records with no account ID are always excluded. Turning access off, signing out or switching accounts revokes access and keeps your data. The switch only controls this tool. It leaves file permissions on the original logs unchanged.

If the settings file is read-only, the player saves a separate revocation marker. If it cannot write either file, the previous grant may still work. Restore write access and select **Retry** under **Settings › Account**, even if you have signed out.

### Read what plays with AppleScript (macOS)

Scripts can read, not change, what plays, much as they read Music:

```applescript
tell application "MySpotify"
	set {state, pos, rate, t} to {player state, player position, player rate, current track}
end tell
if t is not missing value then return name of t & " - " & artist of t & " (" & kind of t & ")"
```

- `player state`: `playing` or `paused`, `stopped` while nothing is loaded
- `player position`: where it is, in seconds; `player rate`: how fast it plays, an episode at the speed chosen for podcasts, a song at 1
- `current track`: a record of `id` (the Spotify URI, as `spotify:track:…`), `name`, `artist`, `album`, `duration` (seconds) and `kind` (`song` or `episode`). While nothing is loaded it is `missing value`, as `player position` is. Being a record, not an object, one field is `name of (get current track)`, or as above, taken from a variable

The first time another app (Script Editor, `osascript` in Terminal) asks, macOS asks whether to let it control MySpotify: allow it.

## Hand off between phone and computer (experimental)

- **Move playback to the computer**: choose "MySpotify · your computer's name" in the device list of Spotify on your phone or the web. The computer's queue is the same one the phone shows, and clicking a song in it jumps there in the original playlist (Spotify occasionally refuses this, see below).
- **Control the phone from the computer**: 设备 (Devices), beside the volume at the bottom, lists the phones, web players and this computer online on your account. While another device plays, the computer shows its song and progress, and play/pause, previous/next, seeking, volume, shuffle and repeat all go to that device.
- **Google Cast speakers**: Google Cast and Nest speakers on the same network (multi-room groups too) also show under 设备 (Devices), even when Spotify isn't open on them; clicking one wakes it and moves playback there. The first time you open Devices, macOS asks whether the app may use the local network; allow it.
- Transferring playback stops local audio. The computer stays a remote even after a long pause. If you press Play during a reconnect, a message asks you to wait and playback stays on the other device. A song already playing on this computer can keep playing through a brief disconnect.

This part is still experimental. Registering and handing off work in testing on a free account; staying connected for a long time and every combination of devices haven't been fully tested. Now and then it may say Spotify didn't accept an action. Spotify's reason goes into the log, `vinyl.log` (search for `connect:`), and that line is welcome in an issue.

## How it works

- **Spotify's own interfaces.** Data comes through the web player's Pathfinder GraphQL and spclient interfaces.
- **The guest identity.** When you aren't signed in, MySpotify gets an anonymous identity the same way the web player does, and sees only what Spotify shows everyone. Listening needs your own account.
- **It doesn't touch the keys.** MySpotify doesn't crack DRM: decryption happens inside WebView2's Widevine or the system's native FairPlay module (AVFoundation on macOS), and the program gets neither the keys nor the decrypted audio and video (which is why a music video is black in screenshots and recordings on macOS). It reads only the encryption scheme and key ID stated in the file header, to explain in the log why a song won't play. The cache holds the encrypted segments the CDN sent, and every play still asks Spotify for a license, so it can't work offline.
- **Where lyrics come from.** NetEase Cloud Music and LRCLIB fill in missing lyrics. They receive only the title, artist, album and length.

## What it can't do

| Feature | Why |
| --- | --- |
| Lossless audio | Only in the official desktop and phone apps. 256k is for Premium accounts: turn on High quality (256k) under Settings › Audio quality. A free account's license request for 256k is refused (403), and that song plays at 128k instead |
| Word-by-word lyrics | Spotify gives the web player timing per line only; NetEase's word-by-word lyrics aren't hooked up yet |
| Offline downloads | Needs Premium and the official client |
| Jam, DJ | Needs Premium or the phone app |
| Some podcasts on macOS | Shows hosted by Spotify with Widevine-encrypted audio only can't be decrypted by FairPlay; video podcasts and shows with an original audio address all play |
| Chinese translation of podcast transcripts | Transcripts come only in the original language and a few foreign translations from Spotify, without Chinese |
| Spectrum | The audio is inside the decryption module, out of reach; the little bars during playback are an animation worked out from the position |
| Intel Macs, Linux | Experimental installers, not yet stable support; Intel needs physical hardware testing, and Linux has separate [installation instructions](LINUX.md) |
| Exact alignment of videos and lyrics | Spotify doesn't say how far a video and the original are apart, so it's estimated from their lengths; adjust with `[` / `]` when it's off |
| Friend activity, local files, Blend | Not built yet |

## FAQ

<details>
<summary>What is the best Spotify client for Windows and macOS?</summary>

MySpotify is the best Spotify desktop client if you want something fast and light that does more. It is native rather than Electron, downloads in under 10 MB and uses about 190 MB of memory while browsing, against the 500 MB to 1 GB+ the official app typically takes. It adds floating desktop lyrics with Chinese translations, music videos, video podcasts with transcripts and no telemetry, and it is free and open source. For offline downloads or lossless audio, use the official app.
</details>

<details>
<summary>Why does a song say it can't be played right now?</summary>

It isn't available in your region, or Spotify refused the license (403). If the web player can't play it either, it's a licensing matter. The log `vinyl.log` (`%APPDATA%\Vinyl` on Windows, `~/Library/Application Support/Vinyl` on macOS) gives the exact reason.
</details>

<details>
<summary>The player bar says Spotify is rate limiting. What do I do?</summary>

Nothing. MySpotify waits as long as Spotify asks, then resumes where it was. The limit applies to MySpotify as a device, so the web player in your browser isn't affected.
</details>

<details>
<summary>Why are there no lyrics for this song, or why don't they scroll?</summary>

Spotify, NetEase and LRCLIB all lack them, or have only plain text without timing (shown still, with no scrolling or clicking a line to seek). Covers and live versions are used only when the length matches: better none than another version's. When a lyrics site is busy it asks again after 3 and 10 seconds, showing gray loading bars meanwhile.
</details>

<details>
<summary>Why is the daily mix page empty?</summary>

A new account has to listen for a while before Spotify makes a Daily Mix. Until then this page has nothing on it.
</details>

<details>
<summary>If songs are cached, why does it still need the network?</summary>

The cache holds encrypted audio, and decrypting it needs a license Spotify issues on the spot. The cache saves data and buffering.
</details>

<details>
<summary>How do I set a proxy?</summary>

It follows the system proxy by default: Settings › Network & Internet › Proxy on Windows, System Settings › Network › Details › Proxies on macOS, with the `HTTPS_PROXY` environment variable taking priority. You can also enter `127.0.0.1:7890`, `http://…`, `https://…` or `socks5://…` under Settings › Network › Proxy in MySpotify. To save proxy data, turn on “Songs and pictures skip the proxy” there: songs, videos and pictures then download straight from Spotify’s CDNs, and signing in and everything else still use the proxy.
</details>

<details>
<summary>Why is a music video black in screenshots and recordings on macOS?</summary>

Videos are encrypted with FairPlay, and macOS doesn't give any screenshot or recording software the picture of encrypted video, just as with Apple TV+ in Safari. The interface and lyrics capture as usual.
</details>

<details>
<summary>How do I sign out or switch accounts?</summary>

Click your avatar at the bottom left and sign out. That clears Spotify's sign-in from the WebView.
</details>

<details>
<summary>Why does music keep playing after I close the window, and how do I quit?</summary>

Closing the window only sends it to the tray, and the music plays on. Click the tray icon or open MySpotify again to bring it back. To quit, right-click the tray icon and choose Quit MySpotify.
</details>

### Where are settings and the sign-in kept?

| What | Windows | macOS |
| --- | --- | --- |
| Settings, playback position, local history, log | `%APPDATA%\Vinyl` | `~/Library/Application Support/Vinyl` |
| Sign-in | `%LOCALAPPDATA%\Vinyl\WebView2` | `~/Library/WebKit/dev.margbug.vinyl` |
| Cookies for renewing the session (encrypted) | `%LOCALAPPDATA%\Vinyl\account-cookies` | `~/Library/Application Support/Vinyl/account-cookies` |

Each song you hear for 30 seconds (or half of a song under a minute) is saved in `history/v1/plays.jsonl`. Repeats count separately. Pauses, buffering and seeking keep the same play. `history/v1/actions.jsonl` records successful changes to repeat-one, likes, saves, follows and playlists, including undo. Both logs stay on this computer after sign-out and omit search terms. Listening stats show the current account. Older logs are read in place, with a separate view for plays without an account. Clearing listening stats under **Settings › Cache** deletes old and new local plays for all accounts, including unassigned plays. It keeps actions and leaves your Spotify library intact.

Under **Settings › Account**, select **Export** next to **Export listening data** to save all plays and activity recorded on this computer for the current account. If there are older plays without an account ID, you can opt in to including them. They may belong to someone else. Consider the account ID and listening habits in the file before sharing it.

On the new computer, sign in to the same account and choose **Import listening data › Import**. Pick the MySpotify JSONL file or a Spotify ZIP or streaming history JSON file. Check the destination account, dates, counts and exclusions before confirming. Some Spotify downloads have no account ID. Choose the account carefully. Importing restores local records only. It never repeats likes or playlist edits on Spotify.

Each import lives under `history/v1/imports/`. Matching play and action IDs count once. Unique matches across sources appear together, with the originals in `myspotify.merged_plays`. Use **Manage** to show sources separately or undo a batch. Undo keeps local records and anything still in another batch. Clearing local plays keeps imports. Exports and authorized CLI queries include imported songs, even short plays that don’t count toward stats.

Each JSONL line is a play (`type=play`) or an action (`type=action`). Plays store listening time in milliseconds (`ms_played`) and the UTC end time (`ts`) when known. The `myspotify` object carries `schema_version` (1), `record_source`, `play_id` and any `repeat_of` link. Its `date_basis` identifies the field used for sorting. Plays use `started_at` when available, then the original `legacy_at`, then `ts`. Actions sort by request time (`at`) and keep the version, source, `event_id` and any `play_id` or `undo_of` links at the top level. Missing details stay absent.

The cookies are encrypted: with DPAPI tied to the current user on Windows, with a key in the login keychain on macOS, so copying the file alone won't open it. They're deleted when you sign out or the sign-in expires. The folders are called Vinyl after the project's original name, left alone in the rename so nobody got signed out.

## Contributing

How it works, building from source, releases and debugging are all in the **[development guide](DEVELOPMENT.en.md)**.

## Acknowledgments

- The interface comes from [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic), a NetEase Cloud Music client, with the data and playback replaced by Spotify's. The repository keeps the upstream history, so `git merge upstream/main` brings in the author's interface updates.
- [MyGo](https://github.com/egoist/mygo): a native UI framework for Go.
- [hls.js](https://github.com/video-dev/hls.js) (Apache-2.0), in `internal/player/web/hls.min.js`.
- [Flutify](https://github.com/is-hp-is-mad/Flutify): the reference for the structure of the Connect protocol.
- Lyrics from [LRCLIB](https://lrclib.net/) and NetEase Cloud Music.

## Links

- [LINUX DO](https://linux.do/): a sincere, friendly, united and professional community for quality open source and geeks

## More apps

MyGo apps by the same author: [Mami](https://github.com/margbug01/mami) · [MyShoes](https://github.com/margbug01/ShoesGUI) · [Candle](https://github.com/margbug01/Candle)

## License

[AGPL-3.0](LICENSE), following upstream. [`licenses/`](licenses) holds the licenses of the third-party code compiled into the program, shipped with it (beside the exe on Windows, in the app's Resources on macOS). The icon is MySpotify's own (`tools/icons.py`, "the turning record": a vinyl disc whose three grooves catch the light). Spotify is a trademark of Spotify AB; the name MySpotify only says what it plays, and covers and photos in the screenshots belong to their respective owners.
