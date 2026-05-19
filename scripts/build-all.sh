#!/usr/bin/env bash
# Build cctool and every example, dumping all intermediate artifacts
# (original source, cctool-rewritten source, assembly, binary, runtime
# output) under out/<example-name>/.
#
# Usage:  ./scripts/build-all.sh

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

OUT="$ROOT/out"
rm -rf "$OUT"
mkdir -p "$OUT"

echo ">> building cctool"
go build -o "$ROOT/cctool" ./cmd/cctool

EXAMPLES=(basic sideeffect strings multi excited generator prep)
IMPORT_PREFIX="github.com/tesso57/lt-shift-reset-go/examples"

for ex in "${EXAMPLES[@]}"; do
    EXOUT="$OUT/$ex"
    mkdir -p "$EXOUT"
    echo ">> $ex"

    # 1. original source
    cp "examples/$ex/main.go" "$EXOUT/01-source.go"

    # 2. cctool-rewritten source (via CCTOOL_DUMP into a temp dir,
    #    then copied into the per-example output dir)
    DUMP_TMP="$(mktemp -d "${TMPDIR:-/tmp}/cctool-dump-XXXXXX")"
    CCTOOL_DUMP="$DUMP_TMP" \
        go build -a \
            -toolexec="$ROOT/cctool" \
            -o "$EXOUT/04-bin" \
            "./examples/$ex"
    REWRITTEN="$DUMP_TMP/$IMPORT_PREFIX/$ex/main.go"
    if [ -f "$REWRITTEN" ]; then
        cp "$REWRITTEN" "$EXOUT/02-rewritten.go"
    else
        echo "   (warning: no rewritten file produced for $ex)"
    fi
    rm -rf "$DUMP_TMP"

    # 3. assembly for the main package (cctool still in the loop so
    #    we get assembly for the rewritten code)
    go build -a \
        -toolexec="$ROOT/cctool" \
        -gcflags='-S -l' \
        -o /dev/null \
        "./examples/$ex" \
        > "$EXOUT/03-asm.txt" 2>&1 || true

    # 4. bin already produced above

    # 5. run output
    "$EXOUT/04-bin" > "$EXOUT/05-output.txt" 2>&1 || true
done

echo
echo "all done. tree of out/:"
find "$OUT" -maxdepth 2 -mindepth 1 -type d
echo
echo "to peek a single example:"
echo "  ls out/basic/"
