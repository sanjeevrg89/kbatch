# Phase 9: Deployment Features - Context

**Gathered:** 2026-03-06
**Status:** Ready for planning

<domain>
## Phase Boundary

Advanced deployment features for production workloads: cloud auto-selection based on cost, spot/preemptible instance support, multi-node distributed job support, job status monitoring, and job cancellation with cleanup. Built on top of the Sky Pilot integration (Phase 7) and cloud provider support (Phase 8).

</domain>

<decisions>
## Implementation Decisions

### Cost Optimization Strategy
- **Cheapest always** — auto-selection picks the lowest-cost cloud meeting resource requirements
- Show reasoning before deploying: "Selected aws/us-east-1 ($0.52/hr, A100 available)" in the confirmation prompt
- Claude decides: whether to add a --prefer flag for cloud preference order
- Claude decides: whether to add --max-cost budget limit flag

### Spot/Preemptible Handling
- **Claude decides all** — default behavior (opt-in vs auto), preemption handling, savings display, bid limits
- Guiding principle: lean on SkyPilot's native spot support. Don't rebuild what SkyPilot already does.

### Distributed Job Behavior
- **Claude decides all** — multi-node mapping, HPC command handling (srun/mpirun), module load stripping, --single-node flag
- Guiding principle: SkyPilot supports multi-node. Map directly where possible, warn about cloud-incompatible commands.

### Monitoring and Lifecycle
- **Auto-teardown on cancel** — cancelling a job tears down the cluster automatically. No orphan resources.
- Claude decides: status output format, list command, cost tracking

### Claude's Discretion
- Spot/preemptible: entire approach (opt-in, preemption behavior, pricing display)
- Distributed: HPC command handling, module load behavior, multi-node translation
- Monitoring: status format, job listing, cost tracking
- Cost: preference override flag, budget limits

</decisions>

<specifics>
## Specific Ideas

- Cost transparency: user wants to see WHY a cloud was chosen before confirming deploy
- Auto-teardown: cancel should be safe — no lingering cloud resources users forget about

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 09-deployment-features*
*Context gathered: 2026-03-06*
