#!/usr/bin/env bash
# Prepares release signing for the Android build in CI.
#
# When the repository secret CLICK_SPIRIT_KEYSTORE_BASE64 is set, its
# keystore is written to a private temp file and CLICK_SPIRIT_KEYSTORE_PATH
# is exported (to $GITHUB_ENV when present) for app/android/app/build.gradle.kts.
# Without it the APK is signed with the debug key and this says so.
#
# Usage: android-release-signing.sh [output-dir]
set -euo pipefail

log() { echo "[signing] $*"; }
debug() { if [[ "${CLICK_SPIRIT_SIGNING_DEBUG:-}" == "1" ]]; then echo "[signing:debug] $*"; fi; }

out_dir="${1:-${RUNNER_TEMP:-$(mktemp -d)}}"
debug "output dir: $out_dir"

if [[ -z "${CLICK_SPIRIT_KEYSTORE_BASE64:-}" ]]; then
  log "no release keystore secret; the APK will be signed with the debug key"
  if [[ -n "${GITHUB_ACTIONS:-}" ]]; then
    echo "::warning title=Debug-signed APK::Set the CLICK_SPIRIT_KEYSTORE_BASE64, CLICK_SPIRIT_KEYSTORE_PASSWORD, CLICK_SPIRIT_KEY_ALIAS and CLICK_SPIRIT_KEY_PASSWORD secrets to sign releases with your own key (see README)."
  fi
  exit 0
fi

missing=()
for name in CLICK_SPIRIT_KEYSTORE_PASSWORD CLICK_SPIRIT_KEY_ALIAS CLICK_SPIRIT_KEY_PASSWORD; do
  if [[ -z "${!name:-}" ]]; then
    missing+=("$name")
  fi
done
if (( ${#missing[@]} > 0 )); then
  log "error: CLICK_SPIRIT_KEYSTORE_BASE64 is set but these are missing: ${missing[*]}"
  exit 1
fi

mkdir -p "$out_dir"
keystore="$out_dir/click-spirit-release.jks"
umask 077
if ! printf '%s' "$CLICK_SPIRIT_KEYSTORE_BASE64" | base64 -d >"$keystore" 2>/dev/null; then
  rm -f "$keystore"
  log "error: CLICK_SPIRIT_KEYSTORE_BASE64 is not valid base64"
  exit 1
fi
if [[ ! -s "$keystore" ]]; then
  rm -f "$keystore"
  log "error: CLICK_SPIRIT_KEYSTORE_BASE64 decoded to an empty file"
  exit 1
fi
debug "keystore bytes: $(wc -c <"$keystore")"

if [[ -n "${GITHUB_ENV:-}" ]]; then
  echo "CLICK_SPIRIT_KEYSTORE_PATH=$keystore" >>"$GITHUB_ENV"
fi
log "release keystore ready; the APK will be signed with your key"
echo "$keystore"
