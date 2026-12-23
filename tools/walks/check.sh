#!/usr/bin/env bash
set -euo pipefail
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
cd "$(dirname "$0")/../.."
export SAIL="$PWD"
export BIN_DIR="$(mktemp -d)"
trap 'rm -rf "$BIN_DIR"' EXIT
hy=$(cd "${1:?Halyard checkout required}" && pwd)
export MODE=${2:-short} SERVER=${3:-pinned} DAY=${DAY:-$(($(date +%s)/86400))}
[[ $MODE == short || $MODE == full ]] && [[ $SERVER == pinned || $SERVER == main ]] || exit 2
out=${4:?Output directory required}
mkdir "$out"
export RESULTS=$(cd "$out" && pwd)
exec > >(tee "$RESULTS/run.log") 2>&1
cat > "$RESULTS/REPRO.md" <<END
In a fresh Sail checkout at $(git rev-parse HEAD), with Go and Python 3 installed,
run the following commands. Use a new output directory for each run.

    git clone https://github.com/vloothuis-lieuwes/halyard ../walk-driver
    git -C ../walk-driver checkout $(git -C "$hy" rev-parse HEAD)
    DAY=$DAY bash tools/walks/check.sh ../walk-driver $MODE $SERVER ../walk-output

See tools/walks/README.md for the expected mutation failures.
END
cat "$RESULTS/REPRO.md"
(
  cd "$hy/go"
  go build -buildvcs=false -o "$BIN_DIR/halyard" ./cmd/halyard
  go build -buildvcs=false -o "$BIN_DIR/bench" "$SAIL/tools/walks/testdata/bench.go"
)
if [[ $SERVER == main ]]; then
  cp go.mod go.sum "$BIN_DIR/"
  go mod edit -modfile="$BIN_DIR/go.mod" -replace="github.com/vloothuis-lieuwes/halyard/go=$hy/go"
fi
cd "$RESULTS"
for phase in build roles lifecycle run walk guided; do
  python3 -u "$SAIL/tools/walks/$phase.py"
done
