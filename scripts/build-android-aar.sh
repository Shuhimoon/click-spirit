#!/usr/bin/env bash
# Bind the mobile package to an Android AAR. Requires gomobile on PATH
# (`go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init`).
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p app/android/app/libs
# Only the CPU types Flutter ships (no 32-bit x86) to keep the APK small.
gomobile bind -target=android/arm,android/arm64,android/amd64 -androidapi 24 -javapkg com.clickspirit -o app/android/app/libs/clickspirit.aar ./mobile
