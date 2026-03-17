---
phase: 22-array-job-parsing-generation
plan: 04
subsystem: envvar
tags: [array-jobs, env-vars, cross-reference]

requires:
  - phase: 22-02
    provides: Scheduler parsers using ArraySpec
  - phase: 22-03
    provides: HTCondor/LoadLeveler ArraySpec handling
provides:
  - Complete array env var cross-reference (6 canonical entries)
  - HTCondor _CONDOR_PROCID mapping for array_task_id
affects: [env var translation accuracy for array job scripts]

key-files:
  modified:
    - pkg/hpcparser/envvar/tables.go
    - pkg/hpcparser/envvar/tables_test.go

key-decisions:
  - "HTCondor mapped as _CONDOR_PROCID (runtime); $(Process) is ClassAd macro, not env var"
  - "array_task_count only has Slurm mapping; others compute from spec"
  - "Descriptions note which schedulers lack equivalent and suggest deriving from array spec"

duration: ~3min
completed: 2026-03-16
---

# Phase 22 Plan 04: Array Env Var Cross-Reference Table

**4 new array env var entries + HTCondor mapping update, with 3 new test functions**

## Accomplishments

- Added `array_task_first` (Slurm SLURM_ARRAY_TASK_MIN, SGE SGE_TASK_FIRST)
- Added `array_task_last` (Slurm SLURM_ARRAY_TASK_MAX, SGE SGE_TASK_LAST)
- Added `array_task_step` (Slurm SLURM_ARRAY_TASK_STEP, SGE SGE_TASK_STEPSIZE)
- Added `array_task_count` (Slurm SLURM_ARRAY_TASK_COUNT)
- Updated `array_task_id` with HTCondor `_CONDOR_PROCID` mapping

## Task Commits

1. **Task 1+2: Env var entries + tests** - `071cca1`

## Tests Added
- TestArrayEnvVarEntriesExist: All 6 canonical names resolve
- TestArrayEnvVarSchedulerLookup: 14 scheduler-specific lookups verified
- TestArrayEnvVarCompleteness: Each entry has ≥1 scheduler mapping

## Deviations from Plan
None.

---
*Phase: 22-array-job-parsing-generation*
*Completed: 2026-03-16*
