---
phase: 23-dependency-graph-parsing-generation
plan: 04
subsystem: hpcparser
tags: [lsf, dependency-graph, ir, DependencyExpr, serialization, round-trip]

# Dependency graph
requires:
  - phase: 23-01
    provides: ParseLSFDependency recursive descent parser
  - phase: 23-02
    provides: LSFDependencyCondition() in ir/deptype_map.go

provides:
  - LSF parser wires DependencyExpr from -w directives (AND-accumulates multiple lines)
  - LSF generator serializes DependencyExpr to -w using done/exit/ended/started conditions
  - serializeLSFDep() and lsfConditionFromLeaf() in generator.go
  - 35+ tests covering integration parse, serialization table-driven, round-trip, accumulation, generator preference

affects:
  - phase 24 (SGE wiring, same pattern)
  - phase 25 (WASM build)

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "LSF -w serialization: AND joins with ' && ' wrapping OR children in parens; OR with ' || '; NOT with '!(...)'"
    - "DependencyExpr preference in generator: spec.DependencyExpr takes priority over raw spec.Dependencies slice"
    - "AND-accumulation: multiple -w lines produce AND(first, second) node"

key-files:
  created:
    - pkg/hpcparser/schedulers/lsf/dependency_test.go
  modified:
    - pkg/hpcparser/schedulers/lsf/parser.go
    - pkg/hpcparser/schedulers/lsf/generator.go

key-decisions:
  - "serializeLSFDep wraps OR children inside AND in parens to preserve operator precedence on round-trip"
  - "exit(job, N) form used only when ExitCode != 0; bare exit(job) used otherwise"
  - "Unknown DependencyType falls back to Raw field if set, then type string"

patterns-established:
  - "LSF serializer pattern: same DependencyExpr preference structure as Slurm/PBS generators"
  - "Leaf serialization via lsfConditionFromLeaf() delegates type lookup to ir.LSFDependencyCondition()"

# Metrics
duration: 8min
completed: 2026-03-17
---

# Phase 23 Plan 04: LSF Parser/Generator Dependency Wiring Summary

**LSF -w DependencyExpr wired end-to-end: parser populates structured AST, generator serializes done/exit/ended/started conditions with AND/OR/NOT precedence**

## Performance

- **Duration:** 8 min
- **Started:** 2026-03-17T14:13:00Z
- **Completed:** 2026-03-17T14:21:00Z
- **Tasks:** 1
- **Files modified:** 3

## Accomplishments
- Parser wires `ParseLSFDependency()` into the `Dependencies` case, AND-accumulating multiple `-w` lines into `spec.DependencyExpr`
- Generator prefers `DependencyExpr` over raw `Dependencies` slice; added `serializeLSFDep()` with full AND/OR/NOT/leaf handling
- `lsfConditionFromLeaf()` uses `ir.LSFDependencyCondition()` for type-to-condname mapping, falling back to Raw on unknown types
- 35 tests: integration parse, serialization table-driven (11 cases), round-trip (9 cases), accumulation, and generator preference

## Task Commits

Each task was committed atomically:

1. **Task 1: LSF parser wiring + generator serialization** - `c737d7b` (feat)

**Plan metadata:** _(pending docs commit)_

## Files Created/Modified
- `pkg/hpcparser/schedulers/lsf/parser.go` - Added DependencyExpr wiring in Dependencies case
- `pkg/hpcparser/schedulers/lsf/generator.go` - Added DependencyExpr preference block + serializeLSFDep() + lsfConditionFromLeaf()
- `pkg/hpcparser/schedulers/lsf/dependency_test.go` - New file: all dependency test suites

## Decisions Made
- OR children inside an AND node are wrapped in parens (`(done(B) || done(C))`) to ensure correct operator precedence is preserved on round-trip serialization
- `exit(job, N)` form only emitted when `ExitCode != 0`; bare `exit(job)` used otherwise (avoids redundant `, 0` suffix)
- Relational exit specs (e.g. `!= 0` stored in Raw) are not re-serialized in the relop form since the leaf Raw is overwritten by ParseLSFDependency with the full expression; standard `exit(job)` is emitted instead

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- LSF dependency wiring complete; all four schedulers (Slurm, PBS, SGE, LSF) now have DependencyExpr wiring
- Phase 23 plans 01-04 all complete
- Ready for phase 24 (if any) or final integration/WASM phase

---
*Phase: 23-dependency-graph-parsing-generation*
*Completed: 2026-03-17*
