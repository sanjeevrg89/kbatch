# Phase 8: Cloud Provider Support — Context

**Created:** 2026-03-05
**Phase goal:** Support all major clouds, GPU clouds, and on-prem Kubernetes clusters

## Testing Strategy

**Validation approach:** Real deployments — not just dry-run/YAML generation. Each cloud provider must be tested with actual job submission to verify end-to-end flow works.

**Cloud priority:** All clouds are equal. No first-class vs best-effort distinction. AWS, GCP, Azure, GPU clouds, K8s, IBM, Oracle all get the same level of support.

**CI tests:** Claude's discretion. Balance between CI feasibility (cloud credentials, cost) and coverage.

**Documentation:** Per-cloud setup guides. Each supported cloud gets its own guide explaining prerequisites, credentials setup, and example deployment.

## Cloud-Specific Hints

**Claude decides all.** Guiding principles:

- **Region/zone:** Let Sky Pilot auto-select by default. Add `--region` flag for explicit override. Keep it simple.
- **Cloud selection:** `--cloud` flag on deploy/sky-config commands. Sky Pilot already supports this natively.
- **Instance type hints:** Warn and skip for HPC-specific constraints (like `--constraint=skylake`). These don't map cleanly to cloud. Pass through what Sky Pilot understands.
- **Storage/disk:** Default generous disk size. Let Sky Pilot handle disk configuration. Don't over-engineer HPC scratch space mapping.

## GPU Cloud Handling

**Claude decides all.** Guiding principles:

- **GPU type mapping:** Map recognized GPU type names to Sky Pilot accelerator format (a100 → A100). Fall back to count-only if type is unrecognized. Sky Pilot handles the actual cloud-specific instance selection.
- **Pricing:** Don't build cost comparison into hpcparser. Sky Pilot has its own optimizer. Keep scope tight.
- **Multi-GPU/multi-node:** Map directly to Sky Pilot num_nodes + accelerators. Add warning about distributed job limitations on cloud (different from MPI/srun on HPC).
- **GPU memory:** Store as metadata/warning. Sky Pilot selects appropriate GPU variant based on accelerator name, not memory spec.

## On-Prem Kubernetes

**Claude decides all.** Guiding principles:

- **Cluster discovery:** Let Sky Pilot handle K8s integration. Sky Pilot already supports Kubernetes as a cloud backend via kubeconfig. Use `--cloud kubernetes` to target it.
- **Resource mapping:** Let Sky Pilot handle the K8s resource translation entirely. Don't duplicate Sky Pilot's K8s logic in hpcparser.
- **Namespace/context:** Use Sky Pilot's existing K8s configuration. Add flags only if Sky Pilot doesn't handle this natively.
- **Persistent storage:** Warn if script references paths that won't exist on K8s. Don't try to auto-map PVCs — that's site-specific configuration.

## Key Principle

**Lean on Sky Pilot.** Phase 7 built the Sky Pilot integration layer. Phase 8 should primarily ensure that Sky Pilot's multi-cloud support works correctly through our interface, add cloud-specific flags where needed, validate with real deployments, and provide per-cloud documentation. Avoid reimplementing what Sky Pilot already does.

## Deferred Ideas

None captured during discussion.
