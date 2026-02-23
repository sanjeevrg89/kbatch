# Roadmap: HPC Script Parser

## Overview

This roadmap delivers a universal HPC job script parser library extracted from QuantumHPC. Starting with core architecture and the Slurm parser, we systematically validate and extend support to all major schedulers, then add CLI and Python SDK interfaces, culminating in comprehensive testing infrastructure for production readiness.

## Phases

**Phase Numbering:**
- Integer phases (1, 2, 3): Planned milestone work
- Decimal phases (2.1, 2.2): Urgent insertions (marked with INSERTED)

Decimal phases appear between their surrounding integers in numeric order.

- [ ] **Phase 1: Core Architecture** - Establish clean architecture with interfaces, IR types, and Slurm extraction
- [ ] **Phase 2: Existing Scheduler Validation** - Validate PBS, LSF, Grid Engine parsers for standalone use
- [ ] **Phase 3: New Scheduler Support** - Implement HTCondor and LoadLeveler parsers
- [ ] **Phase 4: CLI Tool** - Build hpcparser CLI with parse, validate, detect commands
- [ ] **Phase 5: Python SDK** - Create Python package with subprocess-based Go wrapper
- [ ] **Phase 6: Testing Infrastructure** - Comprehensive tests, fuzzing, fixtures, CI/CD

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
**Plans**: TBD

Plans:
- [ ] 01-01: Define scheduler-agnostic IR types (JobSpec, Resources, Directive)
- [ ] 01-02: Implement Parser interface and Registry
- [ ] 01-03: Extract Slurm parser from quantumhpc
- [ ] 01-04: Implement auto-detection with confidence scoring
- [ ] 01-05: Add error handling with line numbers and strict mode

### Phase 2: Existing Scheduler Validation
**Goal**: PBS, LSF, and Grid Engine parsers work correctly as standalone modules with documented directive coverage
**Depends on**: Phase 1
**Requirements**: CORE-05, CORE-06, CORE-07, QUAL-06
**Success Criteria** (what must be TRUE):
  1. Parser correctly extracts directives from PBS scripts and produces JobSpec
  2. Parser correctly extracts directives from LSF scripts and produces JobSpec
  3. Parser correctly extracts directives from Grid Engine scripts and produces JobSpec
  4. Documentation shows which directives each parser supports
**Plans**: TBD

Plans:
- [ ] 02-01: Extract and validate PBS parser
- [ ] 02-02: Extract and validate LSF parser
- [ ] 02-03: Extract and validate Grid Engine parser
- [ ] 02-04: Document directive coverage per scheduler

### Phase 3: New Scheduler Support
**Goal**: HTCondor and LoadLeveler scripts can be parsed alongside existing schedulers
**Depends on**: Phase 2
**Requirements**: SCHED-01, SCHED-02
**Success Criteria** (what must be TRUE):
  1. Parser correctly extracts directives from HTCondor submit files and produces JobSpec
  2. Parser correctly extracts directives from LoadLeveler scripts and produces JobSpec
  3. Auto-detection identifies HTCondor and LoadLeveler scripts with confidence scoring
**Plans**: TBD

Plans:
- [ ] 03-01: Implement HTCondor submit file parser
- [ ] 03-02: Implement LoadLeveler parser
- [ ] 03-03: Extend auto-detection for new schedulers

### Phase 4: CLI Tool
**Goal**: Users can parse, validate, and detect HPC scripts from the command line with formatted output
**Depends on**: Phase 3
**Requirements**: CLI-01, CLI-02, CLI-03, CLI-04, CLI-05, CLI-06, QUAL-05
**Success Criteria** (what must be TRUE):
  1. User can run `hpcparser parse <script>` and see parsed JobSpec as JSON/YAML
  2. User can run `hpcparser validate <script>` to check syntax without translation
  3. User can run `hpcparser detect <script>` to identify the scheduler type
  4. Verbose mode shows directive-by-directive breakdown of parsing
**Plans**: TBD

Plans:
- [ ] 04-01: Build CLI scaffold with cobra
- [ ] 04-02: Implement parse command
- [ ] 04-03: Implement validate command
- [ ] 04-04: Implement detect command
- [ ] 04-05: Add JSON/YAML output and verbose mode

### Phase 5: Python SDK
**Goal**: Python developers can use the parser via a native-feeling Python package
**Depends on**: Phase 4
**Requirements**: SDK-01, SDK-02, SDK-03, SDK-04, SDK-05
**Success Criteria** (what must be TRUE):
  1. Developer can `pip install hpcparser` and import the package
  2. `hpcparser.parse(script)` returns a Python object matching the Go JobSpec
  3. Async parsing is available via `hpcparser.parse_async(script)`
  4. Package is published to PyPI for public installation
**Plans**: TBD

Plans:
- [ ] 05-01: Create Python package structure
- [ ] 05-02: Implement subprocess wrapper for Go binary
- [ ] 05-03: Define Python types matching Go IR
- [ ] 05-04: Add async parsing support
- [ ] 05-05: Package and publish to PyPI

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

## Progress

**Execution Order:**
Phases execute in numeric order: 1 -> 2 -> 3 -> 4 -> 5 -> 6

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. Core Architecture | 0/TBD | Not started | - |
| 2. Existing Scheduler Validation | 0/TBD | Not started | - |
| 3. New Scheduler Support | 0/TBD | Not started | - |
| 4. CLI Tool | 0/TBD | Not started | - |
| 5. Python SDK | 0/TBD | Not started | - |
| 6. Testing Infrastructure | 0/TBD | Not started | - |
