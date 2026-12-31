# Sail app designer

Choose **Add app → Design an app** for a blank app or **My apps → … → Edit structure** on a closed local document. Edit a field label by tapping the field. Each new entity receives a title, Markdown body, list, form and navigation entry. Review the changes, undo unwanted steps and install a copy. The original stays in the library.

On Apple devices, choose **Start with an example** for Library, Trips or Garden. **Icon and color** changes the app’s appearance. The Mac inspector updates the form preview when you apply an edit. On smaller screens, open the preview from an entity. Uploads and record pickers are placeholders in the preview. Sample values never become records.

## Fields and rules

Choose an entity and add a field. Text, long text, Markdown, email, links, tags, whole numbers, decimals, currency, dates, date and time, recurrence, yes/no, single and multiple choices, images, files, rows and external references are available. An image is a file with image display enabled. Define row columns with pairs such as `item:string, quantity:integer`. Rows are edited after creation. External references identify records in another system.

Mark fields required, make supported scalar values unique, set whole-number bounds on numeric fields or specify decimal places. Rela checks the resulting configuration. Turn off the Markdown body to omit it from the form. Existing body text remains accessible. Undo and redo operate on the draft. Save a copy before closing to keep it.

## Configuration and views

Choose an entity and **Add a view**. Pick a list, Kanban board, calendar, Gantt timeline or dashboard. A board needs a choice field. Calendars need a date. Timelines need dates and a hierarchy relationship. The dashboard shortcut starts with a count card for an existing list. For a multi-space document choose the destination space. Turn off **Show in navigation** to keep a view out of the menu.

Use **Configuration** after creating the first entity. The following table maps the document features to editor sections.

| Section | What you can change |
|---|---|
| Model | Entity identity and inheritance, aliases, fields, defaults, display, computed values, rollups, sequences, rows, custom types, transitions, validations, relationships, inverses, cardinality, ownership, faces, worlds, query scopes, copies, conversions, records, piles, comments, attachments and proposal lifetimes |
| Views | Form layouts and conditional fields, lists and grouping, boards, calendars, Gantt, grids, Sankey diagrams, dashboards, queries, detail views, defaults, tabs and documents |
| Navigation | Spaces, home destinations, menus, built-ins, buttons, panels, next actions, bands and placement |
| Appearance | Language, time zone, palette, styles, channel presentation, account settings, pile behavior and relationship toggles |
| Sail | Required version, per-type icons, tones, relationship labels, facts, screens, layout groups, tabs, agendas and menu entries |
| Automation | Workflows, triggers, hooks, actions, commands, webhooks, transforms and checkers |
| Publishing | Feeds, CalDAV and Git settings |

Use **Edit settings** for common options. Open a nested setting to edit it individually or move an item in an ordered list. **Add custom value** and **Edit as YAML** handle options without dedicated controls, including structured values such as predicates or a complete layout. JSON values also work. **Advanced** exposes the document roots for schema, app, Sail and workflows. Sail settings live under `ui.sail` in the app configuration.

The editor changes the copy’s configuration. It does not migrate stored records, provision external services, edit the contents of included files or manage server permissions. A locally valid declaration may need a server or external service to run. Use trusted configuration only. Check dependencies before removing a field, view or entity. An edit that leaves a broken reference can be rejected. For related changes within one section, edit that section together.

## Review and revise

Choose **Review changes**. Changes are grouped by entity and configuration section. Open an item to see how the original compares with the current draft. Follow **Edit field**, **Edit entity**, **Edit settings** or **Browse configuration** to revise it. **Discard this change** rebuilds the remaining proposal. If that would leave invalid dependencies, revise or discard those first. Undo also covers discards. **Save copy** installs the reviewed version.

## Web and terminal

The browser can design a new app from scratch. Build the client, then choose an unused output path in a private folder.

```sh
just build-web
go run -tags sqlite ./cmd/sail-design -output "$HOME/LibraryDemo.rela"
```

Open the printed loopback URL. Use the printed username and random session password. Keep the terminal output private. Stop the command with Ctrl-C when finished and close the tab.

To design a copy of an existing document, close it first. Use the Apple app or run the terminal editor directly. Both keep the document in process without a listener.

```sh
go run -tags sqlite ./cmd/rela-sail-tui -project closed.rela -design-output copy.rela
```

Review changes before saving. Choose a new filename for the copy. The shared Sail server does not expose the designer. Apple Intelligence, starter examples and library appearance are available in the Apple apps.

## Relationships

Select the entity whose form should have the picker. Choose **Add relationship**, select a target, then turn on **Allow multiple records** if needed. For example, start on Book and choose Writer. Allow multiple writers for coauthors. Set the picker label to “Authors” and the reverse label to “Books”. The picker is optional. A writer can appear on any number of books. Save the copy, create a writer, then choose that writer on a book. Open the writer to see the book.

The designer shows both ends of a link. Use a unique key for a second role between the same entities, such as editor. You can also link an entity to itself. Undo a new relationship before installing if you change your mind. Open an existing relationship to edit its definition. A relationship protects its endpoints from deletion.

With Apple Intelligence, ask for one relationship at a time, for example “Link each book to many writers” or “Each task belongs to one project”. Name both entity types. In an existing app, add any missing entities first. On a blank draft you can ask for two new entities and their relationship together. Sail uses explicit quantities where possible and asks the model about ambiguous direction and quantity. Check both in the proposal. Use the manual editor for self-links, additional roles and custom labels.

## Design with Apple Intelligence

On a supported Mac or iPhone running version 26 or later with the on-device model available, choose **Apple Intelligence**. Try “Create a Book entity with author (text), published (date) and status (choice: unread, reading, read).” Give the app a name.

In an existing app, pick a configuration section in **Target** or use **Suggest changes** from a configuration page. Ask for one focused setting at a time. Try “Create a calendar called Schedule for task using deadline”, “Make a Kanban board called Workflow for task grouped by status”, “Make task.deadline required” or “Turn off the Markdown body on task”. For a new field, name it explicitly and specify its type, for example “Add a required file field called receipt to task”.

The assistant uses the current schema and configuration names. It can propose a setting, add a definition, append an item or remove a named item. Sail validates the draft before showing a proposal. Commands, credentials and executable settings require manual entry. A valid proposal can still misunderstand your request. Check names, relationship direction, options and navigation before accepting.

Choose **Suggest** and inspect the proposed additions, label changes and removals. **Stop** cancels generation. **Revise** returns to the request without changing the draft. **Add to draft** accepts the proposal as one undoable step. Edit any field manually or request another change. Review the complete list before creating the app or installing a copy.

- **Automatic** recognizes schema keys and singular and plural labels. For a request like “Add a boolean field signed to book and a date field born to writer”, Sail asks separate questions for each entity. With several possible targets it may suggest one and ask you to choose.
- **An entity target** limits the request to that entity's fields. Try “Add a date field called acquired”, then “Rename it to Purchase date”. The short rename refers to the last accepted single-field edit if it is still in the draft.
- **App structure** uses a structured batch for adding or removing entities. Matching declarations can be skipped. Conflicting definitions must pass rela validation. Removals are highlighted and must name the item.

The assistant uses the current draft and the new request. Its history stays in the editor and is not sent as a full transcript. It uses the on-device model, with the text you enter and schema metadata, never record contents. When a field type is unclear it can ask for more samples and use a majority. The field routing heuristics are English-specific and may miss indirect wording. Use explicit keys and verbs such as add, relabel or remove. Always check the preview for missing or extra changes. Manual editing remains available without the model.

## Evaluating Apple Intelligence

Run `scripts/check-design-assistant` on a Mac with Xcode 26 or newer and the on-device model available. The experiment uses disposable documents. The model sees the request, schema keys and types, and correction feedback. Sail keeps records out of the prompt. The model proposes structured operations, never raw config files. The same Go builder validates manual and generated changes through rela. A rejected proposal gets up to two corrections. A valid proposal still needs human review for intent.

The harness first exercises a scripted correction without model inference. It then asks the model to create a library, add effort to Tasks, and remove a field and entity from a sample library. Each successful trial reopens the document, checks selected properties against the request and prints the operations for review. These checks are a smoke test. Inspect the operations for omissions and unrelated edits.

The initial Mac run passed the scripted repair in two attempts. Foundation Models reported `modelNotReady` throughout the three live cases. This run gives no estimate of model quality.

On 29 December 2026 the Mac reported the on-device model available. In one live run, the library opened with the requested types and status choices but used `author_text` and `published_date` instead of `author` and `published`. Adding effort to Tasks still failed after the correction loop because the proposal tried to create the existing task entity. Removing genre and writer passed on the first attempt and the reopened document retained book. Only the removal case passed the exact checks. The scripted repair is a separate test.

See the [controlled comparison of four generation approaches](apple-designer-benchmark.md) for the repeated on-device benchmark.

The [wizard and voting follow-up](apple-designer-wizard.md) compares six approaches, including duplicate handling and staged generation.

The [focused prompt comparison](apple-designer-prompts.md) reruns the three wizard variants with examples and shorter excerpts.

The [mixed-edit experiment](apple-designer-mixed.md) compares relabeling and adding fields in one request.

See the [local fine-tuning pilot](apple-designer-tuning.md) for a comparison of direct schema edits in compact JSON and one operation per line, alongside the Apple assistant.

### Screens and navigation

Create a screen from a configured view or reusable group. Add areas and
choose their widths in a twelve-column row. Switch between Slim, Compact,
Medium, Expanded and Wide to inspect wrapping. Open an area to move it,
change its view or edit the width. The web layout control uses the same
geometry and source checks as Configure. The preview describes placement,
without reading records. Open All settings for selection links or tabs.

Choose New tabs or steps to combine a pair of views. For example, start
with form:entry and use list:tasks as the next step. Enable the handoff
to open that list on save. Add further tabs from the screen, add
instructions and change the order without breaking destination IDs.
The assistant also understands “Create a screen called Intake with steps
form:entry then list:tasks. Go to the next step after saving.”

Used by lists exact key matches in configuration mappings. A match can be
a literal and this list cannot discover references computed at runtime.
Keep record migrations in Configure, where Rela can authorize and retry
them. The document designer continues to save a separate copy.

### Automations

Choose a subject and enter the values of a text or choice field in order.
A new record matching the first value starts the workflow. Each subsequent
value advances on an edit. Open a transition to refine its condition,
roles, form or destination. Walk through follows the branch you select.
It displays conditions, timers and outputs without evaluating them or
starting a run. Configure more complex transitions through All settings.

A trigger watches a field for a specific value and sets another field.
Review its event and ordered outputs separately. Rela checks the app
configuration, roles and permissions. Test real side effects in a separate
project before deployment.

### Lua scripts

Open Lua scripts to add a file or start with an entity form. The editor
checks Lua syntax on save and shows both sources in review. Only ordinary
top-level scripts with simple names up to 32 KiB are editable. Saving a
script does not attach it to any event.

Run sample opens a fresh VM with no standard libraries and no project.
The runner accepts locals, conditions, literals, table construction,
field access, calls and returns. It excludes loops, functions, jumps,
concatenation and mutation. Use print, rela.get_entity("SAMPLE"),
rela.create_entity and rela.flow.emit. Each prompt replays earlier answers
in a new VM. Forms accept text, textarea and select with a submit action.
Cancel stops the sample. Simulated creates check entity and property names
and show the intended values. They cannot establish that a real write
would pass permissions or validation. Inspect scripts before installing
an app as Rela can run them through configured actions.

### On-device tool requests

Use “called” followed by a short title. For example, try “Create a screen
called Planning with list:tasks and list:projects in the menu” or “Create
a workflow called Progress for task using status values todo, in_progress,
done in that order”. A trigger can watch a single field and set another.
Select Reusable areas in the assistant to compose a group.

For “Create a Lua form called Capture for task”, the wizard chooses the
entity. Sail supplies the complete form template. Review the source before
adding it to the draft. The Go builder rejects suggested Lua that differs
from that template. Edit other source manually and use Run sample to try it.

Run experiments/designer/tool_trials.sh after building the macOS core.
The trial runs each of five fixed English requests three times on Tasks.
It checks paths and selected values, saves copies and reopens them. This
is a narrow smoke test of the production wizard. It does not evaluate
general language understanding or execution of proposed automations.
