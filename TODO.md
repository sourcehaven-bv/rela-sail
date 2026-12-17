# Sail feature parity and configurable screens

Compare against rela-deck, excluding custom apps. Complete dependencies in order.
Check an item only with test evidence or an existing capability verified against
the use case. Link PRs and record design decisions here. Keep changes generic in
Halyard and Halyard Components. Use only public rela packages from Sail.

## 1. Halyard

- [ ] H1. Check the protocol and reference clients for reactive form values,
      conditional fields and steps, dynamic requirements and safe confirmation.
- [ ] H2. Verify independent views on one page, selection as shared context,
      dependent refresh, form isolation and preservation of unsaved edits.
- [ ] H3. Verify action scopes, drag targets, keyboard equivalents, paging and
      focus restoration. Implement missing generic capabilities with protocol,
      compatibility and client tests where needed.
- [ ] H4. Run checks and merge Halyard PRs after CI passes. No review required.

## 2. Halyard Components

- [ ] C1. Reactive form and wizard presentation, requirements, skipped steps,
      retained values and explicit confirmation for clearing.
- [ ] C2. Responsive layouts with nested sections, columns, spans, collapsible
      panels and several independently interactive views.
- [ ] C3. Master and detail selection, accessible configurable actions and
      workflow progress with keyboard focus and screen-reader feedback.
- [ ] C4. Searchable paginated picker, cross-page keyboard ordering and
      reorderable embedded detail tables.
- [ ] C5. Card-on-card grouping, joining and ungrouping with keyboard equivalents.
- [ ] C6. Reusable editor controls, layout preview, visual and accessibility
      checks on desktop and phone, in light and dark themes.
- [ ] C7. Run checks and merge component PRs after CI passes. No review required.

## 3. rela

- [ ] R1. Verify and expose public condition semantics and authoritative
      validation, permissions, workflow progress, assignments and suggestions.
- [ ] R2. Provide validated configuration editing and coordinated migrations
      across files, reference updates, value mappings, preview and recovery.
- [ ] R3. Support named query grouping, computed groups, ordering and richer
      filters. Verify scoped paging and face-aware relation writes.
- [ ] R4. Verify public APIs for editor choices, rule and automation validation,
      ordered detail sections and group creation. Test access restrictions.
- [ ] R5. Run repository gates, request tschmits and enable auto-merge. Record
      the published commit before changing the Sail pin.

## 4. rela-sail

- [ ] S1. Integrate dependencies and pending PRs #17, #18, #22 and #28.
- [ ] S2. Map conditional fields, requirements, clear policies and step
      visibility into create and edit forms. Test data retention and errors.
- [ ] S3. Guided editors for entity types, properties, relations and choice lists.
- [ ] S4. Guided dashboard, navigation, rule and automation editors.
- [ ] S5. Coordinated renames and mapping previews, migration save and retry.
- [ ] S6. Guided workflows with walk, done_when, assignments, suggestions and
      permission-aware tabs including direct links.
- [ ] S7. Compose multiple views with responsive layouts, shared selection,
      reusable fragments, configurable actions and after-save navigation.
- [ ] S8. Visual screen designer, live preview and configuration diagnostics.
- [ ] S9. Wire richer named queries, paginated relation pickers, wall grouping,
      cross-page ordering and ordered detail tables.
- [ ] S10. Extend sail-convert. Preserve unsupported settings and report them.
- [ ] S11. Repeatable comparison fixtures and browser journeys against Deck,
      including responsive screenshots, keyboard, permissions, live updates,
      conflicts and failure recovery. Document intentional differences.
- [ ] S12. Run web checks, GOWORK=off builds including PostgreSQL, tests and
      vet. Request tschmits and enable auto-merge. Clean up task worktrees.

## Implementation notes

- H1. [Halyard #164](https://github.com/vloothuis-lieuwes/halyard/pull/164)
  merged. A registered web hook can add requirements and change visibility.
  Keep Deck expression parsing in Sail. Show all permitted fields when the
  hook is absent. Always validate on the server.
- H2. [Halyard #163](https://github.com/vloothuis-lieuwes/halyard/pull/163)
  merged. Sibling regions isolate forms with identical IDs.
  [Halyard #165](https://github.com/vloothuis-lieuwes/halyard/pull/165)
  covers a pending autosave and an explicit save before replacing a region.
  Default edits to autosave. For an unsaved create, offer Save, Discard and
  Cancel. Avoid hidden drafts after leaving.
- H3. [Halyard #162](https://github.com/vloothuis-lieuwes/halyard/pull/162)
  merged. Lit now pages all returned relation choices. Check the Sail
  endpoint limits separately.
- C2/S7. Halyard Components vocabulary section 16 already defines area-based
  size classes. The grid has minimum cell widths. Test 4/5/3 at 1200 px, a
  compact child in a wide parent, wrapping, keyboard order and resizing.
  Deck uses a 12-unit grid on forms and detail properties, and normal, wide
  and full dashboard cards. Keep task selection separate from layout.
- Open design question for H2/C2/S7. A single server-directed detail region
  could hold the task editor and blockers. Present it beside the list or
  full-screen according to space. Keep the chart scoped to the team. Decide
  how Back, direct selection links and refresh should behave. The existing
  web inspector hides a sheet on Close and keeps its stack.
