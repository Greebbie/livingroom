#!/bin/bash
# Packs the residents of packs/ as the files somebody would send: Scout and
# Penny in English, 小研 and 小秘 in Chinese, into dist/. Needs Go.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export LIVINGROOM_HOME=$work/data # not the settings of whoever runs this
mkdir -p dist
go build -o "$work/livingroom" ./cmd/livingroom
while read -r from name; do
	rm -f "dist/$name.resident"
	"$work/livingroom" pack build "packs/$from" "dist/$name.resident" > /dev/null
done <<'EOF'
en/scout Scout
en/penny Penny
zh/scout 小研
zh/penny 小秘
EOF
ls -l dist/*.resident
