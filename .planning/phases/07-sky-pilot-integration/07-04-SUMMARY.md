---
phase: 07-sky-pilot-integration
plan: 04
subsystem: cli
tags: [cobra, skypilot, deploy, lifecycle, cli]

# Dependency graph
requires:
  - phase: 07-01
    provides: "Resource mapping and YAML generation (SkyTask, BuildYAMLDocument)"
  - phase: 07-02
    provides: "Sky CLI runner (Launch, Status, Cancel, Logs methods)"
provides:
  - "deploy subcommand: parse -> convert -> confirm -> launch pipeline"
  - "status/cancel/logs lifecycle wrapper commands"
  - "requireSky() helper for graceful sky CLI detection"
affects: ["07-05"]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Cobra subcommand pattern for sky CLI wrappers"
    - "requireSky() shared helper for CLI availability check"

key-files:
  created:
    - cmd/hpcparser/deploy.go
    - cmd/hpcparser/status.go
    - cmd/hpcparser/cancel.go
    - cmd/hpcparser/logs.go
  modified: []

key-decisions:
  - "deploy checks sky CLI only after confirmation (dry-run works without sky installed)"
  - "Cluster name fallback chain: --cluster flag -> job name -> filename -> hpcparser-job"
  - "Commands defined but NOT registered in main.go (deferred to Plan 05)"

patterns-established:
  - "Lifecycle commands as thin Cobra wrappers around Runner methods"

# Metrics
duration: 1min
completed: 2026-03-06
---

# Phase 7 Plan 4: CLI Deploy & Lifecycle Commands Summary

**Four Cobra subcommands (deploy, status, cancel, logs) bridging HPC script parsing to Sky Pilot cloud execution**

## Performance

- **Duration:** 1 min
- **Started:** 2026-03-06T02:05:09Z
- **Completed:** 2026-03-06T02:06:29Z
- **Tasks:** 2
- **Files created:** 4

## Accomplishments
- Deploy command with full pipeline: parse script, convert to SkyTask, show resource summary, prompt y/N, write temp YAML, stream sky launch
- Dry-run mode that shows generated YAML without requiring sky CLI
- Three lifecycle wrapper commands (status, cancel, logs) for managing launched clusters
- Shared requireSky() helper with user-friendly install instructions

## Task Commits

Each task was committed atomically:

1. **Task 1: Create deploy.go with confirmation prompt and streaming launch** - `b110aa8` (feat)
2. **Task 2: Create status.go, cancel.go, and logs.go lifecycle commands** - `7a38e90` (feat)

## Files Created/Modified
- `cmd/hpcparser/deploy.go` - Deploy subcommand: parse, convert, confirm, launch pipeline with --dry-run and --cluster flags
- `cmd/hpcparser/status.go` - Status subcommand wrapping sky status with optional cluster name
- `cmd/hpcparser/cancel.go` - Cancel subcommand wrapping sky cancel with --yes and optional job-id
- `cmd/hpcparser/logs.go` - Logs subcommand wrapping sky logs with --follow/-f flag

## Decisions Made
- deploy checks sky CLI availability only after user confirms (so --dry-run works without sky installed)
- Cluster name fallback chain: --cluster flag -> sanitized job name -> sanitized filename -> "hpcparser-job"
- Commands are defined but NOT registered in main.go yet (Plan 05 handles wiring)

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- All four CLI commands ready for registration in main.go (Plan 05)
- Commands depend on convert.go (07-03) which completed in parallel
- Integration testing can proceed once commands are wired up

---
*Phase: 07-sky-pilot-integration*
*Completed: 2026-03-06*
