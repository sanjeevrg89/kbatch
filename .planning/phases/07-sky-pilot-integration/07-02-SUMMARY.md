---
phase: 07-sky-pilot-integration
plan: 02
subsystem: infra
tags: [skypilot, subprocess, exec, streaming, cli-wrapper]

# Dependency graph
requires:
  - phase: 07-sky-pilot-integration
    provides: errors.go with ErrSkyNotFound sentinel error
provides:
  - Sky CLI subprocess runner with streaming stdout
  - Runner struct wrapping launch/status/cancel/logs/down
  - NewRunner constructor with exec.LookPath detection
affects: [07-sky-pilot-integration]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "os/exec StdoutPipe + bufio.Scanner for real-time line streaming"
    - "exec.LookPath for optional binary detection"
    - "Wrapped sentinel errors with install instructions"

key-files:
  created:
    - pkg/hpcparser/skypilot/runner.go
    - pkg/hpcparser/skypilot/runner_test.go
  modified: []

key-decisions:
  - "Always include --yes flag on launch/cancel/down to skip interactive prompts"
  - "Always include --down flag on launch for auto-terminate when job completes"
  - "runCapture as separate unexported method for future use (e.g., sky status parsing)"
  - "Mock testing via temp shell scripts that echo args and exit with configurable codes"

patterns-established:
  - "Runner pattern: struct with binary path + io.Writers, methods per CLI command"
  - "Error wrapping: 'sky <command> failed: <exit error>' for command context"

# Metrics
duration: 1min
completed: 2026-03-05
---

# Phase 7 Plan 2: Sky CLI Runner Summary

**Sky CLI subprocess wrapper with real-time streaming output for launch/status/cancel/logs/down commands**

## Performance

- **Duration:** 1 min
- **Started:** 2026-03-06T01:59:40Z
- **Completed:** 2026-03-06T02:00:51Z
- **Tasks:** 1
- **Files modified:** 2

## Accomplishments
- Runner struct wrapping all 5 sky CLI commands with correct argument construction
- Real-time stdout streaming via StdoutPipe + bufio.Scanner (line-by-line)
- exec.LookPath detection with ErrSkyNotFound wrapping and install instructions
- Exit code error propagation with sky command context
- 16 tests covering all commands, argument variations, streaming, and error cases

## Task Commits

Each task was committed atomically:

1. **Task 1: Create runner.go with sky CLI subprocess wrapper** - `de5f78c` (feat)

## Files Created/Modified
- `pkg/hpcparser/skypilot/runner.go` - Runner struct with Launch, Status, Cancel, Logs, Down methods plus runStreaming/runCapture
- `pkg/hpcparser/skypilot/runner_test.go` - 16 tests using mock shell scripts for argument verification, streaming, and error propagation

## Decisions Made
- Always append --yes to launch/cancel/down to avoid interactive prompts (sky CLI defaults to prompting)
- Always append --down to launch so clusters auto-terminate when job completes (per user autostop decision)
- Created runCapture as an unexported method for future use by commands that need to parse sky output
- Test approach uses real shell scripts in t.TempDir() rather than interface mocking for realistic subprocess testing

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Runner is ready for use by deploy, status, cancel, logs, and down CLI commands
- Integration with YAML generation (07-01, 07-03) will pipe generated YAML to Runner.Launch

---
*Phase: 07-sky-pilot-integration*
*Completed: 2026-03-05*
