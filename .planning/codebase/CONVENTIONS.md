# Coding Conventions

**Analysis Date:** 2026-02-22

## Language

**Primary:**
- Go 1.25.0
- Used throughout the codebase for core functionality

## Naming Patterns

**Files:**
- Lowercase with underscores: `job_tracker.go`, `validator_test.go`
- Package name matches directory name
- Test files suffix with `_test.go`
- Integration tests in `test/` directory

**Functions:**
- Public: PascalCase (exported): `SubmitJob`, `GetJobTracker`
- Private: Lowercase with underscores: `parseMemoryToGB`, `getFirstLines`
- Method receivers: Single letter or descriptive short name: `(k *KueueScheduler)`

**Variables:**
- Lowercase with underscores: `jobSpec`, `currentTime`
- Loop variables: Short and clear: `i`, `job`
- Global variables: Prefixed with `global` if shared: `globalK8sClient`

**Types:**
- Structs: PascalCase: `JobTracker`, `KueueScheduler`
- Interfaces: PascalCase with "Interface" suffix: `TrackerInterface`
- Enums: PascalCase: `JobState`

## Code Style

**Formatting:**
- Tool: `go fmt` (standard Go formatter)
- Command: `make fmt`
- Automatic formatting enforced via Makefile

**Linting:**
- Tool: golangci-lint (optional)
- Command: `make lint`
- Common checks: vet, unused, staticcheck
- Not currently enforced but available

**Line Length:**
- Recommended: 80-100 characters
- Hard limit: 120 characters (enforced by go fmt)

**Indentation:**
- Tabs for indentation
- Spaces for alignment when needed

## Import Organization

**Order:**
1. Standard library (sorted alphabetically)
2. External packages (sorted alphabetically)
3. Local packages (sorted alphabetically)

**Example:**
```go
import (
    "context"
    "fmt"
    "time"

    "github.com/lifeiscrazy/quantumhpc/pkg/jobs"
    "github.com/lifeiscrazy/quantumhpc/pkg/k8s"
    "github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
    "github.com/spf13/cobra"
    "k8s.io/apimachinery/pkg/apis/meta/v1"
)
```

**Path Aliases:**
- Not configured - use full import paths
- Import subpackages directly: `github.com/lifeiscrazy/quantumhpc/pkg/jobs`

## Error Handling

**Patterns:**
- Use `fmt.Errorf` with error wrapping: `fmt.Errorf("failed to parse script: %w", err)`
- Return errors from functions
- Check errors immediately after calls
- Use custom error types for specific error cases

**Example:**
```go
func submitJob(cmd *cobra.Command, args []string) error {
    scriptPath := args[0]

    if _, err := os.Stat(scriptPath); os.IsNotExist(err) {
        return fmt.Errorf("script file not found: %s\n\nPlease check the file path and try again", scriptPath)
    }

    // Continue with processing...
}
```

**Error Naming:**
- Error variables: `err` (standard)
- Custom error types: PascalCase: `ValidationError`

## Logging

**Framework:** Standard library `log` and custom `verboseLog`
- Use `fmt.Printf` for console output
- Use `verboseLog` for debug information
- Structured logging not currently implemented

**Patterns:**
```go
// Verbose logging (only in verbose mode)
verboseLog("Submit command started")
verboseLog("Script path: %s", scriptPath)

// Regular console output
fmt.Println("✓ Job parsed successfully!")
fmt.Printf("🎉 Submitted batch job %s\n", jobID)
```

## Comments

**When to Comment:**
- Complex business logic
- Important design decisions
- TODO items with clear explanations
- Public API documentation

**JSDoc/TSDoc:**
- Not commonly used in Go
- Prefer Go's standard documentation comments:
```go
// TrackerInterface defines the interface for job tracking
// This allows switching between in-memory and persistent implementations
type TrackerInterface interface {
    // TrackJob registers a new job and returns a job ID
    TrackJob(ctx context.Context, record *JobRecord) (string, error)
    // ...
}
```

## Function Design

**Size:**
- Small functions: 10-30 lines
- Medium functions: 30-50 lines
- Large functions: 50-100 lines (rare)
- Maximum: 100 lines

**Parameters:**
- 3-5 parameters ideal
- Use structs for complex parameters
- Optional parameters at the end
- Consider builder pattern for many parameters

**Return Values:**
- Single return value for simple cases
- Multiple values for success/error: `(result, error)`
- Use named returns for clarity in longer functions

## Module Design

**Exports:**
- Only export what's necessary
- Internal packages (prefixed with underscore): `_internal`
- Keep APIs minimal and stable

**Barrel Files:**
- Not used
- Direct imports preferred: `github.com/lifeiscrazy/quantumhpc/pkg/jobs`

**Interface Segregation:**
- Small, focused interfaces
- Interface-based dependency injection
- Explicit interface implementation verification: `var _ TrackerInterface = (*JobTracker)(nil)`

## Code Organization

**Directory Structure:**
```
pkg/
├── jobs/          # Job tracking
├── scheduler/     # Scheduling logic
├── api/          # API handlers
├── k8s/          # Kubernetes client
└── ...
```

**File Organization:**
- Related functionality together
- Separate interfaces from implementations
- Keep files focused on single responsibility

## Configuration

**Build Tags:**
- Not used
- Standard Go build process

**Environment Variables:**
- Configuration via environment: `USER`, `HOME`
- CLI flags via Cobra: `--verbose`

## Testing Patterns

**Unit Tests:**
- Alongside source files (`*_test.go`)
- Table-driven tests for multiple cases
- Test both success and failure scenarios

**Integration Tests:**
- Separate `test/` directory
- E2E tests with framework setup/teardown
- Test real Kubernetes interactions

**Mocking:**
- Standard library testing interfaces
- Minimal mocking for external dependencies
- Test doubles for complex scenarios

---

*Convention analysis: 2026-02-22*