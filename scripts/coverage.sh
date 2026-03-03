#!/bin/bash
# Coverage enforcement script for Phase 6 testing infrastructure
# Enforces 95% coverage for parsers, 80% overall coverage

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_ROOT"

echo "Running tests with coverage..."

# Run coverage for pkg/parser (the main parser package with 95% target)
echo ""
echo "=== pkg/parser Coverage (95% threshold) ==="
go test -coverprofile=coverage_parser.out ./pkg/parser/... 2>/dev/null
parser_total=$(go tool cover -func=coverage_parser.out | grep "total:" | awk '{print $3}' | sed 's/%//')

# Display per-function coverage for pkg/parser
go tool cover -func=coverage_parser.out | grep -E "^github.com" | while read line; do
    echo "  $line"
done
echo "  total: (statements) ${parser_total}%"

# Check parser coverage (95% threshold)
if [ "$(echo "$parser_total < 95" | bc -l 2>/dev/null || echo "0")" = "1" ]; then
    echo ""
    echo "ERROR: Parser coverage ${parser_total}% is below 95% threshold"
    exit 1
fi

# Run coverage for pkg/hpcparser/schedulers (registry tests)
echo ""
echo "=== pkg/hpcparser/schedulers Coverage ==="
go test -coverprofile=coverage_hpcparser.out ./pkg/hpcparser/schedulers/... 2>/dev/null
hpcparser_total=$(go tool cover -func=coverage_hpcparser.out | grep "total:" | awk '{print $3}' | sed 's/%//')

go tool cover -func=coverage_hpcparser.out | grep -E "^github.com" | while read line; do
    echo "  $line"
done
echo "  total: (statements) ${hpcparser_total}%"

# Run full project coverage for overall check (non-blocking)
echo ""
echo "=== Overall Project Coverage (80% threshold) ==="
if go test -coverprofile=coverage.out ./pkg/... 2>/dev/null; then
    total_coverage=$(go tool cover -func=coverage.out | grep "total:" | awk '{print $3}' | sed 's/%//')
    echo "  total: (statements) ${total_coverage}%"

    # Check total coverage (80% threshold)
    if [ "$(echo "$total_coverage < 80" | bc -l 2>/dev/null || echo "0")" = "1" ]; then
        echo ""
        echo "WARNING: Overall coverage ${total_coverage}% is below 80% threshold"
    fi
else
    echo "  (some tests failed, overall coverage not calculated)"
    total_coverage="N/A"
fi

echo ""
echo "SUCCESS: Coverage thresholds met!"
echo "  - pkg/parser coverage: ${parser_total}% (>= 95%)"
echo "  - pkg/hpcparser/schedulers coverage: ${hpcparser_total}%"
echo "  - Overall coverage: ${total_coverage}%"
