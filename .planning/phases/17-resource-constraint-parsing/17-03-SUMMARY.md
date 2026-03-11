---
phase: 17-resource-constraint-parsing
plan: 03
subsystem: parser
tags: [pbs, lsf, constraint, resource-parsing, hand-written-parser]

# Dependency graph
requires:
  - phase: 17-01
    provides: IR types (Chunk, Placement, ResourceRequirement, RusageEntry)
provides:
  - ParsePBSChunks for heterogeneous PBS select= directives
  - ParsePBSPlacement for PBS place= directives
  - ParseLSFResourceReq for LSF -R section[contents] strings
  - MergeLSFResourceReqs for combining multiple -R flags
affects: [17-04, 17-05, pbs-parser-integration, lsf-parser-integration]

# Tech tracking
tech-stack:
  added: []
  patterns: [bracket-matching extraction, colon-separated key=value parsing, multi-flag merging with semantic rules]

key-files:
  created:
    - pkg/hpcparser/constraint/pbs.go
    - pkg/hpcparser/constraint/pbs_test.go
    - pkg/hpcparser/constraint/lsf.go
    - pkg/hpcparser/constraint/lsf_test.go
  modified: []

key-decisions:
  - "PBS excl treated as arrangement when first, sharing when after another arrangement"
  - "LSF rusage duration/decay associate with preceding resource entry via streaming parse"
  - "LSF merge: select joined with &&, span/order/same use last-wins semantics"
  - "Unknown PBS chunk keys go to Custom map for site-specific resources"

patterns-established:
  - "Bracket-matching extraction: iterates string tracking depth for nested [] pairs"
  - "Streaming rusage parse: key=value tokens with duration/decay modifying current entry"

# Metrics
duration: 3min
completed: 2026-03-11
---

# Phase 17 Plan 03: PBS and LSF Constraint Parsers Summary

**Hand-written PBS chunk/placement and LSF resource requirement parsers with bracket extraction and multi-flag merging**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-11T18:51:14Z
- **Completed:** 2026-03-11T18:54:15Z
- **Tasks:** 2
- **Files modified:** 4

## Accomplishments
- PBS select= parser handles heterogeneous chunks with + separator, known fields, and custom resource keys
- PBS place= parser extracts arrangement, sharing, and group-by from colon-separated components
- LSF -R parser extracts section[contents] pairs via bracket matching with nesting support
- LSF rusage parser handles multiple resources with duration and decay modifiers
- MergeLSFResourceReqs combines multiple -R flags with semantic merge rules
- 31 table-driven tests covering normal cases, edge cases, and error handling

## Task Commits

Each task was committed atomically:

1. **Task 1: PBS chunk and placement parsers with tests** - `69cffe1` (feat)
2. **Task 2: LSF resource requirement parser with merging and tests** - `6c75324` (feat)

## Files Created/Modified
- `pkg/hpcparser/constraint/pbs.go` - ParsePBSChunks and ParsePBSPlacement functions
- `pkg/hpcparser/constraint/pbs_test.go` - 20 table-driven tests for PBS parsing
- `pkg/hpcparser/constraint/lsf.go` - ParseLSFResourceReq and MergeLSFResourceReqs functions
- `pkg/hpcparser/constraint/lsf_test.go` - 20 table-driven tests for LSF parsing and merging

## Decisions Made
- PBS `excl` is context-sensitive: treated as arrangement when appearing first, sharing when after another arrangement type
- LSF rusage parsing uses streaming approach where `duration` and `decay` tokens modify the most recent resource entry
- LSF merge semantics: `select` fields joined with ` && `, `rusage` entries concatenated, `span`/`order`/`same` use last-wins
- Unknown PBS chunk resource keys captured in `Custom` map for site-specific resources (arch, interconnect, software, license)

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- PBS and LSF constraint parsers ready for integration into respective scheduler parsers
- Combined with 17-02 Slurm constraint parser, all three major schedulers have constraint parsing
- Ready for 17-04 (integration) and 17-05 (verification)

---
*Phase: 17-resource-constraint-parsing*
*Completed: 2026-03-11*
