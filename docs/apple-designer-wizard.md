# Duplicate edits, voting and staged app design

## Findings on 29 December 2026

**Structured batches that ignored matching declarations led with 15 correct apps in 18 trials.** All three failures returned no app. No method completed the mixed relabel and field additions correctly. This is a result for these prompts and this implementation of the wizard. Sail's shipping generation strategy has not changed.

The [108 trial scores](apple-designer-wizard-results.csv) cover 419 fresh model calls. Each task column counts correct completions out of three. Wrong counts finished apps that missed the request. No app includes validation failures and unresolved votes. Median time includes failures.

| Method | Create | Extend | Remove | Mixed | Trips | Planning | Correct | Wrong | No app | Median | Calls including reuse |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Baseline | 3 | 2 | 3 | 0 | 3 | 1 | 12 | 2 | 4 | 6.9 s | 33 |
| Idempotent | 3 | 3 | 3 | 0 | 3 | 3 | 15 | 0 | 3 | 7.0 s | 29 |
| Whole-schema vote | 3 | 1 | 3 | 0 | 3 | 0 | 10 | 0 | 8 | 21.8 s | 109 |
| Wizard | 0 | 3 | 0 | 0 | 1 | 0 | 4 | 10 | 4 | 7.1 s | 114 |
| Stage vote | 1 | 3 | 0 | 0 | 1 | 0 | 5 | 7 | 6 | 16.0 s | 267 |
| Adaptive | 0 | 3 | 0 | 0 | 1 | 0 | 4 | 8 | 6 | 7.9 s | 126 |

### What changed the outcome?

**Duplicate declarations.** In all three Planning runs the first batch declared Project and Task again while correctly specifying all four requested fields. Ignoring those declarations made all three proposals usable. The strict baseline recovered once through retries. The remaining difference in the live score came from Extend, where the idempotent runs skipped no duplicates. Different retry responses explain that result.

Replaying all 171 recorded batch proposals, including shared and repeated outputs, isolated the validator effect. Both validators accepted 62 and rejected 79. Skipping duplicates rescued 30 and lost none. Those 30 were only three distinct proposals among 31 distinct case/output pairs. Two redeclared existing entities in Planning and one repeated the effort field in Extend. All three produced the intended structure. The effort proposal used a lowercase display label. No repeat removal occurred in the live batch comparison. A separate replay check covers repeat deletion, unknown deletion, mismatched type and mismatched choices.

**Voting.** Whole-schema voting never returned a wrong result in these trials, but seven of its eight abstentions had fewer than two valid candidates. Only one had enough valid candidates that disagreed. Grouping by whole schema cannot rescue invalid proposals. Stage voting recovered one additional correct app over the plain wizard at more than twice the median cost.

**Wizard.** All three wizard variants consistently extended Tasks with effort. For more complex requests the field owner and type were fragile. The wizard sometimes treated genre as an entity or assigned born to Book instead of Writer. It repeatedly inferred a choice field for Author. Each type decision still saw the whole request and a hint mentioning enums. A follow-up should test showing only the relevant clause and binding existing targets in the host.

**Recommendation.** Keep structured generation and review. Before validating, skip a duplicate only after checking its definition against the current draft. Do not treat skipped steps as evidence of completion. Test mixed requests by separating relabeling from additions and checking that the requested field owners and existing labels survive. These small trials do not establish that automatic installation is safe.

## Protocol

This is a follow-up to the [first on-device experiment](apple-designer-benchmark.md) on the same M1 Pro Mac running macOS 27.2.1. It compares six methods on six requests, repeated three times. The model sees only the request and relevant schema context. Sail uses temporary documents and the same rela validator throughout. No generated app is installed.

The first four prompts are unchanged. The two additions ask for a trip planner with Trip and Expense entities and five fields, and a Tasks update with budget and client on Project plus priority and blocked on Task. The latter preserves all existing properties. These tests cover the designer's supported schema edits. They do not measure relationship or custom view design.

The batch group uses the existing structured response format and allows up to three attempts per candidate. A validation failure supplies the rejected changes and a diagnostic to the next call.

- **Baseline** validates an entire proposal at once.
- **Idempotent** checks changes in order. It skips a matching entity declaration, matching field definition, unchanged label or repeat deletion already applied in that proposal. A type conflict, different label, different enum options or deletion of an unknown item still goes through validation. A proposal with no effective changes cannot succeed.
- **Whole-schema vote** runs three baseline candidates and requires two identical valid schema snapshots. All snapshot labels count for voting. A missing majority returns no app.

The wizard group gives Sail control over sequencing and termination. It chooses affected entities first, then field actions per retained target, a type per added field and ordered values per enum. Sail derives labels for new keys, handles existing entities, checks references and validates the accumulated draft. A final rela rejection ends the trial. A failed stage can be retried up to a total of three calls with diagnostic feedback.

- **Wizard** accepts the first valid answer at each stage.
- **Stage vote** makes three calls per stage, voting by entity key, field action, field type or ordered choice list. Omitting a key counts as a vote for omission. At least two valid votes must agree per decision.
- **Adaptive** repeats invalid stages and switches to voting when a response is ambiguous. Signals include unexpected keys, omitted existing entities named in the request, deletions, empty field lists and types or choices without supporting words in the request. This is a simple heuristic. It can miss a wrong type mentioned elsewhere in a multi-field request.

Each case and round has a fresh cache. Methods in a group share a sample only for identical prompts, response types and draw positions. Retry prompts can diverge, including through the ordering of JSON keys. A separate replay applies each recorded batch output independently using both validators. Reused proposals are repeated observations, not independent samples.

The two groups run sequentially. Within each, order rotates. Calls and elapsed times include reused inference charged at its original duration. The fresh column counts model calls made without a cache hit. Timings are estimated standalone costs. Model sampling is unseeded. Three runs per case are descriptive, with limited evidence for generalization.

Scoring follows the [original comparison](apple-designer-benchmark.md). A success requires a finished document with the requested schema after reopening, ignoring only unspecified labels on new keys. Wrong answers and abstentions both count against success. Only returned apps are assessed for unexpected changes. The rejected column counts logged diagnostics, including terminal failures.

## Reproduction

Run from the repository root with the on-device model available.

```sh
scripts/benchmark-design-wizard batch > batch.jsonl
scripts/benchmark-design-wizard stages > stages.jsonl
cat batch.jsonl stages.jsonl | python3 scripts/score-design-assistant.py --wizard > results.csv
scripts/benchmark-design-wizard replay < batch.jsonl > replay.csv
```
