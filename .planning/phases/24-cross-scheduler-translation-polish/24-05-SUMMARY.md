---
phase: 24-cross-scheduler-translation-polish
plan: 05
subsystem: schedulers
tags: [translate, convenience-api, integration-tests, diagnostics]

requires:
  - phase: 24-01
    provides: DetailedGenerator interface and GenerateDetailed on registry
provides:
  - Translate() convenience function composing Parse + GenerateDetailed
  - TranslateResult type with Script and Diagnostics
  - Integration tests verifying SC1 (Slurm array→PBS throttle diagnostic) and SC2 (LSF OR-dep→Slurm diagnostic)
affects: [public API surface for cross-scheduler translation]

key-files:
  created:
    - pkg/hpcparser/schedulers/translate.go
    - pkg/hpcparser/schedulers/translate_test.go

key-decisions:
  - "Translate() creates fresh registries per call (no caching) — callers can compose manually for performance"
  - "TranslateResult mirrors GenerateResult but lives in schedulers package for public API cleanliness"
  - "spec.SourceScheduler set automatically for provenance tracking"

duration: ~3min
completed: 2026-03-17
---

# Phase 24 Plan 05: Translate Convenience Function & Integration Tests

**Translate() API composing Parse + GenerateDetailed with 6 integration tests verifying lossy-translation diagnostics**

## Accomplishments

- Created `Translate()` convenience function in `pkg/hpcparser/schedulers/translate.go`
- Created `TranslateResult` type with `Script` and `Diagnostics` fields
- 6 integration tests passing:
  - `TestTranslateSlurmArrayToPBS` — SC1: throttle diagnostic emitted
  - `TestTranslateLSFOrDepToSlurm` — SC2: OR-dep diagnostic emitted
  - `TestTranslateLosslessSlurmToSGE` — no diagnostics (fully lossless)
  - `TestTranslateInvalidSourceScheduler` — error on unknown source
  - `TestTranslateInvalidTargetScheduler` — error on unknown target
  - `TestTranslateStrictMode` — error returned on lossy translation

## Task Commits

1. **Task 1: Translate function** - `8bfea60`
2. **Task 2: Integration tests** - `fc361ac`

## Deviations from Plan

- `generator.WithSourceScheduler` option did not exist; simplified to just setting `spec.SourceScheduler` directly and passing user opts through unchanged.

---
*Phase: 24-cross-scheduler-translation-polish*
*Completed: 2026-03-17*
