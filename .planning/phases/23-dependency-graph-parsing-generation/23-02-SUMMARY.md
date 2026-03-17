---
phase: 23-dependency-graph-parsing-generation
plan: 02
subsystem: hpcparser
tags: [go, dependency, slurm, pbs, ir, ast, deptype_map]

# Dependency graph
requires:
  - phase: 21-ir-foundation-types
    provides: DependencyExpr/DependencyType IR types
  - phase: 22-array-spec-parsing-generation
    provides: ArraySpec pattern (parse+generate with type-safe IR)
provides:
  - IsValidDependencyType helper for all 9 canonical dependency types
  - Cross-scheduler deptype_map (Slurm, PBS, SGE, LSF, LoadLeveler)
  - Slurm dependency parse (comma+colon syntax, alias map for "after")
  - PBS dependency parse (same syntax + "beforenotok"/"after" aliases)
  - Both generators prefer DependencyExpr over raw Dependencies strings
  - AND-accumulation when multiple dependency lines appear in one script
affects:
  - 23-03-PLAN (SGE/LSF/LoadLeveler dependency wiring, will reuse deptype_map)
  - Any future scheduler needing dependency translation

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Scheduler alias maps: native tokens mapped to canonical DependencyType via package-level map[string]DependencyType vars"
    - "AND-accumulation: multiple directive lines compound into DependencyAnd nodes (same as ConstraintExpr pattern)"
    - "Generator fallback chain: prefer DependencyExpr, else raw Dependencies strings"

key-files:
  created:
    - pkg/hpcparser/ir/deptype_map.go
    - pkg/hpcparser/ir/deptype_map_test.go
    - pkg/hpcparser/schedulers/slurm/dependency_test.go
    - pkg/hpcparser/schedulers/pbs/dependency_test.go
  modified:
    - pkg/hpcparser/ir/dependency.go
    - pkg/hpcparser/schedulers/slurm/parser.go
    - pkg/hpcparser/schedulers/slurm/generator.go
    - pkg/hpcparser/schedulers/pbs/parser.go
    - pkg/hpcparser/schedulers/pbs/generator.go

key-decisions:
  - "Slurm native 'after' token aliases to canonical DepAfterStart in slurmDepTypeAliases map"
  - "PBS native 'after' also aliases to DepAfterStart; 'beforenotok' aliases to DepBeforeFail"
  - "parseSlurmDependency / parsePBSDependency are unexported package functions"
  - "OR/NOT DependencyExpr nodes fall back to Raw string in serializers (schedulers don't support boolean expressions natively)"

patterns-established:
  - "Alias map pattern: slurmDepTypeAliases / pbsDepTypeAliases handle scheduler-native tokens that don't match canonical DependencyType constants"
  - "Round-trip test pattern: parse -> DependencyExpr -> Generate -> extract directive value -> compare"

# Metrics
duration: 4min
completed: 2026-03-17
---

# Phase 23 Plan 02: IsValidDependencyType + Slurm/PBS Dependency Parse+Generate Summary

**Slurm and PBS dependency parsing/generation with DependencyExpr AST, alias maps for native tokens, AND-accumulation for multiple directive lines, and a complete cross-scheduler deptype_map**

## Performance

- **Duration:** 4 min
- **Started:** 2026-03-17T14:11:36Z
- **Completed:** 2026-03-17T14:15:33Z
- **Tasks:** 2
- **Files modified:** 9

## Accomplishments

- Added `IsValidDependencyType` for all 9 canonical dependency types, plus `deptype_map.go` with `SlurmDependencyType`, `PBSDependencyType`, `SGESupportsDepType`, `LSFDependencyCondition`, `LoadLevelerDependencyType`
- Wired `parseSlurmDependency` into the Slurm parser with AND-accumulation and native "after" alias; Slurm generator serializes via `serializeSlurmDep` with DependencyExpr preference
- Wired `parsePBSDependency` into PBS `-W depend=` handling with "after" and "beforenotok" aliases; PBS generator serializes via `serializePBSDep` preserving server-qualified targets

## Task Commits

Each task was committed atomically:

1. **Task 1: IsValidDependencyType + deptype_map.go** - `9e35a5d` (feat)
2. **Task 2: Slurm + PBS dependency parser and generator wiring** - `f677a7f` (feat)

## Files Created/Modified

- `pkg/hpcparser/ir/dependency.go` - Added IsValidDependencyType function
- `pkg/hpcparser/ir/deptype_map.go` - Cross-scheduler mapping functions (5 schedulers)
- `pkg/hpcparser/ir/deptype_map_test.go` - Tests for all 5 mapping functions across all 9 types
- `pkg/hpcparser/schedulers/slurm/parser.go` - slurmDepTypeAliases map, parseSlurmDependency, DependencyExpr wiring
- `pkg/hpcparser/schedulers/slurm/generator.go` - serializeSlurmDep, DependencyExpr preference
- `pkg/hpcparser/schedulers/slurm/dependency_test.go` - Parse, round-trip, accumulation tests
- `pkg/hpcparser/schedulers/pbs/parser.go` - pbsDepTypeAliases map, parsePBSDependency, DependencyExpr wiring
- `pkg/hpcparser/schedulers/pbs/generator.go` - serializePBSDep, DependencyExpr preference
- `pkg/hpcparser/schedulers/pbs/dependency_test.go` - Parse, round-trip, accumulation tests

## Decisions Made

- Slurm native `"after"` maps to canonical `DepAfterStart` via `slurmDepTypeAliases` - needed because `IsValidDependencyType` only knows the canonical `"afterstart"` constant but real Slurm scripts use `"after"`
- PBS similarly needs `"after"` alias; `"beforenotok"` aliases to `DepBeforeFail` (PBS's nonstandard name)
- Alias maps are package-level `map[string]DependencyType` vars - simple, readable, extensible
- OR/NOT expressions fall back to `expr.Raw` in serializers since no scheduler natively supports them

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Added "after" alias to slurmDepTypeAliases and pbsDepTypeAliases**

- **Found during:** Task 2 (test execution)
- **Issue:** `parseSlurmDependency("after:100")` returned error because "after" is Slurm's native token for `DepAfterStart`, but `IsValidDependencyType` only recognizes the canonical `"afterstart"` string. Same issue in PBS.
- **Fix:** Added `"after": ir.DepAfterStart` to `slurmDepTypeAliases` and `pbsDepTypeAliases`
- **Files modified:** slurm/parser.go, pbs/parser.go
- **Verification:** TestParseSlurmDependency/after_(afterstart) and TestParsePBSDependency/after_(afterstart) both pass
- **Committed in:** f677a7f (Task 2 commit)

---

**Total deviations:** 1 auto-fixed (Rule 1 - bug in token resolution logic)
**Impact on plan:** Fix essential for correctness - real scripts use "after", not "afterstart". No scope creep.

## Issues Encountered

None beyond the alias map fix documented above.

## Next Phase Readiness

- `deptype_map.go` is ready for SGE, LSF, LoadLeveler wiring in plan 03
- Alias map pattern established - SGE/LSF/LoadLeveler parsers should follow same approach
- All tests green, go vet clean across all modified packages

---
*Phase: 23-dependency-graph-parsing-generation*
*Completed: 2026-03-17*
