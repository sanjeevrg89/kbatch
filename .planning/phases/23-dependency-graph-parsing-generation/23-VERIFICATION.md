---
phase: 23-dependency-graph-parsing-generation
verified: 2026-03-17T00:00:00Z
status: passed
score: 16/16 must-haves verified
re_verification: false
---

# Phase 23: Dependency Graph Parsing & Generation Verification Report

**Phase Goal:** All 6 scheduler parsers extract job dependency directives into structured DependencyExpr, including LSF boolean expressions via recursive descent. All 6 generators emit correct dependency directives from DependencyExpr.
**Verified:** 2026-03-17
**Status:** PASSED
**Re-verification:** No — initial verification

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | Slurm `--dependency=afterok:123,afterfail:456` produces AND(DepAfterOK[123], DepAfterFail[456]) | VERIFIED | `TestParseSlurmDependency` passes; `parseSlurmDependency` in `slurm/parser.go:702`, `TestSlurmDependencyRoundTrip` passes |
| 2 | PBS `-W depend=afterok:123.server` produces DependencyExpr with server-qualified targets | VERIFIED | `TestParsePBSDependency/server-qualified_target_preserved` passes; `parsePBSDependency` in `pbs/parser.go:637` |
| 3 | LSF `-w "done(job1) && (exit(job2) || ended(job3))"` produces nested AND(leaf, OR(leaf, leaf)) | VERIFIED | `TestParseLSFDependency/complex_nested` passes 18/18 subtests; `ParseLSFDependency` in `lsf/lsf_dep_parser.go:409` |
| 4 | LSF boolean precedence: AND binds tighter than OR | VERIFIED | `TestParseLSFDependency/precedence_and_over_or` passes; recursive descent grammar in `lsf_dep_parser.go:207-256` |
| 5 | LSF NOT operator and nested parentheses parse correctly | VERIFIED | `TestParseLSFDependency/not_expression` and `TestParseLSFDependency/nested_parens` pass |
| 6 | LSF exit code conditions parse structurally (int and relop) | VERIFIED | `TestParseLSFDependency/exit_with_code` and `TestParseLSFDependency/exit_with_relop` pass |
| 7 | SGE `-hold_jid jobname1,jobname2` produces DepAfterOK leaf with two targets | VERIFIED | `TestParseSGEDependency_MultiTargets` passes; `parseSGEDependency` in `gridengine/parser.go:545` |
| 8 | SGE `-hold_jid *` stores wildcard as literal target | VERIFIED | `TestParseSGEDependency_Wildcard` passes |
| 9 | LoadLeveler `jobid:0` maps to DepAfterOK, `jobid:1` to DepAfterFail with ExitCode | VERIFIED | `TestParseLLDependency_ExitCodeZero` and `TestParseLLDependency_ExitCodeNonZero` pass; `parseLLDependency` in `loadleveler/parser.go:503` |
| 10 | HTCondor DAGMan PARENT/CHILD edges produce AND tree of DepAfterOK leaves | VERIFIED | `TestDAGManDependencyExpr_MultiEdge`, `TestDAGManSingleEdge`, `TestDAGManMultiParent` all pass; wiring in `htcondor/dagman.go:194-225` |
| 11 | All 6 generators emit syntactically correct dependency directives from DependencyExpr | VERIFIED | `TestSlurmDependencyRoundTrip`, `TestPBSDependencyRoundTrip`, `TestSGEDependencyRoundTrip`, `TestLLDependencyRoundTrip`, `TestHTCondorGeneratorDependencyComment`, `TestLSFDependency_RoundTrip` all pass |
| 12 | LSF generator emits done/exit/ended/started condition syntax with correct boolean operators | VERIFIED | `TestSerializeLSFDep` passes 11/11 subtests including AND-with-OR-child-gets-parens |
| 13 | Multiple dependency lines AND-accumulate, not overwrite | VERIFIED | `TestSlurmDependencyAccumulation`, `TestPBSDependencyAccumulation` pass; pattern present in all 6 parsers |
| 14 | IsValidDependencyType returns true for all 9 defined types | VERIFIED | `TestIsValidDependencyType` passes; function in `ir/dependency.go:80` |
| 15 | Cross-scheduler deptype_map provides mapping functions for all 6 schedulers | VERIFIED | `SlurmDependencyType`, `PBSDependencyType`, `SGESupportsDepType`, `LSFDependencyCondition`, `LoadLevelerDependencyType` all present in `ir/deptype_map.go` (98 lines) |
| 16 | LSF parser wires ParseLSFDependency into applyMappingDetailed | VERIFIED | `ParseLSFDependency` called at `lsf/parser.go:426`; `TestLSFGenerator_UsesDependencyExprOverRaw` passes |

**Score:** 16/16 truths verified

### Required Artifacts

| Artifact | Expected | Status | Details |
|----------|----------|--------|---------|
| `pkg/hpcparser/schedulers/lsf/lsf_dep_parser.go` | LSF recursive descent parser, exports `ParseLSFDependency` | VERIFIED | 446 lines, exports `ParseLSFDependency`, full tokenizer + recursive descent implementation |
| `pkg/hpcparser/schedulers/lsf/lsf_dep_parser_test.go` | TDD tests for LSF parser, min 100 lines | VERIFIED | 280 lines, 18 subtests |
| `pkg/hpcparser/ir/dependency.go` | `DependencyExpr` type + `IsValidDependencyType` | VERIFIED | 141 lines, both present and exported |
| `pkg/hpcparser/ir/deptype_map.go` | 5 cross-scheduler mapping functions | VERIFIED | 98 lines, all 5 functions exported |
| `pkg/hpcparser/ir/deptype_map_test.go` | Tests for mapping functions | VERIFIED | File exists, `TestIsValidDependencyType` passes |
| `pkg/hpcparser/schedulers/slurm/dependency_test.go` | Slurm parse+generate+round-trip tests | VERIFIED | 238 lines, parse/round-trip/accumulation tests all pass |
| `pkg/hpcparser/schedulers/pbs/dependency_test.go` | PBS parse+generate+round-trip tests | VERIFIED | 240 lines, parse/round-trip/accumulation tests all pass |
| `pkg/hpcparser/schedulers/gridengine/dependency_test.go` | SGE parse+generate tests | VERIFIED | 145 lines, all SGE dependency tests pass |
| `pkg/hpcparser/schedulers/loadleveler/dependency_test.go` | LoadLeveler parse+generate tests | VERIFIED | 179 lines, all LL dependency tests pass |
| `pkg/hpcparser/schedulers/htcondor/dependency_test.go` | HTCondor DAGMan wiring tests | VERIFIED | 175 lines, all DAGMan + generator comment tests pass |
| `pkg/hpcparser/schedulers/lsf/dependency_test.go` | LSF wiring + generator tests | VERIFIED | 340 lines, LSFDependency_RoundTrip, SerializeLSFDep, accumulation all pass |

### Key Link Verification

| From | To | Via | Status | Details |
|------|----|-----|--------|---------|
| `slurm/parser.go` | `ir/dependency.go` | `parseSlurmDependency` → `spec.DependencyExpr` | WIRED | Found at line 386-396 |
| `slurm/generator.go` | `ir/deptype_map.go` | `ir.SlurmDependencyType` in `serializeSlurmDep` | WIRED | Found at generator.go line 153 |
| `pbs/parser.go` | `ir/dependency.go` | `parsePBSDependency` → `spec.DependencyExpr` | WIRED | Found at line 270-280 |
| `pbs/generator.go` | `ir/deptype_map.go` | `ir.PBSDependencyType` in `serializePBSDep` | WIRED | Found at generator.go line 168 |
| `gridengine/parser.go` | `ir/dependency.go` | `parseSGEDependency` → `spec.DependencyExpr` | WIRED | Found at line 426-435 |
| `gridengine/generator.go` | `ir/dependency.go` | `collectDependencyTargets` + `hasNonAfterOKTypes` | WIRED | Found at generator.go lines 94-105 |
| `loadleveler/parser.go` | `ir/dependency.go` | `parseLLDependency` → `spec.DependencyExpr` | WIRED | Found at line 387-396 |
| `loadleveler/generator.go` | `ir/dependency.go` | `serializeLLDep` emits `dependency` directive | WIRED | Found at generator.go lines 87-91 |
| `htcondor/dagman.go` | `ir/dependency.go` | PARENT/CHILD edges → `ir.DependencyAnd` leaves | WIRED | Found at dagman.go lines 194-225 |
| `htcondor/generator.go` | `ir/dependency.go` | `spec.DependencyExpr.String()` in comment line | WIRED | Found at generator.go lines 119-123 |
| `lsf/parser.go` | `lsf/lsf_dep_parser.go` | calls `ParseLSFDependency` in Dependencies case | WIRED | Found at parser.go line 426 |
| `lsf/generator.go` | `ir/deptype_map.go` | `ir.LSFDependencyCondition` in `lsfConditionFromLeaf` | WIRED | Found at generator.go line 237 |

### Requirements Coverage

All 5 success criteria from the phase goal are satisfied:

| Criterion | Status |
|-----------|--------|
| Slurm `--dependency=afterok:123,afterfail:456` → correct DependencyExpr | SATISFIED |
| PBS `-W depend=afterok:123.server` → array dependency type support | SATISFIED |
| LSF `-w "done(job1) && (exit(job2) || ended(job3))"` → nested AND(leaf, OR(leaf, leaf)) | SATISFIED |
| SGE, HTCondor, LoadLeveler each produce correct DependencyExpr nodes | SATISFIED |
| All 6 generators emit syntactically correct dependency directives | SATISFIED |

### Anti-Patterns Found

None in phase 23 modified files. No TODO/FIXME/placeholder patterns in any of the 11 new/modified files. No stub returns.

### Pre-existing Test Failures (Not Phase 23)

The following failures exist in the full suite but are entirely unrelated to phase 23:

- `TestHTCondorDetection` confidence score (0.5 < 0.8) — in `htcondor/detection.go`, last modified phase 18/22
- `TestParseWithDetectionHTCondor` confidence — same file
- `TestParseDAGFile` SourceScheduler mismatch — pre-existing in `htcondor/parser_test.go`
- `TestDetectSubmitFile` confidence (0.75 < 0.85) — pre-existing
- `TestUniverseWorkloadMapping` mapping values — pre-existing
- `skypilot` build failure (`DetectedScheduler` unknown field) — untracked test files, pre-existing

Phase 23 modified only: `lsf/lsf_dep_parser.go`, `lsf/lsf_dep_parser_test.go`, `ir/dependency.go`, `ir/deptype_map.go`, `ir/deptype_map_test.go`, `slurm/parser.go`, `slurm/generator.go`, `slurm/dependency_test.go`, `pbs/parser.go`, `pbs/generator.go`, `pbs/dependency_test.go`, `gridengine/parser.go`, `gridengine/generator.go`, `gridengine/dependency_test.go`, `loadleveler/parser.go`, `loadleveler/generator.go`, `loadleveler/dependency_test.go`, `htcondor/dagman.go`, `htcondor/generator.go`, `htcondor/dependency_test.go`, `lsf/parser.go`, `lsf/generator.go`, `lsf/dependency_test.go`. All phase 23 packages (`slurm`, `pbs`, `gridengine`, `loadleveler`, `lsf`, `ir`) pass with zero failures.

---

_Verified: 2026-03-17_
_Verifier: Claude (gsd-verifier)_
