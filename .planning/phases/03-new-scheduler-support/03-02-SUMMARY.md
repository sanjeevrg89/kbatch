---
phase: 03-new-scheduler-support
plan: 02
subsystem: parser
tags: [loadleveler, ibm, legacy, hpc, parser, scheduler]

# Dependency graph
requires:
  - phase: 01-core-architecture
    provides: ir.JobSpec, hpcerrors package, parser interface pattern
provides:
  - LoadLeveler parser with dual-format directive support
  - Multi-step job handling for legacy migration
  - Comprehensive ~46 directive mappings
affects: [scheduler-detection, migration-tools]

# Tech tracking
tech-stack:
  added: []
  patterns: [functional-options, regex-parsing, confidence-scoring]

key-files:
  created:
    - pkg/hpcparser/schedulers/loadleveler/types.go
    - pkg/hpcparser/schedulers/loadleveler/parser.go
    - pkg/hpcparser/schedulers/loadleveler/detection.go
  modified: []

key-decisions:
  - "Accept both # @ and #@ prefix formats for historical compatibility"
  - "Multi-step jobs: first step in JobSpec, additional steps in Extensions[\"steps\"]"
  - "IBM-specific concepts (job_type, blocking, bulkxfer) stored in Extensions"
  - "wall_clock_limit maps to Resources.Walltime"
  - "Comprehensive 46+ directive mappings for legacy migration support"

patterns-established:
  - "Functional option pattern for parser configuration (WithStrict, WithLogger)"
  - "Regex-based directive parsing with dual-format support"
  - "Confidence scoring for scheduler detection (0.0-1.0)"
  - "Permissive defaults with strict mode option"

# Metrics
duration: 7min
completed: 2026-02-28
---

# Phase 3 Plan 02: LoadLeveler Parser Summary

**IBM LoadLeveler parser with dual-format directive support (#@ and # @), multi-step job handling, and comprehensive 46+ directive mappings for legacy migration scenarios**

## Performance

- **Duration:** 7 min
- **Started:** 2026-02-28T16:35:26Z
- **Completed:** 2026-02-28T16:42:30Z
- **Tasks:** 3
- **Files modified:** 3 (created)

## Accomplishments
- Created LoadLeveler parser package with full Parser interface implementation
- Implemented dual-format directive regex accepting both `#@` and `# @` prefixes
- Added comprehensive directive mapping covering 46+ LoadLeveler keywords
- Implemented multi-step job handling with step data in Extensions["steps"]
- Created detection logic with confidence scoring and scheduler disambiguation

## Task Commits

Each task was committed atomically:

1. **Task 1: Create LoadLeveler types.go with directive mappings** - `8cc34c1` (feat)
2. **Task 2: Implement LoadLeveler parser with Parser interface** - `d4f2ceb` (feat)
3. **Task 3: Implement LoadLeveler detection logic** - `1108311` (feat)

**Plan metadata:** (pending final commit)

## Files Created/Modified
- `pkg/hpcparser/schedulers/loadleveler/types.go` - Directive mappings, JobStep struct, parseWallClockLimit, mapNotification, WorkloadType enum
- `pkg/hpcparser/schedulers/loadleveler/parser.go` - Parser implementation with Parse(), Validate(), multi-step handling
- `pkg/hpcparser/schedulers/loadleveler/detection.go` - Detect() method with confidence scoring

## Decisions Made

1. **Dual-format directive support** - Accept both `# @` and `#@` prefix formats for maximum compatibility with historical LoadLeveler scripts
2. **Multi-step job handling** - First step stored in JobSpec fields, additional steps stored in Extensions["steps"] as []JobStep
3. **IBM-specific extensions** - job_type, blocking, bulkxfer, checkpoint, and other IBM-specific concepts stored in Extensions map
4. **wall_clock_limit mapping** - Maps to Resources.Walltime with support for HH:MM:SS, HH:MM, and MM formats
5. **Comprehensive directive coverage** - 46+ directives mapped for legacy migration scenarios

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None - all tasks completed without blocking issues.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- LoadLeveler parser complete and ready for integration
- Parser interface fully implemented (Name, Parse, Detect, Validate)
- Detection distinguishes from PBS and Slurm schedulers
- Ready for testing with real LoadLeveler job scripts

## Verification Results

- [x] LoadLeveler parser compiles without errors
- [x] Parser interface fully implemented (Name, Parse, Detect, Validate)
- [x] Parse returns *ir.JobSpec with SourceScheduler = "loadleveler"
- [x] Both `# @` and `#@` prefix formats parse correctly
- [x] Multi-step jobs handled (first in JobSpec, rest in Extensions["steps"])
- [x] Detect returns confidence >= 0.5 for LoadLeveler scripts
- [x] Detect distinguishes from PBS (#PBS) and Slurm (#SBATCH)
- [x] wall_clock_limit maps to Resources.Walltime
- [x] job_type stored in Extensions["jobType"]
- [x] 46+ directives mapped (comprehensive support)

---
*Phase: 03-new-scheduler-support*
*Completed: 2026-02-28*
