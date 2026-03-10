---
phase: 09-deployment-features
plan: 01
subsystem: skypilot
tags: [spot-instances, skypilot, yaml-generation, convert-options]

# Dependency graph
requires:
  - phase: 07-sky-pilot-integration
    provides: SkyResources, SkyTask, Convert, BuildYAMLDocument
  - phase: 08-cloud-provider-support
    provides: Infra parameter on Convert, GPU type mapping
provides:
  - UseSpot and JobRecovery fields on SkyResources
  - ConvertOptions struct for Convert API
  - use_spot and job_recovery YAML emission
  - MaxCost field on SkyTask
affects: [09-02, 09-03, 09-04, 09-05]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "ConvertOptions struct pattern for extensible Convert API"
    - "Conditional YAML field emission for optional features"

key-files:
  created: []
  modified:
    - "pkg/hpcparser/skypilot/resources.go"
    - "pkg/hpcparser/skypilot/convert.go"
    - "pkg/hpcparser/skypilot/yamlgen.go"
    - "pkg/hpcparser/skypilot/convert_test.go"
    - "pkg/hpcparser/skypilot/yamlgen_test.go"
    - "cmd/hpcparser/deploy.go"
    - "cmd/hpcparser/skyconfig.go"

key-decisions:
  - "ConvertOptions struct replaces separate infra parameter for cleaner extensibility"
  - "JobRecovery defaults to FAILOVER when spot enabled"
  - "MaxCost stored on SkyTask, emitted as comment since SkyPilot has no native field"

patterns-established:
  - "Options struct pattern: ConvertOptions groups related Convert parameters"
  - "Conditional YAML emission: use_spot/job_recovery only emitted when enabled"

# Metrics
duration: 15min
completed: 2026-03-07
---

# Phase 9 Plan 1: Spot Instance Data Model Summary

**Spot/preemptible instance data model with ConvertOptions struct, UseSpot/JobRecovery on SkyResources, and conditional YAML emission**

## Performance

- **Duration:** 15 min
- **Started:** 2026-03-08T02:24:02Z
- **Completed:** 2026-03-08T02:39:00Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments
- Added UseSpot and JobRecovery fields to SkyResources for spot instance support
- Created ConvertOptions struct replacing separate infra parameter for extensible API
- BuildYAMLDocument emits use_spot and job_recovery fields in correct SkyPilot order
- MaxCost field on SkyTask with informational comment in YAML output
- All 7 new tests pass, all existing tests preserved

## Task Commits

Each task was committed atomically:

1. **Task 1: Add spot fields to SkyResources and refactor Convert signature** - `7c66cb0` (feat)
2. **Task 2: Emit spot fields in YAML generation** - `12aaebb` (feat)

## Files Created/Modified
- `pkg/hpcparser/skypilot/resources.go` - Added UseSpot and JobRecovery fields to SkyResources
- `pkg/hpcparser/skypilot/convert.go` - Added ConvertOptions struct, refactored Convert signature
- `pkg/hpcparser/skypilot/yamlgen.go` - Added use_spot, job_recovery emission and MaxCost comment
- `pkg/hpcparser/skypilot/convert_test.go` - Updated all tests for ConvertOptions, added spot/cost tests
- `pkg/hpcparser/skypilot/yamlgen_test.go` - Added spot YAML emission and max cost comment tests
- `cmd/hpcparser/deploy.go` - Updated Convert caller to use ConvertOptions
- `cmd/hpcparser/skyconfig.go` - Updated Convert caller to use ConvertOptions

## Decisions Made
- ConvertOptions struct replaces separate infra parameter - cleaner API for adding future options
- JobRecovery defaults to "FAILOVER" when spot is enabled - standard SkyPilot recovery strategy
- MaxCost emitted as YAML comment on resources key since SkyPilot has no native max-cost field
- YAML field order: infra, cpus, memory, accelerators, disk_size, use_spot, job_recovery, autostop

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Spot data model in place for Plan 03 (deploy command enhancements with --spot flag)
- ConvertOptions struct ready for Plans 03-05 to add flags
- All existing functionality preserved with zero regressions

---
*Phase: 09-deployment-features*
*Completed: 2026-03-07*
