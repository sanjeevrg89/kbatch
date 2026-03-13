---
phase: 18-environment-variable-resolution
plan: 04
subsystem: parser
tags: [envvar, detection, cli, cobra, cross-reference]

# Dependency graph
requires:
  - phase: 18-01
    provides: "VarTable with dual-index maps, EnvVarEntry, SchedulerID, VarClass types"
  - phase: 18-02
    provides: "Detect() function with single-quote masking and comment skipping"
provides:
  - "All 6 parsers auto-populate DetectedVars on JobSpec during parsing"
  - "CLI hpcparser envvar lookup subcommand for variable cross-reference"
  - "CLI hpcparser envvar list subcommand for variable listing"
affects: [19-warning-generation, sdk-python-envvar]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Read-all-then-scan pattern for parsers that need full content for post-parse analysis"

key-files:
  created:
    - "cmd/hpcparser/envvar_cmd.go"
    - "pkg/hpcparser/schedulers/slurm/envvar_integration_test.go"
  modified:
    - "pkg/hpcparser/schedulers/slurm/parser.go"
    - "pkg/hpcparser/schedulers/pbs/parser.go"
    - "pkg/hpcparser/schedulers/lsf/parser.go"
    - "pkg/hpcparser/schedulers/gridengine/parser.go"
    - "pkg/hpcparser/schedulers/htcondor/parser.go"
    - "pkg/hpcparser/schedulers/loadleveler/parser.go"
    - "cmd/hpcparser/main.go"

key-decisions:
  - "Scanner-based parsers switched to read-all-then-scan to provide full content to envvar.Detect"
  - "Detection is always-on (no opt-in flag) since regex scan is lightweight"
  - "HTCondor reuses existing text variable from io.ReadAll (no extra read needed)"

patterns-established:
  - "Read-all-then-scan: when post-parse analysis needs full content, read all input first then wrap in strings.NewReader for scanner"

# Metrics
duration: 6min
completed: 2026-03-13
---

# Phase 18 Plan 04: Parser Integration and CLI Summary

**All 6 scheduler parsers auto-populate DetectedVars via envvar.Detect, plus CLI envvar lookup/list subcommands for interactive cross-reference queries**

## Performance

- **Duration:** 6 min
- **Started:** 2026-03-13T03:58:21Z
- **Completed:** 2026-03-13T04:04:00Z
- **Tasks:** 2
- **Files modified:** 9

## Accomplishments
- All 6 parsers (Slurm, PBS, LSF, GridEngine, HTCondor, LoadLeveler) call envvar.Detect() at end of ParseDetailed, auto-populating spec.DetectedVars
- CLI `hpcparser envvar lookup <var>` resolves variables across schedulers with --source, --target, --json flags
- CLI `hpcparser envvar list` displays all known variables with --scheduler, --class, --json filters
- Integration tests verify detection of runtime vs derivable vars, single-quote masking, and backward compat via Parse()

## Task Commits

Each task was committed atomically:

1. **Task 1: Wire detection into all 6 parsers** - `4ec28b6` (feat)
2. **Task 2: CLI envvar lookup subcommand** - `6ba9ba5` (feat)

## Files Created/Modified
- `pkg/hpcparser/schedulers/slurm/parser.go` - Added envvar import and Detect call after parse
- `pkg/hpcparser/schedulers/pbs/parser.go` - Added envvar import and Detect call after parse
- `pkg/hpcparser/schedulers/lsf/parser.go` - Added envvar import and Detect call after parse
- `pkg/hpcparser/schedulers/gridengine/parser.go` - Added envvar import and Detect call after parse
- `pkg/hpcparser/schedulers/htcondor/parser.go` - Added envvar import and Detect call after parse
- `pkg/hpcparser/schedulers/loadleveler/parser.go` - Added envvar import and Detect call after parse
- `pkg/hpcparser/schedulers/slurm/envvar_integration_test.go` - Integration tests for DetectedVars
- `cmd/hpcparser/envvar_cmd.go` - envvar lookup and list CLI subcommands
- `cmd/hpcparser/main.go` - Registered envvarCmd

## Decisions Made
- Scanner-based parsers now use read-all-then-scan pattern (io.ReadAll + strings.NewReader) to provide full content string for envvar.Detect; this is a minor change that does not affect parsing behavior since bufio.Scanner already buffers internally
- Detection runs on full script content (not just ScriptBody) to also catch variables referenced in directive values

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Phase 18 (Environment Variable Resolution) is now complete (all 4 plans done)
- DetectedVars populated on every parse, ready for Phase 19 warning generation
- CLI cross-reference tools available for interactive use
- No blockers

---
*Phase: 18-environment-variable-resolution*
*Completed: 2026-03-13*
