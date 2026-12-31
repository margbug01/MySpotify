# MySpotify for iOS and iPadOS

A Spotify client for iPhone and iPad, from iOS 16. The screens are UIKit; Spotify's catalogue, the sign-in and the player are the desktop app's, in Go (`mobile/`), bound with gomobile. Songs play in `AVPlayer` with FairPlay keys (`internal/player/avplayer_*.go`), as on macOS, with no web view.

## Build

Needs Xcode, [xcodegen](https://github.com/yonaskolb/XcodeGen) and [gomobile](https://pkg.go.dev/golang.org/x/mobile/cmd/gomobile) (on `PATH` or in `~/go/bin`).

```sh
TEAM=<team id> ./build.sh   # build/Mobile.xcframework and MySpotify.xcodeproj; then run it from Xcode
./build.sh project          # the project alone, after adding a Swift file
./build.sh sim              # and the app for the simulator
./build.sh device           # and the app for a phone, unsigned
```

`TEAM` is the Apple developer team that signs it; without it, choose one in Xcode. The framework, the project and what they build are not kept in git. Run `build.sh` again after a change to the Go code.

## What is where

| File | |
| --- | --- |
| `App.swift` | The start, the window |
| `Vinyl.swift` | The Go side: what plays, who is signed in, the library, and every call to Go |
| `Audio.swift` | The audio session, the lock screen, calls, headphones, the time between songs in the background |
| `Model.swift` | Go's JSON |
| `Feed.swift`, `Pages.swift` | The pages, on the phone and the pad: one collection view of blocks |
| `Palette.swift` | The colours an album's page, and the day's mix on home, take from a cover |
| `Titles.swift` | Folds a concert's name out of its songs' names, on an album's page only; `tests/check_titles.swift` checks it |
| `Player.swift` | The full player, its queue and lyrics; `Root`, which holds the layouts under it |
| `Bar.swift` | The phone's tabs. From iOS 26 the folding bar is the system's; before, `FloatingBar` |
| `Pad.swift` | The pad's split view and side bar |
| `Menus.swift`, `Settings.swift`, `SignIn.swift`, `Covers.swift` | What they say |
| `Mock.swift` | Debug builds only: opens a screen, or makes up a listener, for looking at it |

A window at least 600pt wide and 500pt tall gets the pad's layout; anything smaller gets the phone's.

## The simulator

It has no FairPlay, so songs do not play there. Browsing works, signed out too. To look at the screens that need a listener, launch with made-up state:

```sh
./shoot.sh                                                  # home, search, an album... into shots/
MOCK=1 SCREENS='playing lyrics queue library mine' ./shoot.sh
MOCK=1 DEV='iPad Pro 11-inch (M5)' OUT=shots-ipad ./shoot.sh
```

## When something does not play

The log is `Library/Application Support/Vinyl/vinyl.log` in the app, and 设置 › 导出日志 shares it. For each song, in order:

1. `app: playback: spotify:track:… loading=true`: the song was asked for.
2. `player: avplayer track N key request`: AVPlayer has the playlist and wants its key. Without this line, the local server or the playlist is at fault.
3. `licence granted`, then `content key request succeeded`; or `licence failed: status=…`, `SPC error`, `certificate error`.
4. `playback error: …`: AVPlayer gave the song up, with its reason.

`app: background: …` lines say when the app left the screen, and when it held on for the next song. `audio:` lines are the session, calls and headphones.
