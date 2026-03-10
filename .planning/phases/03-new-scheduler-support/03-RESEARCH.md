# Phase 3: New Scheduler Support - Research

**Researched:** 2026-02-28
**Domain:** HPC scheduler parser implementation (HTCondor, LoadLeveler)
**Confidence:** HIGH (architecture patterns), MEDIUM (scheduler-specific details)

## Summary

This phase requires implementing two new scheduler parsers: **HTCondor** (submit files and DAGMan workflows) and **LoadLeveler** (IBM's deprecated scheduler). The key challenge is that HTCondor uses a fundamentally different syntax from the existing directive-based parsers (PBS, LSF, SGE, Slurm) - it uses ClassAd key=value format rather than shell scripts with comment-based directives.

The existing `pkg/hpcparser` architecture provides a clean Parser interface with Parse(), Detect(), and Validate() methods. HTCondor and LoadLeveler parsers must implement this interface and integrate with the Registry for auto-detection.

**Primary recommendation:** Create HTCondor parser in `pkg/hpcparser/schedulers/htcondor/` with a separate DAGMan sub-parser for workflow files. Create LoadLeveler parser in `pkg/hpcparser/schedulers/loadleveler/`. Both implement Parser interface with confidence-based detection.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go standard library | 1.21+ | regexp, bufio, strconv, strings | Already used by existing parsers |
| io.Reader | - | Parser input interface | Established by Parser interface |

### Existing Architecture (to follow)
| Component | Location | Purpose |
|-----------|----------|---------|
| Parser interface | `pkg/hpcparser/parser/interface.go` | Interface all schedulers implement |
| JobSpec IR | `pkg/hpcparser/ir/types.go` | Unified job specification output |
| Directive tracking | `pkg/hpcparser/ir/directive.go` | Source provenance with line numbers |
| Error types | `pkg/hpcparser/errors/errors.go` | Structured error reporting |
| Registry | `pkg/hpcparser/parser/registry.go` | Parser registration and detection |
| Detection helpers | `pkg/hpcparser/parser/detection.go` | Confidence scoring, content analysis |

### Project Structure (to create)
```
pkg/hpcparser/schedulers/
├── htcondor/
│   ├── parser.go       # HTCondor submit file parser
│   ├── types.go        # HTCondor-specific types, directive mappings
│   ├── dagman.go       # DAGMan workflow file parser
│   ├── detection.go    # HTCondor-specific detection logic
│   └── parser_test.go  # Comprehensive tests
└── loadleveler/
    ├── parser.go       # LoadLeveler job script parser
    ├── types.go        # LoadLeveler-specific types, directive mappings
    ├── detection.go    # LoadLeveler-specific detection logic
    └── parser_test.go  # Comprehensive tests
```

## Architecture Patterns

### Pattern 1: Parser Interface Implementation

All parsers must implement the `parser.Parser` interface:

```go
// Source: pkg/hpcparser/parser/interface.go
type Parser interface {
    Name() string
    Parse(r io.Reader) (*ir.JobSpec, error)
    Detect(r io.Reader) (scheduler string, confidence float64, reasons []string, err error)
    Validate(r io.Reader) ([]hpcerrors.ValidationError, error)
}
```

**When to use:** Every scheduler parser implements this interface.

**Example (from PBS parser):**
```go
// Source: pkg/hpcparser/schedulers/pbs/parser.go
type pbsParser struct {
    strict bool
    logger *slog.Logger
}

func NewParser(opts ...Option) *pbsParser {
    p := &pbsParser{
        strict: false,
        logger: slog.Default(),
    }
    for _, opt := range opts {
        opt(p)
    }
    return p
}

func (p *pbsParser) Name() string {
    return "pbs"
}
```

### Pattern 2: Regex-Based Directive Parsing

Existing parsers use compiled regex maps for directive extraction:

```go
// Source: pkg/hpcparser/schedulers/pbs/parser.go
var pbsRegex = map[string]*regexp.Regexp{
    "job-name":   regexp.MustCompile(`#PBS\s+-N\s+(\S+)`),
    "queue":      regexp.MustCompile(`#PBS\s+-q\s+(\S+)`),
    "walltime":   regexp.MustCompile(`#PBS\s+-l\s+walltime=(\S+)`),
    // ...
}
```

**For HTCondor:** Use different pattern - key=value with ClassAd syntax:
```go
var htcondorPatterns = map[string]*regexp.Regexp{
    "universe":    regexp.MustCompile(`(?i)^\s*universe\s*=\s*(\S+)`),
    "executable":  regexp.MustCompile(`(?i)^\s*executable\s*=\s*(.+)$`),
    "request_cpus": regexp.MustCompile(`(?i)^\s*request_cpus\s*=\s*(\d+)`),
    "queue":       regexp.MustCompile(`(?i)^\s*queue\s*(\d*)(?:\s+(.+))?$`),
    // ...
}
```

**For LoadLeveler:** Use `# @` or `#@` prefix patterns:
```go
var loadlevelerPatterns = map[string]*regexp.Regexp{
    "job_name":        regexp.MustCompile(`#@?\s*job_name\s*=\s*(.+)`),
    "job_type":        regexp.MustCompile(`#@?\s*job_type\s*=\s*(\S+)`),
    "executable":      regexp.MustCompile(`#@?\s*executable\s*=\s*(.+)`),
    "wall_clock_limit": regexp.MustCompile(`#@?\s*wall_clock_limit\s*=\s*(\S+)`),
    // ...
}
```

### Pattern 3: JobSpec Field Mapping

All parsed values map to `ir.JobSpec` fields:

```go
// Source: pkg/hpcparser/ir/types.go
type JobSpec struct {
    Resources       `json:",inline" yaml:",inline"`
    JobName         string
    OutputFile      string
    ErrorFile       string
    WorkingDirectory string
    Queue           string
    Account         string
    // ...
    Extensions      map[string]interface{} // Scheduler-specific fields
    Directives      []Directive            // Source provenance
}
```

### Pattern 4: Confidence-Based Detection

Detection returns confidence 0.0-1.0 with reasons:

```go
// Source: pkg/hpcparser/parser/detection.go
const (
    ConfidenceLow      = 0.3
    ConfidenceMedium   = 0.6
    ConfidenceGood     = 0.8
    ConfidenceHigh     = 1.0
)

func (p *pbsParser) Detect(r io.Reader) (string, float64, []string, error) {
    // Count matching directives
    // Calculate confidence = min(0.95, directiveCount/totalLines)
    // Return scheduler name, confidence, reasons, nil
}
```

### Anti-Patterns to Avoid

- **Don't hand-roll expression parsing for ClassAd:** HTCondor requirements expressions are complex; store as raw strings in `Constraints` field rather than building an AST
- **Don't create new JobSpec fields for scheduler-specific concepts:** Use `Extensions` map for HTCondor universe, LoadLeveler job_type, etc.
- **Don't skip detection confidence scoring:** Every parser must implement proper confidence calculation

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| ClassAd expression evaluation | Custom expression parser | Store raw in `Constraints` | ClassAd is complex; full evaluation not needed for migration |
| HTCondor queue syntax parsing | Complex state machine | Regex patterns for each queue variant | `queue N`, `queue var in list`, `queue matching files` can be handled with patterns |
| LoadLeveler multi-step jobs | Multi-JobSpec return type | Extensions["steps"] or return first step | Parse() returns single JobSpec; store additional steps in Extensions |
| DAGMan dependency graph | Custom DAG structure | Store in Extensions["dagman"] | JobSpec doesn't model DAGs natively |

**Key insight:** The goal is migration support, not full scheduler emulation. Store scheduler-specific concepts as raw strings or in Extensions rather than building complex parsing infrastructure.

## Common Pitfalls

### Pitfall 1: HTCondor Detection Ambiguity

**What goes wrong:** HTCondor submit files have no unique prefix like `#PBS` or `#SBATCH`. They look like generic config files with `key = value` syntax.

**Why it happens:** HTCondor uses plain text, not shell scripts with directive comments.

**How to avoid:**
- Check for HTCondor-specific keywords: `universe`, `executable`, `queue` (all three present)
- Look for `should_transfer_files`, `transfer_input_files`, `transfer_output_files`
- Verify NO shebang line (HTCondor files don't start with `#!`)
- Check file extension hints (`.sub`, `.submit`, `.condor`)

**Detection pattern:**
```go
func (p *htcondorParser) Detect(r io.Reader) (string, float64, []string, error) {
    hasUniverse := strings.Contains(content, "universe")
    hasExecutable := strings.Contains(content, "executable")
    hasQueue := strings.Contains(content, "queue")
    hasShebang := strings.HasPrefix(content, "#!")

    if hasUniverse && hasExecutable && hasQueue && !hasShebang {
        return "htcondor", 0.8, []string{"found universe, executable, queue"}, nil
    }
    // ...
}
```

### Pitfall 2: HTCondor queue Syntax Variants

**What goes wrong:** HTCondor `queue` has multiple syntax forms that are easy to confuse.

**Why it happens:** HTCondor supports:
- `queue` (single job)
- `queue N` (N identical jobs)
- `queue var in (a, b, c)` (parametric jobs with variable substitution)
- `queue matching files *.txt` (file-based job creation)
- `queue from file.txt` (job definitions from file)

**How to avoid:** Parse each variant separately with specific regex patterns:
```go
// Simple count
queueCountRegex = regexp.MustCompile(`(?i)^\s*queue\s+(\d+)\s*$`)

// Parametric
queueParamRegex = regexp.MustCompile(`(?i)^\s*queue\s+(\d*)\s*(\w+)\s+in\s+\((.+)\)`)

// Matching files
queueMatchingRegex = regexp.MustCompile(`(?i)^\s*queue\s+(\d*)\s*(\w+)\s+matching\s+(files|dirs)\s+(.+)`)
```

**Warning signs:** Single regex trying to match all queue variants; parsing errors on valid submit files.

### Pitfall 3: LoadLeveler Directive Syntax Variants

**What goes wrong:** LoadLeveler accepts both `# @` (with space) and `#@` (without space) prefix formats.

**Why it happens:** Historical evolution of the scheduler and site-specific configurations.

**How to avoid:** Accept both formats in regex patterns:
```go
// Accept both "# @ keyword" and "#@ keyword"
llRegex = regexp.MustCompile(`#@?\s*(\w+)\s*=\s*(.+)`)
```

### Pitfall 4: Universe-to-WorkloadType Mapping

**What goes wrong:** HTCondor universes (vanilla, mpi, docker, parallel, grid) don't map cleanly to WorkloadType.

**Why it happens:** Universes describe execution environment, not workload framework.

**How to avoid:**
- Store universe in `Extensions["universe"]` as string
- Map parallel/mpi universes to `WorkloadTypeMPI` as heuristic
- Continue using script body analysis for framework detection
- Don't try to infer PyTorch/TensorFlow from universe

## Code Examples

### HTCondor Parser Structure

```go
// Source: To be created at pkg/hpcparser/schedulers/htcondor/parser.go
package htcondor

import (
    "bufio"
    "io"
    "log/slog"
    "regexp"
    "strconv"
    "strings"

    hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

type htcondorParser struct {
    strict bool
    logger *slog.Logger
}

type Option func(*htcondorParser)

func WithStrict() Option {
    return func(p *htcondorParser) { p.strict = true }
}

func WithLogger(l *slog.Logger) Option {
    return func(p *htcondorParser) { p.logger = l }
}

func NewParser(opts ...Option) *htcondorParser {
    p := &htcondorParser{
        strict: false,
        logger: slog.Default(),
    }
    for _, opt := range opts {
        opt(p)
    }
    return p
}

func (p *htcondorParser) Name() string {
    return "htcondor"
}

// Regex patterns for HTCondor key=value syntax
var htcondorRegex = map[string]*regexp.Regexp{
    "universe":         regexp.MustCompile(`(?i)^\s*universe\s*=\s*(\S+)`),
    "executable":       regexp.MustCompile(`(?i)^\s*executable\s*=\s*(.+)$`),
    "arguments":        regexp.MustCompile(`(?i)^\s*arguments\s*=\s*(.+)$`),
    "output":           regexp.MustCompile(`(?i)^\s*output\s*=\s*(\S+)`),
    "error":            regexp.MustCompile(`(?i)^\s*error\s*=\s*(\S+)`),
    "log":              regexp.MustCompile(`(?i)^\s*log\s*=\s*(\S+)`),
    "request_cpus":     regexp.MustCompile(`(?i)^\s*request_cpus\s*=\s*(\d+)`),
    "request_memory":   regexp.MustCompile(`(?i)^\s*request_memory\s*=\s*(\S+)`),
    "request_disk":     regexp.MustCompile(`(?i)^\s*request_disk\s*=\s*(\S+)`),
    "request_gpus":     regexp.MustCompile(`(?i)^\s*request_gpus\s*=\s*(\d+)`),
    "requirements":     regexp.MustCompile(`(?i)^\s*requirements\s*=\s*(.+)$`),
    "rank":             regexp.MustCompile(`(?i)^\s*rank\s*=\s*(.+)$`),
    "environment":      regexp.MustCompile(`(?i)^\s*environment\s*=\s*"(.+)"`),
    "should_transfer_files": regexp.MustCompile(`(?i)^\s*should_transfer_files\s*=\s*(\S+)`),
    "transfer_input_files":  regexp.MustCompile(`(?i)^\s*transfer_input_files\s*=\s*(.+)$`),
    "transfer_output_files": regexp.MustCompile(`(?i)^\s*transfer_output_files\s*=\s*(.+)$`),
    "queue_simple":     regexp.MustCompile(`(?i)^\s*queue\s+(\d*)\s*$`),
    "queue_parametric": regexp.MustCompile(`(?i)^\s*queue\s+(\d*)\s*(\w+)\s+in\s+\((.+)\)`),
    "queue_matching":   regexp.MustCompile(`(?i)^\s*queue\s+(\d*)\s*(\w+)\s+matching\s+(files|dirs)\s+(.+)`),
}

func (p *htcondorParser) Parse(r io.Reader) (*ir.JobSpec, error) {
    var errors hpcerrors.ErrorList
    spec := &ir.JobSpec{
        SourceScheduler: "htcondor",
        Environment:     make(map[string]string),
        Extensions:      make(map[string]interface{}),
        Directives:      []ir.Directive{},
    }

    scanner := bufio.NewScanner(r)
    lineNum := 0

    for scanner.Scan() {
        lineNum++
        line := scanner.Text()

        // Skip comments
        if strings.HasPrefix(strings.TrimSpace(line), "#") {
            continue
        }

        // Parse key=value directives
        p.parseLine(spec, line, lineNum, &errors)
    }

    // Set defaults
    if spec.Resources.NodeCount == 0 {
        spec.Resources.NodeCount = 1
    }
    if spec.Resources.CpuCount == 0 {
        spec.Resources.CpuCount = 1
    }

    // Detect workload type from executable/arguments
    workloadType := detectWorkloadType(spec)
    spec.Extensions["workloadType"] = workloadType

    if errors.HasErrors() {
        return spec, errors
    }
    return spec, nil
}
```

### HTCondor Detection

```go
// Source: To be created at pkg/hpcparser/schedulers/htcondor/detection.go
package htcondor

import (
    "io"
    "strings"

    hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
)

func (p *htcondorParser) Detect(r io.Reader) (string, float64, []string, error) {
    content, err := io.ReadAll(r)
    if err != nil {
        return "", 0, nil, &hpcerrors.ParseError{
            Kind:    hpcerrors.KindError,
            Message: "failed to read input for detection",
            Err:     err,
        }
    }

    text := string(content)
    reasons := []string{}

    // HTCondor files don't have shebang
    if strings.HasPrefix(text, "#!") {
        return "htcondor", 0, []string{"has shebang, not HTCondor"}, nil
    }

    // Check for HTCondor-specific keywords
    hasUniverse := strings.Contains(strings.ToLower(text), "universe")
    hasExecutable := strings.Contains(strings.ToLower(text), "executable")
    hasQueue := strings.Contains(strings.ToLower(text), "queue")

    // Count key indicators
    indicators := 0
    if hasUniverse {
        indicators++
        reasons = append(reasons, "found universe directive")
    }
    if hasExecutable {
        indicators++
        reasons = append(reasons, "found executable directive")
    }
    if hasQueue {
        indicators++
        reasons = append(reasons, "found queue directive")
    }

    // Additional HTCondor-specific patterns
    if strings.Contains(strings.ToLower(text), "should_transfer_files") {
        indicators++
        reasons = append(reasons, "found should_transfer_files")
    }
    if strings.Contains(strings.ToLower(text), "request_cpus") {
        indicators++
        reasons = append(reasons, "found request_cpus")
    }

    // Calculate confidence
    if indicators >= 3 {
        return "htcondor", 0.85, reasons, nil
    } else if indicators >= 2 {
        return "htcondor", 0.6, reasons, nil
    } else if indicators >= 1 {
        return "htcondor", 0.3, reasons, nil
    }

    return "htcondor", 0, []string{"no HTCondor indicators found"}, nil
}
```

### LoadLeveler Parser Structure

```go
// Source: To be created at pkg/hpcparser/schedulers/loadleveler/parser.go
package loadleveler

import (
    "bufio"
    "io"
    "log/slog"
    "regexp"
    "strings"
    "time"

    hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

type loadlevelerParser struct {
    strict bool
    logger *slog.Logger
}

func NewParser(opts ...Option) *loadlevelerParser {
    p := &loadlevelerParser{
        strict: false,
        logger: slog.Default(),
    }
    for _, opt := range opts {
        opt(p)
    }
    return p
}

func (p *loadlevelerParser) Name() string {
    return "loadleveler"
}

// Regex patterns for LoadLeveler # @ or #@ directives
var llRegex = map[string]*regexp.Regexp{
    "job_name":        regexp.MustCompile(`#@?\s*job_name\s*=\s*(.+)`),
    "job_type":        regexp.MustCompile(`#@?\s*job_type\s*=\s*(\S+)`),
    "class":           regexp.MustCompile(`#@?\s*class\s*=\s*(\S+)`),
    "executable":      regexp.MustCompile(`#@?\s*executable\s*=\s*(.+)`),
    "arguments":       regexp.MustCompile(`#@?\s*arguments\s*=\s*(.+)`),
    "input":           regexp.MustCompile(`#@?\s*input\s*=\s*(.+)`),
    "output":          regexp.MustCompile(`#@?\s*output\s*=\s*(.+)`),
    "error":           regexp.MustCompile(`#@?\s*error\s*=\s*(.+)`),
    "wall_clock_limit": regexp.MustCompile(`#@?\s*wall_clock_limit\s*=\s*(\S+)`),
    "node":            regexp.MustCompile(`#@?\s*node\s*=\s*(\d+)`),
    "nodes":           regexp.MustCompile(`#@?\s*nodes\s*=\s*(\d+)`),
    "total_tasks":     regexp.MustCompile(`#@?\s*total_tasks\s*=\s*(\d+)`),
    "tasks_per_node":  regexp.MustCompile(`#@?\s*tasks_per_node\s*=\s*(\d+)`),
    "blocking":        regexp.MustCompile(`#@?\s*blocking\s*=\s*(\S+)`),
    "account_no":      regexp.MustCompile(`#@?\s*account_no\s*=\s*(\S+)`),
    "notification":    regexp.MustCompile(`#@?\s*notification\s*=\s*(\S+)`),
    "notify_user":     regexp.MustCompile(`#@?\s*notify_user\s*=\s*(\S+)`),
    "queue":           regexp.MustCompile(`#@?\s*queue`),
}

func (p *loadlevelerParser) Parse(r io.Reader) (*ir.JobSpec, error) {
    var errors hpcerrors.ErrorList
    spec := &ir.JobSpec{
        SourceScheduler: "loadleveler",
        Environment:     make(map[string]string),
        Extensions:      make(map[string]interface{}),
        Directives:      []ir.Directive{},
    }

    scanner := bufio.NewScanner(r)
    lineNum := 0
    inStep := false

    for scanner.Scan() {
        lineNum++
        line := scanner.Text()
        trimmed := strings.TrimSpace(line)

        // Skip shell comments (but not #@ directives)
        if strings.HasPrefix(trimmed, "#") && !strings.Contains(trimmed, "@") {
            continue
        }

        // Parse #@ directives
        if strings.Contains(trimmed, "#@") {
            p.parseDirective(spec, line, lineNum, &errors)
        }
    }

    // Set defaults
    if spec.Resources.NodeCount == 0 {
        spec.Resources.NodeCount = 1
    }
    if spec.Resources.CpuCount == 0 {
        spec.Resources.CpuCount = 1
    }

    if errors.HasErrors() {
        return spec, errors
    }
    return spec, nil
}
```

### Universe to JobSpec Mapping

```go
// Recommended mapping from HTCondor universe to JobSpec
func mapUniverseToJobSpec(spec *ir.JobSpec, universe string) {
    universe = strings.ToLower(strings.TrimSpace(universe))

    // Store raw universe in Extensions
    spec.Extensions["universe"] = universe

    // Map to WorkloadType heuristics
    switch universe {
    case "vanilla":
        // Default serial job - detect workload from script
    case "parallel", "mpi":
        spec.Extensions["workloadType"] = "MPI"
    case "docker":
        spec.Extensions["containerRuntime"] = "docker"
    case "vm":
        spec.Extensions["virtualMachine"] = true
    case "java":
        spec.Extensions["java"] = true
    case "scheduler":
        spec.Extensions["schedulerUniverse"] = true
    case "grid":
        spec.Extensions["gridUniverse"] = true
    case "local":
        spec.Extensions["localExecution"] = true
    }
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Single parser in `pkg/parser/` | Registry-based parsers in `pkg/hpcparser/schedulers/` | Phase 1 | Extensible, no global state |
| File path as input | `io.Reader` as input | Phase 1 | Flexible input sources |
| No detection metadata | Confidence scoring 0.0-1.0 | Phase 1 | Auto-detection with quality signal |
| Ad-hoc error handling | Structured `hpcerrors.ErrorList` | Phase 1 | Comprehensive error collection |

**Deprecated/outdated:**
- `pkg/parser/htcondor.go` stub: Replace with full implementation in `pkg/hpcparser/schedulers/htcondor/`
- `pkg/parser/universal.go`: Detection logic moved to centralized `DetectScheduler()` function

## HTCondor Directive Reference

### Core Submit File Directives

| HTCondor Directive | Format | JobSpec Field | Notes |
|-------------------|--------|---------------|-------|
| `universe` | `universe = vanilla` | `Extensions["universe"]` | vanilla, mpi, parallel, docker, grid, vm, java, local, scheduler |
| `executable` | `executable = /path/to/script` | `Extensions["executable"]` | Script path (not ScriptBody) |
| `arguments` | `arguments = --verbose` | `Extensions["arguments"]` | Command-line args |
| `output` | `output = job.out` | `OutputFile` | Stdout redirection |
| `error` | `error = job.err` | `ErrorFile` | Stderr redirection |
| `log` | `log = condor.log` | `Extensions["log"]` | HTCondor event log |
| `request_cpus` | `request_cpus = 8` | `Resources.CpuCount` | CPU cores |
| `request_memory` | `request_memory = 4GB` | `Resources.Memory` | Memory with unit |
| `request_disk` | `request_disk = 1GB` | `Extensions["requestDisk"]` | Disk space |
| `request_gpus` | `request_gpus = 2` | `Resources.GpuCount` | GPU count |
| `requirements` | `requirements = (Memory >= 4000)` | `Constraints` | ClassAd expression |
| `rank` | `rank = TARGET.Memory` | `Extensions["rank"]` | Preference expression |
| `environment` | `environment = "VAR=value"` | `Environment` | Parsed into map |
| `should_transfer_files` | `should_transfer_files = YES` | `Extensions["transferFiles"]` | YES/NO/IF_NEEDED |
| `transfer_input_files` | `transfer_input_files = data/` | `Extensions["transferInputFiles"]` | Comma-separated |
| `transfer_output_files` | `transfer_output_files = results/` | `Extensions["transferOutputFiles"]` | Comma-separated |
| `queue` | `queue 10` | `ArrayIndex` | "0-9" for queue 10 |

### Queue Syntax Variants

| Syntax | Example | ArrayIndex | Notes |
|--------|---------|------------|-------|
| `queue` | `queue` | "" | Single job |
| `queue N` | `queue 10` | "0-9" | N identical jobs |
| `queue var in (list)` | `queue dataset in (a, b, c)` | Raw in Extensions | Parametric jobs |
| `queue matching files` | `queue f matching files *.txt` | Raw in Extensions | File-based |
| `queue from` | `queue from jobs.txt` | Raw in Extensions | File-based definitions |

### DAGMan Directives

| DAGMan Directive | Format | Notes |
|-----------------|--------|-------|
| `JOB` | `JOB A job_a.sub` | Define a job node |
| `PARENT...CHILD` | `PARENT A CHILD B C` | Define dependencies |
| `RETRY` | `RETRY A 3` | Retry count for job |
| `VARS` | `VARS A myvar="value"` | Job-specific variables |
| `SCRIPT` | `SCRIPT PRE A pre.sh` | Pre/post scripts |
| `ABORT-DAG-ON` | `ABORT-DAG-ON A 3` | Abort DAG on job exit |
| `CONFIG` | `CONFIG dagman.config` | Configuration file |
| `DOT` | `DOT dag.dot UPDATE` | Generate DOT file |

## LoadLeveler Directive Reference

### Core Directives

| LoadLeveler Directive | Format | JobSpec Field | Notes |
|----------------------|--------|---------------|-------|
| `job_name` | `#@ job_name = myjob` | `JobName` | |
| `job_type` | `#@ job_type = parallel` | `Extensions["jobType"]` | serial, parallel |
| `class` | `#@ class = batch` | `Queue` | Job class/queue |
| `executable` | `#@ executable = /path/to/exe` | `Extensions["executable"]` | |
| `arguments` | `#@ arguments = arg1 arg2` | `Extensions["arguments"]` | |
| `input` | `#@ input = stdin.txt` | `Extensions["inputFile"]` | |
| `output` | `#@ output = stdout.txt` | `OutputFile` | |
| `error` | `#@ error = stderr.txt` | `ErrorFile` | |
| `wall_clock_limit` | `#@ wall_clock_limit = 01:00:00` | `Resources.Walltime` | HH:MM:SS |
| `node` / `nodes` | `#@ nodes = 4` | `Resources.NodeCount` | |
| `total_tasks` | `#@ total_tasks = 32` | `Resources.CpuCount` | Total MPI tasks |
| `tasks_per_node` | `#@ tasks_per_node = 8` | `Extensions["tasksPerNode"]` | |
| `blocking` | `#@ blocking = unlimited` | `Extensions["blocking"]` | Task blocking |
| `account_no` | `#@ account_no = project123` | `Account` | |
| `notification` | `#@ notification = always` | `MailType` | always, error, start, never |
| `notify_user` | `#@ notify_user = user@domain` | `MailUser` | |
| `queue` | `#@ queue` | (triggers job submission) | End of job definition |

### Multi-Step Jobs

LoadLeveler supports multiple job steps in one script. Each step starts after a `#@ queue`:

```
#@ job_name = step1
#@ executable = step1.sh
#@ queue

#@ job_name = step2
#@ executable = step2.sh
#@ queue
```

**Recommendation:** Parse first step into JobSpec, store remaining steps in `Extensions["steps"]` as `[]map[string]interface{}`.

## Open Questions

### 1. HTCondor ScriptBody Construction

**What we know:** HTCondor submit files specify `executable` and `arguments` separately, unlike shell scripts which embed commands in the script body.

**What's unclear:** Should we construct a synthetic ScriptBody from `executable + arguments` or leave it empty?

**Recommendation:** Leave ScriptBody empty and store executable/arguments in Extensions. ScriptBody is intended for shell script content, not key-value configurations. Downstream consumers can reconstruct command line from Extensions if needed.

### 2. DAGMan Output Representation

**What we know:** DAGMan files define workflow DAGs with multiple jobs and dependencies.

**What's unclear:** Should a DAG file produce a single DAG-level JobSpec or multiple linked JobSpecs?

**Recommendation:** Produce a single JobSpec with:
- `Extensions["dagman"]` = `true`
- `Extensions["jobs"]` = map of job name to submit file path
- `Extensions["dependencies"]` = list of PARENT/CHILD relationships
- `Dependencies` field populated with job names

This allows downstream consumers to understand the workflow structure without changing the Parse() return type.

### 3. LoadLeveler Multi-Step Job Handling

**What we know:** LoadLeveler scripts can define multiple job steps separated by `#@ queue`.

**What's unclear:** How to represent multiple steps when Parse() returns a single JobSpec?

**Recommendation:** Parse the first step into the main JobSpec. Store additional steps in `Extensions["steps"]` as a slice of maps. This preserves information without changing the API.

### 4. HTCondor Requirements Expression Depth

**What we know:** HTCondor requirements are ClassAd expressions with operators, functions, and nested attributes.

**What's unclear:** Should we parse these into structured form or store as raw strings?

**Recommendation:** Store as raw string in `Constraints` field. Full ClassAd parsing is complex and unnecessary for migration scenarios. The raw expression can be passed through to downstream systems.

### 5. Detection Registration Timing

**What we know:** The centralized `DetectScheduler()` function needs to include HTCondor and LoadLeveler for auto-detection to work.

**What's unclear:** Should detection registration happen in this phase or be deferred?

**Recommendation:** Register in this phase. The parsers are not useful without detection support. Add registration to wherever other parsers are registered (likely in a central initialization or explicit registration call).

## Sources

### Primary (HIGH confidence)
- HTCondor Manual - Submit Description File Commands
- HTCondor ClassAd Language Reference
- IBM LoadLeveler Documentation (via web archives)

### Secondary (MEDIUM confidence)
- Ubuntu manpages for condor_submit
- Research channel HTCondor documentation
- Academic papers on LoadLeveler usage

### Tertiary (LOW confidence)
- Web search results for LoadLeveler directive syntax (incomplete documentation available)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - Following existing parser patterns in `pkg/hpcparser/schedulers/`
- Architecture: HIGH - Parser interface and Registry well-defined
- HTCondor syntax: HIGH - Good documentation available
- LoadLeveler syntax: MEDIUM - Limited documentation (IBM withdrew 2016)
- Pitfalls: HIGH - Key differences from directive-based parsers identified

**Research date:** 2026-02-28
**Valid until:** 30 days (stable patterns, HTCondor actively maintained)
