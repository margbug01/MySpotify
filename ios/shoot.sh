#!/bin/sh
# Build the design prototype, run it in the simulator and save one PNG per screen into shots/.
set -e
cd "$(dirname "$0")"
DEV=${DEV:-iPhone 17} # a simulator name or UDID; DEV and OUT pick another
OUT=${OUT:-shots}
APP="${TMPDIR:-/tmp}/myspotify-design/Design.app"
mkdir -p "$APP" "$OUT"
# The covers are cut out of the website's screenshots, so no artwork is kept here.
crop() { # name screenshot x y side
    sips --cropOffset "$4" "$3" -c "$5" "$5" "../docs/screenshots/$2.webp" -s format png --out "$APP/$1.png" >/dev/null
}
crop wgo album 328 105 234
crop duo search 342 558 192
crop stranger search 558 568 191
crop admit search 774 568 191
crop canto search 989 568 191
crop question search 1204 569 191
crop sun search 557 239 192
crop tao search 773 239 192
crop eason search 342 239 192
crop hits category 342 291 193
crop top category 773 291 193
crop next category 1203 292 193
crop rnb category 988 647 193
crop mint category 1203 647 193
crop replay category 988 282 193
crop friday category 557 291 193
crop rock category 557 647 193
crop frontline category 773 637 193
crop khalil search 988 239 192
crop jj search 1204 239 192
# The middle of an artist's circle, for a square.
crop easonsq search 370 267 136
xcrun -sdk iphonesimulator swiftc -parse-as-library -target arm64-apple-ios16.0-simulator Design.swift Motion.swift Player.swift Bar.swift Pad.swift -o "$APP/Design"
cat > "$APP/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>dev.margbug.vinyl.design</string>
<key>CFBundleExecutable</key><string>Design</string>
<key>CFBundleName</key><string>MySpotify</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>0.1</string>
<key>CFBundleVersion</key><string>1</string>
<key>CFBundleDevelopmentRegion</key><string>zh_CN</string>
<key>MinimumOSVersion</key><string>16.0</string>
<key>UILaunchScreen</key><dict/>
<key>UIDeviceFamily</key><array><integer>1</integer><integer>2</integer></array>
<key>UISupportedInterfaceOrientations~ipad</key><array>
<string>UIInterfaceOrientationPortrait</string><string>UIInterfaceOrientationPortraitUpsideDown</string>
<string>UIInterfaceOrientationLandscapeLeft</string><string>UIInterfaceOrientationLandscapeRight</string>
</array>
</dict></plist>
EOF
codesign -s - -f "$APP"
xcrun simctl bootstatus "$DEV" -b >/dev/null
xcrun simctl status_bar "$DEV" override --time 9:41 --batteryState charged --batteryLevel 100
xcrun simctl install "$DEV" "$APP"
shoot() { # name screen dark [scrolled]
    xcrun simctl terminate "$DEV" dev.margbug.vinyl.design 2>/dev/null || true
    xcrun simctl launch "$DEV" dev.margbug.vinyl.design -screen "$2" -dark "$3" -scrolled "${4:-0}" -AppleLanguages '(zh-Hans)' >/dev/null
    sleep 3
    xcrun simctl io "$DEV" screenshot "$OUT/$1.png" >/dev/null 2>&1
}
# A pad has pages of its own: SCREENS="home daily charts browse recent search album playlist liked artist drawer"
for s in ${SCREENS:-home library search album playing lyrics queue menu}; do shoot "$s" "$s" 0; done
shoot home-dark home 1
shoot album-dark album 1
shoot home-scrolled home 0 1
shoot album-scrolled album 0 1
# The pre-26 mini player, forced on this system.
xcrun simctl terminate "$DEV" dev.margbug.vinyl.design 2>/dev/null || true
xcrun simctl launch "$DEV" dev.margbug.vinyl.design -screen library -legacy 1 -AppleLanguages '(zh-Hans)' >/dev/null
sleep 3
xcrun simctl io "$DEV" screenshot "$OUT/legacy-bar.png" >/dev/null 2>&1
