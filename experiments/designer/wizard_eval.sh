#!/bin/bash
# Score saved runs or exercise an existing checkout of the production wizard.
set -euo pipefail
out=${1:?pass an absolute scratch directory}
shift
[[ "$out" == /* ]] || exit 1
mkdir -p "$out"
src=experiments/designer
frameworks="$(xcode-select -p)/Platforms/MacOSX.platform/Developer/Library/Frameworks"
swiftc -parse-as-library -target arm64-apple-macos27.0 -F "$frameworks" \
    -Xlinker -rpath -Xlinker "$frameworks" "$src/WizardScores.swift" -o "$out/score"
if [[ $# == 0 ]]; then
    sail=${SAIL_ROOT:-$PWD}
    core="$sail/swift/.build/core/macosx"
    swiftc -swift-version 6 -D PERSONAL -import-objc-header "$core/libsail.h" \
        "$sail"/swift/Sources/{DesignPlan,Personal,DocumentTransport,FocusedPrompts,DesignGuide}.swift \
        "$src/guide.swift" "$core/libsail.a" -framework Security -framework CoreFoundation -lresolv -o "$out/guide"
fi
python3 "$src/wizard_eval.py" "$out" "$@"
