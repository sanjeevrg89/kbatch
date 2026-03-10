---
phase: 01-core-architecture
plan: 03
subsystem: api
tags: [parser, interface, registry, extensibility, detection]

# Dependency graph
requires:
  - phase: 01-01
    provides: JobSpec and Directive types for parser output
  - phase: 01-02
    provides: ValidationError type for validation results
provides:
  - Parser interface for all scheduler implementations
  - Registry pattern for explicit parser registration
  - ParseWithDetection for auto-detection and parsing
  - No global state, clean extensibility
affects: [slurm-parser, pbs-parser, lsf-parser, detection-logic]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - Interface-based parser abstraction
    - Registry pattern with explicit registration
    - Auto-detection with confidence scoring

key-files:
  created:
    - pkg/hpcparser/parser/interface.go
    - pkg/hpcparser/parser/registry.go
  modified: []

key-decisions:
  - "io.Reader as input type for maximum flexibility (files, strings, stdin)"
  - "Confidence scoring 0.0-1.0 for detection quality"
  - "Fallback to slurm parser when no high-confidence match"
  - "NoParserError for empty registry case"

patterns-established:
  - "Parser interface: Name(), Parse(), Detect(), Validate()"
  - "Registry: explicit registration, no global state"
  - "Detection: iterate parsers, highest confidence wins"

# Metrics
duration: 4min
completed: 2026-02-25
---

# Phase 1 Plan 3: Parser Interface and Registry Summary

**Interface-based parser abstraction with Registry pattern for extensible scheduler support**

## Performance

- **Duration:** 4 min
- **Started:** 2026-02-25T12:34:21Z
- **Completed:** 2026-02-25T12:38:02Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments
- Defined Parser interface with Name, Parse, Detect, Validate methods
- Implemented Registry pattern with explicit registration (no global state)
- Created ParseWithDetection for auto-detection and parsing in one call
- Added confidence scoring (0.0-1.0) for detection quality
- Implemented fallback to slurm when no high-confidence match

## Task Commits

Each task was committed atomically:

1. **Task 1: Define Parser interface** - `2355fe1` (feat)
2. **Task 2: Implement Registry pattern** - `67fbc1d` (feat)

**Plan metadata:** To be committed after SUMMARY creation

_Note: TDD tasks may have multiple commits (test → feat → refactor)_

## Files Created/Modified
- `pkg/hpcparser/parser/interface.go` - Parser interface with Name, Parse, Detect, Validate methods using io.Reader
- `pkg/hpcparser/parser/registry.go` - Registry pattern with NewRegistry, Register, Get, ParseWithDetection, List methods

## Decisions Made
- **io.Reader input type**: Chose io.Reader over string or []byte for maximum flexibility (supports files, strings, stdin)
- **Confidence scoring**: 0.0-1.0 scale where >0.5 is considered high-confidence, 1.0 is definitive match
- **Fallback behavior**: Falls back to slurm parser when no parser achieves >0.5 confidence, or first available if slurm not registered
- **Error type**: Created NoParserError for empty registry case instead of returning nil
- **Import aliasing**: Aliased errors package as hpcerrors to avoid conflict with stdlib errors

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- Parser interface ready for Slurm implementation (Phase 2)
- Registry pattern ready for use in CLI and library code
- Detection mechanism ready for scheduler-specific implementations
- All CORE-04 requirements met: no global state, explicit registration, clean extensibility

---
*Phase: 01-core-architecture*
*Completed: 2026-02-25*
