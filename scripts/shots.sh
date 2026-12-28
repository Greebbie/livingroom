#!/bin/bash
# Takes the pictures of the READMEs again, from the real page and the made-up
# residents in ui/fixtures, into docs/images. Needs Go, Chrome ($CHROME if it is
# not in the usual place) and ffmpeg. Text comes out in the system's own font;
# the committed ones were taken on macOS.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p docs/images
go build -o "$work/page" ./tools/page
"$work/page" shots docs/images
for lang in en zh; do
	mkdir "$work/$lang"
	"$work/page" clip $lang "$work/$lang"
	# Flat colours need no dithering, and only what changed is stored.
	ffmpeg -v error -y -framerate 25 -i "$work/$lang/%04d.png" -filter_complex \
		"split[a][b];[a]palettegen=stats_mode=full[p];[b][p]paletteuse=dither=none:diff_mode=rectangle" \
		-loop 0 "docs/images/handover$([ $lang = en ] || echo .$lang).gif"
done
ls -l docs/images
