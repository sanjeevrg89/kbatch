---
phase: 01-core-architecture
plan: 02
subsystem: parser
tags: [go, errors, hpc, parsing]

# Dependency graph
requires: []
provides:
  - ErrorKind enum for  - ParseError struct with line number and field context
  - ValidationError struct for  - ErrorList for multi-error collection
affects: [slurm-parser, pbs-parser, lsf-parser, gridengine-parser]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Structured error types with ErrorKind enum
    - Error wrapping with errors.Is/As support
    - Multi-error collection pattern

key-files:
  created:
    - pkg/hpcparser/errors/errors.go
  modified: []

key-decisions:
  - "ErrorKind as string type for readability in debug output"
  - "ErrorList as slice type for efficient multi-error handling"
  - "Helper methods for common operations (AddError, AddWarning, AddSyntaxError)"

patterns-established:
  - "Error types include Line, Field, Kind, Message, Raw, Suggestion, Err"
  - "ValidationError separate from ParseError for Validate() output"
  - "ErrorList with filtering methods (OnlyErrors, OnlyWarnings, HasErrors, HasWarnings)"

# Metrics
duration: 0 min
completed: 2026-02-25
---

# Phase 1 Plan 2: Error Types Summary

**Structured error types with ErrorKind enum, ParseError struct with line numbers and field context, ValidationError struct, and ErrorList for multi-error collection.**

## Performance

- **Duration:** 0 min
- **Started:** 2026-02-25T12:29:15Z
- **Completed:** 2026-02-25T12:29:15Z
- **Tasks:** 1
- **Files modified:** 1

## Accomplishments
- ErrorKind enum distinguishes Error, Warning, SyntaxError, ValidationError types
- ParseError struct implements error interface with line number and field context
- ValidationError struct supports Validate() method output
- ErrorList enables collecting all errors during parsing for permissive mode
- Standard Go error wrapping with Unwrap() method for errors.Is/As compatibility

## Task Commits

Each task was committed atomically:

1. **Task 1: Create error types with context** - `f6742d7` (feat)

**Plan metadata:** `docs(01-02)` complete error types plan` (pending)

## Files Created/Modified
- `pkg/hpcparser/errors/errors.go` - Error types with ParseError, ValidationError, ErrorKind, ErrorList (220 lines)

## Decisions Made
- ErrorKind implemented as string type (not int) for better readability in error messages during debugging
- ErrorList implemented as []ParseError (slice type) for efficient appending and filtering operations
- Added helper methods (AddError, AddWarning, AddSyntaxError) for common error creation patterns

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None - implementation proceeded smoothly.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

Error types are place, ready for Plan 01-03 (Parser interface definition).
Parser implementations can use ParseError and ErrorList for structured error reporting.

---
*Phase: 01-core-architecture*
*Completed: 2026-02-25*
