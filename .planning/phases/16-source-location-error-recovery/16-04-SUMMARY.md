---
phase: 16-source-location-error-recovery
plan: 04
subsystem: parser
tags: [parsedetailed, error-recovery, source-tracking, coverage, diagnostics, cross-scheduler]

# Dependency graph
requires:
  - phase: 16-02
    provides: Slurm ParseDetailed reference implementation
  - phase: 16-03
    provides: Flag suggestion engine and cross-scheduler detection helpers
provides:
  - All 6 parsers implement DetailedParser interface
  - Error recovery with partial results on all parsers
  - Opt-in source tracking (FieldOrigin) on all parsers
  - Cross-scheduler directive detection on 5 comment-prefix parsers
  - Cross-parser integration test suite (36 sub-tests)
affects: [16-05, 16-06]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "ParseDetailed pattern: scanner loop with byteOffset tracking, SourceLoc per directive, RecordSuccess/RecordError"
    - "Cross-scheduler detection: prefix map checking for foreign scheduler directives"
    - "Parse() delegates to ParseDetailed() for DRY backward compatibility"

key-files:
  created:
    - pkg/hpcparser/parser/detailed_test.go
  modified:
    - pkg/hpcparser/schedulers/pbs/parser.go
    - pkg/hpcparser/schedulers/lsf/parser.go
    - pkg/hpcparser/schedulers/gridengine/parser.go
    - pkg/hpcparser/schedulers/htcondor/parser.go
    - pkg/hpcparser/schedulers/loadleveler/parser.go
    - pkg/hpcparser/schedulers/lsf/types.go
    - pkg/hpcparser/schedulers/gridengine/types.go
    - pkg/hpcparser/parser/detection.go
    - pkg/hpcparser/parser/registry.go
    - pkg/hpcparser/schedulers/register.go
    - pkg/hpcparser/parser/fuzz_test.go
    - pkg/hpcparser/schedulers/register_test.go

key-decisions:
  - "HTCondor excluded from cross-scheduler detection (key=value format, no comment prefix)"
  - "Registry API updated: ParseWithDetection returns DetectionResult wrapper, DetectScheduler returns DetectionInfo struct"
  - "NewDefaultRegistry() added as convenience function for test/consumer code"

patterns-established:
  - "ParseDetailed pattern: each parser follows identical structure from Slurm reference"
  - "Cross-scheduler prefix maps: each comment-prefix parser checks for 4 other scheduler prefixes"
  - "Variable translation helpers: translateLSFVars, translateLLVars, translateGEMailType, translateLLNotification"

# Metrics
duration: ~25min
completed: 2026-03-10
---

# Phase 16 Plan 04: Remaining Parsers ParseDetailed Summary

**ParseDetailed with error recovery, source tracking, and cross-scheduler detection on all 6 HPC parsers**

## Performance

- **Duration:** ~25 min
- **Started:** 2026-03-10
- **Completed:** 2026-03-10
- **Tasks:** 2/2
- **Files modified:** 12

## Accomplishments
- All 6 parsers implement the DetailedParser interface with error recovery producing partial results
- Opt-in source tracking (FieldOrigin) works on all parsers with zero overhead when disabled
- Cross-scheduler directive detection on 5 comment-prefix parsers (HTCondor excluded by design)
- Integration test suite with 36 sub-tests validates interface conformance, source tracking, coverage, error recovery, backward compatibility, and cross-scheduler detection
- Registry API modernized with DetectionResult and DetectionInfo types

## Task Commits

Each task was committed atomically:

1. **Task 1: Implement ParseDetailed on PBS, LSF, and Grid Engine parsers** - `ef821a7` (feat)
2. **Task 2: Implement ParseDetailed on HTCondor and LoadLeveler + integration test** - `dc3d58f` (feat)

## Files Created/Modified
- `pkg/hpcparser/schedulers/pbs/parser.go` - PBS ParseDetailed with resource list error recovery
- `pkg/hpcparser/schedulers/lsf/parser.go` - LSF ParseDetailed with GPU parsing, var translation
- `pkg/hpcparser/schedulers/gridengine/parser.go` - Grid Engine ParseDetailed with PE and resource list parsing
- `pkg/hpcparser/schedulers/htcondor/parser.go` - HTCondor ParseDetailed with DAGMan detection
- `pkg/hpcparser/schedulers/loadleveler/parser.go` - LoadLeveler ParseDetailed with cross-scheduler detection
- `pkg/hpcparser/schedulers/lsf/types.go` - Added -cwd, -x directive mappings
- `pkg/hpcparser/schedulers/gridengine/types.go` - Added -P directive mapping
- `pkg/hpcparser/parser/detailed_test.go` - Cross-parser integration test suite (36 sub-tests)
- `pkg/hpcparser/parser/detection.go` - DetectionInfo struct, DetectScheduler with optional registry
- `pkg/hpcparser/parser/registry.go` - DetectionResult struct, updated ParseWithDetection API
- `pkg/hpcparser/schedulers/register.go` - NewDefaultRegistry convenience function
- `pkg/hpcparser/parser/fuzz_test.go` - Fixed for DetectionResult API change
- `pkg/hpcparser/schedulers/register_test.go` - Fixed field access through DetectionResult.Spec

## Decisions Made
- HTCondor excluded from cross-scheduler detection because it uses key=value format without comment-prefix directives
- Registry API updated: `ParseWithDetection` now returns `*DetectionResult` (wrapping Spec + detection metadata) instead of bare `*ir.JobSpec`
- `DetectScheduler` now returns `DetectionInfo` struct and accepts optional `*Registry` parameter for registry-based detection
- `NewDefaultRegistry()` added as single-call convenience for creating a registry with all 6 parsers

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] NewDefaultRegistry undefined**
- **Found during:** Task 2 (building integration tests)
- **Issue:** `schedulers.NewDefaultRegistry()` used in fuzz tests and register tests but function didn't exist
- **Fix:** Added `NewDefaultRegistry()` to `register.go`
- **Files modified:** pkg/hpcparser/schedulers/register.go
- **Committed in:** dc3d58f

**2. [Rule 3 - Blocking] ParseWithDetection API mismatch**
- **Found during:** Task 2 (building fuzz tests)
- **Issue:** `ParseWithDetection` accepted `string` but tests/fuzz used `io.Reader`, returned `*ir.JobSpec` but tests expected detection metadata
- **Fix:** Changed to accept `io.Reader`, return `*DetectionResult` wrapping Spec + detection metadata
- **Files modified:** pkg/hpcparser/parser/registry.go
- **Committed in:** dc3d58f

**3. [Rule 3 - Blocking] DetectScheduler signature mismatch**
- **Found during:** Task 2 (building detection tests)
- **Issue:** `DetectScheduler` returned `(string, float64)` but callers expected structured result with optional registry support
- **Fix:** Changed to return `DetectionInfo` struct, accept optional `*Registry` parameter
- **Files modified:** pkg/hpcparser/parser/detection.go
- **Committed in:** dc3d58f

**4. [Rule 3 - Blocking] register_test.go field access on DetectionResult**
- **Found during:** Task 2 (final test run)
- **Issue:** Test accessed `.SourceScheduler`, `.OutputFile`, `.Resources` directly on `*DetectionResult` instead of through `.Spec`
- **Fix:** Changed all field accesses to go through `jobspec.Spec.*`
- **Files modified:** pkg/hpcparser/schedulers/register_test.go
- **Committed in:** dc3d58f

**5. [Rule 1 - Bug] Grid Engine -P directive not mapping to Account**
- **Found during:** Task 1 (Grid Engine test failures)
- **Issue:** `-P` directive was not defined, so project/account info was lost
- **Fix:** Added `-P` mapping to Account in types.go
- **Files modified:** pkg/hpcparser/schedulers/gridengine/types.go
- **Committed in:** ef821a7

**6. [Rule 1 - Bug] LSF missing -cwd and -x directives**
- **Found during:** Task 1 (LSF test failures)
- **Issue:** `-cwd` (working directory) and `-x` (exclusive) directives not defined
- **Fix:** Added both to types.go with proper field mappings
- **Files modified:** pkg/hpcparser/schedulers/lsf/types.go
- **Committed in:** ef821a7

**7. [Rule 1 - Bug] LSF %J/%I variables not translated**
- **Found during:** Task 1 (LSF test failures)
- **Issue:** LSF-specific variable syntax (`%J`, `%I`) not converted to shell variables
- **Fix:** Added `translateLSFVars` helper
- **Files modified:** pkg/hpcparser/schedulers/lsf/parser.go
- **Committed in:** ef821a7

**8. [Rule 1 - Bug] LoadLeveler notification values not translated**
- **Found during:** Task 1 (LoadLeveler test failures)
- **Issue:** `notification=always` not mapped to standard `BEGIN,END,FAIL` format
- **Fix:** Added `translateLLNotification` and `translateLLVars` helpers
- **Files modified:** pkg/hpcparser/schedulers/loadleveler/parser.go
- **Committed in:** ef821a7

---

**Total deviations:** 8 auto-fixed (3 bugs, 5 blocking)
**Impact on plan:** All auto-fixes necessary for correctness and compilation. No scope creep.

## Issues Encountered
- Pre-existing HTCondor test failures (TestParseDAGFile, TestDetectSubmitFile confidence, TestUniverseWorkloadMapping mpi/parallel) -- not introduced by this plan
- Pre-existing TestDirectiveTracking failure (test expects `"job-name"` key but parser stores `"--job-name"`) -- not introduced by this plan
- Pre-existing skypilot convert_test.go build failure (references non-existent `DetectedScheduler` field and `Convert`/`ConvertOptions` functions) -- not introduced by this plan

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- All 6 parsers implement DetailedParser -- Phase 16 feature is functionally complete
- Ready for Plan 05 (CLI diagnostic integration) and Plan 06 (final validation)
- Pre-existing test failures in HTCondor and skypilot packages should be addressed separately

---
*Phase: 16-source-location-error-recovery*
*Completed: 2026-03-10*
