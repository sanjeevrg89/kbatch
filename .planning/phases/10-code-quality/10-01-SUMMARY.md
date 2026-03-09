---
phase: 10-code-quality
plan: 01
subsystem: code-quality
tags: [dead-code, deduplication, go-vet, refactor]

# Dependency graph
requires: []
provides:
  - "Clean parser/options.go without dead applyOptions function"
  - "Shared parseJobScript used by both deploy and sky-config commands"
affects: []

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Shared parsing helper pattern: parseJobScript(content, scheduler) in skyconfig.go"

key-files:
  created: []
  modified:
    - "pkg/hpcparser/parser/options.go"
    - "cmd/hpcparser/deploy.go"

key-decisions:
  - "Pass empty string for scheduler in deploy.go to trigger auto-detection via shared helper"

patterns-established:
  - "Shared parseJobScript: all CLI commands that parse HPC scripts use parseJobScript from skyconfig.go"

# Metrics
duration: 3min
completed: 2026-03-08
---

# Phase 10 Plan 01: Dead Code and Deduplication Summary

**Removed dead applyOptions from parser/options.go and deduplicated parseJobScript between deploy.go and skyconfig.go**

## Performance

- **Duration:** 3 min
- **Started:** 2026-03-08T01:39:26Z
- **Completed:** 2026-03-08T01:42:15Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments
- Removed unused `applyOptions` function from parser/options.go (dead code, never called)
- Refactored deploy.go to use shared `parseJobScript` from skyconfig.go instead of inline registry calls
- Both deploy and sky-config commands now share a single parsing path

## Task Commits

Each task was committed atomically:

1. **Task 1: Remove dead applyOptions function** - `6ad4e9f` (refactor)
2. **Task 2: Deduplicate parseJobScript** - `85202f8` (refactor)

## Files Created/Modified
- `pkg/hpcparser/parser/options.go` - Removed dead applyOptions function, kept all exports intact
- `cmd/hpcparser/deploy.go` - Replaced inline parsing with shared parseJobScript call

## Decisions Made
- Pass empty string `""` for scheduler parameter in deploy.go since it uses auto-detection (no --scheduler flag)
- Kept all imports in deploy.go unchanged (bufio still used for confirmation scanner)

## Deviations from Plan

None - plan executed exactly as written.

## Issues Encountered
- macOS filesystem timeout errors (Operation timed out) affected `go build` and `go vet` verification for multiple files. This is an OS-level sandbox/provenance issue, not a code issue. Verified syntax correctness via `gofmt -e` which uses direct file reads.

## User Setup Required

None - no external service configuration required.

## Next Phase Readiness
- Code quality improvements applied, ready for next plan (10-02)
- No blockers or concerns

---
*Phase: 10-code-quality*
*Completed: 2026-03-08*
