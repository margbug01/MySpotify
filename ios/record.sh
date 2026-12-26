#!/bin/sh
# Record the prototype: the player plays its own motion; browsing is driven by real touches
# (AXe), since the system only folds the tab bar for a finger. Run shoot.sh first.
cd "$(dirname "$0")"
# AXe needs a UDID, so a name is looked up.
DEV=${DEV:-iPhone 17}
DEV=$(xcrun simctl list devices available | grep -F "$DEV (" | head -1 | grep -oE '[0-9A-F-]{36}' || echo "$DEV")
ID=dev.margbug.vinyl.design
xcrun simctl bootstatus "$DEV" -b >/dev/null
start() { # name launch-args...
    name=$1; shift
    xcrun simctl terminate "$DEV" $ID >/dev/null 2>&1
    xcrun simctl launch "$DEV" $ID -screen home -AppleLanguages '(zh-Hans)' "$@" >/dev/null
    sleep 3
    xcrun simctl io "$DEV" recordVideo --codec h264 --force "$name.raw.mp4" >/dev/null 2>&1 &
    REC=$!
    sleep 1
}
stop() { # name
    kill -INT $REC; wait $REC
    ffmpeg -loglevel error -y -i "$1.raw.mp4" -vf scale=604:-2 -c:v libx264 -crf 26 -pix_fmt yuv420p "$1.mp4" && rm "$1.raw.mp4"
}
up() { axe swipe --start-x 200 --start-y 640 --end-x 200 --end-y 260 --duration 0.45 --udid "$DEV" >/dev/null; sleep 1.4; }
down() { axe swipe --start-x 200 --start-y 300 --end-x 200 --end-y 620 --duration 0.45 --udid "$DEV" >/dev/null; sleep 1.4; }
tap() { axe tap -x "$1" -y "$2" --udid "$DEV" >/dev/null; sleep "${3:-1.4}"; }

[ "$1" = browse ] || { start demo-player -demo player; sleep 24; stop demo-player; }

start demo-browse
up; down; up
tap 52 805        # the folded tab, to open the bar again
tap 180 805 1.6   # the library
tap 100 620 1.6   # its first album
up; up; down; down
stop demo-browse
