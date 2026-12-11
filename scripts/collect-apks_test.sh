#!/usr/bin/env bash
# Tests for collect-apks.sh. Run: bash scripts/collect-apks_test.sh
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$HERE/collect-apks.sh"
fails=0
check() { # name, expected-exit, expected-substring, actual-exit, output
  if [[ "$4" != "$2" || "$5" != *"$3"* ]]; then
    echo "FAIL $1: exit $4 (want $2), output: $5"
    fails=$((fails + 1))
  else
    echo "ok   $1"
  fi
}
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/empty" "$tmp/apks" "$tmp/out"
out="$(bash "$SCRIPT" "$tmp/empty" "$tmp/out" 2>&1)"; check "no APKs fails" 1 "no per-CPU APK" $? "$out"
for abi in armeabi-v7a arm64-v8a x86_64; do echo "$abi" > "$tmp/apks/app-$abi-release.apk"; done
echo universal > "$tmp/apks/app-release.apk"
out="$(bash "$SCRIPT" "$tmp/apks" "$tmp/out" 2>&1)"; check "split APKs are renamed" 0 "click-spirit-arm64-v8a.apk" $? "$out"
for abi in armeabi-v7a arm64-v8a x86_64; do
  if [[ "$(cat "$tmp/out/click-spirit-$abi.apk" 2>/dev/null)" != "$abi" ]]; then
    echo "FAIL content of click-spirit-$abi.apk"; fails=$((fails + 1))
  fi
done
if [[ -e "$tmp/out/click-spirit-release.apk" || -e "$tmp/out/app-release.apk" ]]; then
  echo "FAIL universal APK copied"; fails=$((fails + 1))
fi
out="$(bash "$SCRIPT" 2>&1)"; check "usage" 2 "usage" $? "$out"

if ((fails)); then echo "$fails failed"; exit 1; fi
echo "all collect-apks tests passed"
