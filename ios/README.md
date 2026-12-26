# MySpotify for iOS and iPadOS: design prototype

UIKit screens and their motion, for settling the design before the app is built. The data is made up: nothing plays and nothing goes to Spotify. The lyrics are placeholder lines, not any song's words.

```sh
./shoot.sh    # build, run in the simulator, save a PNG of each screen to shots/
./record.sh   # record the motion (needs AXe for the touches, and ffmpeg)
```

It builds for iOS 16 and later. From iOS 26 the folding bottom bar is the system's (`UITabBarController`); before that it is `FloatingBar` in `Bar.swift`.

## iPad

The window's width picks the layout, not the device, so it follows rotation and window resizing; the open page and the playing song stay.

| Width | Navigation |
| --- | --- |
| under 600pt | the phone's: folding bottom bar with the mini player |
| 600 to 999pt | a rail of icons, a play bar that stays |
| 1000pt and up | a side bar with the playlists, the same play bar |

- Held sideways and at least 900pt wide, the player puts the cover and controls on the left and lyrics or the queue on the right. The controls do not tuck away there.
- An album or playlist held sideways keeps its cover and buttons on the left; only the tracks scroll.
- Grids and shelves add columns as the window widens, with cards of 170pt or more.

The iPhone stays portrait. The side bar is our own (`SideBar` in `Bar.swift`), the same on every iOS version.

```sh
DEV='iPad Pro 11-inch (M5)' OUT=shots-ipad ./shoot.sh
# turn the simulator, then run it again for landscape
xcrun devicectl device orientation set --device <udid> landscapeLeft
```

Not verified yet:

- It has only run on the iOS 27 simulator, on an iPhone 17 and an iPad Pro 11-inch. The pre-26 bar was tried there by launching with `-legacy 1`, not on iOS 16 itself.
- The iPad layout has not run on a real iPad, or in the simulator at the sizes of the mini and the 13-inch.
- Playback. The app is meant to decrypt FairPlay in a `WKWebView`, as the macOS app does; whether that keeps playing, and moves to the next song, with the screen locked needs testing on a phone first.
