# Development Guide

## Prerequisites

- Go 1.25 or later
- Make
- Git

## Clone and Build

```bash
git clone https://github.com/lifeiscrazy/quantumhpc.git
cd quantumhpc
make build
```

The binary is at `bin/taksha`.

## Run Tests

```bash
# All tests
make test

# With race detector
make test-race

# Fuzz tests (30s default)
make test-fuzz

# Fuzz for longer
FUZZ_TIME=5m make test-fuzz
```

## Test Coverage

```bash
make cover
```

## Linting and Formatting

```bash
make fmt       # Format code
make vet       # Run go vet
make lint      # Run linters
make tidy      # Tidy go.mod
```

## Install Locally

```bash
make install   # Installs to $GOPATH/bin
```

## Project Structure

```
cmd/hpcparser/              CLI (Cobra commands)
  main.go                   Entry point, command registration
  parse.go                  taksha parse
  k8s.go                    taksha k8s
  convert.go                taksha convert
  detect.go                 taksha detect
  validate.go               taksha validate
  deploy.go                 taksha deploy
  skyconfig.go              taksha sky-config
  status.go                 taksha status
  logs.go                   taksha logs
  cancel.go                 taksha cancel
  jobs.go                   taksha jobs
  envvar_cmd.go             taksha envvar
  coverage_cmd.go           taksha coverage
  completion.go             taksha completion

pkg/hpcparser/
  ir/                       Intermediate representation
    types.go                JobSpec, Resources, DetectedVar
    array.go                ArraySpec, ArrayRange
    dependency.go           DependencyExpr, DependencyType
    constraint.go           ConstraintExpr, ConstraintOp
    chunk.go                Chunk, Placement (PBS)
    resource_requirement.go ResourceRequirement (LSF)
    directive.go            Directive
    parseresult.go          ParseResult, ParseDiagnostic
    sourceloc.go            SourceLoc, FieldOrigin

  parser/                   Parser framework
    interface.go            Parser, DetailedParser interfaces
    registry.go             Registry, auto-detection, ParseWithDetection
    detection.go            DetectScheduler (heuristic fallback)

  generator/                Generator framework
    interface.go            Generator, DetailedGenerator interfaces
    registry.go             GeneratorRegistry

  schedulers/               Per-scheduler implementations
    register.go             RegisterAll, RegisterAllGenerators
    slurm/                  Slurm parser + generator
    pbs/                    PBS parser + generator
    lsf/                    LSF parser + generator
    gridengine/             Grid Engine parser + generator
    htcondor/               HTCondor parser + generator
    loadleveler/            LoadLeveler parser + generator

  skypilot/                 SkyPilot integration
  envvar/                   Environment variable cross-reference
  coverage/                 Directive coverage reporting
  errors/                   Compiler-style diagnostic formatting

pkg/translate/              K8s manifest translators
  translator.go             TranslateJob routing
  pytorch.go                PyTorchJob translator
  kubeflow.go               TFJob, JAXJob, XGBoostJob
  ray.go                    RayJob, RayService
  dask.go                   DaskJob
  spark.go                  SparkApplication
  inference.go              vLLM, KServe

pkg/slurm/                  Slurm types bridged to translate package
testdata/                   Golden test fixtures per scheduler
```

## Code Style

- All public types and functions have doc comments
- Parser implementations must be safe for concurrent use
- Tests use `testdata/` golden files for parse/generate verification
- Error messages include enough context for the user to fix the issue
- IR types use `json` and `yaml` struct tags with `omitempty`

## Running a Single Test

```bash
go test ./pkg/hpcparser/schedulers/slurm/... -run TestParseBasicJob -v
```

## Adding Test Fixtures

Test fixtures live in `testdata/<scheduler>/`. Each file is a valid job script that tests specific directive combinations.

```bash
ls testdata/slurm/
# 001-basic-job.sh  002-array-jobs.sh  003-gpu-job.sh  ...
```

To add a fixture:

1. Create the script in `testdata/<scheduler>/`
2. Number it sequentially
3. Test it: `taksha parse testdata/<scheduler>/your-file.sh`
4. Add a test case in the scheduler's `*_test.go` that parses the fixture and asserts IR field values

## Running Directive Coverage Verification

```bash
taksha coverage --verify
```

This exits non-zero if any `supported` or `partial` directive lacks test coverage.
