#!/usr/bin/env bash
# Tests for android-release-signing.sh. Run: bash scripts/android-release-signing_test.sh
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$HERE/android-release-signing.sh"
fails=0
check() { # name, expected-exit, expected-substring, actual-exit, output
  if [[ "$4" != "$2" || "$5" != *"$3"* ]]; then
    echo "FAIL $1: exit $4 (want $2), output: $5"
    fails=$((fails + 1))
  else
    echo "ok   $1"
  fi
}
run() { env -i PATH="$PATH" "$@" bash "$SCRIPT" "$tmp/out" 2>&1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

out="$(run)"; check "no secret falls back to debug" 0 "debug key" $? "$out"
out="$(run GITHUB_ACTIONS=true)"; check "CI warns about debug key" 0 "::warning" $? "$out"
out="$(run CLICK_SPIRIT_KEYSTORE_BASE64=aGVsbG8=)"; check "missing passwords fail" 1 "CLICK_SPIRIT_KEY_ALIAS" $? "$out"
full=(CLICK_SPIRIT_KEYSTORE_PASSWORD=p CLICK_SPIRIT_KEY_ALIAS=a CLICK_SPIRIT_KEY_PASSWORD=k)
out="$(run CLICK_SPIRIT_KEYSTORE_BASE64='!!!' "${full[@]}")"; check "bad base64 fails" 1 "not valid base64" $? "$out"
out="$(run CLICK_SPIRIT_KEYSTORE_BASE64=aGVsbG8= GITHUB_ENV="$tmp/env" "${full[@]}")"
check "good secret writes keystore" 0 "ready" $? "$out"
if [[ "$(cat "$tmp/out/click-spirit-release.jks")" != "hello" ]]; then
  echo "FAIL keystore content"; fails=$((fails + 1))
fi
if ! grep -q "CLICK_SPIRIT_KEYSTORE_PATH=$tmp/out/click-spirit-release.jks" "$tmp/env"; then
  echo "FAIL GITHUB_ENV not written"; fails=$((fails + 1))
fi
perm="$(stat -c %a "$tmp/out/click-spirit-release.jks")"
if [[ "$perm" != "600" ]]; then echo "FAIL keystore mode $perm"; fails=$((fails + 1)); fi
out="$(run CLICK_SPIRIT_SIGNING_DEBUG=1)"; check "debug log" 0 "[signing:debug]" $? "$out"

if (( fails > 0 )); then echo "$fails failed"; exit 1; fi
echo "all signing script tests passed"
