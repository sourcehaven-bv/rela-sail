# rela-sail

rela-sail is a web UI for [rela](https://github.com/Sourcehaven-BV/rela) built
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

## Screens

The `ui.sail:` block of a project's `app.yaml` defines screens over rela's named
queries. See [docs/ui-sail.md](docs/ui-sail.md), also for converting an existing
project with `sail-convert`.
See [Editing project configuration](docs/configure.md) for the Configure page.

The terminal client (`go/tuilens/cmd/rela-tui`) and SwiftUI app
(`swift/RelaApp`) in [halyard-components](https://github.com/vloothuis-lieuwes/halyard-components)
use the same screens. Sail sends the rules for conditional fields, recurrence
inputs and links from comments to highlighted passages. Clients choose the
controls. For example, Ctrl+R opens the recurrence editor in the terminal.
Unsupported recurrence rules remain editable as text. SwiftUI leaves fields
visible for complex regular expressions. Sail validates the submitted values.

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
