# GitHub Action for Taksha

Run Taksha validation and intelligence analysis in your CI/CD pipelines with zero configuration.

## Quick Start

Add this to `.github/workflows/taksha.yml`:

```yaml
name: Validate HPC Scripts
on: [push, pull_request]

jobs:
  validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
        with:
          script_path: 'scripts/*.sh'
          command: 'validate'
```

That's it. Taksha will:
1. Auto-install the latest binary
2. Detect scheduler types
3. Validate all matched scripts
4. Report results in GitHub's UI

## Configuration

### Inputs

| Input | Required | Default | Description |
|-------|----------|---------|-------------|
| `script_path` | Yes | - | Path to HPC script(s), supports glob patterns |
| `command` | No | `validate` | Command: `validate`, `intelligence`, `detect`, `k8s`, `parse` |
| `fail_on_warning` | No | `false` | Fail CI on warnings (validate only) |
| `output_format` | No | `text` | Output format: `text`, `json`, `yaml` (detect/parse) |
| `version` | No | `latest` | Taksha version to install |
| `scheduler` | No | - | Source scheduler (overrides auto-detection) |
| `workload_type` | No | - | Target K8s workload type (overrides auto-detection) |
| `modules` | No | - | Comma-separated intelligence modules |
| `namespace` | No | `default` | Kubernetes namespace for k8s command |

### Outputs

| Output | Description |
|--------|-------------|
| `validation_passed` | `true` if all validations passed |
| `files_processed` | Number of files processed |
| `manifest_path` | Path to generated K8s manifest (k8s command only) |

## Examples

### 1. Validate Only

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'hpc/*.sh'
    command: 'validate'
```

Validates all `.sh` files in `hpc/` directory.

### 2. Full Intelligence Analysis

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'train.sh'
    command: 'intelligence'
```

Runs all 9 intelligence modules:
- Framework optimization (FSDP/DDP/ZeRO)
- GPU memory prediction
- Security scan
- Multi-cloud cost estimation
- Checkpoint strategy
- Elastic training config
- Data pipeline analysis
- Profiling injection
- Carbon footprint

### 3. Security Scan Only

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'scripts/*.sh'
    command: 'intelligence'
    modules: 'security'
```

Runs only the security module to detect:
- Hardcoded credentials
- Command injection risks
- Insecure dependencies

### 4. Cost & Memory Analysis

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'train.sh'
    command: 'intelligence'
    modules: 'cost,memory,carbon'
```

Focus on cost optimization:
- Multi-cloud pricing comparison
- Spot instance recommendations
- GPU VRAM prediction
- Carbon-aware region selection

### 5. Generate K8s Manifests

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'jobs/*.sh'
    command: 'k8s'
    namespace: 'ml-workloads'

- uses: actions/upload-artifact@v4
  with:
    name: k8s-manifests
    path: 'jobs/*.yaml'
```

Converts HPC scripts to Kubernetes manifests and saves as artifacts.

### 6. Strict Validation (Warnings as Errors)

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'scripts/*.sh'
    command: 'validate'
    fail_on_warning: 'true'
```

Fails CI if any warnings are found (recommended for production).

### 7. Detect Scheduler Types

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'legacy/*.sh'
    command: 'detect'
    output_format: 'json'
```

Identifies which scheduler each script targets.

### 8. Multi-Scheduler Matrix

```yaml
strategy:
  matrix:
    scheduler: [slurm, pbs, lsf]
    include:
      - scheduler: slurm
        script: 'examples/slurm.sh'
      - scheduler: pbs
        script: 'examples/pbs.sh'
      - scheduler: lsf
        script: 'examples/lsf.sh'

steps:
  - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
    with:
      script_path: ${{ matrix.script }}
      command: 'validate'
      scheduler: ${{ matrix.scheduler }}
```

Test scripts for multiple schedulers in parallel.

### 9. Override Auto-Detection

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'train.sh'
    command: 'k8s'
    scheduler: 'slurm'
    workload_type: 'pytorchjob'
```

Force specific scheduler parser and K8s workload type.

### 10. Pin Version

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'jobs/*.sh'
    command: 'validate'
    version: 'v2.0.0'
```

Use a specific Taksha version instead of latest.

## Complete Workflow

Here's a production-ready workflow with multiple jobs:

```yaml
name: HPC CI/CD Pipeline
on:
  push:
    paths:
      - '**.sh'
  pull_request:

jobs:
  # Quick validation
  validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
        with:
          script_path: 'scripts/*.sh'
          command: 'validate'

  # Security scan
  security:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
        with:
          script_path: 'scripts/*.sh'
          command: 'intelligence'
          modules: 'security'

  # Full intelligence on main script
  intelligence:
    runs-on: ubuntu-latest
    if: github.ref == 'refs/heads/main'
    steps:
      - uses: actions/checkout@v4
      - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
        with:
          script_path: 'scripts/train.sh'
          command: 'intelligence'

  # Generate K8s manifests
  k8s:
    runs-on: ubuntu-latest
    needs: validate
    steps:
      - uses: actions/checkout@v4
      - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
        with:
          script_path: 'scripts/*.sh'
          command: 'k8s'
          namespace: 'ml-jobs'
      - uses: actions/upload-artifact@v4
        with:
          name: manifests
          path: 'scripts/*.yaml'

  # Strict validation on PRs
  strict:
    runs-on: ubuntu-latest
    if: github.event_name == 'pull_request'
    steps:
      - uses: actions/checkout@v4
      - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
        with:
          script_path: 'scripts/*.sh'
          command: 'validate'
          fail_on_warning: 'true'
```

## Status Badge

Add a status badge to your README:

```markdown
[![Taksha Validation](https://github.com/<owner>/<repo>/actions/workflows/taksha.yml/badge.svg)](https://github.com/<owner>/<repo>/actions/workflows/taksha.yml)
```

Replace `<owner>` and `<repo>` with your GitHub username and repository name.

## Supported Platforms

The action automatically detects OS and architecture:

- **OS**: Linux, macOS, Windows
- **Architecture**: amd64, arm64

Binary is downloaded from [GitHub Releases](https://github.com/lifeiscrazy/quantumhpc/releases).

## Intelligence Modules

When using `command: intelligence`, you can select specific modules with the `modules` input:

| Module | Description |
|--------|-------------|
| `optimize` | Distributed training strategy (FSDP/DDP/ZeRO) |
| `memory` | GPU VRAM prediction and OOM risk |
| `security` | Script security scan (credentials, injection) |
| `cost` | Multi-cloud cost estimation with spot pricing |
| `checkpoint` | Checkpoint strategy and fault tolerance |
| `elastic` | Elastic training auto-scaling configuration |
| `data` | Data pipeline bottleneck detection |
| `profiling` | Framework-native profiler injection |
| `carbon` | Carbon emissions and sustainability analysis |

Run all modules (default):
```yaml
command: 'intelligence'
```

Run specific modules:
```yaml
command: 'intelligence'
modules: 'security,cost,memory'
```

## Supported Schedulers

Auto-detected or specified via `scheduler` input:

- **Slurm** - `slurm`
- **PBS/Torque** - `pbs`
- **LSF** - `lsf`
- **Grid Engine** - `gridengine`
- **HTCondor** - `htcondor`
- **LoadLeveler** - `loadleveler`

## Supported K8s Workload Types

Auto-detected or specified via `workload_type` input:

- `pytorchjob` - Kubeflow PyTorchJob
- `tfjob` - Kubeflow TFJob
- `jaxjob` - Kubeflow JAXJob
- `mpijob` - MPI Operator MPIJob
- `xgboostjob` - Kubeflow XGBoostJob
- `rayjob` - KubeRay RayJob
- `rayservice` - KubeRay RayService
- `daskjob` - Dask Operator DaskJob
- `sparkjob` - Spark Operator SparkApplication
- `vllm` - vLLM Deployment
- `kserve` - KServe InferenceService
- `job` - Plain Kubernetes Job

## Troubleshooting

### No files found matching pattern

Make sure the glob pattern is correct and files exist:

```yaml
script_path: 'scripts/*.sh'  # Correct
script_path: 'scripts/'      # Wrong - not a glob pattern
```

### Download failed

Check that the version exists in [releases](https://github.com/lifeiscrazy/quantumhpc/releases):

```yaml
version: 'v2.0.0'  # Correct - include 'v' prefix
version: '2.0.0'   # Wrong - missing 'v'
```

### Permission denied

The action automatically makes the binary executable. If you see permission errors, it's likely a filesystem issue. Check the runner's disk space:

```yaml
- run: df -h
```

## Advanced Usage

### Conditional Intelligence

Run full intelligence only on main branch:

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  if: github.ref == 'refs/heads/main'
  with:
    script_path: 'train.sh'
    command: 'intelligence'
```

### Save Intelligence Report

Capture the intelligence report as an artifact:

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'train.sh'
    command: 'intelligence'
  id: intel

- run: echo "${{ steps.intel.outputs.validation_passed }}" > report.txt

- uses: actions/upload-artifact@v4
  with:
    name: intelligence-report
    path: report.txt
```

### Use in Composite Actions

You can use the Taksha action inside your own composite actions:

```yaml
# .github/actions/my-action/action.yml
runs:
  using: 'composite'
  steps:
    - uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
      with:
        script_path: ${{ inputs.path }}
        command: 'validate'
```

## Exit Codes

The action uses standard exit codes:

- `0` - Success
- `1` - Validation/analysis failed
- `2` - Usage error (invalid input)

## Contributing

Found a bug or want a feature? [Open an issue](https://github.com/lifeiscrazy/quantumhpc/issues/new).

## License

MIT License - see [LICENSE](../../LICENSE) for details.
