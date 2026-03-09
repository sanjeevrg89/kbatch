---
phase: 14-documentation-fixes
plan: 01
subsystem: docs
tags: [readme, python-sdk, pydantic, go-api, json-schema]

# Dependency graph
requires:
  - phase: 11-documentation
    provides: "Initial README and Python SDK models"
provides:
  - "Accurate README Go library example matching actual API"
  - "Correct snake_case nested JSON output in README"
  - "Homebrew install instructions in Quick Start"
  - "Python SDK models aligned with Go ir.JobSpec JSON schema"
affects: [14-documentation-fixes]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Nested Resources model in Python matching Go ir.Resources"
    - "Backward-compatible properties for flat resource access on JobSpec"

key-files:
  created: []
  modified:
    - README.md
    - sdk/hpcparser/src/hpcparser/models.py

key-decisions:
  - "Removed camelCase aliases from Python models since Go uses snake_case JSON tags"
  - "Added backward-compatible properties on JobSpec for flat resource access (spec.node_count)"
  - "Removed detected_scheduler/confidence_score/detection_reasons from JobSpec (belong on DetectionResult)"

patterns-established:
  - "Python SDK models mirror Go JSON tags exactly with no alias indirection"

# Metrics
duration: 3min
completed: 2026-03-09
---

# Phase 14 Plan 01: Documentation Fixes Summary

**Fixed README Go example to use actual API (ParseWithDetection, nested Resources) and aligned Python SDK models with Go snake_case nested JSON schema**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-09T18:26:31Z
- **Completed:** 2026-03-09T18:29:30Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments
- Fixed README JSON output from camelCase flat to snake_case nested format matching ir.JobSpec
- Fixed README Go library example to use parser.NewRegistry(), schedulers.RegisterAll(), ParseWithDetection()
- Added Homebrew and pip install methods to Quick Start section
- Created nested Resources model in Python SDK matching Go ir.Resources
- Removed all camelCase aliases from Python models (Go uses snake_case JSON tags)
- Added backward-compatible properties on JobSpec for flat resource access

## Task Commits

Each task was committed atomically:

1. **Task 1: Fix README Go library example and JSON output** - `1ee0fea` (fix)
2. **Task 2: Fix Python SDK models to match Go JSON schema** - `6a545aa` (fix)

## Files Created/Modified
- `README.md` - Fixed Go example API, JSON output format, added Homebrew install
- `sdk/hpcparser/src/hpcparser/models.py` - Nested Resources model, removed camelCase aliases, backward-compatible properties

## Decisions Made
- Removed camelCase aliases entirely since Go JSON tags use snake_case which matches Python field names directly
- Added backward-compatible properties (spec.node_count) that delegate to spec.resources.node_count for existing code
- Removed detected_scheduler, confidence_score, detection_reasons from JobSpec (these belong only on DetectionResult)

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered

None.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- README now accurately reflects the Go library API and JSON output format
- Python SDK can correctly deserialize Go binary JSON output
- Ready for plan 14-02 (license/metadata fixes) and 14-03

---
*Phase: 14-documentation-fixes*
*Completed: 2026-03-09*
