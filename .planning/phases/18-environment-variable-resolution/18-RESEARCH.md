# Phase 18: Environment Variable Resolution - Research

**Researched:** 2026-03-12
**Domain:** HPC scheduler environment variable cross-referencing, detection, and filename pattern translation
**Confidence:** HIGH

## Summary

This phase builds the data infrastructure and detection logic for scheduler-specific environment variables across all 6 schedulers (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler). The primary deliverables are: (1) exhaustive cross-reference tables mapping equivalent variables between schedulers, (2) a regex-based scanner that detects scheduler variables in script bodies and directive values, (3) filename pattern token translation tables, and (4) Python SDK query API + Pydantic models.

The codebase already uses Go map/slice literals for directive tables in each scheduler package (e.g., `slurmDirectives`, `pbsDirectives`). The environment variable cross-reference tables follow this same pattern -- stored as Go map literals, not external files. Detection integrates into the existing `ParseDetailed` flow by scanning `ScriptBody` (and optionally directive values) after directive parsing completes. The `DetectedVar` struct is added to `ir.JobSpec` with `omitempty` JSON tags per v2.0 convention.

**Primary recommendation:** Build a single `pkg/hpcparser/envvar/` package containing all cross-reference tables, detection logic, and filename pattern translation as a self-contained module that other packages (parsers, generators, CLI) can import.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go stdlib `regexp` | go1.21+ | Variable detection in script bodies | Already used throughout parsers for directive matching |
| Go stdlib `strings` | go1.21+ | String manipulation for pattern translation | Already used in all parser packages |
| Go stdlib `fmt` | go1.21+ | Warning/comment generation | Already used in all parser packages |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| Pydantic v2 | 2.x | Python SDK DetectedVar models | Already used for all IR models in SDK |
| Go stdlib `testing` | go1.21+ | Table-driven tests for cross-reference accuracy | Every variable table needs verification tests |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Go map literals | YAML/JSON config files | Config files add I/O + unmarshalling overhead; map literals are compile-time verified and consistent with existing directive tables |
| regexp for detection | strings.Contains + manual scanning | regexp is cleaner for `$SLURM_\w+` patterns and handles edge cases (word boundaries) |

**Installation:**
No new dependencies required. All work uses Go stdlib and existing Pydantic v2 in the Python SDK.

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/envvar/
    tables.go          # Cross-reference tables (all 6 schedulers)
    tables_test.go     # Verify table completeness and symmetry
    classify.go        # Variable classification (derivable vs runtime-only)
    classify_test.go
    detect.go          # Regex scanner for variable detection in scripts
    detect_test.go
    patterns.go        # Filename pattern tokens (%j, $PBS_JOBID, %J, etc.)
    patterns_test.go
    doc.go             # Package documentation

pkg/hpcparser/ir/
    types.go           # Add DetectedVar struct, DetectedVars field to JobSpec

sdk/hpcparser/src/hpcparser/
    models.py          # Add DetectedVar Pydantic model
    envvar.py          # Pure-Python query API (lookup_variable, list_variables)
    tests/test_envvar.py
```

### Pattern 1: Cross-Reference Table as Bidirectional Map
**What:** A central data structure mapping variable names across schedulers, with each entry containing the canonical name, all scheduler-specific names, classification, and derivable-from field.
**When to use:** Any variable lookup, translation, or detection operation.
**Example:**
```go
// Source: Codebase pattern from existing directive tables
type SchedulerID string

const (
    Slurm       SchedulerID = "slurm"
    PBS         SchedulerID = "pbs"
    LSF         SchedulerID = "lsf"
    GridEngine  SchedulerID = "gridengine"
    HTCondor    SchedulerID = "htcondor"
    LoadLeveler SchedulerID = "loadleveler"
)

type VarClass int

const (
    Derivable  VarClass = iota // Can be computed from JobSpec fields
    RuntimeOnly                // Requires live scheduler state
)

// EnvVarEntry is one row in the cross-reference table.
type EnvVarEntry struct {
    // Canonical is a scheduler-neutral name for the concept (e.g., "job_id").
    Canonical string

    // Names maps scheduler IDs to their variable name for this concept.
    // Missing keys mean the scheduler has no equivalent.
    Names map[SchedulerID]string

    // Class is whether this variable is derivable from JobSpec or runtime-only.
    Class VarClass

    // DerivableFrom is the JobSpec field path if Class == Derivable (e.g., "JobName").
    // Empty string if runtime-only.
    DerivableFrom string

    // Description is a human-readable description of the variable.
    Description string
}

// envVarTable is the exhaustive cross-reference table.
var envVarTable = []EnvVarEntry{
    {
        Canonical:     "job_id",
        Names:         map[SchedulerID]string{
            Slurm: "SLURM_JOB_ID", PBS: "PBS_JOBID",
            LSF: "LSB_JOBID", GridEngine: "JOB_ID",
            HTCondor: "_CONDOR_JOB_ID", LoadLeveler: "LOADL_STEP_ID",
        },
        Class:         RuntimeOnly,
        Description:   "Unique job identifier assigned by the scheduler",
    },
    {
        Canonical:     "job_name",
        Names:         map[SchedulerID]string{
            Slurm: "SLURM_JOB_NAME", PBS: "PBS_JOBNAME",
            LSF: "LSB_JOBNAME", GridEngine: "JOB_NAME",
        },
        Class:         Derivable,
        DerivableFrom: "JobName",
        Description:   "User-assigned name for the job",
    },
    // ... hundreds more entries
}
```

### Pattern 2: Regex-Based Variable Scanner
**What:** A compiled regex per scheduler prefix that scans script body text and returns detected variables with source locations.
**When to use:** During parse, after ScriptBody is assembled.
**Example:**
```go
// Compiled regexes for each scheduler's variable prefix.
var schedulerVarPatterns = map[SchedulerID]*regexp.Regexp{
    Slurm:       regexp.MustCompile(`\$\{?(SLURM_\w+)\}?`),
    PBS:         regexp.MustCompile(`\$\{?(PBS_\w+)\}?`),
    LSF:         regexp.MustCompile(`\$\{?(LSB_\w+|LS_\w+)\}?`),
    GridEngine:  regexp.MustCompile(`\$\{?(SGE_\w+|JOB_ID|JOB_NAME|NSLOTS|NHOSTS|NQUEUES|PE_HOSTFILE)\}?`),
    HTCondor:    regexp.MustCompile(`\$\{?(_CONDOR_\w+)\}?`),
    LoadLeveler: regexp.MustCompile(`\$\{?(LOADL_\w+)\}?`),
}

// DetectedVar represents a scheduler-specific variable found in script text.
type DetectedVar struct {
    Name     string   `json:"name,omitempty"`
    Location SourceLoc `json:"location,omitempty"`
    Class    VarClass `json:"class,omitempty"`
    Scheduler SchedulerID `json:"scheduler,omitempty"`
}
```

### Pattern 3: Filename Pattern Translation Map
**What:** A mapping of output filename tokens between schedulers.
**When to use:** When translating `--output`/`-o`/`-e` directive values.
**Example:**
```go
// FilenameToken maps a scheduler-specific filename substitution pattern.
type FilenameToken struct {
    Canonical string              // e.g., "job_id"
    Tokens    map[SchedulerID]string // e.g., {Slurm: "%j", PBS: "$PBS_JOBID", LSF: "%J"}
}

var filenameTokens = []FilenameToken{
    {Canonical: "job_id",         Tokens: map[SchedulerID]string{Slurm: "%j", LSF: "%J"}},
    {Canonical: "array_job_id",   Tokens: map[SchedulerID]string{Slurm: "%A"}},
    {Canonical: "array_index",    Tokens: map[SchedulerID]string{Slurm: "%a", LSF: "%I"}},
    {Canonical: "job_name",       Tokens: map[SchedulerID]string{Slurm: "%x"}},
    {Canonical: "user_name",      Tokens: map[SchedulerID]string{Slurm: "%u"}},
    {Canonical: "node_name",      Tokens: map[SchedulerID]string{Slurm: "%N"}},
    {Canonical: "task_id",        Tokens: map[SchedulerID]string{Slurm: "%t"}},
}
```

### Anti-Patterns to Avoid
- **Per-scheduler separate tables:** Do NOT build 6 isolated variable lists. Build ONE cross-reference table indexed by canonical name. This makes lookup O(1) and ensures consistency.
- **Hardcoded regex per variable:** Do NOT write individual regex patterns for each of 100+ variables. Use prefix-based patterns (`$SLURM_\w+`) and post-lookup in the table.
- **Modifying Parser interface:** Do NOT add detection methods to the `Parser` or `DetailedParser` interface. Detection runs after parsing, consuming the already-parsed `ScriptBody` string. Keep it as a standalone function.
- **Storing tables in external files:** Do NOT use YAML/JSON config files for variable tables. The existing codebase uses Go map/slice literals for directive tables, and variable tables must follow the same pattern for compile-time verification.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Regex compilation | Custom string scanner | `regexp.MustCompile` with `FindAllStringSubmatchIndex` | Handles `${VAR}` and `$VAR` forms, word boundaries, edge cases |
| Variable name normalization | Manual case comparison | `strings.ToUpper` + map lookup | Consistent, O(1) lookup |
| Bidirectional lookup | Two separate maps | Single `[]EnvVarEntry` with index maps built at init | One source of truth, no sync issues |
| JSON serialization | Custom marshalling | `omitempty` struct tags + standard `encoding/json` | Consistent with all existing IR types |

**Key insight:** The cross-reference table is a data problem, not a code problem. The majority of effort is in compiling accurate, exhaustive variable mappings from official scheduler documentation. The Go code that uses the table is straightforward.

## Common Pitfalls

### Pitfall 1: Grid Engine Variables Without SGE_ Prefix
**What goes wrong:** Grid Engine uses `JOB_ID`, `JOB_NAME`, `NSLOTS`, `NHOSTS`, `PE_HOSTFILE` -- variables without any scheduler-specific prefix. A naive regex scan for `$SGE_*` will miss them entirely.
**Why it happens:** Sun Grid Engine predates the convention of prefixing environment variables with the scheduler name.
**How to avoid:** The Grid Engine detection regex must include an explicit allowlist of unprefixed variables: `JOB_ID`, `JOB_NAME`, `NSLOTS`, `NHOSTS`, `NQUEUES`, `PE`, `PE_HOSTFILE`, `QUEUE`, `REQUEST`, `RESTARTED`, `TMPDIR`, `ARC`. Be careful not to false-positive on common variables like `HOME`, `USER`, `PATH` -- those are not Grid-Engine-specific.
**Warning signs:** Grid Engine variable detection tests returning zero results.

### Pitfall 2: HTCondor Uses $(Macro) Not $ENV Syntax
**What goes wrong:** HTCondor submit files use `$(ClusterId)`, `$(ProcId)`, `$(Process)` macro substitution syntax in submit file directives, but `_CONDOR_*` environment variables in running jobs. These are two different mechanisms.
**Why it happens:** HTCondor's submit file macros are resolved before job execution; they are not environment variables at all.
**How to avoid:** Detection must handle both: `$(...)` macros in submit file content AND `$_CONDOR_*` variables in script bodies. The cross-reference table needs entries for both forms with clear annotations.
**Warning signs:** HTCondor filename pattern translation fails or misidentifies macro syntax.

### Pitfall 3: PBS Uses $PBS_JOBID in Filenames, Not Percent-Tokens
**What goes wrong:** Unlike Slurm (`%j`) and LSF (`%J`), PBS does NOT have special percent-token syntax for output filenames. Instead, PBS uses the literal environment variable `$PBS_JOBID` in the `-o`/`-e` directive values. Attempting to find a `%`-based token for PBS will fail.
**Why it happens:** PBS resolves environment variables in directive values at submission time.
**How to avoid:** The filename pattern translation must understand that for PBS/Grid Engine/LoadLeveler, the "pattern token" IS the environment variable itself (e.g., `$PBS_JOBID`), while Slurm and LSF have separate percent-token syntax.
**Warning signs:** Filename pattern translation produces `%j` for PBS output, which is meaningless.

### Pitfall 4: False Positives in Variable Detection
**What goes wrong:** A script uses `$SLURM_TMPDIR` in a comment or inside single quotes, and the detector reports it as a used variable.
**Why it happens:** Naive regex scanning doesn't distinguish between active code and comments/strings.
**How to avoid:** At minimum, skip lines that are pure comments (`^\s*#`). Single-quoted strings (`'...'`) prevent shell variable expansion, so variables inside them are not actually used. Double-quoted strings DO expand variables, so those should be detected. Per the CONTEXT.md, single-quote handling is Claude's discretion -- recommend skipping single-quoted content for accuracy, which is a simple regex substitution before scanning.
**Warning signs:** Detection reports variables from comment blocks or example text.

### Pitfall 5: Compound Filename Patterns
**What goes wrong:** A pattern like `output-%A_%a.log` contains TWO tokens (`%A` and `%a`). A naive single-pass replacement might corrupt the second token if the first replacement introduces characters matching the second pattern.
**Why it happens:** Sequential string replacement with overlapping patterns.
**How to avoid:** Use `regexp.ReplaceAllStringFunc` or process tokens longest-first. Better yet, replace all tokens in a single pass by building a combined regex of all known tokens.
**Warning signs:** `%A_%a` translates incorrectly or partially.

### Pitfall 6: LoadLeveler Step Variables vs Job Variables
**What goes wrong:** LoadLeveler has a step-based model where `LOADL_STEP_ID` identifies a step within a job, not the job itself. Mapping `LOADL_STEP_ID` directly to `SLURM_JOB_ID` is semantically incorrect -- it should map to a combination of job+step.
**Why it happens:** LoadLeveler's job model is structurally different from other schedulers.
**How to avoid:** Document this semantic gap in the cross-reference table. Flag the mapping with a note that LoadLeveler step != Slurm job. The `LOADL_JOB_NAME` maps cleanly but `LOADL_STEP_ID` should be flagged as approximate.
**Warning signs:** Users get unexpected results when translating LoadLeveler scripts.

## Code Examples

### Cross-Reference Table Lookup
```go
// Source: Designed for this codebase pattern
// Lookup builds index maps at init for O(1) access.
type VarTable struct {
    entries    []EnvVarEntry
    byCanonical map[string]*EnvVarEntry
    // bySchedulerVar maps "slurm:SLURM_JOB_ID" -> entry
    bySchedulerVar map[string]*EnvVarEntry
}

func NewVarTable(entries []EnvVarEntry) *VarTable {
    t := &VarTable{
        entries:        entries,
        byCanonical:    make(map[string]*EnvVarEntry, len(entries)),
        bySchedulerVar: make(map[string]*EnvVarEntry, len(entries)*3),
    }
    for i := range entries {
        e := &entries[i]
        t.byCanonical[e.Canonical] = e
        for sched, name := range e.Names {
            key := string(sched) + ":" + name
            t.bySchedulerVar[key] = e
        }
    }
    return t
}

// Lookup finds the cross-reference entry for a variable from a specific scheduler.
func (t *VarTable) Lookup(scheduler SchedulerID, varName string) (*EnvVarEntry, bool) {
    key := string(scheduler) + ":" + varName
    e, ok := t.bySchedulerVar[key]
    return e, ok
}

// Translate returns the equivalent variable name in the target scheduler.
// Returns ("", false) if no equivalent exists.
func (t *VarTable) Translate(fromSched, toSched SchedulerID, varName string) (string, bool) {
    e, ok := t.Lookup(fromSched, varName)
    if !ok {
        return "", false
    }
    target, ok := e.Names[toSched]
    return target, ok
}
```

### Variable Detection in Script Body
```go
// Source: Pattern consistent with existing parser detection (e.g., DetectWorkloadType)
func DetectVars(scriptBody string, sourceScheduler SchedulerID) []ir.DetectedVar {
    pattern, ok := schedulerVarPatterns[sourceScheduler]
    if !ok {
        return nil
    }

    var detected []ir.DetectedVar
    lines := strings.Split(scriptBody, "\n")
    for lineIdx, line := range lines {
        trimmed := strings.TrimSpace(line)
        // Skip comment-only lines
        if strings.HasPrefix(trimmed, "#") {
            continue
        }
        // Remove single-quoted strings (shell does not expand vars in single quotes)
        cleaned := singleQuoteRegex.ReplaceAllString(line, "")

        matches := pattern.FindAllStringSubmatchIndex(cleaned, -1)
        for _, match := range matches {
            varName := cleaned[match[2]:match[3]]
            col := match[0] + 1 // 1-based column

            entry, found := globalTable.Lookup(sourceScheduler, varName)
            class := RuntimeOnly
            if found {
                class = entry.Class
            }

            detected = append(detected, ir.DetectedVar{
                Name:      varName,
                Scheduler: string(sourceScheduler),
                Class:     int(class),
                Location: ir.SourceLoc{
                    Line:   lineIdx + 1,
                    Column: col,
                },
            })
        }
    }
    return detected
}

var singleQuoteRegex = regexp.MustCompile(`'[^']*'`)
```

### DetectedVar IR Type Addition
```go
// Source: Pattern consistent with ir/types.go existing fields
// In ir/types.go, add to JobSpec:

// DetectedVars lists scheduler-specific environment variables found in
// the script body. Each entry includes the variable name, its source
// location, and its classification (derivable or runtime-only).
DetectedVars []DetectedVar `json:"detected_vars,omitempty" yaml:"detected_vars,omitempty"`

// DetectedVar represents a scheduler-specific environment variable
// found during script body analysis.
type DetectedVar struct {
    // Name is the variable name (e.g., "SLURM_JOB_ID").
    Name string `json:"name,omitempty"`

    // Scheduler identifies which scheduler this variable belongs to.
    Scheduler string `json:"scheduler,omitempty"`

    // Location is where the variable was found in the script.
    Location SourceLoc `json:"location,omitempty"`

    // Class is the variable classification: 0=derivable, 1=runtime-only.
    Class int `json:"class,omitempty"`
}
```

### Python SDK Query API
```python
# Source: Pattern consistent with sdk/hpcparser/src/hpcparser/models.py
# In sdk/hpcparser/src/hpcparser/envvar.py

# Pure-Python implementation (no Go binary call needed for static table lookups)
from typing import Dict, List, Optional

# Mirror of Go envvar table - kept in sync manually or via code generation
_CROSS_REF: Dict[str, Dict[str, str]] = {
    "job_id": {"slurm": "SLURM_JOB_ID", "pbs": "PBS_JOBID", "lsf": "LSB_JOBID",
               "gridengine": "JOB_ID", "htcondor": "_CONDOR_JOB_ID",
               "loadleveler": "LOADL_STEP_ID"},
    "job_name": {"slurm": "SLURM_JOB_NAME", "pbs": "PBS_JOBNAME",
                 "lsf": "LSB_JOBNAME", "gridengine": "JOB_NAME"},
    # ... more entries
}

def lookup_variable(var_name: str, *, target: str) -> Optional[str]:
    """Look up the equivalent variable name in a target scheduler.

    Args:
        var_name: Source variable name (e.g., 'SLURM_JOB_ID')
        target: Target scheduler (e.g., 'pbs')

    Returns:
        Equivalent variable name or None if no mapping exists.
    """
    # Find which canonical entry contains this var_name
    for canonical, names in _CROSS_REF.items():
        for sched, name in names.items():
            if name == var_name:
                return names.get(target)
    return None
```

## Filename Pattern Token Cross-Reference

Verified from official documentation:

| Concept | Slurm | PBS | LSF | Grid Engine | HTCondor | LoadLeveler |
|---------|-------|-----|-----|-------------|----------|-------------|
| Job ID | `%j` | `$PBS_JOBID` (in value) | `%J` | `$JOB_ID` (in value) | `$(ClusterId)` | `$(jobid)` |
| Array Job ID | `%A` | N/A | N/A | N/A | N/A | N/A |
| Array Index | `%a` | `$PBS_ARRAY_INDEX` (in value) | `%I` | `$SGE_TASK_ID` (in value) | `$(ProcId)` | `$(stepid)` |
| Job Name | `%x` | N/A | N/A | N/A | N/A | N/A |
| User Name | `%u` | N/A | N/A | N/A | N/A | N/A |
| Node Name | `%N` | N/A | N/A | N/A | `$(Node)` | `$(hostname)` |
| Task ID | `%t` | N/A | N/A | N/A | N/A | N/A |

Key insight: Slurm and LSF use percent-token syntax in output directives. PBS, Grid Engine, and LoadLeveler use shell variable or macro expansion in directive values. HTCondor uses `$(Macro)` syntax. Translation must account for these fundamentally different mechanisms.

## Key Environment Variable Cross-Reference (Core Subset)

| Canonical | Slurm | PBS | LSF | Grid Engine | HTCondor | LoadLeveler | Class |
|-----------|-------|-----|-----|-------------|----------|-------------|-------|
| job_id | SLURM_JOB_ID | PBS_JOBID | LSB_JOBID | JOB_ID | _CONDOR_JOB_AD* | LOADL_STEP_ID | runtime |
| job_name | SLURM_JOB_NAME | PBS_JOBNAME | LSB_JOBNAME | JOB_NAME | -- | LOADL_JOB_NAME | derivable(JobName) |
| queue | SLURM_JOB_PARTITION | PBS_QUEUE | LSB_QUEUE | QUEUE | -- | LOADL_CLASS | derivable(Queue) |
| node_count | SLURM_JOB_NUM_NODES | PBS_NUM_NODES | -- | NHOSTS | -- | -- | derivable(Resources.NodeCount) |
| ntasks | SLURM_NTASKS | -- | LSB_DJOB_NUMPROC | NSLOTS | -- | LOADL_TOTAL_TASKS | derivable(Resources.CpuCount) |
| array_task_id | SLURM_ARRAY_TASK_ID | PBS_ARRAY_INDEX | LSB_JOBINDEX | SGE_TASK_ID | $(ProcId) | $(stepid) | runtime |
| array_job_id | SLURM_ARRAY_JOB_ID | PBS_ARRAY_ID | -- | -- | $(ClusterId) | $(jobid) | runtime |
| submit_dir | SLURM_SUBMIT_DIR | PBS_O_WORKDIR | LS_SUBCWD | SGE_O_WORKDIR | _CONDOR_JOB_IWD | -- | runtime |
| nodefile | SLURM_JOB_NODELIST | PBS_NODEFILE | LSB_HOSTS | PE_HOSTFILE | _CONDOR_MACHINE_AD | LOADL_HOSTFILE | runtime |
| tmpdir | SLURM_TMPDIR | TMPDIR | -- | TMPDIR | _CONDOR_SCRATCH_DIR | -- | runtime |
| gpus | SLURM_GPUS_ON_NODE | -- | -- | -- | CUDA_VISIBLE_DEVICES | -- | runtime |

*Note: HTCondor exposes job attributes through ClassAd files rather than individual environment variables. `_CONDOR_JOB_AD` contains the path to the job's ClassAd file.

## Discretion Decisions (Researcher Recommendations)

### Scan Scope: Directives + Script Body
**Recommendation:** Scan BOTH directive values and script body.
**Rationale:** Filename patterns like `output-%j.out` appear in directive values (`--output`), while `$SLURM_JOB_ID` appears in script body. Missing either would be incomplete. Directive values are already parsed and available in `OutputFile`/`ErrorFile` fields. Cost is negligible.

### Single-Quoted String Handling: Skip
**Recommendation:** Remove single-quoted string content before scanning.
**Rationale:** Shell does not expand variables inside single quotes. A simple `'[^']*'` regex replacement is cheap and eliminates false positives. This is worth the minimal complexity.

### CLI Variable Lookup Command: Yes, add it
**Recommendation:** Add `hpcparser envvar lookup SLURM_JOB_ID --target pbs` subcommand.
**Rationale:** Low implementation cost (calls into envvar package), high user value for ad-hoc script migration. Users frequently need this in interactive workflows.

### JSON Parse Output: Include DetectedVars
**Recommendation:** Include `detected_vars` in JSON output (with `omitempty` so it's absent when empty).
**Rationale:** Already using `omitempty` on all fields. Zero cost when no vars detected. Valuable for tooling that consumes parse output.

### Python Query API: Pure-Python table
**Recommendation:** Implement as pure-Python dict lookup, not Go binary call.
**Rationale:** The cross-reference table is static data. Calling the Go binary for a dict lookup adds 50-100ms process spawn overhead for zero benefit. The table can be kept in sync via a code generation script or manual sync (table changes infrequently).

### Variable Table Documentation: Inline comments only
**Recommendation:** Each entry in the Go table gets a one-line comment. No separate documentation file.
**Rationale:** Keeps documentation co-located with data. The table IS the documentation.

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Manual variable lookup in man pages | Cross-reference tables in code | This phase | Enables automated translation |
| No variable detection in scripts | Always-on regex scan during parse | This phase | Feeds Phase 19 script generation |

**Deprecated/outdated:**
- LoadLeveler: IBM discontinued LoadLeveler in favor of LSF. Documentation is increasingly hard to find. Variable table will be best-effort based on available docs. Flag as MEDIUM confidence.
- Grid Engine: Oracle discontinued commercial Grid Engine. Open Grid Scheduler and Son of Grid Engine forks exist with slight variable differences. Focus on the common subset (JOB_ID, SGE_TASK_ID, NSLOTS, etc.).

## Open Questions

1. **Complete LoadLeveler variable list**
   - What we know: LOADL_STEP_ID, LOADL_PROCESSOR_LIST, LOADL_TOTAL_TASKS, LOADL_HOSTFILE, LOADL_JOB_NAME are confirmed
   - What's unclear: IBM's official docs are behind paywalls/retired. Cannot verify exhaustive list.
   - Recommendation: Document known variables, mark LoadLeveler table as MEDIUM confidence, note gaps. Add variables as users report them.

2. **HTCondor ClassAd attribute access pattern**
   - What we know: HTCondor sets `_CONDOR_JOB_AD` (path to ClassAd file) rather than individual env vars for most job attributes. Users read specific attributes via `condor_config_val` or parsing the ClassAd file.
   - What's unclear: Whether users commonly reference ClassAd attributes as environment variables in scripts, or if they're always accessed programmatically.
   - Recommendation: Map the handful of direct `_CONDOR_*` env vars. For ClassAd attributes, list them in the table with a "classad" annotation but don't try to detect `$(...)` macro references in script bodies (those are submit-file-only).

3. **Grid Engine unprefixed variable ambiguity**
   - What we know: `JOB_ID`, `JOB_NAME`, `TMPDIR` are also common non-scheduler variables.
   - What's unclear: How to avoid false positives when detecting Grid Engine variables in scripts that might also be targeting other schedulers.
   - Recommendation: Only detect unprefixed Grid Engine variables when `SourceScheduler == "gridengine"`. When source is unknown, only detect `SGE_*` prefixed variables.

## Sources

### Primary (HIGH confidence)
- [Slurm sbatch official docs](https://slurm.schedmd.com/sbatch.html) - Environment variables, filename patterns
- [Sun N1 Grid Engine 6.1 User's Guide](https://docs.oracle.com/cd/E19957-01/820-0699/chp4-21/index.html) - Complete GE variable list
- [IBM Spectrum LSF 10.1.0 docs](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=variables-environment-variable-reference) - LSB_* variable reference
- [HTCondor Manual 25.x](https://htcondor.readthedocs.io/en/25.x/users-manual/env-of-job.html) - _CONDOR_* variables and job environment
- [NASA HECC PBS Environment Variables](https://www.nas.nasa.gov/hecc/support/kb/pbs-environment-variables_178.html) - PBS variable list
- Existing codebase: `pkg/hpcparser/ir/types.go`, `pkg/hpcparser/schedulers/*/types.go` - Directive table patterns

### Secondary (MEDIUM confidence)
- [Sheffield HPC Slurm Variables](https://docs.hpc.shef.ac.uk/en/latest/referenceinfo/scheduler/SLURM/SLURM-environment-variables.html) - Additional Slurm variables confirmed
- [BSC LSF 9.1.2 docs](https://www.bsc.es/support/LSF/9.1.2/lsf_config_ref/lsf_envars_job_exec.html) - LSF job execution variables
- [IBM LoadLeveler 5.1.0 docs](https://www.ibm.com/docs/en/loadleveler/5.1.0?topic=reference-loadleveler-variables) - LoadLeveler variable reference (could not fetch full content)

### Tertiary (LOW confidence)
- LoadLeveler variable list from LONI/HPC site docs (sites partially offline)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - No new dependencies, pure Go stdlib + existing patterns
- Architecture: HIGH - Follows established codebase patterns (directive tables, IR types, Python models)
- Cross-reference tables (Slurm, PBS, LSF, GE): HIGH - Official documentation verified
- Cross-reference tables (HTCondor): MEDIUM - ClassAd vs env var distinction requires careful handling
- Cross-reference tables (LoadLeveler): MEDIUM - Limited documentation availability
- Pitfalls: HIGH - Based on verified scheduler documentation differences
- Filename patterns: HIGH - Verified from official sbatch, bsub, qsub docs

**Research date:** 2026-03-12
**Valid until:** 2026-04-12 (stable domain -- scheduler env vars change very rarely)
