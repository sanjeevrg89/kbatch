---
phase: 21-ir-foundation-types
plan: 01
subsystem: parser-ir
tags: [go, ast, array-jobs, dependency-graph, ir-types, omitempty]

requires:
  - phase: 17-resource-constraint-parsing
    provides: ConstraintExpr AST pattern (pointer field, omitempty, String() method)
provides:
  - ArraySpec type with Expand(), Count(), Validate(), String() methods
  - DependencyExpr AST with 9 dependency types and AND/OR/NOT operators
  - JobSpec fields array_spec and dependency_expr (pointer, omitempty)
affects: [21-02, 21-03, slurm-array-parser, pbs-array-parser, lsf-dependency-parser]

tech-stack:
  added: []
  patterns:
    - "AST leaf/interior pattern: leaf has Type+Targets, interior has Op+Children"
    - "Safety limit pattern: maxExpandSize=100K prevents unbounded allocation"
    - "Validate() returns []string warnings instead of errors for non-fatal issues"

key-files:
  created:
    - pkg/hpcparser/ir/array.go
    - pkg/hpcparser/ir/dependency.go
  modified:
    - pkg/hpcparser/ir/types.go
    - pkg/hpcparser/ir/types_test.go

key-decisions:
  - "ArrayRange.Start and ArrayRange.End always serialized (no omitempty) for unambiguous JSON"
  - "DependencyExpr uses string-typed Op/Type constants for JSON readability over iota"
  - "100K safety limit on Expand() prevents accidental OOM from large array specs"
  - "Validate() returns warnings not errors -- oversized arrays are valid, just worth noting"

patterns-established:
  - "IR AST pattern: Op empty = leaf, Op set = interior node"
  - "Safety limit pattern: Count() first, then Expand() only if safe"

duration: 3min
completed: 2026-03-16
---

# Phase 21 Plan 01: IR Foundation Types Summary

**ArraySpec and DependencyExpr AST types with expansion, counting, validation, and serialization on JobSpec**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-16T17:58:11Z
- **Completed:** 2026-03-16T18:01:00Z
- **Tasks:** 2
- **Files modified:** 4

## Accomplishments
- ArraySpec type supporting multi-range array jobs with step and throttle
- DependencyExpr AST covering all 9 Slurm/PBS/LSF dependency types with boolean operators
- Safe expansion with 100K limit and arithmetic-only Count()
- Comprehensive table-driven tests (7 test functions, 38+ sub-tests)

## Task Commits

Each task was committed atomically:

1. **Task 1: Create ArraySpec and DependencyExpr IR types** - `ae95db5` (feat)
2. **Task 2: Add new fields to JobSpec and update omitempty tests** - `dd5a647` (feat)

## Files Created/Modified
- `pkg/hpcparser/ir/array.go` - ArraySpec, ArrayRange with Expand, Count, Validate, String
- `pkg/hpcparser/ir/dependency.go` - DependencyExpr AST with 9 types and AND/OR/NOT
- `pkg/hpcparser/ir/types.go` - Added *ArraySpec and *DependencyExpr pointer fields to JobSpec
- `pkg/hpcparser/ir/types_test.go` - 7 new test functions covering all new types and methods

## Decisions Made
- ArrayRange.Start/End always serialized (no omitempty) to avoid ambiguity with zero indices
- DependencyExpr uses string constants for Op and Type for human-readable JSON output
- 100K hard limit on Expand() prevents unbounded memory allocation
- Validate() returns warning strings, not errors, since oversized arrays are valid

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- ArraySpec and DependencyExpr ready for parser integration in plans 21-02 and 21-03
- Pattern follows existing ConstraintExpr approach (pointer field, omitempty, nil = absent)
- No blockers

---
*Phase: 21-ir-foundation-types*
*Completed: 2026-03-16*
