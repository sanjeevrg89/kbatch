# Phase 8: Cloud Provider Support - Research

**Researched:** 2026-03-05
**Domain:** SkyPilot multi-cloud deployment (AWS, GCP, Azure, GPU clouds, K8s, IBM, OCI)
**Confidence:** HIGH

## Summary

Phase 8 extends the existing Sky Pilot integration (built in Phase 7) to support all major cloud providers. The key finding is that **SkyPilot 0.10+ (July 2025) deprecated `--cloud`/`--region`/`--zone` flags in favor of a unified `--infra` flag**. This means the Phase 7 context decisions about `--cloud` and `--region` flags need to be implemented as `--infra` instead, or mapped to the `--infra` format internally.

The existing codebase has three gaps that Phase 8 must fill: (1) the YAML generator does not emit any `infra`/`cloud` field -- there is no way to target a specific cloud, (2) the Runner.Launch() does not pass any cloud/infra flags to `sky launch`, and (3) the GPU type is not captured from HPC scripts (the Slurm gres regex only captures count, not type like `a100`).

SkyPilot natively supports all required clouds: `aws`, `gcp`, `azure`, `oci`, `ibm`, `lambda`, `runpod`, `coreweave`, and `kubernetes`. The work is primarily plumbing these through the existing convert/yamlgen/runner pipeline and adding per-cloud validation and documentation.

**Primary recommendation:** Use SkyPilot's `infra` field (YAML) and `--infra` flag (CLI) as the unified mechanism. Map user-facing `--cloud` and `--region` flags to the `infra` format (`cloud/region`) internally for backward compatibility with Phase 7 design decisions.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| SkyPilot | 0.11+ | Multi-cloud orchestration | Project already uses it; supports all target clouds |
| cobra | existing | CLI flags | Already used for deploy/sky-config commands |
| gopkg.in/yaml.v3 | existing | YAML generation | Already used for Sky Pilot YAML output |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| sky CLI | 0.11+ | Subprocess execution | All cloud operations via Runner |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `--infra` unified flag | Separate `--cloud`/`--region` flags | `--infra` is the current SkyPilot standard; old flags deprecated in 0.10 |
| SkyPilot for all clouds | Direct cloud SDKs | SkyPilot abstracts all clouds; direct SDKs would be massive scope creep |

**Installation:**
```bash
pip install "skypilot[aws,gcp,azure,oci,ibm,lambda,runpod,coreweave,kubernetes]"
```

## Architecture Patterns

### Current Code Structure (Phase 7)
```
pkg/hpcparser/skypilot/
  convert.go      # JobSpec -> SkyTask (no cloud field)
  resources.go    # Resource mapping (GPU count only, no type)
  yamlgen.go      # SkyTask -> YAML (no infra field)
  runner.go       # sky CLI subprocess (no --infra flag)
  errors.go       # Error types

cmd/hpcparser/
  deploy.go       # deploy command (no --cloud/--infra flag)
  skyconfig.go    # sky-config command (no --cloud/--infra flag)
```

### Changes Required for Phase 8

**Pattern 1: Add `infra` field to SkyTask and YAML generation**
```go
// In yamlgen.go SkyTask struct - add Infra field
type SkyTask struct {
    Name      string
    NumNodes  int
    Resources SkyResources
    Infra     string // NEW: "aws", "gcp/us-east-1", "kubernetes", etc.
    // ... existing fields
}

// In BuildYAMLDocument - emit infra under resources
// resources:
//   infra: aws/us-west-2
//   cpus: 4+
//   accelerators: A100:2
```

**Pattern 2: Map --cloud/--region to --infra format**
```go
// User provides: --cloud aws --region us-west-2
// Internal mapping: infra = "aws/us-west-2"
// Passed to sky launch as: --infra aws/us-west-2
// Or embedded in YAML as: resources.infra: aws/us-west-2

func BuildInfraString(cloud, region string) string {
    if region != "" {
        return cloud + "/" + region
    }
    return cloud
}
```

**Pattern 3: GPU type mapping for accelerators**
```go
// Current: GPU:2 (generic)
// Needed:  A100:2 or H100:4 (typed)

// Map HPC GPU type names to SkyPilot accelerator names
var gpuTypeMap = map[string]string{
    "a100":     "A100",
    "a100-80g": "A100-80GB",
    "h100":     "H100",
    "h100-sxm": "H100-SXM",
    "v100":     "V100",
    "l4":       "L4",
    "l40s":     "L40S",
    "t4":       "T4",
    "a10g":     "A10G",
    // Fall back to GPU:N if type unknown
}
```

**Pattern 4: Runner.Launch with --infra flag**
```go
func (r *Runner) Launch(yamlPath, clusterName string, dryRun bool, infra string) error {
    args := []string{"launch", yamlPath, "-c", clusterName, "--yes"}
    if infra != "" {
        args = append(args, "--infra", infra)
    }
    if dryRun {
        args = append(args, "--dryrun")
    }
    args = append(args, "--down")
    return r.runStreaming(args...)
}
```

### Anti-Patterns to Avoid
- **Don't build cloud-specific provisioning logic:** SkyPilot handles all cloud API calls. Our job is to pass the right YAML/flags.
- **Don't validate cloud credentials in hpcparser:** Let `sky check` and `sky launch` handle credential validation and report errors.
- **Don't build cost comparison:** SkyPilot has its own optimizer. The CONTEXT.md explicitly says not to do this.
- **Don't duplicate K8s resource translation:** SkyPilot handles K8s pod specs internally.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Cloud authentication | Credential management | SkyPilot handles auth via cloud SDK configs | Each cloud has different auth; SkyPilot abstracts it |
| Instance type selection | Instance picker | SkyPilot auto-selects based on resource spec | SkyPilot has a catalog of all instance types |
| Region availability | Availability checker | SkyPilot failover across regions | SkyPilot handles region failover natively |
| K8s pod spec generation | Pod template builder | SkyPilot K8s backend | SkyPilot translates YAML to K8s resources |
| GPU pricing comparison | Cost calculator | SkyPilot optimizer | CONTEXT.md explicitly says don't build this |
| Spot/preemptible logic | Spot bidding | SkyPilot `use_spot` field | SkyPilot handles spot lifecycle |

**Key insight:** Phase 8 is a thin plumbing layer. We add flags, update YAML generation, and validate. SkyPilot does the heavy lifting for every cloud.

## Common Pitfalls

### Pitfall 1: Using deprecated --cloud/--region flags
**What goes wrong:** SkyPilot 0.10+ deprecated `--cloud` and `--region` in favor of `--infra`. Using old flags may produce deprecation warnings or fail in future versions.
**Why it happens:** Phase 7 design decisions referenced `--cloud` and `--region` flags based on older SkyPilot docs.
**How to avoid:** Use `--infra` internally. Map user-facing `--cloud`/`--region` to `infra` format. Emit `infra` field in YAML, not `cloud`/`region`.
**Warning signs:** Deprecation warnings in sky CLI output.

### Pitfall 2: GPU type regex gap in Slurm parser
**What goes wrong:** Current gres regex `(?:gpu:)?(\d+)` fails to match `--gres=gpu:a100:2` because `a100` is not a digit.
**Why it happens:** Phase 7 only captured GPU count, not type.
**How to avoid:** Update gres regex to capture optional GPU type: `--gres=gpu[:type]:count`. Add `GpuType` field to IR Resources struct.
**Warning signs:** GPU type information lost during parsing; all GPUs mapped as generic `GPU:N`.

### Pitfall 3: Assuming cloud credentials exist
**What goes wrong:** `sky launch --infra aws` fails if AWS credentials not configured.
**Why it happens:** Users may not have all clouds configured.
**How to avoid:** Before launch, suggest `sky check` to verify cloud credentials. Show clear error message with setup instructions per cloud.
**Warning signs:** Opaque subprocess errors from sky CLI.

### Pitfall 4: CoreWeave is Kubernetes-based, not a standalone cloud
**What goes wrong:** Treating CoreWeave as `--infra coreweave` when it may need K8s context setup.
**Why it happens:** CoreWeave uses Kubernetes (CKS) as its interface but is listed as a separate cloud in SkyPilot.
**How to avoid:** SkyPilot does support `coreweave` as a cloud identifier. Trust SkyPilot's handling. Document that CoreWeave requires CKS kubeconfig setup.
**Warning signs:** Users confused about CoreWeave vs generic K8s setup.

### Pitfall 5: On-prem K8s path warnings
**What goes wrong:** HPC scripts reference paths like `/scratch/user/data` that don't exist on K8s pods.
**Why it happens:** On-prem K8s doesn't have the same filesystem as HPC clusters.
**How to avoid:** When `--infra kubernetes`, warn about absolute paths in script body that may not exist. The CONTEXT.md says to warn, not auto-map PVCs.
**Warning signs:** Jobs fail silently due to missing paths.

## Code Examples

### SkyPilot Cloud Identifiers (verified from docs)
```
# Major clouds
aws, gcp, azure, oci, ibm

# GPU clouds
lambda, runpod, coreweave

# On-prem / self-managed
kubernetes

# Infra format examples
aws                      # Any AWS region
aws/us-east-1            # Specific region
aws/us-east-1/us-east-1a # Specific zone
aws/*/us-east-1a         # Wildcard region
k8s                      # Any K8s context
k8s/my-cluster-context   # Specific K8s context
```
Source: https://docs.skypilot.co/en/stable/reference/yaml-spec.html

### SkyPilot YAML with infra field
```yaml
# Generated by hpcparser
resources:
  infra: aws/us-west-2
  cpus: 4+
  memory: 16GB
  accelerators: A100:2
  disk_size: 256
  autostop:
    idle_minutes: 60
    down: true

num_nodes: 1

envs:
  MY_VAR: value

run: |
  python train.py
```
Source: https://docs.skypilot.co/en/stable/reference/yaml-spec.html

### SkyPilot GPU Accelerator Names (verified)
```
# Common accelerators (case-sensitive in YAML)
A100, A100-80GB, A100-80GB-SXM, H100, H100-SXM, H200
V100, T4, L4, L40, L40S
A10, A10G, A40, A6000

# RTX series
RTX3090, RTX4090, RTX6000-Ada

# Format in YAML: TYPE:COUNT
accelerators: A100:4
accelerators: H100:8
```
Source: https://docs.skypilot.co/en/stable/compute/gpus.html

### Slurm gres format (for GPU type extraction)
```bash
# Slurm gres formats that exist in the wild:
#SBATCH --gres=gpu:2           # count only
#SBATCH --gres=gpu:a100:2      # type:count
#SBATCH --gres=gpu:nvidia_a100:4  # vendor_type:count
#SBATCH --gres=gpu:v100-32g:1  # type-variant:count

# Updated regex should capture: gpu[:TYPE]:COUNT
# Regex: `#SBATCH\s+--gres\s*=?\s*gpu(?::([a-zA-Z0-9_-]+))?:(\d+)`
# Group 1: optional GPU type (a100, v100-32g, nvidia_a100)
# Group 2: GPU count
```

### Per-cloud credential setup references
```
# AWS: ~/.aws/credentials or AWS_ACCESS_KEY_ID env vars
# GCP: gcloud auth login + application-default credentials
# Azure: az login
# OCI: ~/.oci/config
# IBM: ~/.ibm/credentials.yaml (IAM API key + resource group ID)
# Lambda: LAMBDA_API_KEY env var
# RunPod: RUNPOD_API_KEY env var
# CoreWeave: kubeconfig for CKS cluster + ~/.coreweave/ for object storage
# Kubernetes: ~/.kube/config (kubeconfig)

# Verify all configured clouds:
sky check
```
Source: https://docs.skypilot.co/en/stable/getting-started/installation.html

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `--cloud aws --region us-east-1` | `--infra aws/us-east-1` | SkyPilot 0.10 (Jul 2025) | Must update CLI flag design from Phase 7 |
| YAML `cloud: aws` + `region: us-east-1` | YAML `infra: aws/us-east-1` | SkyPilot 0.10 (Jul 2025) | Must use `infra` field in YAML generation |
| Separate cloud/region/zone fields | Unified `infra` string | SkyPilot 0.10 (Jul 2025) | Simplifies our code -- one field instead of three |
| CoreWeave via generic K8s | CoreWeave as first-class cloud | SkyPilot ~0.9+ | `--infra coreweave` works directly |

**Deprecated/outdated:**
- `--cloud` CLI flag: Deprecated in SkyPilot 0.10, replaced by `--infra`
- `--region` CLI flag: Deprecated in SkyPilot 0.10, replaced by `--infra`
- `--zone` CLI flag: Deprecated in SkyPilot 0.10, replaced by `--infra`
- YAML `cloud:` field: Deprecated, replaced by `infra:` under resources
- YAML `region:` field: Deprecated, replaced by `infra:` under resources

## Open Questions

1. **Backward compatibility of --cloud/--region flags in SkyPilot**
   - What we know: SkyPilot 0.10 deprecated these flags. Current stable docs (0.11) don't list them.
   - What's unclear: Whether they still work as aliases or error out. The deprecation note says "deprecated" not "removed."
   - Recommendation: Use `--infra` exclusively. If users have older SkyPilot, they get an error telling them to upgrade. This is safer than maintaining two code paths.

2. **IR GpuType field scope**
   - What we know: The IR `Resources` struct has `GpuCount int` but no `GpuType string`. HPC scripts like Slurm do specify GPU types (`--gres=gpu:a100:2`).
   - What's unclear: Whether adding `GpuType` to IR affects parsers beyond Slurm (PBS, LSF, etc.).
   - Recommendation: Add `GpuType string` to IR Resources. Update Slurm gres regex. Other parsers can leave it empty (falls back to `GPU:N`).

3. **Oracle Cloud identifier**
   - What we know: SkyPilot uses `oci` for Oracle Cloud Infrastructure.
   - What's unclear: The requirement says "Oracle Cloud" -- confirm this means OCI specifically.
   - Recommendation: Use `oci` as the identifier. Document as "Oracle Cloud Infrastructure (OCI)".

## Sources

### Primary (HIGH confidence)
- SkyPilot installation docs: https://docs.skypilot.co/en/stable/getting-started/installation.html - Cloud identifiers, pip extras
- SkyPilot YAML spec: https://docs.skypilot.co/en/stable/reference/yaml-spec.html - `infra` field format, resources schema
- SkyPilot CLI reference: https://docs.skypilot.co/en/stable/reference/cli.html - `--infra` flag, no `--cloud`/`--region`
- SkyPilot GPU docs: https://docs.skypilot.co/en/stable/compute/gpus.html - Accelerator names
- SkyPilot 0.10 blog: https://blog.skypilot.co/announcing-skypilot-0.10.0/ - `--infra` introduction, deprecation of `--cloud`

### Secondary (MEDIUM confidence)
- CoreWeave SkyPilot guide: https://docs.coreweave.com/docs/products/cks/tutorials/skypilot - CoreWeave setup
- SkyPilot K8s docs: https://docs.skypilot.co/en/latest/reference/kubernetes/kubernetes-setup.html - K8s setup

### Tertiary (LOW confidence)
- None

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - Verified from official SkyPilot docs, existing codebase confirms integration pattern
- Architecture: HIGH - Clear from reading existing codebase + SkyPilot YAML spec; changes are well-scoped
- Pitfalls: HIGH - Verified --infra deprecation from official docs; GPU regex gap confirmed from source code
- Cloud identifiers: HIGH - Verified from SkyPilot installation docs (all 18+ clouds listed)

**Research date:** 2026-03-05
**Valid until:** 2026-04-05 (SkyPilot stable, unlikely to change cloud identifiers soon)
