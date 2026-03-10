# Phase 1 Context: Core Architecture

**Created:** 2026-02-22
**Phase:** 1 - Core Architecture
**Goal:** A standalone parser package with clean interfaces and scheduler-agnostic IR that can parse Slurm scripts independently

---

## 1. IR Type Design (JobSpec)

### Core Fields (Full Coverage)
JobSpec includes all universal fields across schedulers:
- **Resources:** NodeCount, CpuCount, GpuCount, Memory, Walltime (flat struct)
- **Identity:** JobName, OutputFile, ErrorFile, WorkingDirectory
- **Scheduling:** Queue/Partition, Account, QoS, Dependencies
- **Mail:** MailType, MailUser
- **Environment:** map[string]string
- **Array Jobs:** IndexRange (string), Step (int)
- **Script Body:** Raw string with full script content
- **Constraints:** Raw string (scheduler interprets)

### Type Choices
| Field | Type | Rationale |
|-------|------|-----------|
| Walltime | `time.Duration` | Standard Go type |
| Memory | `string` | Raw ("4G", "4096M") — user interprets |
| Dependencies | `[]string` | Simple job ID list |
| Environment | `map[string]string` | Simple key/value |
| Output Files | Separate `OutputFile`, `ErrorFile` fields | Explicit |

### Scheduler-Specific Fields
- Use `Extensions map[string]interface{}` for scheduler-specific directives
- Flexible but untyped — user interprets based on `SourceScheduler`

### Missing Data Handling
- Use zero values for unsupported fields (e.g., GPUs = 0 for PBS)
- Caller checks `SourceScheduler` to interpret meaning

### Source Tracking
- `[]Directive{Line, Key, Value, Raw}` — full provenance for each parsed directive
- Track which fields were explicitly parsed vs defaulted (QUAL-03)

### Auto-Detection Metadata
Include in JobSpec:
- `DetectedScheduler` — which scheduler was detected
- `ConfidenceScore` — confidence level (0.0-1.0)
- `DetectionReasons` — why this scheduler was chosen

Do NOT include alternative candidates.

### Serialization
- Add `json` and `yaml` struct tags — serializable out of box
- Enables CLI output (Phase 4)

---

## 2. Parser Interface

### Interface Definition
Full interface with all methods:
```go
type Parser interface {
    Name() string
    Parse(r io.Reader) (JobSpec, error)
    Detect(r io.Reader) (scheduler string, confidence float64, reasons []string, error)
    Validate(r io.Reader) ([]ValidationError, error)
}
```

### Input Type
- `io.Reader` — flexible, supports files, strings, stdin

### Parse Options
- No per-parse options — sensible defaults
- Strict mode is parser-level config: `NewParser(Strict, ...)`

### Detection API
- Separate `Detect()` method
- Returns: scheduler name, confidence score, detection reasons

### Validate Method
- Returns `[]ValidationError` only (dry run, no JobSpec)
- Caller uses for validation without translation (QUAL-05)

### Error Types
- Single `ParseError` struct with `Kind` enum (Error, Warning, SyntaxError, etc.)
- Struct with methods: `Error()`, `Line()`, `Field()`

---

## 3. Registry Pattern

### Registration
- Explicit registry instance: `NewRegistry() + registry.Register(name, Parser)`
- No global state, no init() side effects

### Usage Pattern
```go
registry := hpcparser.NewRegistry()
registry.Register("slurm", slurm.NewParser())
registry.Register("pbs", pbs.NewParser())

// Auto-detect and parse
jobspec, err := registry.ParseWithDetection(reader)
```

---

## 4. Extraction Strategy

### Module Location
- Keep in quantumhpc for now
- Extract to standalone module when stable

### Dependency Break
- Big bang: replace `slurm.ParseResult` with `JobSpec` in one shot
- No adapter layer

### Package Structure (Layered)
```
hpcparser/
├── ir/           # JobSpec, Directive, types
├── parser/       # Parser interface, Registry
├── schedulers/   # Scheduler implementations
│   ├── slurm/
│   ├── pbs/
│   ├── lsf/
│   └── gridengine/
└── errors/       # ParseError, ValidationError
```

### Import Path
- `github.com/quantumhpc/hpcparser` — same org

---

## 5. Error Handling Philosophy

### Default Mode
- **Permissive default:** Best-effort parsing, return what we can
- Strict mode available via parser config

### Unknown Directives
- Return as warnings (not errors) in permissive mode
- Errors in strict mode

### Error Context (All Included)
- Line number
- Field/directive name
- Raw text
- Suggestion (if known)

### Multi-Error Handling
- Collect all errors, return as slice
- Caller can iterate and display all issues

### Warning Representation
- Same `ParseError` struct with `Kind=Warning`
- Distinguished by Kind, not by type

### Error Messages
- Short: "invalid time format"
- Descriptive enough to understand, but not verbose

### Recovery Strategy
- Smart recovery: continue unless directive is critically malformed
- Collect errors as we go, don't stop at first issue

### Strict Mode Rejects
- Missing required fields
- Unknown/unsupported directives
- Invalid values (negative memory, zero nodes)
- Deprecated syntax or legacy formats

### Required Fields (Strict Mode)
- Job name
- Output files
- Resources (nodes, CPUs, or memory)
- Walltime

### Error Wrapping
- Standard Go wrapping (`errors.Is`/`As`)
- Enables error chain inspection

### Logging
- Internal logging using zap/slog
- Parser is not silent, logs parse events

---

## 6. Deferred Ideas

These came up during discussion but are NOT in Phase 1 scope:

- **Alternative candidates in detection:** Decided not to include — could add later if needed
- **Parsed constraint structs:** Raw string for now, could parse in future phase
- **Structured command parsing:** Raw script body for now, could add command parsing later
- **WASM compilation:** v2 feature (ADV-06)

---

## Summary: Key Decisions for Planner

1. **JobSpec is comprehensive** — full coverage of universal fields, flat resource struct
2. **Extensions via map** — scheduler-specific fields go in `Extensions map[string]interface{}`
3. **Full Parser interface** — Parse, Detect, Validate, Name methods
4. **Registry instance pattern** — explicit registration, no global state
5. **Big bang extraction** — replace ParseResult with JobSpec in one shot
6. **Permissive default** — best-effort, warnings for unknowns
7. **Strict mode via parser config** — `NewParser(Strict, ...)`
8. **Internal logging** — parser logs using zap/slog
9. **Keep in quantumhpc** — extract to standalone module when stable

---

*Context created: 2026-02-22*
*Ready for: Phase 1 planning (/gsd:plan-phase 1)*
