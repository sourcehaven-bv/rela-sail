# Focused prompts for the on-device wizard

## Results on 29 December 2026

**With focused prompts, voting at every wizard stage produced the exact requested schema in 18 of 18 runs.** Each result was saved and reopened. Median elapsed time was 22.6 seconds. The plain wizard took about one third as long and missed the relabel in all three mixed edits.

| Method | Previous correct | Focused correct | Wrong apps returned | Focused median time |
|---|---:|---:|---:|---:|
| Wizard | 4/18 | 15/18 | 3 | 7.7 s |
| Vote at every stage | 5/18 | 18/18 | 0 | 22.6 s |
| Adaptive voting | 4/18 | 15/18 | 3 | 9.2 s |

The [54 focused trials](apple-designer-prompt-results.csv) used 298 fresh model calls. All methods passed all three rounds of library creation, task extension, removal, trip planning and the larger Tasks update. Every draft passed validation on the first attempt at each stage. The new correction wording therefore remains untested.

The mixed request asked for a label change from Genre to Category alongside new fields on Book and Writer. In each round, the first Book field list included signed but omitted the relabel. The second and third lists included both changes. Stage voting recovered the relabel each time. In the last round, it also corrected date_born to born. Adaptive voting had no signal that a valid field list was missing an operation.

The historical duplicate-tolerant batch also scored 15/18 in 7.0 seconds median. It returned no app on its three failed trials, whereas the plain and adaptive wizards returned incomplete apps. Keep review in the loop. A useful next test would vote on field lists only, then evaluate on unseen wording and schemas before choosing a production default.

## What the wizard sees

The [prompt builder](../swift/Experiments/FocusedPrompts.swift) uses the user's words and schema keys. It has no access to the expected answers. Each generation still uses a fresh Apple Foundation Models session on the Mac. The shared instructions are:

> Extract database design decisions from the user's words. An entity is a kind of record. A field is a property of one record. A key is the stable lowercase snake_case identifier. A label is the name shown to people. Follow the examples for format, using only the user's data.

| Decision | Context supplied |
|---|---|
| Affected entities | Full request, existing entities and their field keys, examples of creation, editing and deletion |
| Field actions | Current entity, existing keys, relevant request clauses and examples of additions, removals and relabeling |
| Field type | One key, its local description and five examples covering the supported types |
| Choice options | The local description with the ordered choices intact and one example |
| Retry | The rejected answer, if generated, and the diagnostic for that step |

For example, the original type question repeated the library request including the reading status choices. The new type question for Author is:

```text
Classify one field. Use the explicitly stated type when provided.
Examples:
quantity (integer) -> integer
enabled (boolean) -> boolean
renewal (date) -> date
size (choice: small, large) -> enum
address (text) -> string
Field key: author
User description: author (text)
```

Sail selects excerpts using sentence boundaries, explicit entity names and field descriptions in parentheses. It keeps dotted field references intact. It splits a clause joined by “and” when each side names its own entity. If it cannot isolate a relevant excerpt, it falls back to broader context. These English heuristics can miss implicit subjects or discard cross-sentence context.

## Comparison protocol

The [previous wizard experiment](apple-designer-wizard.md) supplies the historical comparison. The new run keeps the same six user requests, fixtures, output constraints, validation, voting rules, three-call stage limit and scoring. The three wizard variants each run three times per case. Within a case and round they share identical model requests at the same sample index. Time estimates charge the original generation duration on cache hits. Success requires saving and reopening a document that matches the requested schema. Exact scoring additionally requires matching unspecified new display labels.

The cases were already known when designing these prompts. This measures performance on that suite. It cannot isolate the effect of examples from context selection, or establish performance on unfamiliar requests. The methods share some generated answers and the on-device model uses unseeded sampling.

## Reproduction

```sh
scripts/benchmark-design-wizard focused > focused.jsonl
python3 scripts/score-design-assistant.py --focused < focused.jsonl > results.csv
```

The original wizard is still available through `scripts/benchmark-design-wizard stages`.
