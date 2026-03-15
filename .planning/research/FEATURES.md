# Feature Landscape: Array Jobs, Dependency Graphs, and WASM

**Domain:** HPC script parser -- subsequent milestone features
**Researched:** 2026-03-15
**Overall confidence:** HIGH (array/dependency syntax is stable, well-documented across all 6 schedulers)

## Current State

The existing IR stores array jobs as `ArrayIndex string` and dependencies as `Dependencies []string`. Both are unparsed strings -- no structured representation, no cross-scheduler normalization, no validation. The codebase already has a strong AST pattern established with `ConstraintExpr`, `Chunk`, `Placement`, and `ResourceRequirement` that should be followed for consistency.

---

## Table Stakes

Features users expect. Missing = product feels incomplete for this milestone.

### ARRAY-01: Parse Array Syntax Into Structured ArraySpec (All 6 Schedulers)

| Scheduler | Directive | Range | Step | Throttle | Notes |
|-----------|-----------|-------|------|----------|-------|
| **Slurm** | `--array` / `-a` | `0-99` | `0-15:2` | `0-99%4` | Comma-separated lists: `1,3,5,7`. Combined: `0-100:10%4` |
| **PBS Pro** | `-J` | `1-100` | `1-100:2` | N/A (no throttle in PBS Pro) | Torque uses `-t` with `%` throttle. PBS Pro `-J` has no throttle. |
| **LSF** | `-J "name[range]"` | `[1-100]` | N/A (no step in standard LSF) | `[1-100]%10` | Array spec embedded in job name. Must parse name vs index separately. |
| **SGE** | `-t` | `1-100` | `1-100:2` | Separate `-tc N` directive | Throttle is a distinct directive, not inline. `SGE_TASK_ID` env var. |
| **HTCondor** | `queue N` | Implicit `0..N-1` | N/A | N/A | Also: `queue var matching pattern`, `queue var from file`, `queue var in (list)`. Fundamentally different model. |
| **LoadLeveler** | `#@ step_name` | N/A | N/A | N/A | No true array jobs. Uses multi-step jobs with `#@ queue` separators. Not directly equivalent. |

**Why expected:** The parser already captures `ArrayIndex` as a raw string. Users upgrading expect structured parsing that enables cross-scheduler translation of array jobs.

**Complexity:** Medium-High. Each scheduler has different syntax. HTCondor and LoadLeveler are fundamentally different models from the range-based approach.

**Dependencies:** Extends existing `JobSpec.ArrayIndex` field. Must add `ArraySpec` struct to `ir/` package.

**Confidence:** HIGH -- syntax verified against official Slurm, PBS, LSF, SGE docs and existing test fixtures in the codebase.

---

### ARRAY-02: Structured ArraySpec IR Type

Replace `ArrayIndex string` with a structured type following the established `ConstraintExpr` AST pattern.

```go
// ArraySpec represents a parsed array/task-array specification.
type ArraySpec struct {
    // Ranges holds one or more index ranges (supports comma-separated in Slurm).
    Ranges []ArrayRange `json:"ranges" yaml:"ranges"`

    // Throttle is the max concurrent tasks (0 = unlimited).
    // Slurm: %N suffix. LSF: %N suffix. SGE: separate -tc directive.
    Throttle int `json:"throttle,omitempty" yaml:"throttle,omitempty"`

    // Raw is the original directive value for round-trip preservation.
    Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

// ArrayRange represents a single contiguous range or explicit index.
type ArrayRange struct {
    Start int `json:"start" yaml:"start"`
    End   int `json:"end" yaml:"end"`     // Same as Start for single index
    Step  int `json:"step,omitempty" yaml:"step,omitempty"` // 0 or 1 = every index
}
```

**Why expected:** Without structured parsing, downstream consumers cannot translate array specs between schedulers. A string is opaque.

**Complexity:** Medium. The struct is straightforward. Parsing each scheduler's syntax into it is the work.

**Dependencies:** None (new type in `ir/` package). Must update `JobSpec` to add `ArraySpec *ArraySpec` alongside keeping `ArrayIndex string` for backward compat during transition.

---

### DEP-01: Parse Dependency Syntax Into Structured DependencySpec (All 6 Schedulers)

| Scheduler | Directive | Types | ID Format | Operators |
|-----------|-----------|-------|-----------|-----------|
| **Slurm** | `--dependency` / `-d` | `afterok`, `afternotok`, `afterany`, `aftercorr`, `after`, `singleton` | Numeric job IDs, colon-separated | Comma separates multiple conditions |
| **PBS** | `-W depend=` | `afterok`, `afternotok`, `afterany`, `before`, `beforeok`, `beforenotok`, `afterokarray` | `jobid.server` format, colon-separated | Single expression per type |
| **LSF** | `-w` | `done()`, `exit()`, `ended()`, `started()` | Job ID or job name (wildcards `*` allowed) | Boolean: `&&`, `||`, `!` -- full expression language |
| **SGE** | `-hold_jid`, `-hold_jid_ad` | Hold until complete (implicit afterok) | Job names or patterns | Comma-separated list. `-hold_jid_ad` for array-task-to-array-task deps. |
| **HTCondor** | DAGMan `PARENT/CHILD` | DAG edges (implicit afterok) | Job names within DAG | `PARENT A B CHILD C D` creates edges |
| **LoadLeveler** | `#@ dependency` | Step-level within a job | Step names | Return-code-based conditions |

**Why expected:** Dependencies are already captured as `[]string` but not structured. Cross-scheduler translation requires understanding the semantics, not just the raw text.

**Complexity:** HIGH. LSF's `-w` is a full boolean expression language requiring a real parser (not just string splitting). Slurm has 6+ dependency types. HTCondor's DAGMan is a graph, not a list.

**Dependencies:** Existing `dagman.go` already parses DAG structure into Extensions. This feature should unify the representation.

**Confidence:** HIGH -- syntax verified against official docs and existing test fixtures.

---

### DEP-02: Structured DependencyExpr IR Type

```go
// DependencyType is the condition under which a dependency is satisfied.
type DependencyType string

const (
    DepAfterOK      DependencyType = "afterok"       // Success (Slurm, PBS, SGE -hold_jid)
    DepAfterFail    DependencyType = "afterfail"      // Failure (Slurm afternotok, PBS afternotok, LSF exit())
    DepAfterAny     DependencyType = "afterany"       // Any termination (Slurm, PBS, LSF ended())
    DepAfterStart   DependencyType = "afterstart"     // Started (LSF started())
    DepAfterCorr    DependencyType = "aftercorr"      // Corresponding array task (Slurm, SGE -hold_jid_ad)
    DepSingleton    DependencyType = "singleton"       // Same name/user uniqueness (Slurm only)
    DepBefore       DependencyType = "before"          // PBS reverse dependency
    DepBeforeOK     DependencyType = "beforeok"        // PBS reverse on success
    DepBeforeFail   DependencyType = "beforefail"      // PBS reverse on failure
)

// DependencyExpr is a node in a dependency expression tree.
// Simple cases: single Dep node with Type + Targets.
// LSF complex cases: Op node with And/Or combining sub-expressions.
type DependencyExpr struct {
    // Op combines children (empty for leaf dependency nodes).
    Op DependencyOp `json:"op,omitempty" yaml:"op,omitempty"`

    // Type is the dependency condition for leaf nodes.
    Type DependencyType `json:"type,omitempty" yaml:"type,omitempty"`

    // Targets are job IDs or names this dependency references.
    Targets []string `json:"targets,omitempty" yaml:"targets,omitempty"`

    // Negate is true for LSF !done() style negation.
    Negate bool `json:"negate,omitempty" yaml:"negate,omitempty"`

    // Children for compound expressions (LSF boolean logic).
    Children []*DependencyExpr `json:"children,omitempty" yaml:"children,omitempty"`

    // Raw is the original dependency string (root node only).
    Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}

type DependencyOp string

const (
    DepOpAnd DependencyOp = "and"
    DepOpOr  DependencyOp = "or"
)
```

**Why expected:** The existing `ConstraintExpr` AST pattern works perfectly here. LSF dependencies are boolean expressions (AND, OR, NOT with function-call syntax), which maps naturally to the tree structure.

**Complexity:** Medium for the type definition. The parsing of LSF `-w` expressions is the hard part (see DEP-01).

**Dependencies:** None (new type in `ir/` package). Replaces `Dependencies []string`.

---

### ARRAY-03: Cross-Scheduler Array Spec Translation

Generate correct array syntax when converting between schedulers. Key translations:

| From | To | Translation Notes |
|------|----|-------------------|
| Slurm `--array=0-99%4` | PBS `-J 0-99` | PBS Pro has no throttle -- emit diagnostic warning about lost throttle |
| Slurm `--array=1,3,5,7` | SGE `-t 1-7:2` | If comma list is arithmetic sequence, compress to range:step |
| Slurm `--array=0-99%4` | LSF `-J "name[0-99]%4"` | Must embed in job name brackets |
| SGE `-t 1-100` + `-tc 10` | Slurm `--array=1-100%10` | Merge two directives into one |
| HTCondor `queue 100` | Slurm `--array=0-99` | Translate count to 0-based range |
| LoadLeveler multi-step | Any | NOT TRANSLATABLE as array job. Emit error/warning. |

**Why expected:** The parser already does cross-scheduler translation for resources, constraints, environment vars. Array jobs are a gap.

**Complexity:** Medium. Most translations are straightforward arithmetic. LoadLeveler is the odd one out.

**Dependencies:** Requires ARRAY-01 and ARRAY-02. Extends existing generator infrastructure.

---

### DEP-03: Cross-Scheduler Dependency Translation

| From | To | Translation Notes |
|------|----|-------------------|
| Slurm `afterok:123` | PBS `-W depend=afterok:123` | Direct mapping |
| Slurm `afterok:123` | LSF `-w "done(123)"` | Map type to function name |
| Slurm `afternotok:123` | LSF `-w "exit(123)"` | Map type to function name |
| Slurm `singleton` | LSF/PBS | No direct equivalent. Emit warning. |
| LSF `done(A) && exit(B)` | Slurm `afterok:A,afternotok:B` | Flatten boolean tree to comma list (only if all-AND) |
| LSF `done(A) \|\| done(B)` | Slurm | CANNOT translate OR semantics. Slurm deps are all-AND. Emit error. |
| SGE `-hold_jid name` | Slurm `--dependency=afterok:ID` | Name-to-ID resolution not possible at parse time. Preserve name. |
| HTCondor DAGMan | Any | DAG is multi-job workflow, not single-job dependency. Different abstraction level. |

**Why expected:** Completing the cross-scheduler story. Without this, array+dependency scripts cannot be translated.

**Complexity:** HIGH. LSF OR-dependencies have no Slurm equivalent. DAGMan is a fundamentally different abstraction.

**Dependencies:** Requires DEP-01 and DEP-02.

---

### GEN-01: Script Generation for Array Specs

All 6 generators must emit correct array directives from `ArraySpec`.

**Complexity:** Medium. Inverse of parsing -- serialize the struct back to scheduler-specific syntax.

**Dependencies:** Requires ARRAY-02. Extends existing generator infrastructure.

---

### GEN-02: Script Generation for Dependency Specs

All 6 generators must emit correct dependency directives from `DependencyExpr`.

**Complexity:** Medium-High. LSF expression serialization needs parenthesization logic (similar to `ConstraintExpr.String()`).

**Dependencies:** Requires DEP-02. Extends existing generator infrastructure.

---

### COV-01: Coverage Matrix for Array and Dependency Fields

Extend the existing coverage matrix to track array and dependency parsing/generation across all schedulers.

**Complexity:** Low. Pattern already exists in `coverage.go` files for each scheduler.

**Dependencies:** Requires ARRAY-01 and DEP-01 to be parseable.

---

## Differentiators

Features that set the product apart. Not expected but valued.

### DIFF-01: Array Index Expansion and Validation

Expand an `ArraySpec` to its full list of indices for validation purposes. Detect issues like:
- Array size exceeding common cluster limits (Slurm `MaxArraySize` default 1001)
- Step size producing no valid indices (e.g., `5-3:2`)
- Throttle exceeding array size (wasteful, not harmful)
- Empty ranges after expansion
- 0-based vs 1-based index confusion when translating

```go
func (a *ArraySpec) Expand() []int      // Returns all valid indices
func (a *ArraySpec) Count() int          // Total task count without expanding
func (a *ArraySpec) Validate() []string  // Returns list of warnings
```

**Value proposition:** No other HPC parser validates array specs semantically. This catches common user errors before submission.

**Complexity:** Low. Pure arithmetic.

**Dependencies:** Requires ARRAY-02.

---

### DIFF-02: Dependency Graph Cycle Detection

When multiple job scripts are parsed together (workflow mode), detect cycles in the dependency graph.

**Value proposition:** Catching circular dependencies before submission saves hours of debugging failed pipelines.

**Complexity:** Medium. Standard topological sort / DFS cycle detection.

**Dependencies:** Requires DEP-02. Requires a "workflow" or "multi-script" parsing mode.

---

### DIFF-03: LSF Dependency Expression Parser (Full Boolean Logic)

LSF `-w` supports a real expression language: `done(123) && (exit(456) || ended(789))`. This requires a proper recursive descent parser, not string splitting.

**Value proposition:** LSF is heavily used in finance and pharma HPC. Correct parsing of complex dependency expressions is rare in tooling.

**Complexity:** HIGH. Need tokenizer + recursive descent parser for the expression grammar:
```
expr      = term (("&&" | "||") term)*
term      = "!" term | atom
atom      = func_call | "(" expr ")"
func_call = ("done" | "exit" | "ended" | "started") "(" job_ref ["," exit_code] ")"
job_ref   = number | name | name "*"
```

LSF also supports:
- Wildcard matching in job names: `done(jobA*)` matches all jobs starting with "jobA"
- Exit code conditions: `exit(123, !=0)` or `exit(123, ==5)`
- Negation: `!done(123)` (job has NOT completed successfully)

**Dependencies:** Requires DEP-02.

---

### DIFF-04: HTCondor Advanced Queue Parsing

Beyond `queue N`, HTCondor supports:
- `queue var matching <pattern>` -- file glob expansion
- `queue var from <file>` -- read list from file
- `queue var in (list)` -- inline list
- `queue var1, var2 from <file>` -- multi-variable from file

These create array-like behavior but with heterogeneous per-task variable bindings, which is fundamentally richer than numeric index ranges.

**Value proposition:** Most tools only handle `queue N`. Supporting the full queue syntax handles real-world HTCondor submit files.

**Complexity:** Medium-High. The `matching` form requires understanding file glob patterns. The `from` form references external files. The variable binding model differs from numeric arrays.

**Dependencies:** Requires ARRAY-02. May need an `ArraySpec` extension or separate `CondorQueueSpec` type.

**Recommendation:** Model HTCondor's queue as a separate `QueueSpec` field in Extensions for the advanced forms, and map the simple `queue N` case to the standard `ArraySpec` with range `0..N-1`. The advanced forms should NOT be forced into `ArraySpec` -- they are a different abstraction.

---

### DIFF-05: WASM Parser Playground

Compile the Go parser to WebAssembly and serve it in a browser-based playground where users can:
1. Paste an HPC script
2. See parsed `JobSpec` output in real-time
3. Select a target scheduler and see the translated script
4. View diagnostics, warnings, and coverage

**Value proposition:** Zero-install demo of the parser. Marketing tool. Instant try-before-you-install. No existing HPC parser offers a browser-based WASM playground.

**Complexity:** Medium.
- Go compiles to WASM via `GOOS=js GOARCH=wasm go build`
- Expose `Parse()` and `Generate()` via `syscall/js.FuncOf()` + `js.Global().Set()`
- Include `wasm_exec.js` glue from Go SDK
- Build minimal HTML/JS/CSS frontend (single page)
- WASM binary size will be ~5-15MB (Go WASM is not small)

**Architecture pattern (verified from Go template playground, Permify playground):**
```
[Browser] --paste script--> [JS Frontend]
    |
    v
[Go WASM Module via syscall/js]
    |-- Parse(script) -> JobSpec JSON
    |-- Generate(jobspec, targetScheduler) -> script string
    |-- Detect(script) -> scheduler name
    |
    v
[JS Frontend] --render--> [Output Panel]
```

**Key implementation details:**
- `syscall/js` is marked EXPERIMENTAL in Go stdlib but is widely used in production Go WASM apps
- Go WASM requires a persistent goroutine (`select {}`) to keep the module alive in the browser
- No filesystem access in browser -- all parsing must work on string input (already the case)
- Web Workers recommended to avoid blocking main thread during large script parsing
- The `wasm_exec.js` file from `$GOROOT/misc/wasm/` provides the JS-to-Go bridge
- Functions are registered via `js.Global().Set("parse", js.FuncOf(parseWrapper))` and become globally callable from JavaScript

**WASM build command:**
```bash
GOOS=js GOARCH=wasm go build -o hpcparser.wasm ./cmd/wasm-playground/
```

**Size optimization options:**
- TinyGo produces much smaller WASM (~1-3MB vs 5-15MB for standard Go)
- `wasm-opt` from Binaryen can reduce size further
- Gzip/Brotli compression brings transfer size to ~1-3MB

**Dependencies:** Core parser must be cleanly separated from any OS-specific code (it already is). No dependency on file I/O for parsing.

---

### DIFF-06: Diagnostic Suggestions for Array/Dependency Directives

Extend the existing suggestion engine to provide smart fixes for common array/dependency mistakes:
- "Did you mean `--array=0-99` instead of `--array=0:99`?" (colon vs dash confusion)
- "PBS `-J` does not support throttle. Use separate resource limits instead." (when translating from Slurm)
- "SGE array throttle uses `-tc` as a separate directive, not inline with `-t`."
- "Slurm `singleton` has no equivalent in PBS. Job will run without dependency constraint."
- "LSF OR-dependency (`||`) cannot be translated to Slurm. All Slurm dependencies are AND-combined."

**Value proposition:** Actionable diagnostics during cross-scheduler translation. Saves users from silent data loss.

**Complexity:** Medium. Extends existing diagnostic infrastructure.

**Dependencies:** Requires ARRAY-01 and DEP-01.

---

### DIFF-07: LoadLeveler Multi-Step Job Parsing

LoadLeveler does not have array jobs but has multi-step jobs with inter-step dependencies. A job command file can contain multiple `#@ queue` blocks, each defining a separate step with its own resources, and steps can be linked via `#@ dependency`.

```bash
# @ step_name = preprocess
# @ class = short
# @ wall_clock_limit = 00:30:00
# @ queue

# @ step_name = simulate
# @ dependency = (preprocess == 0)
# @ class = compute
# @ node = 16
# @ wall_clock_limit = 04:00:00
# @ queue

# @ step_name = postprocess
# @ dependency = (simulate >= 0) && (simulate <= 4)
# @ class = short
# @ wall_clock_limit = 01:00:00
# @ queue
```

The `dependency` expression uses step names and return code comparisons with `==`, `!=`, `>=`, `<=`, `>`, `<`, combined with `&&` and `||`.

**Value proposition:** Properly handling LoadLeveler's unique multi-step model rather than silently ignoring or misrepresenting it.

**Complexity:** Medium-High. Requires parsing multi-step jobs into separate `JobSpec` instances with inter-step dependency edges.

**Dependencies:** DEP-02 for the dependency model. May need `[]JobSpec` or `WorkflowSpec` wrapper type.

---

## Anti-Features

Features to explicitly NOT build. Common mistakes in this domain.

### ANTI-01: Do NOT Resolve Job IDs at Parse Time

Dependencies reference job IDs (`afterok:12345`). The parser should NOT attempt to resolve these to running jobs, verify they exist, or contact a scheduler daemon. The parser is a static analysis tool.

**Why avoid:** Job IDs are runtime artifacts. The parser operates on script text. Mixing static parsing with runtime state creates fragile, environment-dependent behavior.

**What to do instead:** Preserve job IDs/names as strings in `DependencyExpr.Targets`. Let downstream consumers (deployers, validators) resolve them.

---

### ANTI-02: Do NOT Execute HTCondor `queue matching` Globs

When parsing `queue file matching *.dat`, do NOT glob the filesystem. The parser should record the pattern as metadata.

**Why avoid:** The parser may run on a different machine than where the submit file will execute. Filesystem access makes parsing non-deterministic and environment-dependent.

**What to do instead:** Store the glob pattern in the `QueueSpec` (Extensions). Downstream tools can expand it if they have filesystem access.

---

### ANTI-03: Do NOT Build a Full DAGMan Workflow Engine

DAGMan is a workflow orchestrator, not just a dependency specification. Parsing DAGMan files to extract the dependency graph is valuable. Building retry logic, pre/post script execution, or workflow state machines is NOT.

**Why avoid:** DAGMan is a runtime system. The parser extracts structure. Building a workflow engine is a separate product.

**What to do instead:** Parse DAGMan into the existing `DAGJob` / `dagDependencies` structure (already done in `dagman.go`). Expose it via `DependencyExpr` for the dependency graph. Stop there.

---

### ANTI-04: Do NOT Force LoadLeveler Multi-Step Into ArraySpec

LoadLeveler's multi-step jobs (`#@ step_name` with `#@ dependency` between steps) are NOT array jobs. They are sequential pipeline stages with different resource requirements and different executables.

**Why avoid:** Mapping fundamentally different abstractions to the same IR creates lossy, misleading representations. Steps have heterogeneous resources; array tasks are homogeneous.

**What to do instead:** Model LoadLeveler steps as a separate `Steps []JobSpec` or via Extensions. When translating to a scheduler with array jobs, emit a diagnostic: "LoadLeveler multi-step jobs cannot be represented as array jobs. Each step requires a separate job submission."

---

### ANTI-05: Do NOT Over-Engineer WASM Frontend

The playground should be a minimal single-page app: textarea input, parsed output, scheduler selector. Do NOT build:
- User accounts or saved scripts
- Collaborative editing
- Full syntax-highlighting editor (Monaco/CodeMirror adds significant bundle size)
- Server-side anything
- State persistence beyond the browser session

**Why avoid:** Scope creep. The value is zero-install parser demo. A simple `<textarea>` + `<pre>` with a dropdown is sufficient for v1.

**What to do instead:** Ship the simplest possible HTML page. Iterate based on user feedback. The Go template playground (ataylor.io) and Permify playground both started minimal.

---

### ANTI-06: Do NOT Translate DAGMan to Single-Job Dependencies

A DAGMan file describes a multi-job workflow (job A, job B, job C with edges between them). This is fundamentally different from single-job dependencies (`--dependency=afterok:123`). Do NOT attempt to flatten a DAG into a single job's dependency list.

**Why avoid:** The abstractions are at different levels. A DAG contains multiple jobs, each with its own resources. A dependency list modifies when a single job starts.

**What to do instead:** Parse DAGMan into a graph data structure. If users want to translate a DAG workflow to another scheduler, that is a workflow translation feature, not a dependency translation feature.

---

## Feature Dependencies

```
ARRAY-02 (ArraySpec IR)
    |
    +---> ARRAY-01 (Parse all 6 schedulers)
    |         |
    |         +---> ARRAY-03 (Cross-scheduler translation)
    |         |
    |         +---> GEN-01 (Script generation)
    |         |
    |         +---> DIFF-01 (Expansion/validation)
    |
    +---> DIFF-06 (Diagnostic suggestions for arrays)

DEP-02 (DependencyExpr IR)
    |
    +---> DEP-01 (Parse all 6 schedulers)
    |         |
    |         +---> DEP-03 (Cross-scheduler translation)
    |         |
    |         +---> GEN-02 (Script generation)
    |         |
    |         +---> DIFF-02 (Cycle detection)
    |
    +---> DIFF-03 (LSF expression parser)
    |
    +---> DIFF-07 (LoadLeveler multi-step parsing)
    |
    +---> DIFF-06 (Diagnostic suggestions for deps)

COV-01 -- requires ARRAY-01 + DEP-01

DIFF-05 (WASM playground) -- INDEPENDENT, can be done in parallel
    |
    +---> Requires: stable Parse() and Generate() APIs (already exist)
    +---> No dependency on array/dependency features
```

## Environment Variable Cross-Reference Additions

Array jobs introduce scheduler-specific env vars that must be added to the existing cross-reference tables:

| Canonical | Slurm | PBS | LSF | SGE | HTCondor | LoadLeveler |
|-----------|-------|-----|-----|-----|----------|-------------|
| `array_job_id` | `SLURM_ARRAY_JOB_ID` | `PBS_ARRAY_ID` | `LSB_JOBID` | `JOB_ID` | `$(Cluster)` | `$(jobid)` |
| `array_task_id` | `SLURM_ARRAY_TASK_ID` | `PBS_ARRAY_INDEX` | `LSB_JOBINDEX` | `SGE_TASK_ID` | `$(Process)` | `$(stepid)` |
| `array_task_count` | `SLURM_ARRAY_TASK_COUNT` | N/A | N/A | N/A | N/A | N/A |
| `array_task_min` | `SLURM_ARRAY_TASK_MIN` | N/A | N/A | `SGE_TASK_FIRST` | N/A | N/A |
| `array_task_max` | `SLURM_ARRAY_TASK_MAX` | N/A | N/A | `SGE_TASK_LAST` | N/A | N/A |
| `array_task_step` | `SLURM_ARRAY_TASK_STEP` | N/A | N/A | `SGE_TASK_STEPSIZE` | N/A | N/A |

## MVP Recommendation

For minimum viable milestone, prioritize in this order:

1. **ARRAY-02 + ARRAY-01** -- Define the IR type, then parse all 6 schedulers. This is the foundation.
2. **DEP-02 + DEP-01** -- Define the IR type, then parse all 6 schedulers. Start the LSF expression parser with flat expressions (`done(X) && done(Y)` without nesting) and enhance later.
3. **GEN-01 + GEN-02** -- Script generation for both. Required for round-trip correctness.
4. **ARRAY-03 + DEP-03** -- Cross-scheduler translation. This is where users get real value.
5. **COV-01** -- Coverage matrix. Low effort, high visibility.
6. **DIFF-05** -- WASM playground. Independent track, can proceed in parallel once the parser APIs are stable.

Defer to post-milestone:
- **DIFF-02** (cycle detection): Requires multi-script workflow mode which is a separate feature.
- **DIFF-04** (HTCondor advanced queue): Diminishing returns. `queue N` covers 80% of real-world usage.
- **DIFF-07** (LoadLeveler multi-step): Low demand scheduler. Parse what exists, do not build new workflow abstraction.

## Complexity Budget Summary

| Feature | Complexity | Risk |
|---------|-----------|------|
| ARRAY-02 (IR type) | Low | Low -- follows established pattern |
| ARRAY-01 (parse 6 schedulers) | Medium | Medium -- LSF name-embedded syntax is tricky |
| DEP-02 (IR type) | Medium | Low -- follows ConstraintExpr pattern |
| DEP-01 (parse 6 schedulers) | High | High -- LSF boolean expression parser |
| ARRAY-03 (cross-scheduler) | Medium | Medium -- lossy translations need diagnostics |
| DEP-03 (cross-scheduler) | High | High -- OR-deps have no Slurm equivalent |
| GEN-01 (array generation) | Medium | Low |
| GEN-02 (dep generation) | Medium-High | Medium -- LSF expression serialization |
| COV-01 (coverage) | Low | Low |
| DIFF-05 (WASM) | Medium | Medium -- Go WASM binary size, syscall/js experimental |

**Highest risk:** LSF `-w` dependency expression parsing (DIFF-03/DEP-01). This is a real parser for a real grammar, not just string splitting. Budget extra time and consider generating the parser from a grammar specification.

**Lowest risk:** ARRAY-02 (IR type), COV-01 (coverage). These are data structure definitions and metadata, not parsing logic.

---

## Sources

### Array Job Syntax
- [Slurm Job Array Support](https://slurm.schedmd.com/job_array.html) -- HIGH confidence
- [Slurm sbatch documentation](https://slurm.schedmd.com/sbatch.html) -- HIGH confidence
- [PBS -J vs -t discussion (OpenPBS)](https://community.openpbs.org/t/submitting-array-job-with-t-vs-j/2459) -- MEDIUM confidence
- [UTS eResearch PBS Array Jobs](https://hpc.research.uts.edu.au/pbs/array_jobs/) -- MEDIUM confidence
- [LSF Job Arrays Admin Guide](http://sunray2.mit.edu/kits/platform-lsf/7.0.6/1/guides/kit_lsf_guide_source/admin/jobarrays.html) -- HIGH confidence
- [LSF Job Array Slot Limit](https://www.bsc.es/support/LSF/9.1.2/lsf_admin/job_aray_slot_limit.html) -- HIGH confidence
- [SGE Array Jobs (Liverpool)](https://arc.liv.ac.uk/SGE/howto/sge-array.html) -- MEDIUM confidence
- [Oracle SGE 6.1 Array Job Docs](https://docs.oracle.com/cd/E19957-01/820-0699/i999498/index.html) -- HIGH confidence
- [HTCondor Multiple Jobs (CHTC)](https://chtc.cs.wisc.edu/uw-research-computing/multiple-jobs) -- HIGH confidence
- [HTCondor condor_submit Manual](https://htcondor.readthedocs.io/en/latest/man-pages/condor_submit.html) -- HIGH confidence
- [OSG School 2025 queue from](https://osg-htc.org/school-2025/materials/htcondor/part2-ex3-queue-from/) -- MEDIUM confidence
- [OSG School 2025 queue matching](https://osg-htc.org/school-2025/materials/htcondor/part2-ex4-queue-matching/) -- MEDIUM confidence

### Dependency Syntax
- [Slurm Job Dependencies (HKU)](https://hpc.hku.hk/guide/slurm-guide/slurm-job-dependencies/) -- MEDIUM confidence
- [Slurm Dependencies (NIH)](https://hpc.nih.gov/docs/job_dependencies.html) -- HIGH confidence
- [PBS Job Dependencies (Imperial)](https://icl-rcs-user-guide.readthedocs.io/en/latest/hpc/queues/job-dependencies/) -- MEDIUM confidence
- [PBS Dependencies (DataScience Workbook)](https://datascience.101workbook.org/06-hpc/05-job-queue/02-pbs/04-pbs-submitting-dependency/) -- MEDIUM confidence
- [PBS Array Dependencies (OpenPBS)](https://community.openpbs.org/t/looking-for-some-help-with-job-array-dependencies-in-openpbs/4143/4) -- MEDIUM confidence
- [LSF Job Dependencies (DTU)](https://www.hpc.dtu.dk/?page_id=1709) -- MEDIUM confidence
- [LSF bsub Defining Jobs](https://tin6150.github.io/psg/3rdParty/lsf4_userGuide/6-job-define.html) -- MEDIUM confidence
- [SGE qsub man page (-hold_jid)](https://gridscheduler.sourceforge.net/htmlman/htmlman1/qsub.html) -- HIGH confidence
- [SGE Job Dependencies (Oracle)](https://docs.oracle.com/cd/E19957-01/820-0699/auto35/index.html) -- HIGH confidence
- [IBM LoadLeveler 5.1.0 Multi-Step Jobs](https://www.ibm.com/docs/en/loadleveler/5.1.0?topic=file-using-multiple-steps-in-job-command) -- HIGH confidence

### WASM Playground
- [Go WebAssembly Wiki](https://go.dev/wiki/WebAssembly) -- HIGH confidence
- [Go Template Playground with WASM (ataylor.io)](https://ataylor.io/blog/go-templates/) -- MEDIUM confidence
- [Permify WASM Playground](https://permify.co/post/wasm-go/) -- MEDIUM confidence
- [Go WASM Step-by-Step (PADAS, Nov 2025)](https://www.padas.io/blog/2025/11/03/webassembly-with-go/) -- MEDIUM confidence
- [syscall/js package docs](https://pkg.go.dev/syscall/js) -- HIGH confidence
- [Go WASM with Web Workers](https://digitalflapjack.com/blog/go-wasm-workers/) -- MEDIUM confidence

### Codebase (Direct Inspection) -- HIGH confidence
- `pkg/hpcparser/ir/types.go` -- Current JobSpec IR with `ArrayIndex string` and `Dependencies []string`
- `pkg/hpcparser/ir/constraint.go` -- Established AST pattern (`ConstraintExpr`)
- `pkg/hpcparser/ir/resource_requirement.go` -- Established structured type pattern (`ResourceRequirement`)
- `pkg/hpcparser/schedulers/htcondor/dagman.go` -- Existing DAGMan parser
- `pkg/hpcparser/schedulers/slurm/types.go` -- Current directive mapping (array as raw string)
- `testdata/slurm/002-array-jobs.sh`, `testdata/pbs/006-array-jobs.sh`, etc. -- Existing test fixtures
- `testdata/slurm/005-dependencies.sh`, `testdata/pbs/009-dependencies.sh`, etc. -- Existing dependency test fixtures
