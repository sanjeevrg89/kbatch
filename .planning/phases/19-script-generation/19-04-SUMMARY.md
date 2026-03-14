---
phase: 19-script-generation
plan: 04
subsystem: cli
tags: [cobra, convert, round-trip, cross-scheduler, generator, parser]

# Dependency graph
requires:
  - phase: 19-02
    provides: Slurm/PBS/LSF generators with Generate() interface
  - phase: 19-03
    provides: GE/HTCondor/LL generators + RegisterAllGenerators registry
provides:
  - CLI convert command for cross-scheduler script conversion
  - Round-trip correctness tests validating parse->generate->parse fidelity
affects: [20-cicd-packaging]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "CLI convert pattern: parse source -> generate target via dual registries"
    - "Round-trip testing: double round-trip (A->B->A) for cross-scheduler validation"
    - "Memory normalization to MB for semantic equivalence comparison"

key-files:
  created:
    - cmd/hpcparser/convert.go
    - cmd/hpcparser/convert_test.go
    - pkg/hpcparser/generator/roundtrip_test.go
  modified:
    - cmd/hpcparser/main.go

key-decisions:
  - "Convert command uses lazy-initialized genRegistry separate from parser registry"
  - "stdin requires --from flag since auto-detection needs file context"
  - "--to is a required flag enforced by cobra.MarkFlagRequired"
  - "Round-trip tests use external test package (generator_test) to avoid circular deps with schedulers"
  - "Memory comparison normalizes to MB integer for unit-agnostic equivalence"

patterns-established:
  - "Dual registry pattern: parser.Registry + generator.GeneratorRegistry for convert operations"
  - "Double round-trip testing: A->B->A validates cross-scheduler fidelity"

# Metrics
duration: 4min
completed: 2026-03-14
---

# Phase 19 Plan 04: CLI Convert + Round-Trip Tests Summary

**CLI convert command with --to/--from/--output/--strict flags plus round-trip correctness tests across Slurm/PBS/LSF schedulers**

## Performance

- **Duration:** 4 min
- **Started:** 2026-03-14T16:10:57Z
- **Completed:** 2026-03-14T16:14:46Z
- **Tasks:** 2
- **Files modified:** 4

## Accomplishments
- CLI convert command supporting all 6 schedulers as source and target
- Auto-detection of source scheduler from file content, explicit --from for stdin
- Round-trip tests proving semantic equivalence through parse->generate->parse cycles
- Cross-scheduler double round-trips (Slurm->PBS->Slurm, Slurm->LSF->Slurm) pass

## Task Commits

Each task was committed atomically:

1. **Task 1: CLI convert command** - `f1815ce` (feat)
2. **Task 2: Round-trip correctness tests** - `ae17833` (test)

## Files Created/Modified
- `cmd/hpcparser/convert.go` - CLI convert command with --to, --from, --output, --strict flags
- `cmd/hpcparser/convert_test.go` - 11 tests covering all conversion paths and edge cases
- `cmd/hpcparser/main.go` - Added convertCmd to root command
- `pkg/hpcparser/generator/roundtrip_test.go` - Round-trip and double round-trip correctness tests

## Decisions Made
- Convert command uses lazy-initialized genRegistry (separate from parser registry) for clean separation
- stdin requires --from flag because auto-detection needs file-level context
- Round-trip tests use external test package (generator_test) to avoid circular dependency with schedulers package
- Memory comparison normalizes all units to MB integers for semantic equivalence (8G == 8192M)

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
None.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Phase 19 (Script Generation) is now complete with all 4 plans delivered
- All generators implemented, registered, and tested with round-trip correctness
- CLI supports parse, detect, validate, convert, and sky-config workflows
- Ready for Phase 20 (CI/CD Packaging)

---
*Phase: 19-script-generation*
*Completed: 2026-03-14*
