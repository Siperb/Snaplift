#!/usr/bin/env bash
# Build a portable, no-installer Snap Uploader.app for macOS.
# Output: dist/Snap Uploader.app  (double-click to run; no installer).
set -euo pipefail
cd "$(dirname "$0")"

PY="${PYTHON:-python3}"

echo "==> Creating build virtualenv"
"$PY" -m venv .buildenv
# shellcheck disable=SC1091
source .buildenv/bin/activate
python -m pip install --quiet --upgrade pip
python -m pip install --quiet -r requirements.txt

echo "==> Building with PyInstaller"
pyinstaller --noconfirm --clean \
  --name "Snap Uploader" \
  --windowed \
  --add-data "ui:ui" \
  app.py

deactivate
echo
echo "==> Done."
echo "    App:  dist/Snap Uploader.app"
echo "    Place your exported 'snapcraft-login' file next to the .app"
echo "    (or inside it is fine too) and launch it."
