# Reviewing Sail's Halyard web dependencies

Treat both Git packages as code changes when updating Sail. Their install
scripts can run during CI and their output runs in the client. A shared
author or organisation does not establish approval.

1. Review the full upstream comparison linked in the web CI summary. Include
   package scripts, build inputs, lockfiles and shipped code. Record the
   upstream reviews or ask an independent Sail reviewer to review the diff
   as part of the bump. Do this for forks and direct Git references alike.
2. Keep the repository and full commit identical in the manifest, script
   allowlist and lock. Regenerate the lock through npm. If the integrity
   value stays the same, check whether the packed output actually changed.
   npm can skip integrity verification for Git dependencies. A hash alone
   cannot show that the upstream code was reviewed.
3. Run the affected upstream tests and Sail web checks. Record the commands
   and results alongside the comparison in the PR.

## Retrospective review for [Sail #36](https://github.com/sourcehaven-bv/rela-sail/issues/36)

[Sail #28](https://github.com/sourcehaven-bv/rela-sail/pull/28) advanced
[Halyard Components from 62487b3a to fac4d905](https://github.com/vloothuis-lieuwes/halyard-components/compare/62487b3a4c296d2058be3184c47202ffce817130...fac4d9052d603246c3c4d57a1205d89e2a7c033a).
The comparison contains two changes.

- [#130](https://github.com/vloothuis-lieuwes/halyard-components/pull/130)
  scopes calendar items and dashboard tiles to the active tab. Calendar
  gestures use the same list of blocks as the displayed calendar.
- [#131](https://github.com/vloothuis-lieuwes/halyard-components/pull/131)
  renders grouped messages through the existing tab helper. The composer
  and lead stay outside the tab loop. The helper uses the offered navigation
  action for a tab that needs loading. Hiding a tab does not restrict data
  access. The server must still authorise the whole page.

The six changed files cover these renderers, calendar styling and tests.
No dependency, install script or network transport changed in that range.
The lock reused the old integrity string. Sail subsequently moved to
`3c9bc4e4e81b65e40ff4986e2172cd093a13ab6c` with a different value.
The original upstream approval gap remains part of the history.

At both `fac4d905` and `3c9bc4e4`, running `npm ci` in the upstream `web`
directory followed by `npm test -- test/thread.test.ts test/tabs.test.ts`
passed all 22 tests. These results support independent review of the
comparison in the Sail PR.

## Review for [Sail #57](https://github.com/sourcehaven-bv/rela-sail/issues/57)

This covers the web and Go pins from
[Sail #53](https://github.com/sourcehaven-bv/rela-sail/pull/53).

- Halyard, [ac60c954 to 8a6a1981](https://github.com/vloothuis-lieuwes/halyard/compare/ac60c954b...8a6a198181a975c4f9ff9832cb7f0d4e23e406bb).
  Commit `8a6a1981` is not on upstream main, but its tree
  (`48288cd1761e4eadc6b2d874ec52a52e6ce7ac1b`) equals that of `a5c36ba`,
  which is. The pinned code is therefore the code on main.
- Halyard Components, [fac4d905 to d915689c](https://github.com/vloothuis-lieuwes/halyard-components/compare/fac4d9052d603246c3c4d57a1205d89e2a7c033a...d915689c1a4cfd08f74024cdfd5c624182283752).
  Commit `d915689c` is on upstream main.

Claude Code read the shipped web and Go source in both ranges. It did not
review the terminal and Swift clients, test tooling, the internals of new
packages, or generated files in full. The upstream changes have no recorded
review. Approval of the Sail PR that adds this section, by someone other than
the author, is the independent review.

### Security

No HTML, CSS or URL injection was found, and no path that leaves the server's
origin or submits an action the page does not offer. Form conditions use a
linear-time regex engine with a 10,000-byte input limit.

- Downloads run through one client method that refuses absolute URLs,
  protocol-relative URLs, dot segments and control characters.
- Saved views and table preferences add local storage keys
  (`halyard.views:` and `hy-table:`). Both need an application setting that
  Sail on main does not use.
- `re2js` and `uqr` are new. Both are MIT, without dependencies or install
  scripts. The terminal package of Halyard Components adds
  `github.com/skip2/go-qrcode`, also MIT and without dependencies. The
  packages' own `prepare` scripts did not change.

### Known defects

The recurrence editor in Halyard Components (`web/src/recurrence.ts`) saves an
old value in two cases. Neither is a security problem.

- Pressing Enter in Interval or Day submits before the new value is stored.
  Clicking Save works.
- An invalid number, such as interval 0, is ignored without a message.

### Tests at the pinned commits

All passed: Halyard TypeScript (2,023), Halyard Lit (334), Halyard Components
web (1,213) and the Halyard Go tests.

### Earlier Halyard range, terminal client and Swift pins

This part covers the ranges that the review above left out.

- Halyard, [7bbf5c7 to ac60c954](https://github.com/vloothuis-lieuwes/halyard/compare/7bbf5c7...ac60c954b)
  (28 commits), for the web, Go and terminal clients.
- The terminal client in the two ranges above: `go/client/tui` in Halyard and
  `go/tuilens` in Halyard Components.
- Halyard for Swift, [ac60c954 to a7488967](https://github.com/vloothuis-lieuwes/halyard/compare/ac60c954b...a74889671b8f659570199cd0c890b4f3b9aa680f)
  and on to [d4e3db73](https://github.com/vloothuis-lieuwes/halyard/compare/a74889671b8f659570199cd0c890b4f3b9aa680f...d4e3db7357c6a652cdfeb4fd9a15b004a9275c3b),
  the pin in [Sail #49](https://github.com/sourcehaven-bv/rela-sail/pull/49).
  Only the Swift sources and `Package.swift` were read.
- Halyard Components for Swift, `7d50b4d3` and `e9cbd7c0`. In the Swift
  package the second commit only moves the Halyard pin.

Claude Code read the shipped source in the Halyard and terminal ranges. Sail
had no Swift client before these pins, so there is no reviewed starting point
for the rest of the Swift code. There it read only the code that handles
network requests, tokens, links, downloads, SVG images and form conditions.

Not read: the other Swift views, the Buttermilk editor package and the
internals of Halyard's `go/explore` test package. Sail uses `go/explore` only
in `tools/walks`.

The code that was read contains no injection and no path that sends data to
another origin without asking.

- The first range changes no npm or Go dependency and no install script.
- The new session history in the web client is off by default. It holds at
  most 100 event names and no submitted values.
- The terminal client checks a download path before it asks where to save the
  file, and it cleans server text before drawing it.
- Hidden or required form fields are advice in the client. The server still
  checks every submit.
- The Swift client refuses redirects to another origin. It keeps one token
  per server origin in the Keychain and accepts plain HTTP only for loopback
  hosts.
- External links and mail links ask before they open. SVG images are drawn
  without page scripts, network access or stored sessions.
- Swift form conditions match only literal text and anchors, so a pattern
  from the server cannot stall the app.

All tests passed at the pinned commits: `go/client/tui`, `go/tuilens`, Halyard
for Swift (209 at `a7488967`, 210 at `d4e3db73`) and Halyard Components for
Swift (177 at both).

## Review for the move to upstream main

This covers the web, Go and terminal pins. Both commits are on upstream main,
so the pinned Halyard code no longer sits on a side branch. The Swift pins did
not change.

- Halyard, [8a6a1981 to 61c752b1](https://github.com/vloothuis-lieuwes/halyard/compare/8a6a198181a975c4f9ff9832cb7f0d4e23e406bb...61c752b1f6f39d58b3181107b493dcdf19a3a154).
  Only the Lit client changed.
- Halyard Components, [d915689c to 9b305261](https://github.com/vloothuis-lieuwes/halyard-components/compare/d915689c1a4cfd08f74024cdfd5c624182283752...9b30526111ff528e1670b19f6335dcb3efae8e1d).

Claude Code read the changed web source and styles, and the changed Go source
in Halyard Components. It did not review the tests, demo files or Swift source.
The four upstream PRs
([Halyard 204](https://github.com/vloothuis-lieuwes/halyard/pull/204) and
Halyard Components
[153](https://github.com/vloothuis-lieuwes/halyard-components/pull/153),
[155](https://github.com/vloothuis-lieuwes/halyard-components/pull/155) and
[157](https://github.com/vloothuis-lieuwes/halyard-components/pull/157)) have no
recorded review. Approval of the Sail PR that adds this section, by someone
other than the author, is the independent review.

- A menu page can ask for a bar at the top of the window. Sail does not ask for
  it and keeps the sidebar.
- An app can set more theme variables. Sail sets none of the new ones, so
  their fallbacks apply, which keep the current look.
- A new command generates brand themes. Sail does not build it. Its colour code
  is in a package that the terminal client uses, but Sail does not call it.
- The added web code makes no network requests, stores nothing in the browser
  and inserts no raw HTML.
- No third-party dependency or install script changed.

All tests passed at the pinned commits: Halyard Lit (336), Halyard Components
web (1,239), and the Go and terminal tests of both.
