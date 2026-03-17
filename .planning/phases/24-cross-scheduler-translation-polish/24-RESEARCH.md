# Phase 24: Cross-Scheduler Translation & Polish - Research

**Researched:** 2026-03-17
**Domain:** Go — HPC scheduler IR translation, lossy-translation diagnostics, round-trip testing, coverage matrix
**Confidence:** HIGH (all findings derived from reading the actual codebase)

---

## Summary

Phase 24 is a **wiring and testing phase**, not a build phase. Phases 22 and 23 already implemented full `ArraySpec` and `DependencyExpr` parsing and generation in all six schedulers. This phase must (1) make lossy translation emit structured diagnostics instead of comment strings, (2) write 30-pair round-trip tests for array and dependency fields, (3) update the six coverage tables to include array/dependency entries with correct `MapsTo` paths, and (4) add cross-scheduler typo/syntax detection to the suggestion engine.

The infrastructure is mature and consistent. The `generator.GenerateConfig` already has a `Strict bool` field with a `WithStrict()` option but it is unused in generation logic — that is the hook to plug lossy diagnostics into. The existing `roundtrip()` and `doubleRoundTrip()` helpers in `pkg/hpcparser/generator/roundtrip_test.go` provide the exact pattern to extend for array and dependency fields. The `coverage.DirectiveCoverage` struct has `MapsTo` and `Notes` fields that are sufficient to represent the new array/dep entries.

**Primary recommendation:** Add a `GenerateResult` return type to `Generator.Generate` that carries diagnostics alongside the script string, OR emit diagnostics via a side-channel `[]ir.ParseDiagnostic` return. The former is cleanest — it mirrors the existing `ir.ParseResult` pattern and lets callers ignore diagnostics unless they need them.

---

## Standard Stack

This phase is pure Go with no new dependencies. All tools needed are already present in the codebase.

### Core (already present)
| Package | Path | Purpose |
|---------|------|---------|
| `ir` | `pkg/hpcparser/ir/` | `ArraySpec`, `DependencyExpr`, `ParseDiagnostic`, `Severity` |
| `generator` | `pkg/hpcparser/generator/` | `Generator` interface, `GeneratorRegistry`, `GenerateConfig`, `GenerateOption` |
| `parser` | `pkg/hpcparser/parser/` | `Parser` interface, `Registry` |
| `schedulers` | `pkg/hpcparser/schedulers/` | `NewDefaultRegistry()`, `NewDefaultGeneratorRegistry()` |
| `coverage` | `pkg/hpcparser/coverage/` | `DirectiveCoverage`, `CoverageReporter`, `Registry`, `EquivalenceMatrix` |
| `errors` | `pkg/hpcparser/errors/` | `ParseError`, `KnownDirectives`, `SuggestDirective`, `DetectCrossScheduler` |

### Scheduler Implementations
| Scheduler | Generator | Coverage Table |
|-----------|-----------|---------------|
| Slurm | `schedulers/slurm/generator.go` | `schedulers/slurm/coverage.go` |
| PBS | `schedulers/pbs/generator.go` | `schedulers/pbs/coverage.go` |
| LSF | `schedulers/lsf/generator.go` | `schedulers/lsf/coverage.go` |
| GridEngine (SGE) | `schedulers/gridengine/generator.go` | `schedulers/gridengine/coverage.go` |
| HTCondor | `schedulers/htcondor/generator.go` | `schedulers/htcondor/coverage.go` |
| LoadLeveler | `schedulers/loadleveler/generator.go` | `schedulers/loadleveler/coverage.go` |

---

## Architecture Patterns

### Pattern 1: Existing Round-Trip Test Helpers

`pkg/hpcparser/generator/roundtrip_test.go` provides two test helpers that Phase 24 must extend:

```go
// roundTrip: parse(source) -> generate(target) -> parse(target output)
func roundTrip(t *testing.T, sourceScript, sourceScheduler, targetScheduler string) (*ir.JobSpec, *ir.JobSpec)

// doubleRoundTrip: parse(A) -> generate(B) -> parse(B) -> generate(A) -> parse(A)
func doubleRoundTrip(t *testing.T, sourceScript, schedulerA, schedulerB string) (*ir.JobSpec, *ir.JobSpec)
```

The existing `assertJobSpecEquivalent` helper checks everything EXCEPT `ArraySpec` and `DependencyExpr`. Phase 24 must extend it with array and dependency comparisons.

### Pattern 2: Diagnostic Emission in Generators

Currently, lossy translation emits **comment strings** in generated output. Examples already in the codebase:

- PBS generator (`pbs/generator.go` line 108): `# WARNING: PBS -J does not support throttle (was: %%%d)...`
- SGE generator (`gridengine/generator.go` line 101): `# WARNING: SGE only supports hold (afterok) dependencies...`
- HTCondor generator (`htcondor/generator.go` line 150): `# WARNING: HTCondor queue uses 0-based contiguous indices...`
- LoadLeveler generator (`loadleveler/generator.go` line 95): `# WARNING: LoadLeveler does not support array jobs...`

These ARE the lossy-translation diagnostics — they just live as comment strings. Phase 24 must decide whether to keep this pattern or add a structured `GenerateResult` return.

**The decision (Claude's discretion per CONTEXT.md):** Recommend a `GenerateResult` struct holding `Script string` and `Diagnostics []ir.ParseDiagnostic`. This mirrors `ir.ParseResult`, uses the existing `ir.Severity` enum (SeverityWarning/SeverityInfo), and keeps generator signatures backwards-compatible by adding a new `GenerateDetailed()` method alongside the existing `Generate()`.

### Pattern 3: Coverage Table Entry Format

Existing entries in `slurm/coverage.go`:
```go
{
    Directive: "--array",
    Status:    coverage.StatusSupported,
    MapsTo:    "JobSpec.ArrayIndex",
},
{
    Directive: "--dependency",
    Aliases:   []string{"-d"},
    Status:    coverage.StatusSupported,
    MapsTo:    "JobSpec.Dependencies",
},
```

The `--array` entry already exists in Slurm coverage but maps to `JobSpec.ArrayIndex` (the raw string), NOT `JobSpec.ArraySpec` (the parsed IR). This must be updated to reflect that `ArraySpec` is now populated. Similarly, `Dependencies` vs `DependencyExpr` is the same gap.

**For Phase 24:** Update `MapsTo` from `JobSpec.ArrayIndex` to `JobSpec.ArraySpec` and from `JobSpec.Dependencies` to `JobSpec.DependencyExpr` where Phase 22/23 parsing now populates the rich types.

### Pattern 4: Cross-Scheduler Suggestion Detection

`pkg/hpcparser/errors/suggestion.go` has `DetectCrossScheduler(line, currentScheduler)` which already identifies when a line uses a foreign scheduler's directive prefix. The `KnownDirectives` map lists flags per scheduler. `CommonTypos` holds regex patterns.

To add array/dep cross-scheduler suggestions, extend `KnownDirectives` with the array and dependency flags (some may already be there), and extend `CommonTypos` with patterns like:
- `#PBS -J` appearing in a Slurm script (uses `#SBATCH`)
- `--array` in a PBS script
- `-hold_jid` in a Slurm script

---

## Lossy Translation Map (all 30 pairs)

This matrix identifies which source→target pairs involve data loss for array and dependency fields:

### Array Job Loss Matrix

| Source → Target | Loss? | What is lost |
|-----------------|-------|--------------|
| Slurm → PBS | YES (conditional) | Throttle (`%N`) — PBS `-J` has no throttle |
| Slurm → SGE | No loss | SGE `-t` + `-tc` support both range and throttle |
| Slurm → LSF | Partial | Step syntax differs; LSF uses `%throttle` suffix in `-J name[range]%throttle` |
| Slurm → HTCondor | YES | HTCondor `queue N` is count-only, 0-based; multi-range loses structure |
| Slurm → LoadLeveler | YES | LoadLeveler has no array jobs at all |
| PBS → Slurm | No loss | Slurm `--array` supports full PBS `-J` range |
| PBS → SGE | No loss | |
| PBS → LSF | No loss | |
| PBS → HTCondor | YES | Same as Slurm→HTCondor |
| PBS → LoadLeveler | YES | Same as Slurm→LoadLeveler |
| SGE → PBS | YES | `-tc` throttle lost (PBS `-J` has no throttle) |
| LSF → PBS | YES | Throttle `%N` in LSF bracket syntax lost |
| HTCondor → any | YES | Only count known; range structure lost in translation |
| LoadLeveler → any | N/A | LoadLeveler has no array jobs |

### Dependency Loss Matrix

| Source → Target | Loss? | What is lost |
|-----------------|-------|--------------|
| LSF → Slurm | YES | OR (`\|\|`) and NOT (`!`) nodes — Slurm has no OR/NOT dep syntax |
| LSF → PBS | YES | Same — PBS has no OR/NOT dep syntax |
| LSF → SGE | YES | SGE only supports `hold_jid` (afterok); all non-afterok types lost |
| LSF → HTCondor | YES | HTCondor has no native dep mechanism at all; comment only |
| LSF → LoadLeveler | YES | OR/NOT nodes fall back to Raw string |
| Slurm → SGE | YES | Non-afterok types (afterfail, afterany, singleton, etc.) lost |
| Slurm → HTCondor | YES | All deps become comment |
| Slurm → LoadLeveler | YES | singleton has no LoadLeveler equivalent |
| PBS → SGE | YES | Same non-afterok loss |
| PBS → HTCondor | YES | All deps become comment |
| SGE → any | Partial | SGE only has afterok; no loss if target supports afterok |
| HTCondor → any | YES | Deps are only a comment on HTCondor; no structured data to translate |
| LoadLeveler → Slurm | YES | afterany and others become Raw fall-through |
| Singleton (Slurm) → PBS | YES | PBS has no singleton |
| Singleton (Slurm) → SGE/LSF/LL | YES | None support singleton |

---

## Key Code Facts (verified from source)

### Fact 1: Generator interface cannot currently return diagnostics

```go
// pkg/hpcparser/generator/interface.go
type Generator interface {
    Name() string
    Generate(spec *ir.JobSpec, opts ...GenerateOption) (string, error)
}
```

`Generate` returns `(string, error)`. There is no diagnostic channel. Adding `GenerateDetailed` alongside would be the non-breaking approach.

### Fact 2: GenerateConfig.Strict is declared but never consumed

```go
// pkg/hpcparser/generator/options.go
type GenerateConfig struct {
    Strict bool  // "enables strict generation mode where untranslatable features cause errors"
    ...
}
```

None of the six generator implementations actually check `cfg.Strict`. This is the natural wiring point for strict mode (return error instead of warn on lossy translations).

### Fact 3: ir.ParseDiagnostic already has Suggestion field

```go
// pkg/hpcparser/ir/parseresult.go
type ParseDiagnostic struct {
    Severity   Severity
    Location   SourceLoc
    Field      string
    RawValue   string
    Message    string
    Suggestion string  // <-- already exists
}
```

Lossy translation diagnostics should use `Severity: SeverityWarning` and populate `Suggestion` with actionable text (e.g., "PBS does not support throttle; use a job array wrapper script instead").

### Fact 4: assertJobSpecEquivalent does not compare ArraySpec or DependencyExpr

The existing helper in `roundtrip_test.go` (lines 17–83) explicitly compares `JobName`, `Queue`, `Account`, `OutputFile`, `ErrorFile`, `MailUser`, `Resources.*`, `ScriptBody`, and `Environment`. It has no comparison for `ArraySpec` or `DependencyExpr`. Phase 24 must add these comparisons.

### Fact 5: Coverage tables already have array/dependency entries but with stale MapsTo

Slurm coverage.go:
```go
{ Directive: "--array",      Status: StatusSupported, MapsTo: "JobSpec.ArrayIndex" },
{ Directive: "--dependency", Status: StatusSupported, MapsTo: "JobSpec.Dependencies" },
```

Both MapsTo values refer to the raw string fields, not the parsed IR types. After Phase 22/23, `JobSpec.ArraySpec` and `JobSpec.DependencyExpr` are the primary fields. The coverage tables should be updated to reflect this. Recommend updating MapsTo to `JobSpec.ArraySpec` and adding a Note about throttle support per scheduler.

### Fact 6: `GeneratorRegistry.Generate` is a convenience dispatcher

```go
// pkg/hpcparser/generator/registry.go
func (r *GeneratorRegistry) Generate(scheduler string, spec *ir.JobSpec, opts ...GenerateOption) (string, error)
```

A `Translate(source, target string, input io.Reader, opts ...GenerateOption) (string, []ir.ParseDiagnostic, error)` convenience function in the `schedulers` package would compose `parserReg.Parse + genReg.Generate` in one call. This is the recommended API surface for Phase 24 (per CONTEXT.md Claude's discretion).

### Fact 7: 6 schedulers × 5 targets = 30 pairs

The 30 pairs are fully enumerable. The test strategy should use a table-driven test with source script fixtures (one array fixture, one dependency fixture) and a `(source, target)` pair loop. This avoids 30 separate test functions and makes gaps obvious.

### Fact 8: HTCondor has fundamentally different format

HTCondor generates ClassAd submit files (key=value), not shell scripts with comment-directives. The `queue N` line at the end is the only array mechanism — it submits N identical jobs, losing all range/step/throttle structure. Dependencies are emitted as a `# Dependency:` comment only. Both are inherent structural losses. Diagnostics for HTCondor-as-target should use `SeverityWarning`; for HTCondor-as-source they should note that re-parsing recovers only the count.

### Fact 9: LoadLeveler has no array support at all

`loadleveler/generator.go` line 94–97: when `spec.ArraySpec != nil`, it emits two comment lines. There is no `# @ step_name` or equivalent array mechanism in the current implementation. Any source with `ArraySpec` translated to LoadLeveler is a full loss.

### Fact 10: LSF bracket absorption already tokenizes `job[1-10]` as single ident

Per `lsf_dep_parser.go`, the LSF tokenizer absorbs `[1-10]` into the preceding identifier token. The LSF generator combines `-J` with array spec as `name[range]%throttle`. This is already correct for LSF-native round-trips.

---

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| 30-pair test matrix | 30 separate test functions | Table-driven test with `[]struct{src,target}` | Maintainable, makes gaps visible |
| Severity enum for diagnostics | New severity constants | `ir.SeverityWarning`, `ir.SeverityInfo` | Already defined in `ir/parseresult.go` |
| Scheduler-prefix detection | New prefix map | `errors.SchedulerPrefixes` + `errors.DetectCrossScheduler` | Already implemented in `errors/suggestion.go` |
| Coverage matrix format | New format | `coverage.FormatMarkdown`, `coverage.FormatMatrixMarkdown` | Already renders the equivalence matrix |
| Directive suggestion fuzzing | Levenshtein impl | `errors.SuggestDirective` + `errors.LevenshteinDistance` | Already implemented |

---

## Common Pitfalls

### Pitfall 1: Round-trip tests asserting structural identity instead of semantic equivalence
**What goes wrong:** Tests fail because `ArraySpec.Name` is populated by LSF parsers but not others, or because `DependencyExpr.Raw` is set on the source but not the target.
**How to avoid:** The comparison function should compare the semantic content: `Ranges` (same indices), `Throttle` (same value or 0 if target doesn't support it), dep types and targets. Explicitly exclude `Raw`, `Name`, and scheduler-specific fields from equality checks.
**Warning signs:** Tests that only pass for same-scheduler round-trips.

### Pitfall 2: Testing pairs where loss is expected as if they should be lossless
**What goes wrong:** A Slurm→LoadLeveler array round-trip test fails because LoadLeveler has no array support. The test was written expecting full fidelity.
**How to avoid:** Categorize pairs as "lossless", "partial loss", or "full loss". For lossy pairs, the test should assert: (a) no panic/error, (b) expected diagnostic emitted, (c) recoverable fields match.
**Warning signs:** Tests that `t.Fatal` on any diagnostic.

### Pitfall 3: Updating MapsTo in coverage tables breaks EquivalenceMatrix grouping
**What goes wrong:** `BuildEquivalenceMatrix` groups by `MapsTo` path. Changing `JobSpec.ArrayIndex` to `JobSpec.ArraySpec` changes the concept name derived by `conceptFromMapsTo` (last segment lowercase: "arrayindex" vs "arrayspec"). If some schedulers still use the old path, the matrix splits.
**How to avoid:** Update ALL six scheduler coverage tables consistently in the same task. The concept name should be `"arrayspec"` for all six.
**Warning signs:** Coverage matrix shows both "arrayindex" and "arrayspec" rows.

### Pitfall 4: Diagnostics emitted as comment strings are not testable
**What goes wrong:** `# WARNING: PBS -J does not support throttle` is already in the generated output as a comment. If Phase 24 only adds more comments, round-trip tests cannot assert "diagnostic was emitted" programmatically.
**How to avoid:** Add `GenerateDetailed() (string, []ir.ParseDiagnostic, error)` method to generators and add the structured diagnostic alongside the comment. Tests can assert on `diagnostics[0].Severity == SeverityWarning`.

### Pitfall 5: HTCondor as source of array job — count vs range
**What goes wrong:** HTCondor `queue 10` generates `ArraySpec{Ranges: [{0,9}]}` or similar. When translated to Slurm, `--array=0-9` is correct but the test might expect `--array=1-10` if the original Slurm source was 1-indexed.
**How to avoid:** HTCondor-as-source round-trips should not test index preservation (it's an inherent structural loss). Only test that count is preserved.

### Pitfall 6: SGE `-tc` (throttle) is parsed from a separate directive
**What goes wrong:** SGE uses two separate directives: `-t 1-100` (range) and `-tc 5` (throttle). These are parsed separately and then combined into `ArraySpec`. If a generator only checks `ArraySpec.Throttle > 0` but the parser has a bug where `-tc` doesn't populate `Throttle`, the round-trip silently loses throttle.
**How to avoid:** Include a SGE-native round-trip test that specifically verifies throttle survives: `#$ -t 1-100` + `#$ -tc 5` → `ArraySpec{Ranges:[{1,100}], Throttle:5}` → re-generate SGE → re-parse SGE → `Throttle == 5`.

---

## Recommended API Surface for Translation Convenience Function

Per CONTEXT.md, the Translate API is Claude's discretion. Recommendation:

```go
// In pkg/hpcparser/schedulers/ (top-level convenience)

// TranslateResult holds the generated script and any lossy-translation diagnostics.
type TranslateResult struct {
    Script      string
    Diagnostics []ir.ParseDiagnostic
}

// Translate parses a job script from the source scheduler and generates
// an equivalent script for the target scheduler.
// Diagnostics describe any semantic loss in the translation.
func Translate(sourceScheduler, targetScheduler string, r io.Reader, opts ...generator.GenerateOption) (*TranslateResult, error)
```

This wraps `parserReg.Parse + gen.GenerateDetailed` in one call, provides a clean API for callers, and centralizes diagnostic collection.

---

## Coverage Table Update Strategy

For each of the 6 scheduler `coverage.go` files:

1. **Update existing array entry** `MapsTo` from `"JobSpec.ArrayIndex"` to `"JobSpec.ArraySpec"`. Add `Notes` for loss characteristics (e.g., "PBS -J does not support throttle; throttle is dropped with warning").

2. **Update existing dependency entry** `MapsTo` from `"JobSpec.Dependencies"` to `"JobSpec.DependencyExpr"`. Add `Notes` for loss characteristics (e.g., "SGE hold_jid supports afterok only; other dep types are approximated").

3. **Add partial status** for schedulers with partial support:
   - HTCondor dependency: `StatusPartial`, Notes: "No native dependency; emitted as comment only"
   - HTCondor array: `StatusPartial`, Notes: "queue N supports count only; range/step/throttle lost"
   - LoadLeveler array: `StatusUnsupported`, Notes: "LoadLeveler has no array job support; emitted as comment"
   - SGE dependency: `StatusPartial`, Notes: "Only afterok supported via -hold_jid"

---

## Open Questions

1. **GenerateDetailed signature placement**
   - What we know: `Generator` interface lives in `pkg/hpcparser/generator/interface.go`. Adding `GenerateDetailed` there changes the interface (all 6 implementations must update).
   - What's unclear: Should `GenerateDetailed` be a new interface (like `DetailedParser` pattern) or a method on the concrete generator types?
   - Recommendation: Follow the exact `DetailedParser` pattern — define `DetailedGenerator` interface with `GenerateDetailed`, use type assertion in registry dispatch. This is backwards-compatible.

2. **Diagnostic code for round-trip test assertions**
   - What we know: The test just needs to check `len(diags) > 0` or `diags[0].Severity == SeverityWarning` for lossy pairs.
   - What's unclear: CONTEXT.md says "whether round-trip tests assert specific diagnostic messages for known losses, or just verify no crash — Claude picks."
   - Recommendation: Assert on `Severity` and `Field` but not on exact `Message` string. This avoids brittle tests while still confirming a diagnostic fired.

3. **`ArraySpec` population status from Phase 22 parsers**
   - What we know: The Slurm coverage table currently shows `--array` maps to `JobSpec.ArrayIndex`. Phase 22 was supposed to also populate `ArraySpec`. The coverage table may not have been updated.
   - What's unclear: Whether Phase 22 implemented all 6 schedulers' `ArraySpec` population or only some.
   - Recommendation: During plan execution, verify each scheduler parser actually populates `spec.ArraySpec` (not just `spec.ArrayIndex`) by checking parser.go implementations.

---

## Sources

### Primary (HIGH confidence — direct source code reading)
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/generator/interface.go` — Generator interface, no diagnostic return
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/generator/options.go` — GenerateConfig.Strict unused
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/generator/roundtrip_test.go` — Existing round-trip helpers and assertJobSpecEquivalent gaps
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/parseresult.go` — ParseDiagnostic struct with Suggestion field
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/dependency.go` — DependencyExpr, DependencyType constants
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/array.go` — ArraySpec struct and methods
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/deptype_map.go` — Per-scheduler dep type mappings, unsupported type behavior
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/slurm/generator.go` — serializeSlurmDep OR/NOT fallback
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/pbs/generator.go` — PBS throttle warning comment
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/lsf/generator.go` — serializeLSFDep OR/AND/NOT handling
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/gridengine/generator.go` — SGE dep warning comment
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/htcondor/generator.go` — HTCondor comment-only dep and count-only array
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/loadleveler/generator.go` — LoadLeveler no-array comment, serializeLLDep OR fallback
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/coverage/types.go` — DirectiveCoverage struct
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/coverage/equivalence.go` — BuildEquivalenceMatrix, conceptFromMapsTo
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/coverage/format.go` — FormatMarkdown, FormatMatrixMarkdown
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/errors/suggestion.go` — SuggestDirective, DetectCrossScheduler, CommonTypos
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/slurm/coverage.go` — Current array/dep entries (stale MapsTo)
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/pbs/coverage.go` — Current array/dep entries
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/register.go` — NewDefaultRegistry, NewDefaultGeneratorRegistry

---

## Metadata

**Confidence breakdown:**
- Lossy translation map: HIGH — derived from reading actual serialize functions and deptype_map.go
- GenerateDetailed pattern: HIGH — `DetailedParser` pattern already exists in same codebase
- Coverage table update strategy: HIGH — read all 6 coverage.go files
- Round-trip test extension: HIGH — read existing test helpers
- Cross-scheduler suggestion extension: HIGH — read suggestion.go in full

**Research date:** 2026-03-17
**Valid until:** 2026-04-17 (stable codebase, no external dependencies)
