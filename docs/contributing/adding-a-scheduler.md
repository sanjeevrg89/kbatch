# Adding a New Scheduler

This guide walks through adding a new HPC scheduler parser and generator to Taksha.

## 1. Create the Package

```bash
mkdir -p pkg/hpcparser/schedulers/newscheduler
```

Create the parser file:

```go
// pkg/hpcparser/schedulers/newscheduler/parser.go
package newscheduler

import (
    "io"

    hpcerrors "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/errors"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

type Parser struct{}

func NewParser() *Parser {
    return &Parser{}
}

func (p *Parser) Name() string {
    return "newscheduler"
}

func (p *Parser) Parse(r io.Reader) (*ir.JobSpec, error) {
    // Read input, extract directives, build JobSpec
    // See slurm/parser.go for a reference implementation
    return &ir.JobSpec{
        SourceScheduler: "newscheduler",
    }, nil
}

func (p *Parser) Detect(r io.Reader) (string, float64, []string, error) {
    // Score the input from 0.0 to 1.0
    // Return high confidence if directive patterns match
    return "newscheduler", 0.0, nil, nil
}

func (p *Parser) Validate(r io.Reader) ([]hpcerrors.ValidationError, error) {
    // Parse and check for errors without producing output
    return nil, nil
}
```

## 2. Implement the Generator

```go
// pkg/hpcparser/schedulers/newscheduler/generator.go
package newscheduler

import (
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
    "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

type Generator struct{}

func NewGenerator() *Generator {
    return &Generator{}
}

func (g *Generator) Name() string {
    return "newscheduler"
}

func (g *Generator) Generate(spec *ir.JobSpec, opts ...generator.GenerateOption) (string, error) {
    // Convert JobSpec to native script format
    // See slurm/generator.go for a reference implementation
    return "", nil
}
```

## 3. Register in the Registry

Edit `pkg/hpcparser/schedulers/register.go`:

```go
import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers/newscheduler"

func RegisterAll(registry *parser.Registry) {
    // ... existing registrations ...
    registry.Register("newscheduler", newscheduler.NewParser())
}

func RegisterAllGenerators(registry *generator.GeneratorRegistry) {
    // ... existing registrations ...
    registry.Register("newscheduler", newscheduler.NewGenerator())
}
```

## 4. Add Test Fixtures

Create test scripts in `testdata/newscheduler/`:

```bash
mkdir -p testdata/newscheduler
```

```bash
# testdata/newscheduler/001-basic-job.sh
# Add a representative job script with the new scheduler's directives
```

## 5. Add Detection Logic

Your `Detect()` method should:

- Score based on directive prefix patterns
- Return 0.0 for unrecognized input
- Return 0.8+ for strong matches (multiple directives found)
- Avoid false positives on other schedulers' scripts

Test detection:

```bash
taksha detect testdata/newscheduler/001-basic-job.sh
```

## 6. Add Coverage Reporting

Create a coverage reporter:

```go
// pkg/hpcparser/schedulers/newscheduler/coverage.go
package newscheduler

import "github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/coverage"

type CoverageReporter struct{}

func NewCoverageReporter() *CoverageReporter {
    return &CoverageReporter{}
}

func (r *CoverageReporter) Coverage() []coverage.DirectiveCoverage {
    return []coverage.DirectiveCoverage{
        {Directive: "job_name", Status: coverage.StatusSupported, IRField: "JobName"},
        // ... list all directives and their status
    }
}
```

Register in `RegisterAllCoverage()`:

```go
registry.Register("newscheduler", newscheduler.NewCoverageReporter())
```

## 7. Write Tests

```go
// pkg/hpcparser/schedulers/newscheduler/parser_test.go
package newscheduler

import (
    "strings"
    "testing"
)

func TestParseBasicJob(t *testing.T) {
    input := `... your test script ...`
    p := NewParser()
    spec, err := p.Parse(strings.NewReader(input))
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if spec.JobName != "expected-name" {
        t.Errorf("JobName = %q, want %q", spec.JobName, "expected-name")
    }
}
```

Run:

```bash
go test ./pkg/hpcparser/schedulers/newscheduler/... -v
```

## 8. Verify End-to-End

```bash
# Parse
taksha parse testdata/newscheduler/001-basic-job.sh

# Detect
taksha detect testdata/newscheduler/001-basic-job.sh

# Convert to another scheduler
taksha convert --to slurm testdata/newscheduler/001-basic-job.sh

# Coverage
taksha coverage --scheduler newscheduler
```

## Checklist

- [ ] Parser implements `parser.Parser` interface (`Name`, `Parse`, `Detect`, `Validate`)
- [ ] Generator implements `generator.Generator` interface (`Name`, `Generate`)
- [ ] Registered in `RegisterAll` and `RegisterAllGenerators`
- [ ] Test fixtures in `testdata/newscheduler/`
- [ ] Unit tests for parsing, detection, and generation
- [ ] Coverage reporter registered in `RegisterAllCoverage`
- [ ] `taksha coverage --verify` passes
- [ ] Detection does not false-positive on other schedulers' scripts
