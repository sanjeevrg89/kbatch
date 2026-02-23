# Stack Research

**Domain:** HPC Job Script Parser Library
**Researched:** 2026-02-23
**Confidence:** HIGH (based on existing codebase analysis + official documentation)

## Executive Summary

The HPC job script parser library should be extracted from the existing quantumhpc codebase, targeting Go 1.25+ with a Python SDK. The existing codebase already has a mature Slurm parser (`pkg/slurm/parser.go`) and Symphony parser (`pkg/symphony/parser.go`) that serve as reference implementations. The recommended approach is to build a modular parser library with a plugin interface (using Go interfaces, not OS plugins) to support multiple scheduler formats.

---

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| Go | 1.25+ | Primary language | Existing codebase is Go 1.25.0; excellent for parsers with strong stdlib; easy distribution as single binary; cgo support for Python bindings |
| stretchr/testify | v1.11+ | Testing framework | Already in use; industry standard for Go testing; assertion and mock support |
| go.uber.org/zap | v1.27+ | Structured logging | Already in use; zero-allocation JSON encoder; configurable log levels; high performance |
| spf13/cobra | v1.10+ | CLI framework | Already in use; used by Kubernetes, Hugo; enables `hpcparser` CLI tool |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| golang.org/x/sync | v0.18+ | ErrGroup for concurrent parsing | When parsing multiple scripts in parallel |
| gopkg.in/yaml.v3 | v3.0+ | YAML output format | When exporting parsed specs to YAML |
| google.golang.org/protobuf | v1.36+ | Protocol buffer support | For language-agnostic serialization; SDK generation |

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| golangci-lint | Linting | Essential for code quality; run in CI |
| go test -race | Race detection | Always run with race detector for concurrent code |
| go test -fuzz | Fuzzing | Critical for parser robustness; test edge cases |

---

## Architecture Decisions

### Parser Interface Pattern

Based on analysis of existing `pkg/slurm/parser.go` and `pkg/symphony/parser.go`:

```go
// Common interface for all scheduler parsers
type Parser interface {
    Parse(path string) (*JobSpec, error)
    ParseString(content string) (*JobSpec, error)
    Detect(content string) bool  // Returns true if this parser handles the format
}

// Parser registry for dynamic selection
type Registry struct {
    parsers map[string]Parser
}
```

**Why this pattern:**
- Existing parsers use similar `Parse()` and `ParseString()` patterns
- `Detect()` enables automatic format detection
- Registry pattern allows adding schedulers without modifying core code
- No need for Go plugin system (which has major limitations)

### Python SDK Strategy

Three viable approaches, ranked by recommendation:

| Approach | Pros | Cons | Recommendation |
|----------|------|------|----------------|
| **Separate Go library + Python wrapper via subprocess** | Simple; works everywhere; no cgo complexity | Process spawn overhead; serialization cost | **Recommended for v1** |
| **gopy** (github.com/go-python/gopy) | Generates Python bindings automatically | Requires cgo; limited Python version support; maintenance concerns | Consider for v2 if performance critical |
| **c-shared build mode** | Direct C library; any language FFI | cgo complexity; ABI stability concerns | Advanced; requires more engineering |

**Recommended v1 approach:**
- Package parser as standalone Go binary
- Python SDK wraps subprocess calls
- Use JSON for serialization (already supported in `sdk/go/quantum/`)
- Low overhead for batch processing workflows (typical HPC use case)

### Supported Schedulers

Based on research and existing codebase analysis:

| Scheduler | Status | Priority | Notes |
|-----------|--------|----------|-------|
| Slurm | **Extract from existing** | P0 | `pkg/slurm/parser.go` already implements this |
| PBS/Torque | New implementation | P1 | PBS directive format: `#PBS` |
| IBM LSF | New implementation | P1 | LSF directive format: `#BSUB` |
| SGE/Grid Engine | New implementation | P2 | SGE directive format: `#$` |
| HTCondor | New implementation | P2 | Condor directive format: `condor_submit` format |
| IBM LoadLeveler | New implementation | P3 | Legacy; declining usage |
| IBM Symphony | **Extract from existing** | P2 | `pkg/symphony/parser.go` already implements XML format |

---

## Installation

```bash
# Go library (core)
go get github.com/quantumhpc/jobscript-parser

# CLI tool
go install github.com/quantumhpc/jobscript-parser/cmd/hpcparser@latest

# Python SDK
pip install hpcparser  # Wraps Go binary via subprocess
```

---

## Project Structure

Recommended extraction structure:

```
jobscript-parser/
  cmd/
    hpcparser/           # CLI tool
  pkg/
    parser/
      interface.go       # Parser interface + Registry
      types.go           # JobSpec, common types
    schedulers/
      slurm/
        parser.go        # Extracted from quantumhpc/pkg/slurm/
        types.go
        detect.go
      pbs/
        parser.go        # New implementation
      lsf/
        parser.go        # New implementation
      sge/
        parser.go        # New implementation
      condor/
        parser.go        # New implementation
    detect/
      detector.go        # Auto-detect scheduler type
  sdk/
    python/
      hpcparser/         # Python SDK
        __init__.py
        parser.py
        types.py
```

---

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| Go interfaces for extensibility | Go plugin system (`buildmode=plugin`) | Never - plugin system has severe limitations: Linux/FreeBSD/macOS only, poor race detector support, exact toolchain version matching required |
| Subprocess for Python SDK | cgo bindings via gopy | When sub-millisecond latency is required and you can accept cgo complexity |
| testify for testing | Go's native testing only | For minimal dependencies; testify is worth the dependency for complex assertions |
| zap for logging | logrus (already in codebase) | For simpler use cases; zap is faster but logrus is more familiar |
| JSON serialization | Protocol Buffers | When protobuf support is needed for other reasons; JSON is more accessible |

---

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| Go plugin system | Not portable (Linux/macOS only), race detector issues, strict version coupling | Go interfaces with registry pattern |
| Regular expressions for complex parsing | Hard to maintain; poor error messages | Hand-written recursive descent parser for complex constructs |
| Global state in parsers | Breaks concurrency; hard to test | Parser struct with explicit configuration |
| cgo for v1 | Complexity; build requirements; cross-compilation issues | Subprocess-based Python SDK |

---

## Stack Patterns by Variant

**If targeting minimal dependencies:**
- Use Go's native `testing` package instead of testify
- Use Go's `log/slog` instead of zap
- Skip CLI tool, expose only library

**If targeting maximum performance:**
- Use `sync.Pool` for parser instance reuse
- Pre-compile regex patterns (already done in existing `sbatchRegex`)
- Consider c-shared build mode for FFI bindings

**If targeting Kubernetes integration:**
- Add k8s.io/apimachinery for resource names
- Generate CRDs from JobSpec types
- Add leader election for distributed parsing services

---

## Version Compatibility

| Package A | Compatible With | Notes |
|-----------|-----------------|-------|
| Go 1.25.0 | Go 1.26.0 | Backward compatible; codebase uses `go 1.25.0` in go.mod |
| testify v1.11 | Go 1.19+ | Already tested with Go 1.25 |
| zap v1.27 | Go 1.19+ | No known compatibility issues |
| cobra v1.10 | Go 1.19+ | Active maintenance |

---

## Key Insights from Existing Codebase

### Slurm Parser Analysis (`pkg/slurm/parser.go`)

**Strengths to preserve:**
- Pre-compiled regex map (`sbatchRegex`) - efficient pattern matching
- Time format parsing handles multiple formats (DD-HH:MM:SS, HH:MM:SS, MM:SS, MM)
- Workload detection via `DetectWorkloadType()` - 19 different workload types
- Sanitization for K8s-compliant job names (`SanitizeJobName()`)

**Improvements for extraction:**
- Make regex patterns configurable for non-standard sites
- Add option for strict vs lenient parsing
- Add position tracking for better error messages
- Add directive validation (warn on unknown directives)

### Symphony Parser Analysis (`pkg/symphony/parser.go`)

**Relevant patterns:**
- Functional options pattern (`ParserOption`)
- Strict mode toggle
- Skip validation option
- Directory scanning for batch parsing

**Apply to new library:**
- Use functional options consistently across all parsers
- Add validation levels (none, warn, strict)
- Support batch parsing from directories

---

## Sources

- go.dev/doc/devel/release - Go version history (HIGH confidence)
- pkg.go.dev/plugin - Go plugin system documentation (HIGH confidence)
- github.com/stretchr/testify - Test framework documentation (HIGH confidence)
- github.com/uber-go/zap - Logging library documentation (HIGH confidence)
- github.com/spf13/cobra - CLI framework documentation (HIGH confidence)
- golang.org/cmd/go/ - Build modes documentation (HIGH confidence)
- Existing codebase analysis: pkg/slurm/parser.go, pkg/symphony/parser.go, sdk/go/quantum/ (HIGH confidence - direct source analysis)

---

*Stack research for: HPC Job Script Parser Library*
*Researched: 2026-02-23*
