#!/bin/bash
# The components package lives in a subdirectory, so SwiftPM cannot
# resolve it by repository URL. Fetch only the pinned tree for XcodeGen.
set -euo pipefail
cd "$(dirname "$0")"
revision=7d50b4d3d158e6d56003324ed603fbe2a72c54f3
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
COMPONENTS_PATH="$dir/swift" xcodegen generate
pins=Sail.xcodeproj/project.xcworkspace/xcshareddata/swiftpm
mkdir -p "$pins"
cp Package.resolved "$pins/"
