# Phase 7: Sky Pilot Integration - Context

**Gathered:** 2026-03-05
**Status:** Ready for planning

<domain>
## Phase Boundary

Integrate Sky Pilot so users can convert parsed HPC JobSpec into Sky Pilot YAML configs and launch/manage jobs on any cloud. This phase delivers: YAML generation (`sky-config`), deployment (`deploy`), and lifecycle management (`status`, `cancel`, `logs`). Cloud-specific optimizations (auto-selection, spot instances, multi-node) belong in Phases 8-9.

</domain>

<decisions>
## Implementation Decisions

### Resource Mapping
- Unmappable HPC resources (interconnect, InfiniBand, scheduler-specific constraints): warn and skip — log warning but proceed with mappable resources
- GPU requests: map count only, let Sky Pilot pick cheapest available GPU type
- Memory/CPU: direct passthrough of per-node values — Sky Pilot finds matching instance types
- Walltime: set Sky Pilot autodown timer to match — resources auto-terminate when time expires

### YAML Generation
- Always include provenance comments showing source HPC directive (e.g., `# from --ntasks=4`)
- Script body commands embedded inline in Sky Pilot YAML `run` section (not separate .sh file)
- Output to stdout by default — Unix convention, pipe to file with `>`
- Cloud-agnostic YAML — no cloud/region preferences, let Sky Pilot or user decide at launch time

### Deploy Command UX
- Always confirm before launching — show resource summary, require y/n
- Stream Sky Pilot provisioning output in real-time (like `sky launch` does)
- `--dry-run` mode available — shows what would happen without launching
- Error handling: let Sky Pilot handle failover (try other regions/clouds automatically)

### Sky Pilot API Surface
- Shell out to `sky` CLI as subprocesses — simple, relies on user having Sky Pilot installed
- Full lifecycle commands: deploy, sky-config, status, cancel, logs
- Sky Pilot is an optional dependency — parse/validate/detect work without it, deploy commands give clear error if missing
- `hpcparser logs`: snapshot by default, `--follow` flag for real-time streaming

### Claude's Discretion
- Whether lifecycle commands (status, cancel, logs) wrap any Sky Pilot job or only hpcparser-launched jobs
- Whether to store local state (e.g., job history) or remain stateless
- Whether to add a `hpcparser jobs` list command or direct users to `sky status`
- Whether Python SDK gets deploy/sky-config methods or stays parsing-only

</decisions>

<specifics>
## Specific Ideas

- Deploy confirmation should show a resource summary similar to `sky launch` preview
- Provenance comments in YAML help users understand and customize the generated config
- The tool should feel like a natural bridge: parse an HPC script, get a Sky Pilot config, launch it

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>

---

*Phase: 07-sky-pilot-integration*
*Context gathered: 2026-03-05*
