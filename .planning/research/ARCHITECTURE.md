# Architecture: Array Jobs, Dependency Graphs, and WASM Integration

**Project:** QuantumHPC Parser v2 Milestone
**Researched:** 2026-03-15
**Confidence:** HIGH (based on direct source code analysis)

## Executive Summary

The existing parser architecture is well-structured with clean interfaces (Parser, Generator, CoverageReporter) and a registry pattern. Array job parsing, dependency graph parsing, and WASM compilation each integrate at different layers. Array jobs and dependency graphs are IR-level additions that propagate through parsers, generators, and coverage. WASM is a build-target concern that requires separating pure parsing logic from I/O-dependent components (CLI, SkyPilot, filesystem).

The key architectural insight: **the existing `ArrayIndex` (string) and `Dependencies` ([]string) fields already exist on JobSpec but store raw unparsed strings.** The new work adds structured AST types alongside these raw fields, exactly mirroring how `Constraints` (string) coexists with `ConstraintExpr` (*ConstraintExpr).

## Current Architecture Map

```
cmd/hpcparser/          CLI (cobra, filesystem I/O)
  |
  v
pkg/hpcparser/
  parser/               Parser interface, Registry, DetailedParser, ParseOptions
  generator/            Generator interface, GeneratorRegistry, format helpers
  coverage/             CoverageReporter, DirectiveCoverage, EquivalenceMatrix
  ir/                   JobSpec, Resources, Directive, ConstraintExpr, Chunk,
                        Placement, ResourceRequirement, SourceLoc, ParseResult
  constraint/           Slurm grammar (participle), PBS chunk parser, LSF resource parser
  envvar/               VarTable, Detect, SubstituteEnvVars
  errors/               ParseError, ValidationError, ErrorList, Suggestion
  schedulers/           Per-scheduler parsers + generators + coverage reporters
    register.go         RegisterAll(), RegisterAllGenerators(), RegisterAllCoverage()
    slurm/              slurmParser, SlurmGenerator, coverageReporter
    pbs/                pbsParser, PBSGenerator, coverageReporter
    lsf/                lsfParser, LSFGenerator, coverageReporter
    gridengine/         ...
    htcondor/           htcondorParser + DAGMan parser (dagman.go)
    loadleveler/        ...
  skypilot/             ConvertJobSpec, SkyTask, distributed mode
  |
sdk/hpcparser/          Python SDK (Pydantic models, subprocess wrapper)
```

## Integration Point 1: ArraySpec in the IR

### Current State

`JobSpec.ArrayIndex` is a raw `string` field (e.g., `"1-100"`, `"1-10:2"`, `"1,3,5,7"`). Parsers store it verbatim. The generator emits it verbatim. No structured parsing occurs.

### Recommended Design: `ArraySpec` Struct

Add a new IR type in `pkg/hpcparser/ir/array.go`:

```go
// ArraySpec is the parsed representation of an array job specification.
// It normalizes the diverse array syntaxes across schedulers into a
// uniform structure while preserving the raw string for round-trip.
type ArraySpec struct {
    // Ranges is the list of index ranges in the array specification.
    // A single value like "5" becomes Range{Start:5, End:5, Step:1}.
    Ranges []ArrayRange `json:"ranges" yaml:"ranges"`

    // SimultaneousLimit is the maximum number of simultaneously running
    // tasks (Slurm's %N suffix, e.g., "1-100%10" -> 10).
    // Zero means no limit.
    SimultaneousLimit int `json:"simultaneous_limit,omitempty" yaml:"simultaneous_limit,omitempty"`

    // Raw is the original array specification string for round-trip fidelity.
    Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

// ArrayRange represents a single contiguous range within an array spec.
type ArrayRange struct {
    Start int `json:"start" yaml:"start"`
    End   int `json:"end" yaml:"end"`
    Step  int `json:"step,omitempty" yaml:"step,omitempty"` // 0 or 1 = step of 1
}

// Count returns the total number of task indices in this ArraySpec.
func (a *ArraySpec) Count() int { ... }

// Indices returns the expanded list of all task indices.
func (a *ArraySpec) Indices() []int { ... }
```

### Where It Lives on JobSpec

New field alongside the existing `ArrayIndex`:

```go
// ArraySpec is the parsed AST of the ArrayIndex string.
// nil when array jobs are not specified or parsing fails.
ArraySpec *ArraySpec `json:"array_spec,omitempty" yaml:"array_spec,omitempty"`
```

**Pattern precedent:** This exactly mirrors `Constraints` (string) + `ConstraintExpr` (*ConstraintExpr). The raw string stays for backward compatibility; the structured type adds semantic access.

### Cross-Scheduler Array Syntax

| Scheduler    | Directive             | Syntax Example         | Notes                        |
|--------------|-----------------------|------------------------|------------------------------|
| Slurm        | `--array=`            | `1-100%10`, `1,3,5`   | Supports %, ranges, lists    |
| PBS          | `-J`                  | `1-100`, `1-100:2`    | Range with step              |
| LSF          | `-J "name[1-100]"`    | `[1-100]`, `[1-100]%5`| Embedded in job name         |
| Grid Engine  | `-t`                  | `1-100:2`             | Range with step              |
| HTCondor     | `queue N`             | `queue 100`            | Count-based, not range-based |
| LoadLeveler  | N/A                   | N/A                    | No array support             |

### Parser Integration

Each scheduler's `applyMappingDetailed` (or equivalent) gains a new case:

```go
case "ArrayIndex":
    spec.ArrayIndex = value
    result.RecordSuccess("ArrayIndex", loc)
    if arraySpec, err := ParseArraySpec(value, "slurm"); err == nil {
        spec.ArraySpec = arraySpec
        result.RecordSuccess("ArraySpec", loc)
    } else {
        result.AddDiagnostic(ir.ParseDiagnostic{
            Severity: ir.SeverityWarning,
            Location: loc,
            Field:    "ArraySpec",
            RawValue: value,
            Message:  fmt.Sprintf("array spec parse failed: %v", err),
        })
    }
```

**Where the parser lives:** New package `pkg/hpcparser/array/` with per-scheduler parse functions. Similar to how `pkg/hpcparser/constraint/` has `slurm.go`, `pbs.go`, `lsf.go`.

```
pkg/hpcparser/array/
    slurm.go       ParseSlurmArray(s string) (*ir.ArraySpec, error)
    pbs.go         ParsePBSArray(s string) (*ir.ArraySpec, error)
    lsf.go         ParseLSFArray(s string) (*ir.ArraySpec, error)
    gridengine.go  ParseGridEngineArray(s string) (*ir.ArraySpec, error)
    htcondor.go    ParseHTCondorArray(s string) (*ir.ArraySpec, error)
    common.go      Shared range-parsing utilities
```

## Integration Point 2: DependencySpec in the IR

### Current State

`JobSpec.Dependencies` is `[]string` storing raw dependency expressions verbatim (e.g., `"afterok:12345:12346"`). No structured parsing occurs.

### Recommended Design: `DependencySpec` Struct

Add a new IR type in `pkg/hpcparser/ir/dependency.go`:

```go
// DependencyType represents the kind of dependency relationship.
type DependencyType string

const (
    DepAfterOK     DependencyType = "afterok"      // Run after jobs succeed
    DepAfterNotOK  DependencyType = "afternotok"    // Run after jobs fail
    DepAfterAny    DependencyType = "afterany"      // Run after jobs complete (any status)
    DepAfter       DependencyType = "after"         // Run after jobs start
    DepBeforeOK    DependencyType = "beforeok"      // Run before (Slurm-specific)
    DepSingleton   DependencyType = "singleton"     // Only one instance at a time
    DepDAGParent   DependencyType = "dag_parent"    // DAGMan parent relationship
)

// DependencyEdge represents a single dependency relationship.
type DependencyEdge struct {
    // Type is the dependency relationship kind.
    Type DependencyType `json:"type" yaml:"type"`

    // JobIDs is the list of job IDs this edge depends on.
    // Empty for singleton dependencies.
    JobIDs []string `json:"job_ids,omitempty" yaml:"job_ids,omitempty"`

    // JobNames is the list of job names this edge depends on.
    // Used by HTCondor DAGMan and LoadLeveler where names are used instead of IDs.
    JobNames []string `json:"job_names,omitempty" yaml:"job_names,omitempty"`
}

// DependencySpec is the parsed representation of job dependencies.
// It normalizes the diverse dependency syntaxes across schedulers.
type DependencySpec struct {
    // Edges is the list of dependency relationships.
    Edges []DependencyEdge `json:"edges" yaml:"edges"`

    // Raw holds the original dependency strings for round-trip fidelity.
    Raw []string `json:"raw,omitempty" yaml:"raw,omitempty"`
}
```

### Where It Lives on JobSpec

```go
// DependencySpec is the parsed structure of the Dependencies strings.
// nil when no dependencies are specified or parsing fails.
DependencySpec *DependencySpec `json:"dependency_spec,omitempty" yaml:"dependency_spec,omitempty"`
```

**Pattern precedent:** Same as ArraySpec -- raw `Dependencies []string` coexists with structured `DependencySpec *DependencySpec`.

### Cross-Scheduler Dependency Syntax

| Scheduler    | Directive             | Syntax Example                     | Notes                            |
|--------------|-----------------------|------------------------------------|----------------------------------|
| Slurm        | `--dependency=`       | `afterok:12345:12346`              | Type:ID:ID colon-separated       |
| PBS          | `-W depend=`          | `afterok:12345.pbs01`              | Type:JobID with server suffix     |
| LSF          | `-w`                  | `done(12345) && done(12346)`       | Function-call syntax             |
| Grid Engine  | `-hold_jid`           | `job1,job2`                        | Name-based, comma-separated      |
| HTCondor     | DAGMan                | `PARENT A CHILD B`                 | Graph-based in DAG files         |
| LoadLeveler  | `# @ dependency`      | `(jobname == "step1")`             | Expression-based                 |

### Parser Integration

New package `pkg/hpcparser/dependency/`:

```
pkg/hpcparser/dependency/
    slurm.go       ParseSlurmDependency(s string) (*ir.DependencySpec, error)
    pbs.go         ParsePBSDependency(s string) (*ir.DependencySpec, error)
    lsf.go         ParseLSFDependency(s string) (*ir.DependencySpec, error)
    gridengine.go  ParseGridEngineDependency(s string) (*ir.DependencySpec, error)
    htcondor.go    ParseHTCondorDependency(deps [][]string) (*ir.DependencySpec, error)
    common.go      Shared types, normalization
```

Each scheduler parser calls its dependency parser in the same pattern as constraint parsing. The HTCondor case is special: it already parses DAGMan relationships in `dagman.go` -- the new code normalizes the `dagDependencies` extension data into the structured `DependencySpec`.

### DAGMan Integration

The existing `htcondor/dagman.go` already parses `PARENT/CHILD` relationships into `spec.Extensions["dagDependencies"]` as `[][]string`. The refactoring converts this to `DependencySpec`:

```go
// In htcondor/dagman.go ParseDAG():
// Instead of: spec.Extensions["dagDependencies"] = dependencies
// Now:
depSpec := &ir.DependencySpec{}
for _, pair := range dependencies {
    depSpec.Edges = append(depSpec.Edges, ir.DependencyEdge{
        Type:     ir.DepDAGParent,
        JobNames: []string{pair[0]},  // parent
    })
}
spec.DependencySpec = depSpec
```

## Integration Point 3: Generator Updates

### Array Translation

Generators already handle `ArrayIndex` as a raw string passthrough. With `ArraySpec`, generators can intelligently translate between scheduler syntaxes:

```go
// In slurm/generator.go Generate():
if spec.ArraySpec != nil {
    writeDirective(&b, "array", FormatSlurmArray(spec.ArraySpec))
} else if spec.ArrayIndex != "" {
    writeDirective(&b, "array", spec.ArrayIndex)  // fallback
}
```

New format functions per scheduler in `pkg/hpcparser/array/`:

```go
func FormatSlurmArray(a *ir.ArraySpec) string   // "1-100%10"
func FormatPBSArray(a *ir.ArraySpec) string      // "1-100:2"
func FormatLSFArray(a *ir.ArraySpec) string      // "[1-100]%5"
func FormatGridEngineArray(a *ir.ArraySpec) string // "1-100:2"
```

### Dependency Translation

Same pattern. Generators use `DependencySpec` when available for cross-scheduler translation, falling back to raw `Dependencies` strings:

```go
if spec.DependencySpec != nil {
    writeDirective(&b, "dependency", FormatSlurmDependency(spec.DependencySpec))
} else if len(spec.Dependencies) > 0 {
    writeDirective(&b, "dependency", strings.Join(spec.Dependencies, ","))
}
```

## Integration Point 4: Coverage Matrix Updates

### New Coverage Entries

Each scheduler's `coverageReporter` gains entries for ArraySpec and DependencySpec:

```go
// In slurm/coverage.go:
{
    Directive: "--array",
    Status:    coverage.StatusSupported,
    MapsTo:    "JobSpec.ArraySpec",  // Updated from "JobSpec.ArrayIndex"
},
{
    Directive: "--dependency",
    Aliases:   []string{"-d"},
    Status:    coverage.StatusSupported,
    MapsTo:    "JobSpec.DependencySpec",  // Updated from "JobSpec.Dependencies"
},
```

The equivalence matrix auto-generates from `MapsTo` paths, so updating the `MapsTo` values to reference the structured types automatically creates cross-scheduler equivalence entries for "arrayspec" and "dependencyspec" concepts.

## Integration Point 5: Python SDK Updates

### New Pydantic Models

Following the exact pattern of `ConstraintExpr`, `Chunk`, `Placement`, `ResourceRequirement`:

```python
# In sdk/hpcparser/src/hpcparser/models.py:

class ArrayRange(BaseModel):
    """Single range within an array specification."""
    start: int = Field(ge=0)
    end: int = Field(ge=0)
    step: int = Field(default=1, ge=0)
    model_config = {"extra": "ignore"}

class ArraySpec(BaseModel):
    """Parsed array job specification."""
    ranges: List[ArrayRange] = Field(default_factory=list)
    simultaneous_limit: int = Field(default=0, ge=0)
    raw: str = Field(default="")
    model_config = {"extra": "ignore"}

    def count(self) -> int:
        """Total number of task indices."""
        ...

class DependencyEdge(BaseModel):
    """Single dependency relationship."""
    type: str = Field(default="")
    job_ids: Optional[List[str]] = Field(default=None)
    job_names: Optional[List[str]] = Field(default=None)
    model_config = {"extra": "ignore"}

class DependencySpec(BaseModel):
    """Parsed job dependency specification."""
    edges: List[DependencyEdge] = Field(default_factory=list)
    raw: Optional[List[str]] = Field(default=None)
    model_config = {"extra": "ignore"}
```

New fields on `JobSpec`:

```python
# In JobSpec class:
array_spec: Optional[ArraySpec] = Field(default=None)
dependency_spec: Optional[DependencySpec] = Field(default=None)
```

**The SDK communicates via JSON subprocess calls.** The Go binary serializes these new types via JSON tags. The Pydantic models deserialize them. No protocol changes needed -- just new optional fields on the existing JSON contract.

## Integration Point 6: WASM Build

### What Gets Included

The WASM target exposes pure parsing functionality -- no filesystem, no network, no CLI, no cloud deployment:

**Include:**
- `pkg/hpcparser/ir/` -- All IR types (JobSpec, ArraySpec, DependencySpec, etc.)
- `pkg/hpcparser/parser/` -- Parser interface, Registry, DetectionResult
- `pkg/hpcparser/generator/` -- Generator interface, Registry, format helpers
- `pkg/hpcparser/constraint/` -- All constraint parsers
- `pkg/hpcparser/array/` -- All array parsers (new)
- `pkg/hpcparser/dependency/` -- All dependency parsers (new)
- `pkg/hpcparser/envvar/` -- VarTable, Detect (pure string analysis)
- `pkg/hpcparser/coverage/` -- CoverageReporter, EquivalenceMatrix
- `pkg/hpcparser/errors/` -- Error types
- `pkg/hpcparser/schedulers/` -- All 6 scheduler parsers + generators + coverage

**Exclude:**
- `cmd/hpcparser/` -- CLI (cobra, os.Exit, filesystem I/O)
- `pkg/hpcparser/skypilot/` -- SkyPilot integration (exec, YAML gen for deployment)
- `sdk/hpcparser/` -- Python SDK (subprocess wrapper, not relevant for WASM)
- All cloud SDKs (AWS, GCP, Azure, etc.)
- Database packages, Kubernetes packages, etc.

### WASM API Surface

A new `cmd/hpcparser-wasm/main.go` entry point using `syscall/js`:

```go
//go:build js && wasm

package main

import (
    "syscall/js"
    "encoding/json"
    "strings"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
)

var parserRegistry *parser.Registry
var generatorRegistry *generator.GeneratorRegistry

func main() {
    parserRegistry = schedulers.NewDefaultRegistry()
    generatorRegistry = schedulers.NewDefaultGeneratorRegistry()

    js.Global().Set("hpcparser", js.ValueOf(map[string]interface{}{
        "parse":          js.FuncOf(parse),
        "parseDetailed":  js.FuncOf(parseDetailed),
        "detect":         js.FuncOf(detect),
        "generate":       js.FuncOf(generate),
        "convert":        js.FuncOf(convert),
        "validate":       js.FuncOf(validate),
    }))

    // Block forever (WASM module stays alive).
    select {}
}
```

**Recommended functions to expose:**

| Function | Signature (JS) | Purpose |
|----------|----------------|---------|
| `parse` | `parse(script: string, scheduler?: string) -> JobSpec JSON` | Core parsing |
| `detect` | `detect(script: string) -> DetectionResult JSON` | Auto-detect scheduler |
| `generate` | `generate(jobSpecJSON: string, targetScheduler: string) -> string` | Generate script |
| `convert` | `convert(script: string, fromScheduler: string, toScheduler: string) -> string` | Parse + generate |
| `validate` | `validate(script: string, scheduler?: string) -> ValidationResult JSON` | Validate script |
| `parseDetailed` | `parseDetailed(script: string, scheduler?: string) -> ParseResult JSON` | Rich diagnostics |

**Do NOT expose:** SkyPilot conversion, deploy, cloud operations, file system operations.

### WASM Build Isolation Strategy

**Option A: Build tags (recommended)**

The existing code is already WASM-compatible because:
1. All parsers read from `io.Reader` (strings.NewReader in WASM)
2. No filesystem access in parser/generator code
3. No network access in parser/generator code
4. Only dependency is `log/slog` which works in WASM

The only concern is transitive dependencies from `go.mod`. The WASM entry point only imports `pkg/hpcparser/...` packages, which have minimal external deps:
- `participle/v2` (constraint grammar) -- pure Go, WASM-safe
- Standard library only for everything else

**The SkyPilot package** imports `os/exec` for `sky launch` -- but since the WASM entry point does not import `skypilot/`, this is not pulled in.

**Build command:**
```bash
GOOS=js GOARCH=wasm go build -o hpcparser.wasm ./cmd/hpcparser-wasm/
```

**Option B: Separate go.mod (not recommended)**

Creating a separate module would cause import path issues and duplicate code. Avoid this.

### WASM Size Optimization

Estimated unoptimized WASM size: ~8-15 MB (Go WASM is notoriously large).

Mitigation strategies:
1. `tinygo` -- Can reduce to 1-3 MB but may have compatibility issues with `participle/v2` (reflection-heavy)
2. `-ldflags="-s -w"` -- Strip debug info, saves ~30%
3. Brotli/gzip compression -- 3-5x reduction for network transfer
4. Consider exposing only `parse` and `detect` in a minimal WASM build to reduce dead-code inclusion

**Recommendation:** Start with standard Go WASM + compression. Only pursue TinyGo if size is a hard blocker for the target use case (browser vs. server-side WASM).

## Integration Point 7: Existing Parsers I/O Pattern

All existing parsers follow the same I/O pattern, which is WASM-friendly:

```go
func (p *slurmParser) Parse(r io.Reader) (*ir.JobSpec, error)
func (p *slurmParser) ParseDetailed(r io.Reader, opts ...parser.ParseOption) (*ir.ParseResult, error)
```

Input: `io.Reader` (can be `strings.NewReader` in WASM)
Output: Go struct serialized to JSON

No filesystem access. No network. No goroutine pools. This is ideal for WASM.

## Component Dependency Graph

```
ir/ (zero dependencies within hpcparser)
  ^
  |--- constraint/ (depends on ir/)
  |--- array/ (depends on ir/)         [NEW]
  |--- dependency/ (depends on ir/)     [NEW]
  |--- envvar/ (depends on ir/)
  |--- errors/ (no deps)
  |
  |--- parser/ (depends on ir/, errors/)
  |--- generator/ (depends on ir/)
  |--- coverage/ (no deps on ir/)
  |
  |--- schedulers/*/ (depends on ir/, parser/, generator/, coverage/,
  |                    constraint/, array/, dependency/, envvar/, errors/)
  |
  |--- skypilot/ (depends on ir/)       [EXCLUDED from WASM]
  |
  v
cmd/hpcparser/  (depends on schedulers/, parser/, generator/, coverage/)  [EXCLUDED from WASM]
cmd/hpcparser-wasm/  (depends on schedulers/, parser/, generator/)        [NEW, WASM only]
sdk/hpcparser/  (Python, talks to cmd/hpcparser via subprocess)
```

## Suggested Build Order

### Phase A: IR Types + Array Parsing (Foundation)

1. Add `ir/array.go` -- ArraySpec, ArrayRange types
2. Add `ir/dependency.go` -- DependencySpec, DependencyEdge, DependencyType
3. Add `ArraySpec` and `DependencySpec` fields to `JobSpec` in `ir/types.go`
4. Update Python SDK models with ArraySpec, DependencySpec, ArrayRange, DependencyEdge

**Rationale:** IR types are the foundation. All downstream work depends on these being defined. Adding both at once avoids two rounds of JobSpec changes.

### Phase B: Array Parsers (Per-Scheduler)

1. Create `pkg/hpcparser/array/` package with shared utilities
2. Implement `ParseSlurmArray()` -- most common, best for validation
3. Implement `ParsePBSArray()`, `ParseGridEngineArray()` -- similar syntax
4. Implement `ParseLSFArray()` -- embedded in job name, more complex
5. Implement `ParseHTCondorArray()` -- count-based, different model
6. Wire into each scheduler's parser (same pattern as constraint parsing)
7. Update generators to use ArraySpec for cross-scheduler translation
8. Update coverage tables with new MapsTo paths
9. Add test fixtures for each scheduler's array syntax

### Phase C: Dependency Parsers (Per-Scheduler)

1. Create `pkg/hpcparser/dependency/` package with shared types
2. Implement `ParseSlurmDependency()` -- type:id:id format
3. Implement `ParsePBSDependency()` -- similar to Slurm with server suffix
4. Implement `ParseGridEngineDependency()` -- name-based
5. Implement `ParseLSFDependency()` -- function-call syntax (most complex)
6. Refactor `htcondor/dagman.go` to produce DependencySpec
7. Wire into each scheduler's parser
8. Update generators for cross-scheduler dependency translation
9. Update coverage tables

### Phase D: WASM Build

1. Create `cmd/hpcparser-wasm/main.go` with syscall/js bindings
2. Expose `parse`, `detect`, `generate`, `convert`, `validate`, `parseDetailed`
3. Build and test: `GOOS=js GOARCH=wasm go build`
4. Add JavaScript wrapper/loader (wasm_exec.js from Go distribution)
5. Size optimization (strip flags, compression)
6. Integration tests in Node.js or browser environment

**Rationale for ordering:** D depends on B and C being complete (WASM should expose the full feature set). B and C are independent and could be parallelized, but B (array) is simpler and establishes the pattern for C.

## Anti-Patterns to Avoid

### 1. Putting WASM Logic in Parser Packages

Do NOT add `//go:build js` tags to parser code. The parsers are already WASM-safe. The WASM entry point is a thin wrapper in its own `cmd/` package.

### 2. Breaking the Raw + Structured Dual Pattern

Do NOT remove `ArrayIndex` or `Dependencies` fields when adding `ArraySpec` and `DependencySpec`. The raw fields provide backward compatibility and round-trip fidelity. The structured fields provide semantic access. Both coexist.

### 3. Scheduler-Specific Types in IR

Do NOT add Slurm-specific or PBS-specific fields to the IR types. `ArraySpec` and `DependencySpec` must be scheduler-agnostic. Scheduler-specific details (like PBS server suffixes in job IDs) stay in the per-scheduler parser code, not in the IR.

### 4. Tight Coupling Between Array and Dependency

Do NOT make `DependencyEdge` reference `ArraySpec`. While array jobs can have dependencies between sub-tasks, the dependency graph operates at the job level. Array task-level dependencies are scheduler-specific and should use `Extensions` if needed.

### 5. WASM Binary Including Cloud SDKs

The `go.mod` includes massive cloud SDK dependencies (AWS, GCP, Azure, OCI). Ensure the WASM entry point's import graph NEVER transitively reaches these. Verify with:
```bash
GOOS=js GOARCH=wasm go build -v ./cmd/hpcparser-wasm/ 2>&1 | grep -v "pkg/hpcparser"
```

## Scalability Considerations

| Concern | Impact | Mitigation |
|---------|--------|------------|
| WASM binary size | 8-15 MB uncompressed | Brotli compression (2-4 MB), lazy loading |
| Array spec with 1M indices | Memory pressure from Indices() | Lazy expansion, Count() without materialization |
| Dependency graph cycles | Invalid but possible in user input | Cycle detection in DependencySpec.Validate() |
| Cross-scheduler translation loss | Not all features translate | Diagnostics on untranslatable features, warnings not errors |

## Sources

All findings based on direct source code analysis of the following files:
- `pkg/hpcparser/ir/types.go` (JobSpec definition, existing ArrayIndex and Dependencies fields)
- `pkg/hpcparser/ir/constraint.go` (ConstraintExpr pattern to follow)
- `pkg/hpcparser/parser/interface.go` (Parser, DetailedParser interfaces)
- `pkg/hpcparser/parser/registry.go` (Registry pattern)
- `pkg/hpcparser/generator/interface.go` (Generator interface)
- `pkg/hpcparser/coverage/reporter.go` (CoverageReporter interface)
- `pkg/hpcparser/coverage/equivalence.go` (EquivalenceMatrix auto-generation from MapsTo)
- `pkg/hpcparser/schedulers/slurm/parser.go` (reference parser implementation, constraint wiring pattern)
- `pkg/hpcparser/schedulers/slurm/types.go` (DirectiveMapping, existing --array and --dependency mappings)
- `pkg/hpcparser/schedulers/slurm/generator.go` (reference generator, existing ArrayIndex and Dependencies handling)
- `pkg/hpcparser/schedulers/slurm/coverage.go` (coverage table pattern)
- `pkg/hpcparser/schedulers/htcondor/dagman.go` (existing DAGMan parser, dependency structure)
- `pkg/hpcparser/skypilot/convert.go` (SkyPilot integration, excluded from WASM)
- `sdk/hpcparser/src/hpcparser/models.py` (Python SDK Pydantic models, existing ConstraintExpr pattern)
- `testdata/slurm/002-array-jobs.sh` (existing array test fixture)
- `testdata/slurm/005-dependencies.sh` (existing dependency test fixture)
- `go.mod` (Go 1.25, dependency list for WASM compatibility assessment)
