# CLI Reference

## Global

```
taksha [command] [flags]
```

```bash
taksha --version    # Print version, commit, build date
taksha --help       # Show help
```

---

## taksha parse

Parse an HPC job script to a structured JobSpec.

```
taksha parse [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--format` | `-f` | `rich` | Output format: `rich`, `compact`, `json`, `yaml` |
| `--scheduler` | `-s` | (auto) | Scheduler type: `slurm`, `pbs`, `lsf`, `gridengine`, `htcondor`, `loadleveler` |
| `--strict` | | `false` | Enable strict validation mode |
| `--verbose` | `-v` | `false` | Show directive-by-directive breakdown to stderr |

JobSpec goes to stdout. Diagnostics go to stderr. Supports stdin via pipe.

```bash
taksha parse job.sh
taksha parse job.sh --format yaml
taksha parse job.sh --scheduler slurm --strict
cat job.sh | taksha parse --format json
```

---

## taksha k8s

Convert an HPC job script to a Kubernetes manifest.

```
taksha k8s [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--type` | `-t` | (auto) | Target workload type: `pytorchjob`, `tfjob`, `jaxjob`, `xgboostjob`, `mpijob`, `rayjob`, `rayservice`, `daskjob`, `sparkjob`, `vllm`, `kserve`, `job` |
| `--output` | `-o` | stdout | Output file path |
| `--namespace` | `-n` | `default` | Kubernetes namespace |
| `--scheduler` | `-s` | (auto) | Source scheduler override |
| `--dry-run` | | `false` | Show detection summary and YAML without writing |

```bash
taksha k8s job.sh
taksha k8s job.sh --type pytorchjob -o manifest.yaml
taksha k8s job.sh --namespace ml --dry-run
cat job.sh | taksha k8s --type job
```

---

## taksha convert

Convert a job script between HPC schedulers.

```
taksha convert [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--to` | | (required) | Target scheduler: `slurm`, `pbs`, `lsf`, `gridengine`, `htcondor`, `loadleveler` |
| `--from` | | (auto) | Source scheduler (required when reading stdin) |
| `--output` | `-o` | stdout | Output file path |
| `--strict` | | `false` | Error on lossy translation |

```bash
taksha convert --to pbs job.sh
taksha convert --from slurm --to lsf job.sh -o job.lsf
taksha convert --to pbs --strict job.sh
cat job.sh | taksha convert --to gridengine --from slurm
```

---

## taksha detect

Detect the scheduler type of an HPC script.

```
taksha detect [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--format` | `-f` | `json` | Output format: `json`, `yaml` |

```bash
taksha detect job.sh
taksha detect job.sh --format yaml
cat job.sh | taksha detect
```

---

## taksha validate

Check a job script for syntax errors without producing output.

```
taksha validate [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--scheduler` | `-s` | (auto) | Scheduler type |
| `--strict` | | `false` | Enable strict validation mode |

Prints `OK: valid` to stderr on success. Exits non-zero on errors.

```bash
taksha validate job.sh
taksha validate job.sh --scheduler slurm --strict
cat job.sh | taksha validate
```

---

## taksha deploy

Deploy an HPC job script to cloud via SkyPilot.

```
taksha deploy <script> [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--dry-run` | | `false` | Show plan without launching |
| `--cluster` | `-c` | (from job name) | Cluster name |
| `--infra` | | (auto) | Target: `aws`, `gcp/REGION`, `azure`, `kubernetes` |
| `--spot` | | `false` | Use spot/preemptible instances |
| `--max-cost` | | `0` | Maximum hourly cost in USD (0 = unlimited) |

```bash
taksha deploy job.sh
taksha deploy job.sh --dry-run
taksha deploy job.sh --infra aws --spot --max-cost 2.50
taksha deploy job.sh -c my-cluster
```

---

## taksha sky-config

Generate SkyPilot YAML from an HPC script (without launching).

```
taksha sky-config [script] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--scheduler` | `-s` | (auto) | Source scheduler |
| `--infra` | | (none) | Target infrastructure |

```bash
taksha sky-config job.sh > task.yaml
taksha sky-config job.sh --infra gcp/us-central1
cat job.sh | taksha sky-config -s slurm
```

---

## taksha status

Show SkyPilot cluster status.

```
taksha status [cluster]
```

```bash
taksha status              # All clusters
taksha status my-cluster   # Specific cluster
```

---

## taksha logs

Show logs for a SkyPilot cluster job.

```
taksha logs <cluster> [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--follow` | `-f` | `false` | Stream logs in real-time |

```bash
taksha logs my-cluster
taksha logs my-cluster -f
```

---

## taksha cancel

Cancel jobs and optionally tear down a SkyPilot cluster.

```
taksha cancel <cluster> [job-id] [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--no-teardown` | `false` | Cancel jobs without tearing down the cluster |

Default behavior (no `--no-teardown`): tears down the cluster via `sky down`.

```bash
taksha cancel my-cluster                    # Tear down cluster
taksha cancel my-cluster --no-teardown      # Cancel jobs, keep cluster
taksha cancel my-cluster 42 --no-teardown   # Cancel specific job
```

---

## taksha jobs

Manage SkyPilot managed spot jobs.

```
taksha jobs                  # Show managed job queue
taksha jobs queue            # Same as above
taksha jobs cancel <job-id>  # Cancel a managed spot job
```

```bash
taksha jobs
taksha jobs cancel 42
```

---

## taksha envvar

Cross-reference environment variables across schedulers.

### taksha envvar lookup

```
taksha envvar lookup <variable> [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--source` | `-s` | (auto) | Source scheduler |
| `--target` | `-t` | (all) | Target scheduler |
| `--json` | | `false` | Output as JSON |

```bash
taksha envvar lookup SLURM_JOB_ID
taksha envvar lookup SLURM_JOB_ID --target pbs
taksha envvar lookup PBS_JOBID --json
```

### taksha envvar list

```
taksha envvar list [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--scheduler` | (all) | Filter to specific scheduler |
| `--class` | (all) | Filter by class: `derivable`, `runtime` |
| `--json` | `false` | Output as JSON |

```bash
taksha envvar list
taksha envvar list --scheduler slurm
taksha envvar list --class runtime --json
```

---

## taksha coverage

Directive coverage reporting.

```
taksha coverage [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--scheduler` | (all) | Filter to specific scheduler |
| `--status` | (all) | Comma-separated: `supported`, `partial`, `ignored`, `unsupported` |
| `--format` | `markdown` | Output format: `markdown`, `json` |
| `--verify` | `false` | CI gate: exit non-zero if untested directives exist |

### taksha coverage matrix

```
taksha coverage matrix [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--concept` | (all) | Filter by concept name (case-insensitive substring) |

```bash
taksha coverage
taksha coverage --scheduler slurm --format json
taksha coverage --verify
taksha coverage matrix
taksha coverage matrix --concept memory
```

---

## taksha intelligence

Run the full intelligence analysis engine on an HPC script.

```
taksha intelligence [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--type` | `-t` | (auto) | Target K8s workload type (overrides auto-detection) |
| `--scheduler` | `-s` | (auto) | Source scheduler override |
| `--modules` | `-m` | (all) | Comma-separated list of modules to run |

Available modules: `optimize`, `memory`, `security`, `cost`, `checkpoint`, `elastic`, `data`, `profiling`, `carbon`

```bash
taksha intelligence train.sh
taksha intelligence train.sh --modules security,cost,memory
taksha intelligence train.sh --type pytorchjob
cat job.sh | taksha intelligence --modules cost
```

---

## taksha apply

Translate and deploy an HPC script directly to Kubernetes.

```
taksha apply [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--type` | `-t` | (auto) | Target K8s workload type |
| `--namespace` | `-n` | `default` | Kubernetes namespace |
| `--scheduler` | `-s` | (auto) | Source scheduler override |
| `--dry-run` | | `false` | Show manifest and run kubectl dry-run |
| `--wait` | | `false` | Wait for workload to become ready (timeout 10m) |
| `--context` | | (current) | kubeconfig context |
| `--kubeconfig` | | (default) | Path to kubeconfig file |

```bash
taksha apply train.sh
taksha apply train.sh --namespace ml --wait
taksha apply train.sh --dry-run
taksha apply train.sh --context prod --type pytorchjob
```

---

## taksha completion

Generate shell completion scripts.

```
taksha completion [bash|zsh|fish|powershell]
```

```bash
source <(taksha completion bash)
source <(taksha completion zsh)
taksha completion fish | source
```

---

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | Success (clean parse, or warnings only) |
| `1` | Error (parse failure, validation error, runtime error) |
| `2` | Usage error (invalid flags, missing required arguments) |
| `130` | Interrupted (SIGINT / Ctrl+C) |

## Output Routing

All commands follow the convention:

- **stdout**: structured data (JSON, YAML, manifests, scripts)
- **stderr**: diagnostics, warnings, progress, prompts

This means you can safely pipe stdout:

```bash
taksha parse job.sh | jq '.resources'
taksha k8s job.sh | kubectl apply -f -
taksha convert --to pbs job.sh > job.pbs
```

## Stdin Support

All parse-based commands accept stdin:

```bash
cat job.sh | taksha parse
cat job.sh | taksha k8s --type pytorchjob
cat job.sh | taksha convert --to pbs --from slurm
cat job.sh | taksha detect
cat job.sh | taksha validate
cat job.sh | taksha sky-config -s slurm
```
