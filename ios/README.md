# MySpotify for iOS and iPadOS: design prototype

UIKit screens and their motion, for settling the design before the app is built. The data is made up: nothing plays and nothing goes to Spotify. The lyrics are placeholder lines, not any song's words.

```sh
./shoot.sh    # build, run in the simulator, save a PNG of each screen to shots/
./record.sh   # record the motion (needs AXe for the touches, and ffmpeg)
```

It builds for iOS 16 and later. From iOS 26 the folding bottom bar is the system's (`UITabBarController`); before that it is `FloatingBar` in `Bar.swift`.

## iPad

A pad is laid out as the desktop app is (`Pad.swift`, with the desktop's colors and Spotify's green for its accent). The window's size picks the layout, not the device, so it follows rotation and window resizing.

| Window | Layout |
| --- | --- |
| under 600pt wide, or under 500pt high (a phone held sideways) | the phone's screens |
| 600 to 999pt | back and forward on top, the player along the foot, the side bar in a drawer |
| 1000pt and up | the same, with the side bar beside the page |

- The side bar has the search field, the five pages, the listener's playlists, what they saved, the artists they follow and the account row.
- Held sideways and at least 900pt wide, the full player puts lyrics or the queue beside the cover, and the controls do not tuck away. An album, playlist or artist held sideways keeps its cover and buttons on the left.
- A page open on the pad opens in the nearest of the phone's tabs when the window narrows, and back again.

```sh
SCREENS="home daily charts browse recent search album playlist liked artist drawer playing lyrics queue" DEV=<pad udid> OUT=shots-ipad ./shoot.sh
# turn the simulator, then run it again for landscape
xcrun devicectl device orientation set --device <udid> landscapeLeft
```

Not verified yet:

- It has only run on the iOS 27 simulator, on an iPhone 17 and 11-inch iPad Pros. The pre-26 bar was tried there by launching with `-legacy 1`, not on iOS 16 itself.
- The iPad layout has not run on a real iPad, or in the simulator at the sizes of the mini and the 13-inch.
- Pinyin typed into the pad's search field searches once it is committed.
- Playback. The app is meant to decrypt FairPlay in a `WKWebView`, as the macOS app does; whether that keeps playing, and moves to the next song, with the screen locked needs testing on a phone first.
