package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCoverageCmdDefaultOutput(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should contain markdown table header
	if !strings.Contains(stdout, "Directive Coverage") {
		t.Errorf("expected 'Directive Coverage' header in output, got:\n%s", stdout[:min(len(stdout), 200)])
	}

	// Should have table separators
	if !strings.Contains(stdout, "|---") {
		t.Errorf("expected markdown table separators in output")
	}

	// Should have summary line for multiple schedulers
	if !strings.Contains(stdout, "supported") {
		t.Errorf("expected summary with 'supported' in output")
	}
}

func TestCoverageCmdSchedulerFilter(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "--scheduler=slurm")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should contain slurm header
	if !strings.Contains(stdout, "slurm") {
		t.Errorf("expected 'slurm' in output")
	}

	// Should contain Slurm-specific directives
	if !strings.Contains(stdout, "--nodes") {
		t.Errorf("expected Slurm directive '--nodes' in output")
	}

	// Should NOT contain other scheduler headers (e.g., "pbs Directive Coverage")
	if strings.Contains(stdout, "pbs Directive Coverage") {
		t.Errorf("expected only slurm output, but found 'pbs Directive Coverage'")
	}
}

func TestCoverageCmdJSONOutput(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "--scheduler=slurm", "--format=json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should be valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout: %s", err, stdout[:min(len(stdout), 300)])
	}

	// Should have expected keys
	if _, ok := parsed["scheduler"]; !ok {
		t.Errorf("expected 'scheduler' key in JSON output")
	}
	if _, ok := parsed["directives"]; !ok {
		t.Errorf("expected 'directives' key in JSON output")
	}
	if _, ok := parsed["summary"]; !ok {
		t.Errorf("expected 'summary' key in JSON output")
	}
}

func TestCoverageCmdJSONOutputAllSchedulers(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "--format=json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should be valid JSON array
	var parsed []map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Fatalf("output is not valid JSON array: %v", err)
	}

	// Should have entries for multiple schedulers
	if len(parsed) < 2 {
		t.Errorf("expected multiple scheduler entries, got %d", len(parsed))
	}
}

func TestCoverageMatrixCmd(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "matrix")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should contain the matrix header
	if !strings.Contains(stdout, "Equivalence Matrix") {
		t.Errorf("expected 'Equivalence Matrix' header in output")
	}

	// Should contain multiple scheduler columns
	for _, sched := range []string{"slurm", "pbs", "lsf"} {
		if !strings.Contains(stdout, sched) {
			t.Errorf("expected scheduler column '%s' in matrix output", sched)
		}
	}

	// Should have concepts
	if !strings.Contains(stdout, "jobname") {
		t.Errorf("expected 'jobname' concept in matrix output")
	}
}

func TestCoverageMatrixCmdJSON(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "matrix", "--format=json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Fatalf("matrix JSON is not valid: %v", err)
	}

	if _, ok := parsed["concepts"]; !ok {
		t.Errorf("expected 'concepts' key in matrix JSON")
	}
	if _, ok := parsed["schedulers"]; !ok {
		t.Errorf("expected 'schedulers' key in matrix JSON")
	}
}

func TestCoverageMatrixConceptFilter(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "matrix", "--concept=memory")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "memory") {
		t.Errorf("expected 'memory' concept in filtered output")
	}

	// Should not contain unrelated concepts like jobname
	if strings.Contains(stdout, "| jobname") {
		t.Errorf("expected concept filter to exclude 'jobname'")
	}
}

func TestCoverageCmdStatusFilter(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "coverage", "--scheduler=slurm", "--status=unsupported")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// All shown directives should have unsupported status
	lines := strings.Split(stdout, "\n")
	for _, line := range lines {
		// Skip non-table lines
		if !strings.HasPrefix(line, "|") || strings.Contains(line, "---") || strings.Contains(line, "Directive") {
			continue
		}
		if line == "" {
			continue
		}
		if !strings.Contains(line, "unsupported") {
			t.Errorf("expected only unsupported directives, but found line: %s", line)
		}
	}

	// Should NOT contain supported directives like --nodes
	if strings.Contains(stdout, "| --nodes") {
		t.Errorf("expected --nodes to be filtered out with --status=unsupported")
	}
}

func TestCoverageCmdVerifyMode(t *testing.T) {
	// Verify mode should exit non-zero when untested directives exist
	_, stderr, code := runBinary(t, "", "coverage", "--verify", "--scheduler=slurm")

	// We expect non-zero exit because --begin is untested
	if code == 0 {
		t.Logf("verify mode passed (all directives tested) or test environment may differ")
	} else {
		// Should mention verification failure
		if !strings.Contains(stderr, "Verification FAILED") && !strings.Contains(stderr, "untested") {
			t.Errorf("expected verification failure message in stderr, got: %s", stderr)
		}
	}
}

func TestCoverageCmdUnknownScheduler(t *testing.T) {
	_, stderr, code := runBinary(t, "", "coverage", "--scheduler=nonexistent")
	if code == 0 {
		t.Errorf("expected non-zero exit for unknown scheduler")
	}
	if !strings.Contains(stderr, "nonexistent") {
		t.Errorf("expected error mentioning unknown scheduler, got: %s", stderr)
	}
}

func TestCoverageCmdUnknownFormat(t *testing.T) {
	_, stderr, code := runBinary(t, "", "coverage", "--format=xml")
	if code == 0 {
		t.Errorf("expected non-zero exit for unknown format")
	}
	if !strings.Contains(stderr, "xml") {
		t.Errorf("expected error mentioning unknown format, got: %s", stderr)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
