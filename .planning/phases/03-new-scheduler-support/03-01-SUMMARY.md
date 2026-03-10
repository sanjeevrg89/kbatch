---
phase: 03-new-scheduler-support
plan: 01
subsystem: parser
tags: [htcondor, dagman, classad, submit-file, workflow]

# Dependency graph
requires:
  - phase: 01-core-architecture
    provides: Parser interface, JobSpec IR, error types
provides:
  - HTCondor submit file parser (.sub, .condor)
  - DAGMan workflow parser (.dag)
  - Confidence-based detection for HTCondor files
affects:
  - Phase 04: Additional schedulers following same pattern

# Tech tracking
tech-stack:
  added: []
  patterns:
    - ClassAd key=value parsing (different from directive-based)
    - Keyword-based detection (no shebang + universe/executable/queue)
    - DAGMan workflow metadata in Extensions

key-files:
  created:
    - pkg/hpcparser/schedulers/htcondor/types.go
    - pkg/hpcparser/schedulers/htcondor/parser.go
    - pkg/hpcparser/schedulers/htcondor/detection.go
    - pkg/hpcparser/schedulers/htcondor/dagman.go
    - pkg/hpcparser/schedulers/htcondor/parser_test.go
  modified: []

key-decisions:
  - "ScriptBody left empty for HTCondor (not shell scripts)"
  - "executable/arguments stored in Extensions, not ScriptBody"
  - "Requirements expression stored as raw string in Constraints field"
  - "Universe stored in Extensions['universe'], parallel/mpi mapped to WorkloadTypeMPI"
  - "DAGMan files produce single JobSpec with workflow metadata in Extensions['dagman']"
  - "Detection relies on keyword combinations (no shebang + universe/executable/queue)"

patterns-established:
  - "Pattern 1: ClassAd key=value syntax parsing with regex (?i)^\\s*(\\w+)\\s*=\\s*(.+)$"
  - "Pattern 2: Queue command variants (queue N, queue var in list)"
  - "Pattern 3: DAGMan PARENT...CHILD single-line parsing"

# Metrics
duration: 12min
completed: 2026-02-28
---

# Phase 3 Plan 1: HTCondor Submit File Parser Summary

**HTCondor submit file parser with ClassAd key=value syntax, DAGMan workflow support, and confidence-based detection**

## Performance

- **Duration:** 12 min
- **Started:** 2026-02-28T16:35:24Z
- **Completed:** 2026-02-28T16:47:00Z
- **Tasks:** 4
- **Files modified:** 5

## Accomplishments
- HTCondor submit file parser with key=value ClassAd syntax parsing
- DAGMan workflow file parser with JOB/PARENT/CHILD directives
- Confidence-based detection (0.7-0.9 based on keyword combinations)
- Queue syntax variants (queue N, queue var in list)
- Universe to workload type mapping (MPI/Parallel -> MPI, Docker -> Docker)

## Task Commits

Each task was committed atomically:

1. **Task 1: Create HTCondor types.go** - `2ab89dd` (feat)
2. **Task 2: Implement HTCondor parser** - `8f3e300` (feat)
3. **Task 3: Implement detection logic** - `eda63f1` (feat)
4. **Task 4: Implement DAGMan parser** - `6375df7` (feat)

**Refactoring/fixes:**
- `a2b6bf0` (refactor): use detection.go functions in parser.go
- `3a96e41` (fix): add underscore variants and fix PARENT/CHILD parsing
- `0d1760e` (test): add comprehensive tests for HTCondor parser

## Files Created/Modified
- `pkg/hpcparser/schedulers/htcondor/types.go` - Directive mappings, Universe/WorkloadType enums, DAGMan types
- `pkg/hpcparser/schedulers/htcondor/parser.go` - Parser implementation with key=value parsing
- `pkg/hpcparser/schedulers/htcondor/detection.go` - Detection logic with confidence scoring
- `pkg/hpcparser/schedulers/htcondor/dagman.go` - DAGMan workflow parser
- `pkg/hpcparser/schedulers/htcondor/parser_test.go` - Comprehensive test suite

## Decisions Made
- ScriptBody left empty for HTCondor (submit files are not shell scripts)
- executable/arguments stored in Extensions, not ScriptBody
- Requirements expression stored as raw string in Constraints field
- Universe stored in Extensions["universe"], parallel/mpi mapped to WorkloadTypeMPI
- DAGMan files produce single JobSpec with workflow metadata in Extensions["dagman"]
- Detection relies on keyword combinations (no shebang + universe/executable/queue)
- Added underscore variants for request_cpus, request_memory (HTCondor supports both forms)

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Fixed PARENT/CHILD parsing for single-line format**
- **Found during:** Task 4 (DAGMan parser implementation)
- **Issue:** Initial implementation expected PARENT and CHILD on separate lines, but DAGMan uses `PARENT ... CHILD ...` on one line
- **Fix:** Updated parsing to handle single-line format with CHILD keyword detection
- **Files modified:** pkg/hpcparser/schedulers/htcondor/dagman.go
- **Verification:** TestParseDAGFile passes with 2 dependencies
- **Committed in:** 3a96e41

**2. [Rule 3 - Blocking] Added underscore variants for resource directives**
- **Found during:** Testing (TestParseSubmitFile failed)
- **Issue:** HTCondor supports both `request_cpus` and `requestcpus` forms, but only latter was in mapping
- **Fix:** Added underscore variants to htcondorDirectives map
- **Files modified:** pkg/hpcparser/schedulers/htcondor/types.go
- **Verification:** TestParseSubmitFile passes with CpuCount=4, Memory=8GB
- **Committed in:** 3a96e41

---

**Total deviations:** 2 auto-fixed (1 bug, 1 blocking)
**Impact on plan:** Both fixes necessary for correctness. No scope creep.

## Issues Encountered
None - implementation followed plan closely.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- HTCondor parser complete and tested
- Pattern established for non-directive-based schedulers (ClassAd syntax)
- Ready for additional scheduler implementations in Phase 3

---
*Phase: 03-new-scheduler-support*
*Completed: 2026-02-28*
