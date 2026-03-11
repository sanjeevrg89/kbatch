# Phase 17: Resource Constraint Parsing - Research

**Researched:** 2026-03-11
**Domain:** HPC constraint expression parsing (Slurm boolean constraints, PBS heterogeneous chunks, LSF resource requirements)
**Confidence:** HIGH

## Summary

This phase adds structured AST parsing for three distinct constraint expression languages embedded within HPC job scripts. Currently, all three schedulers store constraint strings as opaque `string` fields in the IR (`JobSpec.Constraints` for Slurm/LSF, flat `select=` parsing for PBS). The goal is to parse these into typed AST structures while maintaining backward compatibility through `omitempty` JSON tags and flat feature extraction.

The decided dependency is `alecthomas/participle/v2` (latest: v2.1.4) for the Slurm boolean constraint grammar. PBS chunk parsing and LSF `-R` string parsing are simpler bracket-delimited formats that can use either participle or hand-written tokenizers -- research recommends participle for Slurm (genuine recursive grammar) and hand-written parsers for PBS chunks and LSF `-R` sections (simpler, more predictable formats with no recursion).

**Primary recommendation:** Define all new IR types in `pkg/hpcparser/ir/` with `omitempty` JSON tags. Use participle for the Slurm `--constraint` expression grammar. Use hand-written parsers for PBS `select=` chunk splitting and LSF `-R` section extraction, as these are primarily structural (split on `+`, extract `section[contents]`) rather than recursive.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `alecthomas/participle/v2` | v2.1.4 | Parser generator for Slurm constraint grammar | Decided dependency; struct-tag-driven grammars map naturally to AST types; LL(k) parser sufficient for constraint expressions |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `participle/v2/lexer` | (same) | Custom lexer for constraint tokens | Slurm constraint tokenization needs custom tokens (`&`, `|`, `*`, `(`, `)`, `[`, `]`, identifiers) |
| Standard library only | - | PBS chunk parser, LSF `-R` parser | These formats split on `+` and `section[...]` patterns; no recursion needed |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| participle for all three | Hand-written for PBS/LSF | PBS/LSF formats are flat enough that participle adds complexity without benefit; hand-written is more predictable for `split("+")` and bracket extraction |
| participle for Slurm | Hand-written recursive descent | Possible but more code, harder to maintain; participle grammar-as-struct-tags is more readable for boolean expressions with precedence |

**Installation:**
```bash
go get github.com/alecthomas/participle/v2@v2.1.4
```

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/ir/
    types.go              # Extended with ConstraintExpr, Chunk, ResourceRequirement
    constraint.go         # NEW: ConstraintExpr AST types (And, Or, Feature, etc.)
    chunk.go              # NEW: PBS Chunk type
    resource_requirement.go # NEW: LSF ResourceRequirement type
pkg/hpcparser/constraint/
    slurm.go              # NEW: Slurm constraint parser (participle grammar)
    slurm_test.go         # NEW: Tests
    pbs.go                # NEW: PBS chunk parser
    pbs_test.go           # NEW: Tests
    lsf.go                # NEW: LSF -R parser
    lsf_test.go           # NEW: Tests
pkg/hpcparser/schedulers/slurm/
    parser.go             # Modified: call constraint parser when --constraint seen
pkg/hpcparser/schedulers/pbs/
    parser.go             # Modified: call chunk parser for select= with +
pkg/hpcparser/schedulers/lsf/
    parser.go             # Modified: call -R parser for structured extraction
sdk/hpcparser/src/hpcparser/
    models.py             # Extended: new Pydantic models for constraint types
```

### Pattern 1: Separation of IR Types from Parser Logic
**What:** Define all new AST node types in `pkg/hpcparser/ir/` (they are part of the intermediate representation), but put the parsing logic in a separate `pkg/hpcparser/constraint/` package.
**When to use:** Always. The IR types are consumed by converters, SDK, and JSON serialization. The parser logic is only used during parsing.
**Why:** Avoids circular dependencies. Scheduler parsers import both `ir` and `constraint`. The `constraint` package imports only `ir`.

### Pattern 2: Participle Grammar-as-Struct for Slurm Constraints
**What:** Define the Slurm constraint grammar using participle struct tags on the IR AST types themselves (or on internal parse types that convert to IR types).
**When to use:** For the Slurm `--constraint` boolean expression grammar.
**Example:**
```go
// Internal parse types (in constraint package, convert to ir.ConstraintExpr)
type slurmConstraint struct {
    Or []*slurmAndExpr `@@ ("|" @@)*`
}

type slurmAndExpr struct {
    Terms []*slurmTerm `@@ ("&" @@)*`
}

type slurmTerm struct {
    Feature   *slurmFeature   `  @@`
    Group     *slurmConstraint `| "(" @@ ")"`
    MatchingOr *slurmMatchOr  `| @@`
}

type slurmFeature struct {
    Name  string `@Ident`
    Count *int   `("*" @Int)?`
}

type slurmMatchOr struct {
    Terms []*slurmAndExpr `"[" @@ ("|" @@)* "]"`
}
```

### Pattern 3: Flat Backward-Compatible Feature List
**What:** When the constraint is a simple AND-only expression (no OR, no grouping), extract a flat `[]string` feature list for backward compatibility.
**When to use:** For CONS-02. The existing `Constraints` string field stays populated. The new `ConstraintExpr` field provides the AST. A helper method `FlatFeatures()` extracts simple features.
**Example:**
```go
// On ir.ConstraintExpr or on JobSpec
func (c *ConstraintExpr) FlatFeatures() ([]string, bool) {
    // Returns (features, true) if expression is simple AND-only
    // Returns (nil, false) if expression has OR/grouping/matching-OR
}
```

### Pattern 4: Hand-Written PBS Chunk Splitter
**What:** Split PBS `select=` on `+` delimiter, parse each chunk's `count:key=value:key=value` format.
**When to use:** For CONS-04 through CONS-06.
**Example:**
```go
// "6:ncpus=2:mem=4gb+3:ncpus=8:mem=4gb" -> []ir.Chunk
func ParsePBSChunks(selectValue string) ([]ir.Chunk, error) {
    chunkStrs := strings.Split(selectValue, "+")
    // For each chunk: split on ":", first element is count, rest are key=value pairs
}
```

### Pattern 5: LSF Section Extraction with Bracket Matching
**What:** Parse LSF `-R` strings by extracting `section[contents]` pairs. The select[] contents may need sub-parsing for boolean expressions.
**When to use:** For CONS-07 through CONS-10.
**Example:**
```go
// "select[mem>4000] rusage[mem=4000:duration=1] span[hosts=1]"
func ParseLSFResourceReq(rValue string) (*ir.ResourceRequirement, error) {
    // Find each "section[...]" pattern, extract section name and contents
    // Parse rusage contents: "key=value:key=value" with optional duration/decay
}
```

### Anti-Patterns to Avoid
- **Modifying the Parser interface:** Prior decisions say new capabilities use new interfaces, not Parser modifications. The constraint parsing should be called internally from each scheduler's `ParseDetailed` method, not exposed as a new interface method.
- **Putting parse logic in IR types:** IR types should be pure data. Parse functions live in `constraint/` package.
- **Breaking existing JSON output:** All new fields MUST use `omitempty` so existing consumers that don't know about `constraint_expr` or `chunks` continue to work.
- **Using participle for PBS/LSF:** These are not recursive grammars. Participle adds lexer/parser overhead for what is essentially `strings.Split()` with bracket matching.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Slurm boolean constraint parsing | Manual recursive descent | `participle/v2` grammar | Operator precedence, parenthesized grouping, and matching-OR brackets create a genuinely recursive grammar; participle handles this cleanly with struct tags |
| JSON serialization of AST | Custom marshalers | Standard `encoding/json` with `omitempty` tags | Go's built-in JSON marshaling handles the AST node types naturally; pointer fields + omitempty handles optional nodes |

**Key insight:** The PBS and LSF formats are NOT recursive grammars. They are structured key-value formats with specific delimiters. A parser generator is overkill for these. Use `strings.Split()` + bracket matching.

## Common Pitfalls

### Pitfall 1: Slurm Left-to-Right Precedence Without Grouping
**What goes wrong:** Implementing standard boolean precedence (AND before OR) when Slurm actually parses left-to-right without implicit precedence.
**Why it happens:** Most programmers assume `&` binds tighter than `|` (like in C/Go). Slurm documentation explicitly states: "Without parentheses, node features are parsed strictly from left to right."
**How to avoid:** The participle grammar must treat `&` and `|` at the same precedence level (left-to-right chaining), OR use a flat list of `(term, operator)` pairs. Only `()` creates explicit grouping.
**Warning signs:** Test `"foo&bar|baz"` -- if it produces `foo & (bar | baz)` instead of `(foo & bar) | baz`, precedence is wrong.

### Pitfall 2: PBS select Can Only Appear Once
**What goes wrong:** Handling multiple `#PBS -l select=...` lines by overwriting instead of erroring.
**Why it happens:** PBS allows only one `select=` directive. Multiple `-l` lines with other resources are fine, but two `select=` is an error.
**How to avoid:** Track whether `select=` has been seen; emit a diagnostic if it appears twice.
**Warning signs:** Test with two `#PBS -l select=` lines in the same script.

### Pitfall 3: LSF Multiple -R Flags Need Merging
**What goes wrong:** Only keeping the last `-R` value, losing earlier sections.
**Why it happens:** LSF allows multiple `#BSUB -R` lines. The current parser stores `-R` as a simple string to `Constraints`, overwriting on each occurrence.
**How to avoid:** Accumulate all `-R` values, then merge sections. LSF merges select with `&&`, and other sections are combined.
**Warning signs:** Test with `#BSUB -R "select[mem>4000]"` followed by `#BSUB -R "span[hosts=1]"`. Both should appear in the final ResourceRequirement.

### Pitfall 4: Slurm Matching OR Brackets vs. PBS/LSF Brackets
**What goes wrong:** Confusing Slurm `[...]` (matching OR) with PBS `select=` or LSF `section[...]` syntax.
**Why it happens:** All three use square brackets but with completely different semantics. In Slurm, `[rack1|rack2]` means "one choice for all nodes." In LSF, `select[...]` is a section delimiter. In PBS, brackets don't appear in resource specs.
**How to avoid:** Each constraint parser is completely independent. No shared "bracket parser."

### Pitfall 5: Omitempty Nil vs. Empty Slice
**What goes wrong:** JSON serialization emitting `"chunks": []` instead of omitting the field entirely.
**Why it happens:** Go's `omitempty` for slices only omits `nil`, not empty slices (`[]`).
**How to avoid:** Use pointer types (`*ConstraintExpr`) or ensure slices are nil (not `make([]Chunk, 0)`) when unpopulated. For the new IR fields: use pointer to struct for `ConstraintExpr` and `ResourceRequirement`, use `[]Chunk` (nil by default).
**Warning signs:** JSON output includes `"constraint_expr": {}` or `"chunks": []` when those features are not used.

### Pitfall 6: Round-Trip Fidelity of Raw Expression String
**What goes wrong:** The AST serializes to a different string than the original, breaking CONS-03.
**Why it happens:** Whitespace normalization, operator reordering, or parenthesis insertion during serialization.
**How to avoid:** Store the original raw constraint string alongside the AST. Provide a `String()` method on the AST that re-serializes faithfully (preserving structure), AND keep the original in `JobSpec.Constraints`.

## Code Examples

### Slurm Constraint AST IR Types
```go
// Source: Custom design based on Slurm constraint syntax documentation
// File: pkg/hpcparser/ir/constraint.go

// ConstraintOp represents a boolean operator in a constraint expression.
type ConstraintOp string

const (
    ConstraintAnd       ConstraintOp = "&"
    ConstraintOr        ConstraintOp = "|"
    ConstraintMatchOr   ConstraintOp = "match_or"  // [...|...]
)

// ConstraintExpr represents a parsed Slurm --constraint expression as a tree.
type ConstraintExpr struct {
    // Op is the operator for this node (empty for leaf/feature nodes).
    Op       ConstraintOp     `json:"op,omitempty"`
    // Feature is the feature name for leaf nodes.
    Feature  string           `json:"feature,omitempty"`
    // Count is the node count multiplier (e.g., *4). Zero means not specified.
    Count    int              `json:"count,omitempty"`
    // Children are sub-expressions for And/Or/MatchOr nodes.
    Children []*ConstraintExpr `json:"children,omitempty"`
    // Raw is the original expression string for round-trip fidelity.
    Raw      string           `json:"raw,omitempty"`
}
```

### PBS Chunk IR Type
```go
// Source: PBS Pro documentation for select= heterogeneous chunks
// File: pkg/hpcparser/ir/chunk.go

// Chunk represents a single PBS resource chunk from a select= specification.
// A heterogeneous job has multiple chunks separated by '+'.
type Chunk struct {
    // Count is the number of instances of this chunk (the leading integer).
    Count     int               `json:"count,omitempty"`
    // NCpus is the number of CPUs per chunk.
    NCpus     int               `json:"ncpus,omitempty"`
    // Mem is the memory per chunk (e.g., "4gb").
    Mem       string            `json:"mem,omitempty"`
    // NGpus is the number of GPUs per chunk.
    NGpus     int               `json:"ngpus,omitempty"`
    // MpiProcs is the number of MPI processes per chunk.
    MpiProcs  int               `json:"mpiprocs,omitempty"`
    // Custom holds any site-specific resource keys (pass-through).
    Custom    map[string]string `json:"custom,omitempty"`
}

// PlacementType represents PBS -l place= options.
type PlacementType string

const (
    PlacementPack    PlacementType = "pack"
    PlacementScatter PlacementType = "scatter"
    PlacementFree    PlacementType = "free"
    PlacementExcl    PlacementType = "excl"
)

// Placement represents a parsed PBS -l place= directive.
type Placement struct {
    // Arrangement is the primary placement (pack, scatter, free).
    Arrangement PlacementType `json:"arrangement,omitempty"`
    // Sharing is the sharing modifier (excl, shared, default).
    Sharing     string        `json:"sharing,omitempty"`
    // GroupBy is the group= value (e.g., "host", "switch").
    GroupBy     string        `json:"group_by,omitempty"`
}
```

### LSF ResourceRequirement IR Type
```go
// Source: IBM LSF documentation for -R resource requirement strings
// File: pkg/hpcparser/ir/resource_requirement.go

// ResourceRequirement represents a parsed LSF -R resource requirement string.
type ResourceRequirement struct {
    // Select is the host selection expression (e.g., "mem>4000 && type==any").
    Select  string             `json:"select,omitempty"`
    // Order is the host ordering expression (e.g., "r15s:pg").
    Order   string             `json:"order,omitempty"`
    // Rusage holds resource usage specifications.
    Rusage  []RusageEntry      `json:"rusage,omitempty"`
    // Span is the job spanning specification (e.g., "hosts=1").
    Span    string             `json:"span,omitempty"`
    // Same is the same-type requirement.
    Same    string             `json:"same,omitempty"`
    // Raw is the complete original -R string(s) for round-trip fidelity.
    Raw     string             `json:"raw,omitempty"`
}

// RusageEntry represents a single resource usage specification within rusage[].
type RusageEntry struct {
    // Resource is the resource name (e.g., "mem", "tmp").
    Resource string `json:"resource,omitempty"`
    // Value is the requested amount (e.g., "4000").
    Value    string `json:"value,omitempty"`
    // Duration is the usage duration in minutes (0 = job lifetime).
    Duration int    `json:"duration,omitempty"`
    // Decay indicates whether the usage decays over time (0 or 1).
    Decay    int    `json:"decay,omitempty"`
}
```

### Participle Grammar for Slurm Constraints
```go
// Source: Based on participle v2 grammar patterns + Slurm --constraint docs
// File: pkg/hpcparser/constraint/slurm.go

import (
    "github.com/alecthomas/participle/v2"
    "github.com/alecthomas/participle/v2/lexer"
)

// Custom lexer for Slurm constraint tokens
var constraintLexer = lexer.MustSimple([]lexer.SimpleRule{
    {Name: "Ident", Pattern: `[a-zA-Z_][a-zA-Z0-9_-]*`},
    {Name: "Int", Pattern: `[0-9]+`},
    {Name: "And", Pattern: `&`},
    {Name: "Or", Pattern: `\|`},
    {Name: "Star", Pattern: `\*`},
    {Name: "LParen", Pattern: `\(`},
    {Name: "RParen", Pattern: `\)`},
    {Name: "LBracket", Pattern: `\[`},
    {Name: "RBracket", Pattern: `\]`},
    {Name: "Whitespace", Pattern: `\s+`},
})

// Parse types (internal, converted to ir.ConstraintExpr after parsing)
type constraintExpr struct {
    Terms []*constraintTerm `@@ (( "|" | "&" ) @@)*`
    // Note: operators captured separately for left-to-right precedence
}

// ParseSlurmConstraint parses a Slurm --constraint expression into an AST.
func ParseSlurmConstraint(expr string) (*ir.ConstraintExpr, error) {
    parser := participle.MustBuild[constraintExpr](
        participle.Lexer(constraintLexer),
        participle.Elide("Whitespace"),
    )
    parsed, err := parser.ParseString("", expr)
    if err != nil {
        return nil, err
    }
    return convertToIR(parsed), nil
}
```

### PBS Chunk Parser
```go
// Source: PBS Pro select= documentation
// File: pkg/hpcparser/constraint/pbs.go

// ParsePBSChunks parses a PBS select= value into structured chunks.
// Example: "6:ncpus=2:mem=4gb+3:ncpus=8:mem=4gb" -> []ir.Chunk
func ParsePBSChunks(selectValue string) ([]ir.Chunk, error) {
    chunkStrs := strings.Split(selectValue, "+")
    chunks := make([]ir.Chunk, 0, len(chunkStrs))
    for _, cs := range chunkStrs {
        chunk, err := parseSingleChunk(strings.TrimSpace(cs))
        if err != nil {
            return chunks, err // return partial results
        }
        chunks = append(chunks, chunk)
    }
    return chunks, nil
}
```

### Integration into Scheduler Parsers
```go
// In slurm/parser.go, within applyMappingDetailed:
case "Constraints":
    spec.Constraints = value // backward compat: keep raw string
    if ast, err := constraint.ParseSlurmConstraint(value); err == nil {
        spec.ConstraintExpr = ast
    } else {
        result.AddDiagnostic(ir.ParseDiagnostic{
            Severity: ir.SeverityWarning,
            Location: loc,
            Field:    "ConstraintExpr",
            RawValue: value,
            Message:  fmt.Sprintf("constraint expression parse failed: %v", err),
        })
    }
    result.RecordSuccess("Constraints", loc)
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `Constraints string` (opaque) | `ConstraintExpr *ConstraintExpr` (structured AST) | This phase | Enables tooling to understand, validate, and transform constraint expressions |
| PBS `select=` -> flat Resources | `Chunks []Chunk` (per-chunk resources) | This phase | Correctly represents heterogeneous PBS jobs instead of losing chunk boundaries |
| LSF `-R` -> `Constraints string` | `ResourceReq *ResourceRequirement` (structured sections) | This phase | Enables understanding span, rusage, select independently |

**Deprecated/outdated:**
- The opaque `Constraints string` field is NOT deprecated -- it stays for backward compat. New structured fields are additive.
- Slurm XAND/XOR operators (23.11+) are explicitly out of scope per prior decisions.

## Open Questions

1. **Slurm left-to-right precedence grammar in participle**
   - What we know: Slurm parses constraints left-to-right with no implicit operator precedence. Participle naturally creates precedence hierarchies via nesting.
   - What's unclear: Whether to model this as a flat `(term, op, term, op, term)` list or as a binary tree with explicit left-to-right association.
   - Recommendation: Use a flat list representation: `[]struct{Op, Term}` where the first element has no Op. Convert to a binary tree (left-associative) during IR conversion. This matches Slurm's actual semantics.

2. **Where to store new fields on JobSpec**
   - What we know: New fields must use `omitempty` and not break existing consumers.
   - What's unclear: Whether `ConstraintExpr`, `Chunks`, and `ResourceReq` go directly on `JobSpec` or on `Resources`.
   - Recommendation: `ConstraintExpr` on `JobSpec` (it parallels `Constraints`). `Chunks` on `Resources` (it describes resource allocation). `ResourceReq` on `JobSpec` (LSF `-R` contains more than just resources -- span, same, etc.). But this is a design decision for the planner.

3. **Python SDK Pydantic model complexity**
   - What we know: The Python SDK uses `model_config = {"extra": "ignore"}` so new Go fields won't break it.
   - What's unclear: Whether to implement the full constraint AST in Pydantic (recursive models) or just expose it as a Dict.
   - Recommendation: Implement proper Pydantic models. Pydantic v2 handles recursive models well. This enables Python users to traverse the AST programmatically.

## Sources

### Primary (HIGH confidence)
- Slurm `sbatch` man page - `--constraint` operator syntax, precedence rules: [Ubuntu Manpage: sbatch](https://manpages.ubuntu.com/manpages/noble/man1/sbatch.1.html)
- PBS Pro documentation - `select=` chunk syntax, `place=` directive: [NCAR HPC Docs](https://ncar-hpc-docs.readthedocs.io/en/latest/pbs/job-scripts/), [LCRC User Guide](https://argonne-lcrc.github.io/user-guides/running-jobs-at-lcrc/pbs-pro/)
- LSF resource requirement string syntax: [BSC LSF Docs](https://www.bsc.es/support/LSF/9.1.2/lsf_admin/res_req_strings_about.html), [IBM LSF 10.1 Docs](https://www.ibm.com/docs/en/spectrum-lsf/10.1.0?topic=requirements-resource-requirement-strings)
- Codebase: `pkg/hpcparser/ir/types.go`, `pkg/hpcparser/schedulers/*/parser.go` - current IR and parser implementations (read directly)

### Secondary (MEDIUM confidence)
- `alecthomas/participle/v2` v2.1.4 - grammar definition, struct tags, custom lexers: [GitHub README](https://github.com/alecthomas/participle/blob/master/README.md), [Go Packages](https://pkg.go.dev/github.com/alecthomas/participle/v2)
- Participle expression examples - AST patterns with precedence climbing: [GitHub Examples](https://github.com/alecthomas/participle/blob/master/_examples/expr3/main.go)
- ETH Zurich LSF reference for `-R` flag: [ETH SciComp](https://scicomp.ethz.ch/public/manual/LSF/9.1.3/lsf_command_ref/bsub.__r.1.html)

### Tertiary (LOW confidence)
- Slurm extra constraints (XAND/XOR) documentation: [Slurm Extra Constraints](https://slurm.schedmd.com/extra_constraints.html) (out of scope but referenced for completeness)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - participle is the decided dependency; version confirmed via GitHub releases
- Architecture: HIGH - based on direct codebase reading of existing parser structure and IR types
- Slurm constraint grammar: HIGH - confirmed via official Slurm man page; left-to-right precedence is explicitly documented
- PBS chunk parsing: HIGH - well-documented format, confirmed via multiple HPC center docs
- LSF -R parsing: MEDIUM - IBM docs confirmed section syntax; some edge cases (multi-phase rusage) are out of scope
- Pitfalls: HIGH - derived from actual codebase analysis (e.g., current `-R` overwrite behavior in LSF parser line 328)

**Research date:** 2026-03-11
**Valid until:** 2026-04-11 (stable domain; HPC scheduler syntax changes rarely)
