---
phase: 21-ir-foundation-types
plan: 03
subsystem: sdk
tags: [pydantic, python, array-spec, dependency-expr, models]

requires:
  - phase: 21-01
    provides: Go ArraySpec and DependencyExpr IR types with JSON serialization
provides:
  - Python SDK ArrayRange, ArraySpec, DependencyExpr Pydantic models
  - JobSpec array_spec and dependency_expr fields
  - 42 model tests covering round-trip, properties, and JobSpec integration
affects: [22-wasm-bridge, 23-skypilot-gen]

tech-stack:
  added: []
  patterns: [recursive Pydantic model for AST nodes, computed count property]

key-files:
  created:
    - sdk/hpcparser/tests/test_array_models.py
    - sdk/hpcparser/tests/test_dependency_models.py
  modified:
    - sdk/hpcparser/src/hpcparser/models.py
    - sdk/hpcparser/src/hpcparser/__init__.py

key-decisions:
  - "ArraySpec.count computed property mirrors Go Count() arithmetic exactly"
  - "DependencyExpr uses string type/op fields matching Go string constants"

patterns-established:
  - "Recursive Pydantic models with Optional[List[Self]] for AST children"

duration: 3min
completed: 2026-03-16
---

# Phase 21 Plan 03: Python SDK Array/Dependency Models Summary

**ArrayRange, ArraySpec, DependencyExpr Pydantic models with count property, recursive children, and 42 round-trip tests**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-16T18:02:07Z
- **Completed:** 2026-03-16T18:04:55Z
- **Tasks:** 2
- **Files modified:** 4

## Accomplishments
- ArrayRange/ArraySpec models matching Go ir.ArrayRange/ArraySpec with count property
- DependencyExpr recursive model matching Go ir.DependencyExpr with is_leaf property
- JobSpec extended with array_spec and dependency_expr Optional fields
- 42 tests covering construction, round-trip, nesting, Go constant matching, and JobSpec integration

## Task Commits

Each task was committed atomically:

1. **Task 1: Add ArraySpec, ArrayRange, DependencyExpr Pydantic models** - `0ba5bd2` (feat)
2. **Task 2: Write Python SDK model tests** - `63eec5d` (test)

## Files Created/Modified
- `sdk/hpcparser/src/hpcparser/models.py` - Added ArrayRange, ArraySpec, DependencyExpr classes; updated JobSpec with new fields
- `sdk/hpcparser/src/hpcparser/__init__.py` - Exported ArrayRange, ArraySpec, DependencyExpr
- `sdk/hpcparser/tests/test_array_models.py` - 18 tests for ArrayRange/ArraySpec models
- `sdk/hpcparser/tests/test_dependency_models.py` - 24 tests for DependencyExpr models

## Decisions Made
- ArraySpec.count uses same arithmetic as Go Count() (step defaults to 1 when 0)
- DependencyExpr op/type are plain strings matching Go string constants exactly (not enums)
- All new models use extra="ignore" for forward compatibility with future Go fields

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- All three Phase 21 plans complete (Go IR types, constraint model tests, Python SDK models)
- Phase 21 fully done, ready for Phase 22 (WASM bridge)

---
*Phase: 21-ir-foundation-types*
*Completed: 2026-03-16*
