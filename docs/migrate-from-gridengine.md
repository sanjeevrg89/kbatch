# Migrating from Grid Engine to QuantumHPC

Guide to migrating Sun Grid Engine (SGE) / Univa Grid Engine workloads to QuantumHPC.

## TL;DR

**Your existing Grid Engine scripts work on QuantumHPC with auto-detection.**

```bash
# Before (SGE)
qsub myjob.sh
qstat
qdel 12345

# After (QuantumHPC)
quantum submit myjob.sh
quantum queue
quantum cancel <job-id>
```

---

## Supported Grid Engine Directives

```bash
#$ -N <name>                   # Job name
#$ -pe mpi <N>                 # Parallel environment
#$ -l h_rt=<time>              # Wall time
#$ -l h_vmem=<size>            # Memory
#$ -q <queue>                  # Queue
#$ -P <project>                # Project
#$ -o <path>                   # Output
#$ -e <path>                   # Error
#$ -m <when>                   # Email when
#$ -M <email>                  # Email address
#$ -cwd                        # Current working directory
#$ -V                          # Export environment
#$ -hold_jid <job>             # Job dependency
```

---

## Directive Mapping

| Grid Engine | QuantumHPC | Notes |
|-------------|------------|-------|
| `#$ -N <name>` | `--job-name=<name>` | Job name |
| `#$ -pe mpi <N>` | `--ntasks=<N>` | MPI tasks |
| `#$ -pe smp <N>` | `--cpus-per-task=<N>` | Threads |
| `#$ -l h_rt=<HH:MM:SS>` | `--time=<HH:MM:SS>` | Wall time |
| `#$ -l h_vmem=<size>` | `--mem=<size>` | Memory |
| `#$ -q <queue>` | `--partition=<queue>` | Queue |
| `#$ -P <project>` | `--account=<project>` | Project |
| `#$ -o <path>` | `--output=<path>` | Stdout |
| `#$ -e <path>` | `--error=<path>` | Stderr |

---

## Examples

### Example 1: MPI Simulation

**Grid Engine script (works as-is):**

```bash
#!/bin/bash
#$ -N mpi-simulation
#$ -pe mpi 768
#$ -l h_rt=48:00:00
#$ -l h_vmem=192G
#$ -q cpu.q
#$ -P CFD_PROJECT
#$ -cwd
#$ -V

mpirun -np $NSLOTS ./simulation
```

**Submit:**

```bash
quantum submit mpi_simulation.sh
```

### Example 2: OpenMP Job

**Grid Engine script:**

```bash
#!/bin/bash
#$ -N openmp-calc
#$ -pe smp 32
#$ -l h_rt=12:00:00
#$ -q highmem.q

export OMP_NUM_THREADS=32
./calculate
```

---

## Grid Engine vs QuantumHPC Commands

| Grid Engine | QuantumHPC |
|-------------|------------|
| `qsub job.sh` | `quantum submit job.sh` |
| `qstat` | `quantum queue` |
| `qstat -u alice` | `quantum queue --user alice` |
| `qdel 12345` | `quantum cancel <job-id>` |
| `qhold 12345` | Not supported |
| `qrls 12345` | Not supported |
| `qalter 12345` | Not supported |

---

## Differences

1. **Parallel environments:** SGE `-pe mpi 768` → QuantumHPC `--ntasks=768`
2. **$NSLOTS:** Use explicit task count
3. **$SGE_O_WORKDIR:** Use absolute paths
4. **Array jobs:** Use loops instead of `-t`

---

## Migration Steps

1. Install QuantumHPC CLI
2. Submit Grid Engine script (auto-detected)
3. Update parallel environment mappings
4. Test and validate

---

## Support

- **Docs:** https://github.com/quantumhpc/quantum
- **Issues:** https://github.com/quantumhpc/quantum/issues

---

*Last Updated: 2025-10-07*
