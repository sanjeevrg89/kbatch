---
phase: 02-existing-scheduler-validation
plan: 02
subsystem: hpc-parsers
tags: [lsf, bsub, hpcparser, ir, go, regex, parser]

# Dependency graph
requires:
  - phase: 01-core-architecture
    provides: ir.JobSpec, Parser interface, hpcerrors types, Slurm parser as reference
provides:
  - LSF parser implementing Parser interface (Name, Parse, Detect, Validate)
  - pkg/hpcparser/schedulers/lsf/types.go with WorkloadType constants
  - pkg/hpcparser/schedulers/lsf/parser.go with full BSUB directive parsing
affects:
  - 02-03 (PBS parser - follows same pattern)
  - 02-04 (Grid Engine parser - follows same pattern)
  - future registry integration phases

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "LSF span directive handling: -n gives total cores, -R 'span[ptile=N]' gives ptile; NodeCount = total/ptile, CpuCount = ptile"
    - "LSF variable expansion: %J -> ${LSF_JOBID}, %I -> ${LSF_JOBINDEX}"
    - "LSF dependency parsing: extracts job IDs from done(ID)/ended(ID) expressions via regex"
    - "Functional option pattern (WithStrict, WithLogger) matches Slurm parser exactly"

key-files:
  created:
    - pkg/hpcparser/schedulers/lsf/types.go
    - pkg/hpcparser/schedulers/lsf/parser.go
  modified: []

key-decisions:
  - "LSF variable expansion uses LSF-native vars (${LSF_JOBID}) not Slurm vars - corrected from old pkg/parser/lsf.go which used Slurm vars"
  - "mapLSFQueueToQOS sets QoS alongside Queue when parsing -q directive"
  - "Span directive uses totalCores pointer to enable deferred node calculation even when -R span appears before -n"

patterns-established:
  - "Span handling: track totalCores as pointer through parseDirective calls; span refines NodeCount/CpuCount on encounter"
  - "LSF dependency parsing extracts numeric IDs from done(ID)/ended(ID) patterns, falls back to bare numeric IDs"

# Metrics
duration: 3min
completed: 2026-02-27
---

# Phase 2 Plan 2: LSF Parser Implementation Summary

**LSF #BSUB parser producing ir.JobSpec with span-aware node/CPU computation, GPU support, and dependency extraction**

## Performance

- **Duration:** ~3 min
- **Started:** 2026-02-27T00:14:27Z
- **Completed:** 2026-02-27T00:17:37Z
- **Tasks:** 2/2
- **Files modified:** 2

## Accomplishments
- Full LSF BSUB directive parser implementing the Parser interface (Name, Parse, Detect, Validate)
- Critical span directive handling: -n 32 + -R "span[ptile=8]" correctly yields NodeCount=4, CpuCount=8
- GPU directive parsing: -gpu "num=N:mode=M" stores GpuCount in Resources
- Memory: both -M N and -R "rusage[mem=N]" store as "{N}M" format
- Detect() returns confidence >= 0.5 for any script with BSUB directives
- Validate() catches malformed directives (no flag after #BSUB, non-dash flags)
- WorkloadType detection (PyTorch, TensorFlow, JAX, MPI, Ray, Spark, vLLM, etc.) from script content

## Task Commits

Each task was committed atomically:

1. **Task 1: Create LSF parser package with types.go** - `edb437a` (feat)
2. **Task 2: Implement LSF parser with Parser interface** - `09aea5d` (feat)

**Plan metadata:** (committed with this summary)

## Files Created/Modified
- `pkg/hpcparser/schedulers/lsf/types.go` - WorkloadType constants/methods, DirectiveMapping struct
- `pkg/hpcparser/schedulers/lsf/parser.go` - Full LSF parser: Parse, Detect, Validate, helpers

## Decisions Made
- Used `${LSF_JOBID}` (not `${SLURM_JOB_ID}`) for %J variable expansion - the old parser/lsf.go incorrectly used Slurm variables; corrected to LSF-native
- mapLSFQueueToQOS sets both Queue and QoS on -q parse (heuristic: gpu queues -> high, urgent/express -> urgent, low/idle -> low, high/priority -> high)
- totalCores tracked via pointer in parseDirective so span can refine resource counts regardless of directive order

## Deviations from Plan

None - plan executed exactly as written.

One note: the old `pkg/parser/lsf.go` used `${SLURM_JOB_ID}` for %J expansion. The new implementation uses the LSF-native `${LSF_JOBID}` which is correct for an LSF parser (Rule 1 - Bug, caught during implementation review, corrected before any commit).

## Issues Encountered
None.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- LSF parser complete and verified with span/GPU/dependency/exclusive handling
- PBS parser (02-03) follows identical pattern - create types.go + parser.go in pkg/hpcparser/schedulers/pbs/
- Grid Engine parser (02-04) follows same pattern with #$ directive prefix and PE-based resource computation

---
*Phase: 02-existing-scheduler-validation*
*Completed: 2026-02-27*
