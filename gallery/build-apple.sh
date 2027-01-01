#!/bin/bash
set -euo pipefail
./swift/generate.sh personal.yml
for platform in "$@"; do
  case "$platform" in
    macos) sdk=macosx; scheme=Sail-macOS; dest='platform=macOS,arch=arm64' ;;
    ios) sdk=iphonesimulator; scheme=Sail-iOS; dest='generic/platform=iOS Simulator' ;;
    *) exit 2 ;;
  esac
  ./swift/build-core.sh "$sdk"
  xcodebuild -quiet -project swift/Sail.xcodeproj -scheme "$scheme" -configuration Debug \
    -destination "$dest" -derivedDataPath bin/gallery/Xcode CODE_SIGNING_ALLOWED=NO \
    OTHER_SWIFT_FLAGS='$(inherited) -D SAIL_GALLERY' PRODUCT_BUNDLE_IDENTIFIER=com.sourcehaven.sail.gallery build
done
