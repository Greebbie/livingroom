#!/bin/bash
# Builds dist/LivingRoom.app and dist/LivingRoom-<version>-macos.dmg for Apple
# silicon; `build-macos.sh intel` makes the -macos-intel.dmg instead. One file
# for both would be over the 25 MB of docs/DESIGN.md §8. The example residents
# are packed along with it. Needs macOS, the Xcode command line tools and Go.
# Signing comes from the environment only, see docs/RELEASE.md. Without it the
# app is signed ad hoc, which is enough for this Mac:
#   LIVINGROOM_SIGN_IDENTITY   a Developer ID Application identity, by name or SHA-1
#   LIVINGROOM_NOTARY_PROFILE  a notarytool keychain profile: notarize and staple too
#   LIVINGROOM_NOTARY_KEYCHAIN the keychain file with that profile, if not the usual one
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
version=$(sed -n 's/.*Version *= "\(.*\)"/\1/p' internal/host/host.go)
case ${1:-arm64} in
arm64) goarch=arm64 carch=arm64 suffix= ;;
intel) goarch=amd64 carch=x86_64 suffix=-intel ;;
*) echo "usage: $0 [arm64|intel]" >&2; exit 2 ;;
esac
identity=${LIVINGROOM_SIGN_IDENTITY:-}
profile=${LIVINGROOM_NOTARY_PROFILE:-}
if [ -n "$profile" ] && [ -z "$identity" ]; then
	echo "LIVINGROOM_NOTARY_PROFILE needs LIVINGROOM_SIGN_IDENTITY: Apple only notarizes signed apps" >&2
	exit 2
fi
minos=12.0 # what Go 1.26 itself supports
app=$root/dist/LivingRoom.app
dmg=$root/dist/LivingRoom-$version-macos$suffix.dmg
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# notarize sends one file to Apple and waits. notarytool can end with 0 for a
# file Apple turned down, so what counts is the status it prints.
notary() { xcrun notarytool "$@" --keychain-profile "$profile" ${LIVINGROOM_NOTARY_KEYCHAIN:+--keychain "$LIVINGROOM_NOTARY_KEYCHAIN"}; }
notarize() {
	local answer=$work/notary.json id status
	notary submit "$1" --wait --output-format json > "$answer" || true
	id=$(plutil -extract id raw "$answer" 2>/dev/null) || id=
	status=$(plutil -extract status raw "$answer" 2>/dev/null) || status=
	echo "notarization of $(basename "$1"): ${status:-no answer}, submission ${id:-none}"
	[ "$status" = Accepted ] && return
	cat "$answer" >&2
	[ -z "$id" ] || notary log "$id" >&2 || true
	return 1
}

rm -rf "$app" "$dmg"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cd desktop
CGO_ENABLED=1 GOOS=darwin GOARCH=$goarch CC="clang -arch $carch" \
	CGO_CFLAGS="-O2 -mmacosx-version-min=$minos" CGO_LDFLAGS="-mmacosx-version-min=$minos" \
	go build -trimpath -tags production -ldflags "-s -w" -o "$app/Contents/MacOS/LivingRoom" .
sed -e "s/@VERSION@/$version/g" -e "s/@MINOS@/$minos/g" macos/Info.plist > "$app/Contents/Info.plist"
plutil -lint -s "$app/Contents/Info.plist"
cp macos/app.icns macos/resident.icns "$app/Contents/Resources/"
cp -R macos/zh-Hans.lproj macos/en.lproj "$app/Contents/Resources/"
cp ../LICENSE "$app/Contents/Resources/"

if [ -n "$identity" ]; then
	# The bundle holds one executable and no frameworks or helpers, so there is
	# nothing inside to sign first. It needs no entitlements either: the hardened
	# runtime restricts neither loopback HTTP nor child processes, and WebKit
	# compiles JavaScript in a process of its own.
	codesign --force --options runtime --timestamp --sign "$identity" "$app"
else
	# Ad hoc: Apple silicon refuses to run code with no signature at all.
	codesign --force --sign - "$app"
fi
codesign --verify --strict "$app"
if [ -n "$profile" ]; then
	# The app before the image: the copy a user drags out then carries its own
	# ticket and opens without asking Apple, also offline.
	ditto -c -k --keepParent "$app" "$work/LivingRoom.zip"
	notarize "$work/LivingRoom.zip"
	xcrun stapler staple "$app"
fi

mkdir "$work/dmg"
cp -R "$app" "$work/dmg/"
ln -s /Applications "$work/dmg/Applications"
image() { hdiutil create -quiet -ov -volname LivingRoom -srcfolder "$work/dmg" -format UDZO -fs HFS+ "$dmg"; }
image || { sleep 10; image; } # "Resource busy" on a machine that is scanning the new files, as GitHub's do
if [ -n "$identity" ]; then
	codesign --timestamp --sign "$identity" "$dmg"
fi
if [ -n "$profile" ]; then
	notarize "$dmg"
	xcrun stapler staple "$dmg"
fi
"$root/scripts/build-examples.sh"
ls -l "$app/Contents/MacOS/LivingRoom" "$dmg"
