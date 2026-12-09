# rela-sail justfile

build_dir := "bin"
web_dir := "internal/halyardui/web"

# Default recipe
default: test check-web build

# Build rela-sail with the web client embedded
build: build-web
    @mkdir -p {{build_dir}}
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o {{build_dir}}/rela-sail ./cmd/rela-sail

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
