# rela-sail

rela-sail provides web, terminal, iPhone, iPad and Mac clients for [rela](https://github.com/Sourcehaven-BV/rela) built
on [Halyard](https://github.com/vloothuis-lieuwes/halyard). It runs rela's HTTP
server with the Halyard UI: the Halyard API at `/api/halyard/` next to rela's
own API, and the embedded web client at `/`.

## How it relates to rela and Halyard

- rela-sail is a separate Go module. It imports rela only through rela's
  public `pkg/` packages (`pkg/relaserver`, `pkg/uihost`, `pkg/uihost/uiconf`,
  `pkg/apiwire/v1` and others), as decided in rela's DEC-QN21QLD. It never
  imports `rela/internal/...`.
- rela owns identity, access control, validation and storage. rela-sail turns
  the project into Halyard pages and submits.
- Halyard supplies the page protocol (Go module `halyard/go`) and the web
  client runtime (npm package `@sourcehaven/halyard`). The components come from
  `halyard-components`.

## Build and run

Requirements: Go (see `go.mod`), Node.js 22 and
[just](https://github.com/casey/just).

```bash
just build             # web client, then bin/rela-sail
bin/rela-sail -project /path/to/project
```

For the Atlas theme, build with `VITE_SAIL_THEME=atlas just build` (or
`VITE_SAIL_THEME=atlas just build-postgres`). Light and dark mode still
follow the setting in the sidebar. For the inspector changes that still
depend on local Halyard checkouts, follow the [Atlas preview build](docs/atlas-inspector.md).

The flags and environment are those of `rela-server`, for example
`-project`, `-port`, `-bind` and `-allowed-origin`. Build with
`-tags postgres` for a PostgreSQL-backed project.

See [display settings](docs/ui-sail.md#board-list-form-and-item-layouts)
for board metadata, parent links, task sections and form options.

## Everyday navigation

In the browser and desktop client, press **Cmd+K** or **Ctrl+K** to find
pages, actions on the active page and items from server search. The palette
keeps up to eight recently opened items until you reload or close the app.
On lists, boards and dashboards where the Create menu offers the configured
quick-entry form, press **q** or choose **Quick entry** in the palette.
Review the prefilled form and save to capture the item.

Opening a view from the menu recalls its last filters and sort order.
Search terms and filters stay in memory until reload, unless you save
the view in the Cmd/Ctrl+K dialog. Explicit links and
Back keep their own query. The browser profile stores sorting and grouping
by view path, along with collapsed groups and column widths.
Drag a header edge or focus it and press Left or Right to resize. Double-click
the edge or press Home to reset. Sidebar width and visibility are also saved.

For a web link to the current detail, copy the address while the panel is open.
The fragment records the panel paths. Sail reopens them through available
navigation actions, so a recipient still needs access to the view and rows.
Wails uses the fragment for its own routing.

Use the inspector arrows to step through adjacent rows in the browser,
desktop or Swift app. In the terminal, press **J** for next or **K** for
previous while a row detail is open.

## Screens

The `ui.sail:` block of a project's `app.yaml` defines screens over rela's named
queries. See [docs/ui-sail.md](docs/ui-sail.md), also for converting an existing
project with `sail-convert`.
See [Editing project configuration](docs/configure.md) for the Configure page.

All clients use the same screens. Sail sends the rules for conditional fields, recurrence
inputs and links from comments to highlighted passages. Clients choose the
controls. For example, Ctrl+R opens the recurrence editor in the terminal.
Unsupported recurrence rules remain editable as text. SwiftUI leaves fields
visible for complex regular expressions. Sail validates the submitted values.

## Terminal

```bash
just build-tui
bin/rela-sail-tui --server https://sail.example.com
bin/rela-sail-tui --project ./tickets
```

Use at least **80 columns × 24 rows** for everyday work. At **120 × 36**,
boards, timelines and split views have more room. Smaller windows still
work, but some views switch to compact layouts. Press `?` for help,
`a` for the selected item's actions and `Ctrl+P` for commands.

Choose one connection per run. Both accept `--open /list/all_tickets`,
`--images=false` and `--palette safe`. The remote client accepts a server
root or the full Halyard endpoint and reads an optional bearer token from
`HALYARD_TOKEN`. Use HTTPS, except for loopback development servers.

Local mode opens a project folder or a single .rela document with rela's
desktop backend. It runs the project's background jobs and serves requests
in process without a listening socket. Only open trusted projects. It uses
desktop access to the files and ignores the remote token. To apply a
server's identity and ACL rules, use `--server`. Close other local writers
before opening the same project.

## Sail Desktop (Wails)

Sail Desktop bundles the web UI and opens one local project per launch.
Choose a project folder or a `.rela` document in the opening window, or
pass its path directly. Use trusted projects with an existing `app.yaml`.
Like the local terminal client, it runs project jobs with desktop access
to your files. It opens no HTTP port. On Windows the WebView2 adapter
buffers responses, so the app uses static pages. Reload to see changes
from other clients.

Build on the target OS with Go (see `go.mod`), Node 22, just and Bash.
On macOS install Xcode command line tools. On Ubuntu install
`build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libx11-dev`.
On Windows use Git Bash, PowerShell and the WebView2 runtime.

```sh
just build-desktop
bin/rela-sail-desktop --project /path/to/project
just test-desktop
just package-desktop
```

The macOS build also creates `bin/Sail Desktop.app`. Packages land in
`bin/release/`. Run **Sail Desktop** in GitHub Actions for preview artifacts.
Pushing a tag like `v1.2.3` on main drafts a GitHub release with macOS 14+
DMGs (Apple silicon and Intel), a Windows x64 ZIP, a Linux x64 tarball,
the PostgreSQL server for Linux x64 (`scripts/package-server`: `rela-sail-postgres`
and the matching `rela-postgres` CLI) and `SHA256SUMS`. The macOS app is ad hoc signed and unnotarized.
The Windows executable is unsigned. See the [Desktop threat model](docs/desktop-security.md)
for trust boundaries and release checks.

### Testing pull requests

Open **Checks → Sail Desktop** on a Sail PR. Download `demo.rela` and
the desktop artifact for your OS from the same run. Extract the desktop
package and open the document in Sail. Check the source before confirming
the native prompt, including when reopening a recent file. The file supplies the PR number and
testing instructions. **Reset preview** or close and reopen to discard
changes. A preview uses a temporary copy. Ordinary projects save in place.

On macOS open the app once to register it with Finder. On Linux run
`./install-linux.sh` from the extracted folder (requires shared-mime-info
and desktop-file-utils). On Windows run `register-windows.cmd`. These
add **Open With** choices. Choose Sail Desktop as your default to open by
double-clicking. Keep the extracted folder in place. The app remembers
the six most recent paths locally.

### Publishing app previews

For a project hosted on GitHub, add a workflow like this. Pin the action
to a reviewed Sail commit when testing a dependency change.

```yaml
name: App preview
on: pull_request
permissions:
  contents: read
jobs:
  preview:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          ref: ${{ github.event.pull_request.head.sha }}
          persist-credentials: false
      # Pin a reviewed commit on rela-sail main, not a branch.
      - uses: sourcehaven-bv/rela-sail/.github/actions/preview@<commit-sha>
        with:
          project: .
          data: preview
          instructions: "Open the project list and edit a task."
          # sail-pr: 123
          # sail-commit: full lowercase head SHA of that PR
```

For other CI systems or local use, build the SQLite CLI with
`just build-preview`. Run it against a project folder and an explicit
directory of synthetic Markdown fixtures.

```sh
bin/preview/rela-sail package --preview --project testdata/client \
  --data testdata/client --output demo.rela
```

Omit `--data` for an empty project. Use `--repo`, `--pr`, `--commit` and
`--instructions` for provenance. Use `--sail-pr` and optionally
`--sail-commit` for paired changes. Sail PR demos pin both automatically.
Manual workflow runs produce unpinned demos. Only publish the resulting
`.rela` file.

The packager keeps declarative schema and UI configuration, skips automation
and credential files and imports only the specified fixture data. It removes
known command configuration, and Desktop refuses previews whose configuration
is not already sanitised. Preview mode disables background jobs. Review fixtures,
instructions and configuration for sensitive values before sharing.
Only run trusted builds and documents. The preview restrictions do not
provide a sandbox for arbitrary PR code. Test server ACLs and integrations
separately.

### Runtime requirements

Set a minimum Sail release in the project's `app.yaml` independently
of the configuration format version.

```yaml
ui:
  sail:
    version: 1
    requires: ">=0.1.0"
```

Only `>=MAJOR.MINOR.PATCH` is supported. Omit it for no minimum.
Desktop, the local TUI and the server check it before opening the project.
The server also validates the UI block when loading configuration.
Remote clients use the server's runtime. Development builds currently
target 0.1.0. Release builds stamp the tag's numeric version.
Older builds predating this check cannot display the upgrade prompt.

## iPhone, iPad and Mac

The [app library preview](swift/README.md#sail-app-library-preview) adds
local `.rela` apps, multiple server connections and optional private
iCloud Notes. Run `just personal-project` for the embedded build.

Install Xcode and XcodeGen, then run `just swift-project` and open
`swift/Sail.xcodeproj`. Choose Sail-iOS or Sail-macOS. The command-line
builds are `just build-ios` (simulator) and `just build-macos`. Device and
distribution builds need an Apple development team and signing credentials.

Enter the server address in Settings. Sail appends `/api/halyard` if needed.
HalyardSettings keeps the address in user defaults and optional tokens in
the Keychain per origin. A link such as `rela-sail://open/list/all_tickets`
asks to open a page on the current server. It cannot change the server.
Debug builds accept `HALYARD_URL` and `HALYARD_PATH` for testing.

The [client threat model](docs/client-security.md) covers these apps and the
terminal client.

## Client development

Run `just gallery` to [compare template scenarios across clients](gallery/README.md) with synthetic data.

Sail owns the entry points, server defaults, app identity, page links and
local project lifecycle. Halyard supplies the client runtimes, protocol
and Swift settings. The renderers and generic reference clients live in
[halyard-components](https://github.com/vloothuis-lieuwes/halyard-components).
Keep project-specific behaviour in the project configuration.
The Swift components package lives in a repository subdirectory.
`swift/generate.sh` fetches its pinned revision into an ignored directory.
Keep its Halyard dependency aligned with `swift/project.yml`.

`go test ./cmd/rela-sail-tui` opens a temporary copy of `testdata/client`.
`just check-swift` runs the Swift unit tests. `just check-swift-fixture`
also starts a disposable Sail server and checks its ticket with the Swift
client. To compare the web and terminal clients with the same project,
run the following after building both binaries.

```bash
project=$(mktemp -d)
cp -R testdata/client/. "$project/"
bin/rela-sail -project "$project" -port 8080
```

Open [the fixture ticket](http://127.0.0.1:8080/entity/ticket/TKT-001) in a browser.
In another terminal run `bin/rela-sail-tui --server http://127.0.0.1:8080 --open /entity/ticket/TKT-001`.
Both should show “Check the compass”.

## Working across repositories

`go.mod` pins rela at a specific commit as a pseudo-version, so a plain
`go build` fetches that commit from GitHub. For work that changes rela and
rela-sail together, use a Go workspace:

```bash
cp go.work.example go.work   # edit the rela path if your checkout differs
```

`go.work` is not committed. A rela commit that is not pushed yet only
builds through `go.work`; the pin in `go.mod` resolves once that commit is
on GitHub.
