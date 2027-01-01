#!/bin/bash
# Keep the server-only project and the pinned SwiftPM checkouts unmodified.
# The pinned Halyard client creates its own ephemeral URLSession. Register
# Sail's in-process transport only for the private document origin.
set -euo pipefail
components=$1
rev=$(awk '/^    revision: / {print $2; exit}' project.yml)
source=.build/Xcode/SourcePackages/checkouts/halyard
dest=.build/embedded
mkdir -p "$dest"
if ! git -C "$source" cat-file -e "$rev^{commit}" 2>/dev/null; then
    source=.build/halyard-source
    git init -q "$source"
    git -C "$source" fetch --quiet --depth=1 https://github.com/vloothuis-lieuwes/halyard.git "$rev"
fi
tmp=$(mktemp -d .build/embedded.XXXXXXXX)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/halyard"
# bsdtar can stop at the end marker before git writes the final padding,
# causing SIGPIPE under pipefail. Keep both exit statuses meaningful.
git -C "$source" archive "$rev" Package.swift swift > "$tmp/halyard.tar"
tar -xf "$tmp/halyard.tar" -C "$tmp/halyard"
cp -R "$components/swift" "$tmp/components"
rm -rf "$tmp/components/.swiftpm"
# Review the complete adapter in Sail alongside our other local patches.
cp patches/PagePane.swift "$tmp/components/Sources/HalyardComponents/"
python3 - "$tmp" "$rev" <<'PY'
from pathlib import Path
import sys
root = Path(sys.argv[1])
def replace(path, before, after):
    text = path.read_text()
    if text.count(before) != 1:
        sys.exit(f"Review the embedded Halyard adapter for {path}")
    path.write_text(text.replace(before, after))

replace(root / 'components/Package.swift',
        f'.package(url: "https://github.com/vloothuis-lieuwes/halyard", revision: "{sys.argv[2]}")',
        '.package(path: "../halyard")')
replace(root / 'halyard/swift/Sources/Halyard/Client.swift',
        'config.urlCache = nil', '''config.urlCache = nil
        if origin.host.hasSuffix(".sail.invalid") {
            guard let local = NSClassFromString("SailDocumentProtocol") as? URLProtocol.Type else {
                throw URLError(.unsupportedURL)
            }
            config.protocolClasses = [local]
        }''')
PY
# Scope Apple presentation changes to the library builds. Fail on pin drift.
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/library.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/phone.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/mac.patch
# Bring in just the command API while the embedded renderer still uses
# the HalyardSettings-era package. Keep the server-only project unchanged.
commandRev=bd269ebd8840ec5bc8b9835f827afa8b47fe2ff5
commandSource=.build/command-source
git init -q "$commandSource"
if ! git -C "$commandSource" cat-file -e "$commandRev^{commit}" 2>/dev/null; then
    git -C "$commandSource" fetch --quiet --depth=1 https://github.com/sourcehaven-bv/halyard.git "$commandRev"
fi
for file in Halyard/Commands HalyardUI/ApplicationCommands; do
    git -C "$commandSource" show "$commandRev:swift/Sources/$file.swift" > "$tmp/halyard/swift/Sources/$file.swift"
done
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/commands.patch
# The legacy PagePane backport is specific to Sail's embedded designer.
cp patches/PaneLoading.swift "$tmp/halyard/swift/Sources/HalyardUI/"
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/navigation.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/editor.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/patterns.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/mac-review.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/form-controls.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/reader.patch
cp patches/CollectionStack.swift "$tmp/halyard/swift/Sources/HalyardUI/"
# Bring in the shared, standalone controls without changing the base
# renderer revision or applying the personal-app patches to server builds.
controlsRev=47b1e07063caf5aaaac8b87bc131d405e2f707a6
controlsSource=.build/control-source
git init -q "$controlsSource"
if ! git -C "$controlsSource" cat-file -e "$controlsRev^{commit}" 2>/dev/null; then
    git -C "$controlsSource" fetch --quiet --depth=1 https://github.com/sourcehaven-bv/halyard-components.git "$controlsRev"
fi
for name in RowControl RowSymbols; do
    git -C "$controlsSource" show "$controlsRev:swift/Sources/HalyardComponents/$name.swift" > "$tmp/components/Sources/HalyardComponents/$name.swift"
done
cp patches/ReadingList.swift "$tmp/components/Sources/HalyardComponents/"
cp patches/ReadingTitle.swift "$tmp/components/Sources/HalyardComponents/"
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/composer.patch
cp patches/Composer.swift "$tmp/halyard/swift/Sources/HalyardUI/"
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/relations.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/adaptive.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/details.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/entry.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/phone-save.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/collection-actions.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/record-controls.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/phone-week.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/reading-rhythm.patch
/usr/bin/patch -s -d "$tmp" -p1 -F0 < patches/scoped-filters.patch
cp patches/PlanningTimeline.swift "$tmp/components/Sources/HalyardComponents/"
cp patches/LinkedRows.swift "$tmp/components/Sources/HalyardComponents/"
for package in halyard components; do
    rm -rf "$dest/$package"
    mv "$tmp/$package" "$dest/"
done
