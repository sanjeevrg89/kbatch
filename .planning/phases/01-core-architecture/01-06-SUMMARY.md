# Phase 01 Plan 06: Strict Mode and Comprehensive Error Handling

**One-liner:** Implemented parser options with functional option pattern and strict mode validation with line numbers, field context, and comprehensive error handling in Slurm parser.

---

## Frontmatter

```yaml
phase: 01-core-architecture
plan: 06
subsystem: parser-options
tags: [go, strict-mode, error-handling, functional-options, validation]
completed: 2026-02-26
duration: 2 min
```

---

## Summary

This plan implemented strict mode and comprehensive error handling with line numbers and field context, achieving QUAL-01 (line numbers), QUAL-02 (field context), and QUAL-04 (strict mode). The implementation provides a functional option pattern for parser configuration and enforces required field validation in strict mode.

**Key accomplishments:**
- Created ParserConfig struct with Strict and Logger fields
- Implemented functional option pattern with WithStrict(), WithLogger(), WithStrictMode()
- Added validateRequiredFields for strict mode validation
- Enhanced parseDirective with unknown directive detection
- Integrated logging using slog at debug/warn levels
- Added invalid value validation (negative counts)

---

## Tasks Completed

| Task | Description | Status | Commit |
| ---- | ----------- | ------ | ------ |
| 1 | Define parser options | Done | 44e35a0 |
| 2 | Implement strict mode in Slurm parser | Done | 5f6ec6a |

---

## Decisions Made

| Decision | Rationale | Alternatives Considered |
| -------- | --------- | ---------------------- |
| Functional option pattern for configuration | Idiomatic Go, extensible, clear API | Could use config struct directly |
| Strict mode disabled by default | Permissive defaults per CONTEXT.md | Could default to strict |
| Required fields: job-name, output, time, resources | Per CONTEXT.md specification | Could have fewer required fields |
| Unknown directives: KindError (strict) / KindWarning (permissive) | Clear distinction between modes | Could always warn |
| Logging at debug level for normal ops | Avoid log noise, available for debugging | Could use info level |

---

## Key Files

### Created

- `pkg/hpcparser/parser/options.go` (83 lines)
  - ParserConfig struct (Strict, Logger)
  - Option type (functional option)
  - defaultConfig() helper
  - WithStrict(), WithLogger(), WithStrictMode() options
  - applyOptions() helper

### Modified

- `pkg/hpcparser/schedulers/slurm/parser.go`
  - Added validateRequiredFields method
  - Enhanced parseDirective with unknown directive detection
  - Added logging integration with slog
  - Strict mode validation for required fields
  - Invalid value validation (negative counts)

---

## Verification

- [x] `go build ./pkg/hpcparser/...` passes
- [x] `go vet ./pkg/hpcparser/...` passes
- [x] Strict mode rejects missing required fields
- [x] Permissive mode returns warnings for unknowns
- [x] All ParseError instances include Line and Field
- [x] ErrorList collects multiple errors
- [x] Logging uses slog

---

## Deviations from Plan

None - plan executed exactly as written.

---

## Next Phase Readiness

**Blockers:** None

**Ready for:** Phase 02 (next phase)

**Notes:**
- Strict mode implementation complete
- Error handling philosophy from CONTEXT.md Section 5 fully implemented
- QUAL-01 (line numbers), QUAL-02 (field context), QUAL-04 (strict mode) achieved
- Parser options provide extensible configuration pattern

---

## Metrics

- Duration: 2 min
- Tasks: 2/2 (100%)
- Commits: 2
- Lines added: 274
- Lines modified: 2
