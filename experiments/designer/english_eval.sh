#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
python english_run.py "$E" 2>"$E/gold.err"
python english_run.py "$E" --confirm 2>"$E/confirm.err"
for step in 0 125 500 1250; do
    python english_run.py "$E" "$T/large/q35" "$step" 2>"$E/eval-$step.err"
    python english_run.py "$E" "$T/large/q35" "$step" --confirm 2>"$E/confirm-$step.err"
done
cat "$E"/eval-{0,125,500,1250}.jsonl >"$E/english_results.jsonl"
cat "$E"/confirm-{0,125,500,1250}.jsonl >"$E/english_confirm.jsonl"
python english_run.py "$E/english_results.jsonl"
python english_run.py "$E/english_confirm.jsonl" --confirm
