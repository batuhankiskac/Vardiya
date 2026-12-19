#!/usr/bin/env bash
# Bump the app version in every file that carries it (see docs/RELEASING.md).
# Usage: scripts/bump-version.sh 0.9.0
# It replaces the current version (read from build/config.yml) literally, so a
# file that drifted to another number is reported instead of silently skipped.
set -euo pipefail
NEW="${1:?usage: scripts/bump-version.sh <new-version>}"
cd "$(dirname "$0")/.."
OLD="$(sed -n 's/^  version: "\(.*\)".*/\1/p' build/config.yml | head -1)"
FILES=(build/config.yml build/darwin/Info.plist build/darwin/Info.dev.plist
  build/windows/info.json build/windows/wails.exe.manifest
  build/windows/nsis/wails_tools.nsh internal/collect/collect.go)
for f in "${FILES[@]}"; do
  if ! grep -qF "$OLD" "$f"; then echo "warning: $OLD not found in $f" >&2; continue; fi
  sed -i '' "s/${OLD//./\\.}/$NEW/g" "$f"
done
echo "$OLD -> $NEW"; git diff --stat
