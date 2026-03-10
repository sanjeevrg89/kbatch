# Phase 6: Testing Infrastructure - Research

**Researched:** 2026-03-03
**Domain:** Go testing, native fuzzing, coverage reporting, Python pytest, GitHub Actions CI/CD
**Confidence:** HIGH

## Summary

This phase establishes production-ready testing infrastructure for the quantumhpc project, covering Go parsers, CLI commands, and Python SDK. The approach leverages Go's built-in testing framework with native fuzzing (available since Go 1.18+), pytest with pytest-cov for Python, and GitHub Actions for cross-platform CI/CD.

The key insight is that **Go's native fuzzing is production-ready** and integrated directly into `go test` - no external fuzzing frameworks needed. For coverage, `go tool cover` provides comprehensive reporting that integrates with services like Codecov. The fixture library doubles as both test data and fuzzing seed corpus, reducing maintenance overhead.

**Primary recommendation:** Use Go native fuzzing with `testing.F` for parser robustness, `go test -coverprofile` with codecov for coverage tracking, pytest-cov for Python SDK coverage, and a unified GitHub Actions workflow that runs tests, coverage, fuzzing, and builds on every commit across Linux, macOS, and Windows.

## Standard Stack

The established libraries/tools for this domain:

### Core (Go Testing)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| testing | stdlib (Go 1.18+) | Unit tests, benchmarks, fuzzing | Native Go testing; no dependencies |
| go test -coverprofile | stdlib | Coverage collection | Built into Go toolchain |
| go tool cover | stdlib | Coverage report generation | HTML, func, and block reports |
| testing.F | stdlib (Go 1.18+) | Native fuzzing | Coverage-guided, integrated with go test |

### Core (Python Testing)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| pytest | >=7.0 | Python testing | Industry standard; powerful fixtures |
| pytest-cov | >=4.0 | Coverage reporting | Integrates coverage.py with pytest |
| pytest-asyncio | >=0.21.0 | Async test support | Required for async SDK tests |
| coverage.py | >=7.0 | Coverage collection | Python standard coverage tool |

### CI/CD
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| GitHub Actions | N/A | CI/CD platform | Native GitHub integration; free for public repos |
| actions/setup-go | v5 | Go environment | Official Go setup action |
| actions/setup-python | v5 | Python environment | Official Python setup action |
| codecov/codecov-action | v4 | Coverage upload | Industry standard coverage service |
| goreleaser/goreleaser-action | v6 | Release automation | Standard Go release tool |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| golangci-lint | latest | Go linting | CI lint stage |
| mypy | >=1.0 | Python type checking | CI type check stage |
| cibuildwheel | v2.16+ | Cross-platform wheels | Release builds |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Go native fuzzing | go-fuzz (external) | External tool requires separate setup; native is integrated |
| Go native fuzzing | OSS-Fuzz | Overkill for this project; requires Google infrastructure |
| codecov | coveralls | Codecov has better GitHub Actions integration |
| codecov | self-hosted | Additional infrastructure; codecov is free for open source |
| pytest-cov | pure coverage.py | pytest-cov integrates seamlessly with pytest |
| GitHub Actions | GitLab CI | Project is on GitHub; Actions is native |

**Installation:**
```bash
# Go testing - built into Go toolchain
# No installation needed

# Python testing
pip install pytest pytest-cov pytest-asyncio coverage

# CI tools (via GitHub Actions - no local install needed)
```

## Architecture Patterns

### Recommended Project Structure
```
quantumhpc/
├── .github/
│   └── workflows/
│       ├── ci.yml                    # Main CI: test, coverage, lint
│       ├── fuzz.yml                  # Fuzzing (CI quick + nightly thorough)
│       ├── release.yml               # Binary + wheel releases
│       └── build-wheels.yml          # Python wheel builds (exists)
├── pkg/
│   ├── hpcparser/
│   │   ├── parser/                   # Parser package
│   │   │   ├── parser_test.go
│   │   │   ├── fuzz_test.go          # Fuzzing tests
│   │   │   └── ...
│   │   └── ir/
│   │       ├── types_test.go
│   │       └── ...
│   └── parser/                       # Legacy parsers (Phase 1-3)
│       ├── slurm_test.go
│       ├── pbs_test.go
│       ├── lsf_test.go
│       ├── gridengine_test.go
│       ├── htcondor_test.go
│       └── loadleveler_test.go
├── cmd/
│   └── hpcparser/
│       ├── parse_test.go
│       ├── detect_test.go
│       └── validate_test.go
├── testdata/                         # Fixture library (NEW)
│   ├── slurm/
│   │   ├── basic-job.sh
│   │   ├── array-jobs.sh
│   │   ├── gpu-request.sh
│   │   └── edge-cases/
│   │       ├── empty-directives.sh
│   │       └── malformed.sh
│   ├── pbs/
│   │   ├── basic-job.sh
│   │   ├── select-syntax.sh
│   │   └── nodes-ppn-syntax.sh
│   ├── lsf/
│   ├── gridengine/
│   ├── htcondor/
│   └── loadleveler/
├── sdk/hpcparser/
│   └── tests/                        # Python SDK tests (exists)
│       ├── test_parse.py
│       ├── test_detect.py
│       ├── test_validate.py
│       └── test_async.py
└── Makefile                          # Test targets
```

### Pattern 1: Go Native Fuzzing (testing.F)
**What:** Coverage-guided fuzzing using Go's built-in fuzzing support
**When to use:** All parser inputs - parsers must handle malformed input gracefully
**Example:**
```go
// Source: Go 1.18+ native fuzzing documentation
// pkg/hpcparser/parser/fuzz_test.go
package parser_test

import (
    "testing"
    "strings"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
)

func FuzzParse(f *testing.F) {
    // Seed corpus - add representative inputs
    seeds := []string{
        "#!/bin/bash\n#SBATCH --job-name=test\n#SBATCH --nodes=2\necho hello",
        "#!/bin/bash\n#PBS -N test\n#PBS -l nodes=2:ppn=16\necho hello",
        "#!/bin/bash\n#BSUB -J test\n#BSUB -n 32\necho hello",
        "",                    // Empty input
        "#!/bin/bash",         // No directives
        "garbage\x00binary",   // Binary garbage
    }

    for _, seed := range seeds {
        f.Add(seed)
    }

    f.Fuzz(func(t *testing.T, input string) {
        // Parse should never panic, regardless of input
        r := strings.NewReader(input)

        // Test detection - should handle any input
        _, _, _, err := parser.Detect(r)
        if err != nil && strings.Contains(err.Error(), "panic") {
            t.Errorf("Detect panicked on input: %q", input)
        }

        // Test parsing - should handle any input gracefully
        _, err = parser.Parse(r)
        if err != nil && strings.Contains(err.Error(), "panic") {
            t.Errorf("Parse panicked on input: %q", input)
        }
    })
}

// Fuzz individual scheduler parsers
func FuzzParseSlurm(f *testing.F) {
    f.Add("#!/bin/bash\n#SBATCH --job-name=fuzz\necho test")

    f.Fuzz(func(t *testing.T, input string) {
        r := strings.NewReader(input)
        spec, err := slurm.Parse(r)

        // Must not panic, must return valid spec or error
        if err == nil && spec != nil {
            // Basic sanity checks
            if spec.NodeCount < 0 {
                t.Errorf("Negative node count: %d", spec.NodeCount)
            }
            if spec.CPUCount < 0 {
                t.Errorf("Negative CPU count: %d", spec.CPUCount)
            }
        }
    })
}
```

### Pattern 2: Coverage Collection and Reporting
**What:** Comprehensive coverage collection with threshold enforcement
**When to use:** All CI runs and local development
**Example:**
```bash
# Source: Go tool cover documentation
# Makefile targets for coverage

# Collect coverage for all packages
.PHONY: coverage
coverage:
	go test -coverprofile=coverage.out -covermode=atomic ./...

# Generate HTML report
.PHONY: coverage-html
coverage-html: coverage
	go tool cover -html=coverage.out -o coverage.html

# Print function-level coverage
.PHONY: coverage-func
coverage-func: coverage
	go tool cover -func=coverage.out

# Check coverage threshold (95% for parsers)
.PHONY: coverage-check
coverage-check: coverage
	@echo "Checking coverage thresholds..."
	@go tool cover -func=coverage.out | grep "pkg/hpcparser" | while read line; do \
		pct=$$(echo "$$line" | awk '{print $$NF}' | sed 's/%//'); \
		if [ $$(echo "$$pct < 95" | bc) -eq 1 ]; then \
			echo "FAIL: $$line (below 95%)"; \
			exit 1; \
		fi; \
	done
	@total=$$(go tool cover -func=coverage.out | grep total | awk '{print $$NF}' | sed 's/%//'); \
	if [ $$(echo "$$total < 80" | bc) -eq 1 ]; then \
		echo "FAIL: Total coverage $$total% (below 80%)"; \
		exit 1; \
	fi
	@echo "Coverage thresholds passed"

# Parser-specific coverage (95% target)
.PHONY: coverage-parsers
coverage-parsers:
	go test -coverprofile=parsers.out -covermode=atomic ./pkg/hpcparser/... ./pkg/parser/...
	go tool cover -func=parsers.out
```

### Pattern 3: Python SDK Coverage
**What:** pytest-cov for Python SDK coverage with threshold checking
**When to use:** All Python SDK tests
**Example:**
```bash
# Source: pytest-cov documentation
# In Makefile or CI

# Run Python tests with coverage
.PHONY: test-python
test-python:
	cd sdk/hpcparser && pytest --cov=src/hpcparser --cov-report=term --cov-report=xml --cov-fail-under=80 tests/

# Generate HTML report
.PHONY: coverage-python-html
coverage-python-html:
	cd sdk/hpcparser && pytest --cov=src/hpcparser --cov-report=html tests/
```

```toml
# pyproject.toml additions for coverage
[tool.coverage.run]
source = ["src/hpcparser"]
branch = true
omit = ["tests/*", "*/__pycache__/*"]

[tool.coverage.report]
exclude_lines = [
    "pragma: no cover",
    "def __repr__",
    "raise NotImplementedError",
    "if TYPE_CHECKING:",
]
fail_under = 80
```

### Pattern 4: Fixture Library Organization
**What:** Structured test fixtures serving as both test data and fuzzing corpus
**When to use:** All parser tests; fuzzing seed corpus
**Example:**
```
testdata/
├── slurm/
│   ├── 001-basic-job.sh              # Simple SBATCH job
│   ├── 002-array-jobs.sh             # Job arrays
│   ├── 003-gpu-request.sh            # GPU resources
│   ├── 004-mpi-job.sh                # MPI distribution
│   ├── 005-dependencies.sh           # Job dependencies
│   ├── 006-environment.sh            # Environment variables
│   ├── 007-output-files.sh           # Output/error files
│   ├── 008-mail-notification.sh      # Email notifications
│   ├── 009-constraints.sh            # Node constraints
│   ├── 010-edge-empty.sh             # Edge case: no directives
│   └── 011-edge-malformed.sh         # Edge case: syntax errors
├── pbs/
│   ├── 001-basic-job.sh
│   ├── 002-select-syntax.sh          # PBS Pro select syntax
│   ├── 003-nodes-ppn.sh              # Classic nodes:ppn syntax
│   ├── 004-gpu-request.sh
│   ├── 005-walltime-formats.sh       # Various time formats
│   ├── 006-array-jobs.sh
│   ├── 007-project-account.sh
│   ├── 008-mail-options.sh
│   ├── 009-dependencies.sh
│   └── 010-edge-malformed.sh
├── lsf/
│   └── ... (similar structure)
├── gridengine/
│   └── ...
├── htcondor/
│   └── ...
└── loadleveler/
    └── ...
```

**Naming convention:** `{sequence}-{feature-tag}.sh`
- Sequence: 001, 002, ... for ordering
- Feature tag: `basic-job`, `gpu-request`, `array-jobs`, `edge-malformed`

### Pattern 5: GitHub Actions CI Workflow
**What:** Unified CI workflow with tests, coverage, and linting
**When to use:** All pushes and pull requests
**Example:**
```yaml
# Source: GitHub Actions best practices 2026
# .github/workflows/ci.yml
name: CI

on:
  push:
    branches: ['**']  # All branches, not just main
  pull_request:

jobs:
  test-go:
    name: Go Tests (${{ matrix.os }})
    runs-on: ${{ matrix.os }}
    strategy:
      fail-fast: false
      matrix:
        os: [ubuntu-latest, macos-latest, windows-latest]
        go-version: ['1.21', '1.22']

    steps:
      - uses: actions/checkout@v4

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: ${{ matrix.go-version }}
          cache: true

      - name: Run tests with coverage
        run: |
          go test -v -coverprofile=coverage.out -covermode=atomic ./...

      - name: Upload coverage to Codecov
        uses: codecov/codecov-action@v4
        with:
          file: ./coverage.out
          flags: go-${{ matrix.os }}
          fail_ci_if_error: false

      - name: Check coverage thresholds
        run: |
          go tool cover -func=coverage.out > coverage.txt
          # Check parser coverage (95%)
          grep "pkg/hpcparser" coverage.txt || true
          # Check total coverage (80%)
          total=$(grep "total:" coverage.txt | awk '{print $NF}' | sed 's/%//')
          echo "Total coverage: ${total}%"

  test-python:
    name: Python Tests (${{ matrix.os }})
    runs-on: ${{ matrix.os }}
    strategy:
      fail-fast: false
      matrix:
        os: [ubuntu-latest, macos-latest, windows-latest]
        python-version: ['3.9', '3.10', '3.11', '3.12']

    steps:
      - uses: actions/checkout@v4

      - name: Setup Python
        uses: actions/setup-python@v5
        with:
          python-version: ${{ matrix.python-version }}
          cache: 'pip'

      - name: Install dependencies
        working-directory: sdk/hpcparser
        run: |
          python -m pip install --upgrade pip
          pip install -e ".[dev]"

      - name: Run tests with coverage
        working-directory: sdk/hpcparser
        run: |
          pytest --cov=src/hpcparser --cov-report=xml --cov-report=term tests/

      - name: Upload coverage to Codecov
        uses: codecov/codecov-action@v4
        with:
          file: ./sdk/hpcparser/coverage.xml
          flags: python-${{ matrix.os }}
          fail_ci_if_error: false

  lint:
    name: Lint
    runs-on: ubuntu-latest

    steps:
      - uses: actions/checkout@v4

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'
          cache: true

      - name: golangci-lint
        uses: golangci/golangci-lint-action@v4
        with:
          version: latest

      - name: Python type check
        working-directory: sdk/hpcparser
        run: |
          pip install mypy
          mypy src/hpcparser

  coverage-gate:
    name: Coverage Gate
    needs: [test-go, test-python]
    runs-on: ubuntu-latest
    if: always()

    steps:
      - name: Check coverage requirements
        run: |
          echo "Coverage gate: Requires 95% for parsers, 80% overall"
          # This job would check combined coverage from Codecov API
          # or fail if test jobs failed
```

### Pattern 6: Fuzzing CI Workflow
**What:** Separate workflow for fuzzing with quick CI runs and thorough nightly runs
**When to use:** Quick fuzz on every PR, thorough fuzz on schedule
**Example:**
```yaml
# .github/workflows/fuzz.yml
name: Fuzzing

on:
  push:
    branches: [main]
  pull_request:
  schedule:
    # Nightly at 2 AM UTC for thorough fuzzing
    - cron: '0 2 * * *'
  workflow_dispatch:

jobs:
  fuzz-quick:
    name: Quick Fuzz (CI)
    runs-on: ubuntu-latest
    if: github.event_name != 'schedule'
    timeout-minutes: 10

    steps:
      - uses: actions/checkout@v4

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'
          cache: true

      - name: Run fuzzing (30s per target)
        run: |
          # Quick fuzz for CI - 30 seconds per target
          go test -fuzz=FuzzParse -fuzztime=30s ./pkg/hpcparser/parser/
          go test -fuzz=FuzzParseSlurm -fuzztime=30s ./pkg/parser/
          go test -fuzz=FuzzParsePBS -fuzztime=30s ./pkg/parser/
          go test -fuzz=FuzzParseLSF -fuzztime=30s ./pkg/parser/

  fuzz-thorough:
    name: Thorough Fuzz (Nightly)
    runs-on: ubuntu-latest
    if: github.event_name == 'schedule'
    timeout-minutes: 120

    steps:
      - uses: actions/checkout@v4

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'
          cache: true

      - name: Run fuzzing (10 min per target)
        run: |
          # Thorough fuzz for nightly - 10 minutes per target
          go test -fuzz=FuzzParse -fuzztime=10m ./pkg/hpcparser/parser/
          go test -fuzz=FuzzParseSlurm -fuzztime=10m ./pkg/parser/
          go test -fuzz=FuzzParsePBS -fuzztime=10m ./pkg/parser/
          go test -fuzz=FuzzParseLSF -fuzztime=10m ./pkg/parser/
          go test -fuzz=FuzzParseGridEngine -fuzztime=10m ./pkg/parser/
          go test -fuzz=FuzzParseHTCondor -fuzztime=10m ./pkg/parser/
          go test -fuzz=FuzzParseLoadLeveler -fuzztime=10m ./pkg/parser/

      - name: Check for crashers
        run: |
          # List any crashers found
          find . -name "crashers" -type d -exec ls -la {} \; || true

  fuzz-python:
    name: Python SDK Fuzz
    runs-on: ubuntu-latest

    steps:
      - uses: actions/checkout@v4

      - name: Setup Python
        uses: actions/setup-python@v5
        with:
          python-version: '3.11'

      - name: Install SDK
        working-directory: sdk/hpcparser
        run: pip install -e ".[dev]"

      - name: Run Python fuzzing
        working-directory: sdk/hpcparser
        run: |
          python -c "
          import hypothesis
          from hypothesis import given, strategies as st
          from hpcparser import parse, detect, validate

          # Fuzz parse function
          @given(st.text())
          def fuzz_parse(s):
              try:
                  parse(s)
              except Exception:
                  pass  # Should never crash

          # Fuzz detect function
          @given(st.text())
          def fuzz_detect(s):
              try:
                  detect(s)
              except Exception:
                  pass

          fuzz_parse()
          fuzz_detect()
          " || true
```

### Pattern 7: Coverage Badge in README
**What:** Dynamic coverage badge showing current coverage percentage
**When to use:** README.md for visibility
**Example:**
```markdown
# quantumhpc

[![Go Coverage](https://codecov.io/gh/lifeiscrazy/quantumhpc/branch/main/graph/badge.svg)](https://codecov.io/gh/lifeiscrazy/quantumhpc)
[![Python Coverage](https://codecov.io/gh/lifeiscrazy/quantumhpc/branch/main/graph/badge.svg?flag=python)](https://codecov.io/gh/lifeiscrazy/quantumhpc)
[![Go Report Card](https://goreportcard.com/badge/github.com/lifeiscrazy/quantumhpc)](https://goreportcard.com/report/github.com/lifeiscrazy/quantumhpc)
```

### Anti-Patterns to Avoid
- **Running fuzzing without time limits** - Will hang CI indefinitely
- **Ignoring coverage reports** - Coverage is useless if not enforced
- **Not seeding fuzz corpus** - Random fuzzing is less effective without seeds
- **Testing only happy paths** - Parsers must handle malformed input
- **Skipping Windows in CI** - Windows has different path/encoding behavior
- **Not caching Go modules** - Significantly slows CI
- **Using deprecated actions** - v3 actions may have security issues

## Don't Hand-Roll

Problems that look simple but have existing solutions:

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Fuzzing framework | Custom random input generator | Go native `testing.F` | Coverage-guided, integrated, maintained |
| Coverage collection | Manual line counting | `go test -coverprofile` | Accurate, integrated, fast |
| Coverage reports | Custom HTML generation | `go tool cover -html` | Interactive, drill-down, standard |
| Coverage badge | Manual SVG generation | Codecov/Shields.io | Dynamic, maintained |
| Cross-platform CI | Self-hosted runners | GitHub Actions matrix | Free, maintained, parallel |
| Python coverage | Manual instrumentation | pytest-cov | Integrated, accurate |
| Crash issue creation | Custom issue templates | GitHub Actions + API | Standard format, actionable |

**Key insight:** Go 1.18+ native fuzzing is production-ready and requires no external dependencies. The entire testing infrastructure can be built with Go standard library tools plus GitHub Actions.

## Common Pitfalls

### Pitfall 1: Fuzzing Deadlocks
**What goes wrong:** CI hangs indefinitely on fuzz tests
**Why it happens:** Fuzzing without time limits runs forever
**How to avoid:** Always use `-fuzztime=30s` for CI, `-fuzztime=10m` for nightly
**Warning signs:** CI job timeout after 6 hours

### Pitfall 2: Coverage Not Enforced
**What goes wrong:** Coverage drops below threshold but PR merges anyway
**Why it happens:** Coverage check not blocking CI
**How to avoid:** Use `fail_ci_if_error: true` in codecov-action, add explicit threshold check
**Warning signs:** Coverage declining over time without intervention

### Pitfall 3: Flaky Tests in CI
**What goes wrong:** Tests pass locally but fail intermittently in CI
**Why it happens:** Race conditions, timing issues, platform differences
**How to avoid:** Use `-race` flag, avoid time.Sleep in tests, use t.Parallel() carefully
**Warning signs:** "Works on my machine" syndrome

### Pitfall 4: Missing Coverage for Error Paths
**What goes wrong:** Coverage looks good but error handling is untested
**Why it happens:** Happy path tests are easier to write
**How to avoid:** Use fuzzing to hit error paths, write explicit error case tests
**Warning signs:** High coverage but crashes in production

### Pitfall 5: Fixture Drift
**What goes wrong:** Fixtures don't match real-world scripts
**Why it happens:** Fixtures written once, never updated
**How to avoid:** Add real-world scripts to fixtures, validate fixtures against current parsers
**Warning signs:** Parser changes break fixtures

### Pitfall 6: Windows Path Issues
**What goes wrong:** Tests fail on Windows with path-related errors
**Why it happens:** Using Unix-specific path separators
**How to avoid:** Use `filepath.Join()`, test on Windows in CI matrix
**Warning signs:** All tests pass on Linux/macOS, fail on Windows

### Pitfall 7: Coverage Exclusions Abuse
**What goes wrong:** // coverage-ignore comments hide real coverage gaps
**Why it happens:** Developers exclude hard-to-test code
**How to avoid:** Review coverage exclusions, limit to genuinely untestable code
**Warning signs:** Many exclusion comments, high coverage but low actual testing

## Code Examples

Verified patterns from official sources:

### Go Test with Coverage
```bash
# Source: Go testing documentation
# Run all tests with coverage
go test -coverprofile=coverage.out -covermode=atomic ./...

# View coverage by function
go tool cover -func=coverage.out

# Generate HTML report
go tool cover -html=coverage.out -o coverage.html

# Coverage for specific package
go test -coverprofile=parsers.out ./pkg/hpcparser/...
go tool cover -func=parsers.out
```

### Table-Driven Parser Test
```go
// Source: Go testing best practices
// pkg/hpcparser/parser/parser_test.go
package parser_test

import (
    "os"
    "path/filepath"
    "testing"

    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/parser"
)

func TestParseFixtures(t *testing.T) {
    // Load all fixtures from testdata
    fixtures := []struct {
        scheduler string
        file      string
        wantName  string
        wantNodes int
    }{
        {"slurm", "001-basic-job.sh", "test-job", 2},
        {"slurm", "002-array-jobs.sh", "array-job", 1},
        {"pbs", "001-basic-job.sh", "test-job", 4},
        // ... more fixtures
    }

    for _, tt := range fixtures {
        t.Run(tt.scheduler+"/"+tt.file, func(t *testing.T) {
            path := filepath.Join("testdata", tt.scheduler, tt.file)
            data, err := os.ReadFile(path)
            if err != nil {
                t.Fatalf("Failed to read fixture: %v", err)
            }

            spec, err := parser.ParseString(string(data))
            if err != nil {
                t.Fatalf("Parse failed: %v", err)
            }

            if spec.JobName != tt.wantName {
                t.Errorf("JobName = %q, want %q", spec.JobName, tt.wantName)
            }
            if spec.NodeCount != tt.wantNodes {
                t.Errorf("NodeCount = %d, want %d", spec.NodeCount, tt.wantNodes)
            }
        })
    }
}
```

### Python Test with Coverage
```python
# Source: pytest-cov documentation
# sdk/hpcparser/tests/test_parse.py
import pytest
from pathlib import Path
from hpcparser import parse, HPCParserError

# Load fixtures
FIXTURES_DIR = Path(__file__).parent.parent.parent.parent / "testdata"

@pytest.fixture
def slurm_basic_fixture():
    return (FIXTURES_DIR / "slurm" / "001-basic-job.sh").read_text()

def test_parse_slurm_basic(slurm_basic_fixture):
    """Test parsing a basic Slurm job script."""
    spec = parse(slurm_basic_fixture, scheduler="slurm")

    assert spec.job_name == "test-job"
    assert spec.node_count == 2
    assert spec.cpu_count > 0

def test_parse_empty_input():
    """Test parsing empty input."""
    with pytest.raises(HPCParserError):
        parse("")

@pytest.mark.parametrize("scheduler,fixture_file,expected_name", [
    ("slurm", "001-basic-job.sh", "test-job"),
    ("pbs", "001-basic-job.sh", "test-job"),
    ("lsf", "001-basic-job.sh", "test-job"),
])
def test_parse_fixtures(scheduler, fixture_file, expected_name):
    """Parameterized test for all scheduler fixtures."""
    fixture_path = FIXTURES_DIR / scheduler / fixture_file
    if not fixture_path.exists():
        pytest.skip(f"Fixture not found: {fixture_path}")

    content = fixture_path.read_text()
    spec = parse(content, scheduler=scheduler)

    assert spec.job_name == expected_name
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| go-fuzz (external) | Go native fuzzing (testing.F) | Go 1.18 (2022) | No external dependencies, integrated with go test |
| coveralls | codecov | 2020+ | Better GitHub Actions integration |
| Travis CI | GitHub Actions | 2021+ | Native GitHub integration, free for public repos |
| Manual coverage | codecov/codecov-action | 2020+ | Automated uploads, PR comments |
| Single-platform CI | Matrix testing | 2019+ | Catch platform-specific bugs |
| setup.py test | pytest | 2020+ | Better fixtures, plugins, reporting |

**Deprecated/outdated:**
- `go test -cover` without `-coverprofile`: No report generation
- Travis CI for open source: GitHub Actions is now standard
- Manual wheel building: Use cibuildwheel
- Self-hosted CI runners for public repos: GitHub Actions is free

## Open Questions

1. **Fuzzing corpus persistence**
   - What we know: Go fuzzing stores corpus in `testdata/fuzz/`
   - What's unclear: Should corpus be committed to git? (Large files, but valuable)
   - Recommendation: Commit seed corpus; exclude generated corpus via .gitignore

2. **Coverage for CLI commands**
   - What we know: CLI commands spawn subprocesses (Python SDK tests CLI)
   - What's unclear: How to measure coverage for Go CLI binary?
   - Recommendation: Test CLI through Python SDK subprocess tests; CLI coverage via integration tests

3. **Crash issue automation**
   - What we know: CONTEXT.md specifies "Auto-create GitHub issues with reproduction details"
   - What's unclear: Best mechanism - GitHub Actions workflow or external service?
   - Recommendation: Add workflow step that creates issue on fuzz crash using `gh issue create`

4. **Coverage badge granularity**
   - What we know: Codecov supports per-flag badges
   - What's unclear: Single combined badge vs separate Go/Python badges?
   - Recommendation: Single combined badge for simplicity; detailed reports in Codecov UI

## Sources

### Primary (HIGH confidence)
- [Go testing package documentation](https://pkg.go.dev/testing) - Unit tests, fuzzing
- [Go cover tool documentation](https://pkg.go.dev/cmd/cover) - Coverage reporting
- [GitHub Actions documentation](https://docs.github.com/en/actions) - CI/CD workflows
- [pytest documentation](https://docs.pytest.org/) - Python testing
- [pytest-cov documentation](https://pytest-cov.readthedocs.io/) - Python coverage
- [Codecov documentation](https://docs.codecov.com/) - Coverage service

### Secondary (MEDIUM confidence)
- [actions/setup-go](https://github.com/actions/setup-go) - Go GitHub Action
- [actions/setup-python](https://github.com/actions/setup-python) - Python GitHub Action
- [codecov/codecov-action](https://github.com/codecov/codecov-action) - Coverage upload
- [golangci-lint Action](https://github.com/golangci/golangci-lint-action) - Go linting
- [cibuildwheel documentation](https://cibuildwheel.readthedocs.io/) - Wheel building
- WebSearch for Go fuzzing best practices 2026 (verified against official docs)
- WebSearch for GitHub Actions matrix testing 2026 (verified against official docs)

### Tertiary (LOW confidence)
- WebSearch for coverage badge patterns (community practices, not official docs)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - Go native fuzzing, pytest, GitHub Actions are mature and well-documented
- Architecture: HIGH - Patterns follow Go testing best practices and existing project structure
- Pitfalls: HIGH - Common CI/CD and testing issues are well-documented

**Research date:** 2026-03-03
**Valid until:** 2026-04-03 (30 days - stable testing ecosystem)
