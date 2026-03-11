# Phase 16: Source Location & Error Recovery - Context

**Gathered:** 2026-03-10
**Status:** Ready for planning

<domain>
## Phase Boundary

Parse diagnostics infrastructure: line/column tracking on every parsed field, partial parse results from broken scripts, helpful suggestions for typos and cross-scheduler confusion. This phase touches the core parsing pipeline across all 6 parsers. Script generation, constraint parsing, and env var resolution are separate phases.

</domain>

<decisions>
## Implementation Decisions

### ParseResult API Design
- **New ParseDetailed() method** — keep existing Parse() returning (*JobSpec, error) unchanged. Add ParseDetailed() returning *ParseResult. Non-breaking, semver-safe.
- Partial JobSpec behavior: Claude's discretion (nil on catastrophic failure vs always non-nil)
- Interface placement: Claude's discretion (new DetailedParser interface vs main Parser interface)
- Whether Parse() benefits internally from recovery: Claude's discretion

### Error Message Style
- **Both formats available** — structured ParseError data underneath, with formatters for different output styles (human-readable, editor-parseable, JSON)
- **Three severity levels: Error + Warning + Info** — Error = field couldn't be parsed. Warning = deprecated directive, ambiguous value, defaulted field. Info = scheduler-specific note, using default value.
- **Cross-scheduler directive detection** — if someone puts #PBS in a Slurm script, say "this looks like a PBS directive — did you mean #SBATCH?" Great for migration teams.
- Suggestion aggressiveness: Claude's discretion

### Source Tracking Granularity
- **Directive-level tracking** — track line/column for each directive line (#SBATCH, #PBS). Covers 90% of use cases with minimal overhead. NOT value-level sub-expression tracking.
- **Opt-in via ParseOption functional opts** — `ParseDetailed(r, WithSourceTracking())`. Source data populated only when requested. Zero-cost when off.
- **Include FieldOrigin map** — maps JobSpec field names to directive-level source locations. Users can look up which line set any field.
- Python SDK source location exposure: Claude's discretion (part of model vs separate accessor)

### CLI Error Output
- **Compiler-style rich output by default** — show the source line with arrow/underline pointing to the problem, like rustc or Go compiler output
- **Colors: auto-detect TTY** — colors when writing to terminal, plain when piped. Standard behavior.
- **Exit code: 0 with partial results** — partial results go to stdout, warnings/errors to stderr. Tools can still consume the partial output.
- **Three format modes: rich, compact, json** — `--format=rich` (default), `--format=compact` (editor integration, file:line:col), `--format=json` (programmatic)

### Claude's Discretion
- Partial JobSpec nil semantics (catastrophic-only vs always non-nil)
- DetailedParser as separate interface vs on main Parser interface
- Whether Parse() internally benefits from error recovery
- Suggestion engine matching aggressiveness
- Python SDK source location integration approach
- Exact color scheme for rich error output
- Internal error accumulation architecture

</decisions>

<specifics>
## Specific Ideas

- Error output should feel like rustc/Go compiler — precise, helpful, not overwhelming
- Cross-scheduler directive detection is specifically valuable for migration teams who are converting scripts
- The --format=compact mode should be parseable by standard editor error formats (VS Code, vim quickfix)

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 16-source-location-error-recovery*
*Context gathered: 2026-03-10*
