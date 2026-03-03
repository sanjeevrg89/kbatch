#!/bin/bash
# fuzz-ci.sh - Run short fuzzing for CI (30s per target)
# Used in CI pipeline for quick regression detection

set -e

echo "Running CI fuzzing (30s per target)..."

FUZZ_TIME=30s
FAILED=0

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

    # Run fuzz test, capture exit code but don't fail immediately
    # The || true allows the script to continue even if a target fails
    if go test -fuzz="$target" -fuzztime="$FUZZ_TIME" ./pkg/hpcparser/parser/... 2>&1; then
        echo "✓ $target passed"
    else
        echo "✗ $target failed or found issues"
        FAILED=1
    fi
done

echo ""
echo "========================================"
if [ $FAILED -eq 0 ]; then
    echo "CI fuzzing complete - all targets passed"
    exit 0
else
    echo "CI fuzzing complete - some targets found issues"
    exit 1
fi
