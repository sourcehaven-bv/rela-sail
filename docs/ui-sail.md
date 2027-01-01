# Screens in `app.yaml`

rela's named queries (`queries:` in `app.yaml`) decide which rows a view shows.
The `ui.sail:` block decides how rela-sail shows them. The block grants no
access: rela checks every read and write for the signed-in user. Without the
block, rela-sail shows the configured lists, boards and pages.

For the queries, see "Queries" in rela's `docs/data-entry.md`.

## Example

```yaml
queries:
  open_tasks:
    entity_type: task
    where: "entity.status ~= 'done'"
    params: {status: {property: status}}
    facets: [status]
    anchors: [{relation: part_of}]

ui:
  sail:
    version: 1
    types:
      task:
        tones: {status: {blocked: danger}}
        facts: [status, due]
    screens:
      task_board:
        title: Task board
        show: {query: open_tasks, as: board, group: status, fields: [due]}
      project:
        for: project
        badge: status
        open: tasks
        tabs:
          - id: tasks
            label: Tasks
            show: {query: open_tasks, via: part_of, as: table, fields: [status, due]}
      all_tasks:
        replaces: list:tasks
        show: {query: open_tasks}
    menu:
      - {label: Board, screen: task_board, weight: main}
```

## `types`

Settings per entity type:

- `tones` gives a value of a property a tone: `neutral`, `info`, `active`,
  `waiting`, `success`, `warning` or `danger`.
- `facts` lists up to four properties to show with an item's title.

A property without a value, or one the reader may not read, gives no fact.

### Record detail layout

In App Designer, choose an entity and open **Detail layout**. Start with
two or three values that help identify the record. Group less frequent
details by purpose. For example, a task can show its status near the title
and keep both dates together below the description.

```yaml
ui:
  sail:
    types:
      task:
        detail:
          - {property: status, place: summary, edit: true}
          - {property: owner, place: quick, edit: true}
          - {property: start, place: section, section: Schedule, hide_empty: true}
          - {property: deadline, place: section, section: Schedule, edit: true}
          - {property: reference, place: edit}
```

- **Summary** puts short values near the title. **Quick edit area** puts
  them below the body. Enable **Allow quick changes** (`edit: true`) for
  each value you want to make editable there, subject to permissions.
- **Named section** groups fields with the same section name. To start
  a group closed, set `collapsed: true` on all of its fields.
- **Edit only** omits the field from the detail page. The full edit form
  stays as configured. Include the field there if people need to change it.
- **Hide when empty** removes the empty value and its inline control.
  An empty group disappears too.

The same summary works across platforms. On iOS, adjacent short values
share a row when both labels and values fit. Longer values use the full
width. Accessibility text sizes put each field on its own row. Status
pills keep their natural width. To keep dates below the note on every
platform, put them in a named section.

The first occurrence of each group sets its position among groups. The
order of fields within each area follows the list. Only short properties
already present in the record view can move. Unlisted fields, the title,
body, files and linked records keep their usual presentation. Resetting
the layout removes these placement rules and preserves the record data.

## `agendas`

An agenda shows the table cards of a named rela dashboard as one list,
grouped by date: Overdue, Today, Upcoming, Later and No date. The key is the
dashboard name.

```yaml
agendas:
  my_tasks:
    date: due
    context: part_of
    tag: project
```

- `date` names the card column with the date. It is required.
- `context` names a relation column of each card's list. The titles of the
  related items show in a Context column. It is optional.
- `tag` names an entity type. Related items of that type show as a tag. It
  requires `context`.

Every card must be a `display: table` card with a `list`, without a `scope`.
Set `validation: false` on the dashboard. Otherwise the dashboard keeps its
usual layout. The Context column reads each list once, up to the card's
limit. A card row outside that first page has no context. A related item the
reader may not read does not show.

## `screens`

There are four kinds of screen.

**A view** has `title`, `show` and an optional Markdown `header`. Its address is `/screen/<id>`.

**A tabbed screen** combines views without requiring an item. For example,
use the same query for a table and a board. Add this entry under
`ui.sail.screens` in the example above.

```yaml
work:
  title: Work
  open: board
  tabs:
    - id: rows
      label: Table
      show: {query: open_tasks, as: table, fields: [status, due]}
    - id: board
      label: Board
      show: {query: open_tasks, as: board, group: status, fields: [due]}
```

Link to `/screen/work` from the menu with `{screen: work}`. It opens the
board. Without `open`, the first tab opens. Link directly to the table at
`/screen/work/rows`. Only the active view loads. When switching between two
`show` lenses on the same query, the search and editable property filters
follow you. Fixed parameters stay with their own tab. Each tab can use a
different query, use a configured list or kanban for its presentation,
or name a dashboard or gantt. Omit `via` because there is no item to
scope the query to. A tabbed screen has no top-level `show`.

Standalone tabs can also embed a configured list or board directly. Omit
`show` to keep that view's own data selection. This lets a team reuse
existing views alongside query tabs without declaring another query.

Reuse the same calendar, weekly grid or Sankey diagram in several
standalone screens. For example, put the calendar alongside the board
that schedules the work.

```yaml
planning:
  title: Planning
  tabs:
    - {id: dates, label: Calendar, calendar: shipped}
    - {id: work, label: Board, kanban: idea_board}
    - {id: time, label: Hours, grid: hours}
    - {id: flow, label: Flow, sankey: stages}
```

These three views use their own sources. Omit `show`. Their identifiers
are checked when the tab opens. Changing weeks or months stays on the
same screen.

A team can put a standalone document next to search and the current
reader's inbox. Each tool retains its own controls and permissions.

```yaml
desk:
  title: Team desk
  tabs:
    - {id: report, label: Report, document: team_report}
    - {id: find, label: Find, tool: search}
    - {id: mail, label: Inbox, tool: inbox}
```

A standalone tab can also open a create form. For example, put
`- {id: capture, label: Capture, form: create_idea, after_save: triage}` before the review
tabs below. Use the name of a create form in `forms`. The form keeps
its field layout and validation. “Create and add another” stays on the tab.
Set `after_save` to a tab ID on this screen to take the user there after
a successful save. By default a create reopens the capture tab and an edit
returns to `details`. Each tab loads separately, so save your changes before switching tabs.

Use `mode: steps` to add Back and Next navigation to a tabbed or item
screen. Readers can still select any tab directly. The optional Markdown
`header` stays visible across tabs. Each tab can add its own `prompt`,
including in the default `mode: tabs`.

```yaml
review:
  title: Idea review
  mode: steps
  header: "Plan the next cycle."
  tabs:
    - id: collect
      label: Collect
      prompt: "Check new ideas."
      list: all_ideas
    - id: triage
      label: Triage
      prompt: "Move each idea to its stage."
      kanban: idea_board
```

**An item screen** has `for: <entity type>`. Items of that type open there. The
built-in `details` tab opens by default. Change its label, prompt or
position with `details`. The following screen opens on the task table,
then takes the reader to the project details when they choose Next.

```yaml
project:
  for: project
  mode: steps
  open: tasks
  details:
    after: tasks
    label: Review
    prompt: "Check the project owner and dates."
  tabs:
    - id: tasks
      label: Tasks
      show: {query: open_tasks, via: part_of, as: table}
```

Omit `after` to put Details first. Its URL still ends in `/details`.
Each entry of `tabs` has an `id`, an optional
`label` and one of:

- `show` with `via`: the rows of a query that hang on the item over that anchor
  of the query. Add `list: <id>` or `kanban: <id>` to show them as that
  configured view does; `show` then has no `as`, `group` or `fields`.
- `item: comments` gives the conversation its own tab. For example, add
  `- {id: talk, label: Discuss, item: comments}`. Enable comments on the
  entity type in rela and grant readers the relevant comment permissions.
  Text anchors stay on Details. A reader without comment access can still
  switch tabs.
- `item: channels` opens the item's channels. Inbox links and the channel
  list keep the reader on the item screen.
- `document: <id>` renders a document whose `entity_type` matches `for`.
  Document IDs are checked when the tab opens. If the document has an
  `edit` form, readers who can update the item can open that form and
  return to the refreshed document after saving.
- `item: history` opens version history for the current item. The storage
  backend must support history to compare versions.
- `form: <id>` edits the current item using a configured form for its type.
  For example, add `- {id: revise, label: Revise, form: edit_project}` to
  the project screen. The user needs update access to save changes.
- `dashboard: <id>` or `gantt: <id>`: that configured view, with the item as its
  root.
- `page_tab: <page>/<tab>` shows a tab of a rela page. The page's
  `entity_type` must match `for`. The tab must be a `list` or `kanban` tab
  with a relation or `along` scope. Otherwise the tab answers "not found".
  For example, `- {id: work, label: Work, page_tab: project/table}`.

A tab can also take `relation_tags`. It maps a relation column of the list to
an entity type. The cell then shows only the related items of that type, as
tags. For example, `relation_tags: {part_of: project}`. A related item the
reader may not read does not show.

`open` names the tab that opens first. `facts` replaces the facts of the type.
`badge` names a property whose value follows the title.

**A replacement** has `replaces: list:<id>` or `replaces: kanban:<id>`. The
configured view keeps its address, columns, forms and filter controls, and reads
its rows through the query.

`show` takes:

| Key | Meaning |
| --- | --- |
| `query` | the named query |
| `as` | `table` or `board` |
| `group` | a facet of the query; required for a board |
| `fields` | the columns or card fields |
| `params` | fixed values for params of the query; each needs a value, or `true` or `false` for a mark or query scope |
| `via` | the anchor relation; only on a tab |

## `menu`

Each entry has `screen`, and optionally `label`, `icon` (a rela icon name) and
`weight: main`. The entries form the first section of the menu. An item screen
cannot be in the menu, because it needs an item.

## Limits

- Query lists keep computed groups and personal manual order. An ordered relation takes precedence in an anchored view.
- Tables and boards built directly from a query offer filters for its
  property parameters, except those fixed by the screen. A configured
  presentation keeps only its eligible controls. Relation filters on
  lists and boards read up to 1,000 candidates per target type.
  Named queries require their own declared parameters.
- Only sorts that the query allows are offered.
- A board with `columns_from`, or with a column property that is not a facet of
  the query, does not open on a query. rela-sail cannot check this at load.
- A property in `facts` or `badge` that no type has is logged when the server
  starts. One that only another type has is logged when a page first needs it.
  Both are left out.
- An unknown property in an agenda's `date`, an unknown relation in its
  `context` or in `relation_tags`, and an unknown entity type in its `tag` or
  in `relation_tags` are logged when the server starts. A `tag` that the
  `context` relation does not lead to is logged too. An agenda for a
  dashboard that does not exist is a load error.
- Unknown names in `tones`, `fields` and `for` are not reported.

## Convert an existing project

`sail-convert` writes a first version of `queries:` and `ui.sail:` from the
lists, boards and pages of a project:

```bash
go run ./cmd/sail-convert /path/to/project          # prints the result
go run ./cmd/sail-convert -write /path/to/project   # replaces app.yaml
```

`-write` also renames `data-entry.yaml` to `app.yaml`. It does not use git. Commit the project first,
and run `rela validate` afterwards.

- Each list and board gets a query and a screen that replaces it. Its address and
  columns stay the same.
- Each page about one item becomes an item screen.
- A list, board or page that a query or screen cannot express stays as it is. The
  command prints a note with the reason. Examples are a list with
  `entity_types`, a board with `columns_from`, and a page with `done_when`.
- The command also prints a note when a converted view changes: a sort that is no
  longer possible, a details tab that is added, icons that are left out,
  or a badge that shows the label instead of the stored value.
- It changes nothing when it cannot edit the file, and says why.

## Several views on one screen

Use a layout for views that should stay live together. Each group instance
has its own names. For a project with an `all_tickets` list, try this in
`app.yaml`.

```yaml
ui:
  sail:
    version: 1
    groups:
      browse:
        - id: rows
          view: list:all_tickets
          select: detail
          span: {slim: 12, expanded: 5}
        - id: detail
          label: Ticket details
          entity: ticket
          span: {slim: 12, expanded: 7}
          presentation: {slim: drill, expanded: inline}
    screens:
      work:
        title: Project work
        layout:
          - {id: first, use: browse}
          - {id: second, use: browse}
    menu:
      - {screen: work, label: Project work}
```

Opening a row in the second list targets `second.detail`. To route another
list to the same destination, set `select: second.detail`. A detail without
a view starts empty. Set `view: dashboard:summary` on it to give it a default
page. With drill presentation that default stays behind a button. Open a
specific ticket directly with
`/screen/work?area=second.detail&selected=TKT-1`. Without `area`, the first
entity area receives the selection.

A group and each child take 1 to 12 units. The available width of the
containing group determines the class. The classes in increasing size are
`slim`, `compact`, `medium`, `expanded` and `wide`. Omit a span to use a full
row. Set a group instance's own span to put two groups side by side.
Use `view: screen:worklist` to embed a named query screen. A layout cannot
contain another layout. A screen can have up to 30 individual areas.

## Forms and steps

Keep the form in `app.yaml`. For example, on a project with an enhancement
kind, only show planning for an enhancement.

```yaml
forms:
  guided_ticket:
    entity_type: ticket
    title: Guided ticket
    body: false
    steps:
      - title: Summary
        fields:
          - property: title
          - property: kind
      - title: Planning
        visible_when: "form.kind == 'enhancement'"
        fields:
          - property: priority
            required_when: "form.title != ''"
      - title: Estimate
        fields:
          - property: effort
```

The optional web presentation evaluates a parsed expression against the
current draft. Other clients can show all the fields. Sail evaluates the
rules again before submitting to rela. Conditions may only reference
properties available on the form. A hidden input normally leaves the
stored value alone. Use `clear_when_hidden: "yes"` to remove it or
`clear_when_hidden: confirm` to require confirmation. If the condition
cannot be evaluated, the input stays available and the policy cannot
clear the stored value.

An ordinary configured page with `mode: steps` can set `walk: true` on
a list tab. The URL takes `?item=<address>`. Navigation follows the list
scope and checks the item's position before reading it. A missing or
inaccessible item offers a return to the first row.

## Shared priority and private order

For team priority, define an orderable relation on the parent and scope
the list and board tabs to that same parent and relation. Leave the sort
unset for relation order. A sort can replace priority in a view. Only
edges that rela marks movable have order controls. Ordered detail sections
offer **Move earlier** and **Move later**. On Mac, drag a row onto another
row to take its position in a complete, ungrouped section with a heading.
The list also offers the start
of the previous page and the end of the next page when applicable.

Manual order on a standalone list belongs to that reader and list.
Moving an item on a personal pile affects only that pile. This action is
available on servers that return `movable` for the pile. New items go
to the top. At the 500-item limit, your next addition removes the
bottom item from this pile only. Moving an older task to the top keeps
it safe from that removal. Declared piles keep their automatic order.

On a relation-backed wall, drop a card on another card to create or join
a group. The move menu provides the same destinations using a keyboard.
Move a card to the ungrouped lane to remove the link. Creating a group
and moving the two cards are separate writes. If a move fails, check
the new group before retrying.

## Relation lists on item pages

Choose the widget for each related field under the parent entity type.
Use the view section's `source` (the traversal's `collect_as`), so two fields
pointing to the same entity type can use different widgets. Choose the icon
on the linked type. For example, a task can show its owners in one row and
its subtasks with status and due date.

```yaml
ui:
  sail:
    version: 1
    types:
      task:
        icon: checklist
        relations:
          owners: inline
          subtasks: list
      person:
        icon: user
```

- `inline` shows linked titles with icons and wraps them as needed.
- `list` shows each record's fields with the link action below the records.
- Omitting a source keeps its usual layout. Flat, headed related sections
  with display `cards`, `list` or `table` support these choices. Nested trees
  keep their structure.

An absent or unrecognised icon falls back to a link symbol. Hover or focus
a record to reveal unlink. Touch devices show it directly. The actions are
available only when rela permits them. Unlink removes the relationship and
keeps the entity.

## Board, list, form and item layouts

These optional settings apply to existing views. Put them under
`ui.sail` alongside your screens. Sail reads its own settings independently
of `ui.deck`. Use the names of the boards, lists, forms and section sources
in your project.

```yaml
ui:
  sail:
    version: 1
    hide_changes: true
    boards:
      task_board:
        hide_card_ids: true
        add_label: Add task
        card_footer: [assigned, comments, has_subtask, due]
        card_avatar: photo
    lists:
      tasks:
        listed_groups_only: true
        add_label: Add task
        hide_checkboxes: true
    forms:
      create_task:
        template_label: Kind
        add_another: false
    types:
      project:
        marker: status
      task:
        single_column: true
        parent_line: parent
        task_sections:
          subtasks:
            status: status
            done: [done, cancelled]
            complete: done
            reopen: todo
            date: due
            person: assigned
            add_label: Add subtask
            add_own_type: true
```

- **Boards.** List fields already on the card by property, relation or
  `comments`. Sail moves them to the end and supplies Halyard label icons.
  The web client wraps them onto a shared line. Other clients can show the
  text labels. Missing or ambiguous names keep the ordinary layout.
  Non-footer relations use tags with the target type's optional `marker`
  property for color. A single related person's readable file can supply
  the card thumbnail when the card has none. Hiding IDs keeps navigation
  and drag targets intact.
- **Lists.** `listed_groups_only` starts with the configured enum groups
  in order. Other values that actually occur still get a group. Hiding
  checkboxes also removes bulk actions. `add_label` names the create
  action on both the view and its groups or lanes.
- **Forms.** Use `template_select: false` instead of `template_label` to
  leave out the chooser while keeping the initial template. Set
  `add_another: false` to offer only the normal save.
- **Items.** `single_column` ignores field spans. Record pages omit the recent changes
  section by default. History remains available when enabled. Set
  `hide_changes: false` to opt back in. `parent_line` names a headed cards section by source.
  A complete, flat section with parents appears before the subject as
  inline links. Existing link and unlink actions stay with the section.
- **Tasks.** Name a table section by source. The first column other than
  status, date and person supplies the title. Rows show the status and
  optional date and person. Other columns are omitted from compact rows.
  A done value gives the row a success tone. An overdue date on an
  unfinished task gives it a danger tone. The add action uses the section's
  existing create offers. `add_own_type` restricts those offers to the
  current type, including the corresponding header menu.
- **Completion.** To enable a checkbox on Mac, iPhone or iPad, set `render: input` on
  the table's status column and configure both `complete` and `reopen`
  with values from that property. For example, checking an open task
  sets `done`, and unchecking it sets `todo`. Other terminal states such
  as `cancelled` have no checkbox. The action requires an editable row
  and a permitted transition. The client never chooses the value to write.

The Atlas web theme uses the Harbor component styles. Build with
`VITE_SAIL_THEME=atlas just build` for the compact inspector, the shared
empty-field divider on autosave forms and the quieter toolbar.

## List presentation

In the designer, open **Screens and navigation → List presentation**.
Set the app default first. Select a list to change its layout or customize
what appears in each row.

```yaml
ui:
  sail:
    version: 1
    list_layout: table
    lists:
      tasks:
        layout: split
        badges: [status]
        trailing: deadline
      notes:
        layout: split
        subtitle: topic
        preview: body
      inventory:
        layout: comparison
        thumbnail: photo
```

Omit a list's `layout` to inherit `list_layout`. Use `automatic` for the
client's standard presentation, `table` to compare columns, `split` for a
list with a reading pane, or `comparison` for a table with a reading pane.
On Mac, choose a layout from the toolbar or View menu. Sail remembers that
choice locally for the app and list. **App Default** clears the override.
Narrow windows open one record at a time. On the web, the reading pane
uses Sail's existing inspector. In either detail layout, click a row or
use the arrow keys to move between records.

Use column keys for `heading`, `subtitle`, `trailing`, `badges` and
`preview`. A relationship column can supply the subtitle. The heading
falls back to the record title. For a notes excerpt, `preview: body`
requests body content with the list and shows up to 180 characters.
For `thumbnail`, omit it for the first available image or choose an image
field, `initials` or `none`. Use `detail` to open an item screen defined
for the list's entity type. Clients without a reading pane can still use
the same columns and open actions.

### Creating records on Mac

In **Screens and navigation → List presentation**, choose **New records**
for the app or an individual list. Layout and creation are independent.
A table can use inline entry and a split list can open the full form.

```yaml
ui:
  sail:
    version: 1
    creation: form
    lists:
      tasks:
        creation: inline
        primary: title
        notes: body
        quick: [status, deadline, part_of]
        after_create: stay
```

- `form` (the default) opens the existing form. `inline` starts a draft
  above the rows. `automatic` uses inline entry when the editable fields
  fit the card. Other clients retain their regular form.
- `primary` names a one-line text property. By default Sail tries the
  entity's primary field and then the first text input. `notes` selects
  the body, a text property, or `none`. For `quick`, choose up to three
  fields from the create form. Use the inverse key for an incoming
  relationship. Omit the list to let Sail choose.
- `after_create` accepts `stay` (default), `open`, or `another`. The last
  uses the form's Create and add another action for inline entry when
  available. In the full form the user chooses the action directly.

Use New or ⌘N from a list. Return in the title or ⌘Return in notes
creates the record. Escape cancels and asks before discarding changes.
The expand button opens the full form with the same draft. Multi-step
forms, template selection, missing required details and validation
problems use the full form. The create action still controls defaults,
permissions and validation.
