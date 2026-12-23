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

- Downloads run through one client method that refuses absolute paths, `//`,
  `/\`, dot segments and control characters.
- Saved views and table preferences add local storage keys
  (`halyard.views:` and `hy-table:`). Both need an application setting that
  Sail on main does not use.
- `re2js` and `uqr` are new. Both are MIT, without dependencies or install
  scripts. The packages' own `prepare` scripts did not change.

### Known defects

The recurrence editor in Halyard Components (`web/src/recurrence.ts`) saves an
old value in two cases. Neither is a security problem.

- Pressing Enter in Interval or Day submits before the new value is stored.
  Clicking Save works.
- An invalid number, such as interval 0, is ignored without a message.

### Tests at the pinned commits

All passed: Halyard TypeScript (2,023), Halyard Lit (334), Halyard Components
web (1,213) and the Halyard Go tests.
