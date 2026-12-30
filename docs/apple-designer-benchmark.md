# On-device schema generation in Sail

## Results on 29 December 2026

**Structured batches were the most reliable and fastest by median elapsed time.** They completed 7 of 12 requests correctly. None of the four approaches reliably extended the existing Tasks app. Keep manual review and avoid applying changes automatically.

The [48 individual runs](apple-designer-results.csv) took 425 seconds in total, with 147 model calls. Each cell below shows correct completions out of three attempts at the same task.

| Method | Create | Extend | Remove | Mixed | Total | Median time | Calls | Correction calls | Median output bytes |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Structured batch | 3 | 0 | 3 | 1 | 7/12 | 5.6 s | 22 | 10 | 306 |
| Flat batch | 0 | 0 | 1 | 0 | 1/12 | 6.2 s | 36 | 24 | 301.5 |
| One edit | 0 | 0 | 0 | 0 | 0/12 | 9.4 s | 48 | 24 | 435.5 |
| Small batch | 0 | 0 | 3 | 0 | 3/12 | 8.9 s | 41 | 26 | 533 |

Only the mixed structured success differed from the reference display labels. It used lowercase signed and born. Requiring exact new display labels reduces the structured score to 6/12. The ranking stays the same.

- All seven successful structured batches succeeded on the first call. Across the four flows, only one correct completion followed a rejection, a flat removal on the third call.
- Flat text often used the wrong column count or invented a command like TASK. The result applies to this grammar and parser.
- One edit at a time produced nine reopenable drafts. All three removal drafts were correct, but generation continued and repeatedly tried to delete an absent field. No single-edit run signaled successful completion.
- Small batches produced ten reopenable drafts. Six runs signaled completion, of which three were wrong. Six drafts overall had unexpected additions, including two marked complete. One added the requested task.effort and an unrelated Effort entity.
- The extension case often elicited a duplicate task entity. The next experiment should let Sail choose a narrow operation and existing target before asking for the remaining field details. A host-managed checklist could also stop completed work from being repeated.

This is a small comparison of four complete workflows on one machine. Prompt syntax, response constraints, stopping rules and batching vary together. The results cannot isolate the effect of batch size. No dynamically restricted entity choices or separate planning pass were tested.

## Method

The experiment runs on an Apple M1 Pro with macOS 27.2.1 (26B131), using the default on-device Foundation Models model and default generation settings. It uses Sail's native Swift and Go document bridge with disposable local apps. It does not install generated apps. This tests schema design, not UI quality.

Each of three rounds runs all four methods on each case. The order rotates across cases and rounds. Calls run serially in fresh sessions, with no fixed seed. The same starting documents and requests are reused. The model sees keys and types, the request and any repair context. It never sees the expected answers. The benchmark defines those separately in [Benchmark.swift](../swift/Experiments/Benchmark.swift).

| Case | Starting point | Requested outcome |
|---|---|---|
| Create | Empty | Book with author text, published date and ordered status choices unread, reading, read |
| Extend | Sail Tasks template | Add integer effort to task and preserve everything else |
| Remove | Book with genre, Writer | Remove genre and Writer, keep Book |
| Mixed | Same library | Relabel genre to Category, add signed boolean to Book and born date to Writer |

All four methods share Sail's instructions and rela validator. They differ in response format and when the host commits a change to the temporary draft.

- **Structured batch** uses Sail's existing generated array of 1–16 edits. A failure returns the whole proposal and diagnostic for replacement.
- **Flat batch** asks for one pipe-delimited instruction per line. A syntax or validation error returns the full response and diagnostic for replacement.
- **One edit** generates one structured edit and a completion flag. Sail retains validated edits and includes them in the next prompt.
- **Small batch** generates one or two structured edits and a completion flag. Sail validates each in order, retaining the valid ones and returning diagnostics for failures.

Each method has a ceiling of seven calls and stops after three consecutive calls without progress. A valid batch finishes immediately. Incremental methods must signal completion without errors. A repeated edit that leaves the schema unchanged counts as no progress in an incremental run. No semantic answer checker intervenes during generation. A wrong but valid response can finish early.

## Scoring

Success requires completion and a matching schema after saving and reopening a fresh document. The comparison covers entity and field keys, types, enum options in order, required flags and existing labels, including the requested relabel. It ignores unspecified new display labels. Exact matches include those labels. Unexpected changes are additions, deletions or changes outside the requested keys in the reopened document. Invalid attempts rejected by rela are counted separately. Unfinished drafts are inspected for diagnosis only.

Elapsed time includes generation, validation and final document round-trip, excluding fixture setup and compilation. Correction calls follow a rejection. Other calls may be normal continuations. Output size counts UTF-8 bytes of flat responses or serialized structured edits with any completion flag. It is an approximation, not a token count.

## Reproduction

Run on a Mac with the on-device model available.

```sh
scripts/benchmark-design-assistant > trials.jsonl
python3 scripts/score-design-assistant.py < trials.jsonl > results.csv
```

The JSON lines include generated outputs, diagnostics and snapshots. The scorer checks for a full set of 48 trials. Default generation can vary across runs and OS releases.
