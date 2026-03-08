---
phase: 09-deployment-features
plan: 02
subsystem: skypilot
tags: [torchrun, srun, mpirun, distributed, hpc-translation, skypilot]

# Dependency graph
requires:
  - phase: 07-sky-pilot-integration
    provides: SkyPilot package structure and convert pipeline
provides:
  - TranslateHPCCommands function for script body transformation
  - TranslationResult struct with warnings and change tracking
affects: [09-03-distributed-jobs, deploy-command]

# Tech tracking
tech-stack:
  added: []
  patterns: [line-by-line script transformation with provenance comments]

key-files:
  created:
    - pkg/hpcparser/skypilot/distributed.go
    - pkg/hpcparser/skypilot/distributed_test.go
  modified: []

key-decisions:
  - "srun/mpirun/ibrun all map to torchrun with SkyPilot env vars"
  - "module load/purge/swap/unload stripped with explanation comments"
  - "mpirun/mpiexec/ibrun get approximate translation WARNING"
  - "Distributed commands translated regardless of numNodes value"

patterns-established:
  - "HPC command translation: comment original, emit replacement with [hpcparser] prefix"
  - "Warnings collected as slice for caller inspection"

# Metrics
duration: 3min
completed: 2026-03-07
---

# Phase 9 Plan 02: HPC Distributed Command Translation Summary

**srun/mpirun/ibrun to torchrun translation with module load stripping using SkyPilot env vars**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-08T02:24:31Z
- **Completed:** 2026-03-08T02:27:31Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments
- TranslateHPCCommands function translates srun, mpirun, mpiexec, ibrun to torchrun with SkyPilot environment variables
- Module load/purge/swap/unload lines are stripped with explanation comments preserving provenance
- All translations include provenance comments showing original command
- 7 unit tests covering all translation scenarios pass

## Task Commits

Each task was committed atomically:

1. **Task 1: Create distributed.go with HPC command translation** - `dfed31c` (feat)
2. **Task 2: Unit tests for distributed command translation** - `dfdc86c` (test)

## Files Created/Modified
- `pkg/hpcparser/skypilot/distributed.go` - TranslateHPCCommands function, TranslationResult struct, regex patterns for srun/mpirun/module
- `pkg/hpcparser/skypilot/distributed_test.go` - 7 table-driven tests covering srun, mpirun, ibrun, module load, mixed, no-op, single-node

## Decisions Made
- srun/mpirun/mpiexec/ibrun all translate to torchrun using SKYPILOT_NUM_NODES, SKYPILOT_NUM_GPUS_PER_NODE, and master_addr from sky_ray_ip
- mpirun/mpiexec/ibrun get an additional WARNING comment since translation is approximate
- Distributed commands are translated regardless of numNodes (srun is a distributed command even on 1 node)
- Non-HPC lines pass through unchanged; Changed=false when no translations occur

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- TranslateHPCCommands ready for integration into deploy pipeline (Plan 03)
- Function signature accepts script body string and numNodes, returns transformed script with warnings

---
*Phase: 09-deployment-features*
*Completed: 2026-03-07*
