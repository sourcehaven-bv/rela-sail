#!/bin/bash
# Build the embedded runtime for a single Xcode destination.
set -euo pipefail
cd "$(dirname "$0")/.."
sdk=${1:-macosx}
case "$sdk" in
  macosx) os=darwin; target=arm64-apple-macos14.0 ;;
  iphoneos) os=ios; target=arm64-apple-ios17.0 ;;
  iphonesimulator) os=ios; target=arm64-apple-ios17.0-simulator ;;
  *) exit 2 ;;
esac
export GOOS="$os" GOARCH=arm64 CGO_ENABLED=1
export CC="$(xcrun --sdk "$sdk" --find clang)"
export CGO_CFLAGS="-target $target -isysroot $(xcrun --sdk "$sdk" --show-sdk-path)"
export CGO_LDFLAGS="$CGO_CFLAGS"
out="swift/.build/core/$sdk"
mkdir -p "$out"
go build -buildmode=c-archive -tags sailapple,sqlite -o "$out/libsail.a" ./cmd/sail-apple
