# Requirements: HPC Script Parser

**Defined:** 2026-02-23
**Core Value:** Parse any HPC job script, anywhere, with perfect accuracy and extensibility.

## v1 Requirements

Requirements for initial release. Each maps to roadmap phases.

### Core Extraction

- [ ] **CORE-01**: Extract Slurm parser from QuantumHPC into standalone module
- [ ] **CORE-02**: Define scheduler-agnostic intermediate representation (IR) types
- [ ] **CORE-03**: Decouple parser output from `slurm.ParseResult` to unified `JobSpec`
- [ ] **CORE-04**: Implement interface-based parser registry for extensibility
- [ ] **CORE-05**: Fix and validate PBS parser for standalone use
- [ ] **CORE-06**: Fix and validate LSF parser for standalone use
- [ ] **CORE-07**: Fix and validate Grid Engine parser for standalone use

### New Scheduler Support

- [ ] **SCHED-01**: Implement HTCondor submit file parser
- [ ] **SCHED-02**: Add LoadLeveler parser (basic support)
- [ ] **SCHED-03**: Implement universal auto-detection with confidence scoring

### Python SDK

- [ ] **SDK-01**: Create Python package structure (hpcparser)
- [ ] **SDK-02**: Implement subprocess-based Go binary wrapper
- [ ] **SDK-03**: Define Python types matching Go IR
- [ ] **SDK-04**: Add async parsing support
- [ ] **SDK-05**: Package for PyPI distribution

### CLI Tool

- [ ] **CLI-01**: Build `hpcparser` CLI with cobra
- [ ] **CLI-02**: Implement `parse <script>` command
- [ ] **CLI-03**: Implement `validate <script>` command (dry-run mode)
- [ ] **CLI-04**: Implement `detect <script>` command (scheduler detection)
- [ ] **CLI-05**: Add JSON/YAML output formats
- [ ] **CLI-06**: Add verbose mode with directive breakdown

### Error Handling & Quality

- [ ] **QUAL-01**: Add line number tracking in parse errors
- [ ] **QUAL-02**: Add field name context in parse errors
- [ ] **QUAL-03**: Track which fields were explicitly parsed vs defaulted
- [ ] **QUAL-04**: Implement strict mode that fails on missing required fields
- [ ] **QUAL-05**: Implement validation mode (parse without translation)
- [ ] **QUAL-06**: Document directive coverage per scheduler

### Testing Infrastructure

- [ ] **TEST-01**: Create comprehensive unit tests for all parsers
- [ ] **TEST-02**: Add fuzzing tests for parser robustness
- [ ] **TEST-03**: Create fixture library of real-world scripts
- [ ] **TEST-04**: Add coverage metrics and reporting
- [ ] **TEST-05**: Set up CI/CD pipeline

### Sky Pilot Integration

- [ ] **SKY-01**: Integrate Sky Pilot library for multi-cloud deployment
- [ ] **SKY-02**: Convert parsed JobSpec to Sky Pilot task YAML
- [ ] **SKY-03**: Implement `deploy <script>` CLI command (launch directly)
- [ ] **SKY-04**: Implement `sky-config <script>` CLI command (generate YAML only)
- [ ] **SKY-05**: Map HPC resources to Sky Pilot resource requirements

### Cloud Provider Support

- [ ] **CLOUD-01**: AWS (EC2, EKS) deployment support
- [ ] **CLOUD-02**: GCP (GCE, GKE) deployment support
- [ ] **CLOUD-03**: Azure (VMs, AKS) deployment support
- [ ] **CLOUD-04**: GPU clouds (Lambda Labs, CoreWeave, RunPod) support
- [ ] **CLOUD-05**: On-prem Kubernetes cluster support
- [ ] **CLOUD-06**: IBM Cloud and Oracle Cloud support

### Deployment Features

- [ ] **DEPLOY-01**: Cloud auto-selection based on cost/availability
- [ ] **DEPLOY-02**: Spot/preemptible instance support for cost savings
- [ ] **DEPLOY-03**: Multi-node distributed job support
- [ ] **DEPLOY-04**: Job status monitoring and logging
- [ ] **DEPLOY-05**: Job cancellation and cleanup

## v2 Requirements

Deferred to future release. Tracked but not in current roadmap.

### Advanced Features

- **ADV-01**: Array job parsing (Slurm --array, PBS -J, SGE -t)
- **ADV-02**: Dependency graph parsing (structured format)
- **ADV-03**: Resource constraint parsing (Slurm --constraint, PBS select)
- **ADV-04**: Round-trip preservation (parse and regenerate)
- **ADV-05**: Source location tracking for IDE integration
- **ADV-06**: WASM compilation for browser/edge deployment

### Ecosystem

- **ECO-01**: Go documentation website
- **ECO-02**: Python Sphinx documentation
- **ECO-03**: Community contribution guidelines

## Out of Scope

Explicitly excluded. Documented to prevent scope creep.

| Feature | Reason |
|---------|--------|
| Web UI | CLI and library only |
| Scheduler clients | Use Sky Pilot for deployment instead |
| Interactive job support | Batch scripts only - salloc/qsub -I are different paradigm |
| Configuration file parsing | slurm.conf, lsf.conf are separate domain |

## Traceability

Which phases cover which requirements. Updated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| CORE-01 | Phase 1 | Complete |
| CORE-02 | Phase 1 | Complete |
| CORE-03 | Phase 1 | Complete |
| CORE-04 | Phase 1 | Complete |
| CORE-05 | Phase 2 | Complete |
| CORE-06 | Phase 2 | Complete |
| CORE-07 | Phase 2 | Complete |
| SCHED-01 | Phase 3 | Complete |
| SCHED-02 | Phase 3 | Complete |
| SCHED-03 | Phase 1 | Complete |
| SDK-01 | Phase 5 | Pending |
| SDK-02 | Phase 5 | Pending |
| SDK-03 | Phase 5 | Pending |
| SDK-04 | Phase 5 | Pending |
| SDK-05 | Phase 5 | Pending |
| CLI-01 | Phase 4 | Pending |
| CLI-02 | Phase 4 | Pending |
| CLI-03 | Phase 4 | Pending |
| CLI-04 | Phase 4 | Pending |
| CLI-05 | Phase 4 | Pending |
| CLI-06 | Phase 4 | Pending |
| QUAL-01 | Phase 1 | Complete |
| QUAL-02 | Phase 1 | Complete |
| QUAL-03 | Phase 1 | Complete |
| QUAL-04 | Phase 1 | Complete |
| QUAL-05 | Phase 4 | Pending |
| QUAL-06 | Phase 2 | Complete |
| TEST-01 | Phase 6 | Pending |
| TEST-02 | Phase 6 | Pending |
| TEST-03 | Phase 6 | Pending |
| TEST-04 | Phase 6 | Pending |
| TEST-05 | Phase 6 | Pending |
| SKY-01 | Phase 7 | Complete |
| SKY-02 | Phase 7 | Complete |
| SKY-03 | Phase 7 | Complete |
| SKY-04 | Phase 7 | Complete |
| SKY-05 | Phase 7 | Complete |
| CLOUD-01 | Phase 8 | Complete |
| CLOUD-02 | Phase 8 | Complete |
| CLOUD-03 | Phase 8 | Complete |
| CLOUD-04 | Phase 8 | Complete |
| CLOUD-05 | Phase 8 | Complete |
| CLOUD-06 | Phase 8 | Complete |
| DEPLOY-01 | Phase 9 | Complete |
| DEPLOY-02 | Phase 9 | Complete |
| DEPLOY-03 | Phase 9 | Complete |
| DEPLOY-04 | Phase 9 | Complete |
| DEPLOY-05 | Phase 9 | Complete |

**Coverage:**
- v1 requirements: 47 total
- Mapped to phases: 47
- Unmapped: 0 ✓

---
*Requirements defined: 2026-02-23*
*Last updated: 2026-02-23 after roadmap creation*
