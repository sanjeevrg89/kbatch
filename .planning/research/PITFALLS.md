# Domain Pitfalls: Array Jobs, Dependency Graphs, and WASM Compilation

**Domain:** Adding array job parsing, dependency graph parsing, and WASM compilation to an existing HPC script parser
**Researched:** 2026-03-15
**Confidence:** HIGH (codebase analysis + scheduler documentation + WASM ecosystem research)
**Context:** Go 1.25 parser with participle/v2 (reflect-based constraint grammar), Python SDK with Pydantic, 6 schedulers, existing `ir.JobSpec` with `ArrayIndex string` and `Dependencies []string` fields

---

## Critical Pitfalls

Mistakes that cause rewrites, broken downstream consumers, or silent correctness bugs.

---

### Pitfall 1: ArrayIndex Remains a Raw String -- Semantics Lost Across Schedulers

**What goes wrong:** The current `ArrayIndex string` field stores the raw scheduler-specific string (e.g., Slurm `"1-100:2%10"`, PBS `"1-999:2"`, Grid Engine `"100-995:5"`). Parsing this into a structured representation seems straightforward, but each scheduler encodes different semantics in different syntax, and the translation between them is lossy in surprising ways.

**Why it happens:** Developers assume array syntax is just "start-end:step" with minor syntactic differences. The reality is more complex.

**Specific traps:**

1. **Slurm throttle `%N` has no PBS/LSF equivalent.** Slurm `--array=0-999%50` limits concurrent tasks to 50. PBS has no per-array throttle (throttling is done via queue limits). Grid Engine uses `-tc N` as a separate flag, not part of the range expression. If the structured `ArraySpec` stores throttle, generators for PBS/LSF must either drop it silently or emit a warning -- but the current `ArrayIndex string` field has no place to store "this information was lost in translation."

2. **HTCondor `queue` is NOT an array job.** The existing codebase already handles `queue N` (stores as `Extensions["queue"]`), `queue var in (list)`, and `queue matching` (file globs). These are fundamentally different from Slurm/PBS array jobs: HTCondor queue creates independent jobs with variable substitution, not indexed tasks within a single job. Mapping `queue input in (a.txt, b.txt, c.txt)` to `ArrayIndex: "0-2"` loses the variable binding completely. Mapping it the other direction (array -> queue) requires synthesizing a variable and list that did not exist.

3. **Range overflow: `--array=0-999999` vs MaxArraySize.** Slurm's default `MaxArraySize` is 1001 (so max index is 1000). The maximum configurable value is 4000001. The parser has no way to know the target cluster's limit. Blindly accepting `0-999999` and translating to PBS (which has its own limits) can produce scripts that fail at submission. The parser should validate range bounds but cannot without cluster configuration context.

4. **Step size zero or negative.** `--array=1-10:0` is invalid in Slurm but a parser that uses `strconv.Atoi` without validation will happily store step=0, potentially causing division-by-zero when computing task count. Negative steps (`--array=10-1:-1`) are not valid in any scheduler but could appear in user scripts.

5. **Non-contiguous index lists.** Slurm supports `--array=1,3,5,7` (comma-separated), `--array=1-5,10,20-30` (mixed range and list). PBS `-J` only supports a single range. Grid Engine `-t` supports only a single range. Translating Slurm's comma-separated list to PBS requires either multiple job submissions or approximating with a superset range and filtering in the script body.

**Consequences:** Silent correctness bugs in cross-scheduler translation. Users submit array jobs that either fail (index out of range), run wrong tasks (wrong indices), or run without throttling (overload cluster).

**Prevention:**
1. Define a structured `ArraySpec` in the IR:
   ```go
   type ArraySpec struct {
       Ranges   []IndexRange  // [{Start:1, End:100, Step:2}, {Start:200, End:300, Step:1}]
       Throttle int           // Max concurrent tasks (0 = no limit)
       Raw      string        // Original scheduler-specific string
   }
   type IndexRange struct {
       Start int
       End   int
       Step  int  // Must be >= 1 after validation
   }
   ```
2. Keep `ArrayIndex string` for backward compatibility. Add `ArraySpec *ArraySpec` alongside it. Parser populates both.
3. Validate step > 0, start <= end, and individual indices >= 0 during parsing. Emit diagnostics for invalid ranges rather than silently accepting.
4. For HTCondor, do NOT map `queue` to `ArraySpec`. HTCondor's queue semantics should remain in `Extensions` with their own typed structure (`QueueSpec` with variable bindings). Document explicitly: "HTCondor queue != array job."
5. Add `TaskCount() int` method to `ArraySpec` that computes total tasks from ranges. Use this for validation warnings ("this array creates 1,000,000 tasks -- is that intentional?").
6. For cross-scheduler translation, define explicit "lossy translation" diagnostics: "Slurm throttle %50 dropped -- PBS does not support per-array throttle."

**Warning signs:**
- Array parsing tests only use simple `1-10` ranges, no comma-separated lists, no throttle, no step sizes
- HTCondor queue mapped to ArrayIndex in any code path
- No validation of step size or range bounds
- Round-trip tests pass because both sides use the same raw string

**Detection:** Test matrix: {Slurm, PBS, GridEngine} x {simple range, stepped range, comma-list, throttled, zero-step, overflow}

**Phase to address:** Array job parsing phase. Must design `ArraySpec` struct before implementing any parser.

---

### Pitfall 2: Dependencies Stored as Raw Strings Cannot Express Cross-Scheduler Semantics

**What goes wrong:** The current `Dependencies []string` field stores raw dependency expressions like `"afterok:12345:12346"` (Slurm) or `"done(312) && (started(\"Job2\") || ended(\"Job3\"))"` (LSF). These are fundamentally different dependency models, and a flat string list cannot represent the richer semantics without lossy transformation.

**Why it happens:** Slurm dependencies are simple: `type:jobid[:jobid...]`. Developers build the IR around Slurm's model, then discover LSF's full boolean expression syntax doesn't fit.

**Specific traps:**

1. **LSF expression-based dependencies are a full boolean algebra.** LSF `bsub -w 'done(312) && (started("Job2") || ended("Job3"))'` supports `&&`, `||`, `!`, parenthesized grouping, exit code comparison (`exit("myJob", >= 2)`), wildcards (`done(jobA*)`), and seven dependency condition types (`done`, `exit`, `ended`, `started`, `calendar`, `file`, `event`). Slurm has: `afterok`, `afternotok`, `afterany`, `after`, `aftercorr`, `singleton`. Mapping LSF's boolean expression to Slurm's flat `type:id` format loses logical structure.

2. **Circular dependency detection.** `A depends on B, B depends on A` is invalid in all schedulers but detectable only with a graph. The parser sees each script independently -- it cannot detect cross-script circular dependencies unless it processes multiple scripts together. Within a single script, self-dependency (`--dependency=afterok:$SLURM_JOB_ID`) is detectable but requires resolving the variable.

3. **Job ID vs job name references.** Slurm dependencies use numeric job IDs (`afterok:12345`). LSF dependencies use job names (`done("preprocess")`). PBS uses job IDs. When translating Slurm -> LSF, the numeric ID must be mapped to a job name (which may not exist in the IR). When translating LSF -> Slurm, the job name must be mapped to an ID (which is assigned at submission time, not parse time).

4. **HTCondor DAGMan is a completely separate paradigm.** The existing codebase already handles DAGMan files (stores in `Extensions["dependencies"]` as `[]map[string][]string`). DAGMan dependencies are parent-child relationships between named jobs, with retry counts and pre/post scripts. This is not translatable to Slurm's `--dependency` without a workflow orchestrator layer.

5. **Array job dependencies add combinatorial complexity.** Slurm `aftercorr:jobid` means "each array task depends on the corresponding task in another array." This has no equivalent in PBS or LSF. Slurm `afterok:jobid` on an array means "wait for ALL tasks in the array to complete." These are different dependency semantics that must be modeled explicitly.

**Consequences:** Cross-scheduler dependency translation either drops conditions silently (user's workflow breaks) or emits dependencies that are semantically different (wrong jobs run, or correct jobs never start because dependencies cannot be satisfied).

**Prevention:**
1. Define a structured dependency model in the IR:
   ```go
   type DependencyExpr struct {
       Op       DependencyOp    // AND, OR, NOT, LEAF
       Children []*DependencyExpr
       Leaf     *DependencyLeaf // Only for LEAF nodes
   }
   type DependencyLeaf struct {
       Condition DepCondition  // Done, Exit, Started, Ended, Any, Singleton
       JobRef    JobReference  // ID, Name, or ArrayTaskCorrelation
       ExitCode  *ExitCodeTest // Optional: LSF's exit(job, >= 2)
   }
   type JobReference struct {
       ID       string // Numeric job ID (may be empty if name-based)
       Name     string // Job name (may be empty if ID-based)
       IsArray  bool   // Whether this refers to an array job
       Wildcard bool   // LSF's done(jobA*) wildcard support
   }
   ```
2. Keep `Dependencies []string` for backward compatibility. Add `DependencyGraph *DependencyExpr` alongside.
3. For Slurm, the parser should decompose `afterok:12345:12346` into `AND(Leaf(Done, ID:12345), Leaf(Done, ID:12346))`.
4. For LSF, build a proper expression parser (recursive descent or participle grammar) for the `-w` expression syntax.
5. For cross-scheduler translation, define explicit lossy cases:
   - LSF `started()` -> Slurm: NO EQUIVALENT (emit warning)
   - LSF `exit(job, >= 2)` -> Slurm: downgrade to `afternotok` (loses exit code granularity)
   - Slurm `aftercorr` -> PBS: NO EQUIVALENT (emit warning)
   - HTCondor DAGMan -> Slurm: requires external workflow tool (not translatable inline)
6. Do NOT attempt to resolve job IDs at parse time. Store references as-is (ID or name). Resolution is a submission-time concern.

**Warning signs:**
- Dependency tests only use Slurm `afterok:ID` syntax
- No test cases for LSF boolean expressions with `&&`, `||`, parentheses
- No test for dependencies referencing job names vs job IDs
- HTCondor DAGMan dependencies conflated with inline job dependencies

**Detection:** Test matrix: {Slurm, PBS, LSF, GridEngine, HTCondor} x {single dep, multiple deps, boolean expr, array dep, name-based ref, circular}

**Phase to address:** Dependency graph parsing phase. Must design `DependencyExpr` AST before implementing scheduler-specific parsers.

---

### Pitfall 3: TinyGo Cannot Compile Participle -- Standard Go WASM Is the Only Path

**What goes wrong:** The natural instinct for reducing Go WASM binary size is to use TinyGo, which can produce binaries 10-50x smaller than standard Go. But participle/v2 uses `reflect` extensively (struct tags, `reflect.Type`, `reflect.Value`, field introspection) to build parsers from Go struct definitions. TinyGo's `reflect` implementation is incomplete -- specifically `(reflect.Type).MethodByName()`, `(reflect.Type).NumMethod()`, and struct tag parsing via reflection are either unimplemented or broken.

**Why it happens:** Developers see "Go WASM binary is 12MB" and immediately reach for TinyGo. The constraint parser (`pkg/hpcparser/constraint/slurm_grammar.go`) uses participle struct tags like `` `@@` ``, `` `@("&" | "|")` ``, `` `@Ident` `` -- all of which require full reflect support at runtime. TinyGo will either fail to compile or panic at runtime with `unimplemented: (reflect.Type).MethodByName()`.

**Specific size projections (standard Go WASM):**
- Bare Go WASM with `syscall/js`: ~2MB baseline
- Adding `encoding/json`: +400KB
- Adding `regexp` (used by all parsers): +500KB
- Adding `reflect` (used by participle): +800KB
- Adding participle/v2 itself: +1-2MB
- Total estimated binary: **5-8MB** (before compression, ~2-3MB gzipped)

**Constraints of standard Go WASM:**
- `GOOS=js GOARCH=wasm` requires `wasm_exec.js` glue code
- All goroutines run on a single thread (WASM is single-threaded)
- No filesystem access -- `io.Reader` interface works but detection via file path/extension does not
- `syscall/js` calls are expensive (~10x slower than native JS function calls)
- No `net/http` server capability (browser sandbox)
- Memory is never returned to the browser (Go GC frees within WASM heap, but heap never shrinks)

**Consequences:** Binary is 5-8MB (acceptable for web apps, problematic for edge/serverless). Cannot use TinyGo for size reduction. Browser memory grows over time in long-running sessions.

**Prevention:**
1. **Accept standard Go WASM.** TinyGo is not an option while participle is used. Do not waste time attempting TinyGo compilation.
2. **Minimize imports aggressively.** Create a `cmd/wasm/` build target that imports ONLY the parser packages needed. Exclude: `log/slog` (pulls in sync, runtime), cloud SDKs, database drivers, all of `pkg/` outside `hpcparser/`.
3. **Use build tags** to exclude non-WASM code: `//go:build !js` on packages with OS-specific imports.
4. **Compress the binary.** Serve `.wasm` with gzip or brotli. Standard Go WASM compresses well (50-70% reduction).
5. **Consider `wasip1` for edge runtimes** (Cloudflare Workers, Vercel Edge). `GOOS=wasip1 GOARCH=wasm` produces binaries without `syscall/js` overhead but requires a WASI runtime. Note: `wasip1` has limited goroutine support and blocks all goroutines on host calls.
6. **Lazy-load the WASM module.** Don't load 5MB on page load. Load on first parse request.
7. **For the filesystem detection problem:** The parser's `Detect()` method reads from `io.Reader`. In WASM, there is no filesystem. The browser API passes file content as `ArrayBuffer`. Wrap this as `io.Reader` via `syscall/js`. But auto-detection by filename extension (`*.sh`, `*.sub`, `*.dag`) requires passing the filename separately -- add a `DetectWithHint(r io.Reader, filename string)` API.
8. **Memory management:** For long-running browser sessions, consider a "parse worker" pattern: spawn a Web Worker with the WASM module, parse, extract result, terminate worker. This releases all WASM memory. Re-spawn for next parse.

**Warning signs:**
- Attempt to compile with TinyGo produces reflect panic
- Binary exceeds 15MB (indicates unnecessary imports)
- Browser tab memory grows monotonically during repeated parses
- Edge runtime hits execution time or memory limits

**Detection:** Build the WASM target early (Phase 1 of WASM work). Measure binary size. Test in target environments (browser, Cloudflare Workers, Vercel Edge) before building the JS API wrapper.

**Phase to address:** WASM compilation phase. Must be a feasibility spike first, not full implementation.

---

### Pitfall 4: WASM `syscall/js` Bridge Design Leaks Go Internals

**What goes wrong:** The JS API exposed by the WASM module reflects Go's internal structure rather than what JS developers expect. Go functions return `(result, error)` tuples; JS expects Promises or exceptions. Go uses `io.Reader`; JS uses `string` or `Uint8Array`. Go's `ir.JobSpec` has Go-style naming (`NodeCount`, `CpuCount`); JS expects `nodeCount`, `cpuCount`.

**Why it happens:** The path of least resistance is to expose Go functions directly via `js.Global().Set("parse", ...)`. This creates a Go-flavored JS API that feels foreign to JS consumers.

**Specific traps:**
- **Error handling:** Go returns `(nil, error)`. If you return `js.Null()` for nil and a Go error string, JS consumers must check for null manually. They expect either a thrown exception or a rejected Promise.
- **Type marshaling overhead:** Each call to `js.ValueOf()` creates a Go heap allocation. Passing a large `JobSpec` struct through `syscall/js` requires recursive marshaling of every field -- this is slow and allocates heavily.
- **Callback lifecycle:** If the WASM module registers callbacks (`js.FuncOf`), those callbacks prevent garbage collection of the Go function closure. In long-running apps, this leaks memory.
- **Blocking the main thread:** Go WASM runs on the browser's main thread by default. A large parse operation blocks the UI. Must use Web Workers.

**Prevention:**
1. **Marshal to JSON on the Go side, parse JSON on the JS side.** Instead of marshaling `JobSpec` field-by-field through `syscall/js`, call `json.Marshal(spec)` in Go and return the JSON string. The JS wrapper calls `JSON.parse()`. This is faster and produces idiomatic JS objects with correct casing (since Go JSON tags already use `snake_case`).
2. **Wrap in Promises.** The JS API should be `async function parse(script: string): Promise<JobSpec>`. Internally, use a Web Worker to avoid blocking the main thread.
3. **Provide a TypeScript type definition** generated from the Go struct tags. This gives JS/TS consumers type safety without manual maintenance.
4. **Release `js.Func` callbacks.** Call `.Release()` when callbacks are no longer needed to prevent memory leaks.
5. **Design the JS API independently from Go internals:**
   ```typescript
   // Good: JS-idiomatic API
   interface ParseOptions { scheduler?: string; strict?: boolean; }
   function parse(script: string, opts?: ParseOptions): Promise<JobSpec>;
   function detect(script: string): Promise<DetectionResult>;

   // Bad: Go-internal API exposed to JS
   function Parse(reader: any): [any, any]; // Go's (result, error) tuple
   ```

**Warning signs:**
- JS consumers must call `result[0]` and check `result[1]` for errors
- Field names in JS output are PascalCase (Go struct names leak through)
- No TypeScript definitions provided
- Parse blocks the browser main thread for >100ms on large scripts

**Phase to address:** WASM JS API design phase. Design the JS API first, then implement the Go bridge to match it.

---

## Moderate Pitfalls

Mistakes that cause delays, technical debt, or confusing behavior.

---

### Pitfall 5: Coverage Matrix Not Updated for New Directive Types

**What goes wrong:** Adding array and dependency parsing means new directives need coverage entries. The coverage registry (`pkg/hpcparser/coverage/`) and each scheduler's coverage table (e.g., `slurm/coverage.go`) must be updated. Currently, `--array` is listed as `StatusSupported` mapping to `JobSpec.ArrayIndex` -- but when `ArraySpec` is added, the coverage entry must be updated to reflect the new structured field. If coverage tables are not updated, the equivalence matrix reports incorrect coverage percentages.

**Why it happens:** Coverage tables are static Go slices maintained manually. Adding a new parser feature is exciting; updating the coverage table is bookkeeping. The two tasks are in different files and easy to forget.

**Specific risks:**
- Slurm `--array` coverage entry says "supported" but only stores raw string, not structured `ArraySpec`
- PBS `-J` might be "supported" for simple ranges but "partial" for step sizes
- LSF `-w` dependency coverage must distinguish between "we parse the string" and "we parse the boolean expression"
- New directives for dependency types (`aftercorr`, `singleton`) need coverage entries
- HTCondor `queue` variants (queue N, queue matching, queue from, queue in) each need separate coverage entries since they have different semantics

**Prevention:**
1. Add coverage entry updates as a REQUIRED checklist item for every parser change.
2. For directives with structured parsing, use `StatusPartial` with notes explaining what is and isn't parsed. Upgrade to `StatusSupported` only when the full struct is populated.
3. The existing `coverage/equivalence.go` builds cross-scheduler matrices. Ensure new directives appear in the equivalence mapping.
4. Add a test: for each `DirectiveMapping` in `slurmDirectives`, assert a corresponding `DirectiveCoverage` entry exists in `slurmCoverage`.

**Warning signs:**
- New directive mapping added to `slurmDirectives` without corresponding `slurmCoverage` entry
- Coverage percentages unchanged after adding new features
- Equivalence matrix has blank cells for array/dependency directives

**Phase to address:** Every phase that adds or modifies directive parsing. Include coverage update in the definition of done.

---

### Pitfall 6: Round-Trip Tests Do Not Cover Array and Dependency Fields

**What goes wrong:** The existing `roundtrip_test.go` compares `JobSpec` fields for semantic equivalence but its `assertJobSpecEquivalent` function does NOT check `ArrayIndex`, `Dependencies`, or any future `ArraySpec`/`DependencyExpr` fields. Adding these features without updating the round-trip test means array/dependency information can be silently lost during cross-scheduler translation and the test still passes.

**Why it happens:** The `assertJobSpecEquivalent` function was written for the initial field set (resources, output files, etc.). New fields are not automatically included. The function does explicit field-by-field comparison, not reflection-based deep equality.

**Current gaps in `assertJobSpecEquivalent` (from `roundtrip_test.go`):**
- Checks: `JobName`, `Queue`, `Account`, `OutputFile`, `ErrorFile`, `MailUser`, `Resources.*`, `ScriptBody`, `Environment`
- Missing: `ArrayIndex`, `Dependencies`, `Constraints`, `ConstraintExpr`, `Chunks`, `Placement`, `ResourceReq`, `DetectedVars`, `Extensions`

**Prevention:**
1. Add `ArrayIndex` and `Dependencies` comparisons to `assertJobSpecEquivalent` immediately when the fields become structured.
2. For lossy cross-scheduler translations (Slurm throttle -> PBS), create a separate `assertJobSpecEquivalentLossy` that accepts a list of "expected losses" and verifies everything else matches.
3. Add round-trip test cases with array and dependency scripts:
   ```go
   const arraySlurmScript = `#!/bin/bash
   #SBATCH --job-name=array-test
   #SBATCH --array=1-100:2%10
   echo "Task $SLURM_ARRAY_TASK_ID"
   `
   ```
4. For each scheduler pair (6x6 = 36 combinations), document which array/dependency features survive round-trip and which are expected losses.

**Warning signs:**
- Round-trip tests pass for array scripts but `ArrayIndex` is empty in the re-parsed result
- `assertJobSpecEquivalent` has not been updated since initial implementation
- No round-trip test includes `--array` or `--dependency` directives

**Phase to address:** Array job and dependency graph phases. Update round-trip tests as part of implementation, not as a follow-up.

---

### Pitfall 7: Python SDK Breaks on New Structured Fields

**What goes wrong:** Adding `ArraySpec` and `DependencyExpr` to `ir.JobSpec` requires corresponding Pydantic models in the Python SDK. The current `models.py` has `array_index: str` and `dependencies: Optional[List[str]]`. Changing `array_index` from `str` to a structured `ArraySpec` model without backward compatibility breaks all Python SDK consumers.

**Why it happens:** The Go binary emits JSON; the Python SDK deserializes it. The Python SDK has `model_config = {"extra": "ignore"}` so new ADDITIVE fields are safe. But CHANGING the type of an existing field (string -> object) breaks deserialization.

**Specific risks:**
- `"array_index": "1-100:2%10"` (current: string) -> `"array_index": {"ranges": [...], "throttle": 10}` (new: object): Python's `array_index: str` field validator will reject the object.
- `"dependencies": ["afterok:12345"]` (current: list of strings) -> `"dependencies": {"op": "AND", "children": [...]}` (new: object): Python's `List[str]` validator will reject the object.

**Prevention:**
1. **Do NOT change existing field types.** Add new fields alongside:
   - Keep `array_index: str` (raw string, always populated for backward compat)
   - Add `array_spec: Optional[ArraySpec]` (structured, populated when parsing succeeds)
   - Keep `dependencies: Optional[List[str]]` (raw strings)
   - Add `dependency_graph: Optional[DependencyExpr]` (structured AST)
2. Add Python Pydantic models for `ArraySpec`, `IndexRange`, `DependencyExpr`, `DependencyLeaf`, `JobReference` mirroring the Go structs.
3. Add `omitempty` on all new Go struct fields so the JSON output omits them when nil (existing consumers see no change).
4. Add Python SDK integration test that parses a script with array/dependency directives and validates both the raw string fields AND the new structured fields.

**Warning signs:**
- Go struct field type changed without Python model update
- Python SDK tests pass but don't test scripts with array/dependency directives
- `model_config = {"extra": "ignore"}` silently dropping new structured fields

**Phase to address:** Must be coordinated between Go IR changes and Python SDK updates. Ship Python model updates in the SAME release as Go IR changes.

---

### Pitfall 8: WASM Binary Includes Unnecessary Packages

**What goes wrong:** The Go WASM binary includes the entire `pkg/hpcparser/` dependency tree plus transitive dependencies. The main module (`go.mod`) imports AWS SDK, Azure SDK, GCP SDK, PostgreSQL drivers, NATS, gRPC -- none of which are needed for browser-side parsing. If the WASM `main.go` imports any package that transitively imports these, the binary bloats to 30MB+.

**Why it happens:** Go's linker includes all transitively reachable code. A single import path from `cmd/wasm/main.go` to any package that imports `cloud.google.com/go/storage` pulls in the entire GCP SDK. The `pkg/hpcparser/` packages are relatively clean, but if any scheduler parser imports a shared utility that imports heavy dependencies, the WASM binary pays the cost.

**Specific dependency chain risks:**
- `pkg/hpcparser/parser/` imports `pkg/hpcparser/schedulers/` which imports all 6 scheduler packages
- If any scheduler package imports `pkg/config/` (for scheduler-specific config), and `pkg/config/` imports `github.com/jackc/pgx/v5` for database config, the WASM binary includes PostgreSQL
- The `constraint` package uses participle/v2 which has no heavy transitive dependencies (safe)
- The `coverage/` package uses only stdlib (safe)

**Prevention:**
1. **Create a minimal WASM-specific entry point** (`cmd/wasm/main.go`) that imports ONLY:
   - `pkg/hpcparser/ir`
   - `pkg/hpcparser/parser`
   - `pkg/hpcparser/schedulers` (each individual scheduler)
   - `pkg/hpcparser/constraint`
   - `encoding/json`
   - `syscall/js`
2. **Verify the dependency tree before building:**
   ```bash
   go list -m all -tags js -json ./cmd/wasm/ | jq '.Deps[]' | sort
   ```
   Fail CI if any cloud SDK, database driver, or server framework appears.
3. **Use build tags** (`//go:build !js`) on any file in `pkg/hpcparser/` that imports heavy dependencies.
4. **Monitor binary size in CI.** Set a budget (e.g., 10MB uncompressed, 3MB gzipped). Alert on regression.
5. **Consider a separate Go module** for the parser packages if dependency isolation proves difficult with build tags alone.

**Warning signs:**
- WASM binary exceeds 15MB
- `go list -deps` for WASM target includes packages outside `pkg/hpcparser/`
- Import of `pkg/config/` or any `cmd/` package from WASM entry point

**Phase to address:** WASM compilation phase. Verify dependency isolation FIRST, before building the JS API.

---

### Pitfall 9: Edge Runtime Execution Limits Hit During Parse

**What goes wrong:** Edge runtimes (Cloudflare Workers, Vercel Edge Functions) have strict limits: CPU time (typically 10-50ms on free tier, 30s on paid), memory (128MB), and binary size (varies). A Go WASM parser compiling participle grammars at startup takes measurable time. Parsing a large script with complex constraints and dependencies can exceed CPU limits.

**Why it happens:** Participle builds its parser from struct reflection at first invocation. This initialization cost is paid once but may be significant in cold-start scenarios. Edge runtimes have strict cold-start budgets.

**Specific limits:**
- Cloudflare Workers: 10ms CPU time (free), 30s (paid), 128MB memory
- Vercel Edge Functions: 25s execution, 256MB memory
- Fastly Compute: 30s, no explicit memory limit but WASM linear memory defaults to ~4GB max
- Deno Deploy: 50ms CPU time, 512MB memory

**Prevention:**
1. **Benchmark initialization time.** Measure how long participle's parser construction takes in WASM. If >5ms, consider pre-building the parser tables and embedding them.
2. **Pre-warm the parser.** Call `constraint.ParseSlurmConstraint("dummy")` during WASM initialization to trigger participle's one-time setup. This moves the cost from first-request to module-load.
3. **Target `wasip1` for edge runtimes**, not `GOOS=js`. Edge runtimes (Cloudflare Workers, Fastly Compute) support WASI natively, which avoids `syscall/js` overhead.
4. **Benchmark with realistic inputs.** Parse scripts with 50+ directives, complex constraints, and nested dependency expressions. Measure both time and peak memory.
5. **If edge runtime is infeasible,** fall back to a thin JS wrapper that calls a server-side API. Don't force WASM into environments where it doesn't fit.

**Warning signs:**
- Cold start exceeds 100ms in edge runtime
- Parsing large scripts times out
- Memory usage grows past 64MB during parse

**Phase to address:** WASM phase, after initial compilation works. Edge runtime support may be deferred if limits prove too restrictive.

---

## Minor Pitfalls

Mistakes that cause annoyance but are fixable without major rework.

---

### Pitfall 10: HTCondor DAGMan Dependencies Use Different Data Model Than Inline Dependencies

**What goes wrong:** The existing codebase stores DAGMan dependencies as `Extensions["dependencies"].([]map[string][]string)` -- a list of parent->children mappings. Inline job dependencies (Slurm `--dependency`) are stored as `Dependencies []string`. Adding a structured `DependencyExpr` must handle both models without breaking either.

**Prevention:**
1. DAGMan dependencies describe inter-job workflow graphs. Keep them in `Extensions` or a new `WorkflowGraph` field.
2. Inline dependencies describe prerequisites for a single job. These go in `DependencyGraph`.
3. Do NOT try to unify DAGMan workflow dependencies and single-job prerequisites into one model. They serve different purposes.

**Phase to address:** Dependency graph parsing phase.

---

### Pitfall 11: Array Job Output Path Placeholders Differ By Scheduler

**What goes wrong:** Array job output paths use scheduler-specific placeholders:
- Slurm: `%A` (array job ID), `%a` (array task ID) in `--output`/`--error`
- PBS: `^array_index^` or `$PBS_ARRAY_INDEX` in output path
- Grid Engine: `$SGE_TASK_ID` in output path

When translating array scripts cross-scheduler, output path placeholders must also be translated. If only the `--array`/`-J`/`-t` directive is translated but output paths retain the original scheduler's placeholders, jobs write to wrong or non-existent paths.

**Prevention:**
1. When translating array jobs, also scan and translate output/error path patterns.
2. Maintain a mapping: `%a` (Slurm) <-> `^array_index^` (PBS) <-> `$SGE_TASK_ID` (SGE).
3. Test cross-scheduler array translation with output path assertions.

**Phase to address:** Array job parsing phase, as part of generator updates.

---

### Pitfall 12: Dependency Graph Validation Requires Multi-Script Context

**What goes wrong:** Circular dependency detection (`A -> B -> A`) requires seeing multiple job scripts together. The current parser processes one script at a time. Within a single script, you can only detect self-dependencies. Cross-script circular dependencies require either a batch-processing API or a post-parse validation step.

**Prevention:**
1. For single-script parsing, validate: no self-dependency (job depending on itself).
2. For multi-script workflows, provide a `ValidateDependencyGraph(specs []*ir.JobSpec) []DiagnosticError` function that takes multiple parsed specs and checks for cycles using topological sort.
3. Do NOT try to detect cross-script cycles during individual script parsing.

**Phase to address:** Dependency graph phase. Single-script validation first, multi-script validation as a follow-up.

---

## Phase-Specific Warnings

| Phase Topic | Likely Pitfall | Mitigation | Severity |
|---|---|---|---|
| Array Parsing | HTCondor `queue` treated as array job | Keep HTCondor queue in Extensions, separate model | CRITICAL |
| Array Parsing | Step size zero/negative not validated | Validate step >= 1, start <= end during parse | HIGH |
| Array Parsing | Slurm throttle `%N` lost in cross-scheduler translation | Define explicit lossy translation diagnostics | MODERATE |
| Array Parsing | Non-contiguous index lists (comma-separated) not supported by PBS/SGE | Document limitation, emit translation warning | MODERATE |
| Array Parsing | Output path placeholders not translated with array directive | Include path placeholder translation in array phase | HIGH |
| Dependency Parsing | LSF boolean expressions require full expression parser | Build recursive descent or participle grammar for LSF deps | CRITICAL |
| Dependency Parsing | Job name vs job ID reference mismatch in translation | Store both forms in `JobReference`, resolve at submission time | HIGH |
| Dependency Parsing | `aftercorr` (per-task correlation) has no PBS/LSF equivalent | Document as untranslatable, emit warning | MODERATE |
| Dependency Parsing | Circular dependency detection requires multi-script context | Single-script: self-dep check. Multi-script: separate validator | LOW |
| WASM | TinyGo cannot compile participle (reflect dependency) | Use standard Go WASM, accept 5-8MB binary size | CRITICAL |
| WASM | Binary includes cloud SDKs via transitive imports | Isolate WASM build with build tags, monitor binary size in CI | CRITICAL |
| WASM | `syscall/js` bridge exposes Go internals to JS consumers | Marshal to JSON in Go, parse in JS. Design JS API independently | HIGH |
| WASM | Edge runtime CPU/memory limits exceeded | Benchmark first, pre-warm parser, consider server fallback | HIGH |
| WASM | Browser memory grows in long-running sessions | Use Web Worker pattern: spawn, parse, terminate | MODERATE |
| WASM | No filesystem for auto-detection by filename | Add `DetectWithHint(reader, filename)` API | MODERATE |
| Integration | `assertJobSpecEquivalent` missing array/dependency fields | Update round-trip test helper before shipping new features | HIGH |
| Integration | Python SDK `array_index: str` breaks if field type changes | Add new field alongside, never change existing type | CRITICAL |
| Integration | Coverage entries not updated for new directives | Require coverage update in definition of done | MODERATE |

---

## Integration Risk Matrix

How each new feature interacts with existing system components:

| Feature | Go IR Risk | Python SDK Risk | Generator Risk | Coverage Risk | Round-Trip Test Risk | WASM Binary Risk |
|---|---|---|---|---|---|---|
| Array Parsing (structured) | MEDIUM (new struct) | HIGH (field type trap) | HIGH (cross-sched placeholders) | MODERATE (entries needed) | HIGH (not tested) | LOW |
| Dependency Graph | HIGH (new AST type) | HIGH (field type trap) | HIGH (lossy translation) | MODERATE (entries needed) | HIGH (not tested) | LOW |
| WASM Compilation | LOW (no IR change) | NONE | NONE | NONE | NONE | CRITICAL (binary size, reflect) |
| WASM JS API | LOW | NONE | NONE | NONE | NONE | HIGH (bridge design) |

---

## "What Could Go Wrong" Checklist Per Phase

### Array Job Parsing Phase
- [ ] `ArraySpec` struct designed with ranges, step, throttle, raw string
- [ ] Step size validated (>= 1), range bounds validated (start <= end, indices >= 0)
- [ ] HTCondor `queue` kept separate from `ArraySpec` (different semantic model)
- [ ] Comma-separated index lists handled (Slurm-specific, not translatable to PBS/SGE range)
- [ ] Output path placeholder translation included
- [ ] `assertJobSpecEquivalent` updated to check `ArrayIndex` and `ArraySpec`
- [ ] Python `ArraySpec` Pydantic model added, `array_index: str` preserved
- [ ] Coverage entries updated for all 6 schedulers
- [ ] Cross-scheduler translation tests with explicit lossy-case assertions

### Dependency Graph Phase
- [ ] `DependencyExpr` AST designed with AND/OR/NOT/LEAF nodes
- [ ] LSF boolean expression parser implemented (not just regex)
- [ ] Job reference model handles both numeric IDs and named references
- [ ] `aftercorr` (array task correlation) modeled explicitly
- [ ] Self-dependency detection in single-script validation
- [ ] Multi-script cycle detection deferred to separate validator
- [ ] DAGMan dependencies remain in Extensions (separate model)
- [ ] `assertJobSpecEquivalent` updated to check `Dependencies` and `DependencyGraph`
- [ ] Python `DependencyExpr` Pydantic model added, `dependencies: List[str]` preserved
- [ ] Cross-scheduler translation tests with lossy-case warnings

### WASM Phase
- [ ] Standard Go WASM (`GOOS=js GOARCH=wasm`) confirmed working with participle
- [ ] Binary size measured and under budget (target: <10MB uncompressed, <3MB gzipped)
- [ ] Dependency tree verified: no cloud SDKs, database drivers, or server frameworks
- [ ] JS API designed independently from Go internals (JSON marshaling, Promises, TypeScript types)
- [ ] Web Worker pattern implemented to avoid blocking browser main thread
- [ ] `DetectWithHint` API added for filename-based detection without filesystem
- [ ] Memory behavior tested in long-running browser session
- [ ] Edge runtime feasibility assessed (may be deferred)
- [ ] Cold start time measured (participle initialization)

---

## Sources

**Codebase Analysis:**
- `pkg/hpcparser/ir/types.go` -- current `ArrayIndex string`, `Dependencies []string` fields
- `pkg/hpcparser/schedulers/slurm/parser.go` -- current array/dependency parsing (stores raw strings)
- `pkg/hpcparser/schedulers/slurm/types.go` -- `slurmDirectives` mapping table
- `pkg/hpcparser/schedulers/slurm/coverage.go` -- current coverage entries
- `pkg/hpcparser/schedulers/htcondor/parser_test.go` -- HTCondor queue variants and DAGMan
- `pkg/hpcparser/constraint/slurm_grammar.go` -- participle struct tag usage (reflect dependency)
- `pkg/hpcparser/generator/roundtrip_test.go` -- current round-trip test gaps
- `sdk/hpcparser/src/hpcparser/models.py` -- Python Pydantic models
- `go.mod` -- heavy transitive dependencies (cloud SDKs, database drivers)

**Scheduler Documentation:**
- [Slurm Job Array Support](https://slurm.schedmd.com/job_array.html) -- MaxArraySize (1001 default, 4000001 max), throttle `%N`, comma-separated indices
- [PBS OpenPBS `-J` vs `-t`](https://community.openpbs.org/t/submitting-array-job-with-t-vs-j/2459) -- PBS Pro uses `-J`, Torque uses `-t`, different syntax
- [LSF `bsub -w` dependency expressions](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=o-w-2) -- Boolean operators, exit code tests, wildcards, 7 condition types
- [HTCondor `queue` command variants](https://htcondor.readthedocs.io/en/latest/users-manual/submitting-a-job.html) -- queue N, queue matching, queue from, queue in semantics
- [Grid Engine `-t` task array syntax](https://docs.oracle.com/cd/E19957-01/820-0699/i999498/index.html) -- range:step, `-tc` concurrent task limit

**WASM Ecosystem:**
- [TinyGo reflect limitations](https://tinygo.org/docs/reference/lang-support/) -- `reflect.Type.MethodByName()` unimplemented, struct tag issues
- [Go WASM syscall/js performance issues](https://github.com/golang/go/issues/32591) -- 10x slower than native JS, heap allocation per call
- [Go WASI support blog](https://go.dev/blog/wasi) -- wasip1 port, single-threaded limitations
- [TinyGo binary size optimization](https://www.fermyon.com/blog/optimizing-tinygo-wasm) -- techniques that DON'T apply when reflect is required
- [Go WASM wiki](https://go.dev/wiki/WebAssembly) -- wasm_exec.js requirement, build instructions

---

*Pitfalls research for: Array Jobs, Dependency Graphs, and WASM Compilation*
*Researched: 2026-03-15*
