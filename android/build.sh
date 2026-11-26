#!/bin/sh
# Builds the Android app: binds mobile/ with gomobile, then the APK with
# Gradle. Needs ANDROID_HOME with an NDK in it, and gomobile on PATH.
set -e
cd "$(dirname "$0")"
: "${ANDROID_HOME:?set ANDROID_HOME to the Android SDK}"
if [ -z "$ANDROID_NDK_HOME" ]; then
	ANDROID_NDK_HOME=$(ls -d "$ANDROID_HOME"/ndk/* | sort -V | tail -1)
	export ANDROID_NDK_HOME
fi
mkdir -p app/libs
gomobile bind -target android/arm64 -androidapi 29 -javapkg dev.margbug.vinyl -o app/libs/vinyl.aar ../mobile
gradle -q assembleDebug "$@"
echo app/build/outputs/apk/debug/app-debug.apk
