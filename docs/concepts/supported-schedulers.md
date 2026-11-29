# Supported Schedulers

kbatch parses job scripts from 6 HPC schedulers. Each parser extracts directives, resource requirements, and script body into the common [JobSpec IR](architecture.md).

## Slurm

- **Directive prefix**: `#SBATCH`
- **Detection**: Looks for `#SBATCH` lines in the script
- **Key directives parsed**: `--job-name`, `--nodes`, `--ntasks`, `--cpus-per-task`, `--mem`, `--time`, `--partition`, `--gres`, `--output`, `--error`, `--account`, `--mail-user`, `--mail-type`, `--array`, `--dependency`, `--constraint`, `--qos`, `--chdir`, `--exclusive`, `--requeue`, `--begin`

Example script:

```bash
#!/bin/bash
#SBATCH --job-name=my-training
#SBATCH --nodes=2
#SBATCH --gres=gpu:A100:4
#SBATCH --cpus-per-task=8
#SBATCH --mem=64G
#SBATCH --time=08:00:00
#SBATCH --partition=gpu
#SBATCH --output=%x-%j.out

srun python train.py
```

```bash
kbatch parse job.sh --scheduler slurm
```

## PBS / PBS Pro

- **Directive prefix**: `#PBS`
- **Detection**: Looks for `#PBS` lines in the script
- **Key directives parsed**: `-N`, `-q`, `-l walltime=`, `-l nodes=`, `-l select=` (with chunks), `-l mem=`, `-l place=`, `-o`, `-e`, `-A`, `-M`, `-m`, `-J` (arrays), `-W depend=`, `-p`, `-l ngpus=`

Example script:

```bash
#!/bin/bash
#PBS -N fluid-sim
#PBS -l select=4:ncpus=32:mem=128gb:ngpus=2
#PBS -l walltime=24:00:00
#PBS -l place=scatter
#PBS -q gpu
#PBS -o output.log

mpirun ./simulation
```

```bash
kbatch parse job.sh --scheduler pbs
```

PBS-specific features like heterogeneous chunks (`select=2:ncpus=16+1:ncpus=8:ngpus=4`) and placement directives are preserved in the IR.

## LSF (IBM Spectrum LSF)

- **Directive prefix**: `#BSUB`
- **Detection**: Looks for `#BSUB` lines in the script
- **Key directives parsed**: `-J`, `-q`, `-n`, `-W`, `-M`, `-R` (resource requirements with select, rusage, span, same), `-o`, `-e`, `-P`, `-G`, `-u`, `-B`/`-N` (mail), `-w` (dependencies), `-x` (exclusive), `-gpu`, `-cwd`

Example script:

```bash
#!/bin/bash
#BSUB -J training-run
#BSUB -n 64
#BSUB -R "span[ptile=8]"
#BSUB -R "rusage[mem=4096,ngpus_excl_p=4]"
#BSUB -W 12:00
#BSUB -q gpu
#BSUB -o train_%J.log

mpirun python train.py
```

```bash
kbatch parse job.sh --scheduler lsf
```

The `-R` resource requirement string is fully parsed into a structured `ResourceRequirement` with select, order, rusage, span, and same sections.

## Grid Engine (SGE/UGE/OGE)

- **Directive prefix**: `#$`
- **Detection**: Looks for `#$` lines in the script
- **Key directives parsed**: `-N`, `-q`, `-l h_rt=`, `-l h_vmem=`, `-l gpu=`, `-pe` (parallel environment), `-o`, `-e`, `-A`, `-P`, `-M`, `-m`, `-t` (arrays), `-p` (priority), `-cwd`, `-h` (hold)

Example script:

```bash
#!/bin/bash
#$ -N data-analysis
#$ -q all.q
#$ -pe smp 16
#$ -l h_rt=04:00:00
#$ -l h_vmem=8G
#$ -l gpu=2
#$ -o output.log
#$ -cwd

python analyze.py
```

```bash
kbatch parse job.sh --scheduler gridengine
```

## HTCondor

- **File format**: Key-value submit description file (not a shell script)
- **Detection**: Looks for `executable`, `universe`, `queue`, `request_cpus`, `request_memory` keys
- **Key directives parsed**: `executable`, `arguments`, `universe`, `request_cpus`, `request_memory`, `request_gpus`, `request_disk`, `output`, `error`, `log`, `queue`, `requirements`, `+JobName`, `accounting_group`, `notification`, `notify_user`, dag dependencies

Example submit file:

```
executable = train.py
arguments  = --epochs 100 --lr 0.001
universe   = vanilla
request_cpus   = 8
request_memory = 16GB
request_gpus   = 2
output = train.$(Cluster).out
error  = train.$(Cluster).err
queue 1
```

```bash
kbatch parse job.sub --scheduler htcondor
```

HTCondor DAGMan dependencies are preserved in the IR for workflows.

## LoadLeveler (IBM LoadLeveler)

- **Directive prefix**: `# @` or `#@`
- **Detection**: Looks for `# @` or `#@` keyword lines in the script
- **Key directives parsed**: `job_name`, `job_type`, `class`, `node`, `total_tasks`, `tasks_per_node`, `wall_clock_limit`, `resources`, `output`, `error`, `account_no`, `notification`, `notify_user`, `dependency`, `queue`

Example script:

```bash
#!/bin/bash
# @ job_name = weather-sim
# @ job_type = parallel
# @ class = large
# @ node = 8
# @ tasks_per_node = 32
# @ wall_clock_limit = 48:00:00
# @ output = weather.$(jobid).out
# @ error = weather.$(jobid).err
# @ queue

mpirun ./weather_model
```

```bash
kbatch parse job.sh --scheduler loadleveler
```

## Detection Confidence

You can check what kbatch detects without parsing:

```bash
kbatch detect job.sh
```

Output:

```json
{
  "scheduler": "slurm",
  "confidence": 0.95
}
```

If detection is uncertain (confidence below 0.3), specify the scheduler explicitly with `--scheduler`.

## Cross-Reference

See [Directive Coverage](../reference/supported-directives.md) for a complete matrix of which directives map to which IR fields. See [Cross-Scheduler Conversion](../guides/cross-scheduler-conversion.md) for translating between schedulers.
