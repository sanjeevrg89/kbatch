---
phase: 09-deployment-features
plan: 04
subsystem: cli
tags: [skypilot, spot-instances, managed-jobs, cobra, cli]

# Dependency graph
requires:
  - phase: 09-01
    provides: ConvertOptions with Spot field, spot data model
  - phase: 07-02
    provides: Runner with Launch, Cancel, Down, Status methods
provides:
  - Runner.Launch with spot routing (sky jobs launch vs sky launch)
  - JobsQueue and JobsCancel methods for managed spot jobs
  - jobs CLI command with queue and cancel subcommands
  - Cancel auto-teardown via sky down --yes (atomic operation)
  - --no-teardown flag for cancel-only behavior
affects: [09-03, 09-05]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Spot launch routing: sky jobs launch vs sky launch based on spot bool"
    - "Atomic teardown: sky down --yes cancels+tears down in one operation"

key-files:
  created:
    - cmd/hpcparser/jobs.go
  modified:
    - pkg/hpcparser/skypilot/runner.go
    - pkg/hpcparser/skypilot/runner_test.go
    - cmd/hpcparser/cancel.go
    - cmd/hpcparser/deploy.go
    - cmd/hpcparser/main.go
    - cmd/hpcparser/status.go

key-decisions:
  - "sky down --yes for cancel default: avoids cancel+down race condition per RESEARCH.md Pitfall 2"
  - "Spot launch omits --down and -c flags: managed jobs handle lifecycle and don't use cluster names"
  - "Job ID with cancel requires --no-teardown: sky down tears down entire cluster"

patterns-established:
  - "Spot routing pattern: single Launch method with bool parameter for spot vs normal"
  - "Atomic teardown pattern: prefer sky down over sky cancel + sky down sequence"

# Metrics
duration: 4min
completed: 2026-03-07
---

# Phase 9 Plan 4: Spot Launch Routing and Managed Jobs Summary

**Runner.Launch routes to sky jobs launch for spot instances, with JobsQueue/JobsCancel methods and atomic cancel-teardown via sky down**

## Performance

- **Duration:** 4 min
- **Started:** 2026-03-08T02:41:22Z
- **Completed:** 2026-03-08T02:45:30Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments
- Runner.Launch accepts spot bool and routes to `sky jobs launch` when true (omitting --down and -c flags)
- Added JobsQueue and JobsCancel methods wrapping `sky jobs queue` and `sky jobs cancel`
- Created `hpcparser jobs` command with queue and cancel subcommands
- Cancel command defaults to `sky down --yes` for atomic teardown, with --no-teardown escape hatch

## Task Commits

Each task was committed atomically:

1. **Task 1: Add spot launch routing and managed job methods to Runner** - `eccd5d9` (feat)
2. **Task 2: Create jobs subcommand and register in main** - `16f9686` (feat)

## Files Created/Modified
- `pkg/hpcparser/skypilot/runner.go` - Launch spot routing, JobsQueue, JobsCancel methods
- `pkg/hpcparser/skypilot/runner_test.go` - Updated Launch calls with spot=false parameter
- `cmd/hpcparser/cancel.go` - Atomic teardown via sky down, --no-teardown flag
- `cmd/hpcparser/deploy.go` - Updated Launch call with spot=false
- `cmd/hpcparser/jobs.go` - New jobs command with queue and cancel subcommands
- `cmd/hpcparser/main.go` - Registered jobsCmd, added jobs examples to help
- `cmd/hpcparser/status.go` - Cross-reference to hpcparser jobs for spot jobs

## Decisions Made
- Cancel defaults to `sky down --yes` instead of `sky cancel` + `sky down` sequence, avoiding race condition per RESEARCH.md Pitfall 2
- Spot launch omits `--down` (managed jobs handle lifecycle) and `-c` (managed jobs don't use cluster names)
- Providing job ID with cancel requires `--no-teardown` flag since `sky down` tears down the entire cluster

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Runner ready for Plan 03 to pass actual spot flag from deploy command
- Plan 05 can test spot launch routing and managed job methods
- All existing tests updated and passing with new Launch signature

---
*Phase: 09-deployment-features*
*Completed: 2026-03-07*
