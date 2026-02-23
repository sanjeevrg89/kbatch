# HPC Script Parser

## What This Is

A universal, extensible HPC job script parser library extracted from QuantumHPC. Parses job scripts from all major schedulers (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler) with a plugin system for custom schedulers and site-specific extensions. Ships as standalone Go library with Python SDK, designed for open source adoption.

## Core Value

Parse any HPC job script, anywhere, with perfect accuracy and extensibility.

## Requirements

### Validated

(None yet — ship to validate)

### Active

- [ ] Universal HPC scheduler support (Slurm, PBS, LSF, SGE, HTCondor, LoadLeveler)
- [ ] Plugin/extensibility system for custom schedulers
- [ ] Edge case handling and legacy syntax support
- [ ] Standalone Go library extraction (decoupled from QuantumHPC)
- [ ] Python SDK
- [ ] World-class documentation and examples
- [ ] Semantic versioning and reproducible builds

### Out of Scope

- Job submission/execution (scheduler clients) — that's QuantumHPC's job
- Kubernetes translation — stays in QuantumHPC
- Cloud provider integrations — stays in QuantumHPC
- Web UI — not part of the parser library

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
