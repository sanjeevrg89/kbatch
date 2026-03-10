# Feature Research: v2.0 Parsing Intelligence & Production Readiness

**Domain:** HPC Job Script Parser Library (v2.0 features)
**Researched:** 2026-03-10
**Confidence:** HIGH for scheduler syntax details (verified against official docs and codebase), MEDIUM for script generation patterns (based on ecosystem survey)

## Scope

This document covers six v2.0 feature areas for the existing HPC parser library:

1. Resource constraint parsing (Slurm `--constraint`, PBS `-l select`, LSF `-R`)
2. Environment variable resolution (scheduler env vars)
3. Script generation / reverse direction (JobSpec to scheduler script)
4. Partial parsing / error recovery
5. Source location tracking
6. Coverage matrix / per-parser directive documentation

Existing v1.0 capabilities (already built) are documented in the v1.0 FEATURES.md snapshot and not repeated here.

---

## 1. Resource Constraint Parsing

### 1a. Slurm `--constraint` / `-C`

**Current state:** Stored as raw string in `Constraints` field. No parsing of the expression.

**Real-world syntax (verified against [official Slurm docs](https://slurm.schedmd.com/sbatch.html) and [Slurm extra_constraints](https://slurm.schedmd.com/extra_constraints.html)):**

Slurm constraints are a mini-language with boolean operators, grouping, and count modifiers:

| Syntax | Meaning | Example |
|--------|---------|---------|
| `feature` | Node must have feature | `--constraint="gpu"` |
| `feat1&feat2` | AND: node must have both | `--constraint="haswell&infiniband"` |
| `feat1\|feat2` | OR: node must have at least one | `--constraint="v100\|a100"` |
| `(feat1\|feat2)&feat3` | Grouped: parentheses for precedence | `--constraint="(v100\|a100)&nvlink"` |
| `[feat1\|feat2]` | Matching OR: all nodes get same feature | `--constraint="[rack1\|rack2]"` |
| `feat*N` | Count: at least N nodes with feature | `--constraint="gpu*4"` (4 of allocated nodes must have gpu) |
| `[(f1\|f2)*N&f3*M]` | Bracket with counts | `--constraint="[(knl\|skx)*4&haswell*1]"` |

**Operator precedence:** Without parentheses, parsed strictly left to right. `foo&bar|baz` means `(foo&bar)|baz`. All boolean operators at a given parenthesis level must be identical (cannot mix `&` and `|` at same level without grouping).

**"Extra constraints" (Slurm 23.11+):** Slurm added extra data-based constraints with comparison operators: `a!=1.23`, `b=0`, `foo>baz`, `c<=0.0001`. These use `--extra` or can appear in `--constraint` with `XAND`/`XOR` operators. This is newer syntax and less commonly used.

**What to build:**

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Tokenizer for `&`, `\|`, `()`, `[]`, `*N` | MEDIUM | Yes |
| AST for constraint expressions | MEDIUM | Yes |
| Flatten to list of required features (simple AND) | LOW | Yes |
| Preserve full expression for round-trip | LOW | Yes |
| Extra constraints (`>`, `<`, `!=`) | HIGH | No, defer |
| Evaluate constraints against node inventory | HIGH | No, anti-feature |

### 1b. PBS `-l select` Statements

**Current state:** Parser handles `select=N:ncpus=X:mem=Y:ngpus=Z` and classic `nodes=N:ppn=X:gpus=Z`. Single chunk type only.

**Real-world syntax (verified against [PBS Pro docs](https://manualzz.com/doc/o/cekn8/pbs-pro-user-s-guide-working-with-pbs-jobs) and [MetaCentrum PBS resources](https://docs.metacentrum.cz/en/docs/computing/resources/resources)):**

PBS Pro `select` is a chunk-based resource specification. The full grammar:

```
-l select=[N:]res=val[:res=val...][+[M:]res=val[:res=val...]]...
-l place=arrangement[:sharing[:grouping]]
```

**Chunk composition with `+`:** Multiple chunk types separated by `+`:
```bash
#PBS -l select=6:ncpus=2:mem=4gb+3:ncpus=8:mem=4GB
```
This requests 6 chunks with 2 CPUs/4GB each, PLUS 3 chunks with 8 CPUs/4GB each = 9 total chunks, heterogeneous.

**Place directive:** Controls chunk placement:
- `pack` - all chunks on one host
- `scatter` - each chunk on a different host
- `free` - scheduler decides placement
- `excl` - exclusive node access
- Grouping: `group=resource` (e.g., `group=switch` for network topology)

**Custom resources in chunks:** Sites define custom resources:
```bash
#PBS -l select=2:ncpus=8:ngpus=4:accelerator_model=Tesla_V100
```

**What the parser currently misses:**
- Heterogeneous chunks (`+` separator)
- Place directive
- Custom resource keys within chunks
- The implicit chunk count (omitted N defaults to 1)

**What to build:**

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Parse `+` separated heterogeneous chunks | MEDIUM | Yes, for migration accuracy |
| Parse each chunk's resource key-value pairs | LOW | Yes |
| Store as `[]Chunk` in IR, not just flat Resources | MEDIUM | Yes |
| Parse `-l place=` directive | LOW | Yes |
| Support custom resource keys (pass-through) | LOW | Yes |
| Flatten heterogeneous chunks to single Resources (lossy summary) | LOW | Yes, for backward compat |

### 1c. LSF `-R` Resource Requirement Strings

**Current state:** Parser handles `rusage[mem=N]`, `span[ptile=N]`, `span[hosts=N]`. Other sections ignored.

**Real-world syntax (verified against [IBM Spectrum LSF docs](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=requirements-resource-requirement-strings) and [BSC LSF reference](https://www.bsc.es/support/LSF/9.1.2/lsf_admin/res_req_strings_about.html)):**

LSF `-R` strings have multiple named sections, each in square brackets:

```
-R "select[expr] order[list] rusage[spec] span[spec] same[list] cu[spec] affinity[spec]"
```

**Section details:**

| Section | Purpose | Example |
|---------|---------|---------|
| `select[]` | Boolean host selection | `select[ngpus>0 && mem>32000]` |
| `order[]` | Sort selected hosts | `order[r15s:pg]` |
| `rusage[]` | Resource reservation/consumption | `rusage[mem=4096:duration=2h:decay=1]` |
| `span[]` | Job layout across hosts | `span[ptile=8]` or `span[hosts=1]` |
| `same[]` | Hosts must share attribute | `same[type]` |
| `cu[]` | Compute unit requirements | `cu[excl]` |
| `affinity[]` | CPU/memory affinity | `affinity[core(1)]` |

**`select[]` operators:** Boolean expressions with `&&`, `||`, `>`, `<`, `>=`, `<=`, `==`, `!=`, and the `defined()` function. String resources use `==`, numeric use comparison operators.

**`rusage[]` advanced features:**
- Duration: `rusage[mem=4096:duration=2h]` - reserve for 2 hours
- Decay: `rusage[mem=4096:duration=2h:decay=1]` - linearly decrease reservation
- Multi-phase: `rusage[mem=(50 10):duration=(10):decay=(0)]` - 50MB for 10min, then 10MB
- Alternative resources with `||`: `rusage[lic_a=1||lic_b=1]` - use license A or B
- Multiple resources: `rusage[mem=4096,tmp=10000]`

**Multiple `-R` flags:** LSF merges multiple `-R` options for `order`, `same`, `rusage` (non-multi-phase), and `select` sections. This means a single script can have:
```bash
#BSUB -R "select[ngpus>0]"
#BSUB -R "span[ptile=8]"
#BSUB -R "rusage[mem=4096]"
```
And they are combined into one requirement string.

**What to build:**

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Parse all section names (`select`, `order`, `rusage`, `span`, `same`, `cu`, `affinity`) | MEDIUM | Yes |
| Parse `select[]` boolean expressions | HIGH | Yes for migration |
| Parse `rusage[]` with multiple resources and duration/decay | MEDIUM | Yes |
| Merge multiple `-R` flags into unified requirement | MEDIUM | Yes |
| Parse `affinity[]` and `cu[]` | LOW | No, rare |
| Multi-phase rusage `(val val):duration=(d)` | HIGH | No, very rare |

### IR Changes Required for Constraints

The current `Constraints string` field in JobSpec is insufficient. Recommended IR extension:

```go
// ConstraintExpr represents a parsed resource constraint expression.
type ConstraintExpr struct {
    Raw       string            // Original unparsed string
    Features  []string          // Simple flat list (AND of features)
    Expr      *ConstraintNode   // Full AST for complex expressions (optional)
    Scheduler string            // Source scheduler for context
}

// Chunk represents a PBS-style resource chunk.
type Chunk struct {
    Count     int               // Number of this chunk type
    Resources map[string]string // Key-value pairs (ncpus, mem, ngpus, custom...)
}

// ResourceRequirement represents an LSF -R string.
type ResourceRequirement struct {
    Select   string            // Raw select expression
    Order    string            // Raw order string
    Rusage   map[string]string // Resource name -> value
    Span     string            // ptile=N or hosts=N
    Same     []string          // Attributes that must match
    Raw      string            // Original -R string
}
```

---

## 2. Environment Variable Resolution

### Scheduler Environment Variables

Each scheduler exposes a set of environment variables at job runtime. These appear in two contexts:
1. **In directives:** Output file paths (`%j`, `$PBS_JOBID`, `%J`)
2. **In script body:** `$SLURM_NTASKS`, `$PBS_NODEFILE`, etc.

### 2a. Slurm Environment Variables

**Verified against [official sbatch docs](https://slurm.schedmd.com/sbatch.html) and [MSU HPCC docs](https://docs.icer.msu.edu/Slurm_Environment_Variables/):**

**Core variables (HIGH confidence):**

| Variable | Description | Derivable from JobSpec? |
|----------|-------------|------------------------|
| `SLURM_JOB_ID` / `SLURM_JOBID` | Job allocation number | No (runtime) |
| `SLURM_JOB_NAME` | Job name | Yes: `JobName` |
| `SLURM_NTASKS` | Total number of tasks | Partially: `NodeCount * TasksPerNode` |
| `SLURM_NNODES` / `SLURM_JOB_NUM_NODES` | Number of nodes | Yes: `NodeCount` |
| `SLURM_CPUS_PER_TASK` | CPUs per task | Yes: `CpuCount` |
| `SLURM_CPUS_ON_NODE` | CPUs available on node | No (runtime) |
| `SLURM_MEM_PER_NODE` | Memory per node | Yes: `Memory` |
| `SLURM_NODELIST` / `SLURM_JOB_NODELIST` | List of allocated nodes | No (runtime) |
| `SLURM_SUBMIT_DIR` | Directory of submission | No (runtime) |
| `SLURM_JOB_PARTITION` | Partition name | Yes: `Queue` |
| `SLURM_JOB_ACCOUNT` | Account name | Yes: `Account` |
| `SLURM_JOB_QOS` | QoS level | Yes: `QoS` |
| `SLURM_ARRAY_JOB_ID` | Array master job ID | No (runtime) |
| `SLURM_ARRAY_TASK_ID` | Array index | Partially: from `ArrayIndex` range |
| `SLURM_ARRAY_TASK_COUNT` | Number of array tasks | Derivable from `ArrayIndex` |
| `SLURM_TASKS_PER_NODE` | Tasks per node | Yes: `TasksPerNode` |
| `SLURM_GPUS` | Total GPUs | Yes: `GpuCount * NodeCount` |
| `SLURM_GPUS_PER_NODE` | GPUs per node | Yes: `GpuCount` |
| `SLURM_PROCID` | MPI rank | No (runtime, per-process) |
| `SLURM_LOCALID` | Node-local task ID | No (runtime) |

**Filename replacement patterns:** `%j` (job ID), `%A` (array master ID), `%a` (array index), `%N` (first node name), `%x` (job name), `%u` (username). A number between `%` and letter zero-pads the result.

### 2b. PBS Environment Variables

**Verified against [NASA HECC docs](https://www.nas.nasa.gov/hecc/support/kb/pbs-environment-variables_178.html) and [NCI docs](https://opus.nci.org.au/display/Help/Useful+PBS+Environment+Variables):**

| Variable | Description | Derivable from JobSpec? |
|----------|-------------|------------------------|
| `PBS_JOBID` | Job identifier | No (runtime) |
| `PBS_JOBNAME` | Job name | Yes: `JobName` |
| `PBS_NODEFILE` | File with node list | No (runtime) |
| `PBS_O_WORKDIR` | Submission directory | No (runtime) |
| `PBS_O_HOME` | Submitter's HOME | No (runtime) |
| `PBS_O_PATH` | Submitter's PATH | No (runtime) |
| `PBS_O_SHELL` | Submitter's shell | No (runtime) |
| `PBS_QUEUE` | Queue name | Yes: `Queue` |
| `PBS_ENVIRONMENT` | `PBS_BATCH` or `PBS_INTERACTIVE` | Always `PBS_BATCH` for scripts |
| `PBS_ARRAY_INDEX` | Array job index | Partially: from `ArrayIndex` |
| `PBS_ARRAY_ID` | Array job ID | No (runtime) |
| `PBS_NODENUM` | Node number in allocation | No (runtime) |
| `PBS_VNODENUM` | Virtual node number | No (runtime) |
| `PBS_NP` | Number of processors (Torque) | Yes: `CpuCount * NodeCount` |
| `PBS_NUM_NODES` | Number of nodes (Torque) | Yes: `NodeCount` |
| `PBS_NUM_PPN` | Processors per node (Torque) | Yes: `CpuCount` |
| `NCPUS` | Number of CPUs (PBS Pro) | Yes: `CpuCount` |

### 2c. LSF Environment Variables

**Verified against [BSC LSF reference](https://www.bsc.es/support/LSF/9.1.2/lsf_config_ref/lsf_envars_job_exec.html) and [IBM docs](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=variables-environment-variable-reference):**

| Variable | Description | Derivable from JobSpec? |
|----------|-------------|------------------------|
| `LSB_JOBID` | Job ID | No (runtime) |
| `LSB_JOBINDEX` | Array job index | Partially: from `ArrayIndex` |
| `LSB_JOBNAME` | Job name | Yes: `JobName` |
| `LSB_HOSTS` | Space-separated host list | No (runtime) |
| `LSB_DJOB_NUMPROC` | Number of processors | Yes: `CpuCount * NodeCount` |
| `LSB_QUEUE` | Queue name | Yes: `Queue` |
| `LSB_JOB_CWD` | Current working directory | Partially: `WorkingDirectory` |
| `LS_SUBCWD` | Submission directory | No (runtime) |
| `LSB_INTERACTIVE` | `Y` if interactive | Always empty for batch |
| `LSB_MAX_MEM_RUSAGE` | Max memory usage | No (post-execution) |
| `LSB_ACCUMULATED_CPUTIME` | CPU time used | No (post-execution) |

### What to Build for Env Vars

**Two distinct features:**

**Feature 2A: Variable cross-reference table (for script generation)**

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Mapping table: Slurm var <-> PBS var <-> LSF var | LOW | Yes, for script generation |
| Populate derivable vars from JobSpec fields | LOW | Yes |
| Flag runtime-only vars as non-translatable | LOW | Yes |

**Feature 2B: Variable substitution in script body (for migration)**

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Detect scheduler vars in script body (`$SLURM_*`, `$PBS_*`, `$LSB_*`) | MEDIUM | Yes, differentiator |
| Replace with target scheduler equivalents | MEDIUM | Yes |
| Flag untranslatable vars (runtime-only) as warnings | LOW | Yes |
| Handle filename patterns (`%j` -> `$PBS_JOBID` etc.) | LOW | Yes |

---

## 3. Script Generation (JobSpec to Scheduler Script)

**This is the "killer feature" for migration teams.** Parse a Slurm script, generate PBS or LSF equivalent.

### How Existing Tools Handle This

**Ecosystem survey (MEDIUM confidence, based on [web search results](https://hpc.nih.gov/docs/pbs2slurm.html) and [Marquette PBS-to-Slurm guide](https://www.marquette.edu/high-performance-computing/pbs-to-slurm.php)):**

Most existing tools are simple find-and-replace scripts (e.g., NIH's `pbs2slurm.py`). They do regex substitution of directive prefixes and flag names. This is fragile because:
- It does not handle complex expressions (constraints, resource strings)
- It does not translate environment variables in the script body
- It does not handle semantic differences (LSF's total-cores-plus-span vs Slurm's nodes-times-cpus-per-task)
- It does not handle scheduler-specific defaults

**Our advantage:** We already parse into a semantic IR (JobSpec). Generation from JobSpec is a principled approach.

### Script Generator Architecture

The generator is the inverse of parsing: `JobSpec -> scheduler-specific script text`.

**Pattern: Template-based generation with semantic mapping**

```
JobSpec
  |
  v
[Semantic Mapper] -- maps IR fields to scheduler-specific directives
  |
  v
[Directive Formatter] -- formats directives with correct prefix/syntax
  |
  v
[Script Assembler] -- combines shebang + directives + script body
  |
  v
Scheduler Script Text
```

### Per-Scheduler Generation Rules

**Slurm generation:**

| JobSpec Field | Generated Directive | Notes |
|--------------|-------------------|-------|
| `NodeCount` | `#SBATCH --nodes=N` | |
| `CpuCount` | `#SBATCH --cpus-per-task=N` | |
| `GpuCount` + `GpuType` | `#SBATCH --gres=gpu:type:N` or `#SBATCH --gres=gpu:N` | |
| `Memory` | `#SBATCH --mem=X` | Needs unit normalization |
| `Walltime` | `#SBATCH --time=HH:MM:SS` | Duration -> Slurm format |
| `Queue` | `#SBATCH --partition=X` | |
| `Account` | `#SBATCH --account=X` | |
| `QoS` | `#SBATCH --qos=X` | |
| `JobName` | `#SBATCH --job-name=X` | |
| `OutputFile` | `#SBATCH --output=X` | Translate vars to `%j` patterns |
| `ErrorFile` | `#SBATCH --error=X` | |
| `ArrayIndex` | `#SBATCH --array=X` | |
| `Constraints` | `#SBATCH --constraint=X` | Pass through if from Slurm; translate if possible |
| `Dependencies` | `#SBATCH --dependency=afterok:id1:id2` | |

**PBS generation:**

| JobSpec Field | Generated Directive | Notes |
|--------------|-------------------|-------|
| `NodeCount`, `CpuCount`, `Memory`, `GpuCount` | `#PBS -l select=N:ncpus=C:mem=M:ngpus=G` | Combined into select statement |
| `Walltime` | `#PBS -l walltime=HH:MM:SS` | |
| `Queue` | `#PBS -q X` | |
| `Account` | `#PBS -A X` | |
| `JobName` | `#PBS -N X` | |
| `OutputFile` | `#PBS -o X` | Translate `%j` -> `${PBS_JOBID}` |
| `ErrorFile` | `#PBS -e X` | |
| `ArrayIndex` | `#PBS -J X` | |
| `Dependencies` | `#PBS -W depend=afterok:id1:id2` | |

**LSF generation:**

| JobSpec Field | Generated Directive | Notes |
|--------------|-------------------|-------|
| `NodeCount`, `CpuCount` | `#BSUB -n TOTAL` + `#BSUB -R "span[ptile=C]"` | Need to compute total = N*C |
| `Memory` | `#BSUB -R "rusage[mem=M]"` | Convert to MB |
| `GpuCount` | `#BSUB -gpu "num=G"` | |
| `Walltime` | `#BSUB -W HH:MM` | Duration -> LSF format (no seconds) |
| `Queue` | `#BSUB -q X` | |
| `Account` | `#BSUB -P X` | |
| `JobName` | `#BSUB -J X` | |
| `OutputFile` | `#BSUB -o X` | Translate vars to `%J` patterns |
| `ErrorFile` | `#BSUB -e X` | |
| `Dependencies` | `#BSUB -w 'done(id1) && done(id2)'` | |

### What to Build

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Generator interface (`Generate(spec *JobSpec, target string) (string, error)`) | LOW | Yes |
| Slurm generator | MEDIUM | Yes |
| PBS generator | MEDIUM | Yes |
| LSF generator | MEDIUM | Yes |
| Grid Engine generator | MEDIUM | No, lower priority |
| HTCondor generator | HIGH | No, submit-file format is very different |
| Time format conversion (Duration -> scheduler-specific) | LOW | Yes |
| Memory unit normalization | LOW | Yes |
| Environment variable translation in script body | MEDIUM | Yes, key differentiator |
| Filename pattern translation (`%j` <-> `$PBS_JOBID` <-> `%J`) | LOW | Yes |
| Comment preservation in output | LOW | Nice to have |
| `--dry-run` / preview mode in CLI | LOW | Yes |
| Round-trip test: parse(generate(parse(script))) == parse(script) | MEDIUM | Yes, for correctness |

### Semantic Gaps in Translation

Some concepts do not map 1:1 between schedulers. The generator must handle these:

| Concept | Slurm | PBS | LSF | Translation Difficulty |
|---------|-------|-----|-----|----------------------|
| CPU specification | Per-task (`--cpus-per-task`) | Per-chunk (`ncpus=`) | Total (`-n`) + layout (`span`) | MEDIUM: semantic math needed |
| Memory specification | Per-node (`--mem`) or per-CPU (`--mem-per-cpu`) | Per-chunk or per-job | MB in rusage | LOW: unit conversion |
| GPU request | `--gres=gpu:type:N` | `ngpus=N` in select chunk | `-gpu "num=N"` | LOW |
| Constraints/features | `--constraint` expression | Custom resources in select | `select[]` expression | HIGH: different grammars |
| Exclusive access | `--exclusive` | `place=excl` | `-x` | LOW |
| Array jobs | `--array=1-100` | `-J 1-100` | `[1-100]` (in job name) | LOW |
| Dependencies | `afterok:id` | `depend=afterok:id` | `done(id)` | MEDIUM: expression syntax differs |

---

## 4. Partial Parsing / Error Recovery

### Current State

The current parser has two modes:
- **Permissive (default):** Unknown directives stored in `Extensions`, missing fields get defaults
- **Strict:** Unknown directives cause errors, required fields validated

However, the parser currently stops collecting useful information when it encounters unparseable directives. A malformed `--time` value, for example, silently produces a zero Duration rather than reporting the error and continuing.

### How Parser Libraries Handle This

**Verified against compiler design literature ([GeeksforGeeks](https://www.geeksforgeeks.org/compiler-design/error-recovery-strategies-in-compiler-design/), [Laurence Tratt's blog](https://tratt.net/laurie/blog/2020/automatic_syntax_error_recovery.html)):**

The four standard strategies, applied to HPC script parsing:

| Strategy | Description | Applicability to HPC Parsers |
|----------|-------------|------------------------------|
| **Panic mode** | Skip to next synchronization point | HIGH: skip to next `#SBATCH`/`#PBS`/`#BSUB` line |
| **Phrase-level** | Local correction of remaining input | MEDIUM: attempt to fix common typos |
| **Error productions** | Grammar rules for known bad patterns | HIGH: handle `--mem 4G` (space instead of `=`) |
| **Global correction** | Minimum-edit-distance repair | LOW: overkill for directive parsing |

**Best fit for HPC parsing:** Panic mode + error productions. Each directive line is independent (unlike programming language statements), so "skip to next directive" is natural and loses minimal information.

### What to Build

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Per-directive error collection (not fail-fast) | LOW | Yes |
| Return partial `JobSpec` alongside error list | LOW | Yes (already partially done) |
| Each field parser returns `(value, error)` instead of silently defaulting | MEDIUM | Yes |
| `ParseResult` struct: `{Spec *JobSpec, Errors []ParseError, Warnings []ParseWarning}` | LOW | Yes |
| Track which fields were successfully parsed vs failed vs defaulted | LOW | Yes |
| Common typo detection (`--mem 4G` -> suggest `--mem=4G`) | MEDIUM | Differentiator |
| Suggestion engine ("did you mean `--partition`?") for unknown flags | MEDIUM | Differentiator |
| Recovery from malformed values (parse what you can, error on rest) | MEDIUM | Yes |

### Recommended `ParseResult` Design

```go
type ParseResult struct {
    Spec     *ir.JobSpec       // Best-effort parsed result (always non-nil)
    Errors   []ParseError      // Hard errors (field could not be parsed)
    Warnings []ParseWarning    // Soft warnings (defaulted, deprecated, ambiguous)
    Coverage ParseCoverage     // Which fields were set, defaulted, or failed
}

type ParseCoverage struct {
    Parsed   []string  // Fields successfully parsed from directives
    Defaulted []string // Fields that received default values
    Failed   []string  // Fields where parsing failed
    Unknown  []string  // Directives not recognized
}

type ParseError struct {
    Line       int
    Column     int        // NEW: character offset
    Field      string
    RawValue   string
    Message    string
    Suggestion string     // "did you mean --partition?"
}
```

---

## 5. Source Location Tracking

### Current State

The `Directive` struct already has `Line int` (1-based). This is a solid foundation. Missing: character offsets, field-to-location mapping for non-directive sources.

### What IDE/Tooling Integration Needs

For language server protocol (LSP) integration, error highlighting, and click-to-navigate:

| Capability | What's Needed | Current State |
|------------|--------------|---------------|
| Error highlighting | Line + start column + end column | Line only |
| Hover info | Field -> source location mapping | Not tracked |
| Go to definition | Directive -> line number | `Directive.Line` exists |
| Inline diagnostics | Error location with squiggly underline | Line only |

### What to Build

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Add `Column int` and `EndColumn int` to `Directive` | LOW | Yes |
| Add `SourceLoc` to each `JobSpec` field (line, col, end_col) | MEDIUM | Yes |
| Track byte offset for each parsed value | LOW | Yes |
| `FieldOrigin` map: field name -> source location | MEDIUM | Yes |
| Preserve original text span for each field | LOW | Yes |

### Recommended Design

```go
// SourceLoc tracks the position of a parsed element in the original script.
type SourceLoc struct {
    Line      int  // 1-based line number
    Column    int  // 1-based column (byte offset from line start)
    EndLine   int  // End line (usually same as Line for directives)
    EndColumn int  // End column
    Offset    int  // Byte offset from start of file
}

// FieldOrigin maps a JobSpec field path to its source location.
// Example: "Resources.NodeCount" -> SourceLoc{Line: 3, Column: 18, ...}
type FieldOrigin map[string]SourceLoc
```

**Integration with Directive struct:**

```go
type Directive struct {
    Line     int        // Existing
    Column   int        // NEW
    Key      string     // Existing
    Value    string     // Existing
    Raw      string     // Existing
    Explicit bool       // Existing
    Loc      SourceLoc  // NEW: full location info
}
```

---

## 6. Coverage Matrix / Per-Parser Directive Documentation

### Purpose

Users need to know: "Does your parser handle `#SBATCH --gres`?" A machine-readable coverage matrix answers this and enables:
- Auto-generated documentation
- Gap analysis across schedulers
- Test generation for untested directives
- CI coverage tracking

### What to Build

| Component | Complexity | Table Stakes? |
|-----------|-----------|---------------|
| Structured coverage data per parser (Go struct or YAML) | LOW | Yes |
| Auto-generate from directive mapping tables | LOW | Yes |
| CLI command: `hpcparser coverage [--scheduler slurm]` | LOW | Yes |
| Markdown table output for docs | LOW | Yes |
| JSON output for programmatic consumption | LOW | Yes |
| Cross-scheduler equivalence matrix | MEDIUM | Differentiator |
| Test coverage verification (ensure each mapped directive has a test) | MEDIUM | Yes |

### Coverage Data Structure

```go
type DirectiveCoverage struct {
    Scheduler   string
    Directive   string            // e.g., "--nodes" or "-N"
    Aliases     []string          // e.g., ["-N"] for "--nodes"
    Status      CoverageStatus    // Supported, Partial, Unsupported, Deprecated
    MapsTo      string            // JobSpec field: "Resources.NodeCount"
    Notes       string            // Any caveats
    TestedBy    []string          // Test function names
    Equivalents map[string]string // {"pbs": "-l nodes=", "lsf": "-n"}
}

type CoverageStatus int
const (
    Supported CoverageStatus = iota
    Partial     // Parsed but some syntax variants missed
    Unsupported // Known directive, not parsed
    Deprecated  // Scheduler deprecated this directive
)
```

### Cross-Scheduler Equivalence Matrix (sample)

| Concept | Slurm | PBS | LSF | Grid Engine | HTCondor |
|---------|-------|-----|-----|-------------|----------|
| Node count | `--nodes`/`-N` | `-l select=N:` / `-l nodes=N:` | `-n` + `span[ptile]` | `-pe N` | `machine_count` |
| CPUs | `--cpus-per-task`/`-c` | `ncpus=` in select | `-n` (total) | slots in PE | `request_cpus` |
| GPUs | `--gres=gpu:N` | `ngpus=` in select | `-gpu "num=N"` | `-l gpu=N` | `request_gpus` |
| Memory | `--mem` | `mem=` in select / `-l mem=` | `-M` / `rusage[mem=]` | `-l h_vmem=` | `request_memory` |
| Wall time | `--time`/`-t` | `-l walltime=` | `-W` | `-l h_rt=` | `+MaxRunTime` |
| Queue | `--partition`/`-p` | `-q` | `-q` | `-q` | `queue` |
| Job name | `--job-name`/`-J` | `-N` | `-J` | `-N` | `JobName` (in submit) |
| Output | `--output`/`-o` | `-o` | `-o` | `-o` | `output` |
| Error | `--error`/`-e` | `-e` | `-e` | `-e` | `error` |
| Account | `--account`/`-A` | `-A` | `-P` | `-A` | `accounting_group` |
| Array | `--array` | `-J` | `[idx]` in name | `-t` | `queue N` |
| Constraints | `--constraint`/`-C` | custom resources in select | `select[]` | `-l` resources | `requirements` |
| Dependencies | `--dependency`/`-d` | `-W depend=` | `-w` | `-hold_jid` | `dag_node_name` |
| Exclusive | `--exclusive` | `place=excl` | `-x` | `-l exclusive=true` | (not standard) |

---

## Feature Categorization Summary

### Table Stakes (must have for v2.0)

| # | Feature | Complexity | Dependencies |
|---|---------|-----------|--------------|
| 1 | PBS heterogeneous chunk parsing (`+` syntax) | MEDIUM | Existing PBS parser |
| 2 | LSF `-R` section parsing (all sections, not just rusage/span) | MEDIUM | Existing LSF parser |
| 3 | Slurm constraint tokenization (& | () []) | MEDIUM | Existing Slurm parser |
| 4 | Script generation: Slurm | MEDIUM | JobSpec IR |
| 5 | Script generation: PBS | MEDIUM | JobSpec IR |
| 6 | Script generation: LSF | MEDIUM | JobSpec IR |
| 7 | Partial parse result (errors + partial spec) | LOW | All parsers |
| 8 | Per-directive error recovery | LOW | All parsers |
| 9 | Column-level source location tracking | LOW | Directive struct |
| 10 | Coverage matrix data structure | LOW | Directive mappings |
| 11 | Environment variable cross-reference table | LOW | None |
| 12 | Filename pattern translation | LOW | Env var table |

### Differentiators (competitive advantage)

| # | Feature | Complexity | Dependencies |
|---|---------|-----------|--------------|
| 13 | Environment variable substitution in script body | MEDIUM | Env var table |
| 14 | "Did you mean?" suggestions for unknown directives | MEDIUM | Directive mappings |
| 15 | Cross-scheduler equivalence matrix (machine-readable) | MEDIUM | Coverage matrix |
| 16 | Round-trip correctness tests: parse(generate(parse(x))) == parse(x) | MEDIUM | Script generators |
| 17 | CLI `convert` command: one-step scheduler-to-scheduler | LOW | Script generators |
| 18 | Grid Engine script generator | MEDIUM | JobSpec IR |
| 19 | Common typo detection / error productions | MEDIUM | Parser internals |
| 20 | `FieldOrigin` map for IDE integration | MEDIUM | Source tracking |

### Anti-Features (deliberately NOT build)

| Feature | Why Avoid | What to Do Instead |
|---------|----------|-------------------|
| **Constraint evaluation against node inventory** | Requires live cluster state; couples parser to runtime | Parse and preserve constraint expressions; let the scheduler evaluate |
| **LSF multi-phase rusage parsing** | Extremely rare, complex grammar, negligible user base | Store as raw string in Extensions; document as unsupported |
| **Slurm extra constraints (23.11+ `XAND`/`XOR`)** | Very new, rare adoption, complex | Defer until user demand; store raw |
| **LSF `affinity[]` and `cu[]` parsing** | Niche, site-specific, rarely in job scripts | Store raw string; pass through in generation |
| **Semantic validation of generated scripts** | Would need to understand scheduler version, site config | Generate syntactically correct scripts; leave semantic validation to the scheduler |
| **Auto-optimization during translation** | Changing user intent is dangerous; resource math may not be equivalent | Translate faithfully; warn about semantic gaps |
| **HTCondor script generation** | Submit file format is fundamentally different (ClassAd key=value, not shell directives) | Defer; HTCondor users expect different tooling |
| **Interactive job translation** | Interactive sessions (`salloc`, `qsub -I`, `bsub -I`) are fundamentally different workflow | Explicitly out of scope; batch scripts only |

---

## Feature Dependencies

```
[Constraint Parsing] ----requires----> [Existing Parsers]
    |
    +---enables----> [Script Generation] (constraint translation)
    +---enables----> [Coverage Matrix] (constraint directive coverage)

[Env Var Table] ----requires----> [None / standalone data]
    |
    +---enables----> [Script Generation] (variable substitution)
    +---enables----> [Env Var Substitution in Script Body]
    +---enables----> [Filename Pattern Translation]

[Script Generation] ----requires----> [JobSpec IR]
    |                ----requires----> [Env Var Table]
    |                ----requires----> [Constraint Parsing] (for constraint translation)
    |
    +---enables----> [CLI convert command]
    +---enables----> [Round-trip tests]

[Partial Parsing] ----requires----> [Existing Parsers] (refactor)
    |
    +---enables----> [Source Location Tracking] (error column info)
    +---enables----> [Suggestion Engine]

[Source Location Tracking] ----requires----> [Directive struct changes]
    |
    +---enables----> [FieldOrigin map]
    +---enables----> [IDE integration]

[Coverage Matrix] ----requires----> [Directive mapping tables]
    |
    +---enables----> [Auto-generated docs]
    +---enables----> [Cross-scheduler equivalence]
    +---enables----> [Test coverage verification]
```

### Recommended Build Order

Based on dependencies:

1. **Phase A: Foundation** - Env var table, source location tracking, partial parsing refactor
2. **Phase B: Deep Parsing** - Constraint parsing (Slurm, PBS chunks, LSF -R sections)
3. **Phase C: Generation** - Script generators (Slurm, PBS, LSF) + env var substitution
4. **Phase D: Polish** - Coverage matrix, CLI convert command, round-trip tests, suggestions

Rationale: Env var table and source tracking are low-complexity foundations that Phase B and C depend on. Constraint parsing must happen before generation (otherwise generated constraints are just raw pass-through). Coverage matrix is a documentation/quality feature that benefits from everything else being built first.

---

## Complexity Budget

| Phase | Features | Estimated Complexity |
|-------|----------|---------------------|
| A: Foundation | Env var table, source tracking, partial parsing | LOW-MEDIUM |
| B: Deep Parsing | Slurm constraints, PBS chunks, LSF -R | MEDIUM-HIGH |
| C: Generation | 3 generators + env var substitution + filename patterns | MEDIUM |
| D: Polish | Coverage matrix, CLI, round-trip tests, suggestions | LOW-MEDIUM |

**Highest risk:** LSF `-R` select expression parsing (boolean expressions with comparison operators) and Slurm constraint bracket/count syntax. These need careful grammar design.

**Lowest risk:** Env var table, coverage matrix, CLI convert command. These are data-driven with clear specifications.

---

## Sources

### Official Documentation (HIGH confidence)
- [Slurm sbatch documentation](https://slurm.schedmd.com/sbatch.html) - constraint syntax, env vars, filename patterns
- [Slurm extra_constraints](https://slurm.schedmd.com/extra_constraints.html) - new constraint operators
- [IBM Spectrum LSF resource requirement strings](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=requirements-resource-requirement-strings)
- [BSC LSF select string reference](https://scicomp.ethz.ch/public/manual/LSF/9.1.3/lsf_admin/select_string.html)
- [BSC LSF rusage reference](https://www.bsc.es/support/LSF/9.1.2/lsf_admin/usage_string.html)
- [BSC LSF environment variables](https://www.bsc.es/support/LSF/9.1.2/lsf_config_ref/lsf_envars_job_exec.html)

### Institutional HPC Documentation (MEDIUM confidence)
- [NASA HECC PBS environment variables](https://www.nas.nasa.gov/hecc/support/kb/pbs-environment-variables_178.html)
- [NCI PBS environment variables](https://opus.nci.org.au/display/Help/Useful+PBS+Environment+Variables)
- [MSU HPCC Slurm environment variables](https://docs.icer.msu.edu/Slurm_Environment_Variables/)
- [Sheffield HPC Slurm env vars](https://docs.hpc.shef.ac.uk/en/latest/referenceinfo/scheduler/SLURM/SLURM-environment-variables.html)
- [MetaCentrum PBS resources](https://docs.metacentrum.cz/en/docs/computing/resources/resources)
- [NIH PBS to Slurm migration](https://hpc.nih.gov/docs/pbs2slurm.html)
- [Marquette PBS to Slurm conversion](https://www.marquette.edu/high-performance-computing/pbs-to-slurm.php)

### Compiler Design (MEDIUM confidence)
- [Error recovery strategies - GeeksforGeeks](https://www.geeksforgeeks.org/compiler-design/error-recovery-strategies-in-compiler-design/)
- [Automatic syntax error recovery - Laurence Tratt](https://tratt.net/laurie/blog/2020/automatic_syntax_error_recovery.html)

### Codebase (HIGH confidence)
- `pkg/hpcparser/schedulers/slurm/parser.go` - current Slurm parser implementation
- `pkg/hpcparser/schedulers/slurm/types.go` - directive mappings
- `pkg/hpcparser/schedulers/pbs/README.md` - PBS parser documentation
- `pkg/hpcparser/schedulers/lsf/README.md` - LSF parser documentation
- `pkg/hpcparser/ir/types.go` - JobSpec IR definition
- `pkg/hpcparser/ir/directive.go` - Directive struct

---

*Feature research for: HPC Script Parser v2.0 Parsing Intelligence & Production Readiness*
*Researched: 2026-03-10*
