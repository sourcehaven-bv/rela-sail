# rela-sail: notes for coding agents

rela-sail is the Halyard-based web UI for rela. See README.md for what it is
and how to build it.

## Boundaries

- Import rela only through its public `pkg/` packages
  (`github.com/Sourcehaven-BV/rela/pkg/...`). Never import
  `github.com/Sourcehaven-BV/rela/internal/...`. rela's DEC-QN21QLD defines
  the surface. If rela-sail needs something rela does not export, change
  rela's `pkg/` surface in a rela PR first.
- rela owns identity, access control, validation and storage. rela-sail only
  maps the project to Halyard pages and submits, and reads rela through
  `uihost.Host`.

## Documentation

- Halyard protocol: `spec/core.md` and `spec/manifest.md` in
  [halyard](https://github.com/vloothuis-lieuwes/halyard); the component
  vocabulary is in
  [halyard-components](https://github.com/vloothuis-lieuwes/halyard-components).
- rela: `AGENTS.md`, `docs/data-entry.md` and DEC-QN21QLD
  (`tickets/entities/decisions/DEC-QN21QLD.md`) in
  [rela](https://github.com/Sourcehaven-BV/rela).

## Working with a local rela

`go.mod` pins rela at a commit. To build against a rela checkout, copy
`go.work.example` to `go.work` and set the rela path. `go.work` is not
committed. Before you push, check that the module also builds without it:
`GOWORK=off go build ./... && GOWORK=off go test ./...`. When rela-sail needs
a new rela commit, push it to rela first and then bump the pin with
`go get github.com/Sourcehaven-BV/rela@<commit>`.

## Build and test

```bash
just test              # go vet and go test
just check-web         # web client: tsc and vitest
just build             # web client, then bin/rela-sail
go build -tags postgres ./...
```

Build with `-tags postgres` to check the PostgreSQL build, as CI does. The
`local_*_test.go` tests open a real rela project in a temporary directory
through `pkg/relaapp` and `pkg/localbackend`.

## Tickets

`tickets/` is a rela project with the same schema as rela's own. Use the
`rela` CLI: `rela --project=tickets list ticket`. Some relations point to
entities in rela's tickets project (components and features); they do not
resolve here.
