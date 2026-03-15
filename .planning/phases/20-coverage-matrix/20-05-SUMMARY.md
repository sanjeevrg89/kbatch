---
phase: 20-coverage-matrix
plan: 05
subsystem: cli
tags: [cobra, coverage, cli, ci-gate, verify]

requires:
  - phase: 20-03
    provides: "Coverage registry with all 6 scheduler reporters"
  - phase: 20-04
    provides: "Coverage formatters (markdown, JSON, matrix, summary)"
provides:
  - "hpcparser coverage CLI command with markdown/JSON output"
  - "hpcparser coverage matrix subcommand for equivalence grid"
  - "--verify CI gate mode for untested directive detection"
  - "--scheduler, --status, --format, --concept filtering"
affects: []

tech-stack:
  added: []
  patterns:
    - "Coverage CLI follows envvar_cmd.go pattern (parent + subcommands)"
    - "PersistentFlags for shared flags across parent/subcommands"

key-files:
  created:
    - "cmd/hpcparser/coverage_cmd.go"
    - "cmd/hpcparser/coverage_cmd_test.go"
  modified:
    - "cmd/hpcparser/main.go"

key-decisions:
  - "Single scheduler JSON returns object, all schedulers returns array"
  - "coverageSummary struct duplicated in CLI for JSON serialization independence"
  - "Verify mode prints gaps to stderr and uses os.Exit(1) for CI integration"
  - "Concept filter uses case-insensitive substring match for ergonomics"

patterns-established:
  - "Coverage CLI pattern: registry -> entries -> scan -> filter -> format"

duration: 3min
completed: 2026-03-14
---

# Phase 20 Plan 05: Coverage CLI Summary

**Cobra CLI `hpcparser coverage` command with per-scheduler tables, equivalence matrix, JSON output, status/scheduler filtering, and --verify CI gate**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-15T03:12:52Z
- **Completed:** 2026-03-15T03:17:00Z
- **Tasks:** 2
- **Files modified:** 3

## Accomplishments
- `hpcparser coverage` shows all 6 schedulers with summary stats (markdown default)
- `hpcparser coverage --scheduler slurm --format json` outputs structured JSON
- `hpcparser coverage matrix` shows cross-scheduler equivalence grid
- `hpcparser coverage --verify` exits non-zero when untested directives exist
- 11 tests covering all flags, filters, and error paths

## Task Commits

Each task was committed atomically:

1. **Task 1: Coverage CLI command with filters and verify mode** - `d1dfb71` (feat)
2. **Task 2: CLI coverage command tests** - `3ddd632` (test)

## Files Created/Modified
- `cmd/hpcparser/coverage_cmd.go` - Coverage and matrix CLI commands with all flags
- `cmd/hpcparser/coverage_cmd_test.go` - 11 tests for CLI coverage commands
- `cmd/hpcparser/main.go` - Added coverageCmd registration

## Decisions Made
- Single scheduler JSON returns object; all schedulers returns JSON array for ergonomic consumption
- coverageSummary struct duplicated in CLI (not reusing format.go's unexported summaryStats) for serialization independence
- Verify mode prints gap list to stderr and calls os.Exit(1) for CI pipeline integration
- Concept filter uses case-insensitive substring match for user ergonomics

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- All 5 plans in Phase 20 (Coverage Matrix) are complete
- v2.0 implementation is complete across all phases (16-20)

---
*Phase: 20-coverage-matrix*
*Completed: 2026-03-14*
