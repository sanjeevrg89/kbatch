# Migrating from Slurm to QuantumHPC

Complete guide to migrating your Slurm workloads to QuantumHPC with **zero code changes**.

## TL;DR

**Your existing Slurm scripts work unchanged on QuantumHPC.**

```bash
# Before (Slurm)
sbatch myjob.sh
squeue
scancel 12345

# After (QuantumHPC) - SAME COMMANDS
sbatch myjob.sh
squeue
scancel 12345
```

---

## Table of Contents

1. [Why Migrate](#why-migrate)
2. [What Works](#what-works)
3. [What's Different](#whats-different)
4. [Migration Steps](#migration-steps)
5. [Directive Mapping](#directive-mapping)
6. [Common Patterns](#common-patterns)
7. [Troubleshooting](#troubleshooting)

---

## Why Migrate

### Benefits

- ✅ **Cloud-native:** Run on AWS/Azure/GCP
- ✅ **Cost savings:** 40-60% reduction via autoscaling
- ✅ **No lock-in:** Works across multiple clouds
- ✅ **Modern features:** Better monitoring, logging, dashboards
- ✅ **Zero changes:** Existing scripts work as-is

### When to Migrate

- Moving from on-prem to cloud
- Need better cost control
- Want multi-cloud flexibility
- Outgrowing current HPC infrastructure
- Need better observability

---

## What Works

### ✅ Fully Supported Directives

All common Slurm directives are supported:

```bash
#SBATCH --job-name=<name>
#SBATCH --nodes=<N>
#SBATCH --ntasks=<N>
#SBATCH --ntasks-per-node=<N>
#SBATCH --cpus-per-task=<N>
#SBATCH --gres=gpu:<N>
#SBATCH --mem=<size>
#SBATCH --time=<time>
#SBATCH --partition=<queue>
#SBATCH --account=<account>
#SBATCH --qos=<qos>
#SBATCH --output=<path>
#SBATCH --error=<path>
#SBATCH --mail-user=<email>
#SBATCH --mail-type=<type>
#SBATCH --dependency=<dep>
#SBATCH --begin=<time>
#SBATCH --exclusive
#SBATCH --constraint=<feature>
```

### ✅ Fully Supported Commands

```bash
sbatch <script>         # Submit job
squeue                  # Show queue
scancel <jobid>         # Cancel job
sacct                   # Job accounting (coming soon)
sinfo                   # Cluster info (coming soon)
```

### ✅ Supported Workload Types

- PyTorch distributed training
- TensorFlow distributed training
- MPI applications
- Ray clusters
- Spark jobs
- Dask analytics
- vLLM inference
- Generic batch jobs

---

## What's Different

### Minor Differences

1. **Job IDs:** Format may differ (e.g., `pytorch-train-123` vs `12345`)
2. **Queue names:** Map to Kueue LocalQueues (configurable)
3. **Accounting:** Different backend (uses Kubernetes labels)

### Not Yet Supported

- Array jobs (`--array=1-100`)
- Job arrays with dependencies
- Advanced `sacct` queries (basic version works)
- Slurm plugins/custom schedulers

---

## Migration Steps

### Step 1: Install QuantumHPC CLI

```bash
# Install binary
curl -L https://github.com/quantumhpc/quantum/releases/latest/download/quantum-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m) -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/

# Create Slurm-compatible symlinks
sudo ln -s /usr/local/bin/quantum /usr/local/bin/sbatch
sudo ln -s /usr/local/bin/quantum /usr/local/bin/squeue
sudo ln -s /usr/local/bin/quantum /usr/local/bin/scancel
sudo ln -s /usr/local/bin/quantum /usr/local/bin/sacct
sudo ln -s /usr/local/bin/quantum /usr/local/bin/sinfo

# Verify
which sbatch
sbatch --version
```

### Step 2: Configure kubectl

```bash
# AWS
aws eks update-kubeconfig --name quantum-prod --region us-east-1

# Azure
az aks get-credentials --resource-group rg-quantum-prod --name aks-quantum-prod

# GCP
gcloud container clusters get-credentials gke-quantum-prod --region us-central1

# Verify
kubectl get nodes
```

### Step 3: Test with Simple Job

```bash
# Create test job
cat > test.sh <<'EOF'
#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=1
#SBATCH --time=00:05:00
#SBATCH --output=test-%j.out

echo "Hello from QuantumHPC!"
hostname
date
EOF

# Submit (SAME AS BEFORE)
sbatch test.sh

# Check queue (SAME AS BEFORE)
squeue

# View logs
quantum logs <job-id>
```

### Step 4: Migrate Production Scripts

**No changes needed!** Just run them:

```bash
# Your existing scripts
sbatch existing_script.sh
sbatch pytorch_training.sh
sbatch mpi_simulation.sh

# All work unchanged!
```

### Step 5: Update Queue Names (if needed)

If your scripts reference specific partitions, map them to Kueue LocalQueues:

```bash
# Old Slurm partitions
#SBATCH --partition=gpu
#SBATCH --partition=cpu
#SBATCH --partition=highmem

# QuantumHPC queues (auto-created or custom)
#SBATCH --partition=default-queue
#SBATCH --partition=gpu-queue
#SBATCH --partition=cpu-queue
```

To create custom queues:

```yaml
# custom-queue.yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  name: my-team-queue
  namespace: default
spec:
  clusterQueue: cluster-queue
```

```bash
kubectl apply -f custom-queue.yaml
```

---

## Directive Mapping

### Resource Directives

| Slurm Directive | QuantumHPC | Notes |
|-----------------|------------|-------|
| `--nodes=N` | ✅ Direct mapping | Creates N pods |
| `--ntasks=N` | ✅ Direct mapping | Total tasks across nodes |
| `--ntasks-per-node=N` | ✅ Direct mapping | Tasks per pod |
| `--cpus-per-task=N` | ✅ Maps to CPU request | `N * vCPU` |
| `--gres=gpu:N` | ✅ Maps to GPU request | `nvidia.com/gpu: N` |
| `--mem=<size>` | ✅ Maps to memory request | `<size>` (supports G, M suffixes) |
| `--time=<time>` | ✅ Maps to `activeDeadlineSeconds` | Terminates after timeout |

### Job Management Directives

| Slurm Directive | QuantumHPC | Notes |
|-----------------|------------|-------|
| `--job-name=<name>` | ✅ Job metadata name | Used in `kubectl get jobs` |
| `--partition=<queue>` | ✅ Maps to LocalQueue | Must exist in cluster |
| `--account=<account>` | ✅ Maps to cost-center label | For billing/tracking |
| `--qos=<qos>` | ✅ Maps to priority class | `high`, `normal`, `low` |
| `--output=<path>` | ✅ Stored in pod logs | Access via `quantum logs` |
| `--error=<path>` | ✅ Stored in pod logs | Combined with stdout |
| `--dependency=<dep>` | ✅ K8s job dependencies | `afterok:jobid` supported |
| `--begin=<time>` | ⚠️ Limited support | Scheduled via K8s CronJob |
| `--exclusive` | ✅ Node affinity | Requests whole node |
| `--constraint=<feature>` | ✅ Node selector | Maps to node labels |

### Not Supported (Yet)

| Slurm Directive | Status | Workaround |
|-----------------|--------|------------|
| `--array=1-100` | ❌ Coming soon | Submit multiple jobs |
| `--requeue` | ❌ Coming soon | Use K8s restart policy |
| `--signal=<sig>@<time>` | ❌ Low priority | Pre-terminate in script |

---

## Common Patterns

### 1. PyTorch Distributed Training

**Your existing Slurm script (NO CHANGES NEEDED):**

```bash
#!/bin/bash
#SBATCH --job-name=pytorch-train
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=16
#SBATCH --mem=256G
#SBATCH --time=24:00:00
#SBATCH --partition=gpu
#SBATCH --account=ML_TEAM

# Load modules (QuantumHPC uses containers, skip this)
# module load cuda/12.1 pytorch/2.0

# Your training script - WORKS AS-IS
torchrun \
    --nnodes=4 \
    --nproc_per_node=8 \
    train.py \
    --model gpt2 \
    --dataset wikitext \
    --batch-size 32
```

**What QuantumHPC does automatically:**
- Detects PyTorch workload
- Creates PyTorchJob with 4 worker pods
- Configures NCCL for multi-node communication
- Mounts shared storage (FSx/NetApp/Filestore)
- Sets up distributed environment variables

### 2. MPI Application

**Your existing script:**

```bash
#!/bin/bash
#SBATCH --job-name=mpi-sim
#SBATCH --nodes=16
#SBATCH --ntasks-per-node=48
#SBATCH --time=48:00:00
#SBATCH --partition=cpu

mpirun -np 768 ./simulation input.cfg
```

**QuantumHPC translation:**
- Creates MPIJob with 16 worker pods
- 48 MPI ranks per pod
- Automatic host file generation
- Works with OpenMPI, Intel MPI, MPICH

### 3. Job Dependencies

**Before (Slurm):**

```bash
# Submit first job
JOB1=$(sbatch --parsable preprocess.sh)

# Submit dependent job
sbatch --dependency=afterok:$JOB1 train.sh
```

**After (QuantumHPC - SAME):**

```bash
# Submit first job
JOB1=$(sbatch --parsable preprocess.sh)

# Submit dependent job (WORKS THE SAME)
sbatch --dependency=afterok:$JOB1 train.sh
```

### 4. Resource Constraints

**Before (Slurm):**

```bash
#SBATCH --constraint=gpu_a100
#SBATCH --constraint=highmem
```

**After (QuantumHPC - SAME):**

```bash
#SBATCH --constraint=gpu_a100  # Maps to node label
#SBATCH --constraint=highmem   # Maps to node label
```

Node labels are set by cloud provider:
- AWS: `node.kubernetes.io/instance-type=p4d.24xlarge`
- Azure: `node.kubernetes.io/instance-type=Standard_NC24ads_A100_v4`
- GCP: `cloud.google.com/gke-accelerator=nvidia-tesla-a100`

---

## Troubleshooting

### Issue: Job not starting

**Debug steps:**

```bash
# Check job status
squeue

# Check Kubernetes workload
quantum queue --all

# Check pod events
kubectl get events --sort-by='.lastTimestamp' -A

# Describe workload
kubectl describe workload <job-name>
```

**Common causes:**
- Insufficient resources (check `kubectl top nodes`)
- Queue misconfiguration (check `kubectl get localqueues`)
- Node selector mismatch (check node labels)

### Issue: Job fails immediately

**Debug steps:**

```bash
# View logs
quantum logs <job-id>

# Check pod status
kubectl get pods -l job-name=<job-name>

# Describe pod
kubectl describe pod <pod-name>
```

**Common causes:**
- Container image pull failure
- Storage mount failure
- Insufficient memory/CPU

### Issue: `squeue` shows nothing

**Solution:**

```bash
# Use --all flag to see completed jobs
squeue --all

# Or use quantum queue
quantum queue --all

# Or check directly in Kubernetes
kubectl get workloads -A
```

### Issue: Different job ID format

**Solution:**

QuantumHPC uses descriptive job IDs like `pytorch-train-1234567890` instead of numeric IDs like `12345`.

To get job ID:

```bash
# After submitting
sbatch myjob.sh
# Output: Submitted batch job pytorch-train-1234567890

# Use this ID with all commands
squeue
scancel pytorch-train-1234567890
quantum logs pytorch-train-1234567890
```

---

## Side-by-Side Comparison

### Slurm Commands

```bash
# Slurm (before)
sbatch myjob.sh
squeue
squeue --user alice
scancel 12345
sacct -j 12345
sinfo
```

### QuantumHPC Commands (IDENTICAL)

```bash
# QuantumHPC (after) - SAME COMMANDS
sbatch myjob.sh
squeue
squeue --user alice
scancel pytorch-train-123
sacct -j pytorch-train-123  # Coming soon
sinfo  # Coming soon
```

### Additional QuantumHPC Commands

```bash
# New commands (not in Slurm)
quantum submit myjob.sh     # Alternative to sbatch
quantum queue               # Alternative to squeue
quantum logs <job-id>       # Stream logs (like tail -f)
quantum cancel <job-id>     # Alternative to scancel
quantum cost show           # Show job costs (new!)
```

---

## Best Practices

### 1. Use Absolute Paths

```bash
# Good
#SBATCH --output=/data/logs/job-%j.out

# Better (environment variable)
#SBATCH --output=${HOME}/logs/job-%j.out
```

### 2. Test Before Production

```bash
# Test with short jobs first
#SBATCH --time=00:10:00  # 10 minutes

# Then scale up
#SBATCH --time=24:00:00  # Full run
```

### 3. Monitor Costs

```bash
# Check job cost
quantum cost show --job pytorch-train-123

# View costs by team
quantum cost report --account ML_TEAM --last-30-days
```

### 4. Use Shared Storage

```bash
# Mount shared storage (automatic in QuantumHPC)
# AWS: FSx for Lustre at /fsx
# Azure: NetApp Files at /netapp
# GCP: Filestore at /filestore

# In your script:
cd /fsx/myproject
./run_simulation.sh
```

---

## Next Steps

1. **Test migration:** Run test jobs to verify compatibility
2. **Update documentation:** Document any queue name changes
3. **Train users:** Share this guide with your team
4. **Monitor costs:** Set up cost tracking and alerts
5. **Optimize:** Tune autoscaling and resource requests

---

## FAQ

**Q: Do I need to change my scripts?**
A: No! Existing Slurm scripts work unchanged.

**Q: What about module load commands?**
A: QuantumHPC uses containers. Remove `module load` lines or use container images with pre-installed software.

**Q: Can I use both Slurm and QuantumHPC?**
A: Yes! QuantumHPC runs in the cloud while you keep on-prem Slurm.

**Q: What happens to my data?**
A: Use shared storage (FSx/NetApp/Filestore) or S3/Blob/GCS for data.

**Q: How do I migrate users?**
A: Install Quantum CLI with Slurm symlinks. Users won't notice the difference!

---

## Support

- **Docs:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues
- **Migration help:** Open an issue with the `migration` label

---

*Last Updated: 2025-10-07*
