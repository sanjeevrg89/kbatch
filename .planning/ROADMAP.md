# Roadmap: HPC Script Parser & Deployer

## Overview

This roadmap delivers a universal HPC job script parser and deployment tool. Starting with core architecture and the Slurm parser, we systematically validate and extend support to all major schedulers, add CLI and Python SDK interfaces, comprehensive testing, then integrate Sky Pilot for seamless multi-cloud deployment.

## Phases

**Phase Numbering:**
- Integer phases (1, 2, 3): Planned milestone work
- Decimal phases (2.1, 2.2): Urgent insertions (marked with INSERTED)

Decimal phases appear between their surrounding integers in numeric order.

- [x] **Phase 1: Core Architecture** - Establish clean architecture with interfaces, IR types, and Slurm extraction ✓
- [x] **Phase 2: Existing Scheduler Validation** - Validate PBS, LSF, Grid Engine parsers for standalone use ✓
- [x] **Phase 3: New Scheduler Support** - Implement HTCondor and LoadLeveler parsers ✓
- [x] **Phase 4: CLI Tool** - Build hpcparser CLI with parse, validate, detect commands ✓
- [x] **Phase 5: Python SDK** - Create Python package with subprocess-based Go wrapper ✓
- [x] **Phase 6: Testing Infrastructure** - Comprehensive tests, fuzzing, fixtures, CI/CD ✓
- [x] **Phase 7: Sky Pilot Integration** - Integrate Sky Pilot for multi-cloud job deployment ✓
- [x] **Phase 8: Cloud Provider Support** - Add support for all major clouds, GPU clouds, and on-prem ✓
- [x] **Phase 9: Deployment Features** - Advanced deployment features (auto-selection, spot instances, monitoring) ✓

## Phase Details

### Phase 1: Core Architecture
**Goal**: A standalone parser package with clean interfaces and scheduler-agnostic IR that can parse Slurm scripts independently
**Depends on**: Nothing (first phase)
**Requirements**: CORE-01, CORE-02, CORE-03, CORE-04, SCHED-03, QUAL-01, QUAL-02, QUAL-03, QUAL-04
**Success Criteria** (what must be TRUE):
  1. Developer can import the parser as a standalone Go module (no quantumhpc dependency)
  2. Parser produces a unified JobSpec struct regardless of input scheduler type
  3. Parser detects Slurm scripts automatically with confidence scoring
  4. Parse errors include line numbers and field context for debugging
  5. Strict mode rejects scripts with missing required fields instead of silently defaulting
**Plans**: 6 plans

Plans:
- [x] 01-01-PLAN.md — Define scheduler-agnostic IR types (JobSpec, Resources, Directive) ✓
- [x] 01-02-PLAN.md — Create error types with line numbers and field context ✓
- [x] 01-03-PLAN.md — Define Parser interface and Registry pattern ✓
- [x] 01-04-PLAN.md — Extract Slurm parser with unified JobSpec output ✓
- [x] 01-05-PLAN.md — Implement auto-detection with confidence scoring ✓
- [x] 01-06-PLAN.md — Add strict mode and comprehensive error handling ✓

### Phase 2: Existing Scheduler Validation
**Goal**: PBS, LSF, and Grid Engine parsers work correctly as standalone modules with documented directive coverage
**Depends on**: Phase 1
**Requirements**: CORE-05, CORE-06, CORE-07, QUAL-06
**Success Criteria** (what must be TRUE):
  1. Parser correctly extracts directives from PBS scripts and produces JobSpec
  2. Parser correctly extracts directives from LSF scripts and produces JobSpec
  3. Parser correctly extracts directives from Grid Engine scripts and produces JobSpec
  4. Documentation shows which directives each parser supports
**Plans**: 4 plans

Plans:
- [x] 02-01-PLAN.md — Extract and validate PBS parser ✓
- [x] 02-02-PLAN.md — Extract and validate LSF parser ✓
- [x] 02-03-PLAN.md — Extract and validate Grid Engine parser ✓
- [x] 02-04-PLAN.md — Document directive coverage per scheduler ✓

### Phase 3: New Scheduler Support
**Goal**: HTCondor and LoadLeveler scripts can be parsed alongside existing schedulers
**Depends on**: Phase 2
**Requirements**: SCHED-01, SCHED-02
**Success Criteria** (what must be TRUE):
  1. Parser correctly extracts directives from HTCondor submit files and produces JobSpec
  2. Parser correctly extracts directives from LoadLeveler scripts and produces JobSpec
  3. Auto-detection identifies HTCondor and LoadLeveler scripts with confidence scoring
**Plans**: 3 plans

Plans:
- [x] 03-01-PLAN.md — Implement HTCondor submit file parser ✓
- [x] 03-02-PLAN.md — Implement LoadLeveler parser ✓
- [x] 03-03-PLAN.md — Extend auto-detection for new schedulers ✓

### Phase 4: CLI Tool
**Goal**: Users can parse, validate, and detect HPC scripts from the command line with formatted output
**Depends on**: Phase 3
**Requirements**: CLI-01, CLI-02, CLI-03, CLI-04, CLI-05, CLI-06, QUAL-05
**Success Criteria** (what must be TRUE):
  1. User can run `hpcparser parse <script>` and see parsed JobSpec as JSON/YAML
  2. User can run `hpcparser validate <script>` to check syntax without translation
  3. User can run `hpcparser detect <script>` to identify the scheduler type
  4. Verbose mode shows directive-by-directive breakdown of parsing
**Plans**: 1 plan

Plans:
- [x] 04-01-PLAN.md — Build hpcparser CLI with parse, validate, detect commands ✓

### Phase 5: Python SDK
**Goal**: Python developers can use the parser via a native-feeling Python package
**Depends on**: Phase 4
**Requirements**: SDK-01, SDK-02, SDK-03, SDK-04, SDK-05
**Success Criteria** (what must be TRUE):
  1. Developer can `pip install hpcparser` and import the package
  2. `hpcparser.parse(script)` returns a Python object matching the Go JobSpec
  3. Async parsing is available via `hpcparser.parse_async(script)`
  4. Package is published to PyPI for public installation
**Plans**: 3 plans

Plans:
- [x] 05-01-PLAN.md — Create Python package structure with Pydantic models ✓
- [x] 05-02-PLAN.md — Implement subprocess wrapper for Go binary ✓
- [x] 05-03-PLAN.md — GitHub Actions wheel building + README ✓

### Phase 6: Testing Infrastructure
**Goal**: Production-ready testing with comprehensive coverage, fuzzing, and CI/CD
**Depends on**: Phase 5
**Requirements**: TEST-01, TEST-02, TEST-03, TEST-04, TEST-05
**Success Criteria** (what must be TRUE):
  1. All parsers have unit tests with high coverage (visible in coverage report)
  2. Fuzzing tests can run to validate parser robustness against malformed input
  3. Fixture library contains real-world scripts from all supported schedulers
  4. CI/CD pipeline runs tests on every commit and reports status
**Plans**: TBD

Plans:
- [ ] 06-01: Create comprehensive unit tests for all parsers
- [ ] 06-02: Add fuzzing tests for parser robustness
- [ ] 06-03: Create fixture library of real-world scripts
- [ ] 06-04: Add coverage metrics and reporting
- [ ] 06-05: Set up CI/CD pipeline

### Phase 7: Sky Pilot Integration
**Goal**: Users can deploy parsed HPC scripts to any cloud using Sky Pilot
**Depends on**: Phase 6
**Requirements**: SKY-01, SKY-02, SKY-03, SKY-04, SKY-05
**Success Criteria** (what must be TRUE):
  1. `hpcparser deploy <script>` launches job on Sky Pilot
  2. `hpcparser sky-config <script>` generates valid Sky Pilot YAML
  3. HPC resources (nodes, GPUs, memory) correctly map to Sky Pilot resources
  4. Parsed scripts can run on any Sky Pilot-supported cloud
**Plans**: 5 plans

Plans:
- [x] 07-01-PLAN.md — Resource mapping and YAML node builder foundation ✓
- [x] 07-02-PLAN.md — Sky CLI subprocess runner ✓
- [x] 07-03-PLAN.md — JobSpec-to-SkyTask conversion and sky-config command ✓
- [x] 07-04-PLAN.md — Deploy command and lifecycle wrappers (status, cancel, logs) ✓
- [x] 07-05-PLAN.md — Command registration and end-to-end integration ✓

### Phase 8: Cloud Provider Support
**Goal**: Support all major clouds, GPU clouds, and on-prem Kubernetes clusters
**Depends on**: Phase 7
**Requirements**: CLOUD-01, CLOUD-02, CLOUD-03, CLOUD-04, CLOUD-05, CLOUD-06
**Success Criteria** (what must be TRUE):
  1. Jobs can deploy to AWS (EC2, EKS)
  2. Jobs can deploy to GCP (GCE, GKE)
  3. Jobs can deploy to Azure (VMs, AKS)
  4. Jobs can deploy to GPU clouds (Lambda Labs, CoreWeave, RunPod)
  5. Jobs can deploy to on-prem Kubernetes clusters
  6. Jobs can deploy to IBM Cloud and Oracle Cloud
**Plans**: 4 plans

Plans:
- [x] 08-01-PLAN.md — GPU type capture in IR/Slurm and infra field plumbing in SkyTask/YAML ✓
- [x] 08-02-PLAN.md — Wire --infra flag through CLI commands and Runner.Launch ✓
- [x] 08-03-PLAN.md — Tests for GPU type mapping, infra field, K8s warnings, gres variants ✓
- [x] 08-04-PLAN.md — Per-cloud setup documentation for all 9 supported clouds ✓

### Phase 9: Deployment Features
**Goal**: Advanced deployment features for production workloads
**Depends on**: Phase 8
**Requirements**: DEPLOY-01, DEPLOY-02, DEPLOY-03, DEPLOY-04, DEPLOY-05
**Success Criteria** (what must be TRUE):
  1. Cloud auto-selection based on cost and GPU availability
  2. Spot/preemptible instances used automatically for cost savings
  3. Multi-node distributed jobs deploy correctly
  4. Job status can be monitored from CLI
  5. Jobs can be cancelled and resources cleaned up
**Plans**: 5 plans

Plans:
- [x] 09-01-PLAN.md — Spot instance data model and YAML generation ✓
- [x] 09-02-PLAN.md — HPC distributed command translation ✓
- [x] 09-03-PLAN.md — Deploy command enhancements (--spot, --max-cost, auto-selection) ✓
- [x] 09-04-PLAN.md — Managed job lifecycle and auto-teardown on cancel ✓
- [x] 09-05-PLAN.md — Comprehensive tests for all deployment features ✓

## Progress

**Execution Order:**
Phases execute in numeric order: 1 -> 2 -> 3 -> 4 -> 5 -> 6 -> 7 -> 8 -> 9

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. Core Architecture | 6/6 | Complete | 2026-02-26 |
| 2. Existing Scheduler Validation | 4/4 | Complete | 2026-02-27 |
| 3. New Scheduler Support | 3/3 | Complete | 2026-02-28 |
| 4. CLI Tool | 1/1 | Complete | 2026-03-03 |
| 5. Python SDK | 3/3 | Complete | 2026-03-03 |
| 6. Testing Infrastructure | 4/4 | Complete | 2026-03-03 | - |
| 7. Sky Pilot Integration | 5/5 | Complete | 2026-03-05 |
| 8. Cloud Provider Support | 4/4 | Complete | 2026-03-06 |
| 9. Deployment Features | 5/5 | Complete | 2026-03-07 |
