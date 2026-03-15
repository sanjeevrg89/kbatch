---
phase: 20
plan: 03
subsystem: coverage
tags: [equivalence-matrix, test-coverage, registry, cross-scheduler]
depends_on:
  requires: ["20-01", "20-02"]
  provides: ["equivalence-matrix-builder", "test-coverage-scanner", "register-all-coverage"]
  affects: ["20-04", "20-05"]
tech-stack:
  added: []
  patterns: ["grep-based-detection", "concept-derivation", "cross-scheduler-grouping"]
key-files:
  created:
    - pkg/hpcparser/coverage/equivalence.go
    - pkg/hpcparser/coverage/equivalence_test.go
    - pkg/hpcparser/coverage/testcoverage.go
    - pkg/hpcparser/coverage/testcoverage_test.go
  modified:
    - pkg/hpcparser/schedulers/register.go
decisions:
  - id: "20-03-01"
    decision: "Concept names derived from last MapsTo path segment (lowercase)"
    rationale: "Automatic, no manual mapping needed"
  - id: "20-03-02"
    decision: "Test coverage requires BOTH directive string AND field assertion"
    rationale: "Prevents false positives from incidental string matches"
  - id: "20-03-03"
    decision: "Equivalence matrix sorts by concept then MapsTo for stability"
    rationale: "Deterministic output when multiple concepts share same name"
metrics:
  duration: "4 min"
  completed: "2026-03-14"
---

# Phase 20 Plan 03: Equivalence Matrix and Test Coverage Summary

Cross-scheduler equivalence matrix builder groups directives by shared MapsTo field path; grep-based test coverage scanner detects directive+assertion presence; RegisterAllCoverage wires all 6 schedulers.

## What Was Built

### Equivalence Matrix Builder (equivalence.go)
- `BuildEquivalenceMatrix` takes Registry.All() output and groups DirectiveCoverage entries by MapsTo field
- `ConceptEntry` struct with Concept (derived name), MapsTo (field path), and Schedulers map (scheduler -> directive list)
- Concept names auto-derived from last MapsTo path segment (e.g. "JobSpec.Resources.Memory" -> "memory")
- Supports multiple directives per scheduler per concept (e.g. PBS -A and -P both mapping to Account)
- Skips unsupported directives with empty MapsTo
- Alphabetical sorting of both concepts and scheduler names

### Test Coverage Scanner (testcoverage.go)
- `ScanTestCoverage` walks test directories for *_test.go and testdata/ script files
- Dual-condition detection: directive string found AND field assertion found
- Case-insensitive directive matching with alias support
- Field assertion patterns: `.FieldName`, `FieldName:`, `"fieldname"`
- Returns copy of entries (original slice unchanged)

### RegisterAllCoverage (register.go)
- `RegisterAllCoverage` registers all 6 scheduler coverage reporters (slurm, pbs, lsf, gridengine, htcondor, loadleveler)
- `NewDefaultCoverageRegistry` convenience function for one-line setup
- Follows same pattern as RegisterAll (parsers) and RegisterAllGenerators

## Test Results

- 7 equivalence matrix tests: all pass
- 10 test coverage scanner tests: all pass
- 7 existing registry tests: all pass
- go vet clean on both packages

## Decisions Made

| ID | Decision | Rationale |
|----|----------|-----------|
| 20-03-01 | Concept names from last MapsTo segment | Automatic derivation, zero maintenance |
| 20-03-02 | Both directive + field assertion required | Prevents false positives |
| 20-03-03 | Sort by concept then MapsTo | Deterministic output for same-name concepts |

## Deviations from Plan

None -- plan executed exactly as written.

## Commits

| Hash | Description |
|------|-------------|
| 0efc98e | feat(20-03): add equivalence matrix builder for cross-scheduler coverage |
| 81b98d4 | feat(20-03): add test coverage scanner and RegisterAllCoverage |

## Next Phase Readiness

Plan 20-04 (CLI/report generation) can now use:
- `BuildEquivalenceMatrix` with `NewDefaultCoverageRegistry().All()` for cross-scheduler view
- `ScanTestCoverage` to populate Tested fields before report generation
- `NewDefaultCoverageRegistry()` for fully populated registry
