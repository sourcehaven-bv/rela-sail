# English-only tuning for Sail

**Keep the guided editor and the review step.** The strongest combined score was 40 of 72 requests. Sail could open 11 more proposals that changed the wrong thing or missed part of the request. Even agreement among checkpoints let five wrong proposals through.

## What changed

Both runs start from the same unadapted Qwen3.5 2B four-bit model. Each learns the same 5,000 English requests and reference plans, with 200 separate synthetic validation examples. The second run varies the order of existing entities, sometimes starts them without fields and changes sentence punctuation. The requests come from templates. Some phrasing is awkward. No user documents or previous adapters enter either run.

The [initial 48 requests](../experiments/designer/english_cases.tsv) exposed a weakness when an entity had no fields. We used that observation to design the second run. The [additional 24 requests](../experiments/designer/english_confirm.tsv) were written before evaluating the revised approach. Each set covers creation, adding fields, editing existing definitions, relationships, instructions to preserve things and mixed edits in equal numbers. All three pools use distinct entity names. The new set is small and hand-authored. Treat the three extra correct answers at 1,250 steps as preliminary evidence.

| Training inputs | Steps | Initial /48 | Fresh /24 | Valid but wrong /72 | Rejected by Sail /72 | Syntax failure /72 |
|---|---:|---:|---:|---:|---:|---:|
| Untuned | 0 | 1 | 1 | 3 | 9 | 58 |
| Original | 125 | 26 | 13 | 13 | 10 | 10 |
| Original | 500 | 18 | 9 | 25 | 7 | 13 |
| Original | 1,250 | 23 | 13 | 10 | 13 | 13 |
| Varied | 125 | 24 | 14 | 22 | 6 | 6 |
| Varied | 500 | 18 | 9 | 21 | 12 | 12 |
| Varied | 1,250 | 24 | 16 | 11 | 9 | 12 |

For the final varied checkpoint, the fresh errors that passed validation were concrete. It used the key `expiration` for `expires`, shortened `itinerary` to `it`, skipped a requested removal, and added a date without relabeling the phone field. On the first set, just one of eight mixed requests was exact. The original 125-step model proposed four unexpected removals or body deactivations across both sets, counting parseable proposals even if Sail rejected them. The final varied model had zero such flags but still enabled a body that should have been disabled.

## What agreement buys

Requiring two of three checkpoints from the varied run to produce the same valid plan gives 36 correct, five incorrect and 31 abstentions. On the fresh set alone that is 13 correct, two wrong and nine abstentions. The original run gives 31 correct, five incorrect and 36 abstentions overall. This exploratory comparison uses correlated checkpoints. Repeating greedy inference with identical weights would provide little independent evidence.

The next experiment should test selecting the target and operation separately, then copying exact keys into constrained fields. Show the resulting diff before applying any proposal, especially for compound requests.

## Reproduction and limits

Follow the [experiment instructions](../experiments/designer/README.md#english-only-follow-up). Both runs use one seed (42), one epoch, batch size four, learning rate 0.0001 and a final-block LoRA adapter. Greedy generation with thinking disabled is capped at 128 tokens. Median generation for the final varied model on this M1 Pro was about 0.24 seconds on each set, excluding model loading and builder validation.

The grammar covers adding entities and typed fields, required flags on new fields, labels, removal of fields, body toggles, directed links and no change. It excludes most advanced configuration options. All gold plans and parseable proposals go through Sail's disposable document builder. Exact scoring preserves operation and field order except for independent label changes. It may penalize alternative valid designs. These scores apply only to this English task and cannot establish an English advantage over the earlier multilingual pilot, which used different cases and training budgets.
