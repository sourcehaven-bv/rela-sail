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
