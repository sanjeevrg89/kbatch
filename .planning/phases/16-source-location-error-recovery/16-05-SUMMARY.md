---
phase: 16
plan: 05
subsystem: cli
tags: [cli, diagnostics, formatting, tty]
depends_on:
  requires: ["16-02", "16-03"]
  provides: ["CLI diagnostic output with rich/compact/json formats"]
  affects: ["16-06"]
tech_stack:
  added: []
  patterns: ["stderr diagnostics, stdout data", "TTY-aware color detection"]
key_files:
  created:
    - cmd/hpcparser/parse_test.go
  modified:
    - cmd/hpcparser/parse.go
decisions:
  - id: "16-05-D1"
    decision: "Default format changed from json to rich"
    rationale: "Rich format provides compiler-style diagnostics which is the primary UX improvement"
  - id: "16-05-D2"
    decision: "Use golang.org/x/term for TTY detection"
    rationale: "Go 1.25 does not have os.File.IsTerminal(); x/term already an indirect dependency"
  - id: "16-05-D3"
    decision: "All formats output JobSpec to stdout, diagnostics to stderr"
    rationale: "Clean separation allows piping JobSpec while still seeing diagnostics"
metrics:
  duration: "4 min"
  completed: "2026-03-11"
---

# Phase 16 Plan 05: CLI Diagnostic Integration Summary

Integrated ParseDetailed and error formatters into the CLI parse command with TTY-aware compiler-style diagnostics.

## What Was Done

### Task 1: Update CLI parse command with diagnostic output and format modes
- Changed default `--format` from `json` to `rich`
- Added `rich` and `compact` as new valid format values
- Replaced `ParseWithDetection`/`Parse` calls with `ParseDetailedWithDetection`/`ParseDetailed` for rich results
- Diagnostics output to stderr using `hpcerrors.FormatRich`/`FormatCompact`/`FormatJSON` based on format
- TTY-aware color detection using `golang.org/x/term.IsTerminal`
- Exit code 0 for clean/warnings-only, exit code 1 for errors (partial result still on stdout)
- Empty JobSpec emitted even on total parse failure for consistent piping

### Task 2: CLI parse command tests
- 12 test cases covering all format modes, exit codes, stdin/file input, scheduler flags
- Integration tests using `exec.Command` to test the built binary (required due to `os.Exit` usage)
- `TestMain` builds binary once for entire test suite performance

## Format Behavior Matrix

| Format    | Stdout       | Stderr Diagnostics  | Color |
|-----------|-------------|---------------------|-------|
| rich      | JSON JobSpec | Compiler-style rich | TTY   |
| compact   | JSON JobSpec | file:line:col       | No    |
| json      | JSON JobSpec | JSON diagnostics    | No    |
| yaml      | YAML JobSpec | Compact diagnostics | No    |

## Commits

| Hash    | Description                                              |
|---------|----------------------------------------------------------|
| 5d32eb0 | feat(16-05): update CLI parse command with format modes  |
| d271209 | test(16-05): add CLI parse command tests                 |

## Deviations from Plan

None - plan executed exactly as written.

## Next Phase Readiness

All CLI diagnostic integration complete. Phase 16-06 (HTCondor/LoadLeveler ParseDetailed) can proceed independently.
