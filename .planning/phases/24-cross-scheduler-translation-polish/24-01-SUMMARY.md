---
phase: 24-cross-scheduler-translation-polish
plan: 01
subsystem: hpcparser
tags: [go, generator, diagnostics, ir, slurm, pbs, lsf, gridengine, htcondor, loadleveler]

# Dependency graph
requires:
  - phase: 22-array-spec-parsing
    provides: ArraySpec type with Throttle field used in diagnostic messages
  - phase: 23-dependency-expression
    provides: DependencyExpr with Or/Not/And ops checked by diagnostic collectors
provides:
  - DetailedGenerator interface with GenerateDetailed(spec, opts...) -> (*GenerateResult, error)
  - GenerateResult struct holding Script and []ir.ParseDiagnostic
  - GeneratorRegistry.GenerateDetailed dispatch with DetailedGenerator type-assertion fallback
  - GenerateDetailed implementations in all 6 scheduler generators (slurm, pbs, lsf, gridengine, htcondor, loadleveler)
  - Structured SeverityWarning diagnostics for: throttle loss, OR/NOT dep loss, count-only arrays, no-array-support, dep-type loss
  - GenerateConfig.Strict causes GenerateDetailed to return error on any lossy translation
affects:
  - 24-02-PLAN (equivalence matrix - can now use GenerateDetailed for round-trip fidelity checks)
  - 24-03-PLAN (cross-scheduler typo patterns)
  - 24-04-PLAN
  - 24-05-PLAN

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Thin wrapper pattern: Generate() delegates to GenerateDetailed() and extracts Script, avoiding duplication"
    - "Diagnostic collector pattern: recursive tree walker functions (collectXxxDepDiags) separate diagnostic emission from serialization"
    - "Strict mode gate: if cfg.Strict && len(diags) > 0, return error with first diagnostic message"

key-files:
  created: []
  modified:
    - pkg/hpcparser/generator/interface.go
    - pkg/hpcparser/generator/registry.go
    - pkg/hpcparser/schedulers/slurm/generator.go
    - pkg/hpcparser/schedulers/pbs/generator.go
    - pkg/hpcparser/schedulers/lsf/generator.go
    - pkg/hpcparser/schedulers/gridengine/generator.go
    - pkg/hpcparser/schedulers/htcondor/generator.go
    - pkg/hpcparser/schedulers/loadleveler/generator.go

key-decisions:
  - "Generate() wraps GenerateDetailed() as a thin delegator - avoids duplicating generation logic"
  - "Diagnostic collector functions are standalone helpers (collectSlurmDepDiags etc.) not methods - enables easy unit testing"
  - "LSF emits zero diagnostics by design - it natively supports AND/OR/NOT dep expressions and all array features"
  - "HTCondor emits dependency diagnostic unconditionally when DependencyExpr is present (comment-only is always lossy)"
  - "HTCondor emits throttle diagnostic only when ArraySpec.Throttle > 0 (separate from array spec shape diagnostic)"

patterns-established:
  - "DetailedGenerator interface: all new generator capability should be added here first, then Generate wraps it"
  - "SeverityWarning for lossy translations: never SeverityError in diagnostics (strict mode converts to error at return)"

# Metrics
duration: 7min
completed: 2026-03-17
---

# Phase 24 Plan 01: DetailedGenerator Interface & Lossy Translation Diagnostics Summary

**DetailedGenerator interface wired to all 6 schedulers, emitting structured ir.ParseDiagnostic warnings for every lossy translation with strict-mode error escalation**

## Performance

- **Duration:** ~7 min
- **Started:** 2026-03-17T16:43:58Z
- **Completed:** 2026-03-17T16:50:09Z
- **Tasks:** 2
- **Files modified:** 8

## Accomplishments
- Added `GenerateResult` struct and `DetailedGenerator` interface to `pkg/hpcparser/generator/interface.go`
- Added `GeneratorRegistry.GenerateDetailed` with `DetailedGenerator` type-assertion and plain `Generator` fallback
- Refactored all 6 generators to delegate `Generate` to `GenerateDetailed` (thin wrapper pattern), eliminating code duplication
- Each generator now emits structured `ir.ParseDiagnostic` entries for every lossy translation alongside the existing `# WARNING:` comment strings

## Task Commits

Each task was committed atomically:

1. **Task 1: Define DetailedGenerator interface and wire GeneratorRegistry** - `7a8414b` (feat)
2. **Task 2: Implement GenerateDetailed in all 6 scheduler generators** - `24fbb7e` (feat)

**Plan metadata:** (docs commit follows)

## Files Created/Modified
- `pkg/hpcparser/generator/interface.go` - Added GenerateResult struct and DetailedGenerator interface
- `pkg/hpcparser/generator/registry.go` - Added GenerateDetailed dispatch method
- `pkg/hpcparser/schedulers/slurm/generator.go` - GenerateDetailed + collectSlurmDepDiags (OR/NOT dep warnings)
- `pkg/hpcparser/schedulers/pbs/generator.go` - GenerateDetailed + collectPBSDepDiags (throttle + OR/NOT dep warnings)
- `pkg/hpcparser/schedulers/lsf/generator.go` - GenerateDetailed (no diagnostics; LSF is most expressive)
- `pkg/hpcparser/schedulers/gridengine/generator.go` - GenerateDetailed + collectSGEDepDiags (non-afterok dep type warnings)
- `pkg/hpcparser/schedulers/htcondor/generator.go` - GenerateDetailed (dep comment-only warning + array shape/throttle warnings)
- `pkg/hpcparser/schedulers/loadleveler/generator.go` - GenerateDetailed + collectLLDepDiags (no-array-support + OR/NOT dep warnings)

## Decisions Made
- `Generate()` delegates to `GenerateDetailed()` as a thin wrapper - avoids duplicating all generation logic in two methods
- Diagnostic collector functions are standalone recursive helpers rather than methods - keeps them focused and independently testable
- LSF emits zero diagnostics by design - it natively supports AND/OR/NOT dependency boolean expressions and all array features
- HTCondor emits a dependency diagnostic unconditionally whenever `DependencyExpr` is present (the comment-only output is always lossy)
- Strict mode gates at the `return` statement: `if cfg.Strict && len(diags) > 0 { return nil, error }` - single pattern across all 6 generators

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
Pre-existing HTCondor parser/detection test failures (TestHTCondorDetection, TestParseDAGFile, TestDetectSubmitFile, TestUniverseWorkloadMapping) were present before this plan and are unrelated to the generator changes. All generator-specific tests pass.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- `DetailedGenerator` interface is fully wired; downstream plans (24-02 through 24-05) can call `registry.GenerateDetailed()` and inspect structured diagnostics
- Strict mode is available for use in translation validation pipelines
- No blockers

---
*Phase: 24-cross-scheduler-translation-polish*
*Completed: 2026-03-17*
