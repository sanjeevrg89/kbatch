# Migrating from PBS/Torque to QuantumHPC

Guide to migrating PBS Pro and Torque workloads to QuantumHPC.

## TL;DR

**Your existing PBS scripts work on QuantumHPC with auto-detection.**

```bash
# Before (PBS)
qsub myjob.sh
qstat
qdel 12345

# After (QuantumHPC)
quantum submit myjob.sh
quantum queue
quantum cancel <job-id>
```

---

## Supported PBS Directives

```bash
#PBS -N <name>                 # Job name
#PBS -l select=<N>:ncpus=<N>:ngpus=<N>  # Resources
#PBS -l walltime=<time>        # Wall time
#PBS -q <queue>                # Queue name
#PBS -A <account>              # Project/account
#PBS -o <path>                 # Output file
#PBS -e <path>                 # Error file
#PBS -m <when>                 # Email notifications
#PBS -M <email>                # Email address
#PBS -W depend=<dep>           # Job dependency
#PBS -l place=<placement>      # Node placement
```

---

## Directive Mapping

| PBS Directive | QuantumHPC | Notes |
|---------------|------------|-------|
| `#PBS -N <name>` | `--job-name=<name>` | Job name |
| `#PBS -l select=<N>` | `--nodes=<N>` | Number of nodes |
| `#PBS -l ncpus=<N>` | `--cpus-per-task=<N>` | CPUs per node |
| `#PBS -l ngpus=<N>` | `--gres=gpu:<N>` | GPUs per node |
| `#PBS -l mem=<size>` | `--mem=<size>` | Memory |
| `#PBS -l walltime=<HH:MM:SS>` | `--time=<HH:MM:SS>` | Time limit |
| `#PBS -q <queue>` | `--partition=<queue>` | Queue |
| `#PBS -A <account>` | `--account=<account>` | Account |
| `#PBS -o <path>` | `--output=<path>` | Stdout |
| `#PBS -e <path>` | `--error=<path>` | Stderr |

---

## Examples

### Example 1: TensorFlow Training

**PBS script (works as-is):**

```bash
#!/bin/bash
#PBS -N tensorflow-bert
#PBS -l select=2:ncpus=16:ngpus=4:mem=128GB
#PBS -l walltime=04:00:00
#PBS -q gpu_queue
#PBS -A ML_RESEARCH
#PBS -o logs/tf_$PBS_JOBID.out

cd $PBS_O_WORKDIR
python train_bert.py
```

**Submit:**

```bash
quantum submit tensorflow_train.sh
```

### Example 2: MPI Application

**PBS script:**

```bash
#!/bin/bash
#PBS -N mpi-simulation
#PBS -l select=16:ncpus=48:mem=192GB
#PBS -l walltime=48:00:00
#PBS -q cpu_queue

cd $PBS_O_WORKDIR
mpirun -np 768 ./simulation
```

---

## PBS vs QuantumHPC Commands

| PBS | QuantumHPC |
|-----|------------|
| `qsub job.sh` | `quantum submit job.sh` |
| `qstat` | `quantum queue` |
| `qstat -u alice` | `quantum queue --user alice` |
| `qdel 12345` | `quantum cancel <job-id>` |
| `qhold 12345` | Not supported |
| `qrls 12345` | Not supported |

---

## Differences

1. **select syntax:** PBS `select=2:ncpus=16` → QuantumHPC `--nodes=2 --cpus-per-task=16`
2. **Job IDs:** Descriptive vs numeric
3. **$PBS_O_WORKDIR:** Use absolute paths or container working directory
4. **Job arrays:** Use loops instead of `-J`

---

## Migration Steps

1. Install QuantumHPC CLI
2. Submit PBS script directly (auto-detected)
3. Update queue names if needed
4. Test and validate

---

## Support

- **Docs:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues

---

*Last Updated: 2025-10-07*
