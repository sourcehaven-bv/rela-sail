# Commands in Sail

In the Mac library builds, the menu bar follows the foreground window.
Switching from Tasks to Notes changes ⌘N from New task to New note.
Opening a sheet suspends the underlying commands.

| Menu | What to look for |
| --- | --- |
| File | New record (⌘N), other creation forms, New App (⇧⌘N), templates, install (⌘O) and remote connections |
| View | Jump to a page or record (⌘K) and Show Commands (⇧⌘P) |
| Go | My Apps (⇧⌘L), Home and the current space's destinations |
| Record | Actions for the current screen or selected record, including Edit (⌥⌘E) when available |
| App | App Settings (⌥⌘,), Edit App Structure (⇧⌘E), Add View, Configure App, Apple Intelligence, duplicate, export and open in a new window |

Structure changes use the existing designer's Save Copy flow. Editing,
duplicating and exporting a document release this window's handle first.
If another window has that same document open, close it before copying.
Remote connections have their own settings and use server-provided actions.
The server-only Xcode target retains its existing menu and Swift packages.

On the web use Ctrl/⌘K for search or Ctrl/⌘Shift-P for commands.
On Mac and web a leading `>` narrows a mixed search to commands.
Dedicated command searches stay local even if the whole input is replaced.
In the terminal use Ctrl-P, type part of a name and press Enter.

## Configuring commands

Use the existing Rela space configuration. A fragment of the Tasks example
in `app.yaml` reads as follows.

```yaml
spaces:
  - id: main
    label: Tasks
    create: [task, project]
    home: {list: tasks}
    navigation:
      - {label: Tasks, list: tasks}
      - {label: Board, kanban: board}
      - {label: Projects, list: projects}
```

A navigation entry such as `{label: "Publish report", action: publish}`
also offers the configured Rela action as an app command. Use an action
already defined for that project. Entity-specific commands, including
workflow actions, remain scoped to the record. The existing Rela handlers
check each submission. Sail never accepts executable code from a command hint.

Sail points the Halyard shell and each screen's `commands` at its space's
live menu page. The client can reuse that subscription. A focused record
takes precedence over the page, then the app, for matching
`props.command.id` values. Creation forms use the form identifier so a
local New button and its application command share a single palette entry.
The host owns keyboard shortcuts and window management.
