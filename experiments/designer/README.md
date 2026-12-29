# Sail schema model pilot

This experiment compares two local Qwen3.5 models with the on-device Apple model on a Mac. See the [findings](../../docs/apple-designer-tuning.md), [fixed requests and reference plans](cases.py) and [individual results](results.jsonl). No model, generated document or adapter is bundled with Sail.

## Run locally

Use an Apple Silicon Mac with Apple Intelligence available, Xcode, Go, and uv. Start at the repository root with the usual Sail web assets built. The script downloads the two pinned MLX checkpoints from Hugging Face and trains four small adapters. Leave several GB free for the weights and scratch space. It runs one job at a time.

```sh
uv venv --python 3.12 swift/.build/tune-env
source swift/.build/tune-env/bin/activate
uv pip install mlx-lm==0.32.2 mlx==0.33.0 transformers==5.27.1
python -m unittest discover experiments/designer
bash experiments/designer/reproduce.sh "$PWD/swift/.build/designer-repeat"
```

The output path must be new. Look for `results.jsonl` in that directory. The validation log can be large because each case opens a fresh project. The scripts use synthetic data only. Model answers never supply paths or code. Apple model availability and behavior vary by OS and device. An exact numerical replay is unlikely.

## Files

- `data.py` generates paired English and Dutch examples and renders the same operations in both formats. The JSON form is an array of arrays. The line form has no escaping and excludes pipe characters and embedded line breaks in labels.
- `validate.py` parses the restricted operation language. `main.go` passes the existing synthetic schema plus edits through Sail's actual builder. Rela creates and opens a disposable document for each accepted plan.
- `train.sh` uses identical hyperparameters for both serializations. `train.py` keeps the frozen recurrent prefix in evaluation mode to use MLX's fused inference kernel. Only the final attention block is adapted. This wrapper depends on the pinned MLX LM implementation.
- `run.py` measures direct generation and a separate clause routing experiment. Its router is only for the six field-edit requests. It keeps explicitly named entities and splits clauses when each names a target.
- `apple.swift` asks the Apple model for plain text. `guide.swift` exercises the actual Sail assistant in automatic mode, including its validation loop. The existing routed experiment runs separately on its original documents.
- `report.py` merges logs, including parse failures, unrequested changes, timings and a diagnostic that strips wrapping Markdown fences. The raw prompt and reference plan for an output are given by its 1-based case number in `cases.py`. Routed wizard results use the original scenario names.
