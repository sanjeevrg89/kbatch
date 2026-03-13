# Phase 18: Environment Variable Resolution - Context

**Gathered:** 2026-03-12
**Status:** Ready for planning

<domain>
## Phase Boundary

Identify scheduler-specific environment variables in script bodies, maintain cross-reference tables mapping equivalents across all 6 schedulers, classify variables as derivable or runtime-only, and translate filename patterns between schedulers. Actual script generation/conversion is Phase 19 — this phase builds the data and detection infrastructure.

</domain>

<decisions>
## Implementation Decisions

### Variable coverage depth
- Full coverage across **all 6 schedulers** (Slurm, PBS, LSF, Grid Engine, HTCondor, LoadLeveler)
- **Exhaustive** variable tables — every known variable from official docs, including niche and version-specific ones
- Tables stored as **Go map literals in code** (consistent with directive tables in existing parsers)

### Detection behavior
- Detected variables stored as a **new field on JobSpec** (`DetectedVars []DetectedVar` with variable name, location, classification)
- Detection is **always-on** — no opt-in option needed (lightweight regex scan)
- All new fields use `omitempty` JSON tags per v2.0 convention

### Translation fidelity
- Runtime-only variables (no target equivalent): **replace with comment + warning** (e.g., `# WARNING: $SLURM_LOCALID has no PBS equivalent (runtime-only)`)
- **Full filename pattern translation** — handle `%j`↔`$PBS_JOBID`↔`%J` etc. in both directive values and script body
- Derivable variables: **classify but don't auto-derive** — mark as derivable in cross-reference table, actual substitution deferred to Phase 19 (Script Generation)

### API surface
- Python SDK gets **full query API** — functions like `lookup_variable('SLURM_JOB_ID', target='pbs')` for direct cross-reference lookup without parsing a script
- DetectedVar Pydantic models in Python SDK for parse result deserialization

### Claude's Discretion
- HTCondor ClassAd attributes and LoadLeveler step variables: map where possible, flag gaps — Claude decides the best approach based on semantic differences
- Scan scope (directives + script body vs body only): Claude decides based on what's technically practical
- Single-quoted string handling: Claude decides accuracy vs complexity tradeoff
- CLI command for variable lookup: Claude decides based on user value vs cost
- JSON parse output inclusion of DetectedVars: Claude decides based on output cleanliness
- Variable table documentation depth (descriptions, usage notes): Claude decides
- Python query API implementation (Go binary call vs pure-Python table): Claude decides based on consistency vs performance

</decisions>

<specifics>
## Specific Ideas

- Cross-reference table should enable Phase 19 to translate variables without re-reading documentation
- Pattern translation must handle compound patterns like `%A_%a` (array job output) not just simple single-token patterns
- Classification as "derivable" means the value CAN be computed from JobSpec fields (e.g., SLURM_NTASKS from Resources.Tasks) — distinct from "runtime-only" which requires live scheduler state

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 18-environment-variable-resolution*
*Context gathered: 2026-03-12*
