# Domain Pitfalls: v2.0 Parsing Intelligence & Production Readiness

**Domain:** Adding advanced parsing features to an existing HPC script parser library
**Researched:** 2026-03-10
**Confidence:** HIGH (based on codebase analysis + domain research)
**Context:** Existing Go parser with 6 schedulers, regex-based, unified `ir.JobSpec` IR, published semver API (Go module + Python SDK)

---

## Critical Pitfalls

Mistakes that cause rewrites, broken downstream consumers, or silent data corruption.

---

### Pitfall 1: JobSpec Struct Changes Break Python SDK Deserialization

**What goes wrong:** Adding new fields to `ir.JobSpec` or `ir.Resources` (e.g., `Constraints` becoming a structured type, adding `SourceLocations`, adding `ParseDiagnostics`) changes the JSON wire format. The Python SDK's Pydantic models (`sdk/hpcparser/src/hpcparser/models.py`) deserialize the Go binary's JSON output. Any field rename, type change, or structural change silently breaks the Python SDK even though Go code compiles fine.

**Why it happens:** The Go struct and Python Pydantic model are coupled through JSON serialization but have no compile-time contract. The current `model_config = {"extra": "ignore"}` in the Python SDK means NEW fields are silently ignored (safe), but CHANGED or RENAMED fields cause silent data loss or deserialization errors.

**Specific risks for v2.0 features:**
- `Constraints string` -> `Constraints ConstraintExpr` (type change breaks `spec.constraints` in Python)
- Adding `SourceLocation` to `Directive` struct (safe if additive, breaks if `Line int` is removed/renamed)
- Adding `Diagnostics []ParseDiagnostic` to `JobSpec` (safe if additive with `omitempty`)
- Changing `Environment map[string]string` to support resolved vs. unresolved values (breaks if key structure changes)

**Consequences:** Python SDK users get wrong data silently. `spec.constraints` returns empty string instead of structured constraint. No error, no warning -- just wrong.

**Prevention:**
1. Never rename or change the type of existing JSON fields. Add new fields alongside old ones.
2. Use `omitempty` on all new fields so existing consumers see no change for backward-compatible scripts.
3. Add a Python SDK integration test that round-trips every field: Go binary output -> Python model -> assert field values.
4. If a type change is unavoidable, add the new field with a new name (e.g., `parsed_constraints`) and deprecate the old one. Remove old field only in next major version.
5. Version the JSON output format: add `"api_version": "2"` field so Python SDK can detect and adapt.

**Warning signs:**
- Go struct field type changed without corresponding Python model update
- Python SDK tests pass but only test a subset of fields
- `constraints` field works for simple strings but breaks on structured constraint expressions

**Detection:** Add CI job that generates JSON from Go binary and validates against Python Pydantic schema.

**Phase to address:** Must be addressed BEFORE any JobSpec changes ship. Gate for every phase.

---

### Pitfall 2: Constraint Parsing Loses Boolean Structure

**What goes wrong:** Slurm `--constraint` supports boolean expressions: `--constraint="gpu&haswell|skylake"` means "(gpu AND haswell) OR skylake". PBS `select` supports `ncpus=4:mem=8gb:ngpus=2` which is an AND-list. LSF `rusage` has `rusage[mem=4096:duration=60]` with its own syntax. Parsing these into a flat `string` field (current behavior) or even a simple list loses the boolean/logical structure, making it impossible to correctly translate constraints between schedulers.

**Why it happens:** The current `Constraints string` field in `ir.JobSpec` treats constraints as an opaque string. This works for display but fails for translation. When building a structured constraint model, developers often flatten the boolean tree into a list, losing operator precedence and grouping.

**Specific traps:**
- Slurm constraints: `(gpu&a100)|(gpu&v100)` -- parentheses matter for precedence
- PBS select: `select=2:ncpus=4:mem=8gb` -- the `2` is chunk count, not a constraint
- LSF rusage: `rusage[mem=4096:duration=60,ngpus=2]` -- comma vs colon separators have different meanings
- Grid Engine: `-l gpu=1,h_vmem=4G` -- comma-separated key=value with no boolean operators

**Consequences:** Round-trip conversion produces semantically different jobs. A script requesting "A100 OR V100" gets translated to "A100 AND V100" (no matching nodes) or just "A100" (dropped alternative).

**Prevention:**
1. Model constraints as an AST: `ConstraintNode` with `And`, `Or`, `Not` operators and `Feature(name)` / `Resource(key, value)` leaves.
2. Keep the flat `Constraints string` field for backward compatibility. Add `ParsedConstraints *ConstraintExpr` alongside it.
3. Each scheduler parser produces scheduler-specific constraint nodes; a normalizer converts to the common constraint AST.
4. Test with real-world constraint expressions from each scheduler, not just simple single-feature constraints.
5. Document explicitly which constraint features cannot be translated between specific scheduler pairs (e.g., PBS chunk semantics have no Slurm equivalent).

**Warning signs:**
- Constraint tests only use single-feature strings like `"gpu"`
- No test cases with boolean operators (`&`, `|`, parentheses)
- Translation tests pass because both sides use the same flat string

**Phase to address:** Resource constraint parsing phase. Must design the constraint AST before implementing any scheduler-specific parser.

---

### Pitfall 3: Environment Variable Resolution Changes Script Semantics

**What goes wrong:** Resolving scheduler environment variables (e.g., `$SLURM_JOB_ID`, `$PBS_JOBID`, `$LSB_JOBID`) during parsing changes script semantics. These variables are set by the scheduler at runtime, not at parse time. Resolving them to literal values or to equivalent variables in another scheduler changes when and how the value is determined.

**Why it happens:** Developers conflate two operations: (1) identifying which env vars are scheduler-provided, and (2) resolving/substituting them. The temptation is to do both in one pass. But resolution requires knowing the target scheduler (which the parser should not know) and the execution context (which does not exist at parse time).

**Specific traps:**
- `$SLURM_ARRAY_TASK_ID` in a script body: if you resolve this to `$PBS_ARRAY_INDEX` during parsing, you have coupled the parser to PBS. If you resolve it to a literal, you have broken the script.
- `$SLURM_JOB_NAME` vs `$PBS_JOBNAME`: these might have different defaults, quoting, or length limits. Substitution is not purely lexical.
- User-defined env vars that shadow scheduler vars: `export SLURM_JOB_ID=custom_value` in the script body means the scheduler var is intentionally overridden. A naive resolver would not detect this.
- Conditional env var usage: `if [ -n "$SLURM_JOB_ID" ]; then ... fi` -- resolving the var name breaks the conditional logic.

**Consequences:** Scripts that work on the source scheduler break on the target scheduler. Variables resolved at parse time have wrong values at run time. Conditional logic that tests for scheduler-specific vars gets silently broken.

**Prevention:**
1. Parse phase: IDENTIFY scheduler env vars but do NOT resolve them. Store as `EnvVarReference{Name: "SLURM_JOB_ID", Line: 42, InScriptBody: true}`.
2. Translation phase (separate from parsing): map var names between schedulers. This is where `$SLURM_JOB_ID` becomes `$PBS_JOBID`.
3. Never substitute runtime variables with literal values. The parser cannot know runtime values.
4. Track whether env vars appear in directives vs. script body. Directive env vars (`#SBATCH --output=job_%j.out` where `%j` is job ID) are scheduler syntax, not shell variables.
5. Distinguish between Slurm `%`-format specifiers (`%j`, `%N`, `%a`) and shell `$`-variables. They have different resolution semantics.

**Warning signs:**
- Parser imports or references target scheduler names
- Test for env var resolution uses hardcoded substitution table
- No distinction between directive-embedded format specifiers and script-body shell variables

**Phase to address:** Environment variable resolution phase. Must be designed as a separate pass after parsing, not integrated into the parse loop.

---

### Pitfall 4: Script Generation Produces Semantically Different Jobs

**What goes wrong:** Building the reverse direction (JobSpec -> scheduler script) introduces lossy round-trips. A Slurm script parsed to JobSpec and re-generated as a Slurm script produces a different job because: (1) directive ordering changes, (2) equivalent but non-identical syntax is used, (3) comments and whitespace are lost, (4) scheduler-specific features stored in `Extensions` are dropped or mangled.

**Why it happens:** The `ir.JobSpec` IR is intentionally scheduler-agnostic. It normalizes away scheduler-specific details. But script generation requires those details. The `Extensions map[string]interface{}` is the escape hatch, but it is untyped, unvalidated, and scheduler-specific -- the generator must know how to interpret each extension key.

**Specific traps:**
- **Directive ordering:** Slurm processes directives in order; later `--mem` overrides earlier `--mem`. If the generator emits in a different order, behavior changes.
- **Short vs long flags:** `--nodes=4` vs `-N 4` -- both valid, but sites may have conventions or scripts that parse their own directives.
- **Comment preservation:** Users put documentation comments between directives. Losing these makes scripts unmaintainable.
- **Conditional directives:** Some scripts use shell conditionals to set directives dynamically (`if [ $GPU ]; then echo "#SBATCH --gres=gpu:1"; fi | sbatch`). These cannot be round-tripped through a static IR.
- **Memory unit normalization:** `--mem=4G` parsed to `Memory: "4G"`, regenerated as `--mem=4096M` -- functionally equivalent but confusing.

**Consequences:** Users cannot trust that parse-then-generate preserves their job. CI pipelines that validate round-trip fidelity fail. Users lose comments and custom formatting. In worst case, regenerated script requests different resources.

**Prevention:**
1. Store the complete original script alongside the parsed IR. Use `Directives []Directive` (already present) with `Raw` field for reconstruction.
2. For same-scheduler round-trips (Slurm -> JobSpec -> Slurm), prefer reconstructing from `Directives` rather than from the normalized IR fields.
3. For cross-scheduler generation (Slurm -> JobSpec -> PBS), accept that comments and formatting will be lost, but preserve all semantic content.
4. Define and test "semantic equivalence" -- two scripts are equivalent if they request the same resources, not if they are textually identical.
5. Never normalize units during parsing. Store `Memory: "4G"` not `Memory: "4096M"`. Let the generator choose units appropriate for the target scheduler.
6. Add a `GenerationConfig` that controls style preferences: short vs. long flags, unit format, comment inclusion.

**Warning signs:**
- Round-trip tests compare text equality instead of semantic equality
- Generator does not use `Directives` array, only normalized fields
- No test for comment preservation
- Generator hardcodes flag format without configuration

**Phase to address:** Script generation phase. Must be designed with explicit fidelity guarantees documented (what is preserved, what is lost).

---

### Pitfall 5: Error Recovery Silently Drops Directives

**What goes wrong:** Partial parsing with error recovery skips malformed directives and continues parsing. But "skip and continue" means the skipped directive's resource request is silently dropped from the JobSpec. A script with a typo in `--mmem=4G` (extra `m`) gets parsed as if no memory was requested, and the job runs with default memory (often too little), causing OOM kills.

**Why it happens:** The current parser already does this in permissive mode: unknown directives go to `Extensions` with the raw flag as key (see `spec.Extensions[flag] = value` in slurm parser line 179). But `Extensions` is a grab bag -- nothing validates or surfaces these to the user. The planned error recovery feature will make this worse by recovering from more error types, increasing the surface area for silent data loss.

**Specific traps:**
- Typos in directive names: `--nods=4` instead of `--nodes=4` -- stored in Extensions, NodeCount defaults to 1
- Malformed values: `--time=24:00:00:00` (extra colon) -- `parseTimeLimit` returns 0, no error
- Split directives: `#SBATCH --mem=\n4G` (line continuation) -- current line-by-line parsing breaks this
- Directive after script body: `#SBATCH --mem=4G` appearing after the first non-comment line is ignored by all parsers (they stop looking for directives after `pastDirectives = true`)

**Consequences:** Jobs run with wrong resources. OOM kills, walltime exceeded, insufficient GPUs. Users blame the scheduler, not the parser. The error is in the parser output but invisible because it is in `Extensions` or lost entirely.

**Prevention:**
1. Error recovery MUST produce a `[]ParseDiagnostic` (not just `[]ParseError`) that explicitly lists every skipped or partially-parsed directive with its original text and what was recovered.
2. Add a "recovery action" to each diagnostic: `Skipped`, `DefaultApplied`, `ValueIgnored`, `DirectiveReordered`.
3. The CLI and Python SDK must surface diagnostics prominently, not just return them in a list. Consider `--warn-on-recovery` flag that prints warnings to stderr.
4. Fuzzy-match unknown directives against known ones. If `--nods` is Levenshtein distance 1 from `--nodes`, suggest the correction in the diagnostic.
5. Test error recovery with REAL typo patterns from production scripts, not synthetic errors.
6. Never apply defaults silently during error recovery. If a directive was present but malformed, the default should be flagged differently from "directive was absent."

**Warning signs:**
- Error recovery tests assert "no error returned" without checking diagnostics
- `Extensions` map grows with unknown keys that look like misspelled directives
- No test for the scenario: "directive present but malformed, default applied"

**Phase to address:** Partial parsing / error recovery phase. Must ship with diagnostic reporting, not as a separate follow-up.

---

### Pitfall 6: Source Location Tracking Breaks Existing Benchmark Performance

**What goes wrong:** Adding character-level source location tracking (line, column, byte offset) to every parsed token increases memory allocation per parse. The existing parsers allocate one `ir.Directive` per directive line. Adding `SourceLocation{Line, Col, Offset, EndLine, EndCol, EndOffset}` to every directive, every parsed value, and every error doubles the allocation count and memory footprint. Existing benchmarks (`pkg/hpcparser/schedulers/slurm/benchmark_test.go`) regress.

**Why it happens:** Source location tracking requires either: (a) counting characters during scanning, which adds overhead to the hot path (every `scanner.Scan()` call), or (b) post-processing to compute locations from byte offsets, which adds a second pass. Both approaches have measurable cost.

**Specific traps:**
- Go's `bufio.Scanner` does not track column/byte position. Adding this requires wrapping the scanner or counting manually.
- The `Directive` struct already has `Line int` -- adding column tracking seems incremental but requires changing HOW lines are scanned (currently `scanner.Text()` discards position info).
- If source locations are stored as pointers (`*SourceLocation`) to save memory when not needed, every access requires nil checks throughout the codebase.
- If source locations are value types, every `Directive` grows by 48 bytes (6 int fields), and the existing benchmark suite must be re-baselined.

**Consequences:** 2-3x memory increase per parse. Benchmark regressions flag in CI. Existing users who do not need source locations pay the cost.

**Prevention:**
1. Make source location tracking OPT-IN via a parser option: `WithSourceLocations()`. When disabled (default), no overhead.
2. Use a separate `SourceMap` structure (like JavaScript source maps) that maps directive indices to locations, rather than embedding locations in every struct.
3. Store locations as byte offsets only. Compute line/column lazily from offset + original source when needed.
4. Benchmark BEFORE and AFTER. Set a performance budget: source location tracking must add no more than 20% overhead when enabled, 0% when disabled.
5. Do not change the `Directive` struct. Add a parallel `[]SourceSpan` array indexed by directive position.

**Warning signs:**
- `Directive` struct size increases without corresponding benchmark update
- Benchmark tests commented out or re-baselined without explanation
- Source locations computed eagerly even when no consumer needs them

**Phase to address:** Source location tracking phase. Must benchmark first, implement second.

---

## Moderate Pitfalls

Mistakes that cause delays, technical debt, or confusing behavior.

---

### Pitfall 7: Coverage Matrix Goes Stale Immediately

**What goes wrong:** A coverage matrix documenting "which directives are supported for which scheduler" is created once and never updated. New directives are added to parsers without updating the matrix. The matrix reports incorrect coverage, giving false confidence.

**Why it happens:** The matrix is a static document (Markdown table) that is not generated from code. There is no automated check that the matrix matches the actual directive mappings in parser code.

**Prevention:**
1. Generate the coverage matrix FROM CODE. Each parser already has a directive mapping table (e.g., `slurmDirectives` in `slurm/types.go`). Write a Go program or test that reads these tables and generates the matrix.
2. Add a CI test that fails if the generated matrix differs from the committed matrix (golden file test).
3. For each scheduler, maintain a "known directives" list from official documentation. The coverage percentage is `implemented / known`, not `implemented / whatever we felt like listing`.
4. Include a "last verified" date per scheduler in the matrix.

**Warning signs:**
- Matrix has no generation date or "last verified" timestamp
- Matrix percentages do not match `len(slurmDirectives)` count
- New directive added to parser but matrix unchanged

**Phase to address:** Coverage matrix phase. Must be automated from day one, not a manual document.

---

### Pitfall 8: Parser Interface Extension Forces All Schedulers to Change Simultaneously

**What goes wrong:** Adding a new method to the `Parser` interface (e.g., `Generate(spec *ir.JobSpec) (string, error)` or `ParseWithLocations(r io.Reader) (*ir.JobSpec, *SourceMap, error)`) requires all 6 scheduler implementations to be updated simultaneously. This creates a massive, untestable PR and delays shipping any scheduler's implementation until all are ready.

**Why it happens:** Go interfaces are satisfied implicitly. Adding a method to `Parser` means every type that previously satisfied `Parser` now has a compile error. With 6 parsers, this is 6 files that must change in the same commit.

**Prevention:**
1. Do NOT add methods to the existing `Parser` interface. Create new interfaces for new capabilities:
   - `Generator` interface with `Generate(spec *ir.JobSpec) (string, error)`
   - `LocationTracker` interface with `ParseWithLocations(r io.Reader, opts ...LocationOption) (*ir.JobSpec, *SourceMap, error)`
   - `ErrorRecoverer` interface with `ParsePartial(r io.Reader) (*ir.JobSpec, []Diagnostic, error)`
2. Use interface composition: `type FullParser interface { Parser; Generator; LocationTracker }`
3. Implement new interfaces incrementally: Slurm first, then PBS, then others. Parsers that do not yet implement `Generator` simply do not satisfy that interface.
4. Use type assertions at call sites: `if gen, ok := p.(Generator); ok { gen.Generate(spec) }`.

**Warning signs:**
- PR that touches all 6 parser files for a "new feature"
- New method added to `Parser` interface with `// TODO: implement for GridEngine` stubs
- Parsers returning `nil, fmt.Errorf("not implemented")` to satisfy interface

**Phase to address:** Every phase that adds new parser capabilities. Architectural decision at the start.

---

### Pitfall 9: Reverse Generation Tests Only Validate Syntax, Not Semantics

**What goes wrong:** Script generation tests check that the output is a valid script (has `#SBATCH` prefix, correct syntax) but do not verify that the generated script, when re-parsed, produces the same JobSpec. This means the generator can produce syntactically valid scripts that request completely different resources.

**Prevention:**
1. Every generator test must include a round-trip assertion: `generate(parse(input))` re-parsed must equal the original parse result (semantic equality, not textual).
2. Define a `JobSpec.SemanticEquals(other *JobSpec) bool` method that compares resource values, ignoring ordering and formatting.
3. For cross-scheduler generation, define which fields are expected to survive the round-trip and which are expected to be lost (and document why).
4. Use property-based testing (Go's `testing/quick` or `gopter`) to generate random `JobSpec` values and verify round-trip fidelity.

**Warning signs:**
- Generator tests check `strings.Contains(output, "#SBATCH --nodes=4")` but do not re-parse the output
- No `SemanticEquals` or `DeepEqual` comparison in generator tests
- Cross-scheduler generation tests only check "no error returned"

**Phase to address:** Script generation phase.

---

### Pitfall 10: Slurm Format Specifiers Confused with Shell Variables

**What goes wrong:** Slurm uses `%j` (job ID), `%N` (node name), `%a` (array task ID) in `--output` and `--error` paths. These are Slurm-specific format specifiers, NOT shell variables. But the environment variable resolution feature may try to resolve them as shell constructs, or the script generator may emit them as `$SLURM_JOB_ID` when they should remain as `%j` in Slurm output.

**Current code impact:** The Slurm parser stores `OutputFile: "job_%j.out"` as a plain string. If the env var resolver processes this string, it might try to expand `%j` or flag it as an unknown variable.

**Prevention:**
1. Classify variable-like tokens by context: directive values vs. script body vs. output paths.
2. Slurm `%`-specifiers are directive-level syntax, not shell variables. They must not be processed by the env var resolver.
3. Maintain a per-scheduler list of format specifiers and their meanings. Map these during cross-scheduler translation (Slurm `%j` -> PBS `$PBS_JOBID` in output paths).
4. Test explicitly: parse a script with `--output=job_%j_%a.out`, verify env var resolver does NOT touch the `%j` or `%a`.

**Phase to address:** Environment variable resolution phase.

---

## Minor Pitfalls

Mistakes that cause annoyance but are fixable without major rework.

---

### Pitfall 11: `Extensions` Map Becomes an Untyped Dumping Ground

**What goes wrong:** As new features add more scheduler-specific data, the `Extensions map[string]interface{}` grows to hold constraint trees, env var metadata, source locations, and other structured data. But `interface{}` provides no type safety, no documentation, and no discoverability. Python SDK users get raw dicts with no schema.

**Prevention:**
1. Define typed extension structs per feature: `ConstraintExtensions`, `LocationExtensions`.
2. Use typed accessor methods: `GetConstraintExtensions(spec *ir.JobSpec) *ConstraintExtensions`.
3. Document all extension keys in a central registry, not scattered across parser code.
4. Consider a separate `ParseMetadata` struct for non-semantic parse artifacts (locations, diagnostics, timing) rather than stuffing them into the job spec.

**Phase to address:** First phase that adds structured data to Extensions.

---

### Pitfall 12: Line Continuation Handling Inconsistency

**What goes wrong:** Slurm allows `#SBATCH --mem=\` followed by `4G` on the next line (shell line continuation). The current line-by-line `bufio.Scanner` approach cannot handle this. Adding partial parsing or error recovery without fixing line continuation means recovered errors for split directives are misleading.

**Prevention:**
1. Add a line-joining preprocessing step before directive parsing.
2. Track both physical line numbers (in the file) and logical line numbers (after joining) for source location accuracy.
3. Test with real-world scripts that use line continuation (common in complex GPU resource specifications).

**Phase to address:** Source location tracking phase (since it requires distinguishing physical vs. logical lines).

---

## Phase-Specific Warnings

| Phase Topic | Likely Pitfall | Mitigation | Severity |
|---|---|---|---|
| Resource Constraints | Flattening boolean constraint structure | Design constraint AST first, implement parsers second | CRITICAL |
| Resource Constraints | PBS `select` chunk count confused with node count | Separate chunk semantics from constraint semantics | HIGH |
| Env Var Resolution | Resolving runtime vars at parse time | Identify-only in parser, resolve in separate translation pass | CRITICAL |
| Env Var Resolution | Slurm `%j` specifiers vs shell `$VAR` confusion | Context-aware token classification | HIGH |
| Script Generation | Lossy round-trip for same-scheduler | Use `Directives` array for reconstruction, not normalized fields | CRITICAL |
| Script Generation | Comment and whitespace loss | Store interleaved comments in Directives or separate comment list | MODERATE |
| Partial Parsing | Silent directive drop during recovery | Mandatory diagnostic list with recovery actions | CRITICAL |
| Partial Parsing | Fuzzy matching suggests wrong directive | Require Levenshtein distance <= 1, offer as suggestion not auto-correction | LOW |
| Source Locations | Performance regression on existing benchmarks | Opt-in via parser option, benchmark before implementing | HIGH |
| Source Locations | Physical vs. logical line number confusion | Preprocessing step for line joining, dual tracking | MODERATE |
| Coverage Matrix | Matrix goes stale immediately | Auto-generate from code, CI golden file test | HIGH |
| All Phases | Parser interface extension forces 6-scheduler simultaneous update | New interfaces, not modified existing interface | HIGH |
| All Phases | JobSpec struct changes break Python SDK | Additive-only changes with `omitempty`, integration test gate | CRITICAL |

---

## Integration Risk Matrix

How each v2.0 feature interacts with existing system components:

| Feature | Go Module API Risk | Python SDK Risk | CLI Output Risk | Benchmark Risk |
|---|---|---|---|---|
| Resource Constraints | MEDIUM (new field type) | HIGH (Constraints type change) | LOW (display only) | LOW |
| Env Var Resolution | LOW (additive) | MEDIUM (new fields) | LOW | LOW |
| Script Generation | HIGH (new interface) | HIGH (new function) | HIGH (new command) | LOW |
| Partial Parsing | MEDIUM (return type change) | HIGH (diagnostic model) | MEDIUM (warning output) | LOW |
| Source Locations | LOW (opt-in) | MEDIUM (new model) | LOW | HIGH (perf regression) |
| Coverage Matrix | NONE (docs only) | NONE | NONE | NONE |

---

## "What Could Go Wrong" Checklist Per Phase

Before shipping each phase, verify:

- [ ] **All existing tests still pass** without modification (no behavioral change for existing inputs)
- [ ] **Python SDK integration test** validates all JobSpec fields including new ones
- [ ] **Benchmark comparison** shows no regression for default (opt-out) path
- [ ] **Backward compatibility test** parses the same scripts as v1.x and produces identical JobSpec JSON (modulo new additive fields)
- [ ] **Error path test** verifies that malformed input to new features does not crash or corrupt the parse of valid directives
- [ ] **Cross-scheduler test** verifies that each new feature works for all 6 schedulers, not just Slurm

---

## Sources

- **Codebase Analysis:** Direct examination of `pkg/hpcparser/ir/types.go`, `pkg/hpcparser/parser/interface.go`, `pkg/hpcparser/schedulers/slurm/parser.go`, `pkg/hpcparser/schedulers/pbs/parser.go`, `pkg/hpcparser/schedulers/lsf/parser.go`, `sdk/hpcparser/src/hpcparser/models.py`, `sdk/hpcparser/src/hpcparser/_sync.py`
- **Go AST position tracking patterns:** [go/parser package](https://pkg.go.dev/go/parser), [dave/dst - Decorated Syntax Tree](https://github.com/dave/dst)
- **Error recovery in parsers:** [Automatic syntax error recovery in PEGs](https://www.sciencedirect.com/science/article/pii/S0167642319301662), [Compiler error recovery techniques](https://www.tutorialspoint.com/compiler_design/compiler_design_error_recovery.htm)
- **Round-trip fidelity and lossy ASTs:** [Lossless Semantic Tree (LST)](https://www.moderne.ai/blog/lossless-semantic-tree-the-complete-code-data-model-for-automated-code-refactoring-and-analysis)
- **Env var injection risks:** [Shellshock CVE-2014-6271](https://access.redhat.com/articles/1200223), [Shell arithmetic expansion abuse](https://www.nccgroup.com/research/shell-arithmetic-expansion-and-evaluation-abuse/)
- **Go semver and struct changes:** [Embedding structs breaks semantic versioning](https://benma.github.io/2020/05/05/golang-embeding-structs-breaks-modularity.html), [Go struct field addition discussion](https://groups.google.com/g/golang-nuts/c/oAjxpH-Qq2Y/m/ktGjrSVaAgAJ)
- **Confidence:** HIGH -- all critical pitfalls derived from direct codebase analysis of existing IR types, parser interfaces, and published SDK contracts.

---

*Pitfalls research for: v2.0 Parsing Intelligence & Production Readiness*
*Researched: 2026-03-10*
