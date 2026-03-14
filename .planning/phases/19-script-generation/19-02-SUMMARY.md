---
phase: 19-script-generation
plan: 02
subsystem: hpcparser
tags: [pbs, lsf, generator, script-generation, select-syntax, resource-requirement]

# Dependency graph
requires:
  - phase: 19-script-generation/01
    provides: Generator interface, FormatTime, FormatMemory, SubstituteEnvVars, Slurm generator pattern
provides:
  - PBS script generator with select/chunk/placement support
  - LSF script generator with resource requirement reconstruction
affects: [19-script-generation/03, 19-script-generation/04]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "PBS select= line builder with single-node and multi-chunk syntax"
    - "LSF -R resource requirement reconstruction from parsed sections or raw string"
    - "Mail type translation per scheduler (PBS b/e/a, LSF -B/-N)"

key-files:
  created:
    - pkg/hpcparser/schedulers/pbs/generator.go
    - pkg/hpcparser/schedulers/pbs/generator_test.go
    - pkg/hpcparser/schedulers/lsf/generator.go
    - pkg/hpcparser/schedulers/lsf/generator_test.go
  modified: []

key-decisions:
  - "PBS select= defaults NodeCount to 1 when only CpuCount/Memory/GpuCount present"
  - "PBS multi-chunk uses + separator with per-chunk count:resource pairs"
  - "LSF NodeCount maps to span[hosts=N] via -R directive"
  - "LSF exclusive mode uses Extensions['exclusive'] bool/string check"
  - "LSF ResourceReq prefers Raw field for round-trip when available, otherwise reconstructs from parsed sections"

patterns-established:
  - "Generator pattern: shebang -> provenance -> directives -> env exports -> body with env substitution"
  - "PBS placement: arrangement:sharing:group=value colon-separated"
  - "LSF GPU: num=N basic form, num=N:mode=shared:mps=no:j_exclusive=no when type specified"

# Metrics
duration: 5min
completed: 2026-03-14
---

# Phase 19 Plan 02: PBS and LSF Script Generators Summary

**PBS generator with select/chunk/placement expressions and LSF generator with -R resource requirement reconstruction**

## Performance

- **Duration:** 5 min
- **Started:** 2026-03-14T16:04:15Z
- **Completed:** 2026-03-14T16:09:15Z
- **Tasks:** 2
- **Files created:** 4

## Accomplishments
- PBS generator producing valid #PBS directive scripts with select= syntax, multi-chunk support, and placement directives
- LSF generator producing valid #BSUB directive scripts with integer minutes/MB, -R resource requirement reconstruction, and span mapping
- Both generators apply env var substitution using the shared SubstituteEnvVars infrastructure
- 42 total test cases across both generators covering all directive types and edge cases

## Task Commits

Each task was committed atomically:

1. **Task 1: PBS generator implementation** - `1634b11` (feat)
2. **Task 2: LSF generator implementation** - `b1f34d8` (feat)

## Files Created/Modified
- `pkg/hpcparser/schedulers/pbs/generator.go` - PBS script generator with select/chunk/placement
- `pkg/hpcparser/schedulers/pbs/generator_test.go` - 20 test cases for PBS generation
- `pkg/hpcparser/schedulers/lsf/generator.go` - LSF script generator with -R reconstruction
- `pkg/hpcparser/schedulers/lsf/generator_test.go` - 22 test cases for LSF generation

## Decisions Made
- PBS select= defaults NodeCount to 1 when resources present but no explicit node count
- PBS multi-chunk uses IR Chunk type with Count/NCpus/Mem/NGpus/MpiProcs/Custom fields
- LSF NodeCount maps to span[hosts=N] via -R directive rather than a separate flag
- LSF exclusive mode detected via Extensions["exclusive"] (bool or string)
- LSF ResourceReq uses Raw field when available for round-trip fidelity, falls back to section reconstruction

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
- PBS memory test initially expected "4096mb" for 4096M input, but FormatMemory correctly prefers "4gb" when exact GB. Fixed test expectation to match FormatMemory behavior.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- PBS and LSF generators complete and tested
- Ready for Plan 03 (GridEngine, HTCondor, LoadLeveler generators)
- All generators follow identical pattern: shebang -> provenance -> directives -> env -> body

---
*Phase: 19-script-generation*
*Completed: 2026-03-14*
