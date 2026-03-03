#!/bin/bash
# fuzz-nightly.sh - Run extended fuzzing for nightly builds (10min per target)
# Used in nightly CI for thorough testing

set -e

echo "Running nightly fuzzing (10min per target)..."

FUZZ_TIME=10m
FAILED=0
CRASH_DIR="${CRASH_DIR:-./fuzz-crashes}"

# Create crash output directory
mkdir -p "$CRASH_DIR"

# List of all fuzz targets
TARGETS=(
    "FuzzParseSlurm"
    "FuzzParsePBS"
    "FuzzParseLSF"
    "FuzzParseGridEngine"
    "FuzzParseHTCondor"
    "FuzzParseLoadLeveler"
    "FuzzParseWithDetection"
)

for target in "${TARGETS[@]}"; do
    echo ""
    echo "========================================"
    echo "Fuzzing $target for ${FUZZ_TIME}..."
    echo "========================================"
    echo "Start time: $(date -u +"%Y-%m-%dT%H:%M:%SZ")"

    # Run fuzz test with crasher output to file
    CRASH_FILE="$CRASH_DIR/${target}_crashers.txt"

    start_time=$(date +%s)

    if go test -fuzz="$target" -fuzztime="$FUZZ_TIME" ./pkg/hpcparser/parser/... > "$CRASH_FILE" 2>&1; then
        end_time=$(date +%s)
        duration=$((end_time - start_time))
        echo "✓ $target passed (${duration}s)"
        rm -f "$CRASH_FILE"
    else
        end_time=$(date +%s)
        duration=$((end_time - start_time))
        echo "✗ $target failed or found crashers (${duration}s)"
        echo "Crash output saved to: $CRASH_FILE"
        FAILED=1
    fi
done

echo ""
echo "========================================"
echo "Nightly fuzzing summary"
echo "========================================"
echo "End time: $(date -u +"%Y-%m-%dT%H:%M:%SZ")"

if [ $FAILED -eq 0 ]; then
    echo "All fuzz targets passed - no issues found"
    exit 0
else
    echo "Some fuzz targets found issues"
    echo "Crash files location: $CRASH_DIR"
    ls -la "$CRASH_DIR" 2>/dev/null || true
    exit 1
fi
