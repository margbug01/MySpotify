# MySpotify for iOS and iPadOS: design prototype

UIKit screens and their motion, for settling the design before the app is built. The data is made up: nothing plays and nothing goes to Spotify. The lyrics are placeholder lines, not any song's words.

```sh
./shoot.sh    # build, run in the simulator, save a PNG of each screen to shots/
./record.sh   # record the motion (needs AXe for the touches, and ffmpeg)
```

It builds for iOS 16 and later. From iOS 26 the folding bottom bar is the system's (`UITabBarController`); before that it is `FloatingBar` in `Bar.swift`.

## iPad

A window at least 600pt wide and 500pt tall gets the pad's layout; anything smaller gets the phone's, tabs and all. It is made of the system's own pieces (`Pad.swift`), so from iOS 26 the side bar, the bar buttons and the search field are Liquid Glass without any drawing of ours.

- A `UISplitViewController`: the side bar stays beside the page from 1000pt, and slides over it below that. It holds home, search, recently played, albums, artists and the playlists.
- The system's navigation bar and back button. A page's large title, search with `UISearchController`, the account button on the pages the side bar leads to.
- The phone's mini player, floating on glass at the foot of the page. The player grows out of it.
- An album or playlist held sideways keeps its cover and buttons on the left while the tracks scroll. Its buttons are icons alone, on the phone too: keep, play, shuffle.

```sh
DEV='iPad Pro 11-inch (M5)' OUT=shots-ipad SCREENS='home search results album liked artist drawer' ./shoot.sh
# turn the simulator, then run it again
xcrun devicectl device orientation set --device <udid> landscapeLeft
```

Not verified yet:

- It has only run on the iOS 27 simulator, on an iPhone 17 and 11-inch iPad Pros. The pre-26 bar was tried there by launching with `-legacy 1`, not on iOS 16 itself.
- The iPad layout has not run on a real iPad, or in the simulator at the sizes of the mini and the 13-inch.
- Pinyin typed into the pad's search field searches once it is committed.
- Playback. The app is meant to decrypt FairPlay in a `WKWebView`, as the macOS app does; whether that keeps playing, and moves to the next song, with the screen locked needs testing on a phone first.
