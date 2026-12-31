#!/bin/sh
# Builds the Android app: binds mobile/ with gomobile, then the APK with
# Gradle. Needs ANDROID_HOME with an NDK in it, and gomobile on PATH.
#
#   sh build.sh            the debug APK
#   sh build.sh release    the release APK, signed with the key
#                          keystore.properties names (see app/build.gradle.kts)
#
# What follows is passed to Gradle, as -Dhttps.proxyHost=... for a proxy.
set -e
cd "$(dirname "$0")"
: "${ANDROID_HOME:?set ANDROID_HOME to the Android SDK}"
if [ -z "$ANDROID_NDK_HOME" ]; then
	ANDROID_NDK_HOME=$(ls -d "$ANDROID_HOME"/ndk/* | sort -V | tail -1)
	export ANDROID_NDK_HOME
fi
variant=debug
if [ "$1" = release ]; then
	variant=release
	shift
	if [ ! -f keystore.properties ]; then
		echo "keystore.properties is missing: the release APK would be unsigned" >&2
		exit 1
	fi
fi
mkdir -p app/libs
if [ $variant = release ]; then
	gomobile bind -target android/arm64 -androidapi 29 -javapkg dev.margbug.vinyl -trimpath -ldflags="-s -w" -o app/libs/vinyl.aar ../mobile
	gradle -q androidReleaseAssets "$@"
else
	gomobile bind -target android/arm64 -androidapi 29 -javapkg dev.margbug.vinyl -o app/libs/vinyl.aar ../mobile
	gradle -q assembleDebug "$@"
	echo "app/build/outputs/apk/debug/app-debug.apk"
fi
