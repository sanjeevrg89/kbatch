---
phase: 24-cross-scheduler-translation-polish
plan: 04
subsystem: testing
tags: [go, hpcparser, round-trip, testing, array-spec, dependency-expr, scheduler-translation]

# Dependency graph
requires:
  - phase: 24-01
    provides: DetailedGenerator interface and GenerateDetailed on all 6 generators
  - phase: 22-02
    provides: ArraySpec with Ranges/Throttle fields wired in all parsers/generators
  - phase: 22-03
    provides: DependencyExpr wired in all schedulers with LSF boolean expression support

provides:
  - assertArraySpecEquivalent helper: semantic comparison of ArraySpec excluding Name/Raw
  - assertDepExprEquivalent helper: recursive semantic comparison of DependencyExpr excluding Raw
  - TestRoundTripArrayAll30Pairs: table-driven 30-pair array translation coverage
  - TestRoundTripDependencyAll30Pairs: table-driven 30-pair dependency translation coverage
  - Lossy pair assertions: Field-level diagnostic presence checks (no message text)
  - Lossless pair assertions: full semantic equivalence of ArraySpec and DependencyExpr

affects:
  - 24-05 (next plan in phase, round-trip polish)
  - Future phases touching array or dependency translation

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Table-driven 30-pair scheduler round-trip test pattern
    - Separate lossless vs lossy assertion paths in cross-scheduler tests
    - Diagnostic presence asserted by Severity+Field (not message text) for maintainability

key-files:
  created: []
  modified:
    - pkg/hpcparser/generator/roundtrip_test.go

key-decisions:
  - "assertArraySpecEquivalent excludes Name (LSF-specific) and Raw (round-trip only) — semantic fields only"
  - "assertDepExprEquivalent excludes Raw and only checks ExitCode when both non-zero"
  - "Lossy pair tests assert Field presence only — not message text — for maintainability"
  - "HTCondor-as-source array tests compare Count() only (queue N → 0-based range, no step)"
  - "LoadLeveler skipped as array source (no native array support); HTCondor skipped as dep source (comment-only)"
  - "hasDiagForField matches Severity <= SeverityWarning to catch both Warning and Error diagnostics"

patterns-established:
  - "Lossy translation tests: assert diagnostic Severity+Field without asserting message text"
  - "Source fixtures kept minimal (no resources/walltime) to isolate array/dep semantics"

# Metrics
duration: 3min
completed: 2026-03-17
---

# Phase 24 Plan 04: Round-Trip 30-Pair ArraySpec and DependencyExpr Tests Summary

**Table-driven 30-pair array and dependency round-trip tests with semantic equivalence helpers and lossy diagnostic assertions across all scheduler pairs.**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-17T16:55:06Z
- **Completed:** 2026-03-17T16:58:17Z
- **Tasks:** 2
- **Files modified:** 1

## Accomplishments

- Extended `assertJobSpecEquivalent` with `assertArraySpecEquivalent` (Ranges sorted by Start, Step normalised 0==1, Throttle) and `assertDepExprEquivalent` (recursive Op/Type/Targets, ExitCode only when both non-zero)
- Added `TestRoundTripArrayAll30Pairs`: 30 subtests across Slurm/PBS/LSF/SGE/HTCondor × 6 targets (LoadLeveler skipped as source); lossy pairs assert diagnostic Field; lossless pairs assert full ArraySpec equality
- Added `TestRoundTripDependencyAll30Pairs`: 30 subtests across Slurm/PBS/LSF/SGE/LoadLeveler × 6 targets (HTCondor skipped as source); lossy pairs assert DependencyExpr diagnostic; lossless pairs assert recursive DependencyExpr equivalence
- All 62 tests pass (60 subtests + 2 parent tests, 0 failures)

## Task Commits

1. **Task 1: Extend assertJobSpecEquivalent with ArraySpec and DependencyExpr comparisons** - `da89c55` (feat)
2. **Task 2: Add 30-pair table-driven round-trip tests for array and dependency fields** - `18ecb70` (feat)

**Plan metadata:** (docs commit follows)

## Files Created/Modified

- `pkg/hpcparser/generator/roundtrip_test.go` - Added assertArraySpecEquivalent, assertDepExprEquivalent, sortedRanges, sortedStrings, hasDiagForField, diagFields helpers; TestRoundTripArrayAll30Pairs and TestRoundTripDependencyAll30Pairs with full 30-pair coverage

## Decisions Made

- `assertArraySpecEquivalent` excludes `Name` (LSF bracket syntax artefact) and `Raw` (original string for round-trip only); normalises Step 0 and 1 as equivalent
- `assertDepExprEquivalent` excludes `Raw` (root-only round-trip field) and conditionally checks `ExitCode` only when both want and got are non-zero
- Lossy pair assertions check `Field` presence with `Severity <= SeverityWarning` — avoids coupling tests to message text which can change
- HTCondor-as-source array tests use `Count()` comparison path: `queue 10` produces `{0-9}` with no step/throttle, so range equality would be meaningless
- `sourceArrayScript` for LSF uses `-J name[1-10]%4` to include throttle (exercises lossy PBS/HTCondor/LL paths)

## Deviations from Plan

None — plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Round-trip test infrastructure is complete for ArraySpec and DependencyExpr
- 24-05 (next plan) can use these helpers for any additional polish work
- Coverage is comprehensive: all 30 array pairs and all 30 dep pairs exercised

---
*Phase: 24-cross-scheduler-translation-polish*
*Completed: 2026-03-17*
