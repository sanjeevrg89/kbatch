package skypilot

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
)

// RunResult holds the outcome of a SkyPilot CLI command execution.
type RunResult struct {
	// Success indicates whether the command completed without error.
	Success bool

	// Stdout is the captured standard output.
	Stdout string

	// Stderr is the captured standard error.
	Stderr string

	// ClusterName is the name of the cluster that was operated on.
	ClusterName string
}

// Runner manages SkyPilot CLI operations for launching, monitoring,
// and tearing down cloud clusters. It wraps the sky CLI and provides
// structured error handling and logging.
type Runner struct {
	// logger is the structured logger for runner operations.
	logger *slog.Logger

	// dryRun when true prevents actual CLI execution (for testing).
	dryRun bool

	// skyBinary is the path to the sky CLI binary.
	skyBinary string
}

// RunnerOption configures a Runner during construction.
type RunnerOption func(*Runner)

// WithRunnerLogger sets a custom logger for the runner.
func WithRunnerLogger(l *slog.Logger) RunnerOption {
	return func(r *Runner) {
		r.logger = l
	}
}

// WithDryRun enables dry-run mode where commands are logged but not executed.
func WithDryRun(dryRun bool) RunnerOption {
	return func(r *Runner) {
		r.dryRun = dryRun
	}
}

// WithSkyBinary sets the path to the sky CLI binary.
// Defaults to "sky" (found via PATH).
func WithSkyBinary(path string) RunnerOption {
	return func(r *Runner) {
		r.skyBinary = path
	}
}

// NewRunner creates a new Runner with the given options.
// The runner requires the sky CLI to be installed and accessible.
func NewRunner(opts ...RunnerOption) *Runner {
	r := &Runner{
		logger:    slog.Default(),
		skyBinary: "sky",
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Launch deploys a SkyPilot task YAML to a new or existing cluster.
// The yamlPath should point to a valid SkyPilot task YAML file.
// The clusterName is optional; if empty, SkyPilot auto-generates one.
//
// Returns a RunResult with the command output and any error encountered.
func (r *Runner) Launch(yamlPath, clusterName string) (*RunResult, error) {
	args := []string{"launch", yamlPath, "--yes"}
	if clusterName != "" {
		args = append(args, "--cluster", clusterName)
	}

	result, err := r.runSky(args...)
	if err != nil {
		return result, &LaunchError{
			Cluster: clusterName,
			Message: "sky launch failed",
			Output:  result.Stderr,
			Err:     err,
		}
	}

	result.ClusterName = clusterName
	return result, nil
}

// Down tears down a SkyPilot cluster, releasing all cloud resources.
// This is a destructive operation that cannot be undone.
func (r *Runner) Down(clusterName string) (*RunResult, error) {
	if clusterName == "" {
		return nil, &LaunchError{
			Message: "cluster name is required for down operation",
		}
	}

	result, err := r.runSky("down", clusterName, "--yes")
	if err != nil {
		return result, &LaunchError{
			Cluster: clusterName,
			Message: "sky down failed",
			Output:  result.Stderr,
			Err:     err,
		}
	}

	return result, nil
}

// Status checks the status of a SkyPilot cluster.
// Returns the command output containing cluster state information.
func (r *Runner) Status(clusterName string) (*RunResult, error) {
	args := []string{"status"}
	if clusterName != "" {
		args = append(args, clusterName)
	}

	return r.runSky(args...)
}

// runSky executes a sky CLI command with the given arguments.
func (r *Runner) runSky(args ...string) (*RunResult, error) {
	result := &RunResult{}

	r.logger.Debug("running sky command", "binary", r.skyBinary, "args", args)

	if r.dryRun {
		r.logger.Info("dry-run: would execute", "command", fmt.Sprintf("%s %s", r.skyBinary, strings.Join(args, " ")))
		result.Success = true
		result.Stdout = "[dry-run] command not executed"
		return result, nil
	}

	cmd := exec.Command(r.skyBinary, args...)
	cmd.Env = os.Environ()

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	if err != nil {
		result.Success = false
		return result, err
	}

	result.Success = true
	return result, nil
}
