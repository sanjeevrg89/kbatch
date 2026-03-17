# Phase 22: Array Job Parsing & Generation - Context

**Gathered:** 2026-03-16
**Status:** Ready for planning

<domain>
## Phase Boundary

All 6 scheduler parsers extract array job directives into structured ArraySpec (from Phase 21), and all 6 generators emit correct array directives from ArraySpec. Includes LoadLeveler multi-step diagnostic (not mapped to ArraySpec) and array environment variable cross-reference table. No dependency parsing in this phase.

</domain>

<decisions>
## Implementation Decisions

### Parsing Edge Cases
- Individual indices in comma-separated specs (e.g., `--array=1,3,5-10,20`) become single-element ArrayRange entries (Start=N, End=N) — uniform representation decided by user
- Claude's Discretion: malformed array spec handling (warn-and-skip vs best-effort)
- Claude's Discretion: overlapping range normalization (preserve vs merge)
- Claude's Discretion: LSF -J name extraction — whether to set both ArraySpec.Name and JobSpec.JobName

### HTCondor Queue Forms
- Claude's Discretion: parsing depth for advanced queue forms (simple N only vs parsing matching/from/in) — note ADV-01 defers advanced forms to v2.2+
- Claude's Discretion: implicit `queue 1` handling (nil ArraySpec vs inferred single index)
- Claude's Discretion: variable reference in queue count (`$(count)`) — emit diagnostic since parser is static analysis

### LoadLeveler Multi-Step
- Claude's Discretion: diagnostic message content and tone for multi-step jobs not being array jobs

### Generator Loss Behavior
- Always emit a diagnostic for every lossy translation — user always knows what was dropped (user decision)
- Diagnostics should include workaround suggestions when a reasonable workaround exists (user decision)
- HTCondor generation from multi-range spec: emit `queue N` using total count with diagnostic that index mapping differs (user decision)
- Claude's Discretion: same-scheduler round-trip test scope (Phase 22 vs defer to Phase 24 per GEN-03)

### Environment Variable Cross-Reference
- Both a runtime-queryable Go data structure AND markdown documentation (user decision)
- Include the full set of array env vars per scheduler: task ID + job ID + first/last/step/count where available (user decision)
- Claude's Discretion: workaround notes for gaps in scheduler env var coverage
- Claude's Discretion: integration with Phase 20 coverage matrix vs standalone structure

### Claude's Discretion
- Malformed array spec handling strategy
- Overlapping range normalization approach
- LSF -J name extraction scope
- HTCondor queue parsing depth (respecting v2.2+ deferral)
- HTCondor implicit queue handling
- HTCondor variable reference diagnostics
- LoadLeveler diagnostic messaging
- Round-trip test scope for this phase
- Env var gap workaround notes
- Coverage matrix integration approach

</decisions>

<specifics>
## Specific Ideas

- Generators must always emit diagnostics for lossy translations — no silent drops
- Diagnostics should be actionable: include workaround suggestions where possible
- Env var table should be comprehensive: full set per scheduler, not just task ID
- Both code (queryable) and docs (readable) for the env var cross-reference

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 22-array-job-parsing-generation*
*Context gathered: 2026-03-16*
