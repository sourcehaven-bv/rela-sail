#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
: "${E:?absolute output directory}" "${T:?absolute model cache directory}"
python english_data.py "$E" "$@"
python validate.py "$E" >"$E/validation.log" 2>"$E/validation.err"
python -u train.py --model "$T/large/q35" --train --data "$E/data" --adapter-path "$E/adapter" --num-layers 1 --mask-prompt --seed 42 --batch-size 4 --iters 1250 --learning-rate 0.0001 --steps-per-report 20 --steps-per-eval 125 --val-batches 4 --save-every 125 --max-seq-length 512 >"$E/train.log" 2>&1
bash english_eval.sh
