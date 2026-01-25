# Contributing to QuantumHPC

Thank you for your interest in contributing to QuantumHPC! This document provides guidelines and instructions for contributing.

---

## 📋 Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Getting Started](#getting-started)
- [Development Setup](#development-setup)
- [Project Structure](#project-structure)
- [How to Contribute](#how-to-contribute)
- [Coding Guidelines](#coding-guidelines)
- [Testing Guidelines](#testing-guidelines)
- [Pull Request Process](#pull-request-process)
- [Release Process](#release-process)

---

## Code of Conduct

This project adheres to a code of conduct that fosters an open and welcoming environment. By participating, you are expected to uphold this code.

- Be respectful and inclusive
- Welcome newcomers and help them learn
- Focus on constructive feedback
- Assume good intentions

---

## Getting Started

### Prerequisites

- **Go:** 1.21 or higher
- **kubectl:** 1.28 or higher
- **Docker:** 20.10 or higher
- **Terraform:** 1.5 or higher (for infrastructure contributions)
- **Access to a Kubernetes cluster** (kind, minikube, or cloud provider)

### Quick Start

```bash
# Clone the repository
git clone https://github.com/yourusername/quantumhpc.git
cd quantumhpc

# Install dependencies
go mod download

# Build the CLI
make build

# Run tests
make test

# Install locally
make install
```

---

## Development Setup

### 1. Set Up Your Environment

```bash
# Set Go environment
export GOPATH=$HOME/go
export PATH=$PATH:$GOPATH/bin

# Install development tools
go install golang.org/x/tools/cmd/goimports@latest
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
```

### 2. Set Up a Test Cluster

**Option A: Local Cluster (kind)**
```bash
kind create cluster --name quantumhpc-dev
kubectl cluster-info --context kind-quantumhpc-dev
```

**Option B: Cloud Cluster (AWS EKS)**
```bash
cd infrastructure/aws
terraform init
terraform apply
aws eks update-kubeconfig --name quantum-dev --region us-east-1
```

### 3. Install Operators

```bash
# Install Kueue
kubectl apply -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.14.0/manifests.yaml

# Install Training Operator
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.9.3"

# Install KubeRay
kubectl apply -k "github.com/ray-project/kuberay/ray-operator/config/default?ref=v1.4.2"
```

---

## Project Structure

```
quantumhpc/
├── cmd/                    # CLI applications
│   ├── quantum/           # Main quantum CLI
│   └── webhook/           # Admission webhook server
├── pkg/                    # Core packages
│   ├── slurm/             # Slurm parser
│   ├── parser/            # Multi-scheduler parsers
│   ├── translate/         # Workload translators
│   ├── scheduler/         # Kueue integration
│   ├── k8s/               # Kubernetes client
│   ├── jobs/              # Job tracking
│   ├── cloud/             # Cloud provider integrations
│   └── bootstrap/         # Auto-configuration
├── infrastructure/         # Terraform configs
│   ├── aws/               # AWS EKS
│   ├── azure/             # Azure AKS
│   └── gcp/               # Google GKE
├── test/                   # Integration tests
│   └── fixtures/          # Sample HPC scripts
├── examples/               # Usage examples
├── docs/                   # Documentation
└── Makefile               # Build automation
```

---

## How to Contribute

### Types of Contributions

1. **Bug Reports** - Report issues via GitHub Issues
2. **Feature Requests** - Propose new features
3. **Code Contributions** - Submit pull requests
4. **Documentation** - Improve docs, examples, guides
5. **Testing** - Add tests, improve coverage
6. **Infrastructure** - Terraform, Kubernetes configs

### Finding Issues to Work On

- Check [GitHub Issues](https://github.com/yourusername/quantumhpc/issues)
- Look for `good-first-issue` label for beginners
- Look for `help-wanted` label for priority items
- Check PROJECT-STATUS.md for critical gaps

### Reporting Bugs

When reporting bugs, include:

```markdown
**Description:** Clear description of the bug

**Steps to Reproduce:**
1. Run command: `quantum submit example.sh`
2. Check output
3. See error

**Expected Behavior:** Job should submit successfully

**Actual Behavior:** Error: "connection refused"

**Environment:**
- OS: macOS 14.5
- Go version: 1.21.5
- Kubernetes version: 1.28.3
- QuantumHPC version: 0.2.0

**Logs:**
```
paste logs here
```

---

## Coding Guidelines

### Go Style

Follow standard Go conventions:

```bash
# Format code
gofmt -w .

# Run linter
golangci-lint run

# Organize imports
goimports -w .
```

### Code Style Rules

1. **Formatting**
   - Use `gofmt` for formatting
   - 100-character line limit
   - Tab indentation

2. **Naming**
   - PascalCase for exported functions
   - camelCase for unexported functions
   - Descriptive variable names (avoid single letters except for loops)

3. **Error Handling**
   - Always check errors
   - Wrap errors with context: `fmt.Errorf("parsing script: %w", err)`
   - Return errors, don't panic (except for truly unrecoverable situations)

4. **Comments**
   - Document all exported functions
   - Use complete sentences
   - Explain "why", not "what"

### Example Code

```go
package parser

import (
    "context"
    "fmt"
)

// ParseSlurmScript parses a Slurm batch script and extracts job specifications.
// It supports all standard #SBATCH directives and auto-detects workload types.
func ParseSlurmScript(ctx context.Context, scriptPath string) (*JobSpec, error) {
    content, err := os.ReadFile(scriptPath)
    if err != nil {
        return nil, fmt.Errorf("reading script %s: %w", scriptPath, err)
    }

    // Parse directives
    spec := &JobSpec{}
    if err := parseDirectives(content, spec); err != nil {
        return nil, fmt.Errorf("parsing directives: %w", err)
    }

    return spec, nil
}
```

### Commit Message Format

Use [Conventional Commits](https://www.conventionalcommits.org/):

```
<type>(<scope>): <subject>

<body>

<footer>
```

**Types:**
- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation changes
- `test`: Adding tests
- `refactor`: Code refactoring
- `perf`: Performance improvements
- `chore`: Maintenance tasks

**Examples:**
```
feat(parser): add HTCondor parser support

Implement HTCondor ClassAd parser to support HTCondor
job submissions. Handles all standard attributes and
requirements expressions.

Closes #123

---

fix(translator): correct GPU resource allocation for Ray

Ray translator was requesting GPUs incorrectly for
multi-node jobs. This fixes the resource calculation
to properly request GPUs per worker.

Fixes #456
```

---

## Testing Guidelines

### Writing Tests

**Unit Tests:**
- Place tests in `*_test.go` files
- Use table-driven tests for multiple scenarios
- Aim for 80%+ coverage for new code

**Example:**
```go
func TestParseSlurmScript(t *testing.T) {
    tests := []struct {
        name    string
        script  string
        want    *JobSpec
        wantErr bool
    }{
        {
            name: "basic pytorch job",
            script: `#!/bin/bash
#SBATCH --job-name=train
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
python train.py`,
            want: &JobSpec{
                Name:  "train",
                Nodes: 4,
                GPUs:  8,
            },
            wantErr: false,
        },
        // More test cases...
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := ParseSlurmScript(context.Background(), tt.script)
            if (err != nil) != tt.wantErr {
                t.Errorf("ParseSlurmScript() error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if !reflect.DeepEqual(got, tt.want) {
                t.Errorf("ParseSlurmScript() = %v, want %v", got, tt.want)
            }
        })
    }
}
```

### Running Tests

```bash
# Run all tests
make test

# Run specific package tests
go test ./pkg/slurm/...

# Run with coverage
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run integration tests
./test/integration_test.sh
```

### Test Coverage Goals

- **New code:** 80%+ coverage required
- **Critical paths:** 95%+ coverage (parsers, translators)
- **Overall project:** Target 60% for beta, 80% for production

---

## Pull Request Process

### Before Submitting

1. **Create an issue first** (for significant changes)
2. **Fork the repository**
3. **Create a feature branch:** `git checkout -b feat/my-feature`
4. **Write code + tests**
5. **Run tests:** `make test`
6. **Run linters:** `golangci-lint run`
7. **Update documentation** if needed
8. **Commit with conventional commits**

### PR Checklist

- [ ] Tests added/updated
- [ ] Documentation updated
- [ ] Linters pass (`golangci-lint run`)
- [ ] Tests pass (`make test`)
- [ ] Commit messages follow conventions
- [ ] PR description explains changes
- [ ] Linked to related issue(s)

### PR Template

```markdown
## Description
Brief description of changes

## Motivation
Why is this change needed?

## Changes
- Added X feature
- Fixed Y bug
- Updated Z documentation

## Testing
How was this tested?
- [ ] Unit tests added
- [ ] Integration tests pass
- [ ] Manual testing performed

## Checklist
- [ ] Tests pass
- [ ] Linters pass
- [ ] Documentation updated
- [ ] Conventional commits used

## Related Issues
Closes #123
Related to #456
```

### Review Process

1. Submit PR
2. Automated checks run (tests, linters)
3. Code review by maintainer
4. Address feedback
5. Approval
6. Merge to main

**Response Times:**
- Initial review: Within 2-3 days
- Follow-up reviews: Within 1-2 days

---

## Release Process

### Versioning

We use [Semantic Versioning](https://semver.org/):

- **Major** (1.0.0): Breaking changes
- **Minor** (0.1.0): New features, backwards compatible
- **Patch** (0.0.1): Bug fixes

### Release Checklist

1. Update version in `go.mod`
2. Update RELEASE_NOTES.md
3. Tag release: `git tag v0.2.0`
4. Push tag: `git push origin v0.2.0`
5. GitHub Actions creates release artifacts
6. Publish release notes

---

## Development Workflow

### Typical Workflow

```bash
# 1. Create feature branch
git checkout -b feat/htcondor-parser

# 2. Make changes
vim pkg/parser/htcondor.go
vim pkg/parser/htcondor_test.go

# 3. Test frequently
go test ./pkg/parser/...

# 4. Commit incrementally
git add pkg/parser/htcondor.go
git commit -m "feat(parser): add HTCondor ClassAd parsing"

git add pkg/parser/htcondor_test.go
git commit -m "test(parser): add HTCondor parser tests"

# 5. Push and create PR
git push origin feat/htcondor-parser
# Create PR on GitHub

# 6. Address review feedback
# Make changes, commit, push

# 7. Merge after approval
# Maintainer will merge
```

---

## Getting Help

- **Documentation:** Check docs/ directory
- **GitHub Issues:** Ask questions
- **Discussions:** GitHub Discussions for general topics
- **Email:** maintainer@quantumhpc.io

---

## License

By contributing, you agree that your contributions will be licensed under the same license as the project (see LICENSE file).

---

## Recognition

Contributors will be recognized in:
- CONTRIBUTORS.md file
- Release notes
- Project website

Thank you for contributing to QuantumHPC! 🚀
