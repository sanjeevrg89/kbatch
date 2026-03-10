---
phase: 01-core-architecture
plan: 01
subsystem: parser
tags: [hpc, ir, types, serialization, scheduler-agnostic]

# Dependency graph
requires: []
provides:
  - JobSpec struct for scheduler-agnostic job representation
  - Resources struct for computational resource requests
  - Directive struct for source provenance tracking
affects: [slurm-parser, pbs-parser, lsf-parser, htcondor-parser]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Scheduler-agnostic IR types with json/yaml serialization"
    - "Flat embedded struct pattern for Resources"
    - "Source provenance tracking via Directive slice"

key-files:
  created:
    - pkg/hpcparser/ir/types.go
    - pkg/hpcparser/ir/directive.go
  modified: []

key-decisions:
  - "Resources embedded as flat struct in JobSpec (not nested) for simpler access"
  - "Memory stored as raw string (e.g., '4G') to preserve scheduler-specific formats"
  - "No alternative candidates in detection metadata (per CONTEXT.md decision)"

patterns-established:
  - "All IR types have json and yaml struct tags for serialization"
  - "Directive tracks line number, key, value, raw text, and explicit flag"

# Metrics
duration: 2min
completed: 2026-02-25
---

# Phase 1 Plan 1: Define IR Types Summary

**Scheduler-agnostic intermediate representation types (JobSpec, Resources, Directive) with json/yaml serialization for HPC job script parsing**

## Performance

- **Duration:** 2 min
- **Started:** 2026-02-25T12:28:42Z
- **Completed:** 2026-02-25T12:30:45Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments
- Created JobSpec struct with all universal scheduler fields and detection metadata
- Created Resources struct with flat embedded pattern for simpler field access
- Created Directive struct for source provenance tracking (line numbers, explicit vs defaulted)
- Added json and yaml struct tags to all types for serialization

## Task Commits

Each task was committed atomically:

1. **Task 1: Create JobSpec and Resources types** - `0cff496` (feat)
2. **Task 2: Create Directive type for source tracking** - `4c344c9` (feat)

## Files Created/Modified
- `pkg/hpcparser/ir/types.go` - JobSpec and Resources types with json/yaml tags
- `pkg/hpcparser/ir/directive.go` - Directive type with String() method for debugging

## Decisions Made
- Resources struct embedded flat in JobSpec (not nested) for simpler access pattern
- Memory stored as raw string to preserve scheduler-specific formats ("4G", "4096M")
- No alternative candidates in detection metadata (following CONTEXT.md decision)
- Detection includes confidence score and reasons for transparency

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- IR types ready for parser implementations
- All types compile and pass go vet
- Ready for 01-02-PLAN.md (Error handling types)

---
*Phase: 01-core-architecture*
*Completed: 2026-02-25*
