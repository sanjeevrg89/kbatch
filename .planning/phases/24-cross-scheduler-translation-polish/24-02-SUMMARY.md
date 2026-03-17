---
phase: 24-cross-scheduler-translation-polish
plan: 02
subsystem: testing
tags: [coverage, equivalence-matrix, array-spec, dependency-expr, hpcparser]

requires:
  - phase: 22-array-spec-parsing
    provides: "ArraySpec IR type replacing raw ArrayIndex string field"
  - phase: 23-dependency-expr-parsing
    provides: "DependencyExpr IR type replacing raw Dependencies string slice"

provides:
  - "All 6 scheduler coverage tables updated to reference JobSpec.ArraySpec and JobSpec.DependencyExpr"
  - "EquivalenceMatrix now groups array and dependency as single concepts across all 6 schedulers"
  - "Descriptive Notes on lossy-translation characteristics per scheduler"
  - "TestEquivalenceMatrixArrayDepConsistency preventing future concept-split regressions"

affects:
  - 24-cross-scheduler-translation-polish
  - coverage reporting
  - equivalence matrix output

tech-stack:
  added: []
  patterns:
    - "External test package (coverage_test) used to test coverage package against schedulers without circular import"
    - "EquivalenceMatrix grouping driven entirely by MapsTo field values — keep them consistent"

key-files:
  created:
    - pkg/hpcparser/coverage/coverage_test.go
  modified:
    - pkg/hpcparser/schedulers/slurm/coverage.go
    - pkg/hpcparser/schedulers/pbs/coverage.go
    - pkg/hpcparser/schedulers/lsf/coverage.go
    - pkg/hpcparser/schedulers/gridengine/coverage.go
    - pkg/hpcparser/schedulers/htcondor/coverage.go
    - pkg/hpcparser/schedulers/loadleveler/coverage.go

key-decisions:
  - "HTCondor 'queue' entry promoted to StatusPartial with JobSpec.ArraySpec (count-only array support)"
  - "HTCondor dependency entry is a comment directive ('# Dependency') with StatusPartial"
  - "LoadLeveler array entry is StatusUnsupported with JobSpec.ArraySpec MapsTo (matrix still shows the gap)"
  - "LSF -J directive gets a second entry for JobSpec.ArraySpec alongside the existing JobSpec.JobName entry"
  - "GridEngine -hold_jid changed from StatusSupported to StatusPartial (only afterok supported)"
  - "External test package used for coverage_test.go to avoid circular import with schedulers package"

patterns-established:
  - "Coverage MapsTo values must use current IR type names — stale names cause concept splitting in EquivalenceMatrix"
  - "Unsupported features still get a MapsTo entry so they appear in the EquivalenceMatrix gap analysis"

duration: 5min
completed: 2026-03-17
---

# Phase 24 Plan 02: Coverage Tables ArraySpec/DependencyExpr Update Summary

**All 6 scheduler coverage tables updated to use JobSpec.ArraySpec and JobSpec.DependencyExpr MapsTo values, with Notes describing lossy translation, and a regression test locking down EquivalenceMatrix concept grouping.**

## Performance

- **Duration:** ~5 min
- **Started:** 2026-03-17T16:44:39Z
- **Completed:** 2026-03-17T16:49:17Z
- **Tasks:** 2
- **Files modified:** 7

## Accomplishments

- Replaced stale `JobSpec.ArrayIndex` -> `JobSpec.ArraySpec` in Slurm, PBS, LSF, GridEngine coverage tables
- Replaced stale `JobSpec.Dependencies` -> `JobSpec.DependencyExpr` in all 6 scheduler coverage tables
- Added descriptive Notes per scheduler describing lossy-translation characteristics (throttle dropped, OR/NOT not supported, comment-only, etc.)
- HTCondor `queue` entry promoted from StatusUnsupported to StatusPartial with ArraySpec MapsTo
- LoadLeveler array entry added as StatusUnsupported with ArraySpec MapsTo (shows gap in matrix)
- GridEngine `-hold_jid` changed to StatusPartial for DependencyExpr (only afterok supported)
- Created `TestEquivalenceMatrixArrayDepConsistency` preventing future concept-split regressions

## Task Commits

Each task was committed atomically:

1. **Task 1: Update all 6 coverage tables with corrected MapsTo and Notes** - `e458b62` (feat)
2. **Task 2: Add EquivalenceMatrix consistency test** - `31fac3c` (test)

**Plan metadata:** (see final commit below)

## Files Created/Modified

- `pkg/hpcparser/schedulers/slurm/coverage.go` - `--array` -> ArraySpec, `--dependency` -> DependencyExpr with Notes
- `pkg/hpcparser/schedulers/pbs/coverage.go` - `-J` -> ArraySpec, `-W depend=` -> DependencyExpr with Notes
- `pkg/hpcparser/schedulers/lsf/coverage.go` - new `-J` ArraySpec entry, `-w` -> DependencyExpr with Notes
- `pkg/hpcparser/schedulers/gridengine/coverage.go` - `-t` -> ArraySpec, `-hold_jid` -> StatusPartial DependencyExpr
- `pkg/hpcparser/schedulers/htcondor/coverage.go` - `queue` -> StatusPartial ArraySpec, added `# Dependency` entry
- `pkg/hpcparser/schedulers/loadleveler/coverage.go` - `# @ dependency` -> DependencyExpr, new StatusUnsupported ArraySpec entry
- `pkg/hpcparser/coverage/coverage_test.go` - New file: TestEquivalenceMatrixArrayDepConsistency

## Decisions Made

- HTCondor `queue` gets `MapsTo: "JobSpec.ArraySpec"` even at StatusPartial — it does participate in array mapping (count-only), so the matrix should show it
- LoadLeveler gets a StatusUnsupported entry with `MapsTo: "JobSpec.ArraySpec"` — having an explicit entry makes the coverage gap visible in the EquivalenceMatrix rather than silently absent
- LSF has two `-J` entries (one for JobName, one for ArraySpec) since the bracket notation in the same directive encodes both job name and array range
- External test package (`package coverage_test`) used for `coverage_test.go` to avoid circular import: coverage_test imports schedulers, which imports coverage

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] LoadLeveler GenerateDetailed returned wrong type**
- **Found during:** Task 2 (running coverage test, which pulled in scheduler transitive deps)
- **Issue:** `GenerateDetailed` returned `b.String()` (a `string`) instead of `*generator.GenerateResult`; compiler error prevented test binary from building
- **Fix:** Corrected the return statement to `&generator.GenerateResult{Script: b.String(), Diagnostics: diags}` with strict-mode guard
- **Files modified:** `pkg/hpcparser/schedulers/loadleveler/generator.go`
- **Verification:** `go build ./pkg/hpcparser/schedulers/...` and `go vet` both clean
- **Committed in:** 31fac3c (part of Task 2 commit — fix was prerequisite for test to run)

---

**Total deviations:** 1 auto-fixed (Rule 1 - Bug)
**Impact on plan:** Fix was essential to compile the test binary. No scope creep.

## Issues Encountered

- The new `coverage_test.go` test file imports the `schedulers` package, which imports coverage — creating a potential circular import. Resolved by using `package coverage_test` (external test package) instead of `package coverage`.

## Next Phase Readiness

- Coverage tables are now accurate and consistent with Phase 22/23 IR types
- EquivalenceMatrix regression test locks down correct grouping going forward
- Ready for Phase 24 Plan 03 (cross-scheduler translation tests or remaining polish tasks)

---
*Phase: 24-cross-scheduler-translation-polish*
*Completed: 2026-03-17*
