# Phase 16: Source Location & Error Recovery - Research

**Researched:** 2026-03-10
**Domain:** HPC parser diagnostics -- source tracking, error recovery, suggestion engine
**Confidence:** HIGH

## Summary

This phase adds diagnostics infrastructure to the existing hpcparser pipeline: source location tracking (line/column on every parsed field), partial parse results from broken scripts, and a suggestion engine for typos and cross-scheduler confusion. The codebase already has strong foundations -- the `ir.Directive` struct tracks line numbers, the `hpcerrors` package has `ParseError` with `Kind`/`Line`/`Field`/`Raw`, and the `ErrorList` accumulates multiple errors. The gap is that parsers currently stop or silently skip on malformed values without accumulating structured diagnostics, there is no column tracking, no `ParseResult` envelope, no field-to-source mapping, and no suggestion engine.

All 6 scheduler parsers follow an identical structure: `bufio.Scanner` line-by-line, regex match for directive prefix, `parseDirective()` dispatching to field mapping, `ErrorList` for accumulation. This uniformity means changes can be templated across parsers. The Python SDK communicates via subprocess JSON, so new fields simply need JSON tags on Go structs and corresponding Pydantic models.

**Primary recommendation:** Build bottom-up: new IR types first (SourceLoc, ParseError enhancements, ParseResult), then modify the parser interface (ParseDetailed + ParseOption), then retrofit each scheduler parser, then add the suggestion engine, then update CLI output formatting, and finally update the Python SDK models.

## Standard Stack

### Core (already in project)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `pkg/hpcparser/ir` | internal | IR types (Directive, JobSpec) | Extend with SourceLoc, FieldOrigin |
| `pkg/hpcparser/errors` | internal | ParseError, ErrorList, Kind | Extend with column, severity Info level |
| `pkg/hpcparser/parser` | internal | Parser interface, Registry, Option | Add ParseDetailed, ParseOption |
| `github.com/spf13/cobra` | v1.10.1 | CLI framework | Already used for hpcparser CLI |
| `gopkg.in/yaml.v3` | v3.0.1 | YAML output | Already used |
| Pydantic v2 | SDK dep | Python models | Already used in SDK |

### New Dependencies Needed
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| None (hand-roll Levenshtein) | - | Fuzzy matching for suggestions | See "Don't Hand-Roll" exception below |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Hand-rolled Levenshtein | `github.com/lithammer/fuzzysearch` | External dep for ~30 lines of code; not worth it |
| Hand-rolled Levenshtein | Cobra's internal `ld()` function | Private/unexported; cannot import |
| `golang.org/x/term` for TTY detection | `os.IsTerminal()` (Go 1.25 stdlib) | Go 1.25+ has `os.File.IsTerminal()` -- no external dep needed |

**Installation:** No new dependencies required. All work is internal to existing packages.

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/
  ir/
    types.go          # JobSpec, Resources (existing)
    directive.go      # Directive (existing, extend with SourceLoc)
    sourceloc.go      # NEW: SourceLoc, FieldOrigin types
    parseresult.go    # NEW: ParseResult, ParseCoverage, ParseError enhancements
  errors/
    errors.go         # Existing ParseError, ErrorList (extend with column, Info kind)
    suggestion.go     # NEW: suggestion engine, Levenshtein, cross-scheduler detection
    formatter.go      # NEW: rich/compact/json error formatting
  parser/
    interface.go      # Parser interface (add DetailedParser or extend)
    options.go        # ParserConfig, Option (add WithSourceTracking, parse options)
    registry.go       # Registry (add ParseDetailedWithDetection)
  schedulers/
    slurm/parser.go   # Extend with error recovery + source tracking
    pbs/parser.go     # Same pattern
    lsf/parser.go     # Same pattern
    gridengine/...    # Same pattern
    htcondor/...      # Same pattern
    loadleveler/...   # Same pattern
cmd/hpcparser/
    parse.go          # Extend with --format=rich/compact/json, error output
sdk/hpcparser/
    src/hpcparser/
      models.py       # Add SourceLoc, ParseResult, FieldOrigin models
```

### Pattern 1: ParseResult Envelope
**What:** New `ParseResult` struct wrapping partial `JobSpec` + diagnostics
**When to use:** Returned by `ParseDetailed()` method
**Example:**
```go
// In pkg/hpcparser/ir/parseresult.go
type ParseResult struct {
    Spec       *JobSpec            `json:"spec"`
    Errors     []ParseDiagnostic   `json:"errors,omitempty"`
    Warnings   []ParseDiagnostic   `json:"warnings,omitempty"`
    Info       []ParseDiagnostic   `json:"info,omitempty"`
    Coverage   *ParseCoverage      `json:"coverage,omitempty"`
    FieldOrigin map[string]SourceLoc `json:"field_origin,omitempty"`
}

type ParseDiagnostic struct {
    Severity   Severity   `json:"severity"`
    Location   SourceLoc  `json:"location"`
    Field      string     `json:"field,omitempty"`
    RawValue   string     `json:"raw_value,omitempty"`
    Message    string     `json:"message"`
    Suggestion string     `json:"suggestion,omitempty"`
}

type Severity int
const (
    SeverityInfo Severity = iota
    SeverityWarning
    SeverityError
)
```

### Pattern 2: SourceLoc Type
**What:** Location type tracking line/column/byte offset
**When to use:** Attached to directives and field origins when source tracking enabled
**Example:**
```go
// In pkg/hpcparser/ir/sourceloc.go
type SourceLoc struct {
    Line      int `json:"line"`
    Column    int `json:"column"`
    EndLine   int `json:"end_line"`
    EndColumn int `json:"end_column"`
    ByteOffset int `json:"byte_offset"`
}

type FieldOrigin map[string]SourceLoc  // "JobName" -> SourceLoc{Line:3, Column:1, ...}
```

### Pattern 3: ParseOption Functional Options (Opt-in Source Tracking)
**What:** Extend existing functional option pattern for parse-time options
**When to use:** `ParseDetailed(r, WithSourceTracking())`
**Example:**
```go
// In pkg/hpcparser/parser/options.go (extend existing)
type ParseOptions struct {
    SourceTracking bool
}

type ParseOption func(*ParseOptions)

func WithSourceTracking() ParseOption {
    return func(o *ParseOptions) {
        o.SourceTracking = true
    }
}
```
**Key design note:** `ParseOptions` (parse-time) is separate from existing `ParserConfig` (construction-time). The existing `Option func(*ParserConfig)` configures parser instances. The new `ParseOption func(*ParseOptions)` configures individual parse calls.

### Pattern 4: DetailedParser Interface
**What:** New interface extending Parser with ParseDetailed method
**When to use:** Backward-compatible extension -- existing code uses Parser, new code uses DetailedParser
**Example:**
```go
// In pkg/hpcparser/parser/interface.go
type DetailedParser interface {
    Parser
    ParseDetailed(r io.Reader, opts ...ParseOption) (*ir.ParseResult, error)
}
```
**Rationale:** Adding to `Parser` interface would break all 6 implementations at once. A separate interface allows incremental adoption and type-assertion at call sites.

### Pattern 5: Error Recovery in Scanner Loop
**What:** Parsers continue collecting directives after encountering malformed values
**When to use:** Every scheduler parser's main scan loop
**Example:**
```go
// Current pattern (stops or silently skips):
if v, err := strconv.Atoi(value); err == nil {
    spec.Resources.NodeCount = v
}
// No error recorded if Atoi fails!

// New pattern (records error, continues):
if v, err := strconv.Atoi(value); err == nil {
    spec.Resources.NodeCount = v
    result.RecordSuccess("Resources.NodeCount", loc)
} else {
    result.RecordError(loc, "Resources.NodeCount", value,
        fmt.Sprintf("invalid integer for node count: %q", value))
}
```

### Pattern 6: Cross-Scheduler Directive Detection
**What:** Detect when a script mixes directive styles from different schedulers
**When to use:** During scan loop, when a line doesn't match the current scheduler's prefix
**Example:**
```go
// Map of scheduler prefixes for cross-detection
var schedulerPrefixes = map[string]string{
    "#SBATCH": "slurm",
    "#PBS":    "pbs",
    "#BSUB":  "lsf",
    "#$":     "gridengine",
    "#@":     "loadleveler",
}

// In slurm parser, when scanning non-SBATCH lines:
for prefix, sched := range schedulerPrefixes {
    if strings.HasPrefix(trimmed, prefix) && sched != "slurm" {
        result.AddInfo(loc, fmt.Sprintf(
            "this looks like a %s directive -- did you mean #SBATCH?", sched))
    }
}
```

### Anti-Patterns to Avoid
- **Breaking the existing Parse() signature:** Parse() MUST remain `(io.Reader) (*ir.JobSpec, error)`. All new behavior goes through ParseDetailed().
- **Allocating SourceLoc when not requested:** The opt-in pattern exists specifically so normal Parse() callers pay zero overhead. Do not populate FieldOrigin unless WithSourceTracking() is passed.
- **Returning nil Spec on recoverable errors:** ParseResult.Spec should always be non-nil (partially populated). Only return nil on catastrophic failures (e.g., io.Reader fails entirely).
- **Mixing construction-time and parse-time options:** Keep `Option func(*ParserConfig)` (WithStrict, WithLogger) separate from `ParseOption func(*ParseOptions)` (WithSourceTracking).

## Don't Hand-Roll

Problems that look simple but have existing solutions:

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| TTY detection | Manual ioctl/syscall | Go 1.25 `os.(*File).IsTerminal()` | Stdlib, cross-platform |
| ANSI color codes | Raw escape sequences | Small internal helper (10 lines) | Only need bold, red, yellow, cyan, reset |

**Exception -- DO hand-roll Levenshtein:**
The suggestion engine needs Levenshtein distance for ~30 known directive flags per scheduler. This is a 15-line function. Adding an external dependency (lithammer/fuzzysearch, go-edlib) for this would be over-engineering. Cobra has an internal `ld()` function but it is unexported. Write a simple `levenshteinDistance(a, b string) int` in the suggestion package.

**Key insight:** This phase is almost entirely internal refactoring of existing packages. No new external dependencies are needed.

## Common Pitfalls

### Pitfall 1: Breaking Existing Parse() Callers
**What goes wrong:** Changing Parse() return type or behavior breaks all downstream consumers (CLI, SDK, tests, Registry methods).
**Why it happens:** Temptation to add diagnostics to the existing method.
**How to avoid:** ParseDetailed() is a new method. Parse() is unchanged. Parse() can internally call ParseDetailed() and discard extra info, but its signature is frozen.
**Warning signs:** Any change to `Parse(r io.Reader) (*ir.JobSpec, error)` signature.

### Pitfall 2: Column Calculation with Tabs
**What goes wrong:** Column numbers are wrong when lines contain tabs.
**Why it happens:** `strings.Index()` returns byte offset, tabs display as variable width.
**How to avoid:** Define column as "byte offset from start of line" (like Go compiler). Document this clearly. Tabs count as 1 column. This matches LSP (Language Server Protocol) convention.
**Warning signs:** Tests passing with spaces but failing with tabs in directives.

### Pitfall 3: Performance Regression Without Opt-in
**What goes wrong:** Source tracking overhead (FieldOrigin map, SourceLoc structs) slows down all parses.
**Why it happens:** Unconditionally building FieldOrigin map, allocating SourceLoc for every directive.
**How to avoid:** Guard all source-tracking allocations behind `if opts.SourceTracking { ... }`. Benchmark Parse() before and after to verify zero overhead.
**Warning signs:** Benchmark regression in `BenchmarkParse*` tests.

### Pitfall 4: Inconsistent Error Recovery Across 6 Parsers
**What goes wrong:** Slurm parser recovers from malformed `--nodes=abc` but PBS parser crashes on equivalent.
**Why it happens:** Implementing error recovery scheduler-by-scheduler with slightly different logic.
**How to avoid:** Extract common error-recovery helpers into a shared package (e.g., `parseIntField(value, fieldName string, result *ParseResult, loc SourceLoc) (int, bool)`). Each scheduler parser calls the same helpers.
**Warning signs:** Identical error-recovery code copy-pasted across 6 parser files.

### Pitfall 5: Suggestion Engine False Positives
**What goes wrong:** Suggesting `--mem` when user typed `--mail-user` (short edit distance but completely different meaning).
**Why it happens:** Pure Levenshtein with low threshold.
**How to avoid:** Use a maximum distance of 2 (like Cobra). Also check prefix matching. For single-character flags (-N, -c), don't suggest -- they are too short for meaningful fuzzy matching.
**Warning signs:** Suggestion tests producing confusing/unhelpful suggestions.

### Pitfall 6: CLI Exit Code Confusion
**What goes wrong:** Tools consuming hpcparser output can't distinguish "parsed with warnings" from "parsed cleanly" from "failed to parse."
**Why it happens:** Context says exit 0 with partial results. But if everything failed, exit 0 is misleading.
**How to avoid:** Exit 0 = parsed successfully (possibly with warnings/info). Exit 1 = parse errors present (partial result still goes to stdout). Exit 2 = usage error. This matches the existing convention in parse.go.
**Warning signs:** CI scripts that check exit code getting false positives.

### Pitfall 7: Python SDK Model Backward Compatibility
**What goes wrong:** Adding required fields to Pydantic models breaks deserialization of JSON from older Go binaries.
**Why it happens:** New fields added without defaults.
**How to avoid:** All new fields in Python models MUST have defaults (Optional or default_factory). The `model_config = {"extra": "ignore"}` is already set, which helps.
**Warning signs:** `ValidationError` from Pydantic when parsing JSON from Go binary.

## Code Examples

### Current Directive Struct (to be extended)
```go
// File: pkg/hpcparser/ir/directive.go (current)
type Directive struct {
    Line     int    // 1-based line number (exists today)
    Key      string // Normalized directive key
    Value    string // Parsed value
    Raw      string // Original line text
    Explicit bool   // True if from script, false if default
    // MISSING: Column, EndColumn -- need to add
}
```

### Current Error Handling Gap (Slurm example)
```go
// File: pkg/hpcparser/schedulers/slurm/parser.go lines 196-198 (current)
case "Resources.NodeCount":
    if v, err := strconv.Atoi(value); err == nil {
        spec.Resources.NodeCount = v
    }
    // BUG: If Atoi fails, error is silently swallowed!
    // No error added to ErrorList, no diagnostic recorded.
```
This pattern repeats for CpuCount, GpuCount, and Walltime across all 6 parsers.

### Current ErrorList Pattern (foundation to build on)
```go
// File: pkg/hpcparser/errors/errors.go (current)
type ParseError struct {
    Kind    Kind   // KindWarning or KindError (need to add KindInfo)
    Line    int    // 1-based line (exists)
    Field   string // Directive name (exists)
    Message string // Human-readable (exists)
    Raw     string // Original text (exists)
    Err     error  // Underlying error (exists)
    // MISSING: Column, EndColumn, Suggestion
}
```

### Current Python SDK Directive Model (to be extended)
```python
# File: sdk/hpcparser/src/hpcparser/models.py (current)
class Directive(BaseModel):
    line: int = Field(ge=0)
    key: str
    value: str
    raw: str
    explicit: bool = True
    # MISSING: column, end_column, end_line, byte_offset
```

### Compiler-Style Rich Error Output (target format)
```
job.sh:5:10: error: invalid integer for node count
  5 | #SBATCH --nodes=abc
    |                 ^^^
    = help: expected a positive integer (e.g., --nodes=4)

job.sh:8:1: warning: this looks like a PBS directive
  8 | #PBS -l nodes=2
    | ^^^^
    = help: did you mean #SBATCH? This appears to be a Slurm script.

job.sh:12:10: info: using default value
 12 | #SBATCH --mem 4G
    |              ^^^
    = help: did you mean --mem=4G? (use = instead of space for memory)
```

### Compact Error Output (editor integration)
```
job.sh:5:10: error: invalid integer for node count: "abc"
job.sh:8:1: warning: looks like PBS directive in Slurm script
job.sh:12:10: info: did you mean --mem=4G?
```

## Codebase Integration Points

### Files to Modify (exact paths)
| File | Change | Risk |
|------|--------|------|
| `pkg/hpcparser/ir/directive.go` | Add Column, EndColumn fields to Directive | LOW -- additive, zero-value preserves behavior |
| `pkg/hpcparser/ir/types.go` | No changes needed | NONE |
| `pkg/hpcparser/errors/errors.go` | Add KindInfo, add Column/Suggestion to ParseError | LOW -- additive |
| `pkg/hpcparser/parser/interface.go` | Add DetailedParser interface | LOW -- new interface, no breakage |
| `pkg/hpcparser/parser/options.go` | Add ParseOption, WithSourceTracking | LOW -- additive |
| `pkg/hpcparser/parser/registry.go` | Add ParseDetailedWithDetection | LOW -- new method |
| `pkg/hpcparser/schedulers/slurm/parser.go` | Add ParseDetailed, error recovery, column tracking | MEDIUM -- core logic changes |
| `pkg/hpcparser/schedulers/pbs/parser.go` | Same as slurm | MEDIUM |
| `pkg/hpcparser/schedulers/lsf/parser.go` | Same | MEDIUM |
| `pkg/hpcparser/schedulers/gridengine/parser.go` | Same | MEDIUM |
| `pkg/hpcparser/schedulers/htcondor/parser.go` | Same | MEDIUM |
| `pkg/hpcparser/schedulers/loadleveler/parser.go` | Same | MEDIUM |
| `pkg/hpcparser/schedulers/register.go` | No changes (NewParser returns concrete type that satisfies both interfaces) | NONE |
| `cmd/hpcparser/parse.go` | Add --format=rich/compact, error output to stderr | MEDIUM |
| `cmd/hpcparser/validate.go` | Update to use ParseDetailed for richer validation output | LOW |
| `sdk/hpcparser/src/hpcparser/models.py` | Add SourceLoc, ParseResult, FieldOrigin, extend Directive | LOW |
| `sdk/hpcparser/src/hpcparser/_sync.py` | Add parse_detailed function | LOW |
| `sdk/hpcparser/src/hpcparser/_async.py` | Add parse_detailed_async function | LOW |
| `sdk/hpcparser/src/hpcparser/__init__.py` | Export new types | LOW |

### Files to Create (exact paths)
| File | Purpose |
|------|---------|
| `pkg/hpcparser/ir/sourceloc.go` | SourceLoc, FieldOrigin types |
| `pkg/hpcparser/ir/parseresult.go` | ParseResult, ParseCoverage, ParseDiagnostic, Severity |
| `pkg/hpcparser/errors/suggestion.go` | Levenshtein, SuggestDirective, cross-scheduler detection |
| `pkg/hpcparser/errors/formatter.go` | Rich/compact/JSON error formatting |
| `pkg/hpcparser/errors/suggestion_test.go` | Tests for suggestion engine |
| `pkg/hpcparser/errors/formatter_test.go` | Tests for formatters |
| `pkg/hpcparser/parser/detailed_test.go` | Tests for ParseDetailed across schedulers |
| `testdata/slurm/011-broken-values.sh` | Test fixture: malformed directive values |
| `testdata/slurm/012-mixed-schedulers.sh` | Test fixture: #PBS in Slurm script |
| `testdata/slurm/013-typos.sh` | Test fixture: common directive typos |

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `Kind` has Warning+Error | Need Warning+Error+Info | This phase | New KindInfo constant |
| Parse returns `(*JobSpec, error)` | ParseDetailed returns `*ParseResult` | This phase | New method, old preserved |
| Directive has Line only | Need Line+Column+EndColumn | This phase | Extend struct |
| Errors silently swallowed | Error recovery with diagnostics | This phase | Core behavior change |
| No suggestion engine | Levenshtein + cross-scheduler | This phase | New capability |

## Risk Assessment by Requirement

| Requirement | Risk | Reason |
|-------------|------|--------|
| SRC-01: Directive column tracking | LOW | Simple: find directive start position in raw line via strings.Index |
| SRC-02: SourceLoc type | LOW | Pure data type, no logic |
| SRC-03: FieldOrigin map | LOW | Map[string]SourceLoc, populated during parsing |
| SRC-04: Opt-in zero overhead | MEDIUM | Need benchmarks to verify; guard all allocations |
| SRC-05: Python SDK source data | LOW | Add Pydantic models with defaults, extend parse function |
| ERR-01: ParseResult struct | LOW | New type, well-understood pattern |
| ERR-02: Continue after malformed value | MEDIUM | Must modify all 6 parsers consistently |
| ERR-03: Rich error details | LOW | Extend existing ParseError struct |
| ERR-04: ParseCoverage tracking | LOW | Simple enum per field (Success/Default/Failed) |
| ERR-05: Suggestion engine | MEDIUM | Levenshtein + known-directives list; tuning thresholds |
| ERR-06: Common typo detection | LOW | Small set of known patterns (--mem 4G -> --mem=4G) |

## Suggested Task Decomposition Hints

1. **Foundation types** (SRC-01, SRC-02, ERR-01, ERR-03): New Go types in ir/ and errors/. No behavior changes. ~1 task.
2. **Parser interface extension** (ParseDetailed, ParseOption, DetailedParser): New interface + options. ~1 task.
3. **Error recovery + source tracking for Slurm** (ERR-02, SRC-03, SRC-04): Implement full pattern in Slurm parser as reference. ~1 task.
4. **Replicate to remaining 5 parsers** (ERR-02 across PBS/LSF/GE/HTC/LL): Template from Slurm. ~1 task.
5. **Suggestion engine** (ERR-05, ERR-06): Levenshtein + known-directives + cross-scheduler + typo patterns. ~1 task.
6. **Error formatters** (rich/compact/json): Compiler-style output formatting. ~1 task.
7. **CLI integration**: Wire formatters into cmd/hpcparser/parse.go, TTY detection, --format flag. ~1 task.
8. **Python SDK**: New Pydantic models, parse_detailed function, tests. ~1 task.
9. **ParseCoverage** (ERR-04): Track field-level parse status. ~1 task (can merge with #3).
10. **Registry integration**: ParseDetailedWithDetection, benchmarks. ~1 task (can merge with #2).

## Open Questions

1. **Where to place ParseResult -- ir/ or parser/ package?**
   - What we know: ParseResult references ir.JobSpec and ir.SourceLoc. If in ir/, no import cycle. If in parser/, cleaner separation but needs ir types.
   - Recommendation: Place in ir/ to avoid import cycles. All types in one place.

2. **Should Parse() internally use ParseDetailed()?**
   - What we know: Context says "Claude's discretion." DRY suggests yes. Performance concern: Parse() would allocate then discard.
   - Recommendation: Yes, but only if benchmarks show no regression. Parse() calls ParseDetailed() with no options, extracts Spec, converts errors. If overhead is measurable, keep separate code paths.

3. **Exact Levenshtein threshold for suggestions**
   - What we know: Cobra uses max distance 2. Directive flags range from 2 chars (-N) to ~20 chars (--cpus-per-task).
   - Recommendation: Max distance 2 for flags <= 8 chars, max distance 3 for longer flags. Never suggest for single-char flags.

4. **HTCondor parser -- different directive format (key=value, no prefix)**
   - What we know: HTCondor uses `key = value` lines, not `#PREFIX directive`. Column tracking for "Key" is always column 1.
   - Recommendation: Still track SourceLoc but the "column" for HTCondor directives starts at position of the value, not the key.

## Sources

### Primary (HIGH confidence)
- `pkg/hpcparser/ir/directive.go` -- current Directive struct (Line field exists, no Column)
- `pkg/hpcparser/ir/types.go` -- current JobSpec struct
- `pkg/hpcparser/errors/errors.go` -- current ParseError, ErrorList, Kind (Warning + Error only)
- `pkg/hpcparser/parser/interface.go` -- current Parser interface (Parse, Detect, Validate)
- `pkg/hpcparser/parser/options.go` -- current ParserConfig + Option pattern
- `pkg/hpcparser/schedulers/slurm/parser.go` -- reference parser implementation
- `pkg/hpcparser/schedulers/slurm/types.go` -- DirectiveMapping, slurmDirectives list
- `cmd/hpcparser/parse.go` -- current CLI parse command
- `cmd/hpcparser/validate.go` -- current CLI validate command
- `cmd/hpcparser/main.go` -- CLI entry point, registry init
- `sdk/hpcparser/src/hpcparser/models.py` -- Python Pydantic models
- `sdk/hpcparser/src/hpcparser/_sync.py` -- Python sync API
- `sdk/hpcparser/src/hpcparser/_async.py` -- Python async API
- `sdk/hpcparser/src/hpcparser/errors.py` -- Python error types
- `go.mod` -- Go 1.25, existing dependencies (no fuzzy matching lib)

### Secondary (MEDIUM confidence)
- [Cobra SuggestionsFor](https://pkg.go.dev/github.com/Spf13/cobra) -- uses Levenshtein with max distance 2
- [lithammer/fuzzysearch](https://github.com/lithammer/fuzzysearch) -- Go fuzzy search library (not recommended for this use case)
- [go-edlib](https://pkg.go.dev/github.com/hbollon/go-edlib) -- comprehensive edit distance library (overkill here)

### Tertiary (LOW confidence)
- Go 1.25 `os.(*File).IsTerminal()` -- need to verify exact API name in Go 1.25 (may be `os.Stdout.IsTerminal()` or need `golang.org/x/term`)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH -- all internal, no new deps needed
- Architecture: HIGH -- patterns derived directly from existing codebase, well-understood extension points
- Pitfalls: HIGH -- identified from actual code review (silent error swallowing, column/tab handling, cross-parser consistency)
- Suggestion engine: MEDIUM -- Levenshtein thresholds need empirical tuning
- TTY detection API: MEDIUM -- Go 1.25 specific, may need `golang.org/x/term` fallback

**Research date:** 2026-03-10
**Valid until:** 2026-04-10 (stable domain, internal codebase)
