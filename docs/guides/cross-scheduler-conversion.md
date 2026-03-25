# Cross-Scheduler Conversion

Taksha converts job scripts between any pair of its 6 supported schedulers. The conversion is IR-mediated: source script is parsed to a `JobSpec`, then a generator produces the target script.

## Basic Usage

```bash
# Slurm to PBS
taksha convert --to pbs job.sh

# PBS to LSF
taksha convert --to lsf --from pbs job.pbs

# Slurm to Grid Engine
taksha convert --to gridengine job.sh

# Any scheduler to any other
taksha convert --to htcondor job.sh
taksha convert --to loadleveler job.sh
taksha convert --to slurm job.sub
```

Save output to a file:

```bash
taksha convert --to pbs job.sh -o job.pbs
```

## Auto-Detection vs Explicit Source

When reading from a file, Taksha auto-detects the source scheduler:

```bash
taksha convert --to pbs job.sh    # auto-detects Slurm from #SBATCH
```

When reading from stdin, you must specify `--from`:

```bash
cat job.sh | taksha convert --to pbs --from slurm
```

## What Gets Preserved

These fields translate cleanly across all 6 schedulers:

| Field | Preserved |
|-------|-----------|
| Job name | Yes |
| Queue/partition | Yes |
| Account | Yes |
| Node count | Yes |
| CPU count | Yes |
| GPU count | Yes |
| Memory | Yes (units normalized) |
| Walltime | Yes (format converted) |
| Output file | Yes |
| Error file | Yes |
| Mail user | Yes |
| Mail type | Yes (mapped to target keywords) |
| Working directory | Yes |
| Script body | Yes (appended after directives) |
| Environment variables | Yes |

## What Gets Lost (Lossy Translation)

Some features are scheduler-specific and cannot be faithfully represented:

| Feature | Source | Issue |
|---------|--------|-------|
| Array job throttle (`%10`) | Slurm, PBS | Not all targets support throttle |
| Constraint expressions (`gpu&haswell`) | Slurm | No equivalent in PBS/LSF |
| PBS chunks (`select=2:ncpus=8+1:ngpus=4`) | PBS | Flattened to single resource set |
| LSF resource requirements (`-R "rusage[...]"`) | LSF | Complex expressions simplified |
| Dependency expressions | All | Mapped to target syntax where possible |
| QoS | Slurm | No standard equivalent |
| HTCondor ClassAd requirements | HTCondor | Dropped (no directive equivalent) |

Taksha prints warnings to stderr for every lossy translation:

```bash
taksha convert --to pbs job.sh
```

```
Warning [constraints]: Slurm --constraint not supported in PBS (dropped)
Warning [qos]: QoS has no PBS equivalent (dropped)
```

## Strict Mode

In strict mode, any lossy translation causes a non-zero exit code:

```bash
taksha convert --to pbs --strict job.sh
echo $?  # 1 if any information was lost
```

This is useful in CI pipelines where you want to ensure lossless conversion.

## Conversion Examples

### Slurm to PBS

```bash
cat > slurm-job.sh << 'EOF'
#!/bin/bash
#SBATCH --job-name=analysis
#SBATCH --nodes=4
#SBATCH --cpus-per-task=16
#SBATCH --mem=64G
#SBATCH --time=08:00:00
#SBATCH --partition=compute
#SBATCH --output=analysis-%j.out

python run_analysis.py
EOF

taksha convert --to pbs slurm-job.sh
```

Output:

```bash
#!/bin/bash
#PBS -N analysis
#PBS -l select=4:ncpus=16:mem=64gb
#PBS -l walltime=08:00:00
#PBS -q compute
#PBS -o analysis-%j.out

python run_analysis.py
```

### PBS to LSF

```bash
taksha convert --to lsf --from pbs job.pbs
```

### Grid Engine to Slurm

```bash
taksha convert --to slurm --from gridengine job.sge
```

## Environment Variable Translation

Script bodies may contain scheduler-specific variables (`$SLURM_JOB_ID`, `$PBS_JOBID`). Taksha detects these and adds comments noting the equivalent in the target scheduler.

To look up variable equivalents directly:

```bash
taksha envvar lookup SLURM_JOB_ID --target pbs
# SLURM_JOB_ID -> PBS_JOBID (pbs)
```

To see all equivalents for a variable:

```bash
taksha envvar lookup SLURM_JOB_ID
```

## Next Steps

- [Supported Directives](../reference/supported-directives.md) -- per-scheduler directive coverage
- [Supported Schedulers](../concepts/supported-schedulers.md) -- scheduler-specific details
- [CLI Reference](../reference/cli.md) -- full `taksha convert` flags
