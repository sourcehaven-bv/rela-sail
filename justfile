# rela-sail justfile

build_dir := "bin"
web_dir := "internal/halyardui/web"

# Default recipe
default: test check-web build

# Build rela-sail with the web client embedded
build: build-web
    @mkdir -p {{build_dir}}
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o {{build_dir}}/rela-sail ./cmd/rela-sail

# Separate SQLite-enabled CLI for packaging documents.
build-preview:
    @mkdir -p {{build_dir}}/preview
    CGO_ENABLED=0 go build -tags sqlite -trimpath -o {{build_dir}}/preview/rela-sail ./cmd/rela-sail

# Build rela-sail for PostgreSQL-backed projects
build-postgres: build-web
    @mkdir -p {{build_dir}}
    CGO_ENABLED=0 go build -tags postgres -trimpath -ldflags "-s -w" -o {{build_dir}}/rela-sail ./cmd/rela-sail

# Install the web client's dependencies from its lockfile
install-web:
    cd {{web_dir}} && npm ci

# Build the web client into internal/halyardui/web/dist (embedded by rela-sail)
build-web: install-web
    cd {{web_dir}} && npm run build

# Type-check and unit-test the web client
check-web: install-web
    cd {{web_dir}} && npm run typecheck && npm run test:run

# Vet and test the Go code
test:
    go vet ./...
    go test ./...

# Run rela-sail on a project (default: the current directory)
run project=".": build
    {{build_dir}}/rela-sail -project {{project}}

# Build the standalone terminal client, including local project support.
build-tui:
    @mkdir -p {{build_dir}}
    CGO_ENABLED=0 go build -tags sqlite -trimpath -o {{build_dir}}/rela-sail-tui ./cmd/rela-sail-tui

# Generate the shared iPhone, iPad and Mac project with XcodeGen.
swift-project:
    ./swift/generate.sh

build-macos: swift-project
    cd swift && xcodebuild -quiet -project Sail.xcodeproj -scheme Sail-macOS -destination platform=macOS -derivedDataPath .build/Xcode build

build-ios: swift-project
    cd swift && xcodebuild -quiet -project Sail.xcodeproj -scheme Sail-iOS -destination 'generic/platform=iOS Simulator' -derivedDataPath .build/Xcode build

check-swift: swift-project
    cd swift && xcodebuild -quiet -project Sail.xcodeproj -scheme SailTests -destination platform=macOS -derivedDataPath .build/Xcode test

check-swift-fixture: swift-project
    ./scripts/check-swift-fixture

# Wails with the embedded web client and local SQLite document support.
build-desktop: build-web
    ./scripts/build-desktop

package-desktop: build-desktop
    ./scripts/package-desktop

test-desktop:
    {{if os() == "macos" { "CGO_LDFLAGS='-framework UniformTypeIdentifiers' MACOSX_DEPLOYMENT_TARGET=14.0" } else { "" }}} go test -tags desktop,sqlite ./cmd/rela-sail-desktop

# Embedded app library with optional CloudKit support on Apple silicon.
personal-project mode="personal":
    ./swift/build-core.sh macosx
    ./swift/build-core.sh iphonesimulator
    ./swift/build-core.sh iphoneos
    ./swift/generate.sh "{{mode}}.yml"

check-personal:
    go test -tags sailapple,sqlite ./cmd/sail-apple github.com/Sourcehaven-BV/rela/pkg/replica
    ./swift/build-core.sh macosx
    ./swift/generate.sh personal.yml
    cd swift && xcodebuild -quiet -project Sail.xcodeproj -scheme SailTests -destination 'platform=macOS,arch=arm64' -derivedDataPath .build/Xcode test

# Compare synthetic template scenarios in the real Sail clients.
[positional-arguments]
gallery *args:
    npm ci --prefix gallery --ignore-scripts --no-audit --no-fund
    node gallery/run.mjs "$@"
