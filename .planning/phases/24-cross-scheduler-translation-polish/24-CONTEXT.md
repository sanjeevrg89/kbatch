# Phase 24: Cross-Scheduler Translation & Polish - Context

**Gathered:** 2026-03-17
**Status:** Ready for planning

<domain>
## Phase Boundary

Array and dependency fields survive cross-scheduler translation with lossy-translation diagnostics, and the coverage matrix reflects the new directive support. Round-trip tests verify all 30 scheduler pairs. Diagnostic suggestions fire for common cross-scheduler mistakes.

</domain>

<decisions>
## Implementation Decisions

### Round-Trip Fidelity
- **Semantic equivalence** required for round-trip tests (parse source -> generate target -> re-parse target). Core semantics must match (same array range, same dep types/targets) but formatting/ordering may differ. (Locked decision)
- **All 30 scheduler pairs** (6x5) must be tested for round-trip. No subset — comprehensive coverage. (Locked decision)

### Claude's Discretion
- **Lossy translation diagnostics:** Severity level (Info vs Warning), whether to include actionable suggestions, whether to emit commented-out placeholders or diagnostic-only, and whether to aggregate a summary diagnostic. Claude picks based on semantic impact.
- **Loss assertion in tests:** Whether round-trip tests assert specific diagnostic messages for known losses, or just verify no crash. Claude picks.
- **Translate API surface:** Whether to provide a convenience Translate() function or have users compose Parse+Generate. Claude picks based on existing patterns.
- **Coverage matrix format:** How array/dependency entries are organized (new rows, new category), whether parse/generate are separate columns, CLI queryability, and whether limitation notes appear in the matrix or only runtime diagnostics. Claude picks based on existing coverage matrix structure from Phase 20.

</decisions>

<specifics>
## Specific Ideas

- The user wants comprehensive testing — all 30 pairs, no shortcuts
- Semantic equivalence (not structural identity) is the bar — practical, not pedantic
- Phase 22 (array jobs) and Phase 23 (dependency graphs) provide all the parsing/generation infrastructure — Phase 24 focuses on making them work across schedulers and documenting coverage

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 24-cross-scheduler-translation-polish*
*Context gathered: 2026-03-17*
