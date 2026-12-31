#!/bin/bash
set -eu
root=$1
for fmt in lines json; do
    python -u experiments/designer/train.py --model "$root/q35" --train --data "$root/$fmt" --adapter-path "$root/$fmt/adapter" \
      --num-layers 1 --mask-prompt --seed 42 --batch-size 4 --iters 120 --learning-rate 0.0001 \
      --steps-per-report 10 --steps-per-eval 60 --val-batches 2 --save-every 60 --max-seq-length 512 \
      >"$root/$fmt.log" 2>&1
done
