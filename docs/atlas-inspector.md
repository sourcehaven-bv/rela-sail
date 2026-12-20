# Atlas task panel and forms

Compare [My tasks – ticket](https://www.figma.com/design/L765ALGhcoNYSpsV8ji01Q/Atlas?node-id=57-5109)
and the [task form](https://www.figma.com/design/L765ALGhcoNYSpsV8ji01Q/Atlas?node-id=191-4764).
Keep responsive sizing, Markdown editing and the full project data.

- [x] Halyard — navigate adjacent rows through offered actions, respect unsaved edits and include region saves in progress.
- [x] Components — keep the inspector toolbar and form actions accessible while scrolling.
- [x] Components — align property controls and retain explicit error messages.
- [x] Sail and components — combine retained relations and search in one visual field without changing the write contract.
- [x] Atlas — bring task properties, owner and description forward, simplify related records and keep history accessible.
- [x] Sail — simplify form introductions, files and comment actions.
- [x] Check the live demo, narrow layouts, keyboard navigation and tests.

## Atlas preview build

Run `VITE_SAIL_THEME=atlas just build` to build with the pinned packages.
To test local changes to Halyard and halyard-components, use the script below.
It builds the web client in a temporary directory, then replaces Sail’s
embedded web assets. A normal `just build` rebuilds from the pins.

From the Sail repository root with both worktree paths set, run

```sh
npm --prefix "$HALYARD" run prepare
npm --prefix "$COMPONENTS/web" ci
npm --prefix internal/halyardui/web ci
VITE_SAIL_THEME=atlas scripts/build-local-web "$HALYARD" "$COMPONENTS"
go build -tags postgres -o bin/rela-sail ./cmd/rela-sail
```

[The configuration patch](atlas-demo.patch) targets the converted Atlas
demo. Apply it once to a fresh copy with
`patch -d "$ATLAS_DEMO" -p1 < docs/atlas-demo.patch`. It changes task views
and forms for all five task types. It also exposes the existing
Verantwoordelijke filter on the project board through the named query.
The Mijn taken sidebar entry uses `open: flyout` in each space. The Projects
home still opens the full dashboard. The demo schema declares Meldingen as
a read-state pile and the two assignment triggers use Rela's notify action.
Existing personal piles are left intact.

On an item screen, `page_tab: initiatief/tabel` embeds the visible list tab
from the configured Rela page. The board uses `page_tab: initiatief/bord`.
Rela applies the relation scope, including the walk through projects and
subtasks. The list tab uses `relation_tags: {bestaat_uit: project}` to show
only project names in that column.

## Attachment scans on macOS

Atlas uses `clamdscan --fdpass`. Start ClamAV with current signatures before
Sail. Check that the daemon answers and allow the scan process to reach its
socket. For Homebrew's default Apple Silicon paths, run the following in
the shell that starts Sail.

```sh
clamdscan --ping=1
export RELA_SANDBOX_SCAN_READ_PATHS=/opt/homebrew/var/run/clamav/clamd.sock:/opt/homebrew/etc/clamav/clamd.conf
```

Expect `PONG`. A stale socket can exist even when the daemon has stopped.
Restart Sail after changing the environment. On a disposable demo, add a
small text attachment from the task panel and reopen it to check persistence.

## Browser checks

- Open a task from Mijn taken. Check the divider, inset, current task title,
  status and date alignment. Reveal optional fields and hide them again.
- Scroll to the bottom, use the toolbar to step forward and back, and open
  the comment action. Check history in the menu and expand export options.
- Open edit and create. Check paired fields, Markdown, file selection and
  the save action while scrolling. Toggle a retained relation twice with
  Space. Check the stacked layout on a phone.
- In an isolated demo, delay one status save, restore the original value,
  then simulate a rejected request. Check that success preserves field
  positions and rejection identifies the affected input.

## Mijn taken

The demo combines the visible table cards of the named dashboard into
one agenda. The date comes from a card column. For optional context, use
a relation column on its backing list. The tag setting names the related
entity type to highlight.

```yaml
spaces:
  - id: iso
    label: ISMS
    primary_for: [isms.taak]
  - id: projecten
    label: Atlas Projects
    short_label: Projecten
    primary_for: [projecten.taak]
ui:
  sail:
    version: 1
    agendas:
      mijn_taken:
        date: vervaldatum
        context: bestaat_uit
        tag: project
```

Rela validates each primary type assignment. Sail uses only the spaces in
the reader's switcher. Rows in mixed agendas use the short label, the
space label or the ordinary type label, in that order. A dashboard whose
sources all belong to one space omits the repeated label. Opening a task
prefers its primary space, while the dashboard keeps its own Create menu.
