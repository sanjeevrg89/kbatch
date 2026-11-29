# CLI Reference

## Global

```
kbatch [command] [flags]
```

```bash
kbatch --version    # Print version, commit, build date
kbatch --help       # Show help
```

---

## kbatch parse

Parse an HPC job script to a structured JobSpec.

```
kbatch parse [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--format` | `-f` | `rich` | Output format: `rich`, `compact`, `json`, `yaml` |
| `--scheduler` | `-s` | (auto) | Scheduler type: `slurm`, `pbs`, `lsf`, `gridengine`, `htcondor`, `loadleveler` |
| `--strict` | | `false` | Enable strict validation mode |
| `--verbose` | `-v` | `false` | Show directive-by-directive breakdown to stderr |

JobSpec goes to stdout. Diagnostics go to stderr. Supports stdin via pipe.

```bash
kbatch parse job.sh
kbatch parse job.sh --format yaml
kbatch parse job.sh --scheduler slurm --strict
cat job.sh | kbatch parse --format json
```

---

## kbatch k8s

Convert an HPC job script to a Kubernetes manifest.

```
kbatch k8s [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--type` | `-t` | (auto) | Target workload type: `pytorchjob`, `tfjob`, `jaxjob`, `xgboostjob`, `mpijob`, `rayjob`, `rayservice`, `daskjob`, `sparkjob`, `vllm`, `kserve`, `job` |
| `--output` | `-o` | stdout | Output file path |
| `--namespace` | `-n` | `default` | Kubernetes namespace |
| `--scheduler` | `-s` | (auto) | Source scheduler override |
| `--dry-run` | | `false` | Show detection summary and YAML without writing |

```bash
kbatch k8s job.sh
kbatch k8s job.sh --type pytorchjob -o manifest.yaml
kbatch k8s job.sh --namespace ml --dry-run
cat job.sh | kbatch k8s --type job
```

---

## kbatch convert

Convert a job script between HPC schedulers.

```
kbatch convert [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--to` | | (required) | Target scheduler: `slurm`, `pbs`, `lsf`, `gridengine`, `htcondor`, `loadleveler` |
| `--from` | | (auto) | Source scheduler (required when reading stdin) |
| `--output` | `-o` | stdout | Output file path |
| `--strict` | | `false` | Error on lossy translation |

```bash
kbatch convert --to pbs job.sh
kbatch convert --from slurm --to lsf job.sh -o job.lsf
kbatch convert --to pbs --strict job.sh
cat job.sh | kbatch convert --to gridengine --from slurm
```

---

## kbatch detect

Detect the scheduler type of an HPC script.

```
kbatch detect [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--format` | `-f` | `json` | Output format: `json`, `yaml` |

```bash
kbatch detect job.sh
kbatch detect job.sh --format yaml
cat job.sh | kbatch detect
```

---

## kbatch validate

Check a job script for syntax errors without producing output.

```
kbatch validate [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--scheduler` | `-s` | (auto) | Scheduler type |
| `--strict` | | `false` | Enable strict validation mode |

Prints `OK: valid` to stderr on success. Exits non-zero on errors.

```bash
kbatch validate job.sh
kbatch validate job.sh --scheduler slurm --strict
cat job.sh | kbatch validate
```

---

## kbatch deploy

Deploy an HPC job script to cloud via SkyPilot.

```
kbatch deploy <script> [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--dry-run` | | `false` | Show plan without launching |
| `--cluster` | `-c` | (from job name) | Cluster name |
| `--infra` | | (auto) | Target: `aws`, `gcp/REGION`, `azure`, `kubernetes` |
| `--spot` | | `false` | Use spot/preemptible instances |
| `--max-cost` | | `0` | Maximum hourly cost in USD (0 = unlimited) |

```bash
kbatch deploy job.sh
kbatch deploy job.sh --dry-run
kbatch deploy job.sh --infra aws --spot --max-cost 2.50
kbatch deploy job.sh -c my-cluster
```

---

## kbatch sky-config

Generate SkyPilot YAML from an HPC script (without launching).

```
kbatch sky-config [script] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--scheduler` | `-s` | (auto) | Source scheduler |
| `--infra` | | (none) | Target infrastructure |

```bash
kbatch sky-config job.sh > task.yaml
kbatch sky-config job.sh --infra gcp/us-central1
cat job.sh | kbatch sky-config -s slurm
```

---

## kbatch status

Show SkyPilot cluster status.

```
kbatch status [cluster]
```

```bash
kbatch status              # All clusters
kbatch status my-cluster   # Specific cluster
```

---

## kbatch logs

Show logs for a SkyPilot cluster job.

```
kbatch logs <cluster> [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--follow` | `-f` | `false` | Stream logs in real-time |

```bash
kbatch logs my-cluster
kbatch logs my-cluster -f
```

---

## kbatch cancel

Cancel jobs and optionally tear down a SkyPilot cluster.

```
kbatch cancel <cluster> [job-id] [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--no-teardown` | `false` | Cancel jobs without tearing down the cluster |

Default behavior (no `--no-teardown`): tears down the cluster via `sky down`.

```bash
kbatch cancel my-cluster                    # Tear down cluster
kbatch cancel my-cluster --no-teardown      # Cancel jobs, keep cluster
kbatch cancel my-cluster 42 --no-teardown   # Cancel specific job
```

---

## kbatch jobs

Manage SkyPilot managed spot jobs.

```
kbatch jobs                  # Show managed job queue
kbatch jobs queue            # Same as above
kbatch jobs cancel <job-id>  # Cancel a managed spot job
```

```bash
kbatch jobs
kbatch jobs cancel 42
```

---

## kbatch envvar

Cross-reference environment variables across schedulers.

### kbatch envvar lookup

```
kbatch envvar lookup <variable> [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--source` | `-s` | (auto) | Source scheduler |
| `--target` | `-t` | (all) | Target scheduler |
| `--json` | | `false` | Output as JSON |

```bash
kbatch envvar lookup SLURM_JOB_ID
kbatch envvar lookup SLURM_JOB_ID --target pbs
kbatch envvar lookup PBS_JOBID --json
```

### kbatch envvar list

```
kbatch envvar list [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--scheduler` | (all) | Filter to specific scheduler |
| `--class` | (all) | Filter by class: `derivable`, `runtime` |
| `--json` | `false` | Output as JSON |

```bash
kbatch envvar list
kbatch envvar list --scheduler slurm
kbatch envvar list --class runtime --json
```

---

## kbatch coverage

Directive coverage reporting.

```
kbatch coverage [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--scheduler` | (all) | Filter to specific scheduler |
| `--status` | (all) | Comma-separated: `supported`, `partial`, `ignored`, `unsupported` |
| `--format` | `markdown` | Output format: `markdown`, `json` |
| `--verify` | `false` | CI gate: exit non-zero if untested directives exist |

### kbatch coverage matrix

```
kbatch coverage matrix [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--concept` | (all) | Filter by concept name (case-insensitive substring) |

```bash
kbatch coverage
kbatch coverage --scheduler slurm --format json
kbatch coverage --verify
kbatch coverage matrix
kbatch coverage matrix --concept memory
```

---

## kbatch intelligence

Run the full intelligence analysis engine on an HPC script.

```
kbatch intelligence [file] [flags]
```

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--type` | `-t` | (auto) | Target K8s workload type (overrides auto-detection) |
| `--scheduler` | `-s` | (auto) | Source scheduler override |
| `--modules` | `-m` | (all) | Comma-separated list of modules to run |

Available modules: `optimize`, `memory`, `security`, `cost`, `checkpoint`, `elastic`, `data`, `profiling`, `carbon`

```bash
kbatch intelligence train.sh
kbatch intelligence train.sh --modules security,cost,memory
kbatch intelligence train.sh --type pytorchjob
cat job.sh | kbatch intelligence --modules cost
```

---

## kbatch apply

Translate and deploy an HPC script directly to Kubernetes.

```
kbatch apply [file] [flags]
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
kbatch apply train.sh
kbatch apply train.sh --namespace ml --wait
kbatch apply train.sh --dry-run
kbatch apply train.sh --context prod --type pytorchjob
```

---

## kbatch completion

Generate shell completion scripts.

```
kbatch completion [bash|zsh|fish|powershell]
```

```bash
source <(kbatch completion bash)
source <(kbatch completion zsh)
kbatch completion fish | source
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
kbatch parse job.sh | jq '.resources'
kbatch k8s job.sh | kubectl apply -f -
kbatch convert --to pbs job.sh > job.pbs
```

## Stdin Support

All parse-based commands accept stdin:

```bash
cat job.sh | kbatch parse
cat job.sh | kbatch k8s --type pytorchjob
cat job.sh | kbatch convert --to pbs --from slurm
cat job.sh | kbatch detect
cat job.sh | kbatch validate
cat job.sh | kbatch sky-config -s slurm
```
