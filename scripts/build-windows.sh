#!/bin/bash
# Builds dist/LivingRoom-<version>-windows-setup.exe. Runs on macOS, Linux and
# in Git Bash on Windows; needs Go, curl and NSIS 3 (`brew install makensis`,
# `apt install nsis`, `choco install nsis`). Signing is not done here, see
# docs/RELEASE.md.
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(sed -n 's/.*Version *= "\(.*\)"/\1/p' internal/host/host.go)
mkdir -p dist
dist=$PWD/dist
work=$(mktemp -d)
trap 'rm -rf "$work" "$dist/../desktop/rsrc_windows_amd64.syso"' EXIT

cd desktop
go run ./tools/winres -version "$version" -o rsrc_windows_amd64.syso
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags production \
	-ldflags "-s -w -H windowsgui" -o "$dist/LivingRoom.exe" .

# Microsoft's own small downloader for the WebView2 runtime. It only runs on
# machines without one; Windows 11 and most of Windows 10 have it already.
curl -fsSL --proto '=https' --proto-redir '=https' -o "$work/webview2.exe" "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
[ "$(head -c 2 "$work/webview2.exe")" = MZ ] || { echo "that is not a program" >&2; exit 1; }

native() { if command -v cygpath >/dev/null; then cygpath -w "$1"; else echo "$1"; fi; }
out=$dist/LivingRoom-$version-windows-setup.exe
cd windows
export MSYS2_ARG_CONV_EXCL='*' # Git Bash would turn -D values into paths
makensis -V2 -WX "-DVERSION=$version" "-DEXE=$(native "$dist/LivingRoom.exe")" \
	"-DWEBVIEW2=$(native "$work/webview2.exe")" "-DOUT=$(native "$out")" installer.nsi
ls -l "$dist/LivingRoom.exe" "$out"
