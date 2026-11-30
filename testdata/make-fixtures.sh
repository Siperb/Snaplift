#!/usr/bin/env bash
# Regenerates the tiny fixture snaps used by snapmeta_test.go.
# Needs mksquashfs (macOS: brew install squashfs). Output is committed.
#
# The fixture's snap.yaml says arm64 although its filename says amd64, on
# purpose: the tests prove Snaplift trusts the snap's own metadata.
set -euo pipefail
cd "$(dirname "$0")"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT

mkdir -p "$work/full/meta/gui" "$work/nometa/bin"
cat > "$work/full/meta/snap.yaml" <<'YAML'
name: snaplift-fixture
title: Snaplift Fixture
version: 2.3.4
summary: Fixture snap for Snaplift's tests
description: Never uploaded anywhere.
base: core22
grade: devel
confinement: strict
license: MIT
architectures: [arm64]
apps:
  phone:
    command: bin/phone
  sync:
    command: bin/sync
YAML
# 1x1 transparent PNG
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' \
  | base64 --decode > "$work/full/meta/gui/icon.png"
echo "#!/bin/sh" > "$work/nometa/bin/hello"

mk() { mksquashfs "$1" "$2" -noappend -all-root -no-xattrs -quiet -comp "$3" >/dev/null; }
mk "$work/full"   "snaplift-fixture_2.3.4_amd64.snap" xz    # snapcraft's default
mk "$work/full"   "snaplift-fixture-lzo_2.3.4_amd64.snap" lzo  # snapcraft's other option
mk "$work/nometa" "no-metadata_1.0_amd64.snap" xz
ls -la *.snap
