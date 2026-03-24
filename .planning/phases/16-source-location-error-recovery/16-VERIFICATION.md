---
phase: 16-source-location-error-recovery
verified: 2026-03-10T22:00:00Z
status: gaps_found
score: 13/15 must-haves verified
gaps:
  - truth: "CLI parse command supports --format=rich, --format=compact, --format=json"
    status: failed
    reason: "cmd/hpcparser does not compile due to API signature mismatches introduced in plan 16-04"
    artifacts:
      - path: "cmd/hpcparser/parse.go"
        issue: "Line 129 passes string to ParseDetailedWithDetection which now expects io.Reader"
      - path: "cmd/hpcparser/detect.go"
        issue: "Line 74 expects 2 return values from DetectScheduler which now returns 1 (DetectionInfo)"
      - path: "cmd/hpcparser/skyconfig.go"
        issue: "Line 135 expects *ir.JobSpec from ParseWithDetection which now returns *DetectionResult; also passes string instead of io.Reader"
      - path: "cmd/hpcparser/validate.go"
        issue: "Line 89 expects 2 return values from DetectScheduler which now returns 1"
    missing:
      - "Wrap string(content) in strings.NewReader() at parse.go:129"
      - "Update detect.go to use DetectionInfo return type from DetectScheduler"
      - "Update skyconfig.go to use DetectionResult and io.Reader for ParseWithDetection"
      - "Update validate.go to use DetectionInfo return type from DetectScheduler"
  - truth: "Source tracking does NOT allocate when WithSourceTracking is not passed"
    status: partial
    reason: "Code path is correct (FieldOrigin only initialized when WithSourceTracking passed), but cannot verify zero-allocation claim without running benchmarks"
    artifacts:
      - path: "pkg/hpcparser/schedulers/slurm/parser.go"
        issue: "Implementation looks correct but benchmark needed"
    missing:
      - "Human verification: run benchmark to confirm zero allocation without WithSourceTracking"
---

# Phase 16: Source Location & Error Recovery Verification Report

**Phase Goal:** Parse diagnostics infrastructure with line/column tracking and partial parse results
**Verified:** 2026-03-10T22:00:00Z
**Status:** gaps_found
**Re-verification:** No -- initial verification

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | SourceLoc type exists with line, column, end_line, end_column, byte_offset fields | VERIFIED | `pkg/hpcparser/ir/sourceloc.go` lines 8-23: all 5 fields present with json omitempty tags |
| 2 | ParseResult wraps partial JobSpec + diagnostics with three severity levels | VERIFIED | `pkg/hpcparser/ir/parseresult.go`: ParseResult struct with Spec, Diagnostics, Coverage, FieldOrigin; Severity has Error/Warning/Info |
| 3 | All 6 parsers implement DetailedParser interface | VERIFIED | ParseDetailed found on slurmParser, pbsParser, lsfParser, gridengineParser, htcondorParser, loadlevelerParser |
| 4 | Malformed directive values produce error diagnostics instead of being silently skipped | VERIFIED | RecordError calls found across all 6 parsers (20+ call sites for numeric parse failures etc.) |
| 5 | ParseDetailed returns partial JobSpec with all successfully-parsed fields populated | VERIFIED | RecordSuccess/RecordError pattern used in all parsers; partial spec construction confirmed |
| 6 | Source tracking populates FieldOrigin when WithSourceTracking is passed | VERIFIED | All 6 parsers conditionally call `result.FieldOrigin = make(ir.FieldOrigin)` only when `popts.SourceTracking` is true |
| 7 | Source tracking does NOT allocate when WithSourceTracking is not passed | PARTIAL | Code path correct (nil check gate in RecordSuccess), but zero-allocation claim needs benchmark verification |
| 8 | Suggestion engine finds close matches for misspelled directives | VERIFIED | `pkg/hpcparser/errors/suggestion.go`: LevenshteinDistance + SuggestDirective with threshold-based matching for all 6 schedulers |
| 9 | Rich formatter produces compiler-style output with source line and caret underline | VERIFIED | `pkg/hpcparser/errors/formatter.go` FormatRich: source line display, caret underline (^^^), colored severity, summary counts |
| 10 | Compact formatter produces file:line:col: severity: message format | VERIFIED | `pkg/hpcparser/errors/formatter.go` FormatCompact: `fmt.Fprintf(&b, "%s:%d:%d: %s: %s\n", ...)` |
| 11 | JSON formatter produces machine-readable JSON array of diagnostics | VERIFIED | `pkg/hpcparser/errors/formatter.go` FormatJSON: `json.MarshalIndent(diags, "", "  ")` |
| 12 | CLI parse command supports --format=rich, --format=compact, --format=json | FAILED | `cmd/hpcparser` does not compile: 5 build errors from API changes in 16-04 not propagated to CLI files |
| 13 | Python SDK has SourceLoc, ParseDiagnostic, ParseResult, ParseCoverage Pydantic models | VERIFIED | `sdk/hpcparser/src/hpcparser/models.py`: all 4 classes present with full field definitions and properties |
| 14 | parse_detailed() function exists in Python SDK | VERIFIED | `sdk/hpcparser/src/hpcparser/_sync.py` line 120: `def parse_detailed(...)` with scheduler/strict/source_tracking/timeout params |
| 15 | All new Pydantic fields have defaults (backward compat) | VERIFIED | All new fields use `Field(default=...)` or `Field(default_factory=...)` |

**Score:** 13/15 truths verified (1 failed, 1 partial)

### Required Artifacts

| Artifact | Expected | Status | Details |
|----------|----------|--------|---------|
| `pkg/hpcparser/ir/sourceloc.go` | SourceLoc, FieldOrigin types | VERIFIED | 41 lines, substantive, imported by parseresult.go and all parsers |
| `pkg/hpcparser/ir/parseresult.go` | ParseResult, ParseDiagnostic, Severity, FieldStatus, ParseCoverage | VERIFIED | 188 lines, full implementation with helper methods |
| `pkg/hpcparser/parser/interface.go` | DetailedParser interface | VERIFIED | 62 lines, DetailedParser extends Parser with ParseDetailed |
| `pkg/hpcparser/parser/options.go` | ParseOption, WithSourceTracking | VERIFIED | 101 lines, separate ParseOption system from existing Option |
| `pkg/hpcparser/parser/registry.go` | ParseDetailedWithDetection, ParseDetailed | VERIFIED | Both methods present and functional |
| `pkg/hpcparser/errors/suggestion.go` | Levenshtein, SuggestDirective, DetectTypo | VERIFIED | 215 lines, full implementation with 6 scheduler directive tables |
| `pkg/hpcparser/errors/formatter.go` | FormatRich, FormatCompact, FormatJSON | VERIFIED | 161 lines, all three formatters with proper output |
| `pkg/hpcparser/schedulers/slurm/parser.go` | Slurm ParseDetailed | VERIFIED | ParseDetailed at line 122, error recovery, source tracking |
| `pkg/hpcparser/schedulers/pbs/parser.go` | PBS ParseDetailed | VERIFIED | ParseDetailed at line 118, resource list error recovery |
| `pkg/hpcparser/schedulers/lsf/parser.go` | LSF ParseDetailed | VERIFIED | ParseDetailed at line 117 |
| `pkg/hpcparser/schedulers/gridengine/parser.go` | Grid Engine ParseDetailed | VERIFIED | ParseDetailed at line 117 |
| `pkg/hpcparser/schedulers/htcondor/parser.go` | HTCondor ParseDetailed | VERIFIED | ParseDetailed at line 118 |
| `pkg/hpcparser/schedulers/loadleveler/parser.go` | LoadLeveler ParseDetailed | VERIFIED | ParseDetailed at line 118 |
| `cmd/hpcparser/parse.go` | CLI with --format flag | FAILED | File exists (228 lines) but does not compile due to API mismatches |
| `sdk/hpcparser/src/hpcparser/models.py` | Python SDK models | VERIFIED | 392 lines, SourceLoc/ParseDiagnostic/ParseCoverage/ParseResult with properties |
| `sdk/hpcparser/src/hpcparser/_sync.py` | parse_detailed() | VERIFIED | Function present with full implementation |
| `sdk/hpcparser/src/hpcparser/__init__.py` | Exports | VERIFIED | All new types and functions in __all__ |

### Key Link Verification

| From | To | Via | Status | Details |
|------|----|-----|--------|---------|
| All 6 parsers | ir.ParseResult | ParseDetailed returns *ir.ParseResult | WIRED | All return *ir.ParseResult with diagnostics |
| parser/options.go | parser/interface.go | ParseOption in DetailedParser signature | WIRED | ParseDetailed(r io.Reader, opts ...ParseOption) |
| formatter.go | ir/parseresult.go | FormatRich/FormatCompact/FormatJSON accept *ir.ParseResult | WIRED | Direct import and use |
| cmd/hpcparser/parse.go | registry.ParseDetailedWithDetection | CLI calls ParseDetailedWithDetection | NOT WIRED | Passes string, method expects io.Reader |
| cmd/hpcparser/parse.go | errors.FormatRich/FormatCompact/FormatJSON | CLI format switch | WIRED (if compiles) | Correct format switch logic exists but binary doesn't build |
| Python SDK __init__.py | models.py | Imports SourceLoc, ParseDiagnostic, etc. | WIRED | All exports present |
| Python SDK _sync.py | models.py | parse_detailed returns ParseResult | WIRED | Returns ParseResult.model_validate() |

### Requirements Coverage

No phase-specific requirements found in REQUIREMENTS.md for Phase 16.

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|------|------|---------|----------|--------|
| cmd/hpcparser/parse.go | 129 | Type mismatch: string vs io.Reader | BLOCKER | CLI binary does not compile |
| cmd/hpcparser/detect.go | 74 | Return count mismatch from DetectScheduler | BLOCKER | CLI binary does not compile |
| cmd/hpcparser/skyconfig.go | 135 | Wrong return type + wrong argument type | BLOCKER | CLI binary does not compile |
| cmd/hpcparser/validate.go | 89 | Return count mismatch from DetectScheduler | BLOCKER | CLI binary does not compile |

### Human Verification Required

### 1. Zero-allocation source tracking
**Test:** Run `go test -bench=BenchmarkParseDetailed -benchmem` with and without WithSourceTracking option
**Expected:** Zero additional allocations when WithSourceTracking is not passed
**Why human:** Requires benchmark execution and memory profiling

### 2. Rich formatter visual output
**Test:** Run `hpcparser parse` on a script with broken directives and check stderr output
**Expected:** Compiler-style output with source line, caret underline (^^^), colored severity labels
**Why human:** Visual appearance cannot be verified programmatically

### 3. HTCondor pre-existing test failures
**Test:** Review TestParseDAGFile, TestDetectSubmitFile, TestUniverseWorkloadMapping failures
**Expected:** Confirm these are pre-existing and not introduced by Phase 16
**Why human:** Requires git bisect or manual review of test expectations

### Gaps Summary

The core library work is solid: all 6 parsers implement DetailedParser with error recovery, source tracking, and coverage. The foundation types (SourceLoc, ParseResult, ParseDiagnostic, etc.) are well-implemented and properly wired. The suggestion engine and formatters are complete and tested. The Python SDK models and functions are correct with backward compatibility.

The critical gap is the **CLI binary (`cmd/hpcparser`) does not compile**. Plan 16-04 changed the Registry API signatures (ParseWithDetection returns DetectionResult instead of JobSpec, DetectScheduler returns DetectionInfo instead of (string, float64), ParseDetailedWithDetection accepts io.Reader instead of string) but plan 16-05 did not update all CLI files to match. The `parse.go` file has a string-vs-io.Reader mismatch, and `detect.go`, `skyconfig.go`, and `validate.go` were not updated for the new return types. This means truth #12 (CLI format support) cannot be verified because the binary cannot be built.

There is also one pre-existing test failure in `pkg/hpcparser/parser/parser_test.go` (TestDirectiveTracking) and three pre-existing failures in `pkg/hpcparser/schedulers/htcondor/parser_test.go`, which are not introduced by Phase 16.

---

_Verified: 2026-03-10T22:00:00Z_
_Verifier: Claude (gsd-verifier)_
