# Phase 9: Deployment Features - Research

**Researched:** 2026-03-07
**Domain:** SkyPilot advanced deployment (cost optimization, spot instances, multi-node, lifecycle management)
**Confidence:** HIGH

## Summary

Phase 9 extends the existing SkyPilot integration (Runner, Convert, YAML generation) with five deployment capabilities: cloud auto-selection based on cost, spot/preemptible instance support, multi-node distributed jobs, job status monitoring, and job cancellation with cleanup. The existing codebase already wraps the core `sky` CLI commands (launch, status, cancel, logs, down) in `runner.go`, so this phase primarily adds new flags and YAML fields to the conversion pipeline, enhances the deploy summary with cost reasoning, and handles the `sky jobs launch` pathway for managed spot jobs.

SkyPilot natively handles most of the hard problems here: its optimizer already picks the cheapest cloud/region, `use_spot` enables spot instances, `num_nodes` is already mapped from HPC node counts, and `sky jobs launch` provides managed recovery from preemptions. The implementation work is mainly about surfacing these capabilities through the CLI flags and converting HPC concepts (srun, mpirun, module load) to cloud equivalents.

**Primary recommendation:** Lean heavily on SkyPilot's native capabilities. Add `use_spot` to SkyTask/YAML generation, expose `--spot` and `--max-cost` CLI flags, translate HPC distributed commands to torchrun/SkyPilot env vars in the script body, and enhance cancel to auto-teardown via `sky down`.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| SkyPilot CLI (`sky`) | 0.9+ | Cloud orchestration, cost optimization, spot management | Already integrated in Phase 7/8; its optimizer handles cloud selection natively |
| cobra | existing | CLI framework | Already used for deploy, status, cancel, logs commands |
| gopkg.in/yaml.v3 | existing | YAML generation with provenance comments | Already used in yamlgen.go |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| encoding/json | stdlib | Parsing `sky status` JSON output | For structured status parsing instead of raw streaming |
| text/tabwriter | stdlib | Formatted table output for status display | For custom status formatting |
| os/exec | stdlib | Subprocess execution | Already used in runner.go |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| CLI wrapping (`sky` subprocess) | SkyPilot Python SDK | Would require Python interop from Go; CLI wrapping is simpler and already established |
| Custom cost comparison | SkyPilot optimizer (built-in) | SkyPilot already selects cheapest; we just need to capture/display its reasoning |

## Architecture Patterns

### Recommended Changes to Existing Structure
```
pkg/hpcparser/skypilot/
├── convert.go       # Add spot fields, HPC command translation
├── yamlgen.go       # Add use_spot, job_recovery to YAML output
├── resources.go     # Add UseSpot, JobRecovery to SkyResources/SkyTask
├── runner.go        # Add JobsLaunch(), JobsQueue(), JobsCancel(); enhance Cancel+Down
├── runner_test.go   # Test new runner methods
├── cost.go          # NEW: cost display/reasoning helpers
└── distributed.go   # NEW: HPC command translation (srun->torchrun, module load stripping)

cmd/hpcparser/
├── deploy.go        # Add --spot, --max-cost, --prefer flags; show cost reasoning
├── status.go        # Enhanced status with cost tracking
├── cancel.go        # Add auto-teardown (cancel + down)
└── jobs.go          # NEW: `jobs` subcommand wrapping sky jobs queue/cancel
```

### Pattern 1: Spot Instance Support via SkyPilot Managed Jobs
**What:** Use `sky jobs launch` (not `sky launch`) when spot is enabled, so SkyPilot handles preemption recovery automatically.
**When to use:** Whenever `--spot` flag is passed or `use_spot: true` is in the YAML.
**Key distinction:** `sky launch --use-spot` creates an unmanaged cluster where preemptions must be handled manually. `sky jobs launch --use-spot` creates a managed job with automatic recovery. For HPC users who expect "submit and forget" behavior, managed jobs is the right path.

```go
// In runner.go - new method for managed spot jobs
func (r *Runner) JobsLaunch(yamlPath, jobName string, useSpot bool) error {
    args := []string{"jobs", "launch", yamlPath, "-n", jobName, "--yes"}
    if useSpot {
        args = append(args, "--use-spot")
    }
    return r.runStreaming(args...)
}
```

### Pattern 2: Cost Reasoning in Deploy Summary
**What:** Capture SkyPilot optimizer output during dry-run, parse the "Considered resources" table, and display the selection reasoning before confirmation.
**When to use:** Every deploy command should show why a particular cloud was chosen.
**Approach:** Run `sky launch --dryrun` first, capture its output which includes the optimizer table showing costs across clouds/regions, then display the cheapest selection with reasoning like "Selected aws/us-east-1 ($0.52/hr, A100 available)".

```go
// In deploy.go - enhanced summary
fmt.Fprintf(os.Stderr, "Cost:      $%.2f/hr (%s/%s, %s available)\n",
    hourlyRate, cloud, region, gpuType)
if spotEnabled {
    fmt.Fprintf(os.Stderr, "Spot:      Enabled (est. %.0f%% savings)\n", spotSavings)
}
```

### Pattern 3: HPC Command Translation for Distributed Jobs
**What:** Transform HPC-specific distributed commands (srun, mpirun) to cloud equivalents using SkyPilot environment variables.
**When to use:** When multi-node jobs contain `srun`, `mpirun`, `mpiexec`, or `module load` commands.
**Key insight:** SkyPilot provides `SKYPILOT_NODE_RANK`, `SKYPILOT_NODE_IPS`, `SKYPILOT_NUM_NODES`, and `SKYPILOT_NUM_GPUS_PER_NODE` environment variables. These map cleanly to torchrun arguments.

```go
// In distributed.go - translation patterns
// srun --ntasks-per-node=4 python train.py
// becomes:
// MASTER_ADDR=$(echo "$SKYPILOT_NODE_IPS" | head -n1)
// torchrun --nnodes=$SKYPILOT_NUM_NODES --nproc_per_node=4 \
//   --node_rank=${SKYPILOT_NODE_RANK} --master_addr=$MASTER_ADDR \
//   --master_port=8008 python train.py
```

### Pattern 4: Cancel with Auto-Teardown
**What:** When cancelling a job, also tear down the cluster to prevent orphan resources.
**When to use:** Always (per user decision in CONTEXT.md).
**Implementation:** Cancel the job first, then run `sky down` on the cluster.

```go
// In cancel.go - enhanced cancel with teardown
func cancelRun(cmd *cobra.Command, args []string) error {
    runner, err := requireSky()
    if err != nil { return err }

    clusterName := args[0]
    // Cancel the job
    if err := runner.Cancel(clusterName, jobID); err != nil {
        return err
    }
    // Auto-teardown
    fmt.Fprintln(os.Stderr, "Tearing down cluster to prevent orphan resources...")
    return runner.Down(clusterName)
}
```

### Anti-Patterns to Avoid
- **Building custom cloud cost comparison:** SkyPilot's optimizer already does this. Don't query cloud pricing APIs directly.
- **Reimplementing spot recovery:** SkyPilot managed jobs (`sky jobs launch`) handle this. Don't build custom preemption detection.
- **Stripping all HPC commands blindly:** Some HPC commands in script bodies are informational (comments). Only translate executable commands.
- **Blocking on `sky status` for polling:** Use `sky jobs queue` for managed jobs, not repeated `sky status` calls.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Cloud cost comparison | Custom pricing API queries | SkyPilot optimizer (automatic in `sky launch`) | SkyPilot already queries all configured clouds and picks cheapest |
| Spot preemption recovery | Custom preemption detection/restart | `sky jobs launch --use-spot` | Managed jobs handle cross-region/cross-cloud recovery automatically |
| Multi-node SSH setup | Custom node coordination | SkyPilot `num_nodes` + env vars | SkyPilot provisions nodes, sets up SSH, exposes SKYPILOT_NODE_* vars |
| GPU availability checking | Custom cloud API queries | SkyPilot `sky show-gpus` + optimizer | SkyPilot checks availability across all configured clouds |
| Cluster cleanup on failure | Custom resource tracking | `sky launch --down` + `sky down --purge` | SkyPilot tracks cluster state and handles cleanup |

**Key insight:** SkyPilot is designed to solve all five of these problems. The value-add from this tool is the HPC-to-cloud translation layer (parsing SBATCH/PBS scripts, mapping resources, translating commands), not reimplementing cloud orchestration.

## Common Pitfalls

### Pitfall 1: Using `sky launch --use-spot` Instead of `sky jobs launch`
**What goes wrong:** Spot preemptions kill the job permanently with no recovery. HPC users expect "submit and forget."
**Why it happens:** `sky launch --use-spot` is simpler but provides no managed recovery. Developers pick the simpler path.
**How to avoid:** Default to `sky jobs launch` when spot is enabled. Only use `sky launch --use-spot` for interactive/debug sessions.
**Warning signs:** Users reporting lost work after spot preemption.

### Pitfall 2: Not Handling the Cancel-Then-Down Race Condition
**What goes wrong:** Cancelling a job doesn't immediately free the cluster. If `sky down` is called too fast after `sky cancel`, the cluster might be in an inconsistent state.
**Why it happens:** `sky cancel` is async by default.
**How to avoid:** Use `sky cancel --no-async` to wait for cancellation to complete, then call `sky down`. Or simply call `sky down --yes` directly which cancels running jobs and tears down.
**Warning signs:** "Cluster not found" or "Cluster in transition" errors during teardown.

### Pitfall 3: Translating srun/mpirun Without Context
**What goes wrong:** Blindly replacing `srun` with `torchrun` breaks non-PyTorch workloads.
**Why it happens:** Not all distributed HPC jobs use PyTorch. Some use MPI for C/Fortran codes.
**How to avoid:** Warn about HPC commands (already done in convert.go) but don't auto-translate by default. Provide the translation as an opt-in feature or a suggestion in the warning message. For PyTorch-specific patterns (srun with python/torchrun), offer translation.
**Warning signs:** Translated scripts that fail because the replacement doesn't match the actual framework.

### Pitfall 4: Forgetting module load Has No Cloud Equivalent
**What goes wrong:** HPC scripts with `module load cuda/11.8` fail because clouds don't have environment modules.
**Why it happens:** Environment modules is an HPC-specific concept. Cloud VMs use different package management.
**How to avoid:** Strip `module load/purge/swap` commands. Replace with equivalent `setup` section commands (pip install, conda install, apt-get) or emit a warning with suggestions. The existing `hpcCommandPatterns` regex already detects these.
**Warning signs:** "module: command not found" errors in cloud job logs.

### Pitfall 5: Not Showing Cost Before Confirmation
**What goes wrong:** Users deploy without understanding the cost, get surprise bills.
**Why it happens:** The current deploy flow shows resources but not estimated hourly cost.
**How to avoid:** Run `sky launch --dryrun` to get optimizer output with cost estimates, display in the confirmation prompt.
**Warning signs:** User complaints about unexpected charges.

## Code Examples

### Adding Spot Support to SkyTask YAML Generation

```go
// Source: SkyPilot YAML spec (docs.skypilot.co/en/latest/reference/yaml-spec.html)

// Add to SkyResources struct in resources.go:
type SkyResources struct {
    Cpus         string
    Memory       string
    Accelerators string
    DiskSize     int
    UseSpot      bool   // NEW: whether to use spot instances
}

// Add to SkyTask struct in yamlgen.go:
type SkyTask struct {
    // ... existing fields ...
    JobRecovery *SkyJobRecovery // NEW: for managed spot jobs
}

type SkyJobRecovery struct {
    Strategy          string // "FAILOVER" or "EAGER_NEXT_REGION"
    MaxRestartsOnErr  int
}

// In BuildYAMLDocument, add after accelerators:
if task.Resources.UseSpot {
    addBoolPair(resNode, "use_spot", true)
    hasResources = true
}

// Add job_recovery under resources for managed jobs:
if task.JobRecovery != nil {
    recoveryNode := &yaml.Node{Kind: yaml.MappingNode}
    addScalarPair(recoveryNode, "strategy", task.JobRecovery.Strategy, "")
    if task.JobRecovery.MaxRestartsOnErr > 0 {
        addIntPair(recoveryNode, "max_restarts_on_errors",
            task.JobRecovery.MaxRestartsOnErr, "")
    }
    recoveryKey := &yaml.Node{Kind: yaml.ScalarNode, Value: "job_recovery"}
    resNode.Content = append(resNode.Content, recoveryKey, recoveryNode)
    hasResources = true
}
```

### Multi-Node Distributed Job Example (SkyPilot YAML Output)

```yaml
# Source: docs.skypilot.co/en/latest/running-jobs/distributed-jobs.html
# Generated by hpcparser from Slurm script
# Source: train.sbatch

name: distributed-training
num_nodes: 4

resources:
  accelerators: A100:8
  use_spot: true
  job_recovery:
    strategy: FAILOVER
    max_restarts_on_errors: 3

setup: |
  pip install torch torchvision

run: |
  MASTER_ADDR=$(echo "$SKYPILOT_NODE_IPS" | head -n1)
  torchrun \
    --nnodes=$SKYPILOT_NUM_NODES \
    --nproc_per_node=$SKYPILOT_NUM_GPUS_PER_NODE \
    --node_rank=${SKYPILOT_NODE_RANK} \
    --master_addr=$MASTER_ADDR \
    --master_port=8008 \
    train.py --batch-size 256
```

### Runner Methods for Managed Jobs

```go
// Source: docs.skypilot.co/en/latest/reference/cli.html

// JobsLaunch runs "sky jobs launch" for managed job submission (required for spot recovery).
func (r *Runner) JobsLaunch(yamlPath, jobName string, useSpot bool) error {
    args := []string{"jobs", "launch", yamlPath, "--yes"}
    if jobName != "" {
        args = append(args, "-n", jobName)
    }
    if useSpot {
        args = append(args, "--use-spot")
    }
    return r.runStreaming(args...)
}

// JobsQueue runs "sky jobs queue" to list managed jobs.
func (r *Runner) JobsQueue() error {
    return r.runStreaming("jobs", "queue")
}

// JobsCancel runs "sky jobs cancel" to cancel a managed job.
func (r *Runner) JobsCancel(jobID string) error {
    args := []string{"jobs", "cancel", jobID, "--yes"}
    return r.runStreaming(args...)
}
```

### Deploy Command with Cost Reasoning and Spot Flag

```go
// In cmd/hpcparser/deploy.go - new flags
var deploySpot bool
var deployMaxCost float64
var deployPrefer string

func init() {
    deployCmd.Flags().BoolVar(&deploySpot, "spot", false,
        "Use spot/preemptible instances for cost savings (managed recovery)")
    deployCmd.Flags().Float64Var(&deployMaxCost, "max-cost", 0,
        "Maximum hourly cost budget (skip deploy if exceeded)")
    deployCmd.Flags().StringVar(&deployPrefer, "prefer", "",
        "Preferred cloud order (e.g., 'aws,gcp')")
}

// Enhanced deploy summary output:
// === Deploy Summary ===
// Source:    train.sbatch (slurm)
// Cluster:   distributed-training
// Infra:     aws/us-east-1 (auto-selected, cheapest)
// Cost:      $3.06/hr on-demand | $0.92/hr spot (70% savings)
// Spot:      Enabled (managed recovery via sky jobs launch)
//
// Resources:
//   CPUs:          32+
//   Memory:        64GB
//   Accelerators:  A100:4
//   Nodes:         2
//   Autostop:      120 min (auto-down)
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `sky spot launch` | `sky jobs launch` | SkyPilot v0.6+ | Spot jobs renamed to "managed jobs"; CLI changed from `sky spot` to `sky jobs` |
| Manual spot recovery | Managed job auto-recovery | SkyPilot v0.5+ | SkyPilot handles preemption recovery across regions/clouds automatically |
| `resources.spot_recovery` | `resources.job_recovery` | SkyPilot v0.6+ | Field renamed; now supports `FAILOVER` and `EAGER_NEXT_REGION` strategies |
| No `--infra` flag | `--infra` flag on `sky launch` | SkyPilot v0.9+ | Unified cloud/region/zone specification in single flag |

**Deprecated/outdated:**
- `sky spot launch/queue/cancel`: Renamed to `sky jobs launch/queue/cancel` in v0.6+
- `resources.spot_recovery`: Renamed to `resources.job_recovery` in v0.6+
- Separate `--cloud` and `--region` flags: Merged into `--infra` flag

## Open Questions

1. **Capturing SkyPilot optimizer output programmatically**
   - What we know: `sky launch --dryrun` prints a "Considered resources" table to stdout/stderr with cost info
   - What's unclear: Whether there's a structured (JSON) output mode for the optimizer table, or if we need to parse text output
   - Recommendation: Start with parsing `--dryrun` text output. If fragile, use `sky show-gpus --cloud <cloud>` for pricing data and build the comparison table ourselves

2. **Managed jobs vs cluster jobs for non-spot deploys**
   - What we know: `sky jobs launch` works for both spot and on-demand. `sky launch` creates interactive clusters.
   - What's unclear: Whether non-spot "fire and forget" jobs should also use `sky jobs launch` for consistency
   - Recommendation: Use `sky jobs launch` for spot deploys, `sky launch --down` for on-demand deploys (current behavior). This preserves the existing SSH-able cluster for debugging.

3. **Cost tracking over time**
   - What we know: SkyPilot shows hourly rate during launch. No built-in cost tracking/reporting CLI for historical jobs.
   - What's unclear: Whether to implement cost tracking in our tool or rely on cloud provider consoles
   - Recommendation: Show estimated hourly cost at deploy time. Don't build cost tracking -- cloud provider billing consoles are authoritative.

## Sources

### Primary (HIGH confidence)
- SkyPilot managed jobs docs: https://docs.skypilot.co/en/latest/examples/managed-jobs.html - spot recovery, `sky jobs` CLI, checkpointing
- SkyPilot distributed jobs docs: https://docs.skypilot.co/en/latest/running-jobs/distributed-jobs.html - num_nodes, env vars, torchrun example
- SkyPilot YAML spec: https://docs.skypilot.co/en/latest/reference/yaml-spec.html - use_spot, job_recovery, num_nodes fields
- SkyPilot CLI reference: https://docs.skypilot.co/en/latest/reference/cli.html - sky launch/jobs/status/cancel/down flags
- Existing codebase: runner.go, convert.go, yamlgen.go, resources.go, deploy.go, status.go, cancel.go, logs.go

### Secondary (MEDIUM confidence)
- SkyPilot auto-provisioning docs: https://docs.skypilot.co/en/v0.5.0/examples/auto-failover.html - optimizer behavior
- SkyPilot blog: https://blog.skypilot.co/announcing-skypilot-0.6/ - managed jobs rename from spot jobs

### Tertiary (LOW confidence)
- SkyPilot optimizer output format: Based on GitHub issues and blog screenshots. Exact parsing may need runtime verification.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - SkyPilot is already integrated, just extending existing patterns
- Architecture: HIGH - Clear extension points in existing code (runner.go, convert.go, yamlgen.go, CLI commands)
- Pitfalls: HIGH - Well-documented in SkyPilot docs (managed vs unmanaged spot, command translation)
- Cost display: MEDIUM - Optimizer output parsing approach needs runtime verification
- HPC command translation: MEDIUM - Translation patterns clear for PyTorch but uncertain for non-PyTorch MPI workloads

**Research date:** 2026-03-07
**Valid until:** 2026-04-07 (SkyPilot is relatively stable; major version changes unlikely in 30 days)
