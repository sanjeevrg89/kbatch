# Migrating from LSF to QuantumHPC

Complete guide to migrating IBM Spectrum LSF workloads to QuantumHPC.

## TL;DR

**Your existing LSF scripts work with minimal changes on QuantumHPC.**

```bash
# Before (LSF)
bsub < myjob.sh
bjobs
bkill 12345

# After (QuantumHPC)
quantum submit myjob.sh
quantum queue
quantum cancel pytorch-train-12345
```

---

## Why Migrate

- ✅ **Move to cloud:** Run on AWS/Azure/GCP
- ✅ **Cost savings:** 40-60% reduction vs on-demand
- ✅ **Modern tooling:** Better observability and monitoring
- ✅ **No LSF license fees:** Open-source Kubernetes backend

---

## What Works

### ✅ Supported LSF Directives

```bash
#BSUB -J <name>                # Job name
#BSUB -n <N>                   # Number of tasks
#BSUB -R "span[ptile=<N>]"     # Tasks per node
#BSUB -gpu "num=<N>"           # GPUs
#BSUB -q <queue>               # Queue name
#BSUB -P <project>             # Project/account
#BSUB -W <time>                # Wall time (HH:MM)
#BSUB -o <path>                # Output file
#BSUB -e <path>                # Error file
#BSUB -R "rusage[mem=<size>]"  # Memory
#BSUB -w "<dependency>"        # Job dependency
#BSUB -B                       # Email on start
#BSUB -N                       # Email on completion
#BSUB -u <email>               # Email address
#BSUB -x                       # Exclusive node
```

---

## Directive Mapping

| LSF Directive | QuantumHPC Equivalent | Notes |
|---------------|----------------------|-------|
| `#BSUB -J <name>` | `--job-name=<name>` | Direct mapping |
| `#BSUB -n <N>` | `--ntasks=<N>` | Total tasks |
| `#BSUB -R "span[ptile=<N>]"` | `--ntasks-per-node=<N>` | Tasks per node |
| `#BSUB -gpu "num=<N>"` | `--gres=gpu:<N>` | GPUs per node |
| `#BSUB -q <queue>` | `--partition=<queue>` | Queue mapping |
| `#BSUB -P <project>` | `--account=<project>` | Cost tracking |
| `#BSUB -W <HH:MM>` | `--time=<HH:MM:SS>` | Wall time |
| `#BSUB -o <path>` | `--output=<path>` | Stdout |
| `#BSUB -e <path>` | `--error=<path>` | Stderr |
| `#BSUB -R "rusage[mem=<N>]"` | `--mem=<N>` | Memory request |
| `#BSUB -x` | `--exclusive` | Exclusive node |

---

## Migration Steps

### Step 1: Install QuantumHPC CLI

```bash
# Install
curl -L https://github.com/quantumhpc/quantum/releases/latest/download/quantum-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m) -o quantum
chmod +x quantum
sudo mv quantum /usr/local/bin/

# Verify
quantum --version
```

### Step 2: Convert Scripts (Automatic)

**QuantumHPC auto-detects LSF scripts!** No conversion needed.

```bash
# Your existing LSF script
cat myjob.sh
#!/bin/bash
#BSUB -J pytorch-train
#BSUB -n 32
#BSUB -R "span[ptile=8]"
#BSUB -gpu "num=8:mode=exclusive_process"
#BSUB -q gpu_queue
#BSUB -W 02:30
#BSUB -P ML_PROJECT

python train.py

# Submit directly (QuantumHPC auto-detects LSF format)
quantum submit myjob.sh
```

### Step 3: Update Commands

| LSF Command | QuantumHPC Equivalent |
|-------------|----------------------|
| `bsub < job.sh` | `quantum submit job.sh` |
| `bjobs` | `quantum queue` |
| `bjobs -u alice` | `quantum queue --user alice` |
| `bjobs -q gpu` | `quantum queue --partition gpu` |
| `bkill 12345` | `quantum cancel <job-id>` |
| `bhist` | `quantum queue --all` |
| `bpeek 12345` | `quantum logs <job-id>` |

---

## Examples

### Example 1: PyTorch Training

**LSF script (works as-is):**

```bash
#!/bin/bash
#BSUB -J pytorch-train
#BSUB -n 32
#BSUB -R "span[ptile=8]"
#BSUB -gpu "num=8:mode=exclusive_process"
#BSUB -q gpu_queue
#BSUB -W 02:30
#BSUB -P ML_PROJECT
#BSUB -o logs/train_%J.out
#BSUB -e logs/train_%J.err

torchrun --nnodes=4 --nproc_per_node=8 train.py
```

**Submit:**

```bash
quantum submit pytorch_train.sh
```

### Example 2: MPI Job

**LSF script:**

```bash
#!/bin/bash
#BSUB -J mpi-sim
#BSUB -n 768
#BSUB -R "span[ptile=48]"
#BSUB -W 48:00
#BSUB -q cpu_queue

mpirun -np 768 ./simulation
```

**Submit:**

```bash
quantum submit mpi_sim.sh
```

### Example 3: Job Array (Alternative)

**LSF arrays not supported yet. Workaround:**

```bash
# Instead of: bsub -J "job[1-100]" < script.sh

# Use loop:
for i in {1..100}; do
  quantum submit script.sh
done
```

---

## Differences from LSF

### Command Syntax

- **LSF:** `bsub < script.sh` or `bsub script.sh`
- **QuantumHPC:** `quantum submit script.sh`

### Job IDs

- **LSF:** Numeric (e.g., `12345`)
- **QuantumHPC:** Descriptive (e.g., `pytorch-train-1234567890`)

### Job Arrays

- **LSF:** `#BSUB -J "job[1-100]"`
- **QuantumHPC:** Not yet supported (submit multiple jobs)

### Resource Strings

LSF uses complex resource strings:
```bash
#BSUB -R "select[mem>64000] rusage[mem=64000] span[ptile=8]"
```

QuantumHPC uses simpler directives:
```bash
--mem=64G --ntasks-per-node=8
```

---

## Troubleshooting

### Issue: Script not recognized

**Solution:** Ensure #BSUB directives are at the top of the file

```bash
#!/bin/bash
#BSUB -J myjob    # ✅ Good
#BSUB -n 32

# Comments here

#BSUB -q gpu       # ❌ Too late, won't be parsed
```

### Issue: Queue not found

**Solution:** Map LSF queues to Kueue LocalQueues

```bash
# Check available queues
kubectl get localqueues -A

# Create custom queue if needed
kubectl apply -f - <<EOF
apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  name: gpu-queue
  namespace: default
spec:
  clusterQueue: cluster-queue
EOF
```

### Issue: Job stuck in pending

**Solution:** Check resource availability

```bash
# View queue status
quantum queue

# Check cluster resources
kubectl top nodes

# Describe workload
kubectl describe workload <job-name>
```

---

## Best Practices

1. **Test first:** Run small test jobs before production
2. **Update queues:** Map LSF queues to Kueue queues
3. **Use shared storage:** FSx/NetApp/Filestore instead of LSF file staging
4. **Monitor costs:** Use `quantum cost` commands

---

## Next Steps

1. Install QuantumHPC CLI
2. Test with sample job
3. Migrate production workloads
4. Update team documentation

---

## Support

- **Docs:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues

---

*Last Updated: 2025-10-07*
