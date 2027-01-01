# Sail template gallery

Run from the repository root with Go, just, Node 22+ and npm installed.

```sh
just gallery --list
just gallery --check
just gallery
just gallery --only tasks-summary,tasks-schedule --platforms macos,web,ios --name dates
just gallery --only notes,inventory --platforms web,tui --date 2027-01-01 --name lists
```

Open `bin/gallery/site/index.html` directly in a browser. Use the filters to compare the
same screen on selected platforms. Click a heading to link to that scenario or an
image to see it at full resolution. Click the ID beside a heading to copy a stable
reference like `tasks-summary`. The copy icon beside a client includes its name,
for example `tasks-summary / macOS`. Use a separate `--name` for a subset to keep
the full index intact. Generated files stay under ignored `bin/gallery/`.
The manifest records the checkout revision, routes, fixture date and file hashes.
It describes a run, not a pixel comparison against a baseline.

By default macOS runs all four clients. Other hosts run web and terminal.
Select a subset with `--platforms`. After the first build, `--reuse` skips client
builds. Rebuild whenever the clients or embedded Go core change.

- Web needs Google Chrome or a Chromium executable specified via `CHROME`.
  Playwright opens the server on loopback and clicks record links to show the detail panel.
- Terminal needs tmux. Each capture is searchable text from a private 120 × 36 session.
  The capture process enables true color inside tmux and renders ANSI styles as HTML.
- Apple captures need Apple silicon, Xcode, XcodeGen and the regular Sail Apple
  build prerequisites. The Mac app opens and closes windows during capture.
  iOS needs an installed simulator runtime. Set `IOS_DEVICE` to override the
  default iPhone 17e. Each run creates a simulator and deletes it on exit.
  On Mac, detail scenarios with a split list select the record through that list.
  The gallery build uses its own bundle identifier and library. Only this build
  enables the Swift capture hooks.
- New record stories open the form route directly. Use interaction tests for
  sheet presentation, focus and transitions.

## Adding scenarios

Edit `catalog()` in `stories.mjs`. Each `install` creates a dataset from a shipped
template, synthetic rows and an optional configuration callback. Register routes
on that dataset with unique IDs. Supply the expected title for record details.
Relative task dates use the local run date or `--date`. This does not change
the system clock or the calendar's current month.

`just gallery --check` packs each dataset as a real .rela document and requests
every selected page through Sail before capture. It needs no GUI. Run
`node --test gallery/gallery.test.mjs` after that for the catalog and report tests.
