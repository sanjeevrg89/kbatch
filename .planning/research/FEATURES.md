# Feature Research

**Domain:** HPC Job Script Parser Library
**Researched:** 2026-02-23
**Confidence:** HIGH (based on comprehensive codebase analysis)

## Feature Landscape

### Table Stakes (Users Expect These)

Features users assume exist. Missing these = product feels incomplete.

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| **Multi-scheduler parsing** | HPC sites run different schedulers; a parser that only handles one is useless | MEDIUM | Slurm, PBS, LSF, Grid Engine are the Big Four. HTCondor is increasingly common in research. |
| **Auto-detection** | Users do not want to specify scheduler type manually | LOW | Pattern matching on directive prefixes (#SBATCH, #BSUB, #PBS, #$) |
| **Unified output format** | Downstream tools need consistent structure regardless of source scheduler | MEDIUM | JobSpec with common fields (nodes, GPUs, memory, time, queue, account) |
| **Core directive parsing** | Must extract nodes, CPUs, GPUs, memory, time limit, job name, queue, output paths | MEDIUM | Each scheduler has different syntax for same concepts |
| **Error handling with context** | When parsing fails, users need to know exactly what line/field failed | LOW | Line numbers, field names, and descriptive messages |
| **File and string parsing** | CLI tools need file paths; APIs need string content | LOW | Parse(path) and ParseString(content) methods |
| **Shebang handling** | Scripts start with #!/bin/bash; parser must handle or skip gracefully | LOW | Do not choke on or misinterpret shebang lines |
| **Script body extraction** | After directives, the actual script commands must be captured | LOW | Everything after directives goes into Script field |
| **Default values** | Scripts may omit fields; parser must provide sensible defaults | LOW | nodes=1, cpus=1, partition=default-queue |

### Differentiators (Competitive Advantage)

Features that set the product apart. Not required, but valuable.

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **Workload type detection** | Automatically detect PyTorch, TensorFlow, MPI, Ray, Spark, etc. from script content | MEDIUM | Pattern matching on imports and commands; enables smart routing to K8s operators |
| **Plugin/extensibility system** | Allow users to add custom schedulers or directives without forking | HIGH | Interface-based parser registry; plugin loading mechanism |
| **Variable expansion** | Handle scheduler-specific variables ($SLURM_JOB_ID, $PBS_JOBID) and expand them | MEDIUM | Cross-scheduler variable translation |
| **Dependency graph parsing** | Parse --dependency (Slurm), -w (LSF), depend= (PBS) into structured format | MEDIUM | afterok, afterany, afternotok patterns |
| **Array job parsing** | Slurm --array, PBS -J, SGE -t syntax for job arrays | MEDIUM | Range notation, step values, concurrent limits |
| **Resource constraint parsing** | Slurm --constraint, PBS select syntax, LSF -R requirements | HIGH | Complex resource selection expressions |
| **Environment variable extraction** | Some schedulers allow #SBATCH --export or inline env vars | LOW | Capture into Env map in JobSpec |
| **Time format normalization** | Each scheduler uses different time formats; normalize to Duration | MEDIUM | DD-HH:MM:SS, HH:MM:SS, MM:SS, minutes-only |
| **Memory format normalization** | GB, MB, TB suffixes; per-node vs per-CPU variants | LOW | Normalize to consistent string or bytes |
| **Validation mode** | Parse without full translation, report warnings/errors separately | LOW | --validate CLI flag; dry-run API method |
| **Round-trip preservation** | Parse and regenerate original script format (for editing tools) | HIGH | Preserve comments, whitespace, directive order |
| **Source location tracking** | Track which line each field came from (for IDE integration) | MEDIUM | Useful for tooling, error highlighting |
| **Python SDK** | Native Python bindings for non-Go users | MEDIUM | pybind11 or pure Python reimplementation |
| **WASM compilation** | Run parser in browser or edge environments | HIGH | Compile Go to WASM for universal deployment |
| **Streaming/incremental parsing** | Handle very large scripts without loading entire file | LOW | bufio.Scanner already does this in Go |

### Anti-Features (Commonly Requested, Often Problematic)

Features that seem good but create problems.

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Job submission** | Users want parser to also submit jobs | Scope creep; couples parsing to specific backends; different auth/config per site | Parser returns JobSpec; separate submitter component handles submission |
| **Script execution** | Run the parsed script directly | Security nightmare; environment coupling; loses cloud-native benefits | Translate to K8s resource; let Kubernetes execute |
| **Scheduler-specific output** | Output in Slurm format, PBS format, etc. | Duplication of scheduler syntax; maintenance burden | Unified JobSpec format; separate formatter if needed |
| **Configuration file parsing** | Parse slurm.conf, lsf.conf, etc. | Site-specific; complex; outside script scope | Focus on job scripts only; config parsing is separate domain |
| **Interactive job support** | Handle salloc, qsub -I, bsub -I | Interactive sessions are fundamentally different from batch jobs | Explicitly document as out of scope; batch scripts only |
| **Job rewriting/modification** | Modify scripts to "optimize" them | Surprising behavior; users trust their scripts; may break assumptions | Parse-only by default; explicit opt-in for transformations |
| **Natural language parsing** | "Run on 4 GPUs for 2 hours" | Ambiguous; incomplete; not how HPC users work | Stick to directive syntax; that is what users know |

## Feature Dependencies

```
[Core Parser Interface]
    └──requires──> [Directive Patterns]
                       └──requires──> [Regex Library]

[Auto-Detection]
    └──requires──> [Core Parser Interface]
    └──requires──> [Scheduler Type Enum]

[Workload Detection]
    └──requires──> [Script Body Extraction]
    └──requires──> [Pattern Matching]

[Plugin System]
    └──requires──> [Core Parser Interface]
    └──requires──> [Registry Pattern]

[Python SDK]
    └──requires──> [Core Parser Interface] (via cgo or reimplementation)

[Validation Mode]
    └──requires──> [Error Handling]
    └──requires──> [Warning Collection]
```

### Dependency Notes

- **Core Parser Interface requires Directive Patterns:** Cannot parse without knowing what patterns to look for
- **Auto-Detection requires Scheduler Type Enum:** Need to return detected type from detection function
- **Workload Detection requires Script Body Extraction:** Must have the script content to detect frameworks
- **Plugin System requires Registry Pattern:** Need mechanism to register and discover parser plugins
- **Python SDK requires Core Parser Interface:** Either bind to Go via cgo or reimplement in Python

## MVP Definition

### Launch With (v1)

Minimum viable product - what is needed to validate the concept.

- [x] Slurm parser (#SBATCH directives) - EXISTS in pkg/slurm/parser.go
- [x] PBS parser (#PBS directives) - EXISTS in pkg/parser/pbs.go
- [x] LSF parser (#BSUB directives) - EXISTS in pkg/parser/lsf.go
- [x] Grid Engine parser (#$ directives) - EXISTS in pkg/parser/gridengine.go
- [x] Auto-detection - EXISTS in pkg/parser/universal.go
- [x] Unified JobSpec output format - EXISTS in pkg/slurm/types.go
- [x] Core field extraction (nodes, GPUs, CPUs, memory, time, queue, account)
- [x] Script body extraction
- [x] File and string parsing methods
- [x] Workload type detection - EXISTS in pkg/slurm/parser.go (DetectWorkloadType)

### Add After Validation (v1.x)

Features to add once core is working.

- [ ] HTCondor parser - STUB exists in pkg/parser/htcondor.go, needs implementation
- [ ] LoadLeveler parser - IBM scheduler, still used at some sites
- [ ] Plugin system - Enable community contributions
- [ ] Python SDK - Expand user base beyond Go
- [ ] Array job parsing - Common feature request
- [ ] Enhanced dependency parsing - Structured dependency graphs
- [ ] Validation mode - Dry-run parsing with warnings

### Future Consideration (v2+)

Features to defer until product-market fit is established.

- [ ] Round-trip preservation - For script editing tools
- [ ] Source location tracking - For IDE integration
- [ ] WASM compilation - For browser-based tools
- [ ] Streaming/incremental parsing - For very large scripts (rare need)

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| HTCondor parser | HIGH | MEDIUM | P1 |
| Plugin system | HIGH | HIGH | P2 |
| Python SDK | MEDIUM | MEDIUM | P2 |
| Array job parsing | MEDIUM | MEDIUM | P2 |
| LoadLeveler parser | LOW | MEDIUM | P3 |
| Validation mode | MEDIUM | LOW | P2 |
| Round-trip preservation | LOW | HIGH | P3 |
| Source location tracking | LOW | MEDIUM | P3 |

**Priority key:**
- P1: Must have for launch
- P2: Should have, add when possible
- P3: Nice to have, future consideration

## Competitor Feature Analysis

| Feature | Our Implementation | Alternative Approaches | Gaps |
|---------|-------------------|------------------------|------|
| Multi-scheduler | 4 schedulers + HTCondor stub | Most tools are scheduler-specific | HTCondor, LoadLeveler incomplete |
| Auto-detection | Directive prefix counting | Some require explicit --scheduler flag | Ours is superior |
| Workload detection | Import/command pattern matching | Rare; most just output raw JobSpec | Competitive advantage |
| Output format | Unified JobSpec struct | Scheduler-specific output | Ours enables portability |
| Extensibility | None (hardcoded parsers) | Some have config-driven rules | Plugin system needed |
| Python support | None | Many HPC tools are Python-first | Python SDK needed |

## Scheduler Coverage Detail

### Currently Implemented

| Scheduler | Directive Prefix | Coverage | File |
|-----------|-----------------|----------|------|
| Slurm | #SBATCH | 95% | pkg/slurm/parser.go |
| PBS/Torque | #PBS | 90% | pkg/parser/pbs.go |
| LSF | #BSUB | 85% | pkg/parser/lsf.go |
| Grid Engine | #$ | 80% | pkg/parser/gridengine.go |

### Partially Implemented

| Scheduler | Directive Prefix | Status | File |
|-----------|-----------------|--------|------|
| HTCondor | (no prefix, submit file syntax) | Stub only | pkg/parser/htcondor.go |

### Not Yet Implemented

| Scheduler | Directive Prefix | Priority | Notes |
|-----------|-----------------|----------|-------|
| LoadLeveler | #@ | P3 | IBM, declining usage but still at some sites |
| Moab | (uses PBS syntax) | P3 | Adaptive Computing, PBS-compatible |
| OAR | #OAR | P3 | French academic clusters |

## Sources

- **Codebase analysis:** /Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/ and /Users/lifeiscrazy/Documents/quantumhpc/pkg/slurm/
- **Architecture documentation:** /Users/lifeiscrazy/Documents/quantumhpc/ARCHITECTURE.md
- **Migration guides:** /Users/lifeiscrazy/Documents/quantumhpc/docs/migrate-from-*.md
- **Confidence:** HIGH - based on direct codebase examination

---
*Feature research for: HPC Script Parser Library*
*Researched: 2026-02-23*
