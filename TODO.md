# Sail feature parity and configurable screens

Compare against rela-deck, excluding custom apps. Complete dependencies in order.
Check an item only with test evidence or an existing capability verified against
the use case. Link PRs and record design decisions here. Keep changes generic in
Halyard and Halyard Components. Use only public rela packages from Sail.

## 1. Halyard

- [x] H1. Check the protocol and reference clients for reactive form values,
      conditional fields and steps, dynamic requirements and safe confirmation.
- [x] H2. Verify independent views on one page, selection as shared context,
      dependent refresh, form isolation and preservation of unsaved edits.
- [x] H3. Verify action scopes, drag targets, keyboard equivalents, paging and
      focus restoration. Implement missing generic capabilities with protocol,
      compatibility and client tests where needed.
- [x] H4. Run checks and merge Halyard PRs after CI passes. No review required.

## 2. Halyard Components

- [x] C1. Reactive form and wizard presentation, requirements, skipped steps,
      retained values and explicit confirmation for clearing.
- [x] C2. Responsive layouts with nested sections, columns, spans, collapsible
      panels and several independently interactive views.
- [x] C3. Master and detail selection, accessible configurable actions and
      workflow progress with keyboard focus and screen-reader feedback.
- [x] C4. Searchable paginated picker, cross-page keyboard ordering and
      reorderable embedded detail tables.
- [x] C5. Card-on-card grouping, joining and ungrouping with keyboard equivalents.
- [x] C6. Reusable editor controls, layout preview, visual and accessibility
      checks on desktop and phone, in light and dark themes.
- [x] C7. Run checks and merge component PRs after CI passes. No review required.

## 3. rela

- [x] R1. Verify and expose public condition semantics and authoritative
      validation, permissions, workflow progress, assignments and suggestions.
- [x] R2. Provide validated configuration editing and coordinated migrations
      across files, reference updates, value mappings, preview and recovery.
- [x] R3. Support named query grouping, computed groups, ordering and richer
      filters. Verify scoped paging and face-aware relation writes.
- [x] R3a. Publish private pile placement for both stores. Trim the bottom
      of a full personal pile when its owner adds an item.
- [x] R4. Verify public APIs for editor choices, rule and automation validation,
      ordered detail sections and group creation. Test access restrictions.
- [x] R5. Run repository gates, request tschmits and enable auto-merge. Record
      the published commit before changing the Sail pin.

## 4. rela-sail

- [x] S1. Integrate dependencies and pending PRs #17, #18, #22 and #28.
- [x] S2. Map conditional fields, requirements, clear policies and step
      visibility into create and edit forms. Test data retention and errors.
- [x] S3. Guided editors for entity types, properties, relations and choice lists.
- [x] S4. Guided dashboard, navigation, rule and automation editors.
- [x] S5. Coordinated renames and mapping previews, migration save and retry.
- [x] S6. Guided workflows with walk, done_when, assignments, suggestions and
      permission-aware tabs including direct links.
- [x] S7. Compose multiple views with responsive layouts, shared selection,
      reusable fragments, configurable actions and after-save navigation.
- [x] S8. Visual screen designer, live preview and configuration diagnostics.
- [x] S9. Wire richer named queries, paginated relation pickers, wall grouping,
      cross-page ordering and ordered detail tables.
- [x] S9a. Pin rela with personal pile placement and verify it end to end.
- [x] S10. Extend sail-convert. Preserve unsupported settings and report them.
- [x] S11. Repeatable comparison fixtures and browser journeys against Deck,
      including responsive screenshots, keyboard, permissions, live updates,
      conflicts and failure recovery. Document intentional differences.
- [x] S12. Run web checks, GOWORK=off builds including PostgreSQL, tests and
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
- H2/C2/S7. Use a named region for a selected task with editor and blockers.
  The server names the destination once. Its parent group's available width
  decides whether it fits inline or opens full-screen. Back leaves the task
  with save protection. Resizing keeps the live session. A default page is
  optional and appears behind a button in drill mode. A direct selection
  opens on entry. Independent selections share at most one full-screen
  detail. Scope instance names in reusable groups, resolve local references
  first, validate cross-group references, reject collisions and compile
  qualified names to unique Halyard region IDs.
- H2/H3. [Halyard #165](https://github.com/vloothuis-lieuwes/halyard/pull/165),
  [#166](https://github.com/vloothuis-lieuwes/halyard/pull/166) and
  [#167](https://github.com/vloothuis-lieuwes/halyard/pull/167) merged.
  Tested the saved and refused transitions, selecting terminal result 14,
  default page restoration and identical allowed drop targets by menu or drag.
- [Halyard #168](https://github.com/vloothuis-lieuwes/halyard/pull/168)
  includes planner, dashboard, embedded and direct-selection examples.
  Checked Chrome at 12 widths from 320 to 1800 px in light and dark themes.
  Tested 30 rapid selections, a refusal, saving on Back, focus return,
  resizing dirty forms and shrinking with two live selections.
- [Halyard #169](https://github.com/vloothuis-lieuwes/halyard/pull/169)
  extends the optional presentation hook to autosave. Keep unsent changes
  and validation errors visible. Check dynamic requirements on the edited
  field only.
- H4. Halyard #162 through #169 merged after CI passed. Verified 318 tests
  and TypeScript builds on the combined tree at 53db6bd99c51.
- C1–C6. [Components #132](https://github.com/vloothuis-lieuwes/halyard-components/pull/132)
  adds proportional grid spans and explicit area presentation by available
  width. Checked 375, 839, 840 and 1200 px groups inside a 1600 px window.
  The wizard keeps one form, skips hidden sections, and reveals errors.
  Chrome checks at 320 and 1280 px in both themes covered the editor,
  focus after a conditional step appears, and keyboard grouping. Grouping
  and off-page ordering still need server checks in R3 and S9.
- R1. Use GET /api/v1/_page_status for visible done_when results and
  _sidebar for tab walk metadata. No evaluation of workflow predicates in
  the browser.
- R2. The Configure API already accepts schema, data_entry, flows, renames
  and value_mappings together at one base_version. Exercise preview, save
  and migration retry. Sail #22 edits one group at a time.
- R3/S9. Priority belongs to the project or other parent through an ordered
  relation. A filtered list and a Kanban anchored to it share the same order.
  Honor relation_order.movable and face addresses. Keep manual list order
  personal per list and pile order private to one owner and pile. Test
  cross-view priority, a reader without move access and private isolation.
  No global unanchored backlog. TestACL_ProjectPriority links the same
  two tasks to two projects. A move in the first list changes the order
  on a teammate's board, leaves the second project alone and cannot be
  reversed by the read-only teammate.
- C7. Components #132 and [#134](https://github.com/vloothuis-lieuwes/halyard-components/pull/134)
  merged on green CI at f15dce4 and 891c974. Go race checks, Swift (171),
  web (1,133), terminal and gallery checks passed. The host still owns
  confirmation of clearing values and validation of placement targets.

- R1–R5. [rela #560](https://github.com/sourcehaven-bv/rela/pull/560)
  publishes the condition evaluator, named query presentation and opt-in
  layout editing. Sail pins c082ac88b67f. Requested tschmits and enabled
  auto-merge. The new server wiring passes architecture checks. Personal
  pile placement runs under the owner lock. Both KV and PostgreSQL passed
  promotion at capacity. The 500-item cap drops the bottom item when its
  owner adds another. Declared piles retain their automatic order.
- S1–S2. Integrated #17, #18, #22 and #28. Tested conditional requirements,
  retention, clearing and explicit confirmation. In Chrome, selecting
  Enhancement exposed Planning and Enter advanced to the required field.
- S3–S5 and S8. Guided creation and layout edits share Configure review.
  Preview caught a missed validation and a feature traversal. After fixing
  both, renamed effort to estimate in a temporary project and verified
  three migrated records. Changed a wide span and verified both group
  references survived the save. See [Configure](docs/configure.md).
- S6–S7. Walk checks a visible step and scoped position before the item
  read. Tested missing items, direct links, ordered sections, existing
  bulk assignment and step completion. Form tabs support after_save.
  Checked simultaneous task groups and a direct mobile selection.
- S9–S10. List and board order use rela's parent and face addresses.
  Tests cover stale cross-page destinations, denied moves, card grouping,
  pile capability checks and paginated choices. The converter fixture
  compares rows before and after named queries, including manual order,
  computed groups and a relation parameter. Pile controls require the
  server capability. TestACL_PrivatePlacement exercises moving to the top
  and bottom of a mixed pile and reading the saved order.
- S11. [Comparison procedure](docs/parity-checks.md). Ran 16 Chrome
  checks against Deck 4a9cc8ed and Sail. Fixed phone overflow in list and
  Markdown tables. Also verified denial of Configure access, live updates
  after an external edit and refusal of a stale save in a second tab.
- S12. Web typecheck and 16 tests passed. GOWORK=off builds with and
  without PostgreSQL, tests and vet passed on the published rela pin.
  Requested tschmits and enabled auto-merge on
  [Sail #34](https://github.com/sourcehaven-bv/rela-sail/pull/34).
