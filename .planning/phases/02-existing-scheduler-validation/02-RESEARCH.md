# Phase 2: Existing Scheduler Validation - Research

**Researched:** 2026-02-26
**Domain:** HPC Scheduler Parsers (PBS, LSF, Grid Engine) extraction and validation
**Confidence:** HIGH

## Summary

This phase requires extracting and validating the existing PBS, LSF, and Grid Engine parsers from `pkg/parser/` to the new `pkg/hpcparser/schedulers/` structure established in Phase 1. The existing parsers are functional but use the legacy `pkg/slurm.JobSpec` type instead of the new `pkg/hpcparser/ir.JobSpec`. Each parser currently:

1. Takes a file path (string) as input - needs to change to `io.Reader`
2. Returns `*slurm.ParseResult` - needs to change to `*ir.JobSpec` with errors
3. Lacks `Detect()` and `Validate()` methods required by the Parser interface
4. Has comprehensive regex-based directive parsing with good test coverage
5. Uses variable expansion to convert scheduler-specific variables to Slurm equivalents

**Primary recommendation:** Follow the Phase 1 Slurm parser pattern exactly - create `pkg/hpcparser/schedulers/{pbs,lsf,gridengine}/parser.go` implementing the Parser interface, adapting the existing regex patterns and field mappings to the new `ir.JobSpec` structure.

## Existing Parser Locations and Current State

### PBS Parser (`pkg/parser/pbs.go`)
- **Lines:** 310 lines
- **Function:** `ParsePBS(scriptPath string) (*slurm.ParseResult, error)`
- **Directive prefix:** `#PBS`
- **Supported directives:** 16 directives with regex patterns
- **Test coverage:** Comprehensive (`pbs_test.go`, 691 lines)
- **Issues:**
  - Takes file path, not `io.Reader`
  - Returns legacy `slurm.ParseResult`
  - No `Detect()` method
  - No `Validate()` method
  - Priority and Array directives parsed but not mapped (TODO comments)

### LSF Parser (`pkg/parser/lsf.go`)
- **Lines:** 252 lines
- **Function:** `ParseLSF(scriptPath string) (*slurm.ParseResult, error)`
- **Directive prefix:** `#BSUB`
- **Supported directives:** 13 directives with regex patterns
- **Test coverage:** Comprehensive (`lsf_test.go`, 544 lines)
- **Issues:**
  - Takes file path, not `io.Reader`
  - Returns legacy `slurm.ParseResult`
  - No `Detect()` method
  - No `Validate()` method

### Grid Engine Parser (`pkg/parser/gridengine.go`)
- **Lines:** 318 lines
- **Function:** `ParseGridEngine(scriptPath string) (*slurm.ParseResult, error)`
- **Directive prefix:** `#$`
- **Supported directives:** 16 directives with regex patterns
- **Test coverage:** Comprehensive (`gridengine_test.go`, 729 lines)
- **Issues:**
  - Takes file path, not `io.Reader`
  - Returns legacy `slurm.ParseResult`
  - No `Detect()` method
  - No `Validate()` method
  - Priority, Array, Hold, CWD directives parsed but not fully mapped

## Directive Coverage Per Scheduler

### PBS Directive Mapping

| PBS Directive | Regex Pattern | Maps to (new JobSpec) | Status |
|--------------|---------------|----------------------|--------|
| `-N` | `#PBS\s+-N\s+(\S+)` | `JobName` | DONE |
| `-q` | `#PBS\s+-q\s+(\S+)` | `Queue` | DONE |
| `-l walltime=` | `#PBS\s+-l\s+walltime=(\S+)` | `Resources.Walltime` | DONE |
| `-l select=` | `#PBS\s+-l\s+select=(\d+)((?::\S+)*)` | `Resources.NodeCount`, `Resources.CpuCount`, `Resources.GpuCount`, `Resources.Memory` | DONE |
| `-l nodes=` | `#PBS\s+-l\s+nodes=(\d+)(?::ppn=(\d+))?(?::gpus=(\d+))?` | `Resources.NodeCount`, `Resources.CpuCount`, `Resources.GpuCount` | DONE |
| `-l mem=` | `#PBS\s+-l\s+mem=(\S+)` | `Resources.Memory` | DONE |
| `-o` | `#PBS\s+-o\s+(\S+)` | `OutputFile` | DONE |
| `-e` | `#PBS\s+-e\s+(\S+)` | `ErrorFile` | DONE |
| `-A` | `#PBS\s+-A\s+(\S+)` | `Account` | DONE |
| `-P` | `#PBS\s+-P\s+(\S+)` | `Account` | DONE (overwrites -A) |
| `-M` | `#PBS\s+-M\s+(\S+)` | `MailUser` | DONE |
| `-m` | `#PBS\s+-m\s+(\S+)` | `MailType` | DONE |
| `-p` | `#PBS\s+-p\s+(-?\d+)` | `Extensions["priority"]` | TODO in code |
| `-W depend=` | `#PBS\s+-W\s+depend=(\S+)` | `Dependencies` | DONE |
| `-J` | `#PBS\s+-J\s+(\S+)` | `ArrayIndex` | TODO in code |

**Missing/Incomplete:**
- Priority: parsed but not stored
- Array jobs: parsed but not stored

### LSF Directive Mapping

| LSF Directive | Regex Pattern | Maps to (new JobSpec) | Status |
|--------------|---------------|----------------------|--------|
| `-J` | `#BSUB\s+-J\s+(\S+)` | `JobName` | DONE |
| `-q` | `#BSUB\s+-q\s+(\S+)` | `Queue` | DONE |
| `-W` | `#BSUB\s+-W\s+(\S+)` | `Resources.Walltime` | DONE |
| `-n` | `#BSUB\s+-n\s+(\d+)` | `Resources.CpuCount` (total) | DONE |
| `-R "span[ptile=N]"` | `#BSUB\s+-R\s+"span\[(?:ptile|hosts)=(\d+)\]"` | Used to calculate `Resources.NodeCount` | DONE |
| `-M` | `#BSUB\s+-M\s+(\d+)` | `Resources.Memory` | DONE |
| `-R "rusage[mem=N]"` | `#BSUB\s+-R\s+"rusage\[mem=(\d+)\]"` | `Resources.Memory` | DONE |
| `-gpu` | `#BSUB\s+-gpu\s+"num=(\d+)(?::mode=(\w+))?"` | `Resources.GpuCount` | DONE |
| `-o` | `#BSUB\s+-o\s+(\S+)` | `OutputFile` | DONE |
| `-e` | `#BSUB\s+-e\s+(\S+)` | `ErrorFile` | DONE |
| `-P` | `#BSUB\s+-P\s+(\S+)` | `Account` | DONE |
| `-G` | `#BSUB\s+-G\s+(\S+)` | `Account` (fallback) | DONE |
| `-cwd` | `#BSUB\s+-cwd\s+(\S+)` | `WorkingDirectory` | DONE |
| `-x` | `#BSUB\s+-x` | `Extensions["exclusive"]` | DONE |
| `-w` | `#BSUB\s+-w\s+'(.+)'` | `Dependencies` | DONE |

**Missing/Incomplete:**
- None significant

### Grid Engine Directive Mapping

| SGE Directive | Regex Pattern | Maps to (new JobSpec) | Status |
|--------------|---------------|----------------------|--------|
| `-N` | `#\$\s+-N\s+(\S+)` | `JobName` | DONE |
| `-q` | `#\$\s+-q\s+(\S+)` | `Queue` | DONE |
| `-pe` | `#\$\s+-pe\s+(\S+)\s+(\d+)` | `Resources.NodeCount`, `Resources.CpuCount` (PE-dependent) | DONE |
| `-l h_rt=` | `#\$\s+-l\s+h_rt=(\S+)` | `Resources.Walltime` | DONE |
| `-l s_rt=` | `#\$\s+-l\s+s_rt=(\S+)` | `Resources.Walltime` (fallback) | DONE |
| `-l h_vmem=` | `#\$\s+-l\s+h_vmem=(\S+)` | `Resources.Memory` | DONE |
| `-l mem_free=` | `#\$\s+-l\s+mem_free=(\S+)` | `Resources.Memory` (fallback) | DONE |
| `-l gpu=` | `#\$\s+-l\s+gpu=(\d+)` | `Resources.GpuCount` | DONE |
| `-o` | `#\$\s+-o\s+(\S+)` | `OutputFile` | DONE |
| `-e` | `#\$\s+-e\s+(\S+)` | `ErrorFile` | DONE |
| `-cwd` | `#\$\s+-cwd` | `Extensions["cwd"]` | Parsed, not stored |
| `-j y` | `#\$\s+-j\s+y` | Merges stderr to stdout | DONE |
| `-M` | `#\$\s+-M\s+(\S+)` | `MailUser` | DONE |
| `-m` | `#\$\s+-m\s+(\S+)` | `MailType` (converted) | DONE |
| `-p` | `#\$\s+-p\s+(-?\d+)` | `Extensions["priority"]` | TODO in code |
| `-h` | `#\$\s+-h` | `Extensions["hold"]` | Parsed, not stored |
| `-P` | `#\$\s+-P\s+(\S+)` | `Account` | DONE |
| `-A` | `#\$\s+-A\s+(\S+)` | `Account` | DONE |
| `-t` | `#\$\s+-t\s+(\S+)` | `ArrayIndex` | TODO in code |

**Parallel Environment (PE) Handling:**
- `smp`, `shared`: Single node, multiple cores
- `mpi`, `orte`, `openmpi`, `mpich`: Distributed, 1 CPU per node (assumed)

**Missing/Incomplete:**
- Priority: parsed but not stored
- Array jobs: parsed but not stored
- Hold state: parsed but not stored

## Field Mapping: Legacy to New JobSpec

| Legacy (`slurm.JobSpec`) | New (`ir.JobSpec`) | Notes |
|--------------------------|-------------------|-------|
| `Name` | (removed) | Use `JobName` directly |
| `JobName` | `JobName` | Direct mapping |
| `Nodes` | `Resources.NodeCount` | Embedded struct |
| `GPUsPerNode` | `Resources.GpuCount` | Name change, embedded |
| `CPUsPerTask` | `Resources.CpuCount` | Name change, embedded |
| `Memory` | `Resources.Memory` | Embedded, raw string preserved |
| `TimeLimit` | `Resources.Walltime` | Name change, embedded |
| `Partition` | `Queue` | Unified name |
| `Account` | `Account` | Direct mapping |
| `QOS` | `QoS` | Direct mapping |
| `Script` | `ScriptBody` | Name change |
| `WorkDir` | `WorkingDirectory` | Name change |
| `Output` | `OutputFile` | Name change |
| `Error` | `ErrorFile` | Name change |
| `Email` | `MailUser` | Name change |
| `MailType` | `MailType` | Direct mapping |
| `Dependency` | `Dependencies` | Now a `[]string` |
| `Exclusive` | `Extensions["exclusive"]` | Moved to extensions |
| `Constraint` | `Constraints` | Name change |
| `Env` | `Environment` | Name change |
| (new) | `SourceScheduler` | Set to "pbs", "lsf", or "gridengine" |
| (new) | `Directives` | Track parsed directives with line numbers |
| (new) | `Extensions` | Scheduler-specific fields |

## Detection Patterns

### PBS Detection
```go
// Primary indicator: #PBS prefix
strings.HasPrefix(trimmed, "#PBS")

// Confidence scoring:
// - Single #PBS directive: 0.5 minimum
// - Multiple #PBS: higher confidence based on ratio
```

### LSF Detection
```go
// Primary indicator: #BSUB prefix
strings.HasPrefix(trimmed, "#BSUB")

// Confidence scoring:
// - Single #BSUB directive: 0.5 minimum
// - Multiple #BSUB: higher confidence based on ratio
```

### Grid Engine Detection
```go
// Primary indicator: #$ prefix (after trimming)
strings.HasPrefix(trimmed, "#$")

// Note: #$ is also a shell comment, so need additional validation:
// - Must contain SGE-specific patterns like -pe, -l h_rt, -q *.q

// Confidence scoring:
// - Single #$ with SGE pattern: 0.5 minimum
// - Multiple #$ with SGE patterns: higher confidence
```

## Known Issues and Gaps

### 1. Input Type Mismatch
**Problem:** Existing parsers take `string` (file path), new interface requires `io.Reader`
**Impact:** Must refactor all parsers to use `io.Reader`
**Solution:** Use `bufio.Scanner` over `io.Reader` instead of `os.Open`

### 2. Return Type Mismatch
**Problem:** Existing parsers return `*slurm.ParseResult`, new interface requires `*ir.JobSpec`
**Impact:** Must change return type and error handling
**Solution:** Return `*ir.JobSpec` directly, use `hpcerrors.ErrorList` for errors

### 3. Missing Interface Methods
**Problem:** `Detect()` and `Validate()` methods don't exist
**Impact:** Cannot register parsers with new Registry
**Solution:** Implement detection logic based on directive counting, validation based on strict mode

### 4. Priority Not Stored
**Problem:** PBS and SGE parse priority but have TODO comments
**Impact:** Priority information lost
**Solution:** Store in `Extensions["priority"]` as integer

### 5. Array Jobs Not Stored
**Problem:** PBS `-J` and SGE `-t` parsed but not stored
**Impact:** Array job information lost
**Solution:** Store in `ArrayIndex` field (already exists in new IR)

### 6. QOS Mapping Logic
**Problem:** Queue-to-QOS mapping is heuristic-based
**Impact:** May not match all site configurations
**Solution:** Keep as-is for now, make configurable in future

### 7. Variable Expansion to Slurm
**Problem:** Variable expansion converts scheduler vars to Slurm equivalents
**Impact:** May not be appropriate for all use cases
**Solution:** Keep current behavior, document that output is Slurm-normalized

### 8. Grid Engine PE Ambiguity
**Problem:** PE type determines node/CPU interpretation but names vary by site
**Impact:** May misinterpret resources for custom PE names
**Solution:** Default to distributed (1 CPU per node) for unknown PE types

## Architecture Patterns

### Recommended Package Structure

```
pkg/hpcparser/
├── ir/
│   ├── types.go           # JobSpec, Resources, Directive (DONE - Phase 1)
│   └── directive.go       # Directive tracking (DONE - Phase 1)
├── errors/
│   └── errors.go          # ParseError, ValidationError, ErrorList (DONE - Phase 1)
├── parser/
│   ├── interface.go       # Parser interface (DONE - Phase 1)
│   ├── registry.go        # Parser registry (DONE - Phase 1)
│   ├── detection.go       # Detection utilities (DONE - Phase 1)
│   └── options.go         # Functional options (DONE - Phase 1)
└── schedulers/
    ├── slurm/
    │   ├── parser.go      # Slurm implementation (DONE - Phase 1)
    │   └── types.go       # Slurm-specific types (DONE - Phase 1)
    ├── pbs/
    │   ├── parser.go      # PBS implementation (TODO)
    │   └── types.go       # PBS-specific types (TODO)
    ├── lsf/
    │   ├── parser.go      # LSF implementation (TODO)
    │   └── types.go       # LSF-specific types (TODO)
    └── gridengine/
        ├── parser.go      # Grid Engine implementation (TODO)
        └── types.go       # Grid Engine-specific types (TODO)
```

### Parser Implementation Pattern

Follow the Slurm parser from Phase 1:

```go
package pbs

import (
    "bufio"
    "io"
    "log/slog"
    "regexp"
    // ...

    hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

type pbsParser struct {
    strict bool
    logger *slog.Logger
}

type Option func(*pbsParser)

func WithStrict() Option { /* ... */ }
func WithLogger(l *slog.Logger) Option { /* ... */ }

func NewParser(opts ...Option) *pbsParser { /* ... */ }

func (p *pbsParser) Name() string { return "pbs" }

func (p *pbsParser) Parse(r io.Reader) (*ir.JobSpec, error) {
    // Initialize JobSpec with SourceScheduler = "pbs"
    // Use bufio.Scanner to read lines
    // Track line numbers for Directive tracking
    // Use existing regex patterns (adapted)
    // Map to ir.JobSpec fields
    // Set defaults in permissive mode
    // Return JobSpec with any errors
}

func (p *pbsParser) Detect(r io.Reader) (string, float64, []string, error) {
    // Read content
    // Count #PBS directives
    // Calculate confidence (0.5 min if any found)
    // Return scheduler name, confidence, reasons
}

func (p *pbsParser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
    // Check for malformed directives
    // In strict mode: check for unknown directives
    // Return validation issues
}
```

## Code Examples

### PBS Select Syntax Parsing (from existing code)

```go
// PBS Pro style: select=N:ncpus=X:mem=YYgb:ngpus=Z
if match := pbsRegex["select"].FindStringSubmatch(line); len(match) > 1 {
    nodes, _ := strconv.Atoi(match[1])
    spec.Resources.NodeCount = nodes

    resourceStr := match[2]
    if resourceStr != "" {
        if cpuMatch := pbsSelectResourcePatterns["ncpus"].FindStringSubmatch(resourceStr); len(cpuMatch) > 1 {
            cpus, _ := strconv.Atoi(cpuMatch[1])
            spec.Resources.CpuCount = cpus
        }
        if memMatch := pbsSelectResourcePatterns["mem"].FindStringSubmatch(resourceStr); len(memMatch) > 1 {
            spec.Resources.Memory = memMatch[1]
        }
        if gpuMatch := pbsSelectResourcePatterns["ngpus"].FindStringSubmatch(resourceStr); len(gpuMatch) > 1 {
            gpus, _ := strconv.Atoi(gpuMatch[1])
            spec.Resources.GpuCount = gpus
        }
    }
}
```

### LSF Span Directive (from existing code)

```go
// Span (processors per node or hosts)
if match := lsfRegex["span"].FindStringSubmatch(line); len(match) > 1 {
    ppn, _ := strconv.Atoi(match[1])
    // If we have total cores and ppn, calculate nodes
    if spec.Resources.CpuCount > 0 && ppn > 0 {
        spec.Resources.NodeCount = spec.Resources.CpuCount / ppn
        spec.Resources.CpuCount = ppn
        if spec.Resources.NodeCount == 0 {
            spec.Resources.NodeCount = 1
        }
    }
}
```

### Grid Engine PE Handling (from existing code)

```go
// Parallel environment (PE)
if match := sgeRegex["pe"].FindStringSubmatch(line); len(match) > 2 {
    peName := match[1]
    slots, _ := strconv.Atoi(match[2])

    switch strings.ToLower(peName) {
    case "smp", "shared":
        // Single node, multiple cores
        spec.Resources.NodeCount = 1
        spec.Resources.CpuCount = slots
    case "mpi", "orte", "openmpi", "mpich":
        // Distributed across nodes
        spec.Resources.NodeCount = slots
        spec.Resources.CpuCount = 1
    default:
        // Generic: assume distributed
        spec.Resources.NodeCount = slots
        spec.Resources.CpuCount = 1
    }
}
```

### Directive Tracking Pattern (from Phase 1 Slurm parser)

```go
// Track directive with line number
spec.Directives = append(spec.Directives, ir.Directive{
    Line: lineNum,
    Key: "job-name",
    Value: m[1],
    Raw: line,
    Explicit: true,
})
```

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Regex patterns for directives | New patterns | Existing patterns in `pkg/parser/*.go` | Already tested, handles edge cases |
| Time parsing | Custom parser | `parsePBSWalltime()`, `parseLSFWalltime()`, `parseSGETime()` | Handles multiple formats |
| Queue-to-QOS mapping | New heuristics | `mapPBSQueueToQOS()`, `mapLSFQueueToQOS()`, `mapSGEQueueToQOS()` | Existing conventions |
| Variable expansion | New substitution | `expandPBSVariables()`, `expandLSFVariables()`, `expandSGEVariables()` | Known variable mappings |

## Common Pitfalls

### Pitfall 1: Forgetting to Set SourceScheduler
**What goes wrong:** JobSpec doesn't indicate which scheduler parsed it
**Why it happens:** New field, easy to miss
**How to avoid:** Always set `spec.SourceScheduler = "pbs"` (or "lsf", "gridengine")
**Warning signs:** Downstream code can't determine job origin

### Pitfall 2: Missing Default Values
**What goes wrong:** Zero values cause issues downstream
**Why it happens:** Old code set defaults at end, easy to skip
**How to avoid:** Implement `setDefaults()` method, call in permissive mode
**Warning signs:** NodeCount=0, CpuCount=0 in output

### Pitfall 3: Not Tracking Directives
**What goes wrong:** Can't show source line numbers in error messages
**Why it happens:** Old code didn't track directive provenance
**How to avoid:** Always append to `spec.Directives` with line number
**Warning signs:** Missing line context in validation errors

### Pitfall 4: Grid Engine #$ Confusion
**What goes wrong:** Shell comments misdetected as SGE directives
**Why it happens:** `#$` is valid shell comment syntax
**How to avoid:** Check for SGE-specific patterns after `#$` (like `-N`, `-q`, `-pe`)
**Warning signs:** High false positive rate in detection

### Pitfall 5: Memory Format Inconsistency
**What goes wrong:** Memory values stored in incompatible formats
**Why it happens:** Different schedulers use different units (GB, MB, KB)
**How to avoid:** Store raw string in `Resources.Memory`, let consumer parse
**Warning signs:** Memory parsing errors downstream

## Open Questions

1. **Should variable expansion remain scheduler-to-Slurm?**
   - Current behavior: PBS `$PBS_JOBID` -> Slurm `${SLURM_JOB_ID}`
   - Alternative: Keep scheduler-native variables
   - Recommendation: Keep current behavior, document as "Slurm-normalized output"

2. **Should PE-to-resource mapping be configurable?**
   - Current: Hardcoded switch statement for PE types
   - Alternative: Allow custom PE mappings via options
   - Recommendation: Keep hardcoded for Phase 2, add configuration in future

3. **How to handle HTCondor parser?**
   - Exists in `pkg/parser/htcondor.go` but not in scope for Phase 2
   - Recommendation: Defer to future phase

## Sources

### Primary (HIGH confidence)
- Code review of `/Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/pbs.go`
- Code review of `/Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/lsf.go`
- Code review of `/Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/gridengine.go`
- Code review of `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/slurm/parser.go` (Phase 1 reference)
- Code review of `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/types.go`
- Code review of `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/parser/interface.go`

### Secondary (MEDIUM confidence)
- Test coverage analysis of `pkg/parser/*_test.go` files

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - Existing parsers are well-tested and functional
- Architecture: HIGH - Phase 1 established clear patterns to follow
- Pitfalls: HIGH - Known issues documented in code with TODO comments

**Research date:** 2026-02-26
**Valid until:** 30 days (stable codebase, patterns won't change)
