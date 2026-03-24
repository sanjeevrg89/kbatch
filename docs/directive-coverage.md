# Directive Coverage Reference

This document provides a unified view of all HPC scheduler directives supported by the `hpcparser` parsers, how they map to `ir.JobSpec` fields, and any behavioral differences or edge cases to be aware of.

Schedulers covered:
- **PBS** / PBS Pro (directive prefix: `#PBS`)
- **LSF** / IBM Spectrum LSF (directive prefix: `#BSUB`)
- **Grid Engine** / SGE/UGE/OGE (directive prefix: `#$`)
- **Slurm** (directive prefix: `#SBATCH`)

## Directive to JobSpec Field Summary

The table below provides a quick lookup from directive name to the `ir.JobSpec` field it populates:

| Directive | Maps To | Schedulers |
|-----------|---------|------------|
| `-N` / `--job-name` | `JobName` | PBS, Grid Engine, Slurm |
| `-J` | `JobName` | LSF, Slurm (short form) |
| `-q` / `--partition` | `Queue` | PBS, LSF, Grid Engine, Slurm |
| `-l walltime=` / `-W` / `-l h_rt=` / `--time` | `Resources.Walltime` | PBS, LSF, Grid Engine, Slurm |
| `-l nodes=` / `-l select=` / `--nodes` | `Resources.NodeCount` | PBS, Slurm |
| `-n` (+ span) | `Resources.NodeCount`, `Resources.CpuCount` | LSF |
| `-pe` | `Resources.NodeCount`, `Resources.CpuCount` | Grid Engine |
| `:ppn=` / `:ncpus=` / `--cpus-per-task` | `Resources.CpuCount` | PBS, Slurm |
| `-R "span[ptile=]"` | `Resources.CpuCount`, `Resources.NodeCount` | LSF |
| `:ngpus=` / `:gpus=` / `-gpu "num="` / `-l gpu=` / `--gres=gpu:` | `Resources.GpuCount` | PBS, LSF, Grid Engine, Slurm |
| `-l mem=` / `:mem=` / `-M` / `-R "rusage[mem=]"` / `-l h_vmem=` / `--mem` | `Resources.Memory` | PBS, LSF, Grid Engine, Slurm |
| `-o` / `--output` | `OutputFile` | PBS, LSF, Grid Engine, Slurm |
| `-e` / `--error` | `ErrorFile` | PBS, LSF, Grid Engine, Slurm |
| `-A` / `-P` / `-G` / `--account` | `Account` | PBS, LSF, Grid Engine, Slurm |
| `-M` / `--mail-user` | `MailUser` | PBS, Grid Engine, Slurm |
| `-m` / `--mail-type` | `MailType` | PBS, Grid Engine, Slurm |
| `-J` / `-t` / `--array` | `ArrayIndex` | PBS, Grid Engine, Slurm |
| `-W depend=` / `-w` / `--dependency` | `Dependencies` | PBS, LSF, Slurm |
| `--constraint` / `-C` | `Constraints` | Slurm |
| `-cwd /path` / `--chdir` | `WorkingDirectory` | LSF, Slurm |
| `-p` | `Extensions["priority"]` | PBS, Grid Engine |
| `-x` / `--exclusive` | `Extensions["exclusive"]` | LSF, Slurm |
| `-h` | `Extensions["hold"]` | Grid Engine |
| `-cwd` (flag) | `Extensions["cwd"]` | Grid Engine |
| `--requeue` | `Extensions["requeue"]` | Slurm |
| `--begin` | `Extensions["beginTime"]` | Slurm |
| `--qos` | `QoS` | Slurm |

## Quick Reference: Cross-Scheduler Comparison

| Feature | PBS | LSF | Grid Engine | Slurm |
|---------|-----|-----|-------------|-------|
| **Directive prefix** | `#PBS` | `#BSUB` | `#$` | `#SBATCH` |
| **Job name** | `-N` | `-J` | `-N` | `--job-name` / `-J` |
| **Queue** | `-q` | `-q` | `-q` | `--partition` / `-p` |
| **Walltime** | `-l walltime=HH:MM:SS` | `-W HH:MM` | `-l h_rt=HH:MM:SS` | `--time=HH:MM:SS` |
| **Nodes** | `-l nodes=N` or `-l select=N` | Derived from `-n` + span | Via `-pe` | `--nodes=N` |
| **CPUs per node** | `-l nodes=N:ppn=X` or `select=N:ncpus=X` | `-R "span[ptile=X]"` | `-pe smp X` | `--cpus-per-task=X` |
| **Total CPUs** | (implicit: nodes * ppn) | `-n X` | (implicit via PE) | `--ntasks-per-node=X` |
| **GPUs** | `select=N:ngpus=Z` or `-l nodes=N:gpus=Z` | `-gpu "num=Z"` | `-l gpu=Z` | `--gres=gpu:Z` |
| **Memory** | `-l mem=` or `select=N:mem=X` | `-M <MB>` or `-R "rusage[mem=<MB>]"` | `-l h_vmem=` | `--mem=` |
| **Output file** | `-o` | `-o` | `-o` | `--output` / `-o` |
| **Error file** | `-e` | `-e` | `-e` | `--error` / `-e` |
| **Account** | `-A` / `-P` | `-P` / `-G` | `-P` / `-A` | `--account` / `-A` |
| **Email** | `-M` | (not supported) | `-M` | `--mail-user` |
| **Mail events** | `-m abe` | (not supported) | `-m bea` | `--mail-type=BEGIN,END,FAIL` |
| **Array jobs** | `-J 1-100` | (not supported) | `-t 1-100` | `--array=1-100` |
| **Job dependencies** | `-W depend=afterok:ID` | `-w 'done(ID)'` | (not supported) | `--dependency=afterok:ID` |
| **Priority** | `-p -1024 to +1023` | (not supported) | `-p -1023 to +1024` | (not supported) |
| **Working directory** | (not supported) | `-cwd /path` | `-cwd` (flag, uses shell CWD) | `--chdir=/path` |
| **Exclusive nodes** | (not supported) | `-x` | (not supported) | `--exclusive` |
| **Hold/submit held** | (not supported) | (not supported) | `-h` | (not supported) |
| **Merge stderr** | (not supported) | (not supported) | `-j y` | (not supported) |
| **Constraints** | (not supported) | (not supported) | (not supported) | `--constraint` / `-C` |
| **QoS** | (heuristic from queue name) | (heuristic from queue name) | (heuristic from queue name) | `--qos` |
| **Requeue** | (not supported) | (not supported) | (not supported) | `--requeue` |
| **Begin time** | (not supported) | (not supported) | (not supported) | `--begin` |

## JobSpec Field Mapping

How each directive maps to `ir.JobSpec` fields:

| JobSpec Field | PBS | LSF | Grid Engine | Slurm |
|---|---|---|---|---|
| `JobName` | `-N` | `-J` | `-N` | `--job-name` / `-J` |
| `Queue` | `-q` | `-q` | `-q` | `--partition` / `-p` |
| `QoS` | heuristic from `-q` | heuristic from `-q` | heuristic from `-q` | `--qos` |
| `Account` | `-A` or `-P` | `-P` or `-G` | `-P` or `-A` | `--account` / `-A` |
| `OutputFile` | `-o` | `-o` | `-o` | `--output` / `-o` |
| `ErrorFile` | `-e` | `-e` | `-e` or `-j y` | `--error` / `-e` |
| `WorkingDirectory` | (none) | `-cwd /path` | Extensions["cwd"]=true | `--chdir` / `-D` |
| `MailUser` | `-M` | (none) | `-M` | `--mail-user` |
| `MailType` | `-m` (PBS letters) | (none) | `-m` (normalized) | `--mail-type` |
| `ArrayIndex` | `-J 1-100` | (none) | `-t 1-100` | `--array` / `-a` |
| `Dependencies` | `-W depend=` | `-w 'expr'` | (none) | `--dependency` / `-d` |
| `Constraints` | (none) | (none) | (none) | `--constraint` / `-C` |
| `Resources.NodeCount` | `-l nodes=N` or `select=N` | Derived: `-n` / `ptile` | Via `-pe` | `--nodes` / `-N` |
| `Resources.CpuCount` | `:ppn=X` or `:ncpus=X` | `-R "span[ptile=X]"` | Via `-pe` | `--cpus-per-task` / `-c` |
| `Resources.GpuCount` | `:ngpus=Z` or `:gpus=Z` | `-gpu "num=Z"` | `-l gpu=Z` | `--gres=gpu:Z` |
| `Resources.Memory` | `-l mem=X` or `:mem=X` | `-M X` or `rusage[mem=X]` | `-l h_vmem=X` | `--mem=X` |
| `Resources.Walltime` | `-l walltime=HH:MM:SS` | `-W HH:MM` | `-l h_rt=HH:MM:SS` | `--time` / `-t` |
| `Extensions["priority"]` | `-p -1024..+1023` | (none) | `-p -1023..+1024` | (none) |
| `Extensions["exclusive"]` | (none) | `-x` | (none) | `--exclusive` |
| `Extensions["hold"]` | (none) | (none) | `-h` | (none) |
| `Extensions["cwd"]` | (none) | (none) | `-cwd` | (none) |
| `Extensions["workloadType"]` | auto-detected | auto-detected | auto-detected | auto-detected |
| `Extensions["beginTime"]` | (none) | (none) | (none) | `--begin` |
| `Extensions["requeue"]` | (none) | (none) | (none) | `--requeue` |

## Detailed Directive Reference

### PBS / PBS Pro

**Parser package:** `pkg/hpcparser/schedulers/pbs`
**Directive prefix:** `#PBS`

| Directive | Format | JobSpec Field | Notes |
|-----------|--------|---------------|-------|
| `-N` | `#PBS -N <name>` | `JobName` | |
| `-q` | `#PBS -q <queue>` | `Queue`, `QoS` | QoS is heuristic |
| `-l walltime=` | `#PBS -l walltime=HH:MM:SS` | `Resources.Walltime` | Formats: seconds, MM:SS, HH:MM:SS, DD:HH:MM:SS |
| `-l select=` | `#PBS -l select=N:ncpus=X:mem=Y:ngpus=Z` | `NodeCount`, `CpuCount`, `Memory`, `GpuCount` | PBS Pro syntax |
| `-l nodes=` | `#PBS -l nodes=N:ppn=X:gpus=Z` | `NodeCount`, `CpuCount`, `GpuCount` | Classic PBS syntax |
| `-l mem=` | `#PBS -l mem=32gb` | `Resources.Memory` | Raw string preserved |
| `-o` | `#PBS -o <path>` | `OutputFile` | PBS vars normalized |
| `-e` | `#PBS -e <path>` | `ErrorFile` | PBS vars normalized |
| `-A` | `#PBS -A <account>` | `Account` | |
| `-P` | `#PBS -P <project>` | `Account` | Overwrites `-A`; last wins |
| `-M` | `#PBS -M <email>` | `MailUser` | |
| `-m` | `#PBS -m <events>` | `MailType` | Letters: a, b, e, n |
| `-p` | `#PBS -p <int>` | `Extensions["priority"]` | Range: -1024 to +1023 |
| `-W depend=` | `#PBS -W depend=afterok:ID:ID` | `Dependencies` | Job IDs only; type discarded |
| `-J` | `#PBS -J 1-100` | `ArrayIndex` | Range or step syntax |

**Variable expansion in paths:**

| PBS Variable | Stored As |
|---|---|
| `$PBS_JOBID`, `${PBS_JOBID}` | `${PBS_JOBID}` |
| `$PBS_JOBNAME`, `${PBS_JOBNAME}` | `${PBS_JOBNAME}` |
| `$PBS_O_WORKDIR`, `${PBS_O_WORKDIR}` | `${PBS_O_WORKDIR}` |
| `$PBS_ARRAYID`, `${PBS_ARRAYID}` | `${PBS_ARRAYID}` |

---

### LSF (IBM Spectrum LSF)

**Parser package:** `pkg/hpcparser/schedulers/lsf`
**Directive prefix:** `#BSUB`

| Directive | Format | JobSpec Field | Notes |
|-----------|--------|---------------|-------|
| `-J` | `#BSUB -J <name>` | `JobName` | |
| `-q` | `#BSUB -q <queue>` | `Queue`, `QoS` | QoS is heuristic |
| `-W` | `#BSUB -W HH:MM` or `#BSUB -W <minutes>` | `Resources.Walltime` | HH:MM or plain minutes |
| `-n` | `#BSUB -n <cores>` | `Resources.CpuCount` | Total cores; refined by span |
| `-R "span[ptile=N]"` | `#BSUB -R "span[ptile=8]"` | `NodeCount`, `CpuCount` | `NodeCount = totalCores / ptile` |
| `-R "span[hosts=N]"` | `#BSUB -R "span[hosts=4]"` | `NodeCount`, `CpuCount` | Same as ptile |
| `-M` | `#BSUB -M <MB>` | `Resources.Memory` | Stored as `"<N>M"` |
| `-R "rusage[mem=N]"` | `#BSUB -R "rusage[mem=4096]"` | `Resources.Memory` | Stored as `"<N>M"` |
| `-gpu` | `#BSUB -gpu "num=N:mode=M"` | `Resources.GpuCount` | Only count stored; mode discarded |
| `-o` | `#BSUB -o <path>` | `OutputFile` | `%J` -> `${LSF_JOBID}` |
| `-e` | `#BSUB -e <path>` | `ErrorFile` | `%I` -> `${LSF_JOBINDEX}` |
| `-P` | `#BSUB -P <project>` | `Account` | |
| `-G` | `#BSUB -G <group>` | `Account` | Used only if `Account` empty |
| `-cwd` | `#BSUB -cwd /path` | `WorkingDirectory` | |
| `-x` | `#BSUB -x` | `Extensions["exclusive"]` | Boolean `true` |
| `-w` | `#BSUB -w 'done(ID)'` | `Dependencies` | Job IDs extracted from expression |

**Node count calculation:**

```
-n <totalCores>   +   -R "span[ptile=N]"
       ↓
NodeCount = totalCores / ptile   (minimum 1)
CpuCount  = ptile
```

**Variable expansion in paths:**

| LSF Variable | Stored As |
|---|---|
| `%J` | `${LSF_JOBID}` |
| `%I` | `${LSF_JOBINDEX}` |

---

### Grid Engine (SGE / UGE / OGE)

**Parser package:** `pkg/hpcparser/schedulers/gridengine`
**Directive prefix:** `#$` (followed by a recognized SGE flag)

| Directive | Format | JobSpec Field | Notes |
|-----------|--------|---------------|-------|
| `-N` | `#$ -N <name>` | `JobName` | |
| `-q` | `#$ -q <queue>` | `Queue`, `QoS` | QoS is heuristic |
| `-pe` | `#$ -pe <name> <slots>` | `NodeCount`, `CpuCount` | PE-dependent (see table below) |
| `-l h_rt=` | `#$ -l h_rt=HH:MM:SS` | `Resources.Walltime` | Hard limit (preferred) |
| `-l s_rt=` | `#$ -l s_rt=HH:MM:SS` | `Resources.Walltime` | Soft limit (fallback) |
| `-l h_vmem=` | `#$ -l h_vmem=8G` | `Resources.Memory` | Hard memory per slot (preferred) |
| `-l mem_free=` | `#$ -l mem_free=4G` | `Resources.Memory` | Required free memory (fallback) |
| `-l gpu=` | `#$ -l gpu=N` | `Resources.GpuCount` | |
| `-o` | `#$ -o <path>` | `OutputFile` | SGE vars expanded to Slurm equivalents |
| `-e` | `#$ -e <path>` | `ErrorFile` | SGE vars expanded |
| `-cwd` | `#$ -cwd` | `Extensions["cwd"]` | Boolean `true`; no path stored |
| `-j y` | `#$ -j y` | `ErrorFile` = `OutputFile` | Applied post-parse |
| `-M` | `#$ -M <email>` | `MailUser` | |
| `-m` | `#$ -m <events>` | `MailType` | Normalized to `BEGIN,END,FAIL,SUSPEND,NONE` |
| `-p` | `#$ -p <int>` | `Extensions["priority"]` | Range: -1023 to +1024 |
| `-h` | `#$ -h` | `Extensions["hold"]` | Boolean `true` |
| `-P` | `#$ -P <project>` | `Account` | Last directive wins |
| `-A` | `#$ -A <account>` | `Account` | Last directive wins |
| `-t` | `#$ -t 1-100` | `ArrayIndex` | |

**PE to resource mapping:**

| PE Name | NodeCount | CpuCount | Rationale |
|---|---|---|---|
| `smp`, `shared` | 1 | slots | Shared memory, single node |
| `mpi`, `orte`, `openmpi`, `mpich` | slots | 1 | MPI distributed |
| any other name | slots | 1 | Unknown PE, assume distributed |

**Variable expansion in paths (SGE to Slurm):**

| SGE Variable | Stored As |
|---|---|
| `$JOB_ID`, `${JOB_ID}` | `${SLURM_JOB_ID}` |
| `$JOB_NAME`, `${JOB_NAME}` | `${SLURM_JOB_NAME}` |
| `$SGE_TASK_ID`, `${SGE_TASK_ID}` | `${SLURM_ARRAY_TASK_ID}` |

---

### Slurm

**Parser package:** `pkg/hpcparser/schedulers/slurm`
**Directive prefix:** `#SBATCH`

| Directive | Format | JobSpec Field | Notes |
|-----------|--------|---------------|-------|
| `--job-name` / `-J` | `#SBATCH --job-name=myjob` | `JobName` | |
| `--partition` / `-p` | `#SBATCH --partition=compute` | `Queue` | |
| `--qos` | `#SBATCH --qos=high` | `QoS` | Explicit (not heuristic) |
| `--account` / `-A` | `#SBATCH --account=myproject` | `Account` | |
| `--time` / `-t` | `#SBATCH --time=02:00:00` | `Resources.Walltime` | MM, MM:SS, HH:MM:SS, D-HH:MM:SS |
| `--nodes` / `-N` | `#SBATCH --nodes=4` | `Resources.NodeCount` | |
| `--cpus-per-task` / `-c` | `#SBATCH --cpus-per-task=8` | `Resources.CpuCount` | |
| `--ntasks-per-node` | `#SBATCH --ntasks-per-node=8` | (stored as directive) | Not mapped to NodeCount |
| `--mem` | `#SBATCH --mem=32G` | `Resources.Memory` | Raw string preserved |
| `--gres` | `#SBATCH --gres=gpu:4` | `Resources.GpuCount` | Count extracted from `gpu:N` |
| `--output` / `-o` | `#SBATCH --output=output.log` | `OutputFile` | No variable expansion |
| `--error` / `-e` | `#SBATCH --error=error.log` | `ErrorFile` | No variable expansion |
| `--chdir` / `-D` | `#SBATCH --chdir=/scratch` | `WorkingDirectory` | |
| `--mail-user` | `#SBATCH --mail-user=user@example.com` | `MailUser` | |
| `--mail-type` | `#SBATCH --mail-type=BEGIN,END` | `MailType` | Direct string storage |
| `--array` / `-a` | `#SBATCH --array=1-100` | `ArrayIndex` | |
| `--dependency` / `-d` | `#SBATCH --dependency=afterok:ID` | `Dependencies` | Job IDs only |
| `--constraint` / `-C` | `#SBATCH --constraint=v100` | `Constraints` | |
| `--exclusive` | `#SBATCH --exclusive` | `Extensions["exclusive"]` | Boolean `true` |
| `--requeue` | `#SBATCH --requeue` | `Extensions["requeue"]` | Boolean `true` |
| `--begin` | `#SBATCH --begin=16:00` | `Extensions["beginTime"]` | `time.Time` |

---

## Common Patterns

### MPI Jobs

Each scheduler has a different way to express MPI resource requirements:

**PBS Pro:**
```bash
#PBS -l select=4:ncpus=32:mem=128gb
# 4 nodes, 32 cores each = 128 total MPI ranks
```

**Classic PBS:**
```bash
#PBS -l nodes=4:ppn=32
```

**LSF:**
```bash
#BSUB -n 128
#BSUB -R "span[ptile=32]"
# 128 total cores, 32 per node = 4 nodes
```

**Grid Engine (MPI PE):**
```bash
#$ -pe mpi 128
# 128 slots; assumption: 1 CPU per slot = 128 nodes
```

**Slurm:**
```bash
#SBATCH --nodes=4
#SBATCH --cpus-per-task=32
```

**JobSpec result:** `NodeCount=4, CpuCount=32` in all cases (assuming standard PE configurations).

---

### GPU Jobs

**PBS Pro:**
```bash
#PBS -l select=2:ncpus=16:mem=64gb:ngpus=4
```

**Classic PBS:**
```bash
#PBS -l nodes=2:ppn=16:gpus=4
```

**LSF:**
```bash
#BSUB -n 16
#BSUB -R "span[ptile=8]"
#BSUB -gpu "num=4:mode=exclusive_process"
```

**Grid Engine:**
```bash
#$ -pe smp 16
#$ -l gpu=4
```

**Slurm:**
```bash
#SBATCH --nodes=2
#SBATCH --cpus-per-task=16
#SBATCH --gres=gpu:4
```

**JobSpec result:** `GpuCount=4` across all schedulers.

---

### Array Jobs

**PBS:**
```bash
#PBS -J 1-100
# ArrayIndex = "1-100"
```

**Grid Engine:**
```bash
#$ -t 1-100
# ArrayIndex = "1-100"
```

**Slurm:**
```bash
#SBATCH --array=1-100
# ArrayIndex = "1-100"
```

**LSF:** Array jobs are not supported by the LSF parser. No `ArrayIndex` is set.

---

### Job Dependencies

**PBS:**
```bash
#PBS -W depend=afterok:12345:67890
# Dependencies = ["12345", "67890"]
```

**LSF:**
```bash
#BSUB -w 'done(12345) && done(67890)'
# Dependencies = ["12345", "67890"]
```

**Slurm:**
```bash
#SBATCH --dependency=afterok:12345:67890
# Dependencies = ["12345", "67890"]
```

**Grid Engine:** Job dependencies are not supported by the Grid Engine parser.

**Note:** Dependency types (afterok, done, ended, etc.) are normalized away. Only job IDs are stored in `Dependencies []string`.

---

### Email Notifications

| Scheduler | Directive | Format |
|---|---|---|
| PBS | `-m` | `a`=abort, `b`=begin, `e`=end, `n`=none |
| Grid Engine | `-m` | `a`=abort, `b`=begin, `e`=end, `s`=suspend, `n`=none |
| Slurm | `--mail-type` | `BEGIN`, `END`, `FAIL`, `ALL`, `NONE` |
| LSF | (none supported) | - |

Grid Engine mail types are normalized: `b`->`BEGIN`, `e`->`END`, `a`->`FAIL`, `s`->`SUSPEND`, `n`->`NONE`.

---

## Extension Fields Reference

Fields not present in the core `ir.JobSpec` struct are stored in `spec.Extensions map[string]interface{}`:

| Extension Key | Type | Schedulers | Description |
|---|---|---|---|
| `priority` | `int` | PBS, Grid Engine | Job scheduling priority |
| `exclusive` | `bool` | LSF, Slurm | Exclusive node access requested |
| `hold` | `bool` | Grid Engine | Job submitted in hold (user hold) state |
| `cwd` | `bool` | Grid Engine | Use current working directory flag |
| `workloadType` | `string` | All | Auto-detected workload framework |
| `beginTime` | `time.Time` | Slurm | Deferred start time |
| `requeue` | `bool` | Slurm | Allow job requeueing on failure |

---

## QoS Heuristic Mapping

PBS, LSF, and Grid Engine do not have native QoS concepts. The parsers derive a `QoS` value from the queue name using a naming convention heuristic:

| Queue name contains | Derived QoS |
|---|---|
| `urgent`, `express` | `urgent` |
| `high`, `priority`, `gpu` | `high` |
| `low`, `idle`, `background` | `low` |
| anything else | `normal` |

Slurm has an explicit `--qos` directive and maps directly to `spec.QoS`.

**Note:** LSF checks `low` before `priority` to correctly handle `low-priority` queue names (maps to `low`, not `high`).

---

## Confidence Scoring

All parsers implement `Detect(r io.Reader)` returning a confidence score (0.0 to 0.95):

| Score | Meaning |
|---|---|
| `0.0` | No matching directives found |
| `0.5` | Minimum (one or more matching directives found) |
| `0.5 - 0.95` | Proportional to ratio of directive lines to total lines |
| `> 0.95` | Capped at 0.95 (never 1.0 to allow for doubt) |

**Grid Engine exception:** Only `#$` lines followed by a recognized SGE flag count toward confidence. Raw `#$` shell comments do not raise confidence.

---

## Known Gaps and Limitations

### Not supported by any parser

- **QoS / SLA tiers** (except Slurm which has explicit `--qos`)
- **License resource requests** (PBS `-l matlab=1`, LSF `-R "rusage[matlab=1]"`)
- **Network topology** (InfiniBand, Omni-Path requirements)
- **Container support** (Singularity, Docker via scheduler directives)
- **Job resubmission** logic beyond basic requeue flag

### Parser-specific gaps

| Feature | PBS | LSF | Grid Engine | Slurm |
|---|---|---|---|---|
| Array jobs | Supported | Not supported | Supported | Supported |
| Dependencies | Supported | Supported | Not supported | Supported |
| Priority | Supported (Extensions) | Not supported | Supported (Extensions) | Not supported |
| Hold state | Not supported | Not supported | Supported (Extensions) | Not supported |
| Working directory | Not supported | Supported | Extensions flag only | Supported |
| Exclusive access | Not supported | Supported (Extensions) | Not supported | Supported (Extensions) |
| QoS (explicit) | Not supported | Not supported | Not supported | Supported |
| Email notifications | Supported | Not supported | Supported | Supported |
| Constraints/features | Not supported | Not supported | Not supported | Supported |

### Memory unit assumptions

| Scheduler | Unit assumed | Stored as |
|---|---|---|
| PBS | As-is (raw string) | Raw: `"32gb"`, `"4096mb"` |
| LSF `-M` | Megabytes | `"<N>M"` |
| LSF rusage | Megabytes | `"<N>M"` |
| Grid Engine | As-is (raw string) | Raw: `"8G"`, `"4096M"` |
| Slurm | As-is (raw string) | Raw: `"32G"`, `"4096M"` |

Consumers must handle unit parsing from the raw `Resources.Memory` string.

---

## Workload Type Detection

All parsers auto-detect the workload type from the script body content. The result is stored in `Extensions["workloadType"]`.

| Workload | Detection Keywords |
|---|---|
| `pytorch` | `import torch`, `torch.distributed`, `torchrun`, `pytorch` |
| `tensorflow` | `import tensorflow`, `tf.distribute`, `tensorflow` |
| `jax` | `import jax`, `from jax`, `jax.distributed` |
| `xgboost` | `xgboost`, `import xgb`, `xgb.dask` |
| `paddlepaddle` | `paddle`, `import paddle` |
| `ray-train` | `ray.train`, `from ray.train`, `train.torch.torchtrainer` |
| `ray-serve` | `ray.serve`, `from ray.serve`, `@serve.deployment` |
| `ray` | `ray start`, `ray.init`, `import ray` |
| `dask` | `dask`, `import dask`, `from dask` |
| `spark` | `spark-submit`, `pyspark`, `from pyspark` |
| `vllm` | `vllm`, `vllm.entrypoints` |
| `kserve` | `kserve`, `inferenceservice` |
| `triton` | `tritonserver`, `triton` + `inference` |
| `openfoam` | `openfoam`, `simplefoam`, `pisofoam` |
| `gromacs` | `gromacs`, `gmx`, `mdrun` |
| `lammps` | `lammps`, `lmp_` |
| `mpi` | `mpirun`, `mpiexec`, `blaunch` (LSF) |
| `generic-batch` | (default, none of the above detected) |

Detection is case-insensitive and checks the entire script body after directives. More specific frameworks are checked first (e.g., `jax` before `tensorflow`, `ray-train` before `ray`).
