# HPC Script Parser & Deployer

## What This Is

A universal HPC job script parser and deployment tool. Parses job scripts from all major schedulers (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler) and deploys them to any cloud using Sky Pilot. Ships as standalone Go library with Python SDK and CLI, ready for open source adoption.

## Core Value

Parse any HPC job script, deploy anywhere on any cloud, with zero friction.

## Requirements

### Validated

**Parsing (v1.0):**
- Universal HPC scheduler support (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler) — v1.0
- Plugin/extensibility system via Registry pattern — v1.0
- Standalone Go library extraction (decoupled from QuantumHPC) — v1.0

**Deployment (v1.0):**
- Sky Pilot integration for multi-cloud deployment — v1.0
- Generate Sky Pilot YAML configs from parsed scripts — v1.0
- Direct job launch via Sky Pilot CLI — v1.0
- Support for all major clouds (AWS, GCP, Azure) — v1.0
- Support for GPU clouds (Lambda Labs, CoreWeave, RunPod) — v1.0
- Support for on-prem Kubernetes clusters — v1.0
- Support for other clouds (IBM, Oracle) — v1.0
- Spot/preemptible instance support — v1.0
- Multi-node distributed job translation — v1.0
- Cost-aware cloud auto-selection — v1.0

**Developer Experience (v1.0):**
- Python SDK with Pydantic V2 models — v1.0
- CLI tool with parse, validate, detect, deploy commands — v1.0
- Comprehensive test suite with fuzzing — v1.0

**Open Source Polish (v1.1):**
- Code cleanup (dead code, SDK gpu_type fix, deduplication, benchmarks, parser tests) — v1.1
- Documentation (godoc, README with examples, Python SDK docs, CITATION.cff, Go examples) — v1.1
- Release infrastructure (goreleaser, shell completions, Homebrew tap, PyPI publishing, CHANGELOG) — v1.1
- Community infrastructure (issue/PR templates, CONTRIBUTING.md, VERSIONING.md) — v1.1

**Parsing Intelligence & Production Readiness (v2.0):**
- Resource constraint parsing (Slurm --constraint AST, PBS chunks, LSF -R sections) — v2.0
- Environment variable resolution (cross-scheduler tables, detection, translation) — v2.0
- Script generation (JobSpec → Slurm/PBS/LSF/SGE scripts, CLI convert command) — v2.0
- Partial parsing / error recovery (diagnostics, suggestions, rich formatting) — v2.0
- Source location tracking (line/column on every parsed field, opt-in zero overhead) — v2.0
- Coverage matrix (per-scheduler directive tables, cross-scheduler equivalence, CI verify) — v2.0

### Active

**Current Milestone: v2.1 — Advanced Parsing & WebAssembly**

Goal: Complete parsing coverage with array jobs and dependency graphs, then compile to WASM for browser playground and edge runtime deployment.

*Advanced Parsing:*
- [ ] Array job parsing (Slurm --array, PBS -J, SGE -t → structured ArraySpec)
- [ ] Dependency graph parsing with DAG construction and cycle detection
- [ ] Cross-scheduler dependency translation

*WebAssembly:*
- [ ] WASM compilation of parser core for browser and edge runtimes
- [ ] Browser playground for interactive script parsing
- [ ] Edge runtime support (Cloudflare Workers, Deno Deploy)

**Manual tasks (v1.1 leftover — content filter blocked):**
- [ ] LICENSE file (Apache 2.0 full text)
- [ ] CODE_OF_CONDUCT.md (Contributor Covenant v2.1)
- [ ] SECURITY.md (private vulnerability reporting)

### Out of Scope

- Web UI — CLI and library only
- Scheduler clients (direct Slurm/PBS/LSF submission) — use Sky Pilot instead
- Configuration file parsing (slurm.conf, lsf.conf)
- Interactive job support — batch scripts only

## Context

**Current state (v2.0 shipped):**
- Parser library: `pkg/hpcparser/` (~37K LOC Go)
- CLI tool: `cmd/hpcparser/` (~1.5K LOC Go)
- Python SDK: `sdk/hpcparser/` (~3.5K LOC Python)
- 6 scheduler parsers with Registry-based architecture
- Structured constraint ASTs (Slurm grammar, PBS chunks, LSF -R)
- Environment variable detection and cross-scheduler translation
- Script generation for all 6 schedulers with round-trip correctness
- Coverage matrix with equivalence mapping and CI verify mode
- Parse diagnostics with source locations, suggestions, and rich formatting
- Sky Pilot integration with 9 cloud provider support
- goreleaser for cross-platform binaries, Homebrew tap, PyPI package

**Target users:**
- Cloud migration teams moving HPC workloads to Kubernetes
- HPC sites with multi-scheduler environments
- Tool builders creating schedulers, brokers, workload managers
- Open source community with legacy batch scripts

## Constraints

- **Tech stack:** Go 1.25+
- **Quality bar:** World-class — accuracy and extensibility over speed
- **License:** Apache 2.0
- **API stability:** Semantic versioning from day one

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Extract as standalone library | Enables open source adoption, clean API boundaries | Good |
| Plugin-based Registry architecture | Allows custom schedulers without core changes | Good |
| Go + Python SDK | Go for core, Python for broader OSS reach | Good |
| Unified JobSpec output format | Single type regardless of input scheduler | Good |
| SkyPilot subprocess runner | CLI wrapping simpler than library import | Good |
| ConvertOptions struct | Extensible parameter passing for future options | Good |
| Managed jobs for spot | sky jobs launch handles preemption recovery | Good |
| Auto-teardown on cancel | sky down --yes prevents orphaned resources | Good |
| goreleaser v2 + trusted PyPI publishing | Zero-secret deploys, single tag-triggered workflow | Good |
| GitHub owner sanjeevrg89, Go imports lifeiscrazy | Go module path immutable, GitHub URLs match actual repo | Good |
| Nested Resources in Python SDK | Matches Go ir.JobSpec JSON structure, backward-compat properties | Good |

## Shipped Milestones

- v1.0 MVP (2026-03-07) — 9 phases, 33 plans
- v1.1 Open Source Polish (2026-03-09) — 6 phases, 15 plans
- v2.0 Parsing Intelligence & Production Readiness (2026-03-14) — 5 phases, 24 plans

---
*Last updated: 2026-03-15 after v2.1 milestone started*
