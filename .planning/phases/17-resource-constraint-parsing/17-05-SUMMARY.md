---
phase: 17-resource-constraint-parsing
plan: 05
subsystem: python-sdk
tags: [pydantic, constraint-ast, pbs-chunks, lsf-resources, python-models]
depends_on: ["17-01"]
provides: ["python-constraint-models", "constraint-deserialization"]
affects: ["17-02", "17-03", "17-04"]
tech-stack:
  added: []
  patterns: ["recursive-pydantic-model", "extra-ignore-forward-compat"]
key-files:
  created:
    - sdk/hpcparser/tests/test_constraint_models.py
  modified:
    - sdk/hpcparser/src/hpcparser/models.py
    - sdk/hpcparser/src/hpcparser/__init__.py
decisions:
  - id: "17-05-01"
    description: "ConstraintExpr.flat_features() returns tuple (list, bool) matching Go signature"
  - id: "17-05-02"
    description: "All new models use extra='ignore' for forward compatibility with future Go fields"
metrics:
  duration: "2 min"
  completed: "2026-03-11"
---

# Phase 17 Plan 05: Python SDK Constraint Models Summary

**One-liner:** Pydantic V2 models for ConstraintExpr (recursive AST), Chunk, Placement, ResourceRequirement matching Go IR types with full deserialization tests.

## What Was Done

### Task 1: Add constraint Pydantic models to Python SDK
- Added 5 new Pydantic models to `models.py`: `RusageEntry`, `ResourceRequirement`, `Chunk`, `Placement`, `ConstraintExpr`
- `ConstraintExpr` supports recursive `children` field for AST traversal
- Added convenience properties: `is_leaf`, `is_and`, `is_or`, `is_match_or`
- Added `flat_features()` method matching Go `FlatFeatures()` signature
- Added 4 new Optional fields to `JobSpec`: `constraint_expr`, `chunks`, `placement`, `resource_req`
- All models use `extra="ignore"` for forward compatibility
- Exported new models from `__init__.py`
- **Commit:** `c9974b9`

### Task 2: Test constraint model deserialization
- 29 tests covering all model types and edge cases
- ConstraintExpr: leaf, AND, OR, MatchOr, nested, count, extra field ignore
- flat_features(): AND-only true, OR/MatchOr/nested false
- Chunk: basic, GPU, heterogeneous with custom resources
- Placement: scatter, pack+excl, group_by
- ResourceRequirement: select-only, full with rusage/span/same, decay
- JobSpec integration: backward compat without new fields, all new field types, unknown field ignore
- **Commit:** `fa4d400`

## Deviations from Plan

None -- plan executed exactly as written.

## Decisions Made

1. **flat_features() return type:** Returns `tuple(list, bool)` matching Go's `([]string, bool)` convention rather than a more Pythonic Optional approach, for consistency across SDKs.
2. **extra="ignore" on all new models:** Ensures forward compatibility when Go binary adds fields Python SDK doesn't know about yet.

## Verification

All 29 tests pass:
```
tests/test_constraint_models.py - 29 passed in 0.09s
```

## Next Phase Readiness

- Python SDK can now deserialize constraint ASTs, PBS chunks, and LSF resource requirements from Go binary JSON output
- Plans 17-02/03/04 (Slurm/PBS/LSF parsers) can populate these fields and Python SDK will handle them automatically
