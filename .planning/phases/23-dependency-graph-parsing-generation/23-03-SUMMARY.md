---
phase: 23-dependency-graph-parsing-generation
plan: 03
subsystem: hpcparser
tags: [gridengine, loadleveler, htcondor, dagman, dependency, DependencyExpr, afterok, afterfail, afterany, hold_jid]

requires:
  - phase: 23-dependency-graph-parsing-generation
    provides: DependencyExpr IR types, deptype_map.go with SGESupportsDepType and LoadLevelerDependencyType helpers, Slurm/PBS/LSF dependency wiring

provides:
  - SGE parseSGEDependency: -hold_jid comma-list -> DepAfterOK leaf with all targets (wildcard * valid)
  - SGE generator: prefers DependencyExpr over raw Dependencies; collectDependencyTargets + hasNonAfterOKTypes helpers
  - LoadLeveler parseLLDependency: jobid:0->DepAfterOK, jobid:N->DepAfterFail(ExitCode=N), jobid->DepAfterAny; multi-clause AND tree
  - LoadLeveler generator: emits '# @ dependency = jobid:exitcode' via serializeLLDep
  - HTCondor ParseDAG: post-processes PARENT/CHILD edges to AND tree of DepAfterOK leaves (unique parents)
  - HTCondor generator: emits '# Dependency: <expr>' comment (not invalid submit syntax)

affects:
  - 23-04
  - coverage-matrix
  - wasm-build

tech-stack:
  added: []
  patterns:
    - "AND-accumulation for multiple dependency directives (same as Slurm/PBS/LSF pattern)"
    - "Fallback: DependencyExpr preferred; raw Dependencies slice preserved for backward compat"
    - "HTCondor DAGMan: full graph in Extensions[dagDependencies]; DependencyExpr is flat AND summary"

key-files:
  created:
    - pkg/hpcparser/schedulers/gridengine/dependency_test.go
    - pkg/hpcparser/schedulers/loadleveler/dependency_test.go
    - pkg/hpcparser/schedulers/htcondor/dependency_test.go
  modified:
    - pkg/hpcparser/schedulers/gridengine/parser.go
    - pkg/hpcparser/schedulers/gridengine/generator.go
    - pkg/hpcparser/schedulers/loadleveler/parser.go
    - pkg/hpcparser/schedulers/loadleveler/generator.go
    - pkg/hpcparser/schedulers/htcondor/dagman.go
    - pkg/hpcparser/schedulers/htcondor/generator.go

key-decisions:
  - "SGE holds all targets in a single DepAfterOK leaf (not one leaf per target) -- matches -hold_jid semantics"
  - "LoadLeveler serializeLLDep falls back to expr.Raw for OR/NOT nodes (LL has no boolean dep syntax)"
  - "HTCondor DependencyExpr is a flat summary of unique parents only; exact per-child edges remain in Extensions"
  - "HTCondor generator emits comment not directive -- HTCondor submit files have no native dependency keyword"

patterns-established:
  - "parseSGEDependency / parseLLDependency: standalone free functions, not methods, for testability"
  - "collectDependencyTargets + hasNonAfterOKTypes: recursive helpers for SGE generator lossy-conversion"
  - "serializeLLDep: recursive serializer mirroring deptype_map.go conventions for LL exit-code format"

duration: 4min
completed: 2026-03-17
---

# Phase 23 Plan 03: SGE + LoadLeveler + HTCondor Dependency Wiring Summary

**SGE hold_jid, LoadLeveler jobid:exitcode, and HTCondor DAGMan PARENT/CHILD edges all wired to DependencyExpr with correct type semantics and native-format generation**

## Performance

- **Duration:** 4 min
- **Started:** 2026-03-17T14:18:23Z
- **Completed:** 2026-03-17T14:22:27Z
- **Tasks:** 2
- **Files modified:** 6 modified, 3 created

## Accomplishments

- SGE: `-hold_jid job1,job2,*` parsed to DepAfterOK leaf with comma-split targets; generator emits same format from DependencyExpr with warning for non-afterok types
- LoadLeveler: `jobid:0` -> DepAfterOK, `jobid:N` -> DepAfterFail(ExitCode=N), `jobid` -> DepAfterAny; multi-clause comma list produces AND tree; generator emits `# @ dependency = jobid:exitcode`
- HTCondor: PARENT/CHILD edges in DAGMan post-processed to AND tree of unique parent DepAfterOK leaves; generator emits `# Dependency:` comment (not invalid ClassAd syntax)
- 24 new tests across 3 packages; all passing; go vet clean on all 3 packages

## Task Commits

1. **Task 1: SGE + LoadLeveler dependency parser and generator wiring** - `5b29f04` (feat)
2. **Task 2: HTCondor DAGMan dependency wiring** - `9da71ae` (feat)

## Files Created/Modified

- `pkg/hpcparser/schedulers/gridengine/parser.go` - Added parseSGEDependency; Dependencies case accumulates DependencyExpr
- `pkg/hpcparser/schedulers/gridengine/generator.go` - Prefer DependencyExpr; collectDependencyTargets + hasNonAfterOKTypes helpers
- `pkg/hpcparser/schedulers/gridengine/dependency_test.go` - 8 tests: parse, wildcard, round-trip, warning comment, parser integration
- `pkg/hpcparser/schedulers/loadleveler/parser.go` - Added parseLLDependency with exit-code mapping; Dependencies case accumulates DependencyExpr
- `pkg/hpcparser/schedulers/loadleveler/generator.go` - Added serializeLLDep; emit `# @ dependency =` before queue directive
- `pkg/hpcparser/schedulers/loadleveler/dependency_test.go` - 10 tests: simple/exit0/exitN/multi/invalid; round-trips for ok/fail/any; parser integration
- `pkg/hpcparser/schedulers/htcondor/dagman.go` - Post-process unique parents from PARENT/CHILD edges to DependencyExpr AND tree
- `pkg/hpcparser/schedulers/htcondor/generator.go` - Emit `# Dependency:` comment + DAG note when Extensions[dagDependencies] present
- `pkg/hpcparser/schedulers/htcondor/dependency_test.go` - 6 tests: multi-edge, single edge, no deps, multi-parent, generator comment, DAG note

## Decisions Made

- SGE stores all targets in a single DepAfterOK leaf (not N separate leaves) since `-hold_jid` is one directive with N targets as one semantic unit
- LoadLeveler `serializeLLDep` falls back to `expr.Raw` for OR/NOT nodes since LoadLeveler has no boolean dependency syntax
- HTCondor DependencyExpr flattens to unique parent names only; exact per-job-pair edges remain in `Extensions["dagDependencies"]` for full graph access
- HTCondor generator emits a `#` comment (not a real ClassAd key) because HTCondor submit files have no native single-job dependency directive

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None - all packages compiled and tested cleanly on first run.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness

- All 5 schedulers (Slurm, PBS, LSF, SGE, LoadLeveler) + HTCondor now have DependencyExpr wiring
- Ready for Phase 23-04 or coverage matrix work
- No blockers

---
*Phase: 23-dependency-graph-parsing-generation*
*Completed: 2026-03-17*
