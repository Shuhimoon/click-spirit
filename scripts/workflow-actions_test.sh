#!/usr/bin/env bash
# Fails when a workflow still uses an action version that GitHub has marked
# deprecated (Node 20 runtimes, setup-java v4). Pass workflow files to check
# others; with none it checks .github/workflows/*.yml.
set -euo pipefail
cd "$(dirname "$0")/.."
files=("$@")
if [ ${#files[@]} -eq 0 ]; then
  files=(.github/workflows/*.yml)
fi
old='actions/checkout@v[1-5]\b|actions/setup-go@v[1-5]\b|actions/setup-java@v[1-4]\b|actions/upload-artifact@v[1-5]\b|actions/download-artifact@v[1-5]\b'
echo "debug: checking ${files[*]}" >&2
if grep -nE "$old" "${files[@]}"; then
  echo "FAIL: deprecated action versions above; update them" >&2
  exit 1
fi
echo "ok: no deprecated action versions in ${#files[@]} workflow file(s)"
