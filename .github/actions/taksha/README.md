# Taksha GitHub Action

Validate HPC scripts and run intelligence analysis in CI/CD pipelines.

## Quick Start

```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'scripts/*.sh'
    command: 'validate'
```

## Features

- **Zero Configuration**: Auto-installs Taksha binary for your platform
- **Auto-Detection**: Detects scheduler type and ML framework automatically
- **9 Intelligence Modules**: Optimize, memory, security, cost, checkpoint, elastic, data, profiling, carbon
- **K8s Generation**: Convert HPC scripts to Kubernetes manifests
- **Multi-Platform**: Linux, macOS, Windows (amd64, arm64)

## Examples

### Validate Scripts
```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'jobs/*.sh'
    command: 'validate'
```

### Full Intelligence Analysis
```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'train.sh'
    command: 'intelligence'
```

### Security Scan Only
```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'scripts/*.sh'
    command: 'intelligence'
    modules: 'security'
```

### Generate K8s Manifests
```yaml
- uses: lifeiscrazy/quantumhpc/.github/actions/taksha@main
  with:
    script_path: 'jobs/*.sh'
    command: 'k8s'
    namespace: 'ml-workloads'
```

## Documentation

See the [full guide](../../../docs/guides/github-action.md) for:
- All configuration options
- 10+ workflow examples
- Intelligence modules reference
- Troubleshooting guide

## License

MIT
