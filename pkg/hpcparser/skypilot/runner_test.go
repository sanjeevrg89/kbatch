package skypilot

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// createMockSky creates a small shell script in a temp dir that echoes
// all arguments it receives. Returns the path to the script.
func createMockSky(t *testing.T, exitCode int) string {
	t.Helper()
	dir := t.TempDir()

	if runtime.GOOS == "windows" {
		t.Skip("test requires unix shell script")
	}

	script := filepath.Join(dir, "sky")
	content := "#!/bin/sh\necho \"$@\"\nexit " + itoa(exitCode) + "\n"
	err := os.WriteFile(script, []byte(content), 0755)
	require.NoError(t, err)
	return script
}

// itoa converts a small int to string without importing strconv.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	if n == 1 {
		return "1"
	}
	return "42" // fallback for tests
}

func TestNewRunner_SkyNotFound(t *testing.T) {
	// Save and clear PATH so sky cannot be found
	origPath := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir()) // empty dir with no sky binary

	runner, err := NewRunner()
	assert.Nil(t, runner)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, ErrSkyNotFound), "error should wrap ErrSkyNotFound, got: %v", err)
	assert.Contains(t, err.Error(), "pip install")

	// Restore PATH (t.Setenv auto-restores, but be explicit)
	_ = origPath
}

func TestNewRunner_SkyFound(t *testing.T) {
	// Create a mock sky binary on a temp PATH
	mockSky := createMockSky(t, 0)
	dir := filepath.Dir(mockSky)
	t.Setenv("PATH", dir)

	runner, err := NewRunner()
	require.NoError(t, err)
	require.NotNil(t, runner)
	assert.Equal(t, mockSky, runner.SkyBinary)
	assert.NotNil(t, runner.Stdout)
	assert.NotNil(t, runner.Stderr)
}

func newTestRunner(t *testing.T, exitCode int) (*Runner, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	mockSky := createMockSky(t, exitCode)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	return &Runner{
		SkyBinary: mockSky,
		Stdout:    stdout,
		Stderr:    stderr,
	}, stdout, stderr
}

func TestRunnerLaunch(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", false, "", false)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "launch")
	assert.Contains(t, output, "/tmp/task.yaml")
	assert.Contains(t, output, "-c")
	assert.Contains(t, output, "my-cluster")
	assert.Contains(t, output, "--yes")
	assert.Contains(t, output, "--down")
	assert.NotContains(t, output, "--dryrun")
	assert.NotContains(t, output, "--infra")
}

func TestRunnerLaunchWithInfra(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", false, "aws", false)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "launch")
	assert.Contains(t, output, "--infra")
	assert.Contains(t, output, "aws")
	assert.Contains(t, output, "--yes")
	assert.Contains(t, output, "--down")
}

func TestRunnerLaunchWithInfraRegion(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", false, "gcp/us-central1", false)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "--infra")
	assert.Contains(t, output, "gcp/us-central1")
}

func TestRunnerLaunchDryRun(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", true, "", false)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "--dryrun")
	assert.Contains(t, output, "--yes")
	assert.Contains(t, output, "--down")
}

func TestRunnerStatusAll(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Status("")
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Equal(t, "status", output)
}

func TestRunnerStatusCluster(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Status("my-cluster")
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "status")
	assert.Contains(t, output, "my-cluster")
}

func TestRunnerCancel(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Cancel("my-cluster", "")
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "cancel")
	assert.Contains(t, output, "my-cluster")
	assert.Contains(t, output, "--yes")
}

func TestRunnerCancelWithJobID(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Cancel("my-cluster", "42")
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "cancel")
	assert.Contains(t, output, "my-cluster")
	assert.Contains(t, output, "42")
	assert.Contains(t, output, "--yes")
}

func TestRunnerLogs(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Logs("my-cluster", false)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "logs")
	assert.Contains(t, output, "my-cluster")
	assert.NotContains(t, output, "--follow")
}

func TestRunnerLogsFollow(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Logs("my-cluster", true)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "logs")
	assert.Contains(t, output, "my-cluster")
	assert.Contains(t, output, "--follow")
}

func TestRunnerDown(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Down("my-cluster")
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "down")
	assert.Contains(t, output, "my-cluster")
	assert.Contains(t, output, "--yes")
}

func TestRunnerErrorPropagation(t *testing.T) {
	runner, _, _ := newTestRunner(t, 1)

	err := runner.Launch("/tmp/task.yaml", "fail-cluster", false, "", false)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "sky launch failed")
}

func TestRunnerStatusErrorPropagation(t *testing.T) {
	runner, _, _ := newTestRunner(t, 1)

	err := runner.Status("bad-cluster")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "sky status failed")
}

func TestRunnerStreamingOutput(t *testing.T) {
	// Create a script that outputs multiple lines
	dir := t.TempDir()
	script := filepath.Join(dir, "sky")
	content := "#!/bin/sh\necho \"line1\"\necho \"line2\"\necho \"line3\"\n"
	err := os.WriteFile(script, []byte(content), 0755)
	require.NoError(t, err)

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	runner := &Runner{
		SkyBinary: script,
		Stdout:    stdout,
		Stderr:    stderr,
	}

	err = runner.Status("")
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	assert.Len(t, lines, 3)
	assert.Equal(t, "line1", lines[0])
	assert.Equal(t, "line2", lines[1])
	assert.Equal(t, "line3", lines[2])
}

func TestRunnerRunCapture(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "sky")
	content := "#!/bin/sh\necho \"captured output\"\n"
	err := os.WriteFile(script, []byte(content), 0755)
	require.NoError(t, err)

	runner := &Runner{
		SkyBinary: script,
		Stdout:    &bytes.Buffer{},
		Stderr:    &bytes.Buffer{},
	}

	output, err := runner.runCapture("version")
	require.NoError(t, err)
	assert.Equal(t, "captured output", output)
}

func TestRunnerRunCaptureError(t *testing.T) {
	runner, _, _ := newTestRunner(t, 1)

	output, err := runner.runCapture("version")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "sky version failed")
	assert.Empty(t, output)
}

func TestRunner_LaunchSpot(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", false, "", true)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	// spot=true should use "sky jobs launch"
	assert.Contains(t, output, "jobs")
	assert.Contains(t, output, "launch")
	assert.Contains(t, output, "/tmp/task.yaml")
	assert.Contains(t, output, "--yes")
	// Managed spot jobs should NOT have --down or -c flags
	assert.NotContains(t, output, "--down")
	assert.NotContains(t, output, "-c")
}

func TestRunner_LaunchNonSpot(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", false, "", false)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	// spot=false should use "sky launch" with --down and -c
	assert.Contains(t, output, "launch")
	assert.Contains(t, output, "--down")
	assert.Contains(t, output, "-c")
	assert.Contains(t, output, "my-cluster")
	assert.Contains(t, output, "--yes")
	// Should NOT contain "jobs" subcommand
	assert.NotContains(t, output, "jobs")
}

func TestRunner_LaunchSpotWithInfra(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.Launch("/tmp/task.yaml", "my-cluster", false, "aws", true)
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "jobs")
	assert.Contains(t, output, "launch")
	assert.Contains(t, output, "--infra")
	assert.Contains(t, output, "aws")
	assert.NotContains(t, output, "--down")
}

func TestRunner_JobsQueue(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.JobsQueue()
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "jobs")
	assert.Contains(t, output, "queue")
}

func TestRunner_JobsCancel(t *testing.T) {
	runner, stdout, _ := newTestRunner(t, 0)

	err := runner.JobsCancel("42")
	require.NoError(t, err)

	output := strings.TrimSpace(stdout.String())
	assert.Contains(t, output, "jobs")
	assert.Contains(t, output, "cancel")
	assert.Contains(t, output, "42")
	assert.Contains(t, output, "--yes")
}
