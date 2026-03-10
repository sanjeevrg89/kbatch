# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-03-10)

**Core value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.
**Current focus:** v2.0 Phase 16 -- Source Location & Error Recovery

## Current Position

Phase: 16 of 20 (Source Location & Error Recovery)
Plan: 0 of TBD in current phase
Status: Ready to plan
Last activity: 2026-03-10 -- v2.0 roadmap created

Progress: v1.0 [########################################] 100%
Progress: v1.1 [########################################] 100% (shipped)
Progress: v2.0 [________________________________________] 0%

## Performance Metrics

**v1.0 Velocity:**
- Total plans completed: 33
- Average duration: 3 min
- Total execution time: 1.47 hours
- Timeline: 11 days (2026-02-25 to 2026-03-07)

**v1.1 Velocity:**
- Total plans completed: 15 (2 skipped)
- Average duration: 4 min
- Total execution time: ~1 hour
- Timeline: 2 days (2026-03-08 to 2026-03-09)

## Accumulated Context

### Decisions

See PROJECT.md Key Decisions table for full list.

v2.0-specific constraints:
- All new IR types must use `omitempty` JSON tags (semver / SDK compat)
- New capabilities use new interfaces (Generator, CoverageReporter), not Parser modifications
- Only new dependency: `alecthomas/participle/v2` for constraint grammars
- Source tracking is opt-in (`WithSourceTracking()`) for zero overhead by default

### Pending Todos

- [ ] Manually create LICENSE file (Apache 2.0 full text)
- [ ] Manually create CODE_OF_CONDUCT.md (Contributor Covenant v2.1)
- [ ] Manually create SECURITY.md (private vulnerability reporting)

### Blockers/Concerns

None.

## Session Continuity

Last session: 2026-03-10
Stopped at: v2.0 roadmap created, ready to plan Phase 16
Resume file: None
