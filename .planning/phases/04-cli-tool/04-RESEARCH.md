# Phase 4: CLI Tool - Research

**Researched:** 2026-03-02
**Domain:** Go CLI development with spf13/cobra, JSON/YAML output formatting, stdin handling
**Confidence:** HIGH

## Summary

This phase builds the `hpcparser` CLI tool that exposes the parser library functionality through a command-line interface. The CLI will support three subcommands (`parse`, `validate`, `detect`) with JSON/YAML output, stdin input, and standard Unix conventions.

The project already uses spf13/cobra v1.10.1 for the `quantum` CLI (see `/cmd/quantum/main.go`), establishing a clear pattern to follow. The parser infrastructure is complete with a Registry pattern, Parser interface, and detection system in `/pkg/hpcparser/`.

**Primary recommendation:** Create a new `cmd/hpcparser/` directory following the existing Cobra patterns from `cmd/quantum/`, using the `schedulers.NewDefaultRegistry()` for parser access and `encoding/json` + `gopkg.in/yaml.v3` for output formatting (both already in go.mod).

## Standard Stack

The established libraries/tools for this domain:

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| spf13/cobra | v1.10.1 | CLI framework | Already in project; industry standard for Go CLIs (kubectl, docker, gh, hugo) |
| encoding/json | stdlib | JSON serialization | Standard library; already used in JobSpec tags |
| gopkg.in/yaml.v3 | v3.0.1 | YAML serialization | Already in go.mod; JobSpec has yaml tags |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| spf13/pflag | v1.0.10 | POSIX/GNU-style flag parsing | Automatic with cobra; used for --format, --strict, etc. |
| io.Reader | stdlib | Input abstraction | For stdin and file reading via parser interface |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| cobra | urfave/cli | Cobra already in project and more widely adopted |
| yaml.v3 | yaml.v2 | v3 is current; already in go.mod |
| custom output | text/tabwriter | Not needed; no table output in this phase |

**Installation:**
```bash
# Already installed - no new dependencies needed
go mod tidy
```

## Architecture Patterns

### Recommended Project Structure
```
cmd/
├── hpcparser/           # NEW - CLI entry point
│   ├── main.go          # Root command setup
│   ├── parse.go         # parse subcommand
│   ├── validate.go      # validate subcommand
│   └── detect.go        # detect subcommand
pkg/
├── hpcparser/           # Existing parser library
│   ├── parser/          # Registry, interface, detection
│   ├── schedulers/      # All 6 parser implementations
│   ├── ir/              # JobSpec types
│   └── errors/          # Error types
```

### Pattern 1: Cobra Command Structure (Follow Existing Pattern)
**What:** Each subcommand in its own file with init() registering to rootCmd
**When to use:** Always - matches existing `cmd/quantum/` pattern
**Example:**
```go
// Source: Based on cmd/quantum/cancel.go, cmd/quantum/queue.go
package main

import (
    "github.com/spf13/cobra"
)

var parseCmd = &cobra.Command{
    Use:   "parse <script>",
    Short: "Parse an HPC script and output JobSpec as JSON/YAML",
    Long: `Parse an HPC job script and output the JobSpec.

Supports automatic scheduler detection or explicit scheduler hint.
Output can be formatted as JSON (default) or YAML.

Examples:
  hpcparser parse job.sh
  hpcparser parse job.sh --format yaml
  hpcparser parse job.sh --scheduler slurm
  cat job.sh | hpcparser parse`,
    Args: cobra.MaximumNArgs(1),
    RunE: runParse,
}

var (
    parseFormat    string
    parseScheduler string
    parseStrict    bool
)

func init() {
    parseCmd.Flags().StringVarP(&parseFormat, "format", "f", "json", "Output format (json|yaml)")
    parseCmd.Flags().StringVar(&parseScheduler, "scheduler", "", "Scheduler hint (bypasses detection)")
    parseCmd.Flags().BoolVarP(&parseStrict, "strict", "s", false, "Fail on missing required fields")

    rootCmd.AddCommand(parseCmd)
}
```

### Pattern 2: Stdin/File Input Handling
**What:** Accept input from positional argument or stdin for pipe support
**When to use:** All commands that process file input
**Example:**
```go
// Source: Standard Go pattern for CLI tools
func runParse(cmd *cobra.Command, args []string) error {
    var reader io.Reader

    if len(args) > 0 {
        // Read from file argument
        file, err := os.Open(args[0])
        if err != nil {
            return fmt.Errorf("cannot open file: %w", err)
        }
        defer file.Close()
        reader = file
    } else {
        // Read from stdin
        stat, _ := os.Stdin.Stat()
        if (stat.Mode() & os.ModeCharDevice) != 0 {
            return fmt.Errorf("no input file specified and stdin is not piped")
        }
        reader = os.Stdin
    }

    // Use reader with parser...
}
```

### Pattern 3: JSON/YAML Output Formatting
**What:** Use struct tags for consistent serialization, format via flag
**When to use:** All commands that produce structured output
**Example:**
```go
// Source: Based on JobSpec tags in pkg/hpcparser/ir/types.go
func outputResult(spec *ir.JobSpec, format string) error {
    switch format {
    case "yaml":
        data, err := yaml.Marshal(spec)
        if err != nil {
            return err
        }
        fmt.Print(string(data))
    default: // json
        encoder := json.NewEncoder(os.Stdout)
        encoder.SetIndent("", "  ")
        if err := encoder.Encode(spec); err != nil {
            return err
        }
    }
    return nil
}
```

### Pattern 4: Exit Code Handling
**What:** Use os.Exit with standard codes, errors to stderr
**When to use:** All command execution paths
**Example:**
```go
// Source: Unix conventions (see research)
func main() {
    if err := rootCmd.Execute(); err != nil {
        // Distinguish error types for exit codes
        if isUsageError(err) {
            os.Exit(2) // Usage error
        }
        os.Exit(1) // General error
    }
    os.Exit(0) // Success
}
```

### Anti-Patterns to Avoid
- **Using fmt.Fprintf(os.Stdout, ...)** for errors - errors must go to stderr
- **Global parser registry** - create in main() and pass to commands
- **Color output** - plain text only per CONTEXT.md
- **Interactive prompts** - CLI is for scripts and pipelines
- **Custom --file flag** - input is positional argument

## Don't Hand-Roll

Problems that look simple but have existing solutions:

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Scheduler detection | Custom logic | `parser.DetectScheduler()` | Already implemented with confidence scoring |
| Parser registry | Manual map | `schedulers.NewDefaultRegistry()` | All 6 parsers pre-registered |
| JSON/YAML tags | Manual mapping | Struct tags on JobSpec | Already defined in ir/types.go |
| Validation errors | Custom error type | `hpcerrors.ValidationError` | Already defined in errors/errors.go |
| Strict mode | Custom validation | `parser.WithStrict()` option | Already implemented in parser/options.go |

**Key insight:** The parser library is complete and well-designed. The CLI is a thin wrapper that exposes existing functionality - do not reimplement parsing logic.

## Common Pitfalls

### Pitfall 1: Consuming io.Reader Multiple Times
**What goes wrong:** Detection reads content, then parsing fails because reader is exhausted
**Why it happens:** io.Reader is one-way; content is consumed on read
**How to avoid:** Read content once into buffer, create new readers for each operation
**Warning signs:** "unexpected EOF" or empty JobSpec after detection
```go
// Correct pattern:
content, err := io.ReadAll(reader)
// For detection:
detectReader := bytes.NewReader(content)
// For parsing:
parseReader := bytes.NewReader(content)
```

### Pitfall 2: Missing Stdin Check
**What goes wrong:** Command hangs when run without arguments (waiting for stdin)
**Why it happens:** os.Stdin blocks if no piped input and TTY attached
**How to avoid:** Check if stdin is a character device before reading
**Warning signs:** CLI hangs on `hpcparser parse` with no args
```go
stat, _ := os.Stdin.Stat()
if (stat.Mode() & os.ModeCharDevice) != 0 {
    // Not piped, require file argument
}
```

### Pitfall 3: YAML/JSON Field Ordering
**What goes wrong:** Output field order differs between JSON and YAML
**Why it happens:** Go maps have random iteration order; struct fields maintain definition order
**How to avoid:** Rely on struct definition order (already correct in ir/types.go); don't use maps for output
**Warning signs:** YAML output has different field order than JSON

### Pitfall 4: Exit Code Overwritten by Cobra
**What goes wrong:** os.Exit(1) in RunE doesn't propagate correctly
**Why it happens:** Cobra handles exit codes internally after RunE returns
**How to avoid:** Return error from RunE for code 1; use PersistentPreRun for validation that needs code 2
**Warning signs:** All errors exit with code 1 regardless of type

### Pitfall 5: Verbose Output Mixing with Structured Output
**What goes wrong:** Verbose messages break JSON/YAML parsing
**Why it happens:** Both go to stdout
**How to avoid:** Verbose output goes to stderr, not stdout; use fmt.Fprintln(os.Stderr, ...)
**Warning signs:** `hpcparser parse job.sh --verbose | jq .` fails

## Code Examples

Verified patterns from existing codebase:

### Registry Usage
```go
// Source: pkg/hpcparser/schedulers/register.go
import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"

func main() {
    // Create registry with all 6 parsers
    registry := schedulers.NewDefaultRegistry()

    // Parse with auto-detection
    jobspec, err := registry.ParseWithDetection(reader)

    // Or use specific parser
    parser, _ := registry.Get("slurm")
    jobspec, err := parser.Parse(reader)
}
```

### Detection Only
```go
// Source: pkg/hpcparser/parser/detection.go
import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"

func runDetect(cmd *cobra.Command, args []string) error {
    content, err := io.ReadAll(reader)
    if err != nil {
        return err
    }

    result := parser.DetectScheduler(string(content), registry)

    // Output detection result
    output := struct {
        Scheduler  string   `json:"scheduler" yaml:"scheduler"`
        Confidence float64  `json:"confidence" yaml:"confidence"`
        Reasons    []string `json:"reasons" yaml:"reasons"`
    }{
        Scheduler:  result.Scheduler,
        Confidence: result.Confidence,
        Reasons:    result.Reasons,
    }
    // ... format and output
}
```

### Validation (Dry-Run)
```go
// Source: pkg/hpcparser/parser/interface.go
func runValidate(cmd *cobra.Command, args []string) error {
    // Get parser (either specified or detected)
    p, err := getParser(registry, scheduler, reader)
    if err != nil {
        return err
    }

    // Validate returns []ValidationError, not JobSpec
    errors, err := p.Validate(reader)
    if err != nil {
        return err
    }

    if len(errors) == 0 {
        fmt.Fprintln(os.Stderr, "OK: valid")
        return nil
    }

    // Output validation errors
    for _, ve := range errors {
        fmt.Fprintf(os.Stderr, "line %d: %s: %s\n", ve.Line, ve.Field, ve.Message)
    }
    return fmt.Errorf("validation failed")
}
```

### Error Formatting
```go
// Source: pkg/hpcparser/errors/errors.go
// ParseError already has good formatting:
// "error: line 5: nodes: invalid value (abc)"

func formatError(err error) string {
    var pe *hpcerrors.ParseError
    if errors.As(err, &pe) {
        return fmt.Sprintf("parse error: %s", pe.Error())
    }
    return fmt.Sprintf("error: %s", err.Error())
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| flag package | spf13/pflag with cobra | Pre-project | POSIX/GNU flag support, subcommands |
| yaml.v2 | yaml.v3 | Pre-project | Better error messages, more consistent API |
| Global parser state | Explicit Registry | Phase 1 | No init() side effects, testable |
| Single error return | ValidationError slice | Phase 1 | Collect all issues, not just first |

**Deprecated/outdated:**
- flag package: Use spf13/pflag (via cobra)
- yaml.v1/v2: Use yaml.v3
- Global variables for parsers: Use Registry pattern

## Open Questions

1. **Binary name confirmation**
   - What we know: CONTEXT.md mentions `hpcparser` but also shows `hpc-parser` as alternative
   - What's unclear: Final binary name decision
   - Recommendation: Use `hpcparser` (no hyphen) for consistency with common Go CLI naming (kubectl, terragrunt)

2. **Output key ordering**
   - What we know: JSON uses struct field order; YAML uses yaml tag order
   - What's unclear: Should we enforce specific ordering for human readability?
   - Recommendation: Accept Go's default struct ordering; already logical in ir/types.go

3. **Version flag value**
   - What we know: `--version` flag required; existing quantum CLI uses `version = "0.1.0"`
   - What's unclear: Should hpcparser share version with quantum or have its own?
   - Recommendation: Use same version variable pattern; start at "0.1.0"

## Sources

### Primary (HIGH confidence)
- `/Users/lifeiscrazy/Documents/quantumhpc/cmd/quantum/main.go` - Existing Cobra CLI pattern
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/parser/interface.go` - Parser interface
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/parser/registry.go` - Registry implementation
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/parser/detection.go` - Detection logic
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/types.go` - JobSpec with json/yaml tags
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/errors/errors.go` - Error types
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/schedulers/register.go` - NewDefaultRegistry()
- `/Users/lifeiscrazy/Documents/quantumhpc/go.mod` - Dependency versions

### Secondary (MEDIUM confidence)
- [Cobra CLI best practices](https://github.com/spf13/cobra) - Standard patterns
- [go-yaml/yaml GitHub](https://github.com/go-yaml/yaml) - YAML library documentation
- [Unix exit codes conventions](https://man.openbsd.org/sysexits) - sysexits.h standard

### Tertiary (LOW confidence)
- WebSearch for Cobra patterns (verified against existing code)
- WebSearch for JSON/YAML formatting (verified against go.mod)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - All dependencies already in project, patterns established
- Architecture: HIGH - Existing cmd/quantum/ provides clear pattern to follow
- Pitfalls: HIGH - Common Go CLI issues, well-documented

**Research date:** 2026-03-02
**Valid until:** 2026-04-02 (30 days - stable libraries)
