#!/bin/sh
# Runs the debug app in the simulator and saves a picture of each screen (see Mock.swift for their names).
# Build it first: ./build.sh sim. Playing, lyrics, queue and the like need MOCK=1, a made-up listener.
#
#   DEV='iPad Pro 11-inch (M5)' OUT=shots-ipad SCREENS='home album settings' ./shoot.sh
set -e
cd "$(dirname "$0")"
DEV=${DEV:-iPhone 17}
OUT=${OUT:-shots}
ID=dev.margbug.vinyl.ios
mkdir -p "$OUT"
xcrun simctl bootstatus "$DEV" -b >/dev/null
xcrun simctl install "$DEV" build/derived/Build/Products/Debug-iphonesimulator/MySpotify.app
for s in ${SCREENS:-home search results album artist settings}; do
	xcrun simctl terminate "$DEV" $ID 2>/dev/null || true
	xcrun simctl launch "$DEV" $ID -screen "$s" -mock "${MOCK:-0}" ${ARGS:-} >/dev/null
	sleep "${WAIT:-9}"
	xcrun simctl io "$DEV" screenshot "$OUT/$s${TAG:-}.png" >/dev/null 2>&1
done
