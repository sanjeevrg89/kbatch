# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-03-15)

**Core value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.
**Current focus:** v2.1 Phase 24 — Cross-Scheduler Translation & Polish

## Current Position

Phase: 24 of 25 (Cross-Scheduler Translation & Polish)
Plan: 01, 02, 03, 04 of TBD (all complete)
Status: Executing Wave 2
Last activity: 2026-03-17 — Completed 24-04-PLAN.md (30-pair ArraySpec and DependencyExpr round-trip tests)

Progress: v1.0 [########################################] 100% (shipped)
Progress: v1.1 [########################################] 100% (shipped)
Progress: v2.0 [########################################] 100% (shipped)
Progress: v2.1 [##############################          ] 75%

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
- Standard Go WASM (not TinyGo) — participle/v2 requires full reflect
- Two WASM targets: GOOS=js for browser, GOOS=wasip1 for edge
- LSF -w boolean expression parser COMPLETE (recursive descent, fec33cc)
- DAG[T comparable] uses Kahn's algorithm for topological sort (deterministic, iterative)
- Generic graph types pattern: DAG[T comparable] for type-safe graph operations
- ArrayRange.Start/End always serialized (no omitempty) for zero-index clarity
- DependencyExpr uses string constants for human-readable JSON
- 100K safety limit on ArraySpec.Expand() prevents OOM
- Python SDK ArraySpec.count mirrors Go Count() arithmetic exactly
- Python SDK DependencyExpr uses plain strings for op/type (not enums) matching Go constants
- No regex for array spec parsing -- simple string splitting is clearer and faster
- Range validation deferred to ArraySpec.Validate(), not ParseArraySpec
- LSF bracket absorption: job[1-10] tokenized as single ident (not separate bracket tokens)
- LSF same-op flattening: consecutive AND/OR chains collapse to single node with N children
- LSF hard error on unknown condition names; caller emits SeverityWarning with nil DependencyExpr
- LSF relational exit specs stored in Raw field; integer exit codes stored in ExitCode field
- Slurm native "after" token aliases to DepAfterStart via slurmDepTypeAliases map (same in PBS)
- PBS "beforenotok" aliases to DepBeforeFail; no singleton support in PBS
- OR/NOT DependencyExpr nodes fall back to Raw string in Slurm/PBS serializers
- LSF serializer wraps OR children inside AND in parens to preserve precedence on round-trip
- LSF exit(job, N) only emitted when ExitCode != 0; bare exit(job) otherwise
- SGE stores all -hold_jid targets in a single DepAfterOK leaf (not N leaves) matching one-directive semantics
- LoadLeveler serializeLLDep falls back to expr.Raw for OR/NOT nodes (LL has no boolean dep syntax)
- HTCondor DependencyExpr flattens to unique parent names only; full graph in Extensions["dagDependencies"]
- HTCondor generator emits '# Dependency:' comment not ClassAd key (no native submit-file dep directive)
- Generate() delegates to GenerateDetailed() as thin wrapper — avoids duplicating generation logic (24-01)
- assertArraySpecEquivalent excludes Name (LSF-specific) and Raw; normalises Step 0==1 for comparison (24-04)
- assertDepExprEquivalent excludes Raw; ExitCode only checked when both non-zero (24-04)
- Lossy translation tests assert diagnostic Field+Severity only — not message text — for maintainability (24-04)
- HTCondor-as-source array tests use Count() comparison only — queue N → 0-based range with no step semantics (24-04)
- DetailedGenerator.GenerateDetailed emits SeverityWarning diagnostics; strict mode converts to error at return (24-01)
- LSF emits zero diagnostics by design — it natively supports AND/OR/NOT boolean dep expressions and all array features (24-01)
- CommonTypos cross-scheduler patterns anchor on scheduler prefix (#SBATCH, #PBS, etc.) to fire only in wrong-scheduler context
- KnownDirectives extended: gridengine -tc/-hold_jid/-hold_jid_ad, lsf -w, loadleveler dependency
- Coverage MapsTo must use current IR type names (ArraySpec, DependencyExpr) — stale names cause EquivalenceMatrix concept splitting
- StatusUnsupported features still get a MapsTo entry so they appear as explicit gaps in the EquivalenceMatrix
- External test package (coverage_test) used for tests that import schedulers to avoid circular import with coverage pkg

### Pending Todos

- [ ] Manually create LICENSE file (Apache 2.0 full text)
- [ ] Manually create CODE_OF_CONDUCT.md (Contributor Covenant v2.1)
- [ ] Manually create SECURITY.md (private vulnerability reporting)

### Blockers/Concerns

None.

## Session Continuity

Last session: 2026-03-17T16:58:17Z
Stopped at: Completed 24-04-PLAN.md (30-pair ArraySpec and DependencyExpr round-trip tests)
Resume file: None
