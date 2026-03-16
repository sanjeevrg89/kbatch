# Phase 21: IR Foundation Types - Research

**Researched:** 2026-03-16
**Domain:** Go IR type definitions, AST patterns, DAG algorithms, Python Pydantic SDK models
**Confidence:** HIGH

## Summary

This phase adds three new IR type families -- ArraySpec, DependencyExpr, and DAG utilities -- to the existing `pkg/hpcparser/ir/` package, plus corresponding Python SDK Pydantic models. The codebase already has well-established patterns for all of these: ConstraintExpr provides the exact AST node pattern for DependencyExpr, the dual-field pattern (raw string + structured pointer) is proven with Constraints/ConstraintExpr, and the Python SDK mirrors Go types 1:1 with `extra="ignore"` and `model_config`.

No external libraries are needed. The DAG is a simple adjacency-list graph (~100-150 lines of Go). All patterns are internal to this codebase and fully understood from direct code inspection.

**Primary recommendation:** Follow the ConstraintExpr pattern exactly for DependencyExpr (single node type, string-typed Op constants, `[]*DependencyExpr` children, Raw field on root). Use the same dual-field pattern for ArrayIndex/ArraySpec as Constraints/ConstraintExpr. DAG should be a generic `DAG[T comparable]` using Go generics for reuse potential.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go stdlib only | go 1.21+ | All IR types, DAG | Zero dependencies in ir/ package today; keep it that way |
| Pydantic V2 | 2.x | Python SDK models | Already used for all existing SDK models |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `encoding/json` | stdlib | JSON round-trip tests | Verifying omitempty behavior |
| `testing` | stdlib | Go unit tests | Table-driven test pattern |
| `pytest` | 7.x+ | Python tests | Already used for SDK tests |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Hand-rolled DAG | gonum/graph | Massive dependency for ~100 lines of code; ir/ has zero deps today |
| `DAG[T]` generic | `DependencyDAG` concrete | Generic enables reuse but adds slight complexity; worth it for DOT export / test reuse |

**Installation:** No new dependencies needed.

## Architecture Patterns

### Recommended File Structure
```
pkg/hpcparser/ir/
├── types.go              # JobSpec (add *ArraySpec, *DependencyExpr fields)
├── array.go              # ArraySpec, ArrayRange types + Expand/Count/Validate methods
├── array_test.go         # Table-driven tests for ArraySpec
├── dependency.go         # DependencyExpr, DependencyType, DependencyOp types + String()
├── dependency_test.go    # Table-driven tests for DependencyExpr
├── dag.go                # DAG[T] generic type + TopologicalSort/HasCycle/DOT/etc.
├── dag_test.go           # DAG algorithm tests
├── constraint.go         # (existing) ConstraintExpr - THE pattern to follow
├── chunk.go              # (existing) Chunk, Placement
├── resource_requirement.go # (existing) ResourceRequirement
├── sourceloc.go          # (existing) SourceLoc
├── directive.go          # (existing) Directive
└── parseresult.go        # (existing) ParseResult

sdk/hpcparser/src/hpcparser/
├── models.py             # Add ArraySpec, ArrayRange, DependencyExpr, DependencyType, DependencyOp
└── ...

sdk/hpcparser/tests/
├── test_array_models.py  # ArraySpec/ArrayRange Pydantic tests
├── test_dependency_models.py  # DependencyExpr Pydantic tests
└── ...
```

### Pattern 1: Dual-Field (Raw String + Structured Pointer)

**What:** Keep the existing raw string field for backward compatibility while adding a structured pointer field alongside it.
**When to use:** Every time a string field gets a structured counterpart.
**Established in codebase by:** `Constraints string` + `ConstraintExpr *ConstraintExpr`

```go
// Source: pkg/hpcparser/ir/types.go lines 49-55, 69-70
// EXISTING pattern:
Constraints    string          `json:"constraints,omitempty" yaml:"constraints,omitempty"`
ConstraintExpr *ConstraintExpr `json:"constraint_expr,omitempty" yaml:"constraint_expr,omitempty"`

// NEW fields follow the same pattern:
ArrayIndex string     `json:"array_index,omitempty" yaml:"array_index,omitempty"`   // EXISTING
ArraySpec  *ArraySpec `json:"array_spec,omitempty" yaml:"array_spec,omitempty"`     // NEW

Dependencies   []string        `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`       // EXISTING
DependencyExpr *DependencyExpr `json:"dependency_expr,omitempty" yaml:"dependency_expr,omitempty"` // NEW
```

### Pattern 2: AST Node with String-Typed Op Constants

**What:** Single struct type for both leaf and interior nodes. Op is a named string type with constants. Children are `[]*T`. Leaf nodes have Op="" and domain-specific fields set.
**When to use:** All expression ASTs in the IR.
**Established by:** ConstraintExpr in constraint.go

```go
// Source: pkg/hpcparser/ir/constraint.go
type ConstraintOp string
const (
    ConstraintAnd     ConstraintOp = "&"
    ConstraintOr      ConstraintOp = "|"
    ConstraintMatchOr ConstraintOp = "match_or"
)

type ConstraintExpr struct {
    Op       ConstraintOp     `json:"op,omitempty"`
    Feature  string           `json:"feature,omitempty"`     // leaf-specific
    Count    int              `json:"count,omitempty"`        // leaf-specific
    Children []*ConstraintExpr `json:"children,omitempty"`
    Raw      string           `json:"raw,omitempty"`          // root only
}
```

### Pattern 3: Python SDK Model with extra="ignore"

**What:** Every Go IR type gets a Pydantic V2 model with `model_config = {"extra": "ignore"}`. Fields use defaults matching Go zero values. Optional pointer fields use `Optional[T] = None`.
**When to use:** All Python SDK models.
**Established by:** ConstraintExpr, Chunk, Placement, ResourceRequirement in models.py

```python
# Source: sdk/hpcparser/src/hpcparser/models.py lines 162-184
class ConstraintExpr(BaseModel):
    op: str = Field(default="", description="Operator ('&', '|', 'match_or')")
    feature: str = Field(default="", description="Feature name (leaf nodes)")
    count: int = Field(default=0, ge=0, description="Multiplier from *N syntax")
    children: Optional[List["ConstraintExpr"]] = Field(default=None, description="Sub-expressions")
    raw: str = Field(default="", description="Original constraint string (root only)")
    model_config = {"extra": "ignore"}
```

### Pattern 4: Table-Driven Go Tests

**What:** All IR type tests use table-driven test pattern with named sub-tests.
**When to use:** Every test file in ir/ package.
**Established by:** types_test.go

```go
// Source: pkg/hpcparser/ir/types_test.go lines 30-98
func TestConstraintExprFlatFeatures(t *testing.T) {
    tests := []struct {
        name     string
        expr     *ConstraintExpr
        wantOk   bool
        wantFeat []string
    }{
        {name: "nil", expr: nil, wantOk: false},
        {name: "single leaf", expr: &ConstraintExpr{Feature: "gpu"}, wantOk: true, wantFeat: []string{"gpu"}},
        // ...
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) { /* ... */ })
    }
}
```

### Pattern 5: JSON omitempty Verification Test

**What:** A test that marshals a zero-value struct and asserts new fields do NOT appear in JSON.
**When to use:** Every time new fields are added to JobSpec.
**Established by:** TestJobSpecOmitemptyNewFields in types_test.go

```go
// Source: pkg/hpcparser/ir/types_test.go lines 9-28
func TestJobSpecOmitemptyNewFields(t *testing.T) {
    spec := JobSpec{}
    data, err := json.Marshal(spec)
    // Assert "array_spec" and "dependency_expr" don't appear in zero-value JSON
}
```

### Anti-Patterns to Avoid
- **Separate leaf/branch types for AST:** The codebase uses a single type with Op="" for leaves. Do NOT create separate LeafExpr/BranchExpr types.
- **iota for Op constants:** The codebase uses string constants for JSON readability. Do NOT use iota for DependencyType or DependencyOp.
- **Non-pointer optional structs:** Always use `*T` pointer for optional struct fields on JobSpec. Never embed as value type.
- **Omitting Raw field:** Every structured expression type has a Raw field on the root for round-trip fidelity. ArraySpec and DependencyExpr must both have Raw.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| JSON serialization | Custom marshaler | `json:"...,omitempty"` tags | Standard Go; all existing IR types use it |
| Topological sort | External library | ~30 lines of Kahn's algorithm | ir/ has zero deps; keep it that way |
| Cycle detection | Separate algorithm | Built into topo sort (Kahn's: remaining nodes = cycle) | Free with topo sort |
| Python model validation | Custom validators | Pydantic Field(ge=0) constraints | Already the pattern |

**Key insight:** The ir/ package has ZERO external dependencies today. This is intentional and must be preserved. Everything here is stdlib-only Go.

## Common Pitfalls

### Pitfall 1: Forgetting omitempty on New JobSpec Fields
**What goes wrong:** Zero-value JSON output includes empty fields, breaking SDK backward compatibility.
**Why it happens:** Easy to forget `omitempty` on both JSON and YAML tags.
**How to avoid:** Add new fields to TestJobSpecOmitemptyNewFields immediately. Test-first.
**Warning signs:** Python SDK tests start receiving unexpected fields.

### Pitfall 2: ArraySpec.Expand() OOM on Pathological Input
**What goes wrong:** `--array=0-999999999` causes Expand() to allocate billions of ints.
**Why it happens:** No safety limit on expansion.
**How to avoid:** Hard limit of ~100K indices. Return error if expansion would exceed limit. Count() must work without expanding (pure arithmetic).
**Warning signs:** Memory usage spikes in tests.

### Pitfall 3: DependencyExpr Cycle in AST vs DAG Cycle
**What goes wrong:** Confusing the AST tree structure (which is always acyclic by construction since it mirrors the source syntax) with the job DAG (which CAN have cycles from user error).
**Why it happens:** Both are graph-like structures.
**How to avoid:** AST uses `[]*DependencyExpr` children (always a tree). DAG is a separate `DAG[string]` structure built FROM dependency expressions across multiple jobs. Keep them separate.
**Warning signs:** Cycle detection code appearing in the AST traversal.

### Pitfall 4: Not Testing JSON Round-Trip for Python Models
**What goes wrong:** Go produces JSON that Python can't deserialize, or Python serializes to JSON that doesn't round-trip.
**Why it happens:** Field name mismatches between Go JSON tags and Pydantic field names.
**How to avoid:** Write explicit `model_validate(json_dict)` then `.model_dump()` round-trip tests (pattern in test_constraint_models.py).
**Warning signs:** Integration tests pass individually but fail end-to-end.

### Pitfall 5: DAG Generic Type Constraint Too Loose
**What goes wrong:** Using `any` instead of `comparable` for DAG node type, making map lookups impossible.
**Why it happens:** Go generics default instinct.
**How to avoid:** Use `DAG[T comparable]` so nodes can be map keys.
**Warning signs:** Compiler errors on map operations.

## Code Examples

### ArraySpec Type Definition (Go)
```go
// File: pkg/hpcparser/ir/array.go
package ir

import "fmt"

// ArrayRange represents a single range segment in an array job specification.
// E.g., "1-100:2" becomes {Start: 1, End: 100, Step: 2}.
type ArrayRange struct {
    Start int `json:"start" yaml:"start"`
    End   int `json:"end" yaml:"end"`
    Step  int `json:"step,omitempty" yaml:"step,omitempty"` // 0 or 1 = default step of 1
}

// ArraySpec is the parsed, structured representation of an array job specification.
// It supports multi-range specs like "1-10,20-30:2,50" and throttle limits.
type ArraySpec struct {
    Ranges   []ArrayRange `json:"ranges,omitempty" yaml:"ranges,omitempty"`
    Throttle int          `json:"throttle,omitempty" yaml:"throttle,omitempty"` // max concurrent tasks (0 = unlimited)
    Name     string       `json:"name,omitempty" yaml:"name,omitempty"`         // LSF job name from -J "name[spec]"
    Raw      string       `json:"raw,omitempty" yaml:"raw,omitempty"`           // original string for round-trip
}

const maxExpandSize = 100_000

// Expand returns all valid array indices. Returns error if expansion exceeds safety limit.
func (a *ArraySpec) Expand() ([]int, error) {
    if a == nil {
        return nil, nil
    }
    count := a.Count()
    if count > maxExpandSize {
        return nil, fmt.Errorf("array expansion too large: %d indices (limit %d)", count, maxExpandSize)
    }
    indices := make([]int, 0, count)
    for _, r := range a.Ranges {
        step := r.Step
        if step <= 0 {
            step = 1
        }
        for i := r.Start; i <= r.End; i += step {
            indices = append(indices, i)
        }
    }
    return indices, nil
}

// Count returns the total number of indices without expanding.
func (a *ArraySpec) Count() int {
    if a == nil {
        return 0
    }
    total := 0
    for _, r := range a.Ranges {
        step := r.Step
        if step <= 0 {
            step = 1
        }
        if r.End >= r.Start {
            total += (r.End-r.Start)/step + 1
        }
    }
    return total
}
```

### DependencyExpr Type Definition (Go)
```go
// File: pkg/hpcparser/ir/dependency.go
package ir

// DependencyOp represents a boolean operator combining dependency sub-expressions.
type DependencyOp string

const (
    DependencyAnd DependencyOp = "and"
    DependencyOr  DependencyOp = "or"
    DependencyNot DependencyOp = "not" // unary: single child
)

// DependencyType represents the type of job dependency condition.
// String constants for JSON readability (matches ConstraintOp pattern).
type DependencyType string

const (
    DepAfterOK   DependencyType = "afterok"
    DepAfterFail DependencyType = "afterfail"
    DepAfterAny  DependencyType = "afterany"
    DepAfterStart DependencyType = "afterstart" // Slurm: afterburstbuffer maps here too
    DepAfterCorr DependencyType = "aftercorr"   // Slurm: corresponding array task
    DepSingleton DependencyType = "singleton"
    DepBefore    DependencyType = "before"       // PBS: beforeok, beforefail generalized
    DepBeforeOK  DependencyType = "beforeok"
    DepBeforeFail DependencyType = "beforefail"
)

// DependencyExpr is an AST node for a parsed job dependency expression.
// Follows the same single-type pattern as ConstraintExpr.
// Leaf nodes have Type and Targets set. Interior nodes have Op and Children set.
type DependencyExpr struct {
    // Op is the boolean operator combining Children. Empty for leaf nodes.
    Op DependencyOp `json:"op,omitempty" yaml:"op,omitempty"`

    // Type is the dependency condition type (leaf nodes only).
    Type DependencyType `json:"type,omitempty" yaml:"type,omitempty"`

    // Targets lists job IDs or names this dependency refers to (leaf nodes only).
    Targets []string `json:"targets,omitempty" yaml:"targets,omitempty"`

    // Negate inverts the dependency condition (for NOT without a full sub-tree).
    Negate bool `json:"negate,omitempty" yaml:"negate,omitempty"`

    // Children holds sub-expressions for interior (Op) nodes.
    Children []*DependencyExpr `json:"children,omitempty" yaml:"children,omitempty"`

    // Raw is the original dependency string, only populated on the root node.
    Raw string `json:"raw,omitempty" yaml:"raw,omitempty"`
}
```

### DAG Generic Type (Go)
```go
// File: pkg/hpcparser/ir/dag.go
package ir

import "fmt"

// DAG is a generic directed acyclic graph with topological sort and cycle detection.
type DAG[T comparable] struct {
    nodes map[T]bool
    edges map[T][]T // adjacency list: from -> []to
}

// NewDAG creates an empty DAG.
func NewDAG[T comparable]() *DAG[T] {
    return &DAG[T]{
        nodes: make(map[T]bool),
        edges: make(map[T][]T),
    }
}

// AddNode adds a node to the DAG.
func (d *DAG[T]) AddNode(node T) {
    d.nodes[node] = true
}

// AddEdge adds a directed edge from -> to. Both nodes are auto-added.
func (d *DAG[T]) AddEdge(from, to T) {
    d.nodes[from] = true
    d.nodes[to] = true
    d.edges[from] = append(d.edges[from], to)
}

// TopologicalSort returns nodes in topological order.
// Returns error with cycle path if the graph contains a cycle.
func (d *DAG[T]) TopologicalSort() ([]T, error) {
    // Kahn's algorithm
    inDegree := make(map[T]int)
    for n := range d.nodes {
        inDegree[n] = 0
    }
    for _, targets := range d.edges {
        for _, t := range targets {
            inDegree[t]++
        }
    }
    var queue []T
    for n, deg := range inDegree {
        if deg == 0 {
            queue = append(queue, n)
        }
    }
    var sorted []T
    for len(queue) > 0 {
        n := queue[0]
        queue = queue[1:]
        sorted = append(sorted, n)
        for _, t := range d.edges[n] {
            inDegree[t]--
            if inDegree[t] == 0 {
                queue = append(queue, t)
            }
        }
    }
    if len(sorted) != len(d.nodes) {
        return nil, fmt.Errorf("cycle detected: %d nodes in cycle", len(d.nodes)-len(sorted))
    }
    return sorted, nil
}

// HasCycle returns true if the graph contains a cycle.
func (d *DAG[T]) HasCycle() bool {
    _, err := d.TopologicalSort()
    return err != nil
}
```

### Python SDK ArraySpec Model
```python
# In sdk/hpcparser/src/hpcparser/models.py
class ArrayRange(BaseModel):
    """Single range segment in an array job specification.

    Matches Go: ir.ArrayRange in array.go
    """
    start: int = Field(default=0, description="Range start index")
    end: int = Field(default=0, description="Range end index")
    step: int = Field(default=0, ge=0, description="Step size (0 = default 1)")

    model_config = {"extra": "ignore"}


class ArraySpec(BaseModel):
    """Parsed array job specification.

    Matches Go: ir.ArraySpec in array.go
    """
    ranges: Optional[List[ArrayRange]] = Field(default=None, description="Array range segments")
    throttle: int = Field(default=0, ge=0, description="Max concurrent tasks (0 = unlimited)")
    name: str = Field(default="", description="LSF job name")
    raw: str = Field(default="", description="Original array spec string")

    model_config = {"extra": "ignore"}
```

### Python SDK DependencyExpr Model
```python
class DependencyExpr(BaseModel):
    """AST node for a parsed job dependency expression.

    Matches Go: ir.DependencyExpr in dependency.go
    """
    op: str = Field(default="", description="Boolean operator ('and', 'or', 'not')")
    type: str = Field(default="", description="Dependency type (e.g., 'afterok', 'afterfail')")
    targets: Optional[List[str]] = Field(default=None, description="Target job IDs/names")
    negate: bool = Field(default=False, description="Negate the condition")
    children: Optional[List["DependencyExpr"]] = Field(default=None, description="Sub-expressions")
    raw: str = Field(default="", description="Original dependency string (root only)")

    model_config = {"extra": "ignore"}
```

### JobSpec Field Addition Pattern
```go
// In types.go, add between ArrayIndex and ScriptBody (preserving field order):
    ArrayIndex string     `json:"array_index,omitempty" yaml:"array_index,omitempty"`
    ArraySpec  *ArraySpec `json:"array_spec,omitempty" yaml:"array_spec,omitempty"` // NEW

// Add after Dependencies:
    Dependencies   []string        `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`
    DependencyExpr *DependencyExpr `json:"dependency_expr,omitempty" yaml:"dependency_expr,omitempty"` // NEW
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `ArrayIndex string` only | Dual: `ArrayIndex` + `*ArraySpec` | Phase 21 | Parsers can populate structured spec |
| `Dependencies []string` only | Dual: `Dependencies` + `*DependencyExpr` | Phase 21 | Rich dependency tree for cross-scheduler translation |
| No DAG utilities | `DAG[T]` generic in ir/ | Phase 21 | Workflow dependency analysis built-in |

**Key invariants to preserve:**
- ir/ package has ZERO external dependencies (stdlib only)
- All JSON tags use `omitempty`
- Pointer fields for optional structs on JobSpec
- Python SDK uses `extra="ignore"` on all models
- `model_config = {"extra": "ignore"}` on every new Pydantic model

## Open Questions

1. **Cycle path reporting detail level**
   - What we know: HasCycle() and TopologicalSort() detect cycles. Kahn's algorithm identifies WHICH nodes are in cycles (the ones left over).
   - What's unclear: Should the error message include the actual cycle path (requires DFS, ~20 more lines)?
   - Recommendation: Return cycle-participating node list in error. Full path is a nice-to-have, add if trivial.

2. **DependencyExpr.String() format**
   - What we know: ConstraintExpr has String() for round-trip serialization to Slurm syntax.
   - What's unclear: DependencyExpr spans 6 schedulers with different syntax. A single String() method would need to pick one format.
   - Recommendation: Provide String() that outputs a generic readable format (not scheduler-specific). Scheduler-specific serialization belongs in generators, not the IR type.

3. **DAG DOT export node labels**
   - What we know: DOT export is requested for debugging/visualization.
   - What's unclear: What labels to use for nodes (job IDs? dependency types on edges?).
   - Recommendation: `DOT()` returns a string with node IDs as labels, edge labels from dependency type. Accept a `func(T) string` labeler for customization.

## Sources

### Primary (HIGH confidence)
- `pkg/hpcparser/ir/types.go` - JobSpec struct, field patterns, existing dual-field pattern
- `pkg/hpcparser/ir/constraint.go` - ConstraintExpr AST pattern (THE template for DependencyExpr)
- `pkg/hpcparser/ir/types_test.go` - Test patterns: table-driven, omitempty verification, String() tests
- `pkg/hpcparser/ir/chunk.go` - Chunk, Placement types with PlacementType string constants
- `pkg/hpcparser/ir/resource_requirement.go` - ResourceRequirement with Raw field pattern
- `pkg/hpcparser/ir/parseresult.go` - ParseResult, Severity iota pattern
- `sdk/hpcparser/src/hpcparser/models.py` - All Python SDK models, extra="ignore" pattern
- `sdk/hpcparser/src/hpcparser/__init__.py` - Export pattern for new models
- `sdk/hpcparser/tests/test_constraint_models.py` - Python test pattern for IR model testing

### Secondary (MEDIUM confidence)
- `testdata/slurm/005-dependencies.sh` - Slurm dependency format example (afterok:id:id)
- Scheduler parser files (slurm, gridengine, loadleveler) - How Dependencies/ArrayIndex are currently populated

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - all patterns directly observed in codebase, no external deps needed
- Architecture: HIGH - exact patterns exist (ConstraintExpr, dual-field, Python models)
- Pitfalls: HIGH - derived from actual codebase constraints (omitempty, zero-deps, OOM limits)
- DAG implementation: HIGH - Kahn's algorithm is textbook; Go generics are well-understood
- DependencyType constants: MEDIUM - the 9 types are listed in requirements, but cross-scheduler mapping nuances may surface during implementation

**Research date:** 2026-03-16
**Valid until:** 2026-04-16 (stable - internal IR types, no external dependencies to drift)
