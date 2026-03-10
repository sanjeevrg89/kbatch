# Technology Stack: v2.0 Parsing Intelligence & Production Readiness

**Project:** HPC Script Parser & Deployer
**Researched:** 2026-03-10
**Scope:** Stack ADDITIONS for v2.0 features only (constraint parsing, env resolution, script generation, partial parsing, source locations, coverage matrix)
**Overall Confidence:** HIGH (verified against existing codebase + official package docs)

---

## Decision Summary

| Feature Area | Recommendation | External Dependency? |
|---|---|---|
| Constraint expression parsing | `alecthomas/participle/v2` for Slurm/PBS/LSF constraint grammars | YES - new dependency |
| Source location tracking | Custom `SourceSpan` type on existing IR (Go stdlib `token.Position` pattern) | NO |
| Script generation (JobSpec to scripts) | `text/template` from Go stdlib | NO |
| Partial parsing / error recovery | Extend existing `errors.ErrorList` with recovery checkpoints | NO |
| Environment variable resolution | Custom resolver with `os.Expand`-style interface | NO |
| Coverage matrix | Build-time code generation with `go:generate` + reflection on directive tables | NO |

**Net new dependencies: 1** (`participle/v2`). Everything else uses stdlib or extends existing code.

---

## New Dependency: participle/v2

### Why This Is Needed

The existing parsers treat `--constraint`, `-l select=`, and `-R rusage[]` as opaque strings stored verbatim in `JobSpec.Constraints` or `Extensions`. v2.0 needs to actually parse these into structured ASTs because:

1. **Slurm constraints** use a full boolean algebra: `&` (AND), `|` (OR), `[]` (matching OR), `()` (grouping), `*N` (node counts). Example: `[(knl&snc4&flat)*4&haswell*1]`
2. **PBS select** uses colon-delimited chunk specifications: `select=2:ncpus=8:mpiprocs=8:mem=16gb+1:ncpus=4:mem=8gb`
3. **LSF rusage** uses bracket-delimited resource expressions: `rusage[mem=20:duration=10:decay=0]` with multi-phase support `mem=(50 10):duration=(10)`

These are real grammars, not regex-friendly patterns. A proper parser is required.

### Why participle/v2 Specifically

| Criterion | participle/v2 | Hand-written recursive descent | hashicorp/go-bexpr |
|---|---|---|---|
| Grammar definition | Go struct tags (idiomatic) | Manual code | Fixed grammar, not customizable |
| Position tracking | Built-in `Pos`/`EndPos` fields auto-populated | Must implement manually | No position tracking |
| Error messages | `lexer.Position`-aware errors with line:col | Must implement manually | Generic errors |
| Maintenance | MIT, 451 importers, actively maintained | All on us | Designed for filtering, not parsing |
| Learning curve | Low for Go devs (struct tag syntax) | Medium | Low but wrong abstraction |
| Custom lexers | StatefulLexer, SimpleRule, or custom | N/A | N/A |

**The key win:** participle gives us source location tracking for free. Every AST node gets `Pos lexer.Position` (filename, line, column, offset) and `EndPos lexer.Position` automatically. This directly feeds the source location tracking feature.

### Version and Installation

| Package | Version | Published | License |
|---|---|---|---|
| `github.com/alecthomas/participle/v2` | v2.1.4 | 2025-03-24 | MIT |

```bash
go get github.com/alecthomas/participle/v2@v2.1.4
```

**Confidence:** HIGH - verified via pkg.go.dev, active maintenance, 451 downstream importers.

### How It Integrates

participle does NOT replace the existing regex-based directive extraction. The architecture is layered:

```
Layer 1: Existing regex parsers (unchanged)
  - Extract #SBATCH/PBS/BSUB directives line-by-line
  - Produce raw key-value pairs

Layer 2: NEW constraint sub-parsers (participle-powered)
  - Only invoked for complex value fields (--constraint, -l select=, -R rusage[])
  - Parse the VALUE string into a structured AST
  - Attach source location relative to directive line

Layer 3: Existing IR (extended)
  - JobSpec.Constraints changes from string to *ConstraintExpr
  - New ConstraintExpr type holds the parsed AST with positions
```

This means zero breaking changes to existing parser flow. The constraint parsers are opt-in sub-parsers.

### Example: Slurm Constraint Grammar with participle

```go
package constraint

import (
    "github.com/alecthomas/participle/v2"
    "github.com/alecthomas/participle/v2/lexer"
)

// ConstraintExpr is the top-level constraint expression.
type ConstraintExpr struct {
    Pos    lexer.Position
    EndPos lexer.Position
    Or     []*AndExpr `parser:"@@ ( '|' @@ )*"`
}

// AndExpr represents AND-connected feature terms.
type AndExpr struct {
    Pos    lexer.Position
    Terms  []*Term `parser:"@@ ( '&' @@ )*"`
}

// Term is a single feature, optionally with a node count.
type Term struct {
    Pos      lexer.Position
    EndPos   lexer.Position
    Bracket  *BracketExpr `parser:"( '[' @@ ']'"`
    Paren    *ConstraintExpr `parser:"| '(' @@ ')'"`
    Feature  *string         `parser:"| @Ident )"`
    Count    *int            `parser:"( '*' @Int )?"`
}

// BracketExpr is a matching-OR expression: [feat1|feat2|feat3]
type BracketExpr struct {
    Pos    lexer.Position
    Terms  []*AndExpr `parser:"@@ ( '|' @@ )*"`
}

var constraintLexer = lexer.MustSimple([]lexer.SimpleRule{
    {Name: "Int", Pattern: `[0-9]+`},
    {Name: "Ident", Pattern: `[a-zA-Z_][a-zA-Z0-9_-]*`},
    {Name: "Punct", Pattern: `[&|*\[\]()]`},
    {Name: "WS", Pattern: `\s+`},
})

var constraintParser = participle.MustBuild[ConstraintExpr](
    participle.Lexer(constraintLexer),
    participle.Elide("WS"),
)
```

### Alternatives Considered and Rejected

| Alternative | Why Rejected |
|---|---|
| **hashicorp/go-bexpr** | Designed for filtering Go structs, not parsing custom constraint grammars. Fixed grammar cannot model Slurm's `[]`, `*N`, or PBS chunk syntax. |
| **google/cel-go** | Heavyweight (pulls in protobuf, gRPC deps). Designed for policy evaluation, massive overkill for constraint parsing. |
| **Knetic/govaluate** | Expression evaluator, not parser. Cannot produce AST with source locations. |
| **Hand-written recursive descent** | Viable but requires implementing position tracking, error recovery, and lexing from scratch for 3+ different grammars. participle gives all of this in struct tags. The maintenance burden does not justify the ~0 performance gain for constraint strings that are typically <100 characters. |
| **PEG parser (pointlander/peg)** | Code generation approach. Produces less idiomatic Go. No built-in position tracking on AST nodes. |

---

## No New Dependency: Source Location Tracking

### Design

Extend the existing `ir.Directive` type with character-level spans, following Go's `token.Position` pattern:

```go
// SourceSpan marks a range in source text.
type SourceSpan struct {
    Filename string // Source filename (empty for stdin)
    StartLine   int // 1-based line number
    StartCol    int // 1-based column (byte offset within line)
    EndLine     int // 1-based end line
    EndCol      int // 1-based end column
    StartOffset int // 0-based byte offset from start of file
    EndOffset   int // 0-based byte offset from start of file
}
```

**Why not use `go/token.Position` directly?** Because `go/token` is designed for Go source code with a global `FileSet` that manages position encoding. Our use case is simpler: we parse individual scripts, not packages. A plain struct is more appropriate and avoids importing `go/token` for a non-Go-parsing use case.

**Why not use participle's `lexer.Position`?** We DO use it inside the constraint sub-parsers. But the top-level directive tracking (which line is `#SBATCH --nodes=4` on?) happens in the existing regex-based layer, which should not depend on participle. `SourceSpan` is our own type that both layers can populate.

### Integration Points

| Existing Type | Change |
|---|---|
| `ir.Directive` | Add `Span SourceSpan` field |
| `errors.ParseError` | Add `Span SourceSpan` field (currently has only `Line int`) |
| `errors.ValidationError` | Add `Span SourceSpan` field |
| `ir.JobSpec` | Add `SourceFile string` field for provenance |

The existing `Line int` fields remain for backward compatibility. `Span` is the richer replacement.

---

## No New Dependency: Script Generation

### Design

Use Go's `text/template` stdlib for generating scheduler scripts from `JobSpec`. This is the reverse direction of parsing.

**Why text/template and not a code generation library?**

| Approach | Verdict |
|---|---|
| `text/template` | Correct choice. HPC scripts are plain text with simple substitution patterns. Templates are readable, testable, and maintainable. |
| `dave/jennifer` | Wrong abstraction. jennifer generates Go code, not shell scripts. |
| String concatenation / `fmt.Sprintf` | Fragile for multi-line scripts. Hard to maintain indentation and conditionals. |
| `bytes.Buffer` with manual writes | Works but reinvents templating poorly. |

### Template Architecture

```go
// Generator produces scheduler scripts from JobSpec.
type Generator interface {
    Generate(spec *ir.JobSpec) (string, error)
    SchedulerName() string
}

// Each scheduler provides templates:
// pkg/hpcparser/schedulers/slurm/templates/job.sh.tmpl
// pkg/hpcparser/schedulers/pbs/templates/job.sh.tmpl
// pkg/hpcparser/schedulers/lsf/templates/job.sh.tmpl
```

Templates are embedded using `//go:embed` (Go 1.16+, already available). No filesystem dependency at runtime.

```go
//go:embed templates/*.tmpl
var templateFS embed.FS
```

**Round-trip fidelity:** The existing `ir.Directive` slice with `Raw` field preservation enables reconstructing scripts that closely match the original. The generator should prefer round-tripping from `Directives` when available, falling back to template generation from `JobSpec` fields when creating new scripts.

---

## No New Dependency: Partial Parsing / Error Recovery

### Design

The existing `errors.ErrorList` already accumulates errors and supports `HasErrors()` / `OnlyWarnings()`. Extend this pattern, do not replace it.

**New additions to existing error infrastructure:**

```go
// RecoveryPoint marks where the parser resumed after an error.
type RecoveryPoint struct {
    Line    int    // Line where parsing resumed
    Context string // What we skipped (e.g., "malformed directive")
}

// ParseResult wraps a partial JobSpec with accumulated diagnostics.
type ParseResult struct {
    Spec       *ir.JobSpec       // Partial result (always non-nil)
    Errors     ErrorList         // All errors encountered
    Warnings   ErrorList         // All warnings
    Recovered  []RecoveryPoint   // Where we recovered from errors
    Complete   bool              // True if no errors prevented full parsing
}
```

**Why not use participle's error recovery?** participle only parses constraint sub-expressions, not the full script. The line-by-line directive extraction in the existing parsers is already naturally error-recovering (it processes each line independently). The enhancement is to formalize the partial result and make it always available, rather than returning `nil, error` on first fatal error.

### Key Pattern Change

Current: `Parse(r io.Reader) (*ir.JobSpec, error)` -- returns nil spec on error.
New: `ParseWithDiagnostics(r io.Reader) (*ParseResult, error)` -- always returns partial spec.

The existing `Parse()` signature is preserved for backward compatibility. `ParseWithDiagnostics()` is additive.

---

## No New Dependency: Environment Variable Resolution

### Design

Environment variable resolution needs to handle scheduler-specific variables like `$SLURM_NTASKS`, `$PBS_NODEFILE`, `$LSF_HOSTS`. These are not real environment variables at parse time -- they are symbolic references that resolve at job execution time.

```go
// EnvResolver resolves environment variable references in script bodies.
type EnvResolver interface {
    // Resolve returns the resolved value, or the original reference if unknown.
    Resolve(varName string) (value string, known bool)
}

// StaticResolver resolves from a provided map (for testing, simulation).
type StaticResolver struct {
    Vars map[string]string
}

// SchedulerResolver knows about scheduler-specific variables and their semantics.
type SchedulerResolver struct {
    Scheduler string
    JobSpec   *ir.JobSpec // Used to derive values like SLURM_NTASKS from Resources
}
```

**Why not use `os.ExpandEnv`?** Because these variables do not exist in the current process environment. We need a custom resolver that can:
1. Map scheduler variables to JobSpec fields (e.g., `$SLURM_NTASKS` -> `spec.Resources.TasksPerNode * spec.Resources.NodeCount`)
2. Flag unresolvable variables as warnings rather than silently leaving them
3. Support dry-run/simulation mode where values are symbolic

**Implementation uses `os.Expand()` with custom mapping function** -- this is the stdlib pattern for custom variable expansion without depending on actual environment.

---

## No New Dependency: Coverage Matrix

### Design

The coverage matrix tracks which directives each parser handles. This is metadata derived from the existing `DirectiveMapping` tables (like `slurmDirectives` in `slurm/types.go`).

```go
// Coverage represents what a parser supports.
type Coverage struct {
    Scheduler      string
    TotalKnown     int              // Total directives this scheduler has
    Implemented    int              // How many we parse
    Directives     []DirectiveInfo  // Per-directive detail
}

type DirectiveInfo struct {
    Name        string // e.g., "--nodes", "-N"
    Implemented bool
    Category    string // "resources", "io", "scheduling", "advanced"
    Notes       string
}
```

**Build-time generation:** Use `go:generate` to produce coverage reports from the directive mapping tables. No runtime reflection needed. The generator reads the `*Directives` slices from each scheduler package and produces a JSON/Markdown coverage matrix.

---

## Complete Dependency Table (v2.0 Additions)

| Dependency | Version | Type | Size Impact | Purpose |
|---|---|---|---|---|
| `github.com/alecthomas/participle/v2` | v2.1.4 | Direct, new | ~2MB compiled | Constraint expression parsing with source locations |

**Transitive dependencies of participle/v2:** 0 (zero external dependencies -- participle depends only on Go stdlib). This is a major advantage over alternatives like cel-go which would pull in protobuf, gRPC, etc.

---

## What NOT to Add

| Library | Why Considered | Why Rejected |
|---|---|---|
| `google/cel-go` | Powerful expression language | 30+ transitive deps including protobuf/gRPC. Constraint parsing is 5% of our work; cel-go would be 80% of our dependency tree. |
| `hashicorp/go-bexpr` | Boolean expression evaluation | Cannot model Slurm bracket syntax, PBS chunk syntax, or LSF rusage syntax. Wrong abstraction level. |
| `antlr4-go/antlr` | Full parser generator | Heavyweight runtime, code generation step, not idiomatic Go. Overkill for ~3 small grammars. |
| `dave/jennifer` | Go code generation | We generate shell scripts, not Go code. `text/template` is the right tool. |
| `mvdan.cc/sh` | Shell script parser | Parses bash syntax, not HPC directives. We parse comments (#SBATCH), not shell commands. Useful only if we need to analyze script bodies for env var references, but `os.Expand` with custom func handles that. |
| Any YAML library (new) | Template rendering | Already have `gopkg.in/yaml.v3` in go.mod for output. No additional YAML dependency needed. |

---

## Integration with Existing Stack

### No Changes Required

| Existing Component | Status |
|---|---|
| Go 1.25+ | Compatible, no changes |
| testify v1.11 | Compatible, continue using for tests |
| cobra v1.10 | Compatible, add new CLI subcommands |
| zap v1.27 | Compatible, use for parser logging |
| golang.org/x/sync | Compatible, used for concurrent parsing |
| goreleaser | Compatible, no changes to build |
| Python SDK (subprocess) | Compatible, extend JSON schema for new fields |

### Changes to Existing Packages

| Package | Change Type | Description |
|---|---|---|
| `pkg/hpcparser/ir` | Extend | Add `SourceSpan`, `ConstraintExpr` types. Extend `Directive` and `JobSpec`. |
| `pkg/hpcparser/errors` | Extend | Add `RecoveryPoint`, `ParseResult`. Extend `ParseError` with `Span`. |
| `pkg/hpcparser/parser` | Extend | Add `Generator` interface, `ParseWithDiagnostics` method to `Parser` interface. |
| `pkg/hpcparser/schedulers/*` | Extend | Add constraint sub-parsers, template files, coverage tables per scheduler. |
| `sdk/hpcparser` (Python) | Extend | Update Pydantic models for new IR fields. |

### New Packages

| Package | Purpose |
|---|---|
| `pkg/hpcparser/constraint` | Shared constraint AST types used by all scheduler constraint parsers |
| `pkg/hpcparser/constraint/slurm` | Slurm `--constraint` grammar (participle) |
| `pkg/hpcparser/constraint/pbs` | PBS `-l select=` grammar (participle) |
| `pkg/hpcparser/constraint/lsf` | LSF `-R rusage[]` grammar (participle) |
| `pkg/hpcparser/generate` | Script generation (JobSpec -> scheduler scripts) |
| `pkg/hpcparser/envresolve` | Environment variable resolution |
| `pkg/hpcparser/coverage` | Coverage matrix generation and reporting |

---

## Version Compatibility Matrix

| Component | Minimum Version | Tested With | Notes |
|---|---|---|---|
| Go | 1.25.0 | 1.25.0 | Current go.mod requirement |
| participle/v2 | v2.1.4 | v2.1.4 | Latest as of 2025-03-24. Requires Go 1.18+ (generics). |
| testify | v1.11.1 | v1.11.1 | Existing, unchanged |
| cobra | v1.10.1 | v1.10.1 | Existing, unchanged |

---

## Performance Considerations

**Constraint parsing is not on the hot path.** A typical HPC script has 0-1 constraint directives. The constraint parser is invoked per-directive, not per-line. Even a 1ms parse time for a constraint expression is negligible compared to the I/O cost of reading the script file.

**Template-based generation is fast.** `text/template` compiles templates once (at init time via `template.Must`) and executes in microseconds. Embedding templates with `//go:embed` avoids filesystem reads.

**Source location tracking has near-zero cost.** Storing `SourceSpan` structs adds ~48 bytes per directive. A script with 20 directives adds <1KB of memory overhead.

---

## Sources

- [participle/v2 on pkg.go.dev](https://pkg.go.dev/github.com/alecthomas/participle/v2) - v2.1.4, published 2025-03-24, MIT license (HIGH confidence)
- [participle GitHub](https://github.com/alecthomas/participle) - 451 importers, active maintenance (HIGH confidence)
- [Go token.Position pattern](https://go.dev/src/go/token/position.go) - stdlib source location design (HIGH confidence)
- [Slurm sbatch constraint syntax](https://slurm.schedmd.com/sbatch.html) - official SchedMD docs (HIGH confidence)
- [Slurm extra constraints](https://slurm.schedmd.com/extra_constraints.html) - official SchedMD docs (HIGH confidence)
- [PBS Pro select syntax](https://2021.help.altair.com/2021.1.2/PBS%20Professional/PBSUserGuide2021.1.2.pdf) - Altair official (MEDIUM confidence - 2021 version)
- [LSF rusage syntax](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=o-r) - IBM official docs (HIGH confidence)
- [Go text/template](https://pkg.go.dev/text/template) - stdlib (HIGH confidence)
- Existing codebase analysis: `pkg/hpcparser/` (HIGH confidence - direct source)

---

*Stack research for: v2.0 Parsing Intelligence & Production Readiness*
*Researched: 2026-03-10*
