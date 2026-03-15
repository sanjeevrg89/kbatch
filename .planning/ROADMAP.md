# Roadmap: HPC Script Parser & Deployer

## Milestones

- v1.0 MVP - Phases 1-9 (shipped 2026-03-07)
- v1.1 Open Source Polish - Phases 10-15 (shipped 2026-03-09)
- v2.0 Parsing Intelligence & Production Readiness - Phases 16-20 (shipped 2026-03-14)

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

### v2.0 Parsing Intelligence & Production Readiness (SHIPPED 2026-03-14)

**Milestone Goal:** Deepen parsing intelligence and production readiness so the parser truly understands real-world HPC scripts -- structured constraint ASTs, environment variable awareness, reverse-direction script generation, and comprehensive diagnostics.

See `.planning/milestones/v2.0-ROADMAP.md` for full phase details.

- [x] **Phase 16: Source Location & Error Recovery** - Parse diagnostics infrastructure with line/column tracking and partial parse results
  **Plans:** 6 plans (completed 2026-03-11)
  Plans:
  - [x] 16-01-PLAN.md -- Foundation types (SourceLoc, ParseResult, ParseDiagnostic) and parser interfaces
  - [x] 16-02-PLAN.md -- Slurm reference implementation (ParseDetailed, error recovery, source tracking)
  - [x] 16-03-PLAN.md -- Suggestion engine (Levenshtein, typo detection) and error formatters (rich/compact/JSON)
  - [x] 16-04-PLAN.md -- Remaining 5 parsers (PBS, LSF, Grid Engine, HTCondor, LoadLeveler)
  - [x] 16-05-PLAN.md -- CLI integration (--format modes, diagnostic output, TTY detection)
  - [x] 16-06-PLAN.md -- Python SDK (ParseResult models, parse_detailed function)
- [x] **Phase 17: Resource Constraint Parsing** - Structured constraint ASTs for Slurm, PBS chunks, and LSF resource requirement strings
  **Plans:** 5 plans (completed 2026-03-11)
  Plans:
  - [x] 17-01-PLAN.md -- IR types (ConstraintExpr, Chunk, Placement, ResourceRequirement) and JobSpec fields
  - [x] 17-02-PLAN.md -- Slurm constraint parser (participle/v2 grammar, left-to-right precedence)
  - [x] 17-03-PLAN.md -- PBS chunk parser and LSF resource requirement parser (hand-written)
  - [x] 17-04-PLAN.md -- Scheduler integration (wire parsers into Slurm, PBS, LSF parsers)
  - [x] 17-05-PLAN.md -- Python SDK Pydantic models for constraint types
- [x] **Phase 18: Environment Variable Resolution** - Cross-scheduler variable tables, detection, and translation mappings
  **Plans:** 4 plans (completed 2026-03-12)
  Plans:
  - [x] 18-01-PLAN.md -- IR DetectedVar type, cross-reference tables, classification, filename pattern translation
  - [x] 18-02-PLAN.md -- Regex-based env var scanner (detect.go)
  - [x] 18-03-PLAN.md -- Python SDK DetectedVar model and pure-Python envvar query API
  - [x] 18-04-PLAN.md -- Parser integration (wire detection into all 6 parsers) and CLI envvar subcommand
- [x] **Phase 19: Script Generation** - Reverse direction: JobSpec to Slurm/PBS/LSF/SGE scripts with CLI convert command
  **Plans:** 4 plans (completed 2026-03-14)
  Plans:
  - [x] 19-01-PLAN.md -- Generator interface, registry, shared formatters (time/memory/envvar), Slurm generator
  - [x] 19-02-PLAN.md -- PBS and LSF generators
  - [x] 19-03-PLAN.md -- Grid Engine, HTCondor, LoadLeveler generators and RegisterAllGenerators
  - [x] 19-04-PLAN.md -- CLI convert command and round-trip correctness tests
- [x] **Phase 20: Coverage Matrix** - Programmatic directive coverage reporting with cross-scheduler equivalence
  **Plans:** 5 plans (completed 2026-03-14)
  Plans:
  - [x] 20-01-PLAN.md -- Coverage types, CoverageReporter interface, and thread-safe registry
  - [x] 20-02-PLAN.md -- Per-scheduler static DirectiveCoverage tables (all 6 schedulers)
  - [x] 20-03-PLAN.md -- Equivalence matrix builder, test coverage scanner, RegisterAllCoverage
  - [x] 20-04-PLAN.md -- Markdown and JSON formatters for coverage and matrix output
  - [x] 20-05-PLAN.md -- CLI coverage command with filters, matrix subcommand, and verify mode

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

---
*Roadmap created: 2026-03-08*
*Last updated: 2026-03-14 -- Phase 20 complete (5 plans, 3 waves). v2.0 milestone shipped.*
