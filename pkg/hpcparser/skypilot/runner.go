package skypilot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ErrSkyNotFound is returned when the sky CLI binary cannot be located on PATH.
// Install with: pip install skypilot
var ErrSkyNotFound = errors.New("sky CLI not found; install with: pip install skypilot")

// Runner manages SkyPilot CLI operations for launching, monitoring,
// and tearing down cloud clusters.
type Runner struct {
	// SkyBinary is the absolute path to the sky CLI binary.
	SkyBinary string

	// Stdout receives the standard output of sky commands.
	Stdout io.Writer

	// Stderr receives the standard error of sky commands.
	Stderr io.Writer
}

// NewRunner locates the sky binary on PATH and returns a configured Runner.
// Returns ErrSkyNotFound (wrapped) if sky is not installed.
func NewRunner() (*Runner, error) {
	path, err := exec.LookPath("sky")
	if err != nil {
		return nil, fmt.Errorf("%w", ErrSkyNotFound)
	}
	return &Runner{
		SkyBinary: path,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
	}, nil
}

// Launch deploys a SkyPilot task YAML to a cluster.
//
// Parameters:
//   - yamlPath: path to the SkyPilot task YAML file
//   - clusterName: name for the cluster (used with -c flag)
//   - dryRun: when true, passes --dryrun to sky
//   - infra: cloud infrastructure target (e.g., "aws", "gcp/us-central1"); empty means auto
//   - spot: when true uses "sky jobs launch" for managed spot jobs
func (r *Runner) Launch(yamlPath, clusterName string, dryRun bool, infra string, spot bool) error {
	return r.LaunchContext(context.Background(), yamlPath, clusterName, dryRun, infra, spot)
}

// LaunchContext is like Launch but accepts a context for cancellation support.
func (r *Runner) LaunchContext(ctx context.Context, yamlPath, clusterName string, dryRun bool, infra string, spot bool) error {
	var args []string

	if spot {
		// Managed spot jobs use "sky jobs launch"
		args = []string{"jobs", "launch", yamlPath, "--yes"}
	} else {
		args = []string{"launch", yamlPath, "--yes", "--down"}
		if clusterName != "" {
			args = append(args, "-c", clusterName)
		}
	}

	if dryRun {
		args = append(args, "--dryrun")
	}

	if infra != "" {
		args = append(args, "--infra", infra)
	}

	if err := r.runCtx(ctx, args...); err != nil {
		return fmt.Errorf("sky launch failed: %w", err)
	}
	return nil
}

// Status checks the status of a cluster or all clusters.
// Pass an empty clusterName to show all clusters.
func (r *Runner) Status(clusterName string) error {
	args := []string{"status"}
	if clusterName != "" {
		args = append(args, clusterName)
	}
	if err := r.run(args...); err != nil {
		return fmt.Errorf("sky status failed: %w", err)
	}
	return nil
}

// Cancel cancels a job on a cluster.
// Pass an empty jobID to cancel all jobs on the cluster.
func (r *Runner) Cancel(clusterName, jobID string) error {
	args := []string{"cancel", clusterName, "--yes"}
	if jobID != "" {
		args = append(args, jobID)
	}
	if err := r.run(args...); err != nil {
		return fmt.Errorf("sky cancel failed: %w", err)
	}
	return nil
}

// Logs streams logs from a cluster.
// Pass follow=true to tail the log stream.
func (r *Runner) Logs(clusterName string, follow bool) error {
	return r.LogsContext(context.Background(), clusterName, follow)
}

// LogsContext is like Logs but accepts a context for cancellation support.
// This is particularly useful for --follow mode where streaming can be
// interrupted via context cancellation (e.g., SIGINT).
func (r *Runner) LogsContext(ctx context.Context, clusterName string, follow bool) error {
	args := []string{"logs", clusterName}
	if follow {
		args = append(args, "--follow")
	}
	if err := r.runCtx(ctx, args...); err != nil {
		return fmt.Errorf("sky logs failed: %w", err)
	}
	return nil
}

// Down tears down a cluster, releasing all cloud resources.
func (r *Runner) Down(clusterName string) error {
	args := []string{"down", clusterName, "--yes"}
	if err := r.run(args...); err != nil {
		return fmt.Errorf("sky down failed: %w", err)
	}
	return nil
}

// JobsQueue shows the managed spot job queue.
func (r *Runner) JobsQueue() error {
	if err := r.run("jobs", "queue"); err != nil {
		return fmt.Errorf("sky jobs queue failed: %w", err)
	}
	return nil
}

// JobsCancel cancels a managed spot job by its job ID.
func (r *Runner) JobsCancel(jobID string) error {
	if err := r.run("jobs", "cancel", jobID, "--yes"); err != nil {
		return fmt.Errorf("sky jobs cancel failed: %w", err)
	}
	return nil
}

// run executes a sky command, streaming output to r.Stdout and r.Stderr.
func (r *Runner) run(args ...string) error {
	return r.runCtx(context.Background(), args...)
}

// runCtx executes a sky command with context support for cancellation.
// When the context is cancelled, the subprocess receives SIGKILL.
func (r *Runner) runCtx(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, r.SkyBinary, args...)
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	return cmd.Run()
}

// runCapture executes a single sky subcommand and returns its stdout as a string.
func (r *Runner) runCapture(subcommand string) (string, error) {
	cmd := exec.Command(r.SkyBinary, subcommand)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = r.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("sky %s failed: %w", subcommand, err)
	}
	return strings.TrimSpace(buf.String()), nil
}
