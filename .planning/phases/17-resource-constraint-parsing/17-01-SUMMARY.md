---
phase: 17-resource-constraint-parsing
plan: 01
subsystem: parser
tags: [ir, ast, constraint, pbs, lsf, slurm, omitempty]

# Dependency graph
requires:
  - phase: 16-source-location-error-recovery
    provides: IR types foundation (SourceLoc, Directive, JobSpec)
provides:
  - ConstraintExpr AST types for Slurm constraint parsing
  - Chunk/Placement types for PBS heterogeneous resources
  - ResourceRequirement/RusageEntry types for LSF -R strings
  - JobSpec fields for structured constraint representation
affects: [17-02 slurm constraint parser, 17-03 PBS chunk parser, 17-04 LSF resource parser, 17-05 integration]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "AST node pattern: Op+Children for interior, Feature for leaf"
    - "Pointer/nil-slice fields for optional omitempty serialization"

key-files:
  created:
    - pkg/hpcparser/ir/constraint.go
    - pkg/hpcparser/ir/chunk.go
    - pkg/hpcparser/ir/resource_requirement.go
    - pkg/hpcparser/ir/types_test.go
  modified:
    - pkg/hpcparser/ir/types.go

key-decisions:
  - "ConstraintExpr uses string-typed ConstraintOp constants, not iota, for JSON readability"
  - "FlatFeatures() returns ([]string, bool) for backward-compat flat feature detection"
  - "itoa helper avoids strconv import for minimal dependency footprint"

patterns-established:
  - "AST node pattern: ConstraintExpr with Op/Feature/Children for tree representation"
  - "Pointer fields (*Type) for optional single structs, nil slices for optional lists"

# Metrics
duration: 2min
completed: 2026-03-11
---

# Phase 17 Plan 01: IR Type Definitions Summary

**ConstraintExpr AST, Chunk/Placement, and ResourceRequirement IR types with omitempty JobSpec fields**

## Performance

- **Duration:** 2 min
- **Started:** 2026-03-11T18:46:23Z
- **Completed:** 2026-03-11T18:48:11Z
- **Tasks:** 2
- **Files modified:** 5

## Accomplishments
- ConstraintExpr AST with And/Or/MatchOr operators, FlatFeatures(), and String() methods
- Chunk and Placement types for PBS heterogeneous resource chunks
- ResourceRequirement and RusageEntry types for LSF -R resource strings
- Four new omitempty fields on JobSpec with test proving correct serialization

## Task Commits

Each task was committed atomically:

1. **Task 1: Create constraint, chunk, and resource requirement IR types** - `cb2dde7` (feat)
2. **Task 2: Add new fields to JobSpec** - `9466f22` (feat)

## Files Created/Modified
- `pkg/hpcparser/ir/constraint.go` - ConstraintExpr AST with FlatFeatures() and String() methods
- `pkg/hpcparser/ir/chunk.go` - Chunk and Placement types for PBS resources
- `pkg/hpcparser/ir/resource_requirement.go` - ResourceRequirement and RusageEntry for LSF -R
- `pkg/hpcparser/ir/types.go` - Four new pointer/slice fields on JobSpec
- `pkg/hpcparser/ir/types_test.go` - Omitempty verification, FlatFeatures, and String tests

## Decisions Made
- Used string-typed ConstraintOp constants ("&", "|", "match_or") instead of iota for JSON readability
- FlatFeatures() returns ([]string, bool) tuple pattern for safe backward-compat detection
- Custom itoa helper instead of strconv import to keep ir package dependency-minimal

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- All IR types defined and compiled -- ready for constraint parsers in plans 17-02 through 17-04
- JobSpec fields accessible via pointer types for nil-safe population
- No blockers

---
*Phase: 17-resource-constraint-parsing*
*Completed: 2026-03-11*
