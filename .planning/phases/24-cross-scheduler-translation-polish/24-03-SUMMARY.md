---
phase: 24-cross-scheduler-translation-polish
plan: "03"
subsystem: testing
tags: [hpcparser, suggestion-engine, cross-scheduler, typo-detection, levenshtein]

# Dependency graph
requires:
  - phase: 23-dependency-expression-serialization
    provides: dependency expression types used in fix-string examples
provides:
  - 8 new CommonTypos patterns for cross-scheduler array and dependency confusion
  - KnownDirectives extended with array/dep flags for gridengine, lsf, loadleveler
  - 3 new test functions covering all new patterns (16 test cases)
affects:
  - 24-04-PLAN (any plan consuming suggestion engine)
  - 25-final-polish (end-to-end diagnostic accuracy)

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Cross-scheduler typo patterns follow existing TypoPattern struct with regex + fix + message"
    - "Table-driven tests with wantNil/wantFix/wantMsgSub for DetectTypo assertions"

key-files:
  created: []
  modified:
    - pkg/hpcparser/errors/suggestion.go
    - pkg/hpcparser/errors/suggestion_test.go

key-decisions:
  - "8 patterns added to CommonTypos covering #SBATCH, #PBS, #$, #BSUB with array and dep cross-confusion"
  - "KnownDirectives extended: gridengine gets -tc/-hold_jid/-hold_jid_ad; lsf gets -w; loadleveler gets dependency"
  - "TestDetectTypoCrossSchedulerArray and TestDetectTypoCrossSchedulerDependency use wantMsgSub for message substring assertion"

patterns-established:
  - "Cross-scheduler confusion patterns use scheduler prefix anchor (#SBATCH, #PBS, etc.) so they only fire in the correct script context"

# Metrics
duration: 2min
completed: 2026-03-17
---

# Phase 24 Plan 03: Cross-Scheduler Array/Dep Typo Patterns Summary

**8 cross-scheduler CommonTypos patterns (array + dep) added with full test coverage, KnownDirectives extended for gridengine/lsf/loadleveler array-dep flags**

## Performance

- **Duration:** 2 min
- **Started:** 2026-03-17T16:44:31Z
- **Completed:** 2026-03-17T16:46:31Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments

- Extended `KnownDirectives` with `-tc`, `-hold_jid`, `-hold_jid_ad` (gridengine), `-w` (lsf), `dependency` (loadleveler)
- Added 8 `CommonTypos` patterns detecting cross-scheduler array/dep syntax confusion across #SBATCH, #PBS, #$, and #BSUB prefixes
- 3 new test functions with 16 test cases; all 16 pass alongside existing 13 tests (29 total)

## Task Commits

Each task was committed atomically:

1. **Task 1: Add cross-scheduler array/dep typo patterns and directive entries** - `777c44a` (feat)
2. **Task 2: Add tests for cross-scheduler array/dep typo detection** - `bf2b58d` (test)

**Plan metadata:** (docs commit below)

## Files Created/Modified

- `pkg/hpcparser/errors/suggestion.go` - KnownDirectives extended + 8 new CommonTypos entries
- `pkg/hpcparser/errors/suggestion_test.go` - 3 new test functions, strings import added

## Decisions Made

- Pattern anchors use scheduler directive prefixes (`#SBATCH`, `#PBS`, `#$`, `#BSUB`) so patterns only fire when the directive appears in the wrong scheduler context — not for general script lines.
- `wantMsgSub` field added to array test struct to assert substring presence in Message without requiring exact string match.

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- Suggestion engine now covers cross-scheduler array and dependency confusion for all major HPC schedulers
- Ready for 24-04 (next plan in phase)

---
*Phase: 24-cross-scheduler-translation-polish*
*Completed: 2026-03-17*
