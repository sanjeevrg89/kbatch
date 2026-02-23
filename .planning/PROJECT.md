# HPC Script Parser & Deployer

## What This Is

A universal HPC job script parser and deployment tool. Parses job scripts from all major schedulers (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler) and deploys them to any cloud using Sky Pilot. Ships as standalone Go library with Python SDK, designed for open source adoption.

## Core Value

Parse any HPC job script, deploy anywhere on any cloud, with zero friction.

## Requirements

### Validated

(None yet — ship to validate)

### Active

**Parsing:**
- [ ] Universal HPC scheduler support (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler)
- [ ] Plugin/extensibility system for custom schedulers
- [ ] Edge case handling and legacy syntax support
- [ ] Standalone Go library extraction (decoupled from QuantumHPC)

**Deployment:**
- [ ] Sky Pilot integration for multi-cloud deployment
- [ ] Generate Sky Pilot YAML configs from parsed scripts
- [ ] Direct job launch via Sky Pilot API
- [ ] Support for all major clouds (AWS, GCP, Azure)
- [ ] Support for GPU clouds (Lambda Labs, CoreWeave, etc.)
- [ ] Support for on-prem Kubernetes clusters
- [ ] Support for other clouds (IBM, Oracle)

**Developer Experience:**
- [ ] Python SDK
- [ ] World-class documentation and examples
- [ ] Semantic versioning and reproducible builds

### Out of Scope

- Web UI — CLI and library only
- Scheduler clients (direct Slurm/PBS/LSF submission) — use Sky Pilot instead
- Configuration file parsing (slurm.conf, lsf.conf)

## Context

**Existing implementation:**
- Parser code lives in `pkg/parser/` and `pkg/slurm/`
- Currently functional: Slurm, LSF, PBS, Grid Engine
- HTCondor is a stub (needs implementation)
- LoadLeveler not present
- Universal parser with auto-detection exists
- All parsers return unified `slurm.ParseResult` type

**Architecture constraints:**
- Current design uses switch-case routing (not plugin-based)
- `ParseString()` only fully works for Slurm
- Tightly coupled to QuantumHPC's `pkg/slurm` types

**Target users:**
- Cloud migration teams moving HPC workloads to Kubernetes
- HPC sites with multi-scheduler environments
- Tool builders creating schedulers, brokers, workload managers
- Open source community with legacy batch scripts

## Constraints

- **Tech stack:** Go 1.25+ (extract from existing codebase)
- **Quality bar:** World-class — accuracy and extensibility over speed
- **License:** Open source (choose appropriate license)
- **API stability:** Semantic versioning from day one

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Extract as standalone library | Enables open source adoption, clean API boundaries | — Pending |
| Plugin-based architecture | Allows custom schedulers without core changes | — Pending |
| Go + Python SDK | Go for core, Python for broader OSS reach | — Pending |
| Unified output format | Single `ParseResult` type regardless of input format | — Pending |

---
*Last updated: 2026-02-22 after initialization*
