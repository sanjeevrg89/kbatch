# FAQ

## Does Taksha execute my scripts?

No. Taksha performs static analysis only. It reads directive comments and script body text but never executes any commands. Your scripts are parsed, not run.

```bash
# This only READS the script, it does not run it
taksha parse job.sh
```

## Can I use Taksha without Kubernetes?

Yes. Several workflows do not involve Kubernetes at all:

```bash
# Cross-scheduler conversion
taksha convert --to pbs job.sh

# Parse to inspect job structure
taksha parse job.sh --format yaml

# Detect scheduler type
taksha detect job.sh

# Validate syntax
taksha validate job.sh

# Environment variable cross-reference
taksha envvar lookup SLURM_JOB_ID --target pbs
```

## What about secrets or credentials in scripts?

Taksha never parses, stores, or transmits secrets. Environment variables set via directives are captured in the IR's `Environment` field, but Taksha does not evaluate or expand variable references. If your script contains hardcoded credentials, they appear in the `ScriptBody` field of the JSON output. Keep secrets out of job scripts regardless of tooling.

## Which schedulers does Taksha support as input?

Six schedulers:

| Scheduler | Directive Format |
|-----------|-----------------|
| Slurm | `#SBATCH --flag=value` |
| PBS / PBS Pro | `#PBS -flag value` |
| LSF | `#BSUB -flag value` |
| Grid Engine | `#$ -flag value` |
| HTCondor | `key = value` (submit file) |
| LoadLeveler | `# @ keyword = value` |

## Which Kubernetes types does Taksha output?

Twelve workload types: `PyTorchJob`, `TFJob`, `JAXJob`, `XGBoostJob`, `MPIJob`, `RayJob`, `RayService`, `DaskJob`, `SparkApplication`, vLLM `Deployment`, KServe `InferenceService`, and plain `Job`. See [Workload Types](concepts/workload-types.md).

## How does auto-detection work?

Taksha runs every registered parser's `Detect()` method against the script. Each scores the input from 0.0 to 1.0 based on directive patterns. The highest score (above 0.3 threshold) wins.

```bash
taksha detect job.sh
# {"scheduler": "slurm", "confidence": 0.95}
```

Override with `--scheduler` if detection is wrong or uncertain.

## Is cross-scheduler conversion lossless?

Not always. Features unique to one scheduler (PBS chunks, Slurm constraints, LSF rusage expressions) may not have equivalents in the target. Taksha warns on stderr for every lossy translation. Use `--strict` to fail on any information loss:

```bash
taksha convert --to pbs --strict job.sh
```

## Can I pipe scripts via stdin?

Yes. All parse-based commands support stdin:

```bash
cat job.sh | taksha parse
cat job.sh | taksha k8s --type pytorchjob
cat job.sh | taksha convert --to pbs --from slurm
cat job.sh | taksha detect
```

When piping to `taksha convert`, you must specify `--from` because auto-detection needs the script content before parsing begins.

## How do I check which directives are supported?

```bash
taksha coverage                           # All schedulers
taksha coverage --scheduler slurm         # Slurm only
taksha coverage matrix --concept memory   # Cross-scheduler comparison
```

## What is the maximum script size?

10 MB. Scripts exceeding this limit are rejected to prevent memory exhaustion. This is generous for any realistic HPC job script.

## Can I use Taksha in CI/CD pipelines?

Yes. Useful CI commands:

```bash
# Validate all scripts in a directory
for f in scripts/*.sh; do taksha validate "$f" || exit 1; done

# Verify directive test coverage
taksha coverage --verify

# Generate manifests and apply
taksha k8s job.sh -o manifest.yaml
kubectl apply --dry-run=server -f manifest.yaml
```

Exit codes: `0` = success, `1` = error, `2` = usage error, `130` = interrupted.

## How do I translate environment variables between schedulers?

```bash
# Look up a single variable
taksha envvar lookup SLURM_JOB_ID

# Find the PBS equivalent
taksha envvar lookup SLURM_JOB_ID --target pbs

# List all known variables for a scheduler
taksha envvar list --scheduler slurm

# List runtime-only variables (not derivable from IR)
taksha envvar list --class runtime
```
