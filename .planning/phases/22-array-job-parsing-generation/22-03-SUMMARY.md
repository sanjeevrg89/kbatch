---
phase: 22-array-job-parsing-generation
plan: 03
subsystem: parser, generator
tags: [array-jobs, lsf, htcondor, loadleveler]

requires:
  - phase: 22-01
    provides: ParseArraySpec, ParseLSFArraySpec
provides:
  - LSF -J array spec splitting (name + array)
  - HTCondor queue N -> ArraySpec 0..N-1 mapping
  - LoadLeveler multi-step detection diagnostic
affects: [cross-scheduler translation accuracy for array jobs]

tech-stack:
  added: []
  patterns: [diagnostic comments for lossy translations]

key-files:
  modified:
    - pkg/hpcparser/schedulers/lsf/parser.go
    - pkg/hpcparser/schedulers/lsf/generator.go
    - pkg/hpcparser/schedulers/htcondor/parser.go
    - pkg/hpcparser/schedulers/htcondor/generator.go
    - pkg/hpcparser/schedulers/loadleveler/parser.go
    - pkg/hpcparser/schedulers/loadleveler/generator.go
  created:
    - pkg/hpcparser/schedulers/htcondor/generator_test.go (ArraySpec tests)
    - pkg/hpcparser/schedulers/loadleveler/generator_test.go (ArraySpec tests)

key-decisions:
  - "HTCondor queue 1 and bare queue are NOT array jobs (per CONTEXT.md)"
  - "HTCondor queue N maps to 0-based contiguous range; warning emitted for non-zero start or step"
  - "LoadLeveler multi-step jobs tracked via queueDirectiveCount extension"
  - "LoadLeveler generator emits warning comment when ArraySpec present (not natively supported)"

duration: ~8min
completed: 2026-03-16
---

# Phase 22 Plan 03: LSF, HTCondor, LoadLeveler ArraySpec Wiring

**Three non-standard schedulers wired for ArraySpec: LSF name+array splitting, HTCondor queue-to-array mapping, LoadLeveler multi-step diagnostics**

## Accomplishments

### LSF (Task 1 - commit 8415b69)
- Parser: `-J myname[1-100]%10` splits into JobName="myname" + ArraySpec with throttle
- Parser: `-J myname` (no brackets) sets only JobName
- Generator: Reconstructs correct `-J name[spec]` syntax from ArraySpec

### HTCondor (Task 2 - commit bf9a5eb)
- Parser: `queue 10` → ArraySpec {0-9}, `queue 1`/bare `queue` → no ArraySpec
- Parser: Advanced forms (queue var in, queue matching) emit info diagnostic
- Generator: ArraySpec present → `queue <count>`; non-zero start/step → warning comment

### LoadLeveler (Task 2 - commit 1e80e4a)
- Parser: Multiple `# @ queue` directives → multi-step diagnostic, no ArraySpec
- Generator: ArraySpec present → warning comment about lack of native support

## Task Commits

1. **Task 1: LSF parser/generator** - `8415b69`
2. **Task 2: HTCondor + LoadLeveler** - `bf9a5eb`, `1e80e4a`

## Tests Added
- HTCondor parser: 4 subtests (queue 10, queue 1, bare queue, queue 100)
- HTCondor generator: 5 tests (QueueN, NonZeroStart, MultiRange, NoArray, StepWarning)
- LoadLeveler parser: 2 tests (multi-step diagnostic, single queue no diagnostic)
- LoadLeveler generator: 2 tests (ArraySpec warning, no ArraySpec unchanged)

## Deviations from Plan
None significant.

## Next Phase Readiness
- All 6 schedulers now handle ArraySpec in both parsing and generation
- Ready for 22-04 (env var table) which was executed in parallel

---
*Phase: 22-array-job-parsing-generation*
*Completed: 2026-03-16*
