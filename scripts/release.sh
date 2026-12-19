#!/usr/bin/env bash
# Local release build for Vardiya (macOS host, Apple silicon).
#
# Why local: GitHub Actions is intentionally not used for releases right now,
# so every artifact is built on the maintainer's Mac and uploaded with gh.
#
# Usage:
#   scripts/release.sh 0.9.0            # build + zip + cask bump, no upload
#   scripts/release.sh 0.9.0 --publish  # also tag, push the tag and create the GitHub release
#
# Invariants:
# - The version must already be bumped in build/config.yml, the plists, the
#   Windows info/manifest/nsis files and internal/collect (see docs/RELEASING.md);
#   the script refuses to run if build/config.yml disagrees.
# - Artifacts land in dist/ (git-ignored): Vardiya-v<ver>-macos.zip,
#   Vardiya-v<ver>-windows-amd64.exe, Vardiya-v<ver>-windows-amd64-setup.exe.
# - Casks/vardiya.rb gets the new version and the zip's sha256; commit it after
#   the release is published, or `brew install` will fetch a 404.
set -euo pipefail

VER="${1:?usage: scripts/release.sh <version> [--publish]}"
PUBLISH="${2:-}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
WAILS="${WAILS:-$HOME/go/bin/wails3}"
OUT="$ROOT/dist"

cfg_ver="$(sed -n 's/^  version: "\(.*\)".*/\1/p' build/config.yml | head -1)"
if [[ "$cfg_ver" != "$VER" ]]; then
  echo "build/config.yml says $cfg_ver, not $VER: bump the version first (docs/RELEASING.md)" >&2
  exit 1
fi

mkdir -p "$OUT"
rm -f "$OUT"/Vardiya-v"$VER"-*

echo "==> tests"
go test ./...
(cd frontend && npm run build)

echo "==> macOS"
"$WAILS" package
# ditto keeps the bundle's symlinks and extended attributes intact.
(cd bin && ditto -c -k --keepParent vardiya.app "$OUT/Vardiya-v$VER-macos.zip")

echo "==> Windows (cross-build)"
"$WAILS" generate syso -arch amd64 -icon build/windows/icon.ico \
  -manifest build/windows/wails.exe.manifest -info build/windows/info.json \
  -out wails_windows_amd64.syso
trap 'rm -f "$ROOT"/*.syso' EXIT
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags production -trimpath -buildvcs=false \
  -ldflags="-w -s -H windowsgui" -o bin/vardiya.exe .
cp bin/vardiya.exe "$OUT/Vardiya-v$VER-windows-amd64.exe"

if command -v makensis >/dev/null; then
  (
    cd build/windows/nsis
    "$WAILS" generate webview2bootstrapper -dir .
    LC_ALL=en_US.UTF-8 LANG=en_US.UTF-8 makensis -DARG_WAILS_AMD64_BINARY="$ROOT/bin/vardiya.exe" project.nsi
    rm -f MicrosoftEdgeWebview2Setup.exe
  )
  mv bin/vardiya-amd64-installer.exe "$OUT/Vardiya-v$VER-windows-amd64-setup.exe"
else
  echo "makensis not found (brew install makensis): skipping the Windows installer" >&2
fi

echo "==> cask"
SHA="$(shasum -a 256 "$OUT/Vardiya-v$VER-macos.zip" | cut -d' ' -f1)"
sed -i '' -e "s/^  version \".*\"/  version \"$VER\"/" -e "s/^  sha256 \".*\"/  sha256 \"$SHA\"/" Casks/vardiya.rb
echo "Casks/vardiya.rb -> $VER ($SHA)"

if [[ "$PUBLISH" == "--publish" ]]; then
  echo "==> publish v$VER"
  git tag -a "v$VER" -m "v$VER"
  git push origin "v$VER"
  gh release create "v$VER" "$OUT"/Vardiya-v"$VER"-* --title "v$VER" --notes-file "${NOTES:-/dev/null}"
  echo "Now commit Casks/vardiya.rb and push main."
fi

ls -lh "$OUT"
