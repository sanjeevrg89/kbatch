# Phase 19: Script Generation - Research

**Researched:** 2026-03-13
**Domain:** HPC job script generation from JobSpec IR (reverse of parsing)
**Confidence:** HIGH

## Summary

This phase implements the reverse direction of the existing parser pipeline: converting a `JobSpec` intermediate representation back into valid, runnable HPC job scripts for all 6 supported schedulers (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler). It also adds a CLI `convert` command for one-step cross-scheduler migration.

The codebase already has a well-structured parser architecture with `Parser` interface, `Registry`, `DirectiveMapping` tables, and comprehensive `ir.JobSpec` types. The generator architecture should mirror this: a `Generator` interface, a `GeneratorRegistry`, and per-scheduler `DirectiveMapping` tables used in reverse. Each scheduler's existing `DirectiveMapping` (in `types.go`) provides the exact field-to-directive mapping needed for generation -- these tables are the single source of truth for both parsing and generation.

The key complexity areas are: (1) time format conversion between Duration and scheduler-specific formats, (2) memory unit normalization, (3) environment variable substitution using the Phase 18 `envvar.GlobalTable`, (4) output filename pattern translation (Slurm `%j` vs PBS `$PBS_JOBID`), and (5) constraint expression translation where possible. HTCondor and LoadLeveler require special output formatting (ClassAd submit files and `# @ key = value` job command files respectively).

**Primary recommendation:** Define a `Generator` interface parallel to `Parser`, implement one generator per scheduler package (e.g., `pkg/hpcparser/schedulers/slurm/generator.go`), use the existing `DirectiveMapping` tables in reverse for directive synthesis, and add the `convert` command to the existing `cmd/hpcparser/` CLI.

## Standard Stack

This phase requires no new external dependencies. Everything builds on the existing codebase.

### Core (already in codebase)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `pkg/hpcparser/ir` | internal | JobSpec, Resources, Directive, ConstraintExpr, Chunk, Placement, ResourceRequirement types | The IR is the universal exchange format |
| `pkg/hpcparser/parser` | internal | Parser interface, Registry, ParseOption patterns | Provides the architectural template for Generator |
| `pkg/hpcparser/envvar` | internal | GlobalTable, VarTable, Detect(), Classify() | Cross-reference tables for env var substitution (ENV-05) |
| `pkg/hpcparser/constraint` | internal | ParseSlurmConstraint, ParsePBSChunks, ParseLSFResourceReq | Constraint AST and structured types for reverse generation |
| `pkg/hpcparser/schedulers` | internal | All 6 scheduler parsers with DirectiveMapping tables | Mapping tables define the directive vocabulary |
| `github.com/spf13/cobra` | in go.mod | CLI command framework | Already used for `hpcparser` CLI |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `strings`, `fmt`, `strconv`, `time` | stdlib | String building, formatting, time conversion | All generators use these for directive synthesis |
| `io`, `bytes` | stdlib | Output buffering | Generators write to `io.Writer` or return `string` |
| `text/template` | stdlib | **Do NOT use** -- too much indirection for directive generation | Avoid |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `strings.Builder` per-line | `text/template` | Templates add indirection and are harder to debug for simple line-by-line output; direct string building is clearer |
| Reverse-lookup from DirectiveMapping | Hardcoded directive strings | Reusing mapping tables keeps parse and generate in sync; hardcoded strings drift |

**No new dependencies needed.**

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/
├── generator/              # Generator interface, registry, options
│   ├── interface.go        # Generator interface + GenerateOption
│   ├── registry.go         # GeneratorRegistry (mirrors parser.Registry)
│   └── options.go          # GenerateOption, GenerateConfig
├── schedulers/
│   ├── slurm/
│   │   ├── generator.go    # Slurm generator implementation
│   │   └── generator_test.go
│   ├── pbs/
│   │   ├── generator.go    # PBS generator implementation
│   │   └── generator_test.go
│   ├── lsf/
│   │   ├── generator.go    # LSF generator implementation
│   │   └── generator_test.go
│   ├── gridengine/
│   │   ├── generator.go    # Grid Engine generator implementation
│   │   └── generator_test.go
│   ├── htcondor/
│   │   ├── generator.go    # HTCondor generator implementation
│   │   └── generator_test.go
│   ├── loadleveler/
│   │   ├── generator.go    # LoadLeveler generator implementation
│   │   └── generator_test.go
│   └── register.go         # Add RegisterAllGenerators()
cmd/hpcparser/
│   └── convert.go          # CLI convert command
```

### Pattern 1: Generator Interface (parallel to Parser)
**What:** A `Generator` interface that mirrors the `Parser` interface pattern
**When to use:** Every scheduler generator implements this
**Example:**
```go
// Source: Mirrors pkg/hpcparser/parser/interface.go pattern
package generator

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"

// Generator produces HPC job scripts from a JobSpec.
type Generator interface {
    // Name returns the target scheduler name (e.g., "slurm", "pbs").
    Name() string

    // Generate produces a complete, runnable job script from the given JobSpec.
    // Returns the script content as a string. Options control strict mode,
    // provenance headers, and env var translation.
    Generate(spec *ir.JobSpec, opts ...GenerateOption) (string, error)
}

// GenerateOption is a functional option for configuring generation.
type GenerateOption func(*GenerateConfig)

// GenerateConfig holds configuration for a Generate call.
type GenerateConfig struct {
    // Strict causes generation to fail on any untranslatable field
    // instead of inserting warning comments.
    Strict bool

    // IncludeProvenance adds a header comment with source info.
    IncludeProvenance bool

    // TranslateEnvVars enables automatic env var substitution
    // in the script body using the cross-reference table.
    TranslateEnvVars bool

    // SourceScheduler identifies the original scheduler for env var translation.
    // Auto-detected from spec.SourceScheduler if empty.
    SourceScheduler string

    // SourceFile is the original file path (for provenance header).
    SourceFile string
}
```

### Pattern 2: Canonical Directive Ordering
**What:** All generators emit directives in a fixed, consistent order regardless of input order
**When to use:** Every generator follows this ordering for predictable output
**Example:**
```go
// Canonical ordering for shell-directive generators (Slurm, PBS, LSF, Grid Engine):
// 1. Job name
// 2. Queue/partition
// 3. Account
// 4. Resources: nodes, cpus, memory, GPUs
// 5. Walltime
// 6. Output file
// 7. Error file
// 8. Working directory
// 9. Mail user + mail type
// 10. Dependencies
// 11. Array index
// 12. Constraints
// 13. Extensions (scheduler-specific extras)
```

### Pattern 3: Reverse DirectiveMapping Lookup
**What:** Reuse existing DirectiveMapping tables to find the correct directive flag for each JobSpec field
**When to use:** When generating directives from JobSpec fields
**Example:**
```go
// For Slurm: look up "JobName" -> "--job-name" from slurmDirectives
// For PBS: look up "JobName" -> "-N" from pbsDirectives
// For LSF: look up "JobName" -> "-J" from lsfDirectives
//
// Build a reverse map at generator init time:
type FieldToDirective struct {
    Flag   string // e.g., "--job-name"
    Format string // e.g., "string", "int", "duration"
}

// reverseMap maps JobSpec field paths to directive info
// Built from existing DirectiveMapping slices
func buildReverseMap(directives []DirectiveMapping) map[string]FieldToDirective {
    m := make(map[string]FieldToDirective)
    for _, d := range directives {
        // Use the long-form flag (prefer --job-name over -J)
        if _, exists := m[d.JobSpecField]; !exists || len(d.SBATCHFlag) > len(m[d.JobSpecField].Flag) {
            m[d.JobSpecField] = FieldToDirective{Flag: d.SBATCHFlag, Format: d.Parser}
        }
    }
    return m
}
```

### Pattern 4: Script Body Environment Variable Substitution
**What:** Replace scheduler-specific env vars in ScriptBody using the envvar.GlobalTable cross-reference
**When to use:** When generating for a different target scheduler than the source
**Example:**
```go
// Source: pkg/hpcparser/envvar/tables.go GlobalTable
// If source is Slurm and target is PBS:
//   $SLURM_JOB_ID -> $PBS_JOBID
//   $SLURM_JOB_NAME -> $PBS_JOBNAME
//   $SLURM_SUBMIT_DIR -> $PBS_O_WORKDIR
//
// For runtime-only vars with no target equivalent:
//   $SLURM_NODEID -> $SLURM_NODEID  # WARNING: no PBS equivalent
//
// Implementation uses spec.DetectedVars (already populated by parser)
// to know exactly which vars to replace and their positions.
func translateScriptBody(body string, source, target envvar.SchedulerID) string {
    table := envvar.GlobalTable
    // For each detected var, look up its canonical name,
    // then find the target scheduler's variable name.
    // Replace in reverse order (by position) to preserve offsets.
}
```

### Pattern 5: HTCondor ClassAd Submit File Format
**What:** HTCondor does not use shell directives -- it uses ClassAd key=value submit files
**When to use:** HTCondor generator only
**Example:**
```
# Generated by hpcparser from slurm script
# Source: job.sh | Target: htcondor | Date: 2026-03-13

universe = vanilla
executable = /bin/bash
arguments = -c "echo hello; ./my_program"

request_cpus = 4
request_memory = 8G
request_gpus = 1

output = output.txt
error = error.txt
log = condor.log

should_transfer_files = YES
when_to_transfer_output = ON_EXIT

queue
```

### Pattern 6: LoadLeveler Job Command File Format
**What:** LoadLeveler uses `# @ key = value` directives with `# @ queue` as terminator
**When to use:** LoadLeveler generator only
**Example:**
```
#!/bin/bash
# Generated by hpcparser from slurm script
# @ job_name = my_job
# @ class = gpu
# @ node = 2
# @ total_tasks = 8
# @ wall_clock_limit = 01:00:00
# @ output = output.txt
# @ error = error.txt
# @ queue

echo "Hello from LoadLeveler"
```

### Anti-Patterns to Avoid
- **Generating from Directives instead of JobSpec fields:** Always generate from the normalized JobSpec fields, not from the raw Directives list. The Directives list preserves parse provenance but contains scheduler-specific syntax.
- **Hardcoding directive strings:** Use the DirectiveMapping tables. If a new directive is added to parsing, generation should pick it up automatically.
- **Assuming all fields translate:** Many fields are scheduler-specific (Chunks for PBS, ResourceReq for LSF, ConstraintExpr for Slurm). Generators must handle untranslatable fields gracefully with warning comments.
- **Modifying the JobSpec during generation:** Generators must treat JobSpec as read-only. Never mutate the input.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Env var cross-reference | Custom mapping tables | `envvar.GlobalTable` | Already has 30+ entries across 6 schedulers with canonical names and classifications |
| Constraint AST to string | Custom serializer | `ir.ConstraintExpr.String()` | Already implemented with correct Slurm syntax including precedence |
| PBS chunk serialization | Custom formatter | Reverse of `constraint.ParsePBSChunks()` | Already defines the exact format with `+` and `:` separators |
| LSF resource requirement | Custom builder | Reverse of `constraint.ParseLSFResourceReq()` | Already handles `section[contents]` format with nesting |
| Scheduler detection | New detection logic | `registry.ParseWithDetection()` | Existing detection provides source scheduler for `convert --from auto` |
| CLI arg parsing | Custom flag handling | `cobra` command framework | Already the CLI standard in this project |
| Time format parsing/validation | Regex-based validation | Parse with existing `parseTimeLimitDetailed()` then re-format | Each scheduler's time parser already handles edge cases |

**Key insight:** The parser's `DirectiveMapping` tables, `envvar.GlobalTable`, and constraint parsers contain all the domain knowledge needed for reverse generation. Building custom tables would duplicate this knowledge and drift over time.

## Common Pitfalls

### Pitfall 1: Time Format Conversion Bugs
**What goes wrong:** Duration is stored as `time.Duration` in JobSpec, but each scheduler has a different format: Slurm uses `HH:MM:SS` or `D-HH:MM:SS`, PBS uses `HH:MM:SS`, LSF uses `HH:MM` or just minutes, Grid Engine uses `HH:MM:SS`, LoadLeveler uses `HH:MM:SS`.
**Why it happens:** Edge cases with days (Slurm `D-HH:MM:SS`), seconds (LSF drops seconds unless non-zero), and integer-minutes-only formats.
**How to avoid:** Implement a `FormatDuration(d time.Duration, scheduler string) string` utility function with unit tests for boundary values: 0, 59m, 1h, 23h59m59s, 1d+, 7d+.
**Warning signs:** Round-trip tests fail on walltime comparison.

### Pitfall 2: Memory Unit Inconsistency
**What goes wrong:** `Resources.Memory` is stored as a raw string (e.g., "8G", "2048MB", "4gb"). Different schedulers expect different formats: Slurm wants `8G` or `8192M`, PBS wants `8gb` or `8192mb`, LSF wants megabytes as integer for `-M`.
**Why it happens:** No canonical memory representation in the IR -- it's a pass-through string.
**How to avoid:** Implement `ParseMemory(s string) (int64, string)` to normalize to bytes, and `FormatMemory(bytes int64, scheduler string) string` to output in the target format. Handle KB, MB, GB, TB with both upper and lower case suffixes.
**Warning signs:** Generated scripts rejected by target scheduler due to unrecognized memory format.

### Pitfall 3: Output Filename Pattern Translation
**What goes wrong:** Schedulers use different patterns in output/error filenames: Slurm `%j` (job ID), `%x` (job name), `%A` (array job ID), `%a` (array task ID); PBS uses no special patterns (uses `$PBS_JOBID` in shell); LSF uses `%J` (job ID), `%I` (array index).
**Why it happens:** These are stored as raw strings in `OutputFile`/`ErrorFile`.
**How to avoid:** Implement a pattern translation table:
- Slurm `%j` <-> PBS `^PBS_JOBID` (no direct equivalent; use literal `${PBS_JOBID}` or drop pattern)
- Slurm `%j` <-> LSF `%J`
- Slurm `%A` <-> LSF `%J` (array parent)
- Slurm `%a` <-> LSF `%I`
**Warning signs:** Generated output filenames contain source-scheduler patterns.

### Pitfall 4: HTCondor Requires Separate Executable
**What goes wrong:** HTCondor submit files need an `executable` key and `arguments`. Shell-directive schedulers embed everything in a single script. When converting a Slurm script to HTCondor, the ScriptBody needs to become the executable (usually `/bin/bash`) with the script body as arguments or a wrapper script.
**Why it happens:** Fundamental format difference between shell-script-based and submit-file-based schedulers.
**How to avoid:** For HTCondor generation, check if `Extensions.Executable` exists; if not, set `executable = /bin/bash` and write the script body to a wrapper approach, or use HTCondor's `transfer_input_files` with inline script. Document the limitation clearly.
**Warning signs:** Generated HTCondor submit files missing `executable` or `queue` directives.

### Pitfall 5: Env Var Substitution Offset Drift
**What goes wrong:** When replacing env vars in the script body, each replacement changes string length, making subsequent offset-based replacements wrong.
**Why it happens:** `DetectedVars` stores line/column positions relative to the original string.
**How to avoid:** Process replacements in reverse order (bottom-up, right-to-left) so earlier offsets remain valid. Or use regex-based replacement instead of offset-based.
**Warning signs:** Garbled script body after multiple substitutions.

### Pitfall 6: LoadLeveler Queue Terminator
**What goes wrong:** LoadLeveler job command files require `# @ queue` as a terminator after all directives. Missing this line means the job won't submit.
**Why it happens:** Easy to forget since no other scheduler has a directive terminator.
**How to avoid:** LoadLeveler generator must always emit `# @ queue` after all `# @ key = value` directives and before the script body.
**Warning signs:** LoadLeveler scripts fail to submit.

### Pitfall 7: Strict Mode Must Reject Silently-Lost Fields
**What goes wrong:** In non-strict mode, untranslatable features get warning comments. But in `--strict` mode, the generator should return an error listing all untranslatable fields.
**Why it happens:** Easy to only implement the warning-comment path and forget the strict error path.
**How to avoid:** Track all "lossy" translations in a list during generation. In strict mode, if the list is non-empty, return an error. In non-strict mode, emit comments.
**Warning signs:** `--strict` flag doesn't actually catch lossy translations.

## Code Examples

### Duration Format Conversion
```go
// Source: Derived from existing parseTimeLimitDetailed functions in each scheduler

// FormatSlurmTime converts time.Duration to Slurm format.
// Slurm accepts: MM, HH:MM:SS, D-HH:MM:SS
func FormatSlurmTime(d time.Duration) string {
    if d <= 0 {
        return "00:00:00"
    }
    totalSeconds := int(d.Seconds())
    days := totalSeconds / 86400
    remaining := totalSeconds % 86400
    hours := remaining / 3600
    remaining = remaining % 3600
    minutes := remaining / 60
    seconds := remaining % 60

    if days > 0 {
        return fmt.Sprintf("%d-%02d:%02d:%02d", days, hours, minutes, seconds)
    }
    return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

// FormatPBSTime converts time.Duration to PBS format (HH:MM:SS).
func FormatPBSTime(d time.Duration) string {
    if d <= 0 {
        return "00:00:00"
    }
    totalSeconds := int(d.Seconds())
    hours := totalSeconds / 3600
    remaining := totalSeconds % 3600
    minutes := remaining / 60
    seconds := remaining % 60
    return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

// FormatLSFTime converts time.Duration to LSF -W format.
// LSF accepts: minutes (int) or HH:MM
func FormatLSFTime(d time.Duration) string {
    if d <= 0 {
        return "0"
    }
    totalMinutes := int(d.Minutes())
    hours := totalMinutes / 60
    minutes := totalMinutes % 60
    if hours > 0 {
        return fmt.Sprintf("%d:%02d", hours, minutes)
    }
    return fmt.Sprintf("%d", totalMinutes)
}

// FormatGridEngineTime converts time.Duration to Grid Engine format (HH:MM:SS).
func FormatGridEngineTime(d time.Duration) string {
    // Same as PBS format
    return FormatPBSTime(d)
}

// FormatLoadLevelerTime converts time.Duration to LoadLeveler format (HH:MM:SS).
func FormatLoadLevelerTime(d time.Duration) string {
    // Same as PBS format
    return FormatPBSTime(d)
}
```

### Slurm Generator Skeleton
```go
// Source: Based on codebase patterns in pkg/hpcparser/schedulers/slurm/
package slurm

import (
    "fmt"
    "strings"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
)

type slurmGenerator struct{}

func NewGenerator() generator.Generator {
    return &slurmGenerator{}
}

func (g *slurmGenerator) Name() string { return "slurm" }

func (g *slurmGenerator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
    cfg := generator.ApplyOptions(opts...)
    var b strings.Builder
    var warnings []string

    // Shebang
    b.WriteString("#!/bin/bash\n")

    // Provenance header
    if cfg.IncludeProvenance {
        b.WriteString(fmt.Sprintf("# Generated by hpcparser from %s script\n", spec.SourceScheduler))
        if cfg.SourceFile != "" {
            b.WriteString(fmt.Sprintf("# Source: %s\n", cfg.SourceFile))
        }
        b.WriteString(fmt.Sprintf("# Target: slurm\n"))
    }

    // Canonical directive ordering
    if spec.JobName != "" {
        b.WriteString(fmt.Sprintf("#SBATCH --job-name=%s\n", spec.JobName))
    }
    if spec.Queue != "" {
        b.WriteString(fmt.Sprintf("#SBATCH --partition=%s\n", spec.Queue))
    }
    if spec.Account != "" {
        b.WriteString(fmt.Sprintf("#SBATCH --account=%s\n", spec.Account))
    }
    // ... resources, time, output files, etc.

    // Script body with env var substitution
    body := spec.ScriptBody
    if cfg.TranslateEnvVars && spec.SourceScheduler != "slurm" {
        body, warnings = translateEnvVars(body, spec, "slurm")
    }

    if len(warnings) > 0 {
        if cfg.Strict {
            return "", fmt.Errorf("lossy translation: %s", strings.Join(warnings, "; "))
        }
        for _, w := range warnings {
            b.WriteString(fmt.Sprintf("# WARNING: %s\n", w))
        }
    }

    b.WriteString("\n")
    b.WriteString(body)
    b.WriteString("\n")

    return b.String(), nil
}
```

### CLI Convert Command
```go
// Source: Based on cmd/hpcparser/parse.go patterns
package main

import (
    "fmt"
    "io"
    "os"
    "strings"
    "github.com/spf13/cobra"
)

var convertTo string
var convertFrom string
var convertOutput string
var convertStrict bool

var convertCmd = &cobra.Command{
    Use:   "convert [file]",
    Short: "Convert a job script between schedulers",
    Long: `Convert an HPC job script from one scheduler format to another.

Examples:
  hpcparser convert --to pbs job.sh              # Slurm->PBS (auto-detect source)
  hpcparser convert --from slurm --to lsf job.sh # Explicit source
  hpcparser convert --to pbs < job.sh --from slurm  # From stdin
  hpcparser convert --to pbs job.sh --strict     # Fail on lossy translation
  hpcparser convert --to pbs job.sh -o job.pbs   # Write to file`,
    Args: cobra.MaximumNArgs(1),
    RunE: runConvert,
}

func init() {
    convertCmd.Flags().StringVar(&convertTo, "to", "", "Target scheduler (required)")
    convertCmd.Flags().StringVar(&convertFrom, "from", "", "Source scheduler (auto-detected if omitted)")
    convertCmd.Flags().StringVarP(&convertOutput, "output", "o", "", "Output file (default: stdout)")
    convertCmd.Flags().BoolVar(&convertStrict, "strict", false, "Fail on any lossy translation")
    convertCmd.MarkFlagRequired("to")
}
```

### Environment Variable Substitution
```go
// Source: Built on pkg/hpcparser/envvar/tables.go GlobalTable

func translateEnvVars(body string, spec *ir.JobSpec, targetScheduler string) (string, []string) {
    var warnings []string
    table := envvar.GlobalTable
    sourceID := envvar.SchedulerID(spec.SourceScheduler)
    targetID := envvar.SchedulerID(targetScheduler)

    // Use DetectedVars from the parsed spec -- already has positions and canonical names
    // Process in reverse order to maintain offset validity
    type replacement struct {
        line, col int
        oldVar    string
        newVar    string
    }
    var replacements []replacement

    for _, dv := range spec.DetectedVars {
        if dv.Canonical == "" {
            // Unknown variable -- can't translate
            warnings = append(warnings, fmt.Sprintf("%s has no known equivalent", dv.Name))
            continue
        }
        entry, ok := table.LookupCanonical(dv.Canonical)
        if !ok {
            continue
        }
        targetName, exists := entry.Names[targetID]
        if !exists || targetName == "" {
            warnings = append(warnings, fmt.Sprintf("%s (%s) has no %s equivalent",
                dv.Name, dv.Canonical, targetScheduler))
            continue
        }
        if targetName != dv.Name {
            replacements = append(replacements, replacement{
                line: dv.Line, col: dv.Column,
                oldVar: dv.Name, newVar: targetName,
            })
        }
    }

    // Apply replacements using simple string replacement (safe for non-overlapping vars)
    result := body
    for i := len(replacements) - 1; i >= 0; i-- {
        r := replacements[i]
        // Replace both $VAR and ${VAR} forms
        result = strings.ReplaceAll(result, "${"+r.oldVar+"}", "${"+r.newVar+"}")
        result = strings.ReplaceAll(result, "$"+r.oldVar, "$"+r.newVar)
    }

    return result, warnings
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Parse-only pipeline | Bidirectional parse + generate | Phase 19 (new) | Enables cross-scheduler migration |
| Manual script rewriting | CLI `convert` command | Phase 19 (new) | One-command migration |
| No env var translation | Auto-translate via cross-reference table | Phase 18 tables + Phase 19 generation | Script body works on target scheduler |

**Key architectural decision:** The Generator interface is separate from Parser (not a modification). This follows the v2.0 constraint: "new capabilities use new interfaces."

## Scheduler-Specific Format Reference

### Time Format Summary
| Scheduler | Format | Example (1d 2h 30m) | Notes |
|-----------|--------|---------------------|-------|
| Slurm | `D-HH:MM:SS` or `HH:MM:SS` | `1-02:30:00` | Days use `-` separator |
| PBS | `HH:MM:SS` | `26:30:00` | No day separator, hours can exceed 24 |
| LSF | `HH:MM` or minutes | `26:30` or `1590` | Drops seconds; `-W` flag |
| Grid Engine | `HH:MM:SS` | `26:30:00` | Same as PBS |
| HTCondor | N/A | N/A | Uses `periodic_hold` expressions instead |
| LoadLeveler | `HH:MM:SS` | `26:30:00` | Same as PBS |

### Memory Format Summary
| Scheduler | Directive | Format | Example (8GB) |
|-----------|-----------|--------|---------------|
| Slurm | `--mem` | `NG` or `NM` | `8G` or `8192M` |
| PBS | `-l mem=` | `Ngb` or `Nmb` | `8gb` |
| LSF | `-M` | megabytes (integer) | `8192` |
| Grid Engine | `-l h_vmem=` | `NG` or `NM` | `8G` |
| HTCondor | `request_memory` | `N MB` or `N GB` | `8 GB` or `8192` (MB default) |
| LoadLeveler | N/A (via resources) | varies | N/A |

### Directive Prefix Summary
| Scheduler | Prefix | Separator | Example |
|-----------|--------|-----------|---------|
| Slurm | `#SBATCH` | space then `--flag=value` | `#SBATCH --job-name=test` |
| PBS | `#PBS` | space then `-flag value` | `#PBS -N test` |
| LSF | `#BSUB` | space then `-flag value` | `#BSUB -J test` |
| Grid Engine | `#$` | space then `-flag value` | `#$ -N test` |
| HTCondor | N/A | `key = value` (no `#`) | `request_cpus = 4` |
| LoadLeveler | `# @` | space then `key = value` | `# @ job_name = test` |

### Output Filename Pattern Translation
| Concept | Slurm | PBS | LSF | Grid Engine |
|---------|-------|-----|-----|-------------|
| Job ID | `%j` | N/A (use `$PBS_JOBID`) | `%J` | `$JOB_ID` |
| Job name | `%x` | N/A | N/A | `$JOB_NAME` |
| Array job ID | `%A` | N/A | `%J` | `$JOB_ID` |
| Array task ID | `%a` | N/A | `%I` | `$SGE_TASK_ID` |

## Open Questions

1. **Memory normalization strategy**
   - What we know: Memory is stored as a raw string in `Resources.Memory` (e.g., "8G", "2048MB")
   - What's unclear: Should we normalize to a canonical unit in the IR or keep the raw string and convert at generation time?
   - Recommendation: Convert at generation time. Parse the raw string into bytes, then format for the target scheduler. This avoids changing the IR (which would be a breaking change).

2. **HTCondor script body handling**
   - What we know: HTCondor submit files need `executable` and `arguments` keys, not inline shell script
   - What's unclear: Best approach when converting a complex multi-line shell script to HTCondor
   - Recommendation: Use `executable = /bin/bash` with the script body written as a transfer file, or encode as a single-line `arguments = -c "..."` for simple scripts. For complex scripts with newlines/quotes, recommend writing to a separate `.sh` file and using `transfer_input_files`.

3. **Cross-scheduler constraint translation fidelity**
   - What we know: Slurm constraints (`--constraint='gpu&a100'`) have a parsed AST. PBS and LSF have different constraint models.
   - What's unclear: How much constraint translation is feasible vs. always lossy
   - Recommendation: For simple AND-only constraints (`FlatFeatures()` returns true), translate to PBS `-l` custom resources or Grid Engine `-l` resource lists. For complex OR/MatchOr expressions, emit a warning comment and preserve the raw string as a comment. This satisfies GEN-08 ("where possible").

4. **Round-trip correctness tolerance**
   - What we know: CONTEXT.md says "semantically equivalent JobSpec" with formatting/ordering differences acceptable
   - What's unclear: Exact comparison function for "semantically equivalent"
   - Recommendation: Define `JobSpecEqual(a, b *ir.JobSpec) bool` that compares critical fields listed in CONTEXT.md (JobName, Queue, WallTime, Resources, OutputFile, ErrorFile, Environment, ScriptBody) with tolerance for formatting differences (e.g., "8G" == "8192M" for memory, "01:00:00" == "60" for time).

## Sources

### Primary (HIGH confidence)
- `pkg/hpcparser/ir/types.go` - JobSpec, Resources, DetectedVar type definitions
- `pkg/hpcparser/parser/interface.go` - Parser and DetailedParser interfaces (template for Generator)
- `pkg/hpcparser/parser/registry.go` - Registry pattern (template for GeneratorRegistry)
- `pkg/hpcparser/envvar/tables.go` - GlobalTable with 30+ env var cross-references across 6 schedulers
- `pkg/hpcparser/envvar/detect.go` - Detect() function and env var patterns
- `pkg/hpcparser/schedulers/slurm/types.go` - slurmDirectives mapping table (22 directives)
- `pkg/hpcparser/schedulers/pbs/types.go` - pbsDirectives mapping table (13 directives)
- `pkg/hpcparser/schedulers/lsf/types.go` - lsfDirectives mapping table (16 directives)
- `pkg/hpcparser/schedulers/gridengine/types.go` - gridengineDirectives mapping table (13 directives)
- `pkg/hpcparser/schedulers/htcondor/types.go` - htcondorDirectives mapping table (25 directives)
- `pkg/hpcparser/schedulers/loadleveler/types.go` - loadlevelerDirectives mapping table (15 directives)
- `pkg/hpcparser/constraint/slurm.go` - ConstraintExpr AST and parser
- `pkg/hpcparser/constraint/pbs.go` - PBS chunk and placement parsing
- `pkg/hpcparser/constraint/lsf.go` - LSF resource requirement parsing
- `cmd/hpcparser/main.go` - CLI structure with cobra (where convert command goes)
- `cmd/hpcparser/parse.go` - CLI parse command patterns (template for convert command)

### Secondary (MEDIUM confidence)
- Slurm documentation: `#SBATCH` directive format, `%j`/`%x`/`%A`/`%a` filename patterns, `D-HH:MM:SS` time format
- PBS Pro documentation: `#PBS -l` resource syntax, walltime format
- LSF documentation: `#BSUB -W` minutes/`HH:MM` format, `-M` memory in MB
- Grid Engine documentation: `#$ -l h_rt=` time format, `#$ -l h_vmem=` memory format

### Tertiary (LOW confidence)
- HTCondor script body handling approach (executable vs. inline) -- needs validation with real HTCondor clusters
- LoadLeveler formatting specifics -- fewer online resources available, validated against codebase parser

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - All code is internal to the codebase, no new dependencies needed
- Architecture: HIGH - Generator interface mirrors the well-established Parser interface pattern; all DirectiveMapping tables are inspected
- Pitfalls: HIGH - Time/memory format differences verified by reading all 6 scheduler parsers; env var table cross-referenced
- Code examples: HIGH - Based directly on codebase patterns (parser interface, cobra CLI, envvar tables)
- Scheduler format specifics: MEDIUM - Verified against parser implementations but not against live scheduler documentation for every edge case

**Research date:** 2026-03-13
**Valid until:** 2026-04-13 (stable domain -- HPC scheduler formats don't change frequently)
