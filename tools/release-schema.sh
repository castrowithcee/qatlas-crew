#!/bin/sh
# Adds the published schema to the release assets in the directory given as the only argument and lists it in
# their checksums.txt, so that the signature covers it.
set -eu
[ $# -eq 1 ] || { echo "usage: release-schema.sh <directory>" >&2; exit 2; }
name=qcrew-api.schema.json
[ -s "$1/checksums.txt" ] || { echo "$1 holds no checksums.txt" >&2; exit 1; }
cp "api/$name" "$1/$name"
cd "$1"
if command -v sha256sum >/dev/null 2>&1; then sum=$(sha256sum "$name"); else sum=$(shasum -a 256 "$name"); fi
{ grep -v "  $name\$" checksums.txt; printf '%s  %s\n' "${sum%% *}" "$name"; } | LC_ALL=C sort -k 2 > checksums.new
mv checksums.new checksums.txt
