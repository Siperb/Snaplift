#!/usr/bin/env bash
# Build a portable, no-installer Snaplift on this machine.
#
#   macOS  -> build/bin/Snaplift.app   (universal: Intel + Apple Silicon)
#   Linux  -> build/bin/Snaplift       (single binary)
#
#   ./build.sh                    # default target for this OS
#   ./build.sh darwin/arm64       # or any Wails -platform value
#
# Version: read from ./VERSION (Siperb convention). The __VERSION__
# placeholders in wails.json and version.go are swapped in for the build and
# put back afterwards, so the committed files always keep the placeholder.
#
# Prerequisites on the BUILD machine only (end users need nothing):
#   * Go (version per go.mod)   https://go.dev/dl/
#   * Wails CLI                 go install github.com/wailsapp/wails/v2/cmd/wails@latest
set -euo pipefail
cd "$(dirname "$0")"

WAILS="$(command -v wails || echo "$(go env GOPATH)/bin/wails")"
if [ ! -x "$WAILS" ]; then
  echo "Wails CLI not found. Install it with:"
  echo "    go install github.com/wailsapp/wails/v2/cmd/wails@latest"
  exit 1
fi

VERSION="$(tr -d '[:space:]' < VERSION)"
if ! [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "VERSION must look like X.Y.Z (got: '$VERSION')"
  exit 1
fi

PLATFORM="${1:-}"
if [ -z "$PLATFORM" ] && [ "$(uname -s)" = "Darwin" ]; then
  PLATFORM="darwin/universal"
fi

# Swap the version placeholders in, and always restore them on exit.
FILES=(wails.json version.go)
restore() {
  for f in "${FILES[@]}"; do
    if [ -f "$f.versionbak" ]; then mv -f "$f.versionbak" "$f"; fi
  done
}
trap restore EXIT
for f in "${FILES[@]}"; do
  cp "$f" "$f.versionbak"
  sed "s/__VERSION__/$VERSION/g" "$f.versionbak" > "$f"
done

echo "==> Building Snaplift $VERSION ${PLATFORM:+($PLATFORM)}"
if [ -n "$PLATFORM" ]; then
  "$WAILS" build -clean -platform "$PLATFORM"
else
  "$WAILS" build -clean
fi

if [ -d "build/bin/Snaplift.app" ]; then
  echo
  echo "==> Done:  build/bin/Snaplift.app  (v$VERSION)"
  echo "    Drop your exported 'snapcraft-login' file next to the .app and run it."
  echo
  echo "    NOTE: this build is self-signed (ad-hoc). To ship it to resellers"
  echo "    without the Gatekeeper warning, sign + notarize with an Apple"
  echo "    Developer ID (see README, Signing)."
else
  echo
  echo "==> Done:  build/bin/  (v$VERSION)"
  ls -la build/bin/
fi
