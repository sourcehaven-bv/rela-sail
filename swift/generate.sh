#!/bin/bash
# The components package lives in a subdirectory, so SwiftPM cannot
# resolve it by repository URL. Fetch only the pinned tree for XcodeGen.
set -euo pipefail
cd "$(dirname "$0")"
revision=e9cbd7c01a5ecb2febabd6b8c89d0024caaf5a46
dir=".build/$revision"
if [[ ! -d "$dir/swift" ]]; then
  mkdir -p .build
  tmp=$(mktemp -d .build/checkout.XXXXXXXX)
  trap 'rm -rf "$tmp"' EXIT
  git init -q "$tmp"
  git -C "$tmp" fetch --quiet --depth=1 https://github.com/vloothuis-lieuwes/halyard-components.git "$revision"
  git -C "$tmp" checkout --quiet "$revision" -- swift
  mv "$tmp" "$dir"
fi
components="$dir/swift"
if [[ "${1:-}" == personal.yml || "${1:-}" == cloud.yml ]]; then
  ./embedded-packages.sh "$dir"
  components=.build/embedded/components
fi
COMPONENTS_PATH="$components" xcodegen generate --spec "${1:-project.yml}"
pins=Sail.xcodeproj/project.xcworkspace/xcshareddata/swiftpm
mkdir -p "$pins"
cp Package.resolved "$pins/"
