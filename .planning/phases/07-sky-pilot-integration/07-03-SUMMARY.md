---
phase: 07-sky-pilot-integration
plan: 03
subsystem: api
tags: [skypilot, yaml, conversion, cli, cobra]

# Dependency graph
requires:
  - phase: 07-01
    provides: "MapResources, SkyTask, BuildYAMLDocument, Warning types"
  - phase: 04-01
    provides: "CLI framework with cobra, registry pattern"
provides:
  - "Convert() function: JobSpec to SkyTask with provenance tracking"
  - "SanitizeClusterName() for Sky Pilot cluster naming"
  - "sky-config CLI subcommand for YAML generation"
  - "parseJobScript() helper for reuse by deploy command"
affects: [07-04, 07-05]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Provenance map from directive raw text to SkyTask fields"
    - "Warning accumulation pattern across Convert and MapResources"
    - "HPC command detection via regex for cloud compatibility warnings"

key-files:
  created:
    - "pkg/hpcparser/skypilot/convert.go"
    - "pkg/hpcparser/skypilot/convert_test.go"
    - "cmd/hpcparser/skyconfig.go"
  modified: []

key-decisions:
  - "Provenance built from explicit directives only (non-explicit defaults excluded)"
  - "HPC command regex detects srun, mpirun, mpiexec, ibrun, module load/purge/swap"
  - "SanitizeClusterName truncates to 40 chars with fallback to hpcparser-job"
  - "parseJobScript extracted as shared helper for sky-config and future deploy command"
  - "sky-config not registered in main.go yet (deferred to Plan 05)"

patterns-established:
  - "Convert pattern: accept JobSpec + sourceFile, return SkyTask + warnings"
  - "Provenance tracking: map SkyTask field names to source directive raw text"

# Metrics
duration: 3min
completed: 2026-03-06
---

# Phase 7 Plan 3: JobSpec-to-SkyTask Conversion Summary

**Convert function maps parsed HPC JobSpec to SkyTask with provenance tracking, plus sky-config CLI subcommand for YAML output**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-06T02:04:48Z
- **Completed:** 2026-03-06T02:07:26Z
- **Tasks:** 2
- **Files modified:** 3

## Accomplishments
- Convert() transforms any parsed JobSpec into a SkyTask with correct resource mapping via MapResources
- Provenance map links each SkyTask field (name, cpus, memory, accelerators, walltime) to source directive raw text
- Warnings generated for multi-node jobs, HPC commands in script body, array jobs, and unmappable constraints
- sky-config CLI subcommand outputs valid Sky Pilot YAML to stdout with provenance comments

## Task Commits

Each task was committed atomically:

1. **Task 1: Create convert.go with JobSpec-to-SkyTask conversion** - `494b491` (feat)
2. **Task 2: Create sky-config CLI subcommand** - `c56d6c9` (feat)

## Files Created/Modified
- `pkg/hpcparser/skypilot/convert.go` - Convert(), SanitizeClusterName(), provenance map builder
- `pkg/hpcparser/skypilot/convert_test.go` - 13 test cases for conversion and sanitization
- `cmd/hpcparser/skyconfig.go` - sky-config subcommand with parseJobScript helper

## Decisions Made
- Provenance map only includes explicit directives (defaulted values excluded) to show genuine source tracing
- HPC command detection uses compiled regex for srun, mpirun, mpiexec, ibrun, module load/purge/swap
- SanitizeClusterName truncates at 40 chars, removes trailing hyphens, falls back to "hpcparser-job"
- Extracted parseJobScript as shared helper anticipating reuse by deploy command in Plan 04

## Deviations from Plan
None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Convert and sky-config ready for integration testing
- sky-config command not yet registered in main.go (deferred to Plan 05 per plan)
- parseJobScript helper ready for deploy command in Plan 04

---
*Phase: 07-sky-pilot-integration*
*Completed: 2026-03-06*
