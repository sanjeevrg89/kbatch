# Testing Patterns

**Analysis Date:** 2026-02-22

## Test Framework

**Runner:**
- Framework: Go built-in `testing`
- Config: No separate config file
- Version: Go 1.25.0

**Assertion Library:**
- Library: `testify/assert` and `testify/require`
- Patterns:
  - `assert.Equal()` for verification
  - `require.NoError()` for setup failures

**Run Commands:**
```bash
make test          # Run all tests
make test-verbose  # Run tests with verbose output
make test-coverage # Run tests with coverage
go test ./pkg/...   # Run tests for specific packages
```

## Test File Organization

**Location:**
- Unit tests: Alongside source files (`*_test.go`)
- Integration tests: `test/` directory
- E2E tests: `test/e2e/` directory
- Benchmarks: `test/benchmark/` directory

**Naming:**
- Unit tests: `function_name_test.go`
- Integration tests: `integration_test.go`
- E2E tests: `*_test.go` with descriptive names

**Structure:**
```
.
├── pkg/
│   ├── validate/
│   │   ├── validator.go
│   │   └── validator_test.go      # Unit tests
│   └── jobs/
│       ├── tracker.go
│       └── tracker_test.go        # Unit tests
├── test/
│   ├── e2e/
│   │   ├── framework.go          # Test framework
│   │   ├── tests/
│   │   │   ├── job_submission_test.go
│   │   │   └── parsers_test.go   # E2E tests
│   │   └── integration_test.go   # Integration tests
│   └── benchmark/
│       └── benchmark_test.go     # Performance tests
```

## Test Structure

**Suite Organization:**
```go
// E2E Test Suite
type JobSubmissionTestSuite struct {
    framework *e2e.TestFramework
}

func NewJobSubmissionTestSuite(framework *e2e.TestFramework) *JobSubmissionTestSuite {
    return &JobSubmissionTestSuite{
        framework: framework,
    }
}

// Unit Test
func TestValidate_ValidJob(t *testing.T) {
    v := NewValidator(DefaultValidationConfig())
    job := makeJob("test-job", "default", "pytorch/pytorch:latest", 4, "64Gi")
    r := v.Validate(job)
    if !r.OK() {
        t.Errorf("Valid job should pass: %s", r.Error())
    }
}
```

**Patterns:**
- Setup/Teardown: Using framework methods
- Context timeouts: 2-5 minutes for operations
- Cleanup: Automatic via framework teardown
- Logging: Framework.Logf for test output

## Mocking

**Framework:** Standard Go interfaces and testify mocks
- Minimal mocking for external dependencies
- Test doubles for complex scenarios
- Interface verification: `var _ Interface = (*Implementation)(nil)`

**Patterns:**
```go
// Mock Scheduler (temporary implementation)
type mockScheduler struct {
    client *k8s.Client
}

func (m *mockScheduler) SubmitJob(spec *slurm.JobSpec, policy *SchedulingPolicy) (*scheduler.JobInfo, error) {
    return &scheduler.JobInfo{
        JobName: spec.Name,
        State:   scheduler.JobStatePending,
    }, nil
}
```

**What to Mock:**
- External APIs (Kubernetes, cloud providers)
- Time-sensitive operations
- Resource-intensive operations

**What NOT to Mock:**
- Business logic
- Core algorithms
- Simple utilities

## Fixtures and Factories

**Test Data:**
```go
// Factory functions for test objects
func makeJob(name, namespace, image string, gpus int64, mem string) *batchv1.Job {
    containers := []corev1.Container{
        {
            Name:  "main",
            Image: image,
            Resources: corev1.ResourceRequirements{
                Limits: corev1.ResourceList{},
            },
        },
    }
    if gpus > 0 {
        containers[0].Resources.Limits["nvidia.com/gpu"] = *resource.NewQuantity(gpus, resource.DecimalSI)
    }
    // ... rest of job creation
}
```

**Location:**
- Test-specific: In test files
- Shared: In framework/helper files
- Generated: Not used

## Coverage

**Requirements:** No strict enforcement
- Target: Not specified
- Tool: `go test -cover`
- HTML report: `coverage.html` (generated)

**View Coverage:**
```bash
make test-coverage          # Generate coverage report
go tool cover -html=coverage.out  # View HTML report
go tool cover -func=coverage.out  # View summary
```

## Test Types

**Unit Tests:**
- Scope: Individual functions and small units
- Approach: Isolated, fast, mocked dependencies
- Location: Same directory as source
- Example: `validator_test.go` - testing validation logic

**Integration Tests:**
- Scope: Component interactions
- Approach: Real dependencies, slower
- Location: `test/integration/`
- Example: `integration_test.go` - testing API interactions

**E2E Tests:**
- Scope: Full system workflow
- Approach: Real Kubernetes cluster
- Location: `test/e2e/`
- Example: `job_submission_test.go` - testing complete job lifecycle
- Framework: Custom `TestFramework` with:
  - Automatic namespace creation
  - Resource cleanup
  - Retry mechanisms
  - Artifact collection

## Common Patterns

**Async Testing:**
```go
func (s *JobSubmissionTestSuite) TestJobStatusTracking(t *testing.T) {
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
    defer cancel()

    err := e2e.Retry(ctx, 2*time.Second, func(ctx context.Context) error {
        job, err := s.framework.ClientSet.BatchV1().Jobs(s.framework.Namespace).Get(ctx, createdJob.Name, metav1.GetOptions{})
        if err != nil {
            return err
        }
        // Check job status...
        return nil
    }, nil)

    require.NoError(t, err)
}
```

**Error Testing:**
```go
func TestValidate_NamespaceDenied(t *testing.T) {
    cfg := DefaultValidationConfig()
    cfg.AllowedNamespaces = []string{"default", "ml-team"}
    v := NewValidator(cfg)

    job := makeJob("test", "kube-system", "ubuntu:latest", 0, "")
    r := v.Validate(job)
    if r.OK() {
        t.Error("kube-system namespace should be denied")
    }
}
```

**Table-Driven Tests:**
```go
func TestIsAllowedImage(t *testing.T) {
    tests := []struct {
        image string
        want  bool
    }{
        {"nvcr.io/nvidia/pytorch:latest", true},
        {"ghcr.io/google/jax:latest", true},
        {"evil.com/malware:latest", false},
    }

    for _, tt := range tests {
        t.Run(tt.image, func(t *testing.T) {
            got := isAllowedImage(tt.image, allowed)
            if got != tt.want {
                t.Errorf("isAllowedImage(%q) = %v, want %v", tt.image, got, tt.want)
            }
        })
    }
}
```

## Test Framework Features

**TestFramework (E2E):**
- Automatic namespace management
- Resource cleanup
- Retry with exponential backoff
- Pod/job waiting helpers
- Log collection
- Artifact directory for debugging

**Key Methods:**
```go
// Create and wait for resources
framework.CreateJob(job)
framework.WaitForJobComplete(name, timeout)
framework.GetPodLogs(name)
framework.CreateNamespace(prefix)

// Retry mechanism
e2e.Retry(ctx, interval, fn, isRetryable)
```

## Test Data Management

**Secrets and Credentials:**
- No secrets in tests
- Use test-specific values
- Mock external services

**Test Cleanup:**
- Automatic via framework teardown
- Resource deletion on exit
- Skip cleanup option for debugging

## Performance Testing

**Benchmarking:**
- Location: `test/benchmark/`
- Tool: Go's testing benchmark package
- Focus: Scheduler performance, parsing speed

---

*Testing analysis: 2026-02-22*