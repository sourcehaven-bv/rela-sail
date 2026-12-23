---
id: TKT-3UFO
type: ticket
title: Fix four Atlas demo failures found by Halyard exploration
kind: test
priority: high
status: review
---

## Description

A stale task edit silently removes another editor’s new relation. Fix that
first. The same investigation found a conversion page that returns HTTP 500, an
Undo action that cannot restore the current user’s person record, and a task
page that violates its advertised component manifest.

Seven seeded walks attempted 1,062 interactions on the converted Atlas demo. The
walks used disposable PostgreSQL copies, Sail’s Atlas configuration patch and
the demo principal. Focused replays and a two-actor property isolated the
failures below. The working tree included the inspector changes. Use [the demo
setup](../../../docs/atlas-inspector.md) and [Halyard PR
170](https://github.com/vloothuis-lieuwes/halyard/pull/170). Use a fresh
disposable copy for each destructive case. Keep external effects disabled. All
source paths below are relative to internal/halyardui/pages/.

## Run the checks from rela-sail

Use the Halyard checkout containing [PR
#170](https://github.com/vloothuis-lieuwes/halyard/pull/170). The test runner
builds the explorer from that checkout and talks to the Sail binary over HTTP.
Sail can keep its own dependency pins.

Use a trusted Atlas demo with external integrations disabled. Set `ATLAS_DEMO`
to the converted project with [the demo patch](../../../docs/atlas-demo.patch)
applied once. Set `DEMO_DB` to the matching PostgreSQL demo database name. The
runner expects the demo principal `usr_demo_nieuws` by default. Put PostgreSQL
tools compatible with the database version on PATH, including `initdb`,
`pg_ctl`, `createdb`, `pg_dump` and `pg_restore`. Run as a regular user.

From the Sail repository root with the web assets built (`just build-web` on a
fresh checkout), prepare the binary and snapshot once per revision.

```sh
HALYARD=$(cd ../../halyard && pwd)
RUN=$(mktemp -d)
go build -tags postgres -o "$RUN/rela-sail" ./cmd/rela-sail
pg_dump -Fc -f "$RUN/atlas.dump" "$DEMO_DB"

run_atlas_checks() {
  python3 "$HALYARD/tools/atlas_explore.py" \
    --sail "$RUN/rela-sail" --project "$ATLAS_DEMO" \
    --dump "$RUN/atlas.dump" "$@"
}
```

Run these independently. The first currently exits nonzero on the stale edit.
The second runs the standard task properties, a two-actor walk and a replay. A
passing walk alone does not establish that the relation bug is fixed.

```sh
run_atlas_checks --check-relations
run_atlas_checks --seed 42 --steps 150 --out "$RUN/walk"
```

Each invocation starts a private PostgreSQL cluster on a Unix socket. The runner
restores a separate database and project copy for each phase. It shuts down the
server and removes the cluster on exit. Use a new output directory for every
walk. Review `walk.json`, `coverage.json` and `replay.json` locally. Treat these
and the dump as sensitive. Keep them out of Git.

For a Halyard checkout with portable replay, save a full journey and run
the same responses through the TypeScript, Swift, terminal and Elixir checks.
Use the setup in `$HALYARD/spec/journeys.md` on macOS. This comparison
requires no running Sail process after the walk.

```sh
run_atlas_checks --journey --seed 42 --steps 150 --out "$RUN/portable"
python3 "$HALYARD/tools/portable.py" --journey "$RUN/portable/journey.json"
```

Keep `journey.json` private. It contains complete pages and submitted values.
For a divergence, record the client, seed and first differing step. Check
the corresponding action in `walk.json` on a fresh demo copy. The generic
comparison checks protocol behavior. The browser and hosted SwiftUI form
selectors in Halyard target its own demo.

The default walk skips confirmation prompts and uses the baseline vocabulary
with navigation, bulk and edit support. Check cases 2–4 separately. For case 4,
set `BASE` to an independently running disposable Sail instance's Halyard API
URL (including `/api/halyard`) and `TASK_PATH` to an ISMS task's detail path
copied from a demo action. These two read-only checks validate the initial page
without taking further steps.

```sh
(cd "$HALYARD/go" && go build -o "$RUN/halyard" ./cmd/halyard)
"$RUN/halyard" explore -path "$TASK_PATH" -steps 0 -caps '' "$BASE"
"$RUN/halyard" explore -path "$TASK_PATH" -steps 0 \
  -caps 'halyard-components.record@1,halyard-components.group@1' "$BASE"
```

Before closing, run `just test` and `just check-web`, repeat the affected cases
on clean copies and record the Sail revision, seed, capabilities and observed
outcomes. See the [Halyard
guide](https://github.com/vloothuis-lieuwes/halyard/blob/main/go/explore/README.md)
for replay and shrinking.

## 1. High — a stale title edit removes a new relation

1. Create a project task with one gaat_over link. Open its full edit form
in two sessions before either session saves.
2. In A, add a second link and save. Read the form again independently.
Both links are present.
3. In B, change only the title and save without refreshing. Read the form
again. Both saves returned stored, but only the original link remains.
4. Repeat on a new task, refreshing B before renaming. Both links survive.

The retained multichoice in B contains the original selection. In form.go around
lines 828–839, Sail compares it with the current targets and sends a removal for
each missing target. saveEdit builds property and content preconditions without
protecting that relation set. Check the version exposed by rela’s public API and
ensure the comparison and write are atomic.

The [regression
property](https://github.com/vloothuis-lieuwes/halyard/blob/main/go/explore/atlas_relations_test.go)
checks each save with an independent read. In the failing run the link count
falls from two to one after B saves. The refreshed control keeps both.

- [x] The refreshed and concurrent cases pass. A stale form may preserve
both links or refuse the write as stale. No stored title edit drops an unseen
link.
- [x] Explicitly removing a link that the editor saw still works.

## 2. High — initiative conversion cannot open

Open an eligible initiative in Projecten, switch to Details and choose the
offered initiative-to-project conversion. The conversion page returns HTTP 500
before the user can confirm anything. Seeds 17 and 20 reached this on newly
created and existing initiatives. One open action from Details reproduces it on
clean data.

In entity_pages.go, buildConvert posts to the conversion preflight endpoint
while building a page. The server log reports 405 api_edge_read_only. Keep
rela’s read-boundary protection intact. Use a public read-compatible preview
operation or initiate the preflight from a submit.

- [x] An authorized user can open the preview, inspect required fields
and links that would be dropped, and cancel without changing data.
- [x] A denied conversion remains inaccessible. Cover this through the
actual HTTP host so the test exercises the read boundary.

## 3. Medium — deleting the signed-in person breaks Undo and Meldingen

On a disposable copy, open the person linked to the demo principal. Confirm
Delete and immediately choose the offered Undo. Delete returns stored and Undo
returns refused/forbidden. On a fresh copy, repeat Delete, open the menu and
choose Meldingen. The listed destination returns 403. With another person as the
deletion target, Undo succeeds and Meldingen still opens. Meldingen also opens
before deletion.

Check buildDeleted in entity_pages.go and the named pile entries in nav_side.go.
Determine the intended self-deletion policy with rela, which owns authorization.
The denial itself may be correct.

- [x] Prevent accidental self-lockout or explain the consequence before
deletion. Do not promise Undo when the principal cannot restore.
- [x] Recompute available menu destinations after the identity change.
Verify the other-person control and preserve access restrictions.

## 4. Medium — task details send an undeclared group property

With halyard-components.record@1 and halyard-components.group@1 enabled, open an
ISMS task row from Mijn taken. The response includes relationList on group
markup such as tab:toegewezen-aan. The group manifest does not declare it. The
explorer rejects the page. Seeds 21–23 also reached the same violation through
other paths. This is a manifest mismatch even if a tolerant renderer displays
the page.

In entity.go around line 975, Sail appends relationList to the encoded group
props. Remove the extra prop or define the presentation hint in the component
vocabulary, then update the generated types and Sail pin.

- [x] Validate task and project details against the served manifests with
group support enabled and with baseline capabilities only.
- [x] Exercise the inline and list relation configurations. Both retain
the same relation data and available actions.

## Verification on 18 December 2026

Tested Sail 9c5797d with local changes, Halyard explorer 0254dc7 (PR 170) and
PostgreSQL 18. Each destructive phase used a fresh disposable copy.

- The refreshed edit stored both links. The stale edit returned
`refused/stale` and both links survived. The explicit removal test checks the
removal delta and the relation precondition sent to rela.
- The initiative preview opened. The HTTP host test checked required
inputs, dropped links, unchanged source data and access denial.
- The signed-in person's Delete action was absent and a direct submit was
refused. Deleting a different person and Undo both returned stored. Meldingen
opened before and after Undo.
- Task and project details passed zero-step exploration with empty caps
and with `halyard-components.record@1,halyard-components.group@1`. Both inline
and list groups were present. The baseline preserved the relation and its action
in the fallback test.
- Seed 42 with `nav@1,many@1,edit@1`, two actors and 150 steps passed
and replayed with matching results. Coverage reached 51 page shapes, 144 action
families and 147 transitions. Both runs recorded 121 navigations, 24 stored
submissions, three invalid refusals and two needs-input refusals.
- `just test`, `just check-web` and `go build -tags postgres ./...` passed.

Sail now pins the generated relation list vocabulary from
[halyard-components #142](https://github.com/vloothuis-lieuwes/halyard-components/pull/142)
and serves its catalog directly.
