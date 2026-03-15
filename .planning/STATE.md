# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-03-15)

**Core value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.
**Current focus:** v2.1 — Advanced Parsing & WebAssembly

## Current Position

Phase: Not started (defining requirements)
Plan: —
Status: Defining requirements
Last activity: 2026-03-15 — Milestone v2.1 started

Progress: v1.0 [########################################] 100% (shipped)
Progress: v1.1 [########################################] 100% (shipped)
Progress: v2.0 [########################################] 100% (shipped)
Progress: v2.1 [                                        ] 0%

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

**v2.0 Velocity:**
- Plans completed: 24 (Phase 16: 6, Phase 17: 5, Phase 18: 4, Phase 19: 4, Phase 20: 5)
- Commits: 50
- Files changed: 139
- Lines added: 23,652
- Timeline: 5 days (2026-03-10 to 2026-03-14)

## Accumulated Context

### Decisions

See PROJECT.md Key Decisions table for full list.

v2.1-specific constraints:
- All new IR types must use `omitempty` JSON tags (semver / SDK compat)
- WASM build must not break existing Go build or Python SDK
- Array/dependency types follow same pattern as ConstraintExpr (pointer fields, nil = absent)

### Pending Todos

- [ ] Manually create LICENSE file (Apache 2.0 full text)
- [ ] Manually create CODE_OF_CONDUCT.md (Contributor Covenant v2.1)
- [ ] Manually create SECURITY.md (private vulnerability reporting)

### Blockers/Concerns

None.

## Session Continuity

Last session: 2026-03-15
Stopped at: Defining v2.1 requirements
Resume file: None
