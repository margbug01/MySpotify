#!/bin/sh
# Builds what the app is made of: binds mobile/ with gomobile, for phones and
# the simulator, then writes the Xcode project. Needs Xcode, xcodegen and
# gomobile (on PATH or in ~/go/bin).
#
#   ./build.sh             the framework and MySpotify.xcodeproj
#   ./build.sh project     the project alone, the Go code unchanged
#   ./build.sh sim         and the app for the simulator
#   ./build.sh device      and the app for a phone, unsigned
#
# TEAM=<team id> has Xcode sign for that team.
set -e
cd "$(dirname "$0")"
PATH="$PATH:$HOME/go/bin"
export TEAM="${TEAM:-}"
mkdir -p build
if [ "$1" != project ]; then
	gomobile bind -target "ios/arm64,iossimulator/$(go env GOHOSTARCH)" -iosversion 16.0 -trimpath -ldflags="-s -w" -o build/Mobile.xcframework ../mobile
fi
IOS_VERSION=$(plutil -extract version raw -o - ../mygo.json)
export IOS_VERSION
xcodegen -q
case "$1" in
sim) set -- -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' ARCHS="$(uname -m)" ;;
device) set -- -destination 'generic/platform=iOS' -configuration "${CONFIGURATION:-Release}" CODE_SIGNING_ALLOWED=NO ;;
*) exit ;;
esac
xcodebuild -project MySpotify.xcodeproj -scheme MySpotify -derivedDataPath build/derived -quiet "$@" build
find build/derived/Build/Products -maxdepth 2 -name MySpotify.app
