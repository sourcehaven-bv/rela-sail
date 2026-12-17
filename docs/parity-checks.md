# Comparing Sail with Deck

Use two separate temporary copies of this checkout's `tickets` project.
Start rela-sail and rela-deck with `-bind 127.0.0.1 -project <copy>` and
ports 4768 and 4769 respectively. Keep the unmodified fixture for this
check. Run the following from the Sail checkout.

```sh
dir=$(mktemp -d)
cp scripts/compare-screens.mjs "$dir/"
npm install --prefix "$dir" puppeteer-core
SHOTS="$dir/shots" node "$dir/compare-screens.mjs"
```

Set `CHROME` to a Chrome executable outside macOS. Override `SAIL` or
`DECK` with another local base URL if needed. The script opens a fresh
page per journey, waits for expected content, checks the document width,
presses Tab, records page errors and captures screenshots for visual review.
The list, board, create form and detail run at 1440 × 940 and 375 × 812.
Screenshots are local and may contain project data.

Deck automatically chooses a space. Sail also allows unqualified routes.
Sail uses a bottom menu on phones and keeps sort and filter controls
available. Compact lists of tags wrap, with horizontal scrolling retained
for general tables. Wide Markdown tables scroll inside their own block.

## Additional checks

- Add the guided form in [Sail screens](ui-sail.md). On a new ticket,
  enter a title, choose Enhancement and press Enter on Next. Planning
  now appears between Summary and Estimate, and priority is required.
  Change kind to skip Planning. Check Save, Discard and Cancel on leave.
- With two copies of a task group, select different tickets in each.
  Narrow the window and use Back. Check both the originating row and
  preservation of the other group's selection.
- With configuration editing enabled on a disposable project, rename
  ticket effort to estimate. Check validation rules, related feature
  tables and the ticket records after save. In the layout designer set
  one wide span to six. Check that the other group keeps its bindings.
- Run `GOWORK=off go test ./internal/halyardui/...` for permission
  denials, live frames after writes, stale versions, conflicts, failed
  submissions, page scope and stored edits. These are integration and
  mapper tests. The screenshot script does not write project data.
