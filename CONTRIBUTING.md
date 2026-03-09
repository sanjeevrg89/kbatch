# Contributing to hpcparser

Thank you for your interest in contributing to hpcparser! This guide will help you get started.

## Prerequisites

- **Go** 1.25 or higher
- **Python** 3.9 or higher (for SDK contributions)
- **Git**

## Getting Started

```bash
# Clone the repository
git clone https://github.com/sanjeevrg89/quantumhpc.git
cd quantumhpc

# Install Go dependencies
go mod download

# Build the CLI
go build ./cmd/hpcparser

# Run tests
go test ./pkg/hpcparser/...
```

For Python SDK development:

```bash
cd sdk/hpcparser
pip install -e ".[dev]"
pytest
```

## Project Structure

```
pkg/hpcparser/           # Core Go library
├── ir/                  # JobSpec intermediate representation
├── parser/              # Registry and parser interface
├── schedulers/          # Scheduler-specific parsers
│   ├── slurm/          # Slurm (#SBATCH)
│   ├── pbs/            # PBS/Torque (#PBS)
│   ├── lsf/            # LSF (#BSUB)
│   ├── gridengine/     # Grid Engine (#$)
│   ├── htcondor/       # HTCondor (key=value)
│   └── loadleveler/    # LoadLeveler (#@)
├── skypilot/           # Sky Pilot YAML generation and deployment
└── errors/             # Structured error types
cmd/hpcparser/           # CLI tool
sdk/hpcparser/           # Python SDK
testdata/                # Test fixture scripts (120+ examples)
```

## How to Contribute

### Bug Reports

Use the [bug report template](https://github.com/sanjeevrg89/quantumhpc/issues/new?template=bug_report.yml). Include:
- Scheduler type and script content
- Expected vs actual output
- hpcparser version (`hpcparser --version`)

### Feature Requests

Use the [feature request template](https://github.com/sanjeevrg89/quantumhpc/issues/new?template=feature_request.yml). Start with the problem you are trying to solve.

### Code Contributions

1. Fork the repository
2. Create a feature branch: `git checkout -b feat/my-feature`
3. Make your changes with tests
4. Run the test suite: `go test ./pkg/hpcparser/...`
5. Commit using [Conventional Commits](https://www.conventionalcommits.org/): `feat(slurm): add array job parsing`
6. Open a pull request

## Coding Guidelines

### Go

- Follow standard Go conventions (`gofmt`, `go vet`)
- Add godoc comments on all exported symbols
- Use table-driven tests
- Wrap errors with context: `fmt.Errorf("parsing directives: %w", err)`

### Python SDK

- Type annotations on all public functions
- Docstrings with Args, Returns, Raises, and Example sections
- Follow Pydantic V2 patterns for model definitions

## Adding a New Scheduler

1. Create a new package under `pkg/hpcparser/schedulers/`
2. Implement the `parser.Parser` interface (Parse and Detect methods)
3. Register in `schedulers/register.go`
4. Add test fixtures under `testdata/`
5. Add benchmark test

See existing parsers (e.g., `schedulers/slurm/`) as reference.

## Testing

```bash
# All parser tests
go test ./pkg/hpcparser/...

# Specific scheduler
go test ./pkg/hpcparser/schedulers/slurm/...

# With coverage
go test -cover ./pkg/hpcparser/...

# Benchmarks
go test -bench BenchmarkParse ./pkg/hpcparser/schedulers/...

# Python SDK tests
cd sdk/hpcparser && pytest
```

## Pull Request Checklist

- [ ] Tests added or updated
- [ ] Documentation updated (if applicable)
- [ ] `go build ./cmd/hpcparser` passes
- [ ] `go test ./pkg/hpcparser/...` passes

## Versioning

See [VERSIONING.md](VERSIONING.md) for our semantic versioning policy and what constitutes a breaking change.

## License

By contributing, you agree that your contributions will be licensed under the Apache License 2.0 (see [LICENSE](LICENSE)).
