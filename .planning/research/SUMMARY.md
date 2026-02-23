# Project Research Summary

**Project:** HPC Job Script Parser Library
**Domain:** HPC Infrastructure / Parser Library
**Researched:** 2026-02-23
**Confidence:** HIGH

## Executive Summary

This project extracts and generalizes the HPC job script parsing functionality from the existing quantumhpc codebase into a standalone, reusable library. The existing codebase already contains mature Slurm and PBS/LSF/Grid Engine parsers that serve as reference implementations. The recommended approach is to build a modular parser library with a Go interface-based plugin system (not OS plugins) to support multiple scheduler formats, with Python SDK support via subprocess wrapping.

Key risks include tight coupling to quantumhpc internal types, brittle regex-first parsing patterns, and silent default value injection that masks user errors. These must be addressed by defining scheduler-agnostic intermediate representation types, using proper tokenization/lexing instead of regex-only parsing, and tracking which fields were explicitly set vs defaulted. The existing parsers have known gaps (array jobs, priority fields, begin time) that should be systematically documented and addressed.

## Key Findings

### Recommended Stack

The library should be built in Go 1.25+ (matching the existing codebase) with testify for testing, zap for structured logging, and cobra for the CLI tool. A Python SDK is recommended via subprocess wrapping for v1, avoiding cgo complexity. The existing parsers in `pkg/slurm/parser.go`, `pkg/symphony/parser.go`, and `pkg/parser/*.go` serve as extraction sources.

**Core technologies:**
- Go 1.25+: Primary language - excellent for parsers, easy distribution, cgo support for future Python bindings
- stretchr/testify v1.11+: Testing framework - already in use, industry standard
- go.uber.org/zap v1.27+: Structured logging - already in use, zero-allocation JSON encoder
- spf13/cobra v1.10+: CLI framework - enables `hpcparser` CLI tool

### Expected Features

The existing codebase already implements the core table stakes features (Slurm, PBS, LSF, Grid Engine parsers with auto-detection). The library extraction should preserve these while adding extensibility.

**Must have (table stakes):**
- Multi-scheduler parsing (Slurm, PBS, LSF, Grid Engine) - users expect all major schedulers
- Auto-detection - users do not want to specify scheduler type manually
- Unified JobSpec output format - downstream tools need consistent structure
- Core directive parsing - nodes, CPUs, GPUs, memory, time limit, job name, queue
- Error handling with context - line numbers, field names, descriptive messages

**Should have (competitive):**
- Workload type detection (PyTorch, TensorFlow, MPI, etc.) - already partially implemented
- Plugin/extensibility system - allow users to add custom schedulers
- Python SDK - expand user base beyond Go
- HTCondor parser completion - stub exists, needs full implementation

**Defer (v2+):**
- Round-trip preservation - for script editing tools
- WASM compilation - for browser-based tools
- Source location tracking - for IDE integration

### Architecture Approach

Based on analysis of existing parsers, the architecture should follow an interface-based registry pattern where each scheduler implements a common `Parser` interface with `Parse()`, `ParseString()`, and `Detect()` methods. A central `Registry` allows dynamic parser selection. The output should be a scheduler-agnostic intermediate representation (IR) that can be converted to scheduler-specific formats.

**Major components:**
1. **Core Parser Interface** - defines Parser interface, Registry, and JobSpec IR types
2. **Scheduler Implementations** - Slurm, PBS, LSF, Grid Engine, HTCondor parsers implementing the interface
3. **Auto-Detector** - examines directive prefixes to select appropriate parser
4. **CLI Tool (hpcparser)** - command-line interface for parsing and validation
5. **Python SDK** - subprocess-based wrapper for Python users

### Critical Pitfalls

1. **Regex-first parsing mindset** - Use tokenizer/lexer approach, keep regex only for simple patterns, test against production scripts not synthetic examples
2. **Scheduler type detection by directive count** - Use syntax detection with confidence scoring, track directive positions, explicitly reject mixed-directive scripts
3. **Implicit coupling to quantumhpc internal types** - Define parser-internal types in separate package, version the parser API independently
4. **Silent default value injection** - Return separate Defaults struct, track which fields were explicitly set vs defaulted, provide strict mode
5. **Incomplete directive coverage** - Preserve unknown directives in RawDirectives map, document coverage matrix per scheduler

## Implications for Roadmap

Based on research, suggested phase structure:

### Phase 1: Core Parser Extraction
**Rationale:** Must establish clean architecture boundaries before extracting any code. The pitfall analysis clearly shows implicit coupling as a critical issue that compounds if not addressed early.
**Delivers:** Standalone parser package with clean interfaces, scheduler-agnostic IR types, and extracted Slurm parser as proof of concept
**Addresses:** Core directive parsing, auto-detection, unified JobSpec output
**Avoids:** Implicit coupling to quantumhpc types, regex-first parsing, silent defaults

### Phase 2: Scheduler Implementation Completion
**Rationale:** With core architecture in place, systematically extract and improve remaining scheduler implementations. This phase addresses the incomplete directive coverage pitfall.
**Delivers:** PBS, LSF, Grid Engine, HTCondor parsers with documented coverage matrices
**Uses:** testify for testing, existing parser code as reference
**Implements:** Scheduler implementations from architecture

### Phase 3: CLI Tool and Developer Experience
**Rationale:** With parsers working, build the CLI tool and improve developer experience. This is when the library becomes usable by external consumers.
**Delivers:** hpcparser CLI with cobra, validation mode, clear error messages with context
**Uses:** cobra for CLI, zap for structured logging
**Implements:** CLI tool from architecture

### Phase 4: Python SDK and Extensibility
**Rationale:** Add Python SDK for broader adoption and plugin system for community contributions. These are competitive differentiators that expand the user base.
**Delivers:** Python SDK via subprocess, plugin/registry system for custom schedulers
**Uses:** JSON serialization for subprocess communication
**Implements:** Python SDK, plugin system from architecture

### Phase Ordering Rationale

- Phase 1 comes first because architectural mistakes (coupling, regex-first) are expensive to fix later - the pitfall-to-phase mapping explicitly flags these for Phase 1
- Phase 2 follows because scheduler implementations depend on the core interface being stable
- Phase 3 comes after parsers work because the CLI needs all parsers to be functional
- Phase 4 is last because it expands reach but is not essential for core functionality

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 2:** HTCondor has a fundamentally different syntax (submit files, not directive-based) - needs specific research on Condor submit file format
- **Phase 4:** Python SDK approach (subprocess vs cgo vs gopy) may need performance benchmarking if latency becomes a concern

Phases with standard patterns (skip research-phase):
- **Phase 1:** Well-documented Go interface patterns, existing codebase provides clear reference
- **Phase 3:** Cobra CLI patterns are well-established, follow existing quantumhpc CLI patterns

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | Based on existing codebase analysis + official documentation |
| Features | HIGH | Based on comprehensive codebase analysis, existing implementations |
| Architecture | HIGH | Existing parsers already follow similar patterns, extraction path is clear |
| Pitfalls | HIGH | Based on extensive existing codebase analysis, TODO comments, test files |

**Overall confidence:** HIGH

### Gaps to Address

- **HTCondor submit file syntax:** Fundamentally different from directive-based schedulers, needs dedicated research during Phase 2 implementation
- **Python SDK performance requirements:** Subprocess overhead may be unacceptable for high-throughput scenarios - defer decision until usage patterns emerge
- **Symphony parser inclusion:** XML-based format, separate architecture - decide whether to include or keep separate

## Sources

### Primary (HIGH confidence)
- Existing codebase: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/slurm/parser.go` - Slurm parser implementation
- Existing codebase: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/*.go` - PBS, LSF, Grid Engine, HTCondor implementations
- go.dev/doc/devel/release - Go version history
- pkg.go.dev/plugin - Go plugin system documentation (why NOT to use it)
- github.com/stretchr/testify - Test framework documentation
- github.com/uber-go/zap - Logging library documentation
- github.com/spf13/cobra - CLI framework documentation

### Secondary (MEDIUM confidence)
- Existing codebase: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/symphony/parser.go` - Symphony XML parser (separate architecture)
- `/Users/lifeiscrazy/Documents/quantumhpc/docs/migrate-from-*.md` - Scheduler-specific behavior expectations
- `.planning/codebase/CONCERNS.md` - Tech debt inventory

### Tertiary (LOW confidence)
- Personal experience: Parser library development patterns, HPC ecosystem conventions

---
*Research completed: 2026-02-23*
*Ready for roadmap: yes*
