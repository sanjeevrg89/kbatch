package skypilot

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Runner wraps the sky CLI binary for subprocess execution with
// real-time output streaming. It supports launch, status, cancel,
// logs, and down commands.
type Runner struct {
	// SkyBinary is the resolved path to the sky binary.
	SkyBinary string

	// Stdout is where subprocess stdout is streamed line-by-line.
	// Defaults to os.Stdout.
	Stdout io.Writer

	// Stderr is where subprocess stderr is sent.
	// Defaults to os.Stderr.
	Stderr io.Writer
}

// NewRunner creates a Runner by locating the sky CLI binary on PATH.
// Returns ErrSkyNotFound (wrapped) if the binary is not available.
func NewRunner() (*Runner, error) {
	path, err := exec.LookPath("sky")
	if err != nil {
		return nil, fmt.Errorf("%w: %v\nInstall with: pip install 'skypilot[aws,gcp,azure]'\nSee: https://docs.skypilot.co/en/stable/getting-started/installation.html", ErrSkyNotFound, err)
	}
	return &Runner{
		SkyBinary: path,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
	}, nil
}

// Launch runs "sky launch" (or "sky jobs launch" when spot is true) with the
// given YAML file and cluster name.
// If dryRun is true, --dryrun is appended instead of executing.
// If infra is non-empty, --infra is passed to target specific infrastructure
// (e.g., "aws", "gcp/us-central1", "kubernetes").
// The --yes flag is always included to skip confirmation prompts.
//
// When spot is false (normal launch):
//   - Uses "sky launch" with --down and -c clusterName
//
// When spot is true (managed spot job):
//   - Uses "sky jobs launch" (managed jobs handle lifecycle)
//   - Omits --down (managed jobs auto-recover from preemptions)
//   - Omits -c cluster name (managed jobs don't use cluster names)
func (r *Runner) Launch(yamlPath, clusterName string, dryRun bool, infra string, spot bool) error {
	var args []string
	if spot {
		// Managed spot job: sky jobs launch <yaml> --yes [--infra ...]
		args = []string{"jobs", "launch", yamlPath, "--yes"}
	} else {
		// Normal launch: sky launch <yaml> -c <cluster> --yes --down [--infra ...]
		args = []string{"launch", yamlPath, "-c", clusterName, "--yes"}
	}
	if infra != "" {
		args = append(args, "--infra", infra)
	}
	if dryRun {
		args = append(args, "--dryrun")
	}
	if !spot {
		args = append(args, "--down")
	}
	return r.runStreaming(args...)
}

// Status runs "sky status" to show cluster information.
// If clusterName is empty, all clusters are shown.
// If clusterName is provided, only that cluster's status is shown.
func (r *Runner) Status(clusterName string) error {
	args := []string{"status"}
	if clusterName != "" {
		args = append(args, clusterName)
	}
	return r.runStreaming(args...)
}

// Cancel runs "sky cancel" to cancel jobs on a cluster.
// If jobID is non-empty, only that specific job is cancelled.
// The --yes flag is included to skip confirmation prompts.
func (r *Runner) Cancel(clusterName string, jobID string) error {
	args := []string{"cancel", clusterName}
	if jobID != "" {
		args = append(args, jobID)
	}
	args = append(args, "--yes")
	return r.runStreaming(args...)
}

// Logs runs "sky logs" to show job logs for a cluster.
// If follow is true, --follow is appended to stream logs in real-time.
func (r *Runner) Logs(clusterName string, follow bool) error {
	args := []string{"logs", clusterName}
	if follow {
		args = append(args, "--follow")
	}
	return r.runStreaming(args...)
}

// Down runs "sky down" to tear down a cluster.
// The --yes flag is included to skip confirmation prompts.
func (r *Runner) Down(clusterName string) error {
	args := []string{"down", clusterName, "--yes"}
	return r.runStreaming(args...)
}

// JobsQueue runs "sky jobs queue" to list managed spot jobs.
func (r *Runner) JobsQueue() error {
	return r.runStreaming("jobs", "queue")
}

// JobsCancel runs "sky jobs cancel" to cancel a managed spot job by ID.
// The --yes flag is included to skip confirmation prompts.
func (r *Runner) JobsCancel(jobID string) error {
	return r.runStreaming("jobs", "cancel", jobID, "--yes")
}

// runStreaming executes the sky CLI with the given arguments, streaming
// stdout line-by-line to r.Stdout in real-time and sending stderr to
// r.Stderr. Returns an error wrapping the sky command if the subprocess
// exits with a non-zero code.
func (r *Runner) runStreaming(args ...string) error {
	cmd := exec.Command(r.SkyBinary, args...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("sky %s: failed to create stdout pipe: %w", args[0], err)
	}
	cmd.Stderr = r.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("sky %s: failed to start: %w", args[0], err)
	}

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		fmt.Fprintln(r.Stdout, scanner.Text())
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("sky %s failed: %w", args[0], err)
	}
	return nil
}

// runCapture executes the sky CLI with the given arguments and returns
// the captured stdout as a string. Stderr is sent to r.Stderr.
func (r *Runner) runCapture(args ...string) (string, error) {
	cmd := exec.Command(r.SkyBinary, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = r.Stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("sky %s failed: %w", args[0], err)
	}
	return strings.TrimSpace(buf.String()), nil
}
