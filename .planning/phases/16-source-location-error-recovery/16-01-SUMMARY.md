---
phase: 16-source-location-error-recovery
plan: 01
subsystem: parser
tags: [ir, source-tracking, diagnostics, error-recovery, go-interfaces]

# Dependency graph
requires:
  - phase: v1.0 core architecture
    provides: ir.JobSpec, ir.Directive, errors.ParseError, parser.Parser, parser.Registry
provides:
  - SourceLoc and FieldOrigin types for precise source tracking
  - ParseResult with diagnostics, coverage, and field origin
  - Severity (Error/Warning/Info) and FieldStatus (Success/Default/Failed) enums
  - DetailedParser interface with ParseDetailed method
  - ParseOption/WithSourceTracking functional options
  - Registry ParseDetailedWithDetection and ParseDetailed methods
affects:
  - 16-02 (Slurm DetailedParser implementation)
  - 16-03 (PBS DetailedParser implementation)
  - 16-04 (error recovery engine)
  - 16-05 (coverage reporting)
  - 16-06 (diagnostic formatting)

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Opt-in source tracking via nil FieldOrigin map gate"
    - "Separate ParseOption (per-call) vs Option (construction-time) patterns"
    - "DetailedParser as backward-compatible interface extension via type assertion"

key-files:
  created:
    - pkg/hpcparser/ir/sourceloc.go
    - pkg/hpcparser/ir/parseresult.go
  modified:
    - pkg/hpcparser/ir/directive.go
    - pkg/hpcparser/errors/errors.go
    - pkg/hpcparser/parser/interface.go
    - pkg/hpcparser/parser/options.go
    - pkg/hpcparser/parser/registry.go

key-decisions:
  - "Severity iota order: Error=0 (zero-value is most serious), Warning=1, Info=2"
  - "ParseResult uses single Diagnostics list filtered by severity at access time (not separate lists)"
  - "RecordSuccess populates FieldOrigin only when map is non-nil (opt-in gate for WithSourceTracking)"
  - "KindInfo inserted between KindError and KindValidationError (KindValidationError renumbered to 3)"

patterns-established:
  - "Per-call options: ParseOption func(*ParseOptions) separate from construction Option func(*ParserConfig)"
  - "DetailedParser fallback: Registry methods type-assert, fall back to basic Parse wrapping result"
  - "Coverage tracking: ensureCoverage() lazy-initializes ParseCoverage on first use"

# Metrics
duration: 5min
completed: 2026-03-10
---

# Phase 16 Plan 01: Foundation Types Summary

**SourceLoc/ParseResult/DetailedParser type system with opt-in source tracking and backward-compatible interface extension**

## Performance

- **Duration:** 5 min
- **Started:** 2026-03-11T03:09:05Z
- **Completed:** 2026-03-11T03:13:40Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments
- Complete type system for source location tracking (SourceLoc, FieldOrigin, ParseResult, ParseDiagnostic, ParseCoverage)
- Backward-compatible extensions to Directive (Column/EndColumn) and ParseError (Column/EndColumn/Suggestion)
- DetailedParser interface with opt-in ParseOption system separate from construction-time options
- Registry methods for detailed parsing with auto-detection fallback

## Task Commits

Each task was committed atomically:

1. **Task 1: Create SourceLoc, FieldOrigin, ParseResult, ParseDiagnostic, ParseCoverage types** - `2422e63` (feat)
2. **Task 2: Extend Directive, ParseError, and parser interfaces** - `ef1c854` (feat)

## Files Created/Modified
- `pkg/hpcparser/ir/sourceloc.go` - SourceLoc and FieldOrigin types with String()/IsZero() methods
- `pkg/hpcparser/ir/parseresult.go` - ParseResult, ParseDiagnostic, Severity, FieldStatus, ParseCoverage with helper methods
- `pkg/hpcparser/ir/directive.go` - Added Column/EndColumn fields to Directive struct
- `pkg/hpcparser/errors/errors.go` - Added KindInfo, Column/EndColumn/Suggestion to ParseError, OnlyInfo() to ErrorList
- `pkg/hpcparser/parser/interface.go` - Added DetailedParser interface
- `pkg/hpcparser/parser/options.go` - Added ParseOption, ParseOptions, WithSourceTracking, ApplyParseOptions
- `pkg/hpcparser/parser/registry.go` - Added ParseDetailedWithDetection and ParseDetailed methods

## Decisions Made
- Severity iota order puts Error=0 so zero-value defaults to most serious level
- Single Diagnostics list with filtering methods (Errors/Warnings/Info) rather than separate lists
- KindInfo added between KindError and KindValidationError in the Kind iota
- RecordSuccess uses nil-check on FieldOrigin map as the opt-in gate for source tracking

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
- Pre-existing test failures in several packages (slurm, lsf, skypilot, register_test, fuzz_test) -- these reference undefined symbols and are unrelated to this plan's changes. Verified by stashing changes and confirming identical failures on base.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- All foundation types compile and are ready for plans 02-06 to implement behavior
- DetailedParser interface ready for Slurm and PBS implementations (plans 02-03)
- ParseResult helper methods ready for error recovery engine (plan 04)

---
*Phase: 16-source-location-error-recovery*
*Completed: 2026-03-10*
