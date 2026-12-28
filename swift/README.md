# Updating Sail's Swift packages

The XcodeGen project uses a local package from the Halyard Components
repository's Swift subdirectory. Review its revision in `generate.sh`
alongside the Halyard revision in `project.yml`. SwiftPM records the remote
packages in `Package.resolved`. CI builds only the locked versions.

After changing a pin, run these commands from this directory on macOS.

```sh
./generate.sh
xcodebuild -resolvePackageDependencies -project Sail.xcodeproj -scheme Sail-macOS
cp Sail.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved .
python3 ../scripts/scan-swift.py
```

Review the lockfile diff and run both client builds before submitting the
update. The weekly security workflow checks OSV by commit for every pin,
including the local package, and by SwiftURL for versioned releases.
A match or incomplete scan fails the job. Commit coverage depends on the
advisory data. The weekly workflow also compares version pins to stable tags and Git
revisions to upstream HEAD. Open the run summary or run
`python3 ../scripts/scan-swift.py --updates` to see the comparisons.
A different HEAD may have diverged from the pinned revision. Review the
diff and update pins through a PR. This generated Xcode project has no
root Package.swift for Dependabot.

## Personal workspace preview

The optional **Personal** workspace is a native notes editor over a private
SQLite document. It works offline on arm64 Macs, iPhones and iPads. The
existing server workspace remains separate. Switching to Personal never
copies server data. This first version supports a fixed note schema with
title, plain text and archive status. It does not import projects, sync
attachments or relations, share notes, or replicate a Sail server.

### Build

From the repository root, use a sibling rela checkout containing
`pkg/replica` and the local version-tag API in `pkg/relaapp` and
`pkg/localbackend`. The current module pin predates these changes. If there is no
`go.work`, run `go work init . ../rela`. Use Go 1.27.5, Xcode and XcodeGen.

```sh
just check-personal          # Go and Swift tests, including the C bridge
just personal-project        # local only
# Or, for signed iCloud development
SAIL_DEVELOPMENT_TEAM=YOUR_TEAM_ID just personal-project cloud
open swift/Sail.xcodeproj
```

Select Sail-macOS or Sail-iOS. Rerun the project recipe after changing
Go code. It builds a separate static archive for each SDK. The normal
`just swift-project` and existing Swift recipes regenerate the server-only
project. Neither the archives nor the Xcode project are tracked.

For CloudKit, use a development team with both bundle IDs and the same
private container `iCloud.com.sourcehaven.sail` for both. Enable iCloud
(CloudKit) and Push Notifications on both app IDs. The iOS app also uses
the remote notification background mode. The supplied entitlements are
for development. Provision both targets before running. The development
schema needs record type `SailNote` with a Bytes field named `payload`.
No production schema deployment is part of this preview.

### Simulator accounts

For isolated sync tests, sign two fresh simulators into the same dedicated
Apple Account and enable iCloud Drive on both. The account used for iCloud
can differ from the developer account that signs Sail. App Store Connect
sandbox testers are for purchases. See
[Apple’s CloudKit setup](https://developer.apple.com/documentation/cloudkit/enabling-cloudkit-in-your-app).
Use synthetic notes. A simulator signed in with a personal account can
also access personal iCloud data. To test against a Mac, use the same
iCloud account in a separate macOS user session.

If a new Apple Account works on the web but Simulator rejects the same
password, finish any setup prompts on iCloud.com before retrying.
On two simulators on one Mac, CKSyncEngine missed an edit even after a
manual fetch. Simulator builds also read the private zone directly on
refresh and refresh every 20 seconds while Personal is active. The first
direct read per launch scans the zone, then uses an in-memory change token.
Keep both notes screens open when testing. This checks CloudKit data
transfer independently of push delivery. Physical devices and macOS use
CKSyncEngine without the simulator polling fallback.

### Try it

1. Choose **Open personal notes** at launch or **Personal notes** from
   server settings. Save a note and restart the app offline.
2. On signed builds, open the drive menu and choose **Connect iCloud** on
   each device. Confirm only if all local personal notes may be uploaded.
   Use the same iCloud account. The account binding survives restarts.
   Local copies stay on the device even if the user signs out.
3. Edit the title on one offline device and the text on the other. Reconnect.
   Both edits should appear. Use **Sync now** to request an immediate round.
4. Edit the same field on both offline devices. After reconnecting, open
   **Review**, choose one value per conflicting field and save. Check the
   result on the other device. Archive a note and check **Show archive**.

### Storage and failure handling

The app keeps `Sail/Personal/Personal.rela` in Application Support. Only
the embedded Go runtime opens the document. Requests run through the
existing in-process local project handler. No listening socket is opened.
Sail pins a local rela revision with the per-note tag `sync/cloudkit`.
The checkpoint stores a fingerprint of that revision's user fields and
the CloudKit system fields needed for conditional writes. Local edits leave
the tag in place. To reconstruct the last remote state, Sail reads the
tagged revision and applies any differing remote fields stored in the
checkpoint. These differences can occur during concurrent edits, partial
merges and conflicts. A fully synced note has no such differences.
Only the three user fields go to CloudKit, under a stable note ID in the
private PersonalV1 zone. Each device keeps its own history.

Opening an older workspace converts embedded base snapshots one note at a
time. Keep a backup before upgrading and use the new client for that local
document afterwards. Previous history entries are retained. The field and
checkpoint write precedes the tag move. If interrupted, Sail can finish
tagging on the next read when the current fields match the fingerprint.
If neither the tag nor the live note matches, Sail reports an error instead
of guessing a merge base. Normal history purges protect tagged revisions.

Swift persists the CKSyncEngine cursor separately in `engine.json` and
reconstructs pending uploads from the document on open. The provider
acknowledges the submitted snapshot so a later edit remains pending. rela
uses its three-way field merge on incoming records. A conflicting field
blocks uploads for its note until resolved. A failed local apply stops the
engine before saving a newer cursor. Archive is reversible. Unexpected
external deletions pause sync and keep the local copy. This preview keeps
all notes in memory and is intended for small personal collections.
