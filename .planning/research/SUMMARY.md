# Project Research Summary

**Project:** QuantumHPC Parser -- v3.0 Array Jobs, Dependency Graphs, and WASM
**Domain:** HPC script parser and cross-scheduler translator
**Researched:** 2026-03-15
**Confidence:** HIGH

## Executive Summary

This milestone adds three capabilities to the HPC parser: structured array job parsing, structured dependency graph parsing, and WebAssembly compilation for browser/edge deployment. The existing codebase has a clean, proven pattern for this kind of extension -- raw string fields coexisting with structured AST types (as seen with `Constraints` + `ConstraintExpr`). Array and dependency parsing follow this same pattern exactly, adding `ArraySpec` and `DependencySpec` alongside the existing `ArrayIndex` and `Dependencies` fields. No new Go module dependencies are required for any of these features.

The recommended approach is to build IR types first, then implement per-scheduler parsers, then generators, then WASM -- in that order. Array parsing is simpler and should come before dependency parsing because it establishes the implementation pattern with lower risk. Dependency parsing is the hardest part of this milestone due to LSF's boolean expression language (`done(A) && (exit(B) || ended(C))`), which requires a real recursive descent parser. WASM compilation uses standard Go (`GOOS=js GOARCH=wasm`); TinyGo is ruled out because participle requires full reflection support. The expected WASM binary is 5-8 MB uncompressed, ~2 MB gzipped.

The primary risks are: (1) LSF dependency expressions being a full boolean algebra that needs a proper parser, not string splitting; (2) Python SDK breakage if existing field types are changed rather than extended; (3) WASM binary bloat from transitive cloud SDK imports; and (4) lossy cross-scheduler translations (Slurm throttle has no PBS equivalent, LSF OR-dependencies have no Slurm equivalent) that must produce explicit diagnostics rather than silent data loss. All risks have clear mitigations documented in the research.

## Key Findings

### Recommended Stack

No new Go module dependencies are needed. All three features use stdlib or hand-rolled code. The only build-tool addition is `binaryen` (wasm-opt) for WASM binary size optimization.

**Core technologies:**
- **Standard Go WASM compiler** (`GOOS=js GOARCH=wasm`): browser target; `GOOS=wasip1 GOARCH=wasm` for edge/WASI -- TinyGo is incompatible with participle's reflection usage
- **Hand-rolled DAG** (~100 lines): topological sort + cycle detection for dependency graphs -- `dominikbraun/graph` rejected (v0 API instability, 95% unused surface area, last release July 2023)
- **Hand-rolled array range parser** (~50 lines): domain-specific syntax too simple for participle, no established library exists
- **binaryen/wasm-opt** (build tool only): WASM binary size optimization, ~30% reduction

### Expected Features

**Must have (table stakes):**
- ARRAY-01/02: Parse array syntax into structured `ArraySpec` for all 6 schedulers
- DEP-01/02: Parse dependency syntax into structured `DependencySpec` for all 6 schedulers
- ARRAY-03/DEP-03: Cross-scheduler translation for both arrays and dependencies
- GEN-01/02: Script generation from structured types (round-trip correctness)
- COV-01: Coverage matrix updates for new directive types

**Should have (differentiators):**
- DIFF-01: Array index expansion and validation (catches common user errors)
- DIFF-03: LSF full boolean dependency expression parser (finance/pharma HPC)
- DIFF-05: WASM browser playground (zero-install demo, marketing tool)
- DIFF-06: Diagnostic suggestions for array/dependency translation issues

**Defer (v2+):**
- DIFF-02: Multi-script dependency graph cycle detection (requires workflow mode)
- DIFF-04: HTCondor advanced queue variants (`queue matching`, `queue from`) -- `queue N` covers 80%
- DIFF-07: LoadLeveler multi-step job parsing (low demand scheduler)

### Architecture Approach

The architecture extends the existing IR layer with two new structured types (`ArraySpec`, `DependencySpec`) using the proven raw+structured dual pattern. Two new packages (`pkg/hpcparser/array/`, `pkg/hpcparser/dependency/`) house per-scheduler parse and format functions, mirroring the existing `pkg/hpcparser/constraint/` structure. WASM is a build-target concern handled by a thin `cmd/hpcparser-wasm/` entry point that imports only parser packages -- no CLI, cloud SDKs, or filesystem dependencies.

**Major components:**
1. **`ir/array.go` + `ir/dependency.go`** -- New IR types (ArraySpec, ArrayRange, DependencySpec, DependencyEdge, DependencyType)
2. **`pkg/hpcparser/array/`** -- Per-scheduler array parse/format functions (slurm.go, pbs.go, lsf.go, gridengine.go, htcondor.go)
3. **`pkg/hpcparser/dependency/`** -- Per-scheduler dependency parse/format functions, including LSF expression parser
4. **`pkg/hpcparser/dag/`** -- Simple DAG (~100 lines) for dependency graph operations
5. **`cmd/hpcparser-wasm/`** -- Browser WASM entry point exposing parse/detect/generate/convert/validate via syscall/js
6. **`cmd/hpcparser-wasi/`** -- Edge/WASI entry point using go:wasmexport

### Critical Pitfalls

1. **TinyGo cannot compile participle (reflect dependency)** -- Use standard Go WASM only. Do not waste time attempting TinyGo. Accept 5-8 MB binary size.
2. **Python SDK breaks if existing field types change** -- NEVER change `array_index: str` or `dependencies: List[str]`. Add new fields (`array_spec`, `dependency_spec`) alongside existing ones. Ship Python model updates in the SAME release as Go IR changes.
3. **LSF dependency expressions are a full boolean algebra** -- Cannot be handled with string splitting or regex. Requires recursive descent parser for `done()`, `exit()`, `&&`, `||`, `!`, parentheses. Budget extra time.
4. **WASM binary bloat from transitive imports** -- The go.mod includes AWS/GCP/Azure SDKs. If any import path from the WASM entry point transitively reaches these, binary explodes to 30MB+. Verify dependency tree in CI; set size budget (10MB uncompressed).
5. **HTCondor `queue` is NOT an array job** -- Do not map `queue var in (list)` or `queue matching` to `ArraySpec`. HTCondor queue creates independent jobs with variable substitution; keep in Extensions with its own typed structure.

## Implications for Roadmap

Based on research, suggested phase structure:

### Phase 1: IR Foundation Types

**Rationale:** All downstream work depends on these types being defined. Both ArraySpec and DependencySpec should be added to the IR at once to avoid two rounds of JobSpec changes.
**Delivers:** `ArraySpec`, `ArrayRange`, `DependencySpec`, `DependencyEdge`, `DependencyType` types in `ir/`. Updated `JobSpec` with new optional fields. Python SDK Pydantic models for all new types.
**Addresses:** ARRAY-02, DEP-02
**Avoids:** Pitfall 7 (Python SDK breakage) by adding new fields alongside existing ones from day one.

### Phase 2: Array Job Parsing and Generation

**Rationale:** Array parsing is simpler than dependency parsing and establishes the per-scheduler parse/format implementation pattern. Lower risk first.
**Delivers:** `pkg/hpcparser/array/` package with all 6 scheduler parsers and formatters. Wired into each scheduler's parser and generator. Coverage table updates. Round-trip tests with array directives.
**Addresses:** ARRAY-01, ARRAY-03, GEN-01, DIFF-01 (expansion/validation), output path placeholder translation
**Avoids:** Pitfall 1 (HTCondor queue conflation), Pitfall 6 (round-trip test gaps), Pitfall 11 (output path placeholders)

### Phase 3: Dependency Graph Parsing and Generation

**Rationale:** Depends on the pattern established in Phase 2. LSF boolean expression parsing is the highest-risk item in this milestone and should not block array job delivery.
**Delivers:** `pkg/hpcparser/dependency/` package with all 6 scheduler parsers and formatters. `pkg/hpcparser/dag/` for graph operations. LSF expression parser. Coverage updates. Round-trip tests.
**Addresses:** DEP-01, DEP-03, GEN-02, DIFF-03 (LSF expressions), DIFF-06 (diagnostic suggestions)
**Avoids:** Pitfall 2 (raw string semantics loss), Pitfall 10 (DAGMan model conflation), Pitfall 12 (multi-script validation scope)

### Phase 4: WASM Compilation and Playground

**Rationale:** Independent from array/dependency work but benefits from having the complete feature set available. Can start in parallel once Phase 1 is done, but playground is most valuable with all features working.
**Delivers:** `cmd/hpcparser-wasm/` browser entry point. `cmd/hpcparser-wasi/` edge entry point. JS API wrapper with TypeScript types. Minimal HTML playground. Makefile and goreleaser integration. Binary size optimization with wasm-opt.
**Addresses:** DIFF-05 (WASM playground)
**Avoids:** Pitfall 3 (TinyGo), Pitfall 4 (Go internals leaking to JS), Pitfall 8 (binary bloat), Pitfall 9 (edge runtime limits)

### Phase 5: Coverage, Diagnostics, and Polish

**Rationale:** Cross-cutting concerns that span all previous phases. Best done after features stabilize.
**Delivers:** COV-01 (full coverage matrix for array/dependency). Enhanced diagnostic suggestions for lossy translations. Documentation. Integration test suite across all scheduler pairs.
**Addresses:** COV-01, DIFF-06 (remaining diagnostics)

### Phase Ordering Rationale

- Phase 1 before everything: IR types are the foundation that all parsers, generators, and tests depend on.
- Phase 2 before Phase 3: Array parsing is mechanically similar but lower complexity. It proves the pattern (new package, per-scheduler files, parser wiring, generator updates, coverage updates, round-trip tests) before tackling the harder dependency parsing.
- Phase 3 after Phase 2: LSF boolean expressions are the highest-risk item. Isolating this risk in its own phase means array job delivery is not blocked by LSF expression parser complexity.
- Phase 4 is semi-independent: WASM build can start after Phase 1 (it needs stable IR types) but the playground is most valuable after Phases 2-3.
- Phase 5 last: Polish and coverage are best done when features are stable.

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 3 (Dependency Parsing):** LSF `-w` expression grammar needs a formal specification. The research provides the grammar outline but implementation will need careful testing against real-world LSF scripts. LoadLeveler dependency expressions with return code comparisons also need research.
- **Phase 4 (WASM):** Edge runtime feasibility (Cloudflare Workers free tier 3MB limit vs ~2MB gzipped binary) needs empirical validation. WASM startup time with participle initialization needs benchmarking.

Phases with standard patterns (skip research-phase):
- **Phase 1 (IR Types):** Follows the established `ConstraintExpr` pattern exactly. No unknowns.
- **Phase 2 (Array Parsing):** All scheduler syntaxes are well-documented. Range parsing is straightforward arithmetic.
- **Phase 5 (Coverage/Polish):** Existing coverage infrastructure handles this. Bookkeeping, not design.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | Zero new Go dependencies. All verified against official docs. TinyGo incompatibility confirmed via official TinyGo reflect support page. |
| Features | HIGH | Array and dependency syntax verified against official scheduler docs for all 6 schedulers. Feature dependency graph is clear. |
| Architecture | HIGH | Based on direct source code analysis. Extends proven patterns (raw+structured dual fields, per-scheduler packages). |
| Pitfalls | HIGH | Critical pitfalls (TinyGo/reflect, Python SDK breakage, LSF expressions) are well-documented with clear mitigations. |

**Overall confidence:** HIGH

### Gaps to Address

- **LSF `-w` expression edge cases:** The grammar outline covers standard usage but LSF also supports `calendar()`, `file()`, `event()` conditions and exit code ranges (`exit(job, >= 2 && <= 5)`). Need to verify full grammar during Phase 3 planning.
- **WASM binary size empirical measurement:** Estimated 5-8 MB based on component analysis but actual measurement needed before committing to edge runtime support. Build a spike early in Phase 4.
- **Cloudflare Workers free tier feasibility:** 3 MB gzipped limit may be too tight. Need to measure after building. May need scheduler-specific WASM builds or paid plan only.
- **HTCondor advanced queue semantics:** `queue matching` and `queue from` are deferred but the boundary between `queue N` (mapped to ArraySpec) and advanced forms (kept in Extensions) needs explicit tests.
- **Multi-script workflow mode:** Dependency cycle detection (DIFF-02) requires processing multiple scripts together. The API for this does not exist yet. Deferred but needs design consideration.

## Sources

### Primary (HIGH confidence)
- [Slurm Job Array Support](https://slurm.schedmd.com/job_array.html) -- array syntax, MaxArraySize, throttle
- [Slurm sbatch](https://slurm.schedmd.com/sbatch.html) -- dependency types, full directive reference
- [Go WebAssembly Wiki](https://go.dev/wiki/WebAssembly) -- official WASM build instructions
- [Go WASI Blog](https://go.dev/blog/wasi) -- wasip1 port documentation
- [Go wasmexport Blog](https://go.dev/blog/wasmexport) -- go:wasmexport for WASI
- [TinyGo Reflect Limitations](https://tinygo.org/docs/reference/lang-support/) -- reflect gaps confirmed
- [IBM LoadLeveler 5.1.0 Multi-Step Jobs](https://www.ibm.com/docs/en/loadleveler/5.1.0) -- multi-step dependency syntax
- [HTCondor condor_submit Manual](https://htcondor.readthedocs.io/en/latest/man-pages/condor_submit.html) -- queue variants
- [Oracle SGE Array Jobs](https://docs.oracle.com/cd/E19957-01/820-0699/i999498/index.html) -- -t syntax, -tc throttle
- [Cloudflare Workers Limits](https://developers.cloudflare.com/workers/platform/limits/) -- size and CPU limits
- Direct codebase analysis: ir/types.go, ir/constraint.go, schedulers/*/parser.go, roundtrip_test.go, models.py, go.mod

### Secondary (MEDIUM confidence)
- [PBS OpenPBS -J vs -t](https://community.openpbs.org/t/submitting-array-job-with-t-vs-j/2459) -- PBS Pro vs Torque differences
- [LSF Job Dependencies (DTU)](https://www.hpc.dtu.dk/?page_id=1709) -- LSF -w expression examples
- [Go WASM binary size analysis](https://dev.bitolog.com/minimizing-go-webassembly-binary-size/) -- component size estimates
- [Permify WASM Playground](https://permify.co/post/wasm-go/) -- Go WASM playground reference architecture
- [syscall/js performance issues](https://github.com/golang/go/issues/32591) -- call overhead measurements
- [dominikbraun/graph](https://github.com/dominikbraun/graph) -- v0.23.0, evaluated and rejected

---
*Research completed: 2026-03-15*
*Ready for roadmap: yes*
