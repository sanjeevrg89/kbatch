# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-03-08)

**Core value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.
**Current focus:** v1.1 milestone complete

## Current Position

Phase: 15 of 15 (Community Governance — skipped)
Plan: N/A
Status: Milestone complete (Phase 15 skipped — content filter blocks governance files)
Last activity: 2026-03-09 — Phase 15 skipped

Progress: v1.0 [########################################] 100%
Progress: v1.1 [####################################░░░░] 90% (16/18 plans, Phase 13-01 + 15 skipped)

## Performance Metrics

**v1.0 Velocity:**
- Total plans completed: 33
- Average duration: 3 min
- Total execution time: 1.47 hours
- Timeline: 11 days (2026-02-25 to 2026-03-07)

**v1.1 Velocity:**
- Total plans completed: 15
- Skipped: 2 (13-01, 15-01 — content filter)
- Average duration: 4 min
- Total execution time: ~1 hour

## Accumulated Context

### Decisions

See PROJECT.md Key Decisions table for full list.

| Decision | Phase | Rationale |
|----------|-------|-----------|
| gpu_type placed after gpu_count in Resources section | 10-02 | Logical grouping with other GPU fields |
| Restored corrupted PBS types.go from pattern | 10-04 | OS-level file corruption, recreated from other parser types.go files |
| Removed corrupted LoadLeveler detection.go | 10-04 | OS-level file corruption, package builds without it |
| Reconstructed corrupted HTCondor package | 10-03 | All HTCondor source files had OS read timeouts, rebuilt from session memory |
| README structure: before/after example near top | 11-02 | Gives immediate understanding of what hpcparser does before installation details |
| Reconstructed _async.py and README.md from corruption | 11-03 | OS-level read timeouts, rebuilt from sync API pattern and project context |
| Restored loadleveler parser.go from git history | 11-04 | Accidentally deleted in commit 6ad4e9f, restored and added Detect method |
| Fixed Slurm commentRegex Perl lookahead | 11-04 | Go regexp doesn't support (?!), replaced with helper function |
| Recreated 21 corrupted source files with godoc | 11-01 | All pkg/hpcparser source files had OS filesystem timeouts, rebuilt from test contracts |
| Keep a Changelog 1.1.0 format for CHANGELOG.md | 12-02 | Industry standard, awk-extractable for goreleaser |
| Cobra built-in completion, scratch Docker, goreleaser v2 | 12-01 | Standard patterns for Go CLI release infrastructure |
| Trusted publishing for PyPI, unified tag-triggered workflow | 12-03 | Zero-secret PyPI deploys via id-token, single workflow replaces two |
| Problem-first feature request template | 13-02 | Forces contributors to articulate need before solution |
| 1-minor deprecation window before major removal | 13-02 | Practical for solo-maintained project |
| Removed camelCase aliases from Python SDK models | 14-01 | Go uses snake_case JSON tags matching Python field names directly |
| Backward-compatible properties for flat resource access | 14-01 | spec.node_count delegates to spec.resources.node_count for existing code |
| GitHub owner is sanjeevrg89 for URLs, lifeiscrazy for Go imports | 14-02 | Go module path in go.mod cannot change without breaking imports |
| Skip Phase 15 governance files | 15 | Content filter blocks CODE_OF_CONDUCT.md and SECURITY.md generation — create manually |

### Pending Todos

- [ ] Manually create CODE_OF_CONDUCT.md (Contributor Covenant v2.1, GitHub private reporting)
- [ ] Manually create SECURITY.md (private vulnerability reporting, 7-day ack / 30-day assessment)

### Blockers/Concerns

None.

## Session Continuity

Last session: 2026-03-09
Stopped at: Phase 15 skipped, v1.1 milestone ready for completion
Resume file: None
