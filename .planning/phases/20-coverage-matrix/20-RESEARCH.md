# Phase 20: Coverage Matrix - Research

**Researched:** 2026-03-14
**Domain:** Go codebase introspection, CLI reporting, cross-scheduler equivalence
**Confidence:** HIGH

## Summary

This phase adds programmatic directive coverage reporting and cross-scheduler equivalence to the hpcparser tool. The research focused entirely on the existing codebase to understand the directive mapping tables, registry patterns, CLI subcommand patterns, test file patterns, and IR/JobSpec field paths -- everything needed to plan this phase.

The key insight is that each scheduler already has a static `[]DirectiveMapping` table in its `types.go` file. These tables map scheduler-specific flags (e.g., `--nodes`, `-N`, `-q`) to `JobSpecField` paths (e.g., `Resources.NodeCount`, `Queue`). The coverage system can derive equivalence from shared field paths with zero duplication. The existing `envvar` CLI subcommand with nested commands (`lookup`, `list`) provides the exact pattern for the `coverage` / `coverage matrix` CLI structure.

**Primary recommendation:** Build a `CoverageReporter` interface + registry in a new `pkg/hpcparser/coverage/` package that reads each parser's `DirectiveCoverage` table (a new static slice alongside the existing `DirectiveMapping` slice), derives cross-scheduler equivalence from shared `JobSpecField` paths, and exposes the data through a new `hpcparser coverage` CLI subcommand following the `envvar` pattern.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `github.com/spf13/cobra` | already in go.mod | CLI subcommand structure | Already used for all hpcparser commands |
| `golang.org/x/term` | already in go.mod | TTY detection for colored output | Already used in parse command |
| `encoding/json` | stdlib | JSON output format | Already used throughout CLI |
| `text/tabwriter` | stdlib | Aligned markdown-style table output | Already used in envvar_cmd.go |
| `github.com/stretchr/testify` | already in go.mod | Test assertions | Already used in all test files |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `fmt` | stdlib | Markdown table formatting | For markdown output mode |
| `sort` | stdlib | Sorting scheduler names, concepts | Consistent output ordering |
| `strings` | stdlib | Directive string matching in test files | For grep-based test coverage detection |
| `os` | stdlib | Reading test files for coverage verification | Test coverage scanning |
| `path/filepath` | stdlib | Walking test directories | Finding *_test.go files |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Manual markdown tables | `github.com/olekukonenko/tablewriter` | Extra dependency for no real gain; tabwriter + fmt suffice |
| Reflection to extract field paths | Static tables | Static tables are explicit, auditable, match CONTEXT.md decision |

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/coverage/
    types.go          # DirectiveCoverage, CoverageStatus, EquivalenceMatrix types
    reporter.go       # CoverageReporter interface + registry-like aggregation
    reporter_test.go  # Unit tests for reporter logic
    equivalence.go    # Cross-scheduler equivalence matrix derivation
    equivalence_test.go
    testcoverage.go   # Grep-based test coverage detection
    testcoverage_test.go
    format.go         # Markdown and JSON formatters
    format_test.go

cmd/hpcparser/
    coverage_cmd.go   # `hpcparser coverage` and `hpcparser coverage matrix` subcommands

pkg/hpcparser/schedulers/slurm/
    coverage.go       # Static []DirectiveCoverage table for Slurm (new file)
pkg/hpcparser/schedulers/pbs/
    coverage.go       # Static []DirectiveCoverage table for PBS (new file)
... (same for lsf, gridengine, htcondor, loadleveler)
```

### Pattern 1: Static DirectiveCoverage Table Per Parser
**What:** Each scheduler gets a new `coverage.go` file with a `[]DirectiveCoverage` table declared as a package-level variable. This parallels the existing `[]DirectiveMapping` tables in `types.go`.
**When to use:** Always. This is the CONTEXT.md-mandated approach.
**Example:**
```go
// pkg/hpcparser/schedulers/slurm/coverage.go
package slurm

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

// SlurmCoverage is the static coverage table for Slurm directives.
// Each entry corresponds to a directive the Slurm scheduler supports.
var SlurmCoverage = []coverage.DirectiveCoverage{
    {
        Directive:    "--nodes",
        Aliases:      []string{"-N"},
        Status:       coverage.Supported,
        JobSpecField: "Resources.NodeCount",
    },
    {
        Directive:    "--cpus-per-task",
        Aliases:      []string{"-c"},
        Status:       coverage.Supported,
        JobSpecField: "Resources.CpuCount",
    },
    {
        Directive:    "--mem-per-cpu",
        Aliases:      []string{},
        Status:       coverage.Unsupported,
        JobSpecField: "",
        Notes:        "Slurm supports per-CPU memory; parser only handles --mem",
    },
    // ... etc
}
```

### Pattern 2: Registry-Style Aggregation (Following Generator/Parser Registry)
**What:** A `CoverageRegistry` that collects `DirectiveCoverage` tables from all schedulers, following the exact same pattern as `parser.Registry` and `generator.GeneratorRegistry`.
**When to use:** For the aggregation layer that builds the cross-scheduler matrix.
**Example:**
```go
// pkg/hpcparser/coverage/reporter.go
package coverage

type CoverageReporter interface {
    Name() string
    Directives() []DirectiveCoverage
}

type Registry struct {
    reporters map[string]CoverageReporter
}

func NewRegistry() *Registry { ... }
func (r *Registry) Register(name string, cr CoverageReporter) { ... }
func (r *Registry) List() []string { ... }
```

### Pattern 3: CLI Subcommand with Nested Commands (Following envvar Pattern)
**What:** `hpcparser coverage` as a parent command with `matrix` as a subcommand, following exactly how `hpcparser envvar` has `lookup` and `list` subcommands.
**When to use:** For the CLI layer.
**Example:**
```go
// cmd/hpcparser/coverage_cmd.go
var coverageCmd = &cobra.Command{
    Use:   "coverage",
    Short: "Directive coverage reporting",
    RunE:  runCoverage, // default: per-scheduler table
}

var coverageMatrixCmd = &cobra.Command{
    Use:   "matrix",
    Short: "Cross-scheduler equivalence matrix",
    RunE:  runCoverageMatrix,
}

func init() {
    coverageCmd.Flags().StringVar(&covScheduler, "scheduler", "", "Filter to one scheduler")
    coverageCmd.Flags().StringVar(&covStatus, "status", "", "Filter by status (supported,partial,unsupported,ignored)")
    coverageCmd.Flags().StringVar(&covConcept, "concept", "", "Filter by concept/field")
    coverageCmd.Flags().StringVarP(&covFormat, "format", "f", "markdown", "Output format (markdown, json)")
    coverageCmd.Flags().BoolVar(&covVerify, "verify", false, "CI gate: exit non-zero if test gaps")

    coverageCmd.AddCommand(coverageMatrixCmd)
}
```

### Pattern 4: Equivalence Derived from Shared JobSpec Field Paths
**What:** Two directives from different schedulers are equivalent if they share the same `JobSpecField` path. The matrix is derived, never manually maintained.
**When to use:** For building the cross-scheduler equivalence matrix.
**Example:**
```go
// pkg/hpcparser/coverage/equivalence.go
func BuildEquivalenceMatrix(reg *Registry) *EquivalenceMatrix {
    // Group all directives by JobSpecField across all schedulers
    fieldMap := map[string]map[string][]DirectiveCoverage{} // field -> scheduler -> []directives
    for _, name := range reg.List() {
        for _, dc := range reg.Get(name).Directives() {
            if dc.JobSpecField == "" {
                continue
            }
            if fieldMap[dc.JobSpecField] == nil {
                fieldMap[dc.JobSpecField] = map[string][]DirectiveCoverage{}
            }
            fieldMap[dc.JobSpecField][name] = append(fieldMap[dc.JobSpecField][name], dc)
        }
    }
    // Convert to matrix structure...
}
```

### Anti-Patterns to Avoid
- **Reflection-based field discovery:** Do NOT use Go reflect to walk JobSpec struct tags. Use explicit static tables. Reflection is fragile, hard to test, and the CONTEXT.md explicitly chose static tables.
- **Modifying the Parser interface:** CONTEXT.md says "New capabilities use new interfaces (CoverageReporter), not Parser modifications." Do NOT add a `Coverage()` method to the Parser interface.
- **Manual equivalence mapping:** Do NOT create a hand-maintained cross-reference table. Derive equivalence from shared `JobSpecField` paths automatically.
- **Duplicating directive info:** The `DirectiveCoverage` table should include directives NOT in `DirectiveMapping` (unsupported ones), but for supported directives, the `JobSpecField` path should match exactly what's in `DirectiveMapping`.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Markdown table formatting | Custom string builder | `fmt.Sprintf` with `tabwriter` or `fmt.Fprintf` with padding | Already proven in envvar_cmd.go |
| JSON output | Custom serialization | `encoding/json` with struct tags | Standard Go approach, already used everywhere |
| CLI flag parsing | Manual arg parsing | `cobra` flags with `StringVar`, `BoolVar` | Already the CLI framework |
| TTY detection | Manual fd checks | `golang.org/x/term.IsTerminal()` | Already imported and used in parse.go |
| Test file scanning | Custom file walker | `filepath.WalkDir` + `strings.Contains` | stdlib, simple grep |

**Key insight:** This phase is mostly about data modeling (the `DirectiveCoverage` type), aggregation (grouping by field path), and formatting (markdown/JSON tables). There are no complex algorithms or external dependencies needed.

## Common Pitfalls

### Pitfall 1: DirectiveCoverage Tables Diverging from DirectiveMapping Tables
**What goes wrong:** The `DirectiveCoverage` tables in `coverage.go` list different directives or different `JobSpecField` paths than the `DirectiveMapping` tables in `types.go`, creating inconsistency.
**Why it happens:** Two separate files maintained independently.
**How to avoid:** Write a test that validates every entry in `DirectiveMapping` has a corresponding `DirectiveCoverage` entry with the same `JobSpecField`. This is a key verification step.
**Warning signs:** Test coverage verification shows directives as "untested" that are actually tested.

### Pitfall 2: Field Path String Mismatches
**What goes wrong:** `JobSpecField` in coverage table says `"Resources.Memory"` but the mapping table or switch/case uses `"Resources.Mem"`. Equivalence derivation silently fails.
**Why it happens:** String-based field paths are fragile. No compiler checks.
**How to avoid:** Use constants for field paths. Define a set of `const` strings in the coverage package and reference them from both `DirectiveMapping` and `DirectiveCoverage`. Or write a test that validates all field paths against the actual `ir.JobSpec` struct.
**Warning signs:** Cross-scheduler matrix has empty cells where you expect equivalence.

### Pitfall 3: Forgetting Unsupported Directives
**What goes wrong:** Coverage tables only list supported directives, defeating the purpose of coverage reporting (knowing what's NOT supported).
**Why it happens:** It's natural to only list what's implemented.
**How to avoid:** For each scheduler, research the full directive set (Slurm has ~50+ SBATCH flags, PBS has ~30 flags, etc.) and explicitly mark each one. The `unsupported` status is the whole point.
**Warning signs:** Coverage report shows 100% support for a scheduler (unlikely to be accurate).

### Pitfall 4: Grep-Based Test Detection False Positives
**What goes wrong:** A directive string appears in a test comment or variable name but the actual directive parsing is not tested.
**Why it happens:** Simple string matching is imprecise.
**How to avoid:** The grep should look for the directive string in test input data (the script strings) AND check that the corresponding field is asserted. A two-phase check: (1) directive string in test, (2) field assertion in same test function.
**Warning signs:** Test coverage shows "tested" but actually the test just mentions the string in a comment.

### Pitfall 5: Extensions Fields Causing Equivalence Confusion
**What goes wrong:** HTCondor maps many directives to `Extensions.*` fields (e.g., `Extensions.Universe`, `Extensions.LogFile`). If Slurm also has an `Extensions.Exclusive`, they might appear equivalent when they're not conceptually related.
**Why it happens:** `Extensions` is a catch-all. Two directives mapping to `Extensions.X` only mean they share a key name, not a concept.
**How to avoid:** Treat `Extensions.*` fields as scheduler-specific (unique concept per scheduler) unless they map to the exact same key. Better: use the full `Extensions.{KeyName}` path for matching, which is already how it works.

## Code Examples

### Existing DirectiveMapping Pattern (Source: codebase investigation)
```go
// From pkg/hpcparser/schedulers/slurm/types.go
// Each scheduler has this pattern. The flag name and field path are the key data.
var slurmDirectives = []DirectiveMapping{
    {SBATCHFlag: "--nodes", JobSpecField: "Resources.NodeCount", Parser: "int"},
    {SBATCHFlag: "-N", JobSpecField: "Resources.NodeCount", Parser: "int"},
    // ... 30 entries total for Slurm
}
```

### Existing Registry Pattern (Source: codebase investigation)
```go
// From pkg/hpcparser/schedulers/register.go
// This exact pattern should be followed for coverage registration.
func RegisterAll(registry *parser.Registry) {
    registry.Register("slurm", slurm.NewParser())
    registry.Register("pbs", pbs.NewParser())
    // ...
}
// New:
func RegisterAllCoverage(registry *coverage.Registry) {
    registry.Register("slurm", slurm.SlurmCoverageReporter())
    registry.Register("pbs", pbs.PBSCoverageReporter())
    // ...
}
```

### Existing CLI Nested Command Pattern (Source: cmd/hpcparser/envvar_cmd.go)
```go
// From cmd/hpcparser/envvar_cmd.go
var envvarCmd = &cobra.Command{
    Use:   "envvar",
    Short: "Environment variable cross-reference tools",
}
func init() {
    envvarCmd.AddCommand(lookupCmd)
    envvarCmd.AddCommand(listCmd)
}
// Coverage should follow this exact pattern:
// coverageCmd.AddCommand(coverageMatrixCmd)
```

### Existing Test File Pattern (Source: codebase investigation)
```go
// Tests embed directive strings directly in Go string literals:
// From pkg/hpcparser/schedulers/slurm/parser_test.go
{
    name:   "gpu count only",
    script: "#!/bin/bash\n#SBATCH --gres=gpu:2\n\necho hello",
    // ...
    assert.Equal(t, 2, spec.Resources.GpuCount, "GpuCount mismatch")
}
// The grep-based detection should scan for "#SBATCH --gres" in *_test.go
// AND verify "GpuCount" assertion appears in same test.
```

## Existing Codebase Inventory

### Directive Counts Per Scheduler (from types.go files)

| Scheduler | DirectiveMapping Entries | Unique JobSpec Fields | Notes |
|-----------|--------------------------|----------------------|-------|
| Slurm | 30 (15 long + 15 short aliases) | 17 unique fields | Most complete; includes Extensions |
| PBS | 13 | 11 unique fields | Resource directives use `-l key=` prefix |
| LSF | 16 | 13 unique fields | Includes `-gpu`, `-cwd` |
| Grid Engine | 13 | 10 unique fields | `-pe` and `-l` are compound |
| HTCondor | 25 | 20 unique fields | Most Extensions fields (13) |
| LoadLeveler | 15 | 13 unique fields | Includes `network.MPI` |

### All JobSpec Field Paths (from IR types.go + parser switch/cases)

**Top-level fields:**
- `JobName`
- `Queue`
- `Account`
- `QoS`
- `OutputFile`
- `ErrorFile`
- `WorkingDirectory`
- `MailUser`
- `MailType`
- `Dependencies`
- `Constraints`
- `ConstraintExpr` (derived from Constraints, Slurm-only)
- `ArrayIndex`
- `ScriptBody` (not directive-mapped)
- `Environment`

**Resources sub-fields:**
- `Resources.NodeCount`
- `Resources.CpuCount`
- `Resources.Memory`
- `Resources.GpuCount`
- `Resources.GpuType` (set as side effect of GpuCount parsing)
- `Resources.Walltime`
- `Resources.TasksPerNode`

**Extensions fields (scheduler-specific):**
- `Extensions.Exclusive` (Slurm, LSF)
- `Extensions.Requeue` (Slurm)
- `Extensions.BeginTime` (Slurm)
- `Extensions.Priority` (PBS, HTCondor)
- `Extensions.Executable` (HTCondor)
- `Extensions.Arguments` (HTCondor)
- `Extensions.Universe` (HTCondor)
- `Extensions.RequestDisk` (HTCondor)
- `Extensions.LogFile` (HTCondor)
- `Extensions.Rank` (HTCondor)
- `Extensions.ShouldTransferFiles` (HTCondor)
- `Extensions.WhenToTransferOutput` (HTCondor)
- `Extensions.TransferInputFiles` (HTCondor)
- `Extensions.TransferOutputFiles` (HTCondor)
- `Extensions.TransferOutputRemaps` (HTCondor)
- `Extensions.PeriodicHold` (HTCondor)
- `Extensions.PeriodicRelease` (HTCondor)
- `Extensions.PeriodicRemove` (HTCondor)
- `Extensions.MaxRetries` (HTCondor)
- `Extensions.ContainerImage` (HTCondor)
- `Extensions.JobType` (LoadLeveler)
- `Extensions.Network` (LoadLeveler)

**PBS-specific IR fields:**
- `Chunks` (PBS heterogeneous chunks)
- `Placement` (PBS place= directive)

**LSF-specific IR fields:**
- `ResourceReq` (LSF -R resource requirement)

### Test File Locations

| Scheduler | Test Files | Testdata Files |
|-----------|-----------|----------------|
| Slurm | `pkg/hpcparser/schedulers/slurm/parser_test.go` | `testdata/slurm/001-012.sh` (12 files) |
| PBS | `pkg/hpcparser/schedulers/pbs/parser_test.go` | `testdata/pbs/001-010.sh` (10 files) |
| LSF | `pkg/hpcparser/schedulers/lsf/parser_test.go` | `testdata/lsf/001-010.sh` (10 files) |
| Grid Engine | `pkg/hpcparser/schedulers/gridengine/parser_test.go` | `testdata/gridengine/001-010.sh` (10 files) |
| HTCondor | `pkg/hpcparser/schedulers/htcondor/parser_test.go` | `testdata/htcondor/001-010.sub` (10 files) |
| LoadLeveler | `pkg/hpcparser/schedulers/loadleveler/parser_test.go` | `testdata/loadleveler/001-010.sh` (10 files) |

Tests use two patterns:
1. **Inline scripts:** Go string literals with directive strings embedded directly in `_test.go` files
2. **Testdata files:** External `.sh`/`.sub` files loaded via `os.Open("../../../../testdata/...")`

Both patterns need to be scanned for grep-based test coverage detection.

### Cross-Scheduler Concept Estimation

Based on shared JobSpec field paths, the estimated concept count:

| Concept | Field Path | Schedulers with Support |
|---------|-----------|------------------------|
| Job Name | `JobName` | All 6 |
| Queue/Partition | `Queue` | All 6 |
| Account | `Account` | All 6 |
| QoS | `QoS` | Slurm only |
| Node Count | `Resources.NodeCount` | Slurm, PBS, LoadLeveler |
| CPU Count | `Resources.CpuCount` | Slurm, LSF, HTCondor, LoadLeveler |
| Memory | `Resources.Memory` | Slurm, PBS, LSF, HTCondor |
| GPU Count | `Resources.GpuCount` | Slurm, LSF, HTCondor |
| Walltime | `Resources.Walltime` | Slurm, PBS, LSF, LoadLeveler |
| Tasks Per Node | `Resources.TasksPerNode` | LoadLeveler |
| Output File | `OutputFile` | All 6 |
| Error File | `ErrorFile` | All 6 |
| Working Directory | `WorkingDirectory` | Slurm, LSF, GridEngine, HTCondor, LoadLeveler |
| Mail User | `MailUser` | All 6 |
| Mail Type | `MailType` | All 6 |
| Dependencies | `Dependencies` | Slurm, PBS, LSF, GridEngine, LoadLeveler |
| Constraints | `Constraints` | Slurm, LSF, HTCondor, LoadLeveler |
| Array Jobs | `ArrayIndex` | Slurm, PBS, GridEngine |
| Environment | `Environment` | HTCondor |
| Exclusive | `Extensions.Exclusive` | Slurm, LSF |
| Priority | `Extensions.Priority` | PBS, HTCondor |

This yields ~21 shared concepts from the existing data. With unsupported directives added (e.g., `--mem-per-cpu`, `--ntasks`, PBS `-l place=`, etc.), expect 40-50 total concepts as estimated in CONTEXT.md.

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| No coverage reporting | Phase 20 adds it | This phase | First-ever coverage visibility |
| Parser interface for all extensions | New interfaces (Generator, CoverageReporter) | Phase decision | CoverageReporter is a new interface, not a Parser method |

**Key codebase patterns to preserve:**
- `omitempty` JSON tags on all new IR types (per prior decision)
- Thread-safe registry with `sync.RWMutex` (matches parser/generator registries)
- Cobra subcommand pattern with `init()` for flag registration
- `--format` flag for output mode switching
- `tabwriter` for aligned human-readable output
- TTY detection via `golang.org/x/term` for colored output

## Open Questions

1. **How complete are the "unsupported" directive lists?**
   - What we know: Each scheduler has many more directives than what's in the current `DirectiveMapping` tables. Slurm's `sbatch` man page has 50+ flags; PBS has 30+.
   - What's unclear: Exactly which unsupported directives should be listed. Do we include every single Slurm flag, or just the commonly used ones?
   - Recommendation: Start with well-known directives that users are likely to use (30-50 per scheduler). Mark this as iterative -- the table can grow over time. Document the source (man page section) for each.

2. **Grep-based test detection precision**
   - What we know: Tests use two patterns -- inline scripts and testdata files. Both need scanning.
   - What's unclear: How to reliably detect that a field is ASSERTED (not just parsed) in a test. The CONTEXT.md says "Tested means directive string appears in test AND the mapped JobSpec field is asserted."
   - Recommendation: Two-phase grep: (1) find `*_test.go` files containing the directive string, (2) in the same file, check for the field name (e.g., `GpuCount`, `Memory`) in an `assert` or `require` call. This is heuristic but practical.

3. **Grid Engine and PBS compound directives**
   - What we know: Grid Engine `-l` and PBS `-l` are compound directives that parse into multiple fields (walltime, memory, nodes, etc.). They appear as single entries in `DirectiveMapping` with Parser="resource_list".
   - What's unclear: Should the coverage table list `-l walltime=`, `-l mem=`, etc. as separate entries, or list `-l` as one entry?
   - Recommendation: List them as separate concepts (e.g., PBS `-l walltime=`, PBS `-l mem=`, PBS `-l select=`) since they map to different `JobSpecField` paths. This matches how `pbsDirectives` already splits them.

## Sources

### Primary (HIGH confidence)
- Codebase investigation: `pkg/hpcparser/schedulers/*/types.go` -- all 6 DirectiveMapping tables read
- Codebase investigation: `pkg/hpcparser/ir/types.go` -- full JobSpec struct with all fields
- Codebase investigation: `pkg/hpcparser/ir/parseresult.go` -- ParseCoverage, ParseResult types
- Codebase investigation: `pkg/hpcparser/parser/registry.go` -- Registry pattern
- Codebase investigation: `pkg/hpcparser/generator/registry.go` -- GeneratorRegistry pattern
- Codebase investigation: `pkg/hpcparser/schedulers/register.go` -- RegisterAll pattern
- Codebase investigation: `cmd/hpcparser/envvar_cmd.go` -- nested CLI subcommand pattern
- Codebase investigation: `cmd/hpcparser/main.go` -- root command and registry init
- Codebase investigation: `cmd/hpcparser/parse.go` -- format flags, TTY detection pattern
- Codebase investigation: `pkg/hpcparser/schedulers/slurm/parser.go` -- applyMappingDetailed switch/case

### Secondary (MEDIUM confidence)
- None needed -- all research is codebase-internal

### Tertiary (LOW confidence)
- None

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH -- all libraries already in go.mod, no new dependencies
- Architecture: HIGH -- follows exact patterns already in codebase (registry, CLI subcommands)
- Pitfalls: HIGH -- derived from direct codebase observation of real patterns
- Codebase inventory: HIGH -- all files read directly

**Research date:** 2026-03-14
**Valid until:** 2026-04-14 (stable; codebase patterns unlikely to change)
