# HPC Script Parser & Deployer

## What This Is

A universal HPC job script parser and deployment tool. Parses job scripts from all major schedulers (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler) and deploys them to any cloud using Sky Pilot. Ships as standalone Go library with Python SDK and CLI, designed for open source adoption.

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

### Active

**v1.1 — Open Source Release Polish:**
- [ ] Code cleanup (dead code, SDK gpu_type fix, missing parser tests, benchmarks)
- [ ] Documentation (godoc, README, Python SDK docs, examples, CITATION.cff)
- [ ] Release infrastructure (goreleaser, shell completions, Homebrew, PyPI, CHANGELOG)
- [ ] Community readiness (LICENSE, CODE_OF_CONDUCT, SECURITY.md, issue templates, semver)

**v2.0 (deferred):**
- [ ] Array job parsing (Slurm --array, PBS -J, SGE -t)
- [ ] Dependency graph parsing
- [ ] WASM compilation for browser/edge deployment

### Out of Scope

- Web UI — CLI and library only
- Scheduler clients (direct Slurm/PBS/LSF submission) — use Sky Pilot instead
- Configuration file parsing (slurm.conf, lsf.conf)
- Interactive job support — batch scripts only

## Context

**Current state (v1.0 shipped):**
- Parser library: `pkg/hpcparser/` (~13K LOC Go)
- CLI tool: `cmd/hpcparser/` (~1K LOC Go)
- Python SDK: `sdk/hpcparser/` (~2.7K LOC Python)
- 6 scheduler parsers with Registry-based architecture
- Sky Pilot integration with 9 cloud provider support
- 120 test fixture scripts, fuzzing, CI/CD pipeline

**Target users:**
- Cloud migration teams moving HPC workloads to Kubernetes
- HPC sites with multi-scheduler environments
- Tool builders creating schedulers, brokers, workload managers
- Open source community with legacy batch scripts

## Constraints

- **Tech stack:** Go 1.25+
- **Quality bar:** World-class — accuracy and extensibility over speed
- **License:** Open source (choose appropriate license)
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

## Current Milestone: v1.1 Open Source Polish

**Goal:** Make hpcparser ready for public open source release with world-class documentation, automated releases, and community governance.

---
*Last updated: 2026-03-08 after v1.1 milestone start*
