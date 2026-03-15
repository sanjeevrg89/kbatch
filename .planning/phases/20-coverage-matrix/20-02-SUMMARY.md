---
phase: 20-coverage-matrix
plan: 02
subsystem: parser
tags: [coverage, directives, slurm, pbs, lsf, gridengine, htcondor, loadleveler]

# Dependency graph
requires:
  - phase: 20-coverage-matrix-01
    provides: DirectiveCoverage type, CoverageReporter interface, CoverageStatus constants
provides:
  - Static DirectiveCoverage tables for all 6 schedulers
  - NewCoverageReporter() factory for each scheduler
  - Documented unsupported directives per scheduler
affects: [20-coverage-matrix-03, 20-coverage-matrix-04, 20-coverage-matrix-05]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "coverageReporter struct per scheduler implementing CoverageReporter interface"
    - "Static []DirectiveCoverage tables paralleling DirectiveMapping tables"
    - "Unsupported directives documented with Notes explaining why"

key-files:
  created:
    - pkg/hpcparser/schedulers/slurm/coverage.go
    - pkg/hpcparser/schedulers/pbs/coverage.go
    - pkg/hpcparser/schedulers/lsf/coverage.go
    - pkg/hpcparser/schedulers/gridengine/coverage.go
    - pkg/hpcparser/schedulers/htcondor/coverage.go
    - pkg/hpcparser/schedulers/loadleveler/coverage.go
  modified: []

key-decisions:
  - "MapsTo uses JobSpec. prefix consistently across all schedulers"
  - "Unsupported directives include notes explaining why or suggesting alternatives"
  - "LSF -B and -N both map to MailType with disambiguating notes"
  - "Grid Engine -pe and -l map to JobSpec.Resources (compound resource directives)"

patterns-established:
  - "Coverage table pattern: private coverageReporter struct, Name(), Coverage(), NewCoverageReporter()"
  - "Supported directives derived from existing DirectiveMapping tables"
  - "Unsupported directives documented with at least 5 per scheduler"

# Metrics
duration: 2min
completed: 2026-03-14
---

# Phase 20 Plan 02: Per-Scheduler Coverage Tables Summary

**Static DirectiveCoverage tables for all 6 schedulers with 108 supported and 46 unsupported directives documented**

## Performance

- **Duration:** 2 min
- **Started:** 2026-03-15T02:59:24Z
- **Completed:** 2026-03-15T03:01:29Z
- **Tasks:** 2
- **Files created:** 6

## Accomplishments
- Created coverage.go for all 6 schedulers (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler)
- Each file exports NewCoverageReporter() implementing CoverageReporter interface
- All directives from existing DirectiveMapping tables included as supported
- Known unsupported directives documented with explanatory notes (5+ per scheduler)

## Task Commits

Each task was committed atomically:

1. **Task 1: Slurm, PBS, and LSF coverage tables** - `e3b7022` (feat)
2. **Task 2: Grid Engine, HTCondor, and LoadLeveler coverage tables** - `f761561` (feat)

## Files Created/Modified
- `pkg/hpcparser/schedulers/slurm/coverage.go` - 20 supported + 10 unsupported Slurm directives
- `pkg/hpcparser/schedulers/pbs/coverage.go` - 15 supported + 6 unsupported PBS directives
- `pkg/hpcparser/schedulers/lsf/coverage.go` - 16 supported + 6 unsupported LSF directives
- `pkg/hpcparser/schedulers/gridengine/coverage.go` - 13 supported + 7 unsupported Grid Engine directives
- `pkg/hpcparser/schedulers/htcondor/coverage.go` - 28 supported + 8 unsupported HTCondor directives
- `pkg/hpcparser/schedulers/loadleveler/coverage.go` - 16 supported + 9 unsupported LoadLeveler directives

## Decisions Made
- MapsTo fields use consistent `JobSpec.` prefix for all schedulers
- LSF `-B` and `-N` both map to `JobSpec.MailType` with disambiguating notes (begin vs end)
- Grid Engine `-pe` and `-l` map to `JobSpec.Resources` since they are compound resource directives
- Unsupported directives include notes explaining rationale or suggesting alternatives

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- All 6 schedulers have coverage tables ready for registry integration (plan 03)
- Coverage tables ready for cross-scheduler equivalence mapping (plan 04)
- Test scanner can populate Tested field in future plans

---
*Phase: 20-coverage-matrix*
*Completed: 2026-03-14*
