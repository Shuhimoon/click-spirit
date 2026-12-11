#!/usr/bin/env bash
# Copies the per-CPU APKs from `flutter build apk --split-per-abi` to
# click-spirit-<abi>.apk so each download only carries one CPU's code.
# Usage: collect-apks.sh <flutter-apk-dir> <out-dir>
set -euo pipefail
if [[ $# -ne 2 ]]; then
  echo "usage: collect-apks.sh <flutter-apk-dir> <out-dir>" >&2
  exit 2
fi
src="$1"
out="$2"
mkdir -p "$out"
count=0
shopt -s nullglob
for apk in "$src"/app-*-release.apk; do
  abi="$(basename "$apk")"
  abi="${abi#app-}"
  abi="${abi%-release.apk}"
  dest="$out/click-spirit-$abi.apk"
  cp "$apk" "$dest"
  size="$(du -h "$dest" | cut -f1)"
  echo "collected $dest ($size)"
  count=$((count + 1))
done
if ((count == 0)); then
  echo "error: no per-CPU APK (app-<abi>-release.apk) in $src; was --split-per-abi used?" >&2
  exit 1
fi
echo "collected $count APK(s)"
