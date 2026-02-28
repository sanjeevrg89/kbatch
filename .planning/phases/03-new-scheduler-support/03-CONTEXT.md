# Phase 3: New Scheduler Support - Context

**Gathered:** 2026-02-28
**Status:** Ready for planning

<domain>
## Phase Boundary

Implement HTCondor and LoadLeveler parsers alongside existing schedulers (Slurm, PBS, LSF, Grid Engine). Both parsers implement the Parser interface, produce JobSpec output, and integrate with auto-detection. HTCondor includes both submit files and DAGMan workflow files.

</domain>

<decisions>
## Implementation Decisions

### HTCondor submit file format
- ClassAd expression handling: Claude's discretion — research practical approaches (static values likely sufficient, complex expressions stored as raw strings)
- `queue N` maps to ArrayIndex where possible (e.g., `queue 10` → ArrayIndex="0-9"); parametric `queue var in (list)` stored raw in Extensions since semantics differ from array jobs
- Script body handling: Claude's discretion — decide whether to construct synthetic ScriptBody from `executable + arguments` or leave empty
- DAGMan .dag files ARE in scope — parser handles both standard .sub/.condor submit files and .dag workflow files

### LoadLeveler scope and fidelity
- Comprehensive parser — parse all known LoadLeveler keywords (~40+), not just core directives
- Accept both `# @` and `#@` syntax variants for maximum compatibility with real-world scripts
- Multi-step job handling: Claude's discretion — balance completeness vs API simplicity (Parse() currently returns single JobSpec)
- IBM-specific concepts (job_type, blocking, bulkxfer): Claude's discretion on mapping vs Extensions

### JobSpec mapping for unfamiliar concepts
- HTCondor `universe` mapping: Claude's discretion — decide between Extensions-only or mapping common universes to WorkloadType
- HTCondor `requirements` expressions: Claude's discretion — raw string in Constraints or structured extraction
- HTCondor file transfer (`transfer_input_files`, `transfer_output_files`): Claude's discretion on Extensions vs new JobSpec fields
- DAGMan output representation: Claude's discretion — single DAG-level JobSpec or multiple linked JobSpecs

### Detection strategy
- HTCondor detection: Claude's discretion on confidence thresholds — key challenge is no unique prefix (relies on `executable =`, `universe =`, `queue` patterns)
- LoadLeveler detection: Claude's discretion — pattern matching vs prefix counting for `# @`
- DAGMan detection type: Claude's discretion — separate "dagman" type vs "htcondor" variant
- Detection registration: Claude's discretion on whether to update DetectScheduler() in this phase or defer

### Claude's Discretion
- ClassAd expression evaluation depth
- HTCondor ScriptBody construction approach
- LoadLeveler multi-step job handling
- IBM-specific keyword mapping strategy
- Universe-to-WorkloadType mapping
- Requirements expression parsing depth
- File transfer field placement (Extensions vs JobSpec)
- DAGMan representation model
- All detection confidence thresholds and registration timing

</decisions>

<specifics>
## Specific Ideas

- HTCondor is fundamentally different from directive-based parsers — it's key=value format, not shell scripts with directive comments
- LoadLeveler is deprecated (IBM withdrew 2016) but comprehensive parsing needed for legacy migration
- DAGMan support brings workflow/DAG concepts that other schedulers handle differently (PBS dependencies, Slurm --dependency)
- Existing `pkg/parser/htcondor.go` is a stub — needs full implementation from scratch

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 03-new-scheduler-support*
*Context gathered: 2026-02-28*
