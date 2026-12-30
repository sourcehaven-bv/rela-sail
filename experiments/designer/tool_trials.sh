#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
core=swift/.build/core/macosx
swiftc -swift-version 6 -D PERSONAL -import-objc-header "$core/libsail.h" \
    swift/Sources/{DesignPlan,Personal,DocumentTransport,FocusedPrompts,DesignGuide}.swift \
    experiments/designer/ToolTrials.swift "$core/libsail.a" \
    -framework Security -framework CoreFoundation -lresolv -o "$out/trials"
"$out/trials"
