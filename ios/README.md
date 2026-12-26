# MySpotify for iOS: design prototype

UIKit screens and their motion, for settling the design before the app is built. The data is made up: nothing plays and nothing goes to Spotify. The lyrics are placeholder lines, not any song's words.

```sh
./shoot.sh    # build, run in the simulator, save a PNG of each screen to shots/
./record.sh   # record the motion (needs AXe for the touches, and ffmpeg)
```

It builds for iOS 16 and later. From iOS 26 the folding bottom bar is the system's (`UITabBarController`); before that it is `FloatingBar` in `Bar.swift`.

Not verified yet:

- It has only run on the iOS 27 simulator. The pre-26 bar was tried there by launching with `-legacy 1`, not on iOS 16 itself.
- Playback. The app is meant to decrypt FairPlay in a `WKWebView`, as the macOS app does; whether that keeps playing, and moves to the next song, with the screen locked needs testing on a phone first.
