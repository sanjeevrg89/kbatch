# Requirements: HPC Script Parser v2.1

**Defined:** 2026-03-15
**Core Value:** Parse any HPC job script, deploy anywhere on any cloud, with zero friction.
**Milestone:** v2.1 — Advanced Parsing & WebAssembly

## v2.1 Requirements

### Array Job Parsing

- [ ] **ARR-01**: IR extended with `ArraySpec` struct (ranges, step, throttle, raw) and `*ArraySpec` field on JobSpec
- [ ] **ARR-02**: Slurm parser extracts `--array` / `-a` into structured ArraySpec (ranges, step, throttle, comma-lists)
- [ ] **ARR-03**: PBS parser extracts `-J` into ArraySpec (ranges, step; no throttle — emit warning)
- [ ] **ARR-04**: LSF parser extracts `-J "name[range]%throttle"` into ArraySpec (parse name vs index separately)
- [ ] **ARR-05**: SGE parser extracts `-t` range and separate `-tc` throttle into unified ArraySpec
- [ ] **ARR-06**: HTCondor parser maps `queue N` to ArraySpec with range 0..N-1 (advanced queue forms stored in Extensions)
- [ ] **ARR-07**: LoadLeveler multi-step jobs NOT mapped to ArraySpec (emit diagnostic; model as separate concept)
- [ ] **ARR-08**: ArraySpec.Expand() returns all valid indices, Count() returns total without expanding
- [ ] **ARR-09**: ArraySpec.Validate() warns on common issues (oversized arrays, step producing no indices, throttle > size)
- [ ] **ARR-10**: Cross-scheduler array translation in generators with lossy-translation diagnostics
- [ ] **ARR-11**: Python SDK Pydantic models for ArraySpec and ArrayRange
- [ ] **ARR-12**: Array-related environment variables added to cross-reference table (SLURM_ARRAY_TASK_ID, PBS_ARRAY_INDEX, etc.)

### Dependency Graph Parsing

- [ ] **DEP-01**: IR extended with `DependencyExpr` AST (Op, Type, Targets, Negate, Children) and `*DependencyExpr` field on JobSpec
- [ ] **DEP-02**: `DependencyType` constants for all cross-scheduler dependency types (afterok, afterfail, afterany, afterstart, aftercorr, singleton, before, beforeok, beforefail)
- [ ] **DEP-03**: Slurm parser extracts `--dependency` into DependencyExpr (6+ types, comma-separated, colon-separated IDs)
- [ ] **DEP-04**: PBS parser extracts `-W depend=` into DependencyExpr (including array dependency types)
- [ ] **DEP-05**: LSF parser parses `-w` boolean expressions via recursive descent (done/exit/ended/started with &&/||/!/parens)
- [ ] **DEP-06**: SGE parser extracts `-hold_jid` and `-hold_jid_ad` into DependencyExpr (name-based holds)
- [ ] **DEP-07**: HTCondor DAGMan PARENT/CHILD edges mapped to DependencyExpr (refactor existing dagman.go)
- [ ] **DEP-08**: LoadLeveler `#@ dependency` parsed with return-code conditions into DependencyExpr
- [ ] **DEP-09**: Cross-scheduler dependency translation in generators with lossy-translation diagnostics (OR-deps, singleton)
- [ ] **DEP-10**: DAG construction from DependencyExpr with topological sort and cycle detection
- [ ] **DEP-11**: Python SDK Pydantic models for DependencyExpr, DependencyType, DependencyOp

### Script Generation Updates

- [ ] **GEN-01**: All 6 generators emit correct array directives from ArraySpec
- [ ] **GEN-02**: All 6 generators emit correct dependency directives from DependencyExpr
- [ ] **GEN-03**: Round-trip tests extended for array and dependency fields
- [ ] **GEN-04**: Diagnostic suggestions for lossy translations (PBS no throttle, Slurm no OR-deps, singleton no equivalent)

### ~~WASM Compilation~~ (Deferred to v2.2+)

WASM-01 through WASM-07 moved to Future Requirements.

### Coverage & Diagnostics Updates

- [ ] **COV-01**: Coverage matrix updated with array and dependency directive entries for all 6 schedulers
- [ ] **COV-02**: Diagnostic suggestions for common array/dependency mistakes (typos, syntax confusion across schedulers)

## Future Requirements

Deferred to v2.2+:

### WASM Compilation

- **WASM-01**: Parser compiles to WASM via `GOOS=js GOARCH=wasm` with syscall/js bindings
- **WASM-02**: WASM entry point isolated from CLI/cloud/k8s packages for minimal binary size
- **WASM-03**: JS API exposes Parse(), Generate(), Detect() functions callable from browser JavaScript
- **WASM-04**: WASI build (`GOOS=wasip1 GOARCH=wasm`) for edge runtimes
- **WASM-05**: Browser playground: minimal HTML/JS/CSS page with paste-parse-translate workflow
- **WASM-06**: Playground supports scheduler auto-detection and target scheduler selection
- **WASM-07**: WASM binary size optimized

### Advanced Features

- **ADV-01**: HTCondor advanced queue parsing (matching, from, in — variable bindings beyond simple count)
- **ADV-02**: LoadLeveler multi-step as workflow model ([]JobSpec with inter-step DAG)
- **ADV-03**: Multi-script workflow mode (parse multiple scripts, build cross-script dependency graph)
- **ADV-04**: LSF calendar/file/event dependency conditions (beyond done/exit/ended/started)
- **ADV-05**: WASM playground with syntax highlighting (Monaco/CodeMirror integration)

## Out of Scope

| Feature | Reason |
|---------|--------|
| Job ID resolution at parse time | Parser is static analysis — IDs are runtime artifacts |
| HTCondor `queue matching` glob execution | Requires filesystem access; parser must be deterministic |
| DAGMan workflow engine | Parser extracts structure, not executes workflows |
| LoadLeveler multi-step as ArraySpec | Fundamentally different abstraction (heterogeneous steps vs homogeneous tasks) |
| TinyGo WASM build | Incompatible with participle/v2 reflect usage |
| WASM playground user accounts/persistence | Scope creep — simple demo tool, iterate later |
| Semantic validation of generated scripts | Would need scheduler version + site config |

## Traceability

| Requirement | Phase | Status |
|-------------|-------|--------|
| ARR-01 | Phase 21 | Complete |
| ARR-02 | Phase 22 | Pending |
| ARR-03 | Phase 22 | Pending |
| ARR-04 | Phase 22 | Pending |
| ARR-05 | Phase 22 | Pending |
| ARR-06 | Phase 22 | Pending |
| ARR-07 | Phase 22 | Pending |
| ARR-08 | Phase 21 | Complete |
| ARR-09 | Phase 21 | Complete |
| ARR-10 | Phase 24 | Complete |
| ARR-11 | Phase 21 | Complete |
| ARR-12 | Phase 22 | Pending |
| DEP-01 | Phase 21 | Complete |
| DEP-02 | Phase 21 | Complete |
| DEP-03 | Phase 23 | Pending |
| DEP-04 | Phase 23 | Pending |
| DEP-05 | Phase 23 | Pending |
| DEP-06 | Phase 23 | Pending |
| DEP-07 | Phase 23 | Pending |
| DEP-08 | Phase 23 | Pending |
| DEP-09 | Phase 24 | Complete |
| DEP-10 | Phase 21 | Complete |
| DEP-11 | Phase 21 | Complete |
| GEN-01 | Phase 22 | Pending |
| GEN-02 | Phase 23 | Pending |
| GEN-03 | Phase 24 | Complete |
| GEN-04 | Phase 24 | Complete |
| WASM-01 | Deferred | Deferred to v2.2+ |
| WASM-02 | Deferred | Deferred to v2.2+ |
| WASM-03 | Deferred | Deferred to v2.2+ |
| WASM-04 | Deferred | Deferred to v2.2+ |
| WASM-05 | Deferred | Deferred to v2.2+ |
| WASM-06 | Deferred | Deferred to v2.2+ |
| WASM-07 | Deferred | Deferred to v2.2+ |
| COV-01 | Phase 24 | Complete |
| COV-02 | Phase 24 | Complete |

**Coverage:**
- v2.1 requirements: 29 (excluding 7 WASM deferred)
- Mapped to phases: 29
- Unmapped: 0

---
*Requirements defined: 2026-03-15*
*Last updated: 2026-03-19 -- v2.1 shipped. WASM-01 through WASM-07 deferred to v2.2+.*
