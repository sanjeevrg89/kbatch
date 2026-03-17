# Roadmap: HPC Script Parser & Deployer

## Milestones

- v1.0 MVP - Phases 1-9 (shipped 2026-03-07)
- v1.1 Open Source Polish - Phases 10-15 (shipped 2026-03-09)
- v2.0 Parsing Intelligence & Production Readiness - Phases 16-20 (shipped 2026-03-14)
- v2.1 Advanced Parsing & WebAssembly - Phases 21-25 (in progress)

## Phases

<details>
<summary>v1.0 MVP (Phases 1-9) - SHIPPED 2026-03-07</summary>

See `.planning/milestones/v1.0-ROADMAP.md` for full details.

9 phases, 33 plans completed. Delivered: 6 scheduler parsers, CLI tool, Python SDK, Sky Pilot deployment with multi-cloud support.

</details>

<details>
<summary>v1.1 Open Source Polish (Phases 10-15) - SHIPPED 2026-03-09</summary>

See `.planning/milestones/v1.1-ROADMAP.md` for full details.

6 phases, 15 plans executed (2 skipped due to content filter). Delivered: documentation, release infrastructure, community contribution files. 17/20 requirements satisfied.

</details>

<details>
<summary>v2.0 Parsing Intelligence & Production Readiness (Phases 16-20) - SHIPPED 2026-03-14</summary>

See `.planning/milestones/v2.0-ROADMAP.md` for full details.

5 phases, 24 plans completed. Delivered: structured constraint ASTs, environment variable resolution, reverse-direction script generation (6 schedulers), programmatic coverage matrix, and comprehensive diagnostics with source location tracking.

</details>

### v2.1 Advanced Parsing & WebAssembly (In Progress)

**Milestone Goal:** Complete parsing coverage with array jobs and dependency graphs across all 6 schedulers, then compile the parser to WebAssembly for browser playground and edge runtime deployment.

#### Phase 21: IR Foundation Types
**Goal**: ArraySpec and DependencyExpr IR types exist with helper methods, Python SDK models, and DAG utilities -- ready for all 6 scheduler parsers to populate
**Depends on**: Phase 20 (v2.0 coverage matrix infrastructure)
**Requirements**: ARR-01, ARR-08, ARR-09, ARR-11, DEP-01, DEP-02, DEP-10, DEP-11
**Success Criteria** (what must be TRUE):
  1. User can construct an ArraySpec with ranges, step, and throttle, call Expand() to get all indices, and call Count() without expanding
  2. User can construct a DependencyExpr tree with all 9 dependency types and boolean operators (AND/OR/NOT)
  3. User can build a DAG from DependencyExpr nodes, run topological sort, and detect cycles with clear error messages
  4. User can validate an ArraySpec and receive warnings for oversized arrays, zero-index steps, and throttle-exceeds-size
  5. Python SDK exposes ArraySpec, ArrayRange, DependencyExpr, DependencyType, and DependencyOp as Pydantic models that round-trip through JSON
**Plans**: 3 (21-01: Go IR types, 21-02: DAG utilities, 21-03: Python SDK models)

#### Phase 22: Array Job Parsing & Generation
**Goal**: All 6 scheduler parsers extract array job directives into structured ArraySpec, and all 6 generators emit correct array directives from ArraySpec
**Depends on**: Phase 21
**Requirements**: ARR-02, ARR-03, ARR-04, ARR-05, ARR-06, ARR-07, ARR-12, GEN-01
**Success Criteria** (what must be TRUE):
  1. Parsing a Slurm script with `--array=0-15:2%4` produces an ArraySpec with ranges=[0-15], step=2, throttle=4
  2. Parsing PBS `-J`, LSF `-J "name[range]"`, SGE `-t`/`-tc`, and HTCondor `queue N` each produce a correct ArraySpec
  3. LoadLeveler multi-step scripts produce a diagnostic explaining they are not array jobs, with no ArraySpec populated
  4. All 6 generators produce syntactically correct array directives when given an ArraySpec (verified by re-parsing generated output)
  5. Array environment variables (SLURM_ARRAY_TASK_ID, PBS_ARRAY_INDEX, SGE_TASK_ID, etc.) appear in the cross-reference table
**Plans**: 4 plans
Plans:
- [x] 22-01-PLAN.md -- ParseArraySpec + ParseLSFArraySpec shared functions (TDD)
- [x] 22-02-PLAN.md -- Slurm, PBS, SGE parser + generator wiring
- [x] 22-03-PLAN.md -- LSF, HTCondor, LoadLeveler parser + generator wiring
- [x] 22-04-PLAN.md -- Array env var cross-reference table entries

#### Phase 23: Dependency Graph Parsing & Generation
**Goal**: All 6 scheduler parsers extract job dependency directives into structured DependencyExpr, including LSF boolean expressions via recursive descent
**Depends on**: Phase 21
**Requirements**: DEP-03, DEP-04, DEP-05, DEP-06, DEP-07, DEP-08, GEN-02
**Success Criteria** (what must be TRUE):
  1. Parsing Slurm `--dependency=afterok:123,afterfail:456` produces a DependencyExpr with correct types and target IDs
  2. Parsing PBS `-W depend=afterok:123.server` produces a DependencyExpr with array dependency type support
  3. Parsing LSF `-w "done(job1) && (exit(job2) || ended(job3))"` produces a nested DependencyExpr tree with correct boolean structure
  4. SGE `-hold_jid`, HTCondor DAGMan PARENT/CHILD edges, and LoadLeveler `#@ dependency` each produce correct DependencyExpr nodes
  5. All 6 generators emit syntactically correct dependency directives from a DependencyExpr
**Plans**: 4 plans
Plans:
- [x] 23-01-PLAN.md -- LSF recursive descent dependency parser (TDD)
- [x] 23-02-PLAN.md -- IsValidDependencyType + deptype_map + Slurm/PBS wiring
- [x] 23-03-PLAN.md -- SGE + LoadLeveler + HTCondor dependency wiring
- [x] 23-04-PLAN.md -- LSF parser wiring + generator serialization

#### Phase 24: Cross-Scheduler Translation & Polish
**Goal**: Array and dependency fields survive cross-scheduler translation with lossy-translation diagnostics, and the coverage matrix reflects the new directive support
**Depends on**: Phase 22, Phase 23
**Requirements**: ARR-10, DEP-09, GEN-03, GEN-04, COV-01, COV-02
**Success Criteria** (what must be TRUE):
  1. Translating a Slurm array job to PBS correctly maps the range but emits a diagnostic that throttle is not supported
  2. Translating an LSF OR-dependency to Slurm emits a diagnostic that OR-deps have no Slurm equivalent
  3. Round-trip tests pass for array and dependency fields across all scheduler pairs (parse source, generate target, re-parse target, compare)
  4. Coverage matrix includes array and dependency directive entries for all 6 schedulers, queryable via CLI and programmatic API
  5. Diagnostic suggestions fire for common cross-scheduler mistakes (e.g., using Slurm array syntax in a PBS script)
**Plans**: 5 plans
Plans:
- [x] 24-01-PLAN.md -- DetailedGenerator interface + wire all 6 generators
- [x] 24-02-PLAN.md -- Coverage table updates (MapsTo fix + Notes)
- [x] 24-03-PLAN.md -- Cross-scheduler typo/suggestion patterns
- [x] 24-04-PLAN.md -- 30-pair round-trip tests (array + dependency)
- [x] 24-05-PLAN.md -- Translate() convenience function + integration tests

#### Phase 25: WASM Compilation & Browser Playground
**Goal**: The parser runs in the browser and edge runtimes via WebAssembly, with a working playground for interactive script translation
**Depends on**: Phase 24 (full parsing capability available for WASM)
**Requirements**: WASM-01, WASM-02, WASM-03, WASM-04, WASM-05, WASM-06, WASM-07
**Success Criteria** (what must be TRUE):
  1. Running `GOOS=js GOARCH=wasm go build ./cmd/hpcparser-wasm/` produces a working WASM binary under 8MB uncompressed
  2. JavaScript code can call Parse(), Generate(), and Detect() on the WASM module and receive correct JSON results
  3. A WASI build (`GOOS=wasip1 GOARCH=wasm`) runs successfully in wasmtime or a Deno/Cloudflare Workers environment
  4. Opening the browser playground HTML file allows pasting an HPC script, auto-detecting the scheduler, selecting a target scheduler, and viewing the translated output
  5. The WASM binary excludes CLI, cloud, and k8s packages (verified by build tags keeping binary size minimal)
**Plans**: TBD

## Progress

| Phase | Milestone | Plans Complete | Status | Completed |
|-------|-----------|----------------|--------|-----------|
| 1-9 | v1.0 MVP | 33/33 | Complete | 2026-03-07 |
| 10. Code Quality | v1.1 | 4/4 | Complete | 2026-03-08 |
| 11. Documentation | v1.1 | 4/4 | Complete | 2026-03-08 |
| 12. Release Infrastructure | v1.1 | 3/3 | Complete | 2026-03-09 |
| 13. Community Readiness | v1.1 | 1/2 | Partial | 2026-03-09 |
| 14. Documentation Fixes | v1.1 | 3/3 | Complete | 2026-03-09 |
| 15. Community Governance | v1.1 | 0/1 | Skipped | 2026-03-09 |
| 16. Source Location & Error Recovery | v2.0 | 6/6 | Complete | 2026-03-11 |
| 17. Resource Constraint Parsing | v2.0 | 5/5 | Complete | 2026-03-11 |
| 18. Environment Variable Resolution | v2.0 | 4/4 | Complete | 2026-03-12 |
| 19. Script Generation | v2.0 | 4/4 | Complete | 2026-03-14 |
| 20. Coverage Matrix | v2.0 | 5/5 | Complete | 2026-03-14 |
| 21. IR Foundation Types | v2.1 | 3/3 | Complete | 2026-03-16 |
| 22. Array Job Parsing & Generation | v2.1 | 4/4 | Complete | 2026-03-16 |
| 23. Dependency Parsing & Generation | v2.1 | 4/4 | Complete | 2026-03-17 |
| 24. Cross-Scheduler Translation & Polish | v2.1 | 5/5 | Complete | 2026-03-17 |
| 25. WASM Compilation & Playground | v2.1 | 0/TBD | Not started | - |

---
*Roadmap created: 2026-03-08*
*Last updated: 2026-03-17 -- Phase 24 complete (5/5 plans, verified). Phase 25 ready to plan.*
