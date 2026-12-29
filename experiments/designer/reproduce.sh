#!/bin/bash
# Run in a new scratch directory from the Sail root with the Python environment activated.
set -euo pipefail
root=${1:?pass an absolute scratch directory}
[[ "$root" = /* && ! -e "$root" ]] || { echo "Choose a new absolute path" >&2; exit 1; }
mkdir -p "$root/large"
src=experiments/designer
export HF_HUB_DISABLE_TELEMETRY=1
hf download mlx-community/Qwen3.5-0.8B-4bit --revision da28692b5f139cb0ec58a356b437486b7dac7462 --local-dir "$root/q35"
hf download mlx-community/Qwen3.5-2B-4bit --revision 674aaa7240b91e8012fcad5d791b7dfe5ba90207 --local-dir "$root/large/q35"
go build -tags sqlite -o "$root/validate" "./$src"
cp "$root/validate" "$root/large/validate"
python "$src/data.py" "$root"
python "$src/validate.py" "$root" 2>"$root/validation.err"
python "$src/data.py" "$root/large"
cmp "$root/pairs.jsonl" "$root/large/pairs.jsonl"
swiftc -parse-as-library "$src/apple.swift" -o "$root/apple"
python "$src/run.py" "$root" apple 2>"$root/apple.err"
scripts/benchmark-design-wizard routed >"$root/wizard.jsonl" 2>"$root/wizard.err"
bash "$src/guide.sh" "$root" 2>"$root/guide.log"
for dir in "$root" "$root/large"; do
    bash "$src/train.sh" "$dir"
    python "$src/run.py" "$dir" base tuned routed 2>"$dir/mlx.err"
done
python "$src/report.py" "$root" "$root/results.jsonl"
