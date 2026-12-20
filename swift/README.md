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
advisory data. Review upstream releases manually when updating Sail since
this generated Xcode project has no root Package.swift for Dependabot.
