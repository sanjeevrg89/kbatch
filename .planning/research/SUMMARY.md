# Project Research Summary

**Project:** HPC Script Parser v2.0 -- Parsing Intelligence & Production Readiness
**Domain:** HPC job script parser library (Go) with Python SDK
**Researched:** 2026-03-10
**Confidence:** HIGH

## Executive Summary

This milestone adds six features to an existing, well-structured HPC script parser library: resource constraint parsing (Slurm `--constraint`, PBS `-l select`, LSF `-R`), environment variable resolution, script generation (the reverse of parsing -- JobSpec to scheduler scripts), partial parsing with error recovery, source location tracking, and a coverage matrix. The existing codebase has a clean interface-based design with 6 scheduler implementations, a unified `ir.JobSpec` IR, and a published Go module + Python SDK. The architecture is sound and extensible; v2.0 is about deepening parsing intelligence and adding the generation direction.

The recommended approach adds exactly one new dependency (`alecthomas/participle/v2` for constraint expression grammars) and builds everything else on Go stdlib and existing code. The key architectural decision is to use separate interfaces (`Generator`, `CoverageReporter`) rather than extending the existing `Parser` interface, enabling incremental rollout across all 6 schedulers without breaking changes. All IR changes must be strictly additive with `omitempty` JSON tags to avoid breaking the Python SDK's Pydantic deserialization -- this is the single most important constraint across every phase.

The top risks are: (1) Python SDK deserialization breaking silently when IR types change, (2) constraint parsing losing boolean structure by flattening to flat lists, (3) environment variable resolution conflating parse-time identification with runtime substitution, and (4) script generation producing semantically different jobs due to lossy round-trips. All four are preventable with discipline: additive-only IR changes, AST-based constraint modeling, identify-don't-resolve in the parser, and round-trip semantic equality tests. The coverage matrix and source location features are low-risk by comparison.

## Key Findings

### Recommended Stack

Only one new dependency is needed. `participle/v2` (v2.1.4, MIT, zero transitive dependencies) provides grammar-based parsing with built-in source location tracking for Slurm, PBS, and LSF constraint expressions. These constraint grammars are real boolean algebras with operators, grouping, and count modifiers that cannot be handled by regex. Everything else -- script generation (`text/template`), env var expansion (`os.Expand` pattern), source locations (custom `SourceSpan` type), error recovery (extend existing `ErrorList`), and coverage matrix (`go:generate`) -- uses Go stdlib or extends existing code.

**Core technologies:**
- `participle/v2` v2.1.4: Constraint expression parsing -- struct-tag grammar definitions with automatic position tracking on AST nodes; zero external dependencies
- `text/template` (stdlib): Script generation -- embedded templates via `//go:embed` for each scheduler's output format
- `os.Expand` pattern (stdlib): Environment variable resolution -- custom mapping function for scheduler-specific variables without actual env lookup

### Expected Features

**Must have (table stakes):**
- Slurm constraint tokenization (`&`, `|`, `()`, `[]`, `*N` operators) with AST preservation
- PBS heterogeneous chunk parsing (`+` separator for multi-chunk `select` statements)
- LSF `-R` full section parsing (all 7 section types, not just `rusage`/`span`)
- Script generators for Slurm, PBS, and LSF (JobSpec to scheduler script)
- Partial parse results: always return a non-nil JobSpec alongside error/warning lists
- Per-directive error recovery with diagnostic reporting
- Column-level source location tracking on directives
- Coverage matrix data structure auto-generated from directive mapping tables
- Environment variable cross-reference table (Slurm var <-> PBS var <-> LSF var)
- Filename pattern translation (`%j` <-> `$PBS_JOBID` <-> `%J`)

**Should have (differentiators):**
- Environment variable substitution in script body during cross-scheduler translation
- "Did you mean?" suggestions for unknown/misspelled directives
- Cross-scheduler equivalence matrix (machine-readable)
- Round-trip correctness tests: `parse(generate(parse(x))) == parse(x)`
- CLI `convert` command for one-step scheduler-to-scheduler translation
- `FieldOrigin` map linking JobSpec fields to source directive locations

**Defer (anti-features / v3+):**
- Slurm extra constraints (`XAND`/`XOR` operators from 23.11+) -- too new, low adoption
- LSF multi-phase rusage and `affinity[]`/`cu[]` -- extremely rare
- Constraint evaluation against live node inventory -- couples parser to runtime
- HTCondor script generation -- fundamentally different submit-file format
- Auto-optimization during translation -- changing user intent is dangerous
- Interactive job translation (`salloc`, `qsub -I`) -- different workflow entirely

### Architecture Approach

All v2.0 features are additive branches on the existing parse pipeline. The current flow (`io.Reader -> Parser.Parse() -> ir.JobSpec -> skypilot.ConvertJobSpec()`) gains two new output paths: `Generator.Generate()` for script production and optional metadata attachments (`SourceMap`, `ParseCoverage`, `UnresolvedVars`) on JobSpec. No existing paths are modified. New capabilities use separate Go interfaces checked via type assertion, so parsers can adopt features incrementally without breaking the `Parser` contract.

**Major components:**
1. **Constraint sub-parsers** (`pkg/hpcparser/constraint/`) -- participle-powered grammars per scheduler, invoked only for complex value fields; layered on top of existing regex extraction
2. **Script generators** (co-located as `generator.go` per scheduler package) -- reuse `DirectiveMapping` tables in reverse; template-based output with `//go:embed`
3. **Environment resolver** (`pkg/hpcparser/envresolve/`) -- post-processing pass on structured JobSpec, not pre-processing on raw input; identifies scheduler vars and maps cross-scheduler equivalents
4. **SourceMap** (on `ir.JobSpec`) -- separate tracking structure mapping field paths to directive indices; opt-in via `WithSourceTracking()` option for zero overhead by default
5. **CoverageReporter** (optional interface) -- derived from existing `DirectiveMapping` tables; auto-generated, CI-validated

### Critical Pitfalls

1. **Python SDK deserialization breaks silently on IR type changes** -- Never rename or change the type of existing JSON fields. All new fields must use `omitempty`. Add a CI job that validates Go JSON output against the Python Pydantic schema. If a type must change, add a new field name alongside the old one.

2. **Constraint parsing flattens boolean structure** -- Slurm `(gpu&a100)|(gpu&v100)` must be modeled as an AST with `And`/`Or` nodes, not a flat feature list. Design the constraint AST before implementing any scheduler parser. Test with real boolean expressions, not just single-feature strings.

3. **Environment variable resolution changes script semantics** -- Scheduler env vars (`$SLURM_JOB_ID`) are runtime values. The parser must IDENTIFY them, not RESOLVE them. Resolution belongs in a separate translation pass. Slurm `%j` format specifiers are directive syntax, not shell variables -- must not enter the env var resolver.

4. **Script generation produces semantically different jobs** -- Use `Directives[]` array for same-scheduler reconstruction, not normalized IR fields. Define semantic equality (same resources requested) rather than textual equality. Never normalize memory units during parsing.

5. **Error recovery silently drops directives** -- A typo like `--mmem=4G` ends up in `Extensions` with no warning. Every recovered error must produce a diagnostic entry. Fuzzy-match unknown directives against known ones (Levenshtein distance 1).

## Implications for Roadmap

Based on research, suggested phase structure:

### Phase 1: IR Foundation and Resource Constraints
**Rationale:** Every other feature depends on the IR being complete. Resource constraint parsing follows the exact same pattern as existing code (add fields, add mappings, add cases) and is the most natural extension. The `SourceMap` type should be defined now to shape how `applyMapping()` evolves, even if not wired in yet.
**Delivers:** New `ir.Resources` fields (MemoryPerCPU, CustomResources, Licenses, etc.), `ir.SourceMap` type definition, `ir.NormalizeResources()`, constraint sub-parsers for Slurm/PBS/LSF using participle, updated directive tables in all 6 schedulers, updated `skypilot.MapResources()`.
**Addresses:** Resource constraint parsing (Feature 1), source tracking types (Feature 5 infrastructure)
**Avoids:** Pitfall 2 (constraint flattening) by designing AST first; Pitfall 1 (SDK breakage) by using additive-only IR changes

### Phase 2: Error Recovery and Source Location Wiring
**Rationale:** With IR fields defined, enhance `applyMapping()` in all parsers to record source locations and report parse failures instead of silently dropping values. This is the hardest phase because it touches all 6 parser implementations -- but the changes per parser follow a mechanical pattern.
**Delivers:** `WithSourceTracking()` parser option, `ParseResult` type and `ParseDetailed()` on Registry, `ParseCoverage` map, updated `applyMapping()` in all 6 parsers, diagnostic reporting for malformed directives, fuzzy matching for unknown flags.
**Addresses:** Partial parsing (Feature 4), source location wiring (Feature 5)
**Avoids:** Pitfall 5 (silent directive drops) by mandating diagnostic list; Pitfall 6 (performance regression) by making source tracking opt-in; Pitfall 8 (interface breakage) by using separate interfaces

### Phase 3: Environment Variable Resolution
**Rationale:** Independent of other features. Clean boundary (new package, operates on existing JobSpec). Can potentially be built in parallel with Phase 2.
**Delivers:** `pkg/hpcparser/envresolve/` package, `WithEnvironment()` parser option, `UnresolvedVars` field on JobSpec, scheduler-specific variable mapping tables (Slurm/PBS/LSF), filename pattern translation.
**Addresses:** Environment variable resolution (Feature 2)
**Avoids:** Pitfall 3 (resolving runtime vars at parse time) by identifying only; Pitfall 10 (Slurm `%j` confusion) by context-aware token classification

### Phase 4: Script Generation
**Rationale:** Needs complete resource fields (Phase 1) and benefits from source tracking (Phase 2) for round-trip fidelity. This is the "killer feature" for migration teams. Generators reuse existing `DirectiveMapping` tables in reverse.
**Delivers:** `Generator` interface, generators for Slurm/PBS/LSF (at minimum), `RegisterAllGenerators()`, `Registry.Generate()`, embedded templates via `//go:embed`, round-trip semantic equality tests, CLI `convert` command.
**Addresses:** Script generation (Feature 3)
**Avoids:** Pitfall 4 (lossy round-trips) by using Directives array for same-scheduler reconstruction; Pitfall 9 (syntax-only tests) by requiring re-parse round-trip assertions

### Phase 5: Coverage Matrix and Polish
**Rationale:** Needs complete directive tables from Phase 1 and benefits from generators existing (Phase 4) so coverage can report both parseable and generatable directives. Low complexity, high documentation value. Good closing phase for v2.0.
**Delivers:** `CoverageReporter` optional interface, coverage implementations in all 6 schedulers, `Registry.CoverageMatrix()`, auto-generated Markdown/JSON coverage reports, CI golden file tests, cross-scheduler equivalence matrix.
**Addresses:** Coverage matrix (Feature 6)
**Avoids:** Pitfall 7 (stale matrix) by auto-generating from code with CI enforcement

### Phase Ordering Rationale

- **IR first:** Phases 2-5 all depend on the IR being complete. Constraint parsing in Phase 1 is the largest IR change.
- **Error recovery before generation:** Generators benefit from knowing which fields were successfully parsed. The `ParseCoverage` metadata from Phase 2 informs generation decisions.
- **Env vars independent:** Phase 3 has no dependency on Phase 2 and could run in parallel if resources allow.
- **Generation needs constraints:** Phase 4 cannot translate constraints without the AST from Phase 1. Deferring generation after constraint parsing avoids raw-string passthrough that would need to be reworked.
- **Coverage last:** Pure documentation/quality feature that benefits from all other features being stable.

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 1 (Constraints):** Slurm bracket syntax `[(f1|f2)*N&f3*M]` and LSF `select[]` boolean expressions are complex grammars. Need participle grammar prototyping before committing to implementation plan.
- **Phase 4 (Generation):** Semantic gaps in cross-scheduler translation (CPU specification semantics differ fundamentally between Slurm per-task, PBS per-chunk, and LSF total+span). Needs mapping table design research.

Phases with standard patterns (skip deep research):
- **Phase 2 (Error Recovery):** Mechanical pattern -- enhance `applyMapping()` per scheduler. Well-understood compiler design (panic mode + error productions).
- **Phase 3 (Env Vars):** Data-driven feature. Variable tables are documented in official scheduler docs.
- **Phase 5 (Coverage):** Straightforward code generation from existing directive tables.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | Only 1 new dep (participle), verified on pkg.go.dev, zero transitive deps. All other tools are stdlib. |
| Features | HIGH | Feature set verified against official Slurm/PBS/LSF docs and existing codebase analysis. Clear table-stakes vs. differentiator distinction. |
| Architecture | HIGH | Based on direct analysis of existing codebase patterns. All changes are additive to proven architecture. |
| Pitfalls | HIGH | Derived from codebase analysis of actual IR types, parser interfaces, and SDK contracts. All critical pitfalls have concrete prevention strategies. |

**Overall confidence:** HIGH

### Gaps to Address

- **PBS Pro version differences:** PBS Pro and OpenPBS/Torque have divergent `select` syntax. Research used 2021 PBS Pro docs. Verify against current PBS Pro 2024+ if targeting recent installations.
- **LSF `select[]` full grammar:** The boolean expression grammar for LSF `select[]` (with `&&`, `||`, comparison operators, `defined()`) needs a participle grammar prototype to validate feasibility before committing to Phase 1 scope.
- **Grid Engine and HTCondor generators:** Deferred from v2.0 but users may request. Need to assess demand before v2.1 planning.
- **Performance baseline:** No current benchmark data for constraint parsing. Need to establish baselines in Phase 1 before Phase 2 adds source tracking overhead.

## Sources

### Primary (HIGH confidence)
- [Slurm sbatch documentation](https://slurm.schedmd.com/sbatch.html) -- constraint syntax, env vars, filename patterns
- [Slurm extra_constraints](https://slurm.schedmd.com/extra_constraints.html) -- new constraint operators
- [IBM Spectrum LSF resource requirement strings](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=requirements-resource-requirement-strings) -- LSF `-R` syntax
- [participle/v2 on pkg.go.dev](https://pkg.go.dev/github.com/alecthomas/participle/v2) -- v2.1.4, MIT, 451 importers
- Existing codebase: `pkg/hpcparser/` (all parser implementations, IR types, SDK contracts)

### Secondary (MEDIUM confidence)
- [NASA HECC PBS environment variables](https://www.nas.nasa.gov/hecc/support/kb/pbs-environment-variables_178.html) -- PBS env var reference
- [NIH PBS to Slurm migration guide](https://hpc.nih.gov/docs/pbs2slurm.html) -- migration tool survey
- [BSC LSF references](https://www.bsc.es/support/LSF/9.1.2/) -- LSF env vars and resource strings
- Error recovery literature: GeeksforGeeks compiler design, Laurence Tratt's blog

### Tertiary (needs validation)
- PBS Pro 2021 select syntax docs -- may differ from current versions
- LSF `select[]` full boolean grammar -- needs prototype validation

---
*Research completed: 2026-03-10*
*Ready for roadmap: yes*
