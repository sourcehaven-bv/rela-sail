# Combining relabels with new fields

## Findings on 29 December 2026

**Splitting existing-field decisions from additions performed best in the initial comparison.** A follow-up where Sail also selected explicitly named entities and skipped unnecessary addition questions produced 18 exact matches in 18 attempts. That variant was designed after observing the failures. It needs testing on unseen language before use as a general editor.

The [90 individual results](apple-designer-mixed-results.csv) used 213 fresh on-device calls in total. The first six columns count exact successes out of three. Wrong counts finished apps that differed from the request. Median elapsed time includes unsuccessful attempts.

| Approach | Mixed | Same | Reverse | Two | Keep | Only | Correct | Wrong | No app | Median |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Focused | 1 | 1 | 0 | 3 | 3 | 3 | 11 | 7 | 0 | 4.1 s |
| Combined | 0 | 0 | 3 | 3 | 0 | 3 | 9 | 5 | 4 | 4.5 s |
| Split | 1 | 3 | 3 | 3 | 3 | 0 | 13 | 4 | 1 | 4.5 s |
| Field vote | 0 | 0 | 3 | 3 | 0 | 3 | 9 | 5 | 4 | 8.4 s |
| Routed follow-up | 3 | 3 | 3 | 3 | 3 | 3 | 18 | 0 | 0 | 3.1 s |

- The entity step omitted Writer in two of three Mixed rounds. No subsequent field prompt could reach it.
- Capitalization alone accounted for two Focused misses and three misses each for Combined and Field vote, all in Same. A label requested as Shelf must be displayed as Shelf.
- In Only, the split wizard correctly chose Progress but still asked for additions. Two runs added an extra field and one exhausted retries. The routed follow-up asked only about the existing field.
- Routed used 57 calls, with no retries or voting. Every saved document matched the reference after reopening. This measures the entire follow-up design, including extra checks and different model draws. It cannot isolate the contribution of any one change.

## Experiment design

The [earlier prompt experiment](apple-designer-prompts.md) repeatedly missed a relabel in a request that also added two fields. This follow-up compares methods on six requests, repeated three times on the same Mac. Each case starts with a disposable copy of the Tasks or Library fixture. A correct result must reopen with unchanged keys and data types for existing fields, the exact requested display labels, the right additions and no other changes.

| Case | Expected edits |
|---|---|
| Mixed | Book.genre becomes Category, Book gets signed and Writer gets born |
| Same | Book.genre becomes Shelf and Book gets pages |
| Reverse | Task gets urgent before the request to display deadline as Finish by |
| Two | Project.start becomes Kickoff, deadline becomes Handover and Project gets client |
| Keep | Book gets acquired and genre stays unchanged |
| Only | Task.status becomes Progress and retains its enum choices |

The first 72 trials use the same entity selection, field types, enum options and correction limits as the focused wizard. Four approaches differ at the field-list step.

- **Focused** uses the earlier single field-list question.
- **Combined** asks for existing changes first and additions second, with multi-action examples in both orders.
- **Split** asks one question for each mentioned existing field with a choice of keep, relabel or remove. It checks display text against the relevant clause. A separate call extracts new keys, which must occur in the excerpt.
- **Field vote** uses the combined prompt three times and votes by key. Other steps use a single valid response.

Each step gets at most three calls, including any corrections. Within a case and round identical prompts at the same sample index share their response. An entity omission can therefore affect all four methods at once. Timings charge the original inference duration for cache hits. The [case definitions and prompts](../swift/Experiments/MixedEdits.swift) use synthetic data. No app is installed.

## Exploratory routing follow-up

After inspecting initial failures, I added 18 separate trials. The routed wizard selects existing entity keys mentioned in the request, then uses the split method. It asks for new fields only when an excerpt explicitly uses add, include, introduce or create. It passes only the text starting at that verb in each matching sentence. This is a narrow experiment for editing named entities. It would miss implicit additions and could mistake an incidental mention for an edit target. It does not handle creating or deleting entities. It uses fresh draws on the same six prompts and is not a blind comparison.

## Reproduction

```sh
scripts/benchmark-design-wizard mixed routed > mixed.jsonl
python3 scripts/score-design-assistant.py --mixed < mixed.jsonl > results.csv
```
