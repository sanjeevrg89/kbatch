# Phase 23: Dependency Graph Parsing & Generation - Context

**Gathered:** 2026-03-16
**Status:** Ready for planning

<domain>
## Phase Boundary

All 6 scheduler parsers extract job dependency directives into structured DependencyExpr, and all 6 generators emit correct dependency directives from DependencyExpr. LSF requires a recursive descent parser for boolean expressions (`-w` flag). HTCondor dependencies come from DAGMan PARENT/CHILD edges. Cross-scheduler translation produces diagnostics for lossy type mappings.

</domain>

<decisions>
## Implementation Decisions

### LSF Boolean Expression Parsing
- **Full recursive descent parser** for LSF `-w` expressions — handles nested AND/OR/NOT, parentheses, all condition types (done, exit, ended, started, post_done, etc.)
- **Exit codes parsed structurally** — `exit(job1, 1)` and `exit(job1, != 0)` produce typed exit code fields in DependencyExpr, not raw strings
- This is the highest-risk parser in the phase — plan accordingly with TDD

### Claude's Discretion
- **LSF array indices in dependency targets** — Whether `done(job[1-10])` extracts array range from target or stores as raw string. Claude decides based on DependencyExpr type design from Phase 21.
- **LSF error handling** — Whether malformed `-w` expressions get best-effort parsing or field-level failure. Claude picks based on how other parsers handle partial results.
- **Dependency target representation** — String vs typed fields, qualifier handling (PBS server suffixes), multi-target representation (slice vs normalized AND tree), SGE wildcard patterns. All at Claude's discretion based on existing DependencyExpr structure.
- **Cross-scheduler dependency type mapping** — How to handle missing types (closest match vs drop), LoadLeveler's typeless dependencies, exotic types like singleton, and whether to use a central mapping table or inline generator logic. Claude picks the safest and most consistent approach.
- **HTCondor DAGMan scope** — Whether to wire existing DAG parsing or enhance it, whether submit file ClassAd attributes contribute dependency hints, whether generator produces .dag content or comments, and whether SPLICE/SUBDAG are in scope. Claude decides based on existing DAGMan parser capabilities and phase scope.

</decisions>

<specifics>
## Specific Ideas

- The user wants a world-class product — full fidelity parsing, no shortcuts
- LSF recursive descent is explicitly called out as highest risk in the roadmap (STATE.md)
- Phase 21 already defined DependencyExpr, DependencyType (9 types), DependencyOp (AND/OR/NOT), and DAG utilities — use those as the foundation
- The user gave Claude broad discretion on all technical decisions except LSF expression depth (full recursive descent) and exit code parsing (structural, not raw strings)

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 23-dependency-graph-parsing-generation*
*Context gathered: 2026-03-16*
