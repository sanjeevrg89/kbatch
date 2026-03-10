# Architecture Patterns: v2.0 Parsing Intelligence & Production Readiness

**Domain:** HPC job script parser library (Go)
**Researched:** 2026-03-10
**Confidence:** HIGH (based on direct codebase analysis)

## Current Architecture Summary

The existing codebase follows a clean interface-based design:

```
Input (io.Reader)
    |
    v
[Registry] --selects--> [Parser (per scheduler)]
                              |
                              v
                         [ir.JobSpec]
                              |
                              v
                    [skypilot.ConvertJobSpec]
                              |
                              v
                         [SkyTask YAML]
```

**Key types:**
- `parser.Parser` interface: `Name()`, `Parse(io.Reader)`, `Detect(io.Reader)`, `Validate(io.Reader)`
- `parser.Registry`: thread-safe map of name->Parser, `ParseWithDetection()`, `Parse()`
- `ir.JobSpec`: flat struct with `Resources`, `Environment`, `Extensions`, `Directives[]`
- `ir.Directive`: `Line`, `Key`, `Value`, `Raw`, `Explicit`
- `ir.Resources`: `NodeCount`, `CpuCount`, `Memory`, `GpuCount`, `GpuType`, `Walltime`, `TasksPerNode`

**Per-scheduler pattern (6 implementations, all identical structure):**
1. Unexported struct (e.g., `slurmParser`) with `strict bool`, `logger *slog.Logger`
2. Functional options (`WithStrict()`, `WithLogger()`)
3. `DirectiveMapping` table mapping scheduler flags to `JobSpecField` strings
4. Line-by-line scan: regex match directive -> lookup in mapping table -> apply to JobSpec
5. Script body collected after directives end

**Critical API surface (semver constraint):**
- `parser.Parser` interface (3 methods)
- `parser.Registry` struct and its methods
- `ir.JobSpec`, `ir.Resources`, `ir.Directive` structs
- `skypilot.ConvertJobSpec()`, `skypilot.BuildYAMLDocument()`
- Each scheduler's `NewParser()` constructor

## Feature Integration Analysis

### Feature 1: Resource Constraint Parsing

**What:** Parse complex resource expressions like Slurm's `--mem-per-cpu=4G`, PBS's `-l select=2:ncpus=4:mem=8gb`, LSF's `rusage[mem=4096]`.

**Integration point:** Inside each scheduler's `parseDirective()` / `applyMapping()` methods.

**IR changes needed:**

```go
// New fields on ir.Resources (additive, non-breaking)
type Resources struct {
    // ... existing fields ...

    // MemoryPerCPU is memory allocated per CPU core (e.g., "4G").
    MemoryPerCPU string `json:"memory_per_cpu,omitempty" yaml:"memory_per_cpu,omitempty"`

    // MemoryPerGPU is memory allocated per GPU (e.g., "16G").
    MemoryPerGPU string `json:"memory_per_gpu,omitempty" yaml:"memory_per_gpu,omitempty"`

    // MemoryPerNode is memory allocated per node (e.g., "64G").
    MemoryPerNode string `json:"memory_per_node,omitempty" yaml:"memory_per_node,omitempty"`

    // TotalTasks is the total number of tasks across all nodes.
    TotalTasks int `json:"total_tasks,omitempty" yaml:"total_tasks,omitempty"`

    // CpuCountPerNode is CPUs per node when distinct from CpuCount (per-task).
    CpuCountPerNode int `json:"cpu_count_per_node,omitempty" yaml:"cpu_count_per_node,omitempty"`

    // DiskSpace is scratch/temporary disk space requested (e.g., "100G").
    DiskSpace string `json:"disk_space,omitempty" yaml:"disk_space,omitempty"`

    // License holds license resource requests (e.g., "matlab:1").
    Licenses []string `json:"licenses,omitempty" yaml:"licenses,omitempty"`

    // CustomResources holds scheduler-specific GRES or custom resources.
    CustomResources map[string]string `json:"custom_resources,omitempty" yaml:"custom_resources,omitempty"`
}
```

**New package:** None. This extends existing `ir.Resources` and each scheduler's directive mappings.

**Where it lives:** Each scheduler adds new `DirectiveMapping` entries and new cases in `applyMapping()`. Complex resource strings (like PBS `-l select=...`) get a helper function in the scheduler package (e.g., `pbs/resources.go`).

**Impact on existing code:** Additive only. New fields have `omitempty` tags, so existing JSON/YAML output is unchanged. Existing parsers continue to work; new resource directives are added incrementally.

**Recommended approach:**
1. Add new `ir.Resources` fields
2. Add a `NormalizeResources()` function in `ir/` that computes derived values (e.g., total memory from per-cpu * cpu-count)
3. Update each scheduler's directive table and `applyMapping()` switch
4. Update `skypilot.MapResources()` to use new fields

---

### Feature 2: Environment Variable Resolution

**What:** Resolve `$VAR`, `${VAR}`, `${VAR:-default}` in directive values and script body. Track which values are resolved vs. unresolvable.

**Integration point:** Pre-processing step BEFORE per-scheduler parsing, or as a post-processing step on the parsed `JobSpec`.

**Recommendation: Post-processing on JobSpec.** Rationale:
- Pre-processing would require modifying the raw input before parsers see it, which is fragile (regex substitution in shell scripts is error-prone)
- Post-processing operates on structured data: iterate over JobSpec string fields and resolve variables
- The `Directives[]` slice preserves original values, so resolution is non-destructive
- Users may want to see both resolved and unresolved values

**New package: `pkg/hpcparser/envresolve/`**

```go
package envresolve

// Resolver resolves environment variable references in JobSpec field values.
type Resolver struct {
    // Env is the variable map to resolve against.
    Env map[string]string

    // TrackUnresolved records variables that could not be resolved.
    Unresolved []UnresolvedVar
}

// UnresolvedVar records a variable reference that could not be resolved.
type UnresolvedVar struct {
    Name     string // Variable name
    Field    string // Which JobSpec field contained it
    Default  string // Default value if ${VAR:-default} syntax
    HasDefault bool
}

// Resolve processes a JobSpec in-place, replacing variable references
// in string fields with values from the Env map.
func (r *Resolver) Resolve(spec *ir.JobSpec) error { ... }

// ResolveString resolves variable references in a single string.
func (r *Resolver) ResolveString(s string) string { ... }
```

**IR changes:** Add a field to track resolution metadata:

```go
type JobSpec struct {
    // ... existing fields ...

    // UnresolvedVars lists environment variables referenced but not resolved.
    // Empty when all variables are resolved or no variables are referenced.
    UnresolvedVars []UnresolvedVar `json:"unresolved_vars,omitempty" yaml:"unresolved_vars,omitempty"`
}
```

**Integration with parse pipeline:**

```
Parse(io.Reader) -> JobSpec (with ${VAR} references in field values)
                        |
                        v
               envresolve.Resolve(spec, envMap)
                        |
                        v
                   JobSpec (with resolved values + UnresolvedVars list)
```

**Option integration:** Add `WithEnvironment(map[string]string)` to `parser.Option` and individual parser options. When set, auto-resolve after parsing. When not set, leave variables unresolved (backward-compatible default).

---

### Feature 3: Script Generation (JobSpec -> Scheduler Script)

**What:** Reverse of parsing. Take a `JobSpec` and produce a valid scheduler script for any supported scheduler.

**Integration point:** Mirrors the `Parser` interface. New `Generator` interface in `parser/` package, new per-scheduler implementations.

**New interface in `parser/interface.go`:**

```go
// Generator produces scheduler-specific job scripts from a JobSpec.
// It is the inverse of Parser: Parser reads scripts, Generator writes them.
type Generator interface {
    // Name returns the scheduler name this generator produces (e.g., "slurm", "pbs").
    Name() string

    // Generate produces a job script from the given JobSpec.
    // The output is a complete, valid script including shebang, directives, and body.
    Generate(spec *ir.JobSpec, opts ...GenOption) (string, error)
}

// GenOption configures script generation behavior.
type GenOption func(*GenConfig)

type GenConfig struct {
    // Shell is the shell for the shebang line (default: "/bin/bash").
    Shell string

    // IncludeDefaults includes directives even if they match scheduler defaults.
    IncludeDefaults bool

    // PreserveComments includes comments from the original Directives.
    PreserveComments bool
}
```

**New packages: One file per scheduler (co-located with parser)**

```
pkg/hpcparser/schedulers/slurm/generator.go
pkg/hpcparser/schedulers/pbs/generator.go
pkg/hpcparser/schedulers/lsf/generator.go
... (one per scheduler)
```

**Registry extension:**

```go
// Add to Registry (non-breaking, new methods only)
func (r *Registry) RegisterGenerator(name string, g Generator) { ... }
func (r *Registry) GetGenerator(name string) (Generator, bool) { ... }
func (r *Registry) Generate(scheduler string, spec *ir.JobSpec) (string, error) { ... }
```

**Why co-locate with parser, not a separate `generator/` package:**
- Generators need the same `DirectiveMapping` tables the parsers use
- Same domain expertise (scheduler-specific syntax) in one place
- Avoids import cycles: `slurm` package already imports `ir`, generators need the same

**Each generator uses the existing `DirectiveMapping` table in reverse:**
1. Iterate over mappings
2. For each mapping, read the corresponding `JobSpec` field
3. If field is non-zero, emit a directive line
4. Append script body

This is the key architectural insight: the `DirectiveMapping` tables serve double duty.

---

### Feature 4: Partial Parsing / Error Recovery

**What:** When a script has errors, parse as much as possible and return both the partial `JobSpec` and errors. Currently, some errors abort parsing entirely.

**Integration point:** Changes to the parse flow WITHIN each scheduler's `Parse()` method, plus `ir.JobSpec` metadata.

**Current behavior analysis:**
- Parsers already return `(spec, ErrorList)` -- the spec is partially populated
- `ErrorList.HasErrors()` controls whether the caller sees an error
- In permissive mode, unknown directives are stored in `Extensions` and parsing continues
- In strict mode, unknown directives add to `ErrorList` but parsing still continues through all lines

**Assessment: The existing architecture already supports partial parsing.** The pattern of `(spec, error)` where `spec` is non-nil even on error is correct. The improvements needed are:

1. **Parse result metadata on JobSpec** (what was successfully parsed vs. what failed):

```go
type JobSpec struct {
    // ... existing fields ...

    // ParseCoverage indicates which fields were explicitly parsed vs defaulted vs failed.
    // Keys are field paths (e.g., "Resources.NodeCount"), values are parse status.
    ParseCoverage map[string]FieldStatus `json:"parse_coverage,omitempty" yaml:"parse_coverage,omitempty"`
}

type FieldStatus string
const (
    FieldExplicit FieldStatus = "explicit"  // Parsed from a directive
    FieldDefault  FieldStatus = "default"   // Set by permissive default
    FieldFailed   FieldStatus = "failed"    // Directive found but value parsing failed
    FieldMissing  FieldStatus = "missing"   // Not present in script
)
```

2. **Enhance error recovery in `applyMapping()` per scheduler:** Instead of silently ignoring parse failures (e.g., `strconv.Atoi` returning error and doing nothing), record the failure:

```go
// Current (slurm parser.go line 196-198):
case "Resources.NodeCount":
    if v, err := strconv.Atoi(value); err == nil {
        spec.Resources.NodeCount = v
    }
    // BUG: silently drops the value on parse failure

// Improved:
case "Resources.NodeCount":
    if v, err := strconv.Atoi(value); err == nil {
        spec.Resources.NodeCount = v
        spec.ParseCoverage["Resources.NodeCount"] = ir.FieldExplicit
    } else {
        spec.ParseCoverage["Resources.NodeCount"] = ir.FieldFailed
        errors.Add(hpcerrors.ParseError{Kind: hpcerrors.KindWarning, ...})
    }
```

3. **New `ParseResult` wrapper (optional, non-breaking):**

```go
// In parser package - a richer return type for callers who want it
type ParseResult struct {
    Spec     *ir.JobSpec
    Warnings []hpcerrors.ParseError
    Errors   []hpcerrors.ParseError
    Partial  bool // true if spec is incomplete due to errors
}

// New method on Registry (additive, does not change existing Parse)
func (r *Registry) ParseDetailed(scheduler string, input io.Reader) (*ParseResult, error) { ... }
```

**Key constraint:** The existing `Parse(io.Reader) (*ir.JobSpec, error)` signature must not change. `ParseDetailed` is a new method that wraps it with richer metadata.

---

### Feature 5: Source Location Tracking

**What:** Track which line/directive produced each field value in the `JobSpec`. Enables "where did this value come from?" queries.

**Integration point:** The `Directives[]` slice already captures line numbers. The gap is connecting those directives to specific JobSpec fields.

**Current state:**
- `ir.Directive` has `Line`, `Key`, `Value`, `Raw`, `Explicit`
- But there's no link from `JobSpec.Resources.NodeCount = 4` back to "which Directive set this"

**Recommended approach: Source map (separate struct, not wrapping every field)**

Wrapping every IR field (e.g., `Tracked[int]` for NodeCount) would break the entire API. Instead, use a separate tracking map:

```go
// In ir/ package
type SourceMap struct {
    // Fields maps JobSpec field paths to their source directive(s).
    // Key: field path (e.g., "Resources.NodeCount")
    // Value: slice of Directive indices that contributed to this field
    Fields map[string][]int `json:"fields,omitempty" yaml:"fields,omitempty"`
}

type JobSpec struct {
    // ... existing fields ...

    // SourceMap tracks which directives produced which field values.
    // Indices reference the Directives slice.
    SourceMap *SourceMap `json:"source_map,omitempty" yaml:"source_map,omitempty"`
}
```

**Why a separate map rather than wrapping fields:**
- **Non-breaking:** Adding a pointer field with `omitempty` does not change existing behavior
- **Opt-in:** Only populated when source tracking is requested via option
- **No generics needed:** Avoids `Tracked[T]` which would change every field type
- **Queryable:** `spec.SourceMap.Fields["Resources.NodeCount"]` -> `[3]` -> `spec.Directives[3]`

**Integration with parsers:** Each parser's `applyMapping()` records the directive index:

```go
func (p *slurmParser) applyMapping(spec *ir.JobSpec, mapping DirectiveMapping, ...) {
    directiveIdx := len(spec.Directives) // about to be appended
    // ... existing apply logic ...
    if spec.SourceMap != nil {
        spec.SourceMap.Fields[mapping.JobSpecField] = append(
            spec.SourceMap.Fields[mapping.JobSpecField], directiveIdx,
        )
    }
}
```

**Option:** `WithSourceTracking()` initializes `spec.SourceMap` in Parse(). Without the option, `SourceMap` is nil (zero overhead, fully backward-compatible).

---

### Feature 6: Coverage Matrix

**What:** Report which directives each parser supports. Enables "what can this library parse?" documentation and gap analysis.

**Integration point:** Static metadata on each parser, queryable via Registry.

**New interface method (extends Parser, BREAKING if mandatory):**

**Recommendation: Use a separate optional interface to avoid breaking Parser.**

```go
// In parser package
type CoverageReporter interface {
    // Coverage returns the list of directives this parser supports,
    // with metadata about each.
    Coverage() []DirectiveCoverage
}

type DirectiveCoverage struct {
    // Flag is the scheduler-specific directive (e.g., "--nodes", "-l").
    Flag string

    // Aliases are alternate forms (e.g., "-N" for "--nodes").
    Aliases []string

    // JobSpecField is the target field in JobSpec.
    JobSpecField string

    // Category groups directives (e.g., "resources", "output", "scheduling").
    Category string

    // Status indicates support level.
    Status CoverageStatus
}

type CoverageStatus string
const (
    CoverageFull    CoverageStatus = "full"     // Fully parsed and mapped
    CoveragePartial CoverageStatus = "partial"  // Parsed but some values ignored
    CoverageStored  CoverageStatus = "stored"   // Stored in Extensions, not mapped
    CoverageIgnored CoverageStatus = "ignored"  // Known but intentionally skipped
)
```

**Per-scheduler implementation:** Each scheduler already has a `DirectiveMapping` table. Coverage can be derived from it:

```go
// In slurm/parser.go
func (p *slurmParser) Coverage() []parser.DirectiveCoverage {
    var coverage []parser.DirectiveCoverage
    for _, m := range slurmDirectives {
        coverage = append(coverage, parser.DirectiveCoverage{
            Flag:         m.SBATCHFlag,
            JobSpecField: m.JobSpecField,
            Category:     categorize(m.JobSpecField),
            Status:       parser.CoverageFull,
        })
    }
    return coverage
}
```

**Registry aggregation:**

```go
// In registry.go
func (r *Registry) CoverageMatrix() map[string][]DirectiveCoverage {
    matrix := make(map[string][]DirectiveCoverage)
    for name, p := range r.parsers {
        if cr, ok := p.(CoverageReporter); ok {
            matrix[name] = cr.Coverage()
        }
    }
    return matrix
}
```

**Why optional interface:** The `CoverageReporter` interface is separate from `Parser`. Existing third-party parsers implementing `Parser` will not break. The Registry uses a type assertion to check if a parser also implements `CoverageReporter`.

---

## New Component Summary

### New Packages

| Package | Purpose | Depends On |
|---------|---------|------------|
| `pkg/hpcparser/envresolve/` | Environment variable resolution | `ir` |

### New Files in Existing Packages

| File | Package | Purpose |
|------|---------|---------|
| `ir/sourcemap.go` | `ir` | SourceMap type, FieldStatus type |
| `ir/normalize.go` | `ir` | NormalizeResources() for derived resource values |
| `parser/generator.go` | `parser` | Generator interface, GenOption, GenConfig |
| `parser/coverage.go` | `parser` | CoverageReporter interface, DirectiveCoverage type |
| `schedulers/slurm/generator.go` | `slurm` | Slurm script generator |
| `schedulers/pbs/generator.go` | `pbs` | PBS script generator |
| `schedulers/lsf/generator.go` | `lsf` | LSF script generator |
| `schedulers/gridengine/generator.go` | `gridengine` | SGE script generator |
| `schedulers/htcondor/generator.go` | `htcondor` | HTCondor submit file generator |
| `schedulers/loadleveler/generator.go` | `loadleveler` | LoadLeveler script generator |

### Modified Files

| File | Change |
|------|--------|
| `ir/types.go` | Add new Resources fields, UnresolvedVars, ParseCoverage, SourceMap |
| `ir/directive.go` | No changes needed |
| `parser/interface.go` | No changes (Generator is a new interface, not modifying Parser) |
| `parser/registry.go` | Add RegisterGenerator(), GetGenerator(), Generate(), ParseDetailed(), CoverageMatrix() |
| `parser/options.go` | Add WithSourceTracking(), WithEnvironment() options |
| `schedulers/register.go` | Add RegisterAllGenerators() convenience function |
| `schedulers/*/parser.go` | Enhanced applyMapping() for source tracking, error recovery, new directive mappings |
| `schedulers/*/types.go` | New DirectiveMapping entries for resource constraints |
| `skypilot/resources.go` | MapResources() updated to use new Resources fields |

### Types Added to Existing Packages

| Package | Type | Kind |
|---------|------|------|
| `ir` | `FieldStatus` | string enum |
| `ir` | `SourceMap` | struct |
| `ir` | `UnresolvedVar` | struct (moved from envresolve for IR co-location) |
| `parser` | `Generator` | interface |
| `parser` | `GenOption`, `GenConfig` | functional option types |
| `parser` | `CoverageReporter` | interface |
| `parser` | `DirectiveCoverage`, `CoverageStatus` | struct + enum |
| `parser` | `ParseResult` | struct |

---

## Data Flow: Before and After

### Current Flow

```
io.Reader --> Parser.Parse() --> ir.JobSpec --> skypilot.ConvertJobSpec() --> SkyTask
```

### v2.0 Flow

```
io.Reader --> Parser.Parse() --> ir.JobSpec
                                     |
                    +----------------+----------------+
                    |                |                |
                    v                v                v
            envresolve.Resolve  SourceMap       ParseCoverage
            (optional)          (optional)       (optional)
                    |                |                |
                    +----------------+----------------+
                                     |
                    +----------------+----------------+
                    |                                 |
                    v                                 v
        skypilot.ConvertJobSpec()            Generator.Generate()
                    |                                 |
                    v                                 v
              SkyTask YAML                   Scheduler Script
```

**Key insight:** All new features are ADDITIVE to the existing flow. No existing paths are modified, only new branches are added.

---

## Dependency Graph Between Features

```
Feature 1: Resource Constraints  (IR changes)
    |
    v
Feature 5: Source Tracking       (needs IR fields to exist to track them)
    |
    v
Feature 4: Partial Parse         (needs source tracking to report what succeeded/failed)
    |
    v
Feature 6: Coverage Matrix       (needs directive tables to be complete from Feature 1)

Feature 2: Env Resolution        (independent, operates on existing string fields)

Feature 3: Script Generation     (depends on Feature 1 for complete resource round-trip)
    |
    +--- also benefits from Feature 6 (uses coverage to know what to generate)
```

## Suggested Build Order

Based on dependencies and risk:

### Phase 1: IR Foundation & Resource Constraints
**Features:** 1 (Resource Constraints) + 5 (Source Tracking infrastructure)
**Rationale:** All other features depend on the IR being complete. Resource constraint parsing is the most straightforward extension -- it follows the exact same pattern as existing code (add fields, add mappings, add cases). Source tracking infrastructure (the `SourceMap` type and `ir/sourcemap.go`) should be added now even if not wired into parsers yet, because it shapes how applyMapping() evolves.

**Deliverables:**
- New `ir.Resources` fields
- `ir.SourceMap` type definition
- `ir.NormalizeResources()` helper
- Updated directive tables in all 6 schedulers
- Updated `skypilot.MapResources()`

### Phase 2: Error Recovery & Source Tracking Wiring
**Features:** 4 (Partial Parsing) + 5 (wire Source Tracking into parsers)
**Rationale:** With IR fields defined, enhance `applyMapping()` in all parsers to (a) record source locations in SourceMap and (b) report parse failures properly instead of silent drops. This is the hardest phase because it touches all 6 parser implementations.

**Deliverables:**
- `WithSourceTracking()` parser option
- `ParseResult` type and `ParseDetailed()` on Registry
- Updated `applyMapping()` in all 6 parsers
- `ParseCoverage` map populated during parsing

### Phase 3: Environment Resolution
**Feature:** 2 (Environment Variable Resolution)
**Rationale:** Independent of other features. Can be built in parallel with Phase 2 if resources allow. Clean boundary (new package, operates on existing JobSpec).

**Deliverables:**
- `pkg/hpcparser/envresolve/` package
- `WithEnvironment()` parser option
- `UnresolvedVars` field on JobSpec

### Phase 4: Script Generation
**Feature:** 3 (Script Generation)
**Rationale:** Needs complete resource fields (Phase 1) and benefits from source tracking (Phase 2) for round-trip fidelity. This is a large feature (6 generators) but follows a clear pattern.

**Deliverables:**
- `Generator` interface in `parser/`
- 6 generator implementations
- `RegisterAllGenerators()` convenience function
- `Registry.Generate()` method

### Phase 5: Coverage Matrix
**Feature:** 6 (Coverage Matrix)
**Rationale:** Needs complete directive tables from Phase 1 and works best after generators exist (Phase 4) so coverage can report what's both parseable and generatable. Low complexity, high documentation value.

**Deliverables:**
- `CoverageReporter` interface
- Coverage implementations in all 6 schedulers
- `Registry.CoverageMatrix()` aggregation

---

## Anti-Patterns to Avoid

### Anti-Pattern 1: Modifying the Parser Interface
**What:** Adding methods to `parser.Parser` (e.g., `Generate()`, `Coverage()`)
**Why bad:** Breaks every existing implementation including any third-party parsers. Violates semver.
**Instead:** Use separate interfaces (`Generator`, `CoverageReporter`) and type assertions.

### Anti-Pattern 2: Wrapping IR Fields with Generics
**What:** `type Tracked[T any] struct { Value T; Source Directive }` for every field
**Why bad:** Changes every field type, breaks all consumers, requires Go 1.18+, makes JSON serialization complex.
**Instead:** Use a separate `SourceMap` that references `Directives[]` by index.

### Anti-Pattern 3: Pre-processing Environment Variables
**What:** String-replacing `$VAR` in the raw input before parsing
**Why bad:** Regex substitution in shell scripts is fragile (heredocs, single-quoted strings, escaped dollars). Destroys provenance -- the `Directives[].Raw` field would show resolved values instead of originals.
**Instead:** Post-process the structured `JobSpec` fields, preserving originals in `Directives[]`.

### Anti-Pattern 4: Global Mutable State for Source Tracking
**What:** Package-level variables to track parse state
**Why bad:** Parsers must be safe for concurrent use (documented in interface.go). Global state breaks thread safety.
**Instead:** Source tracking state lives on the `JobSpec` itself (per-parse instance).

### Anti-Pattern 5: Monolithic Resource Parsing Helper
**What:** One shared `ParseResourceString()` that handles all schedulers
**Why bad:** Resource syntax varies wildly (Slurm `--gres=gpu:4`, PBS `-l select=2:ncpus=4`, LSF `rusage[mem=4096]`). A unified parser would be a mess of conditionals.
**Instead:** Keep resource parsing per-scheduler. Share only the normalization step (`ir.NormalizeResources()`).

## Patterns to Follow

### Pattern 1: Optional Interface Extension
**What:** New capabilities as separate interfaces checked via type assertion
**When:** Adding capability to an existing interface without breaking it
**Example:**
```go
if cr, ok := p.(CoverageReporter); ok {
    coverage := cr.Coverage()
}
```

### Pattern 2: Additive IR with omitempty
**What:** New fields on existing structs with `omitempty` JSON/YAML tags
**When:** Extending the IR without breaking existing serialization
**Example:** All new `Resources` fields use `omitempty`.

### Pattern 3: Option-Gated Behavior
**What:** New behavior only activates when explicitly requested via functional option
**When:** Adding features that have performance or compatibility implications
**Example:** `WithSourceTracking()` -- without it, `SourceMap` is nil and zero overhead.

### Pattern 4: DirectiveMapping Table Reuse
**What:** Generators read the same `DirectiveMapping` tables that parsers use
**When:** Building the reverse (generation) of an existing forward (parsing) path
**Example:** Slurm generator iterates `slurmDirectives` to emit `#SBATCH` lines.

## Scalability Considerations

| Concern | Current (6 schedulers) | At 12 schedulers | At 20+ schedulers |
|---------|------------------------|-------------------|-------------------|
| Registry lookup | O(n) detect, fine | Still fine | Consider index by directive prefix |
| IR size | ~20 fields, small | Same IR | Same IR (scheduler-specific goes in Extensions) |
| Generator maintenance | 6 files | 12 files | Consider code generation from DirectiveMapping tables |
| Test matrix | 6 * N test cases | 12 * N | Table-driven tests with shared test fixtures |

## Sources

- Direct codebase analysis: `pkg/hpcparser/` (all files read and analyzed)
- Interface design: `parser/interface.go` -- the `Parser` interface contract
- IR design: `ir/types.go`, `ir/directive.go` -- the JobSpec exchange format
- Parser pattern: `schedulers/slurm/parser.go` -- canonical implementation
- Directive tables: `schedulers/slurm/types.go` -- the mapping pattern
- Registry: `parser/registry.go` -- registration and detection flow
- Conversion: `skypilot/convert.go`, `skypilot/resources.go` -- downstream consumer
- Error types: `errors/errors.go` -- existing error handling patterns
