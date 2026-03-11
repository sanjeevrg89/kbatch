---
phase: 16
plan: 02
subsystem: hpcparser
tags: [slurm, error-recovery, source-tracking, diagnostics, detailed-parser]
depends_on:
  requires: ["16-01"]
  provides: ["Slurm DetailedParser implementation", "reference pattern for remaining 5 parsers"]
  affects: ["16-04"]
tech_stack:
  added: []
  patterns: ["error recovery with partial results", "opt-in source tracking", "coverage tracking", "cross-scheduler detection"]
key_files:
  created:
    - testdata/slurm/011-broken-values.sh
    - testdata/slurm/012-mixed-schedulers.sh
  modified:
    - pkg/hpcparser/schedulers/slurm/parser.go
    - pkg/hpcparser/schedulers/slurm/parser_test.go
decisions:
  - id: "16-02-01"
    decision: "Parse() delegates to ParseDetailed internally for DRY code"
    rationale: "Single implementation avoids drift between Parse and ParseDetailed"
  - id: "16-02-02"
    decision: "parseGPUDetailed returns error string instead of error interface"
    rationale: "Simpler integration with RecordError which takes a message string"
  - id: "16-02-03"
    decision: "Cross-scheduler prefixes exclude HTCondor (uses key=value, not comment prefix)"
    rationale: "HTCondor syntax is not comment-prefixed and would cause false positives"
metrics:
  duration: "~5 min"
  completed: "2026-03-10"
---

# Phase 16 Plan 02: Slurm ParseDetailed Implementation Summary

**Slurm parser implements DetailedParser with error recovery, opt-in source tracking, coverage tracking, cross-scheduler detection, and Parse() delegation.**

## What Was Done

### Task 1: Implement ParseDetailed on Slurm parser

Added `ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error)` to `slurmParser`, making it the reference implementation of the `DetailedParser` interface.

Key implementation details:
- **Error recovery**: Malformed directive values (e.g., `--nodes=abc`) produce error diagnostics with line/column/field/rawValue instead of being silently skipped. Parsing continues to extract all valid fields.
- **Source tracking**: When `WithSourceTracking()` option is passed, `FieldOrigin` map is populated with `SourceLoc` for every successfully parsed field. When not passed, `FieldOrigin` remains nil (zero allocation).
- **Column tracking**: Each directive gets precise column and endColumn positions in both `ir.Directive` and `SourceLoc`.
- **Cross-scheduler detection**: Lines matching `#PBS`, `#BSUB`, `#$`, `#@` produce Info-level diagnostics suggesting conversion to `#SBATCH`.
- **Coverage tracking**: Every field is recorded as `FieldSuccess`, `FieldFailed`, or `FieldDefault` in `ParseCoverage`.
- **Parse() delegation**: `Parse()` now delegates to `ParseDetailed()` internally and converts diagnostics back to `ErrorList` for backward compatibility.

### Task 2: Comprehensive tests

Added 7 new test functions plus a compile-time interface check:
- `TestParseDetailedErrorRecovery` - broken values produce partial JobSpec + error diagnostics
- `TestParseDetailedSourceTracking` - FieldOrigin populated with correct line/column
- `TestParseDetailedNoSourceTrackingOverhead` - FieldOrigin nil without option
- `TestParseDetailedCoverage` - FieldStatus tracks success/default/failed
- `TestParseDetailedCrossScheduler` - PBS/LSF directives detected with Info messages
- `TestParseDetailedPreservesParseContract` - Parse() and ParseDetailed() produce identical specs
- `TestParseDetailedColumnTracking` - column positions correct on directives

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Fixed pre-existing test referencing wrong field path**
- **Found during:** Task 1 verification
- **Issue:** `parser_test.go` referenced `spec.GpuCount` instead of `spec.Resources.GpuCount`
- **Fix:** Updated field references to correct path
- **Files modified:** `pkg/hpcparser/schedulers/slurm/parser_test.go`
- **Commit:** 4fdf2d7

## Decisions Made

| ID | Decision | Rationale |
|----|----------|-----------|
| 16-02-01 | Parse() delegates to ParseDetailed() | Single implementation avoids code drift |
| 16-02-02 | parseGPUDetailed returns error string | Simpler integration with RecordError |
| 16-02-03 | Cross-scheduler prefixes exclude HTCondor | HTCondor uses key=value, not comment prefix |

## Commits

| Hash | Message |
|------|---------|
| 4fdf2d7 | feat(16-02): implement ParseDetailed on Slurm parser with error recovery and source tracking |
| 47abce9 | test(16-02): comprehensive tests for Slurm ParseDetailed |

## Next Phase Readiness

Plan 16-04 (remaining 5 scheduler parsers) can now replicate the exact pattern established here. The reference implementation covers:
- `parseDirectiveDetailed()` pattern for error recovery
- `applyMappingDetailed()` pattern for field recording
- Source tracking opt-in via nil FieldOrigin check
- Cross-scheduler detection via prefix map
- Coverage tracking via RecordSuccess/RecordError/RecordDefault
- Parse() delegation to ParseDetailed() for DRY code
