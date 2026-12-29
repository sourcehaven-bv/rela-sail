# Small models for Sail schema edits

## Pilot on 30 December 2026

[Requests](../experiments/designer/cases.py) · [Per-case outputs](../experiments/designer/results.jsonl) · [Reproduction instructions](../experiments/designer/README.md)

**Use the 2B line model for the next experiment. Keep review and the guided editor in Sail.** The line adapter made 17 correct proposals in 32 requests. Its seven valid but wrong proposals included reversing a relationship and switching the Markdown body on when asked to turn it off. A second greedy pass with the same weights reproduced all 32 answers. That checks repeatability on this machine, with one training seed.

| Approach | Familiar /6 | Template-like /12 | Conversational /14 | Correct /32 | Valid but wrong | Rejected by builder | Outside grammar |
|---|---:|---:|---:|---:|---:|---:|---:|
| Apple direct lines | 0 | 0 | 0 | 0 | 3 | 4 | 25 |
| Apple direct JSON | 0 | 0 | 0 | 0 | 0 | 0 | 32 |
| 0.8B base lines | 0 | 0 | 0 | 0 | 0 | 1 | 31 |
| 0.8B base JSON | 0 | 0 | 0 | 0 | 0 | 0 | 32 |
| 0.8B tuned lines | 1 | 4 | 2 | 7 | 4 | 3 | 18 |
| 0.8B tuned JSON | 1 | 5 | 0 | 6 | 4 | 5 | 17 |
| 2B base lines | 0 | 0 | 0 | 0 | 2 | 3 | 27 |
| 2B base JSON | 0 | 0 | 0 | 0 | 0 | 0 | 32 |
| **2B tuned lines** | **3** | **9** | **5** | **17** | 7 | 2 | 6 |
| 2B tuned JSON | 2 | 6 | 1 | 9 | 12 | 5 | 6 |

The tuned 2B line model emitted 382 tokens across the 32 cases, compared with 477 for JSON. Median generation times were 0.279 and 0.306 seconds. The line format had the same number of grammar failures as JSON. It made fewer valid but incorrect proposals. Stripping Markdown fences alone recovered zero exact results across all direct runs.

**Agreement did not guarantee correctness.** In an exploratory replay, both 2B adapters returned the same valid operations on 11 requests. Seven were correct and four wrong. Both reversed the link from roman to auteur, for example. The 0.8B adapters agreed on just four valid proposals, all correct. These are correlated models and the test does not measure three independently trained models.

## Guided editing

Sail’s Apple assistant in automatic mode got 11/32 correct, including 6/6 familiar, 2/12 template-like and 3/14 conversational requests. Eight proposals were wrong. Thirteen requests produced no proposal, including all three intentional no-change cases. Those were safe outcomes, although the assistant reported a failure instead of explicitly confirming no edits. Asking for a required receipt produced an optional file. A Dutch removal was blocked because the assistant did not recognize the removal intent. The direct Apple prompt scores therefore give little indication of how well the actual assistant works.

In the separate three-round wizard replay, 17/18 reopened documents matched. One had an extra writer.date field. On the six familiar field edits, splitting requests by named targets moved the 2B line model from 3/6 to 4/6. The 2B JSON variant stayed at 2/6. Both 0.8B variants went from 1/6 to 2/6.

For the next trial, let Sail supply the legal entities, field keys and directions as choices. Train the model to select from those choices, with explicit ways to request clarification or leave a field unchanged. Include everyday Dutch phrasing, negation, plural keys and mixed operations. Evaluate on new cases before considering product integration.

## What counts as a working proposal

Each direct request supplied the existing schema, a short operation grammar and a worked example. One version used compact JSON arrays and the other used a line per operation. Both express the same edits. For example, the following proposals create the same application.

```text
entity|album
field|album|cover|image|required
field|album|released|date
```

```json
[["entity","album"],["field","album","cover","image","required"],["field","album","released","date"]]
```

We parsed the answer, applied it to an in-memory description of the starting schema and used Sail’s Go builder to create and open a temporary Rela document. A correct answer had to match the requested operations, keys, types, required flags, labels and link direction and quantity. Independent relabels may move relative to other edits. Entity and field creation order matters for home and form layout. Extra edits fail. The comparison covers the requested operations, excluding implicit display names for new fields and reverse link labels.

A syntax failure includes an operation outside the specified grammar. A rejected plan parsed but failed the Sail or Rela checks. A wrong plan passed those checks and would still have given the user something different. These are the most consequential mistakes for a designer. For instance, the small line model preserved a requested label but silently changed the new key `pages` to `page`. The small JSON model gave each painting many galleries when the request specified one.

## Cases and controls

- Cases 1–6 reuse the requests from the [mixed-edit experiment](apple-designer-mixed.md). The direct and Guide tests use abbreviated starting schemas, including a string for task status. The historical wizard harness uses the original Tasks and Library documents.
- Cases 7–18 use held-out names and familiar phrasing. Cases 19–32 use conversational requests. English and Dutch are mixed. The new cases cover creating schemas, editing fields, relationships, files, required flags, body settings, removals and leaving data unchanged. None of the 32 complete requests occurs in training or validation.
- For direct generation, Apple Foundation Models and both Qwen checkpoints received the same task and serialization example. Each got a single greedy response capped at 128 tokens. Tokenizers differ. Some verbose answers reached the cap. A separate diagnostic removes Markdown fences. The Qwen runs disable thinking.
- The six field-edit requests also have a Qwen follow-up that splits clauses and narrows the supplied schema to explicitly mentioned owners. It is a small routing experiment. Sail’s full wizard uses more specialized prompts, structured generation and retries.
- The actual Apple assistant ran once per request with automatic targeting. This measures the whole product, including its feature limits. The AI path has no controls for setting required flags or toggling the body. The separate historical wizard ran three times per request with a reopened schema comparison.

## Training

The [0.8B](https://huggingface.co/mlx-community/Qwen3.5-0.8B-4bit) and [2B](https://huggingface.co/mlx-community/Qwen3.5-2B-4bit) checkpoints are 4-bit MLX versions of Qwen3.5. Weight files occupied roughly 597 MiB and 1.7 GiB. No user documents were used.

We generated 5,000 training pairs and 200 validation pairs with a fixed seed. All 5,200 reference plans built and opened in Rela. That verifies structural validity. The examples use templates and some combinations are linguistically unnatural. Each adapter used 120 steps of four examples, or 480 examples from the pool. Training used rank 8, scale 20, learning rate 0.0001 and masked prompt loss. Only two validation batches were sampled per evaluation. Validation loss on templates is a poor proxy for conversational accuracy.

The first 0.8B attempt trained eight layers and caused high memory pressure on the 32 GB M1 Pro. We stopped it after ten steps and discarded that run. All reported adapters started from the original weights and trained only the final layer, with the frozen prefix running in evaluation mode. The results describe this limited training budget. More diverse examples, training additional layers or a different model could change them. Some jobs overlapped on the Mac. Recorded timings are diagnostic and exclude document validation for direct calls.
