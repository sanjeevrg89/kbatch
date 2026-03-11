---
phase: 17-resource-constraint-parsing
plan: 04
subsystem: parser
tags: [slurm, pbs, lsf, constraint, integration, ast, chunks, placement, resource-req]

# Dependency graph
requires:
  - phase: 17-02
    provides: Slurm constraint grammar and ParseSlurmConstraint function
  - phase: 17-03
    provides: PBS ParsePBSChunks/ParsePBSPlacement and LSF ParseLSFResourceReq/MergeLSFResourceReqs
provides:
  - End-to-end constraint parsing wired into Slurm, PBS, and LSF scheduler parsers
  - ConstraintExpr populated on Slurm JobSpec from real scripts
  - Chunks and Placement populated on PBS JobSpec from select= and place= directives
  - ResourceReq populated on LSF JobSpec from -R directives with multi-line merging
affects: [17-05, phase-18]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Graceful degradation: constraint parse failures produce warnings, not errors"
    - "Dual population: backward-compat flat fields AND structured AST/objects populated together"
    - "Post-loop merge pattern for LSF -R accumulation"

key-files:
  modified:
    - pkg/hpcparser/schedulers/slurm/parser.go
    - pkg/hpcparser/schedulers/slurm/parser_test.go
    - pkg/hpcparser/schedulers/pbs/parser.go
    - pkg/hpcparser/schedulers/pbs/parser_test.go
    - pkg/hpcparser/schedulers/lsf/parser.go
    - pkg/hpcparser/schedulers/lsf/parser_test.go

key-decisions:
  - "Constraint parse failures produce warnings not errors -- graceful degradation preserves backward-compat Constraints string"
  - "LSF -R values accumulated during scan loop, parsed and merged post-loop to handle multi-line -R"
  - "LSF -R quote stripping applied before parsing (common #BSUB -R \"...\" pattern)"

patterns-established:
  - "Integration wiring: import constraint package, call parser in switch case, record success or warning diagnostic"
  - "Dual population: set flat field first, then attempt structured parse"

# Metrics
duration: 5min
completed: 2026-03-11
---

# Phase 17 Plan 04: Constraint Parser Integration Summary

**Wired constraint parsers into Slurm/PBS/LSF scheduler parsers for end-to-end structured constraint population with graceful degradation**

## Performance

- **Duration:** 5 min
- **Started:** 2026-03-11T18:56:25Z
- **Completed:** 2026-03-11T19:01:25Z
- **Tasks:** 2
- **Files modified:** 6

## Accomplishments
- Slurm parser populates both Constraints string and ConstraintExpr AST from --constraint values
- PBS parser populates Chunks from heterogeneous select= directives and Placement from place= directives
- LSF parser accumulates multiple -R flags, parses each, and merges into single ResourceReq
- All constraint parse failures produce warnings (not errors) preserving backward compatibility
- Integration tests verify end-to-end behavior for all three schedulers

## Task Commits

Each task was committed atomically:

1. **Task 1: Wire Slurm constraint parser** - `d03f848` (feat)
2. **Task 2: Wire PBS chunk/placement and LSF resource req parsers** - `fe29f81` (feat)

## Files Created/Modified
- `pkg/hpcparser/schedulers/slurm/parser.go` - Import constraint pkg, call ParseSlurmConstraint in Constraints case
- `pkg/hpcparser/schedulers/slurm/parser_test.go` - Integration tests: testdata/009, complex OR, invalid, single feature
- `pkg/hpcparser/schedulers/pbs/parser.go` - Import constraint pkg, add ParsePBSChunks in select case, add place case
- `pkg/hpcparser/schedulers/pbs/parser_test.go` - Integration tests: heterogeneous chunks, single chunk, scatter:excl, pack:group
- `pkg/hpcparser/schedulers/lsf/parser.go` - Import constraint pkg, accumulate -R values, post-loop parse/merge
- `pkg/hpcparser/schedulers/lsf/parser_test.go` - Integration tests: single -R, multiple -R merge, rusage, backward compat

## Decisions Made
- Constraint parse failures produce warnings not errors -- ensures backward-compat Constraints string is always available even when AST parsing fails
- LSF -R values are accumulated during the scan loop and parsed/merged post-loop, since multiple -R directives need to be combined
- LSF -R values have surrounding quotes stripped before parsing (common `#BSUB -R "..."` pattern in real scripts)

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] LSF -R quote stripping**
- **Found during:** Task 2 (LSF resource requirement integration)
- **Issue:** LSF scripts commonly write `#BSUB -R "select[mem>4000]"` with quotes, but ParseLSFResourceReq expects unquoted content
- **Fix:** Added `strings.Trim(rVal, "\"'")` before passing to constraint parser
- **Files modified:** pkg/hpcparser/schedulers/lsf/parser.go
- **Verification:** All LSF integration tests pass
- **Committed in:** fe29f81 (Task 2 commit)

---

**Total deviations:** 1 auto-fixed (1 bug)
**Impact on plan:** Essential for correctness with real LSF scripts. No scope creep.

## Issues Encountered
None

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- All constraint parsers are wired end-to-end into scheduler parsers
- Phase 17-05 (Python SDK integration) already completed in Wave 2
- Phase 17 is now complete -- all 5 plans executed

---
*Phase: 17-resource-constraint-parsing*
*Completed: 2026-03-11*
