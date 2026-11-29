# Cloud Deployment with SkyPilot

kbatch integrates with [SkyPilot](https://skypilot.readthedocs.io/) to deploy HPC job scripts directly to AWS, GCP, Azure, or Kubernetes clusters without manually writing cloud configs.

## Prerequisites

Install SkyPilot:

```bash
pip install "skypilot[aws,gcp,azure]"
```

Verify:

```bash
sky check
```

Configure at least one cloud provider credential (AWS, GCP, or Azure).

## Deploy a Script

```bash
kbatch deploy job.sh
```

This:

1. Parses the HPC script (auto-detects scheduler)
2. Maps resources to SkyPilot equivalents (CPUs, memory, GPUs)
3. Shows a resource summary with warnings
4. Prompts for confirmation
5. Launches via `sky launch`

## Dry Run

See what would happen without launching:

```bash
kbatch deploy job.sh --dry-run
```

Output includes the generated SkyPilot YAML and resource summary.

## Target a Specific Cloud

```bash
kbatch deploy job.sh --infra aws
kbatch deploy job.sh --infra gcp/us-central1
kbatch deploy job.sh --infra azure
kbatch deploy job.sh --infra kubernetes
```

Without `--infra`, SkyPilot picks the cheapest cloud that meets resource requirements.

## Spot Instances

Use spot/preemptible instances for cost savings. SkyPilot manages automatic recovery on preemption.

```bash
kbatch deploy job.sh --spot
```

Set a budget limit:

```bash
kbatch deploy job.sh --spot --max-cost 2.50
```

This caps the hourly cost at $2.50.

## Named Clusters

```bash
kbatch deploy job.sh --cluster my-training
```

If omitted, the cluster name is derived from the job name.

## Generate SkyPilot YAML Only

If you want the YAML without launching:

```bash
kbatch sky-config job.sh > task.yaml
```

Then launch manually:

```bash
sky launch task.yaml
```

Target a specific infrastructure:

```bash
kbatch sky-config job.sh --infra aws > task.yaml
```

## Monitor Running Jobs

Check cluster status:

```bash
kbatch status              # All clusters
kbatch status my-training  # Specific cluster
```

View logs:

```bash
kbatch logs my-training    # Show logs
kbatch logs my-training -f # Stream logs in real-time
```

## Cancel and Tear Down

Tear down a cluster (cancels running jobs):

```bash
kbatch cancel my-training
```

Cancel jobs but keep the cluster alive:

```bash
kbatch cancel my-training --no-teardown
```

Cancel a specific job:

```bash
kbatch cancel my-training 42 --no-teardown
```

## Managed Spot Jobs

Jobs launched with `--spot` are managed spot jobs. They have their own queue:

```bash
kbatch jobs              # Show managed job queue
kbatch jobs queue        # Same as above
kbatch jobs cancel 42    # Cancel managed job 42
```

## Resource Mapping

| HPC Directive | SkyPilot Equivalent |
|---------------|---------------------|
| `--nodes=N` | `num_nodes: N` |
| `--cpus-per-task=N` | `cpus: N+` |
| `--mem=XG` | `memory: X+` |
| `--gres=gpu:TYPE:N` | `accelerators: TYPE:N` |
| `--time=HH:MM:SS` | (duration metadata, not enforced) |
| `--partition=X` | (mapped via cloud selection) |

## Example: Full Workflow

```bash
# 1. Parse and inspect
kbatch parse train.sh --format yaml

# 2. Preview cloud deployment
kbatch deploy train.sh --dry-run

# 3. Deploy to cheapest cloud with spot instances
kbatch deploy train.sh --spot

# 4. Monitor
kbatch status
kbatch logs my-training -f

# 5. Tear down when done
kbatch cancel my-training
```

## Next Steps

- [Slurm to Kubernetes](slurm-to-kubernetes.md) -- direct K8s manifest generation
- [CLI Reference](../reference/cli.md) -- full deploy, status, logs, cancel flags
