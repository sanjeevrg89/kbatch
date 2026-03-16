# Phase 21: IR Foundation Types - Context

**Gathered:** 2026-03-15
**Status:** Ready for planning

<domain>
## Phase Boundary

Define ArraySpec and DependencyExpr IR types with helper methods, DAG utilities, and Python SDK Pydantic models. These are the foundation types that all 6 scheduler parsers will populate in Phases 22-23. No parsing logic in this phase — pure type definitions, helpers, and tests.

</domain>

<decisions>
## Implementation Decisions

### ArraySpec Design
- Flat `[]ArrayRange` for ranges — each comma-separated segment becomes one ArrayRange entry
- Keep both `ArrayIndex string` (raw, backward compat) and `ArraySpec *ArraySpec` (structured) — dual pattern matching Constraints/ConstraintExpr
- `Expand()` has a hard safety limit (~100K indices) to prevent OOM on pathological inputs like `--array=0-999999`
- `Count()` returns total without expanding (arithmetic only)
- LSF job name stored in `ArraySpec.Name` field — LSF embeds array spec in job name (`-J "myname[1-100]%10"`), need separate field for round-trip fidelity
- `Validate()` returns warnings for: oversized arrays, step producing no indices, throttle > array size

### DependencyExpr Tree Shape
- Claude's Discretion: single node type vs separate leaf/branch types (recommend following ConstraintExpr single-type pattern for consistency)
- Claude's Discretion: Slurm comma-separated deps as AND node vs flat list (recommend matching how LSF boolean expressions work for uniform tree shape)
- Claude's Discretion: exit code conditions — whether to model as ExitCond field or keep in Raw (recommend ExitCond for LSF/LoadLeveler translation fidelity)
- Claude's Discretion: job reference typing — strings vs typed JobRef struct (recommend pragmatic choice based on translation needs)

### DAG API Surface
- Full feature set: AddEdge, TopologicalSort, HasCycle, plus path queries (Ancestors, Descendants), DOT visualization export, and transitive reduction
- Claude's Discretion: generic DAG[T] vs dependency-specific (consider reuse potential)
- Claude's Discretion: node identification (string IDs vs integer handles)
- Claude's Discretion: cycle error reporting (return cycle path vs bool)

### Naming and JSON Conventions
- Claude's Discretion: DependencyType as string constants vs iota (recommend string constants for JSON readability, consistent with ConstraintOp)
- Claude's Discretion: files in ir/ package vs sub-packages (recommend ir/array.go, ir/dependency.go following existing ir/constraint.go pattern)
- Claude's Discretion: Python SDK naming (recommend mirroring Go names for consistency with existing SDK)

### Claude's Discretion
- DependencyExpr internal node design (single type vs leaf/branch)
- Slurm comma-dep modeling (AND node vs flat children)
- Exit code condition representation
- Job reference typing
- DAG implementation (generic vs specific, node IDs, error reporting)
- All naming/convention choices (string constants, file locations, Python names)

</decisions>

<specifics>
## Specific Ideas

- ArraySpec follows the exact same dual-field pattern as Constraints string + ConstraintExpr *ConstraintExpr — proven pattern in this codebase
- DAG should support DOT export for Graphviz — useful for debugging dependency chains and documentation
- All new types must use `omitempty` JSON tags (established v2.0 constraint for SDK compat)
- Pointer fields for optional structs, nil = absent (established pattern)

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 21-ir-foundation-types*
*Context gathered: 2026-03-15*
