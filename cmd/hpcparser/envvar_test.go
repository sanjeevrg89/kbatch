package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEnvvarLookupSlurmJobID(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "lookup", "SLURM_JOB_ID")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should show PBS equivalent somewhere in output
	if !strings.Contains(stdout, "PBS_JOBID") {
		t.Errorf("expected PBS_JOBID in lookup output, got:\n%s", stdout)
	}
}

func TestEnvvarLookupWithTarget(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "lookup", "SLURM_JOB_ID", "--target=pbs")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "PBS_JOBID") {
		t.Errorf("expected PBS_JOBID in targeted lookup, got:\n%s", stdout)
	}
}

func TestEnvvarLookupJSON(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "lookup", "SLURM_JOB_ID", "--json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout: %s", err, stdout)
	}

	if _, ok := result["canonical"]; !ok {
		t.Errorf("expected 'canonical' key in JSON output")
	}
}

func TestEnvvarLookupUnknownVariable(t *testing.T) {
	_, _, code := runBinary(t, "", "envvar", "lookup", "TOTALLY_FAKE_VAR_12345")
	if code == 0 {
		t.Errorf("expected non-zero exit for unknown variable")
	}
}

func TestEnvvarLookupWithSource(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "lookup", "PBS_JOBID", "--source=pbs")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "SLURM_JOB_ID") {
		t.Errorf("expected SLURM_JOB_ID in PBS lookup output, got:\n%s", stdout)
	}
}

func TestEnvvarListDefault(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "list")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should contain table headers
	if !strings.Contains(stdout, "CANONICAL") {
		t.Errorf("expected 'CANONICAL' header in list output, got:\n%s", stdout)
	}

	// Should contain at least one known entry
	if !strings.Contains(stdout, "job_id") {
		t.Errorf("expected 'job_id' canonical name in list output")
	}
}

func TestEnvvarListSchedulerFilter(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "list", "--scheduler=slurm")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should show slurm-specific column
	lower := strings.ToLower(stdout)
	if !strings.Contains(lower, "slurm") {
		t.Errorf("expected 'slurm' in scheduler-filtered output, got:\n%s", stdout)
	}

	// Should contain SLURM variable names
	if !strings.Contains(stdout, "SLURM_JOB_ID") {
		t.Errorf("expected SLURM_JOB_ID in slurm list output")
	}
}

func TestEnvvarListJSON(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "list", "--json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	var result []map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output is not valid JSON array: %v\nstdout: %s", err, stdout[:min(len(stdout), 300)])
	}

	if len(result) == 0 {
		t.Errorf("expected at least one entry in JSON list output")
	}

	// First entry should have canonical and names keys
	first := result[0]
	if _, ok := first["canonical"]; !ok {
		t.Errorf("expected 'canonical' key in list JSON entry")
	}
	if _, ok := first["names"]; !ok {
		t.Errorf("expected 'names' key in list JSON entry")
	}
}

func TestEnvvarListUnknownScheduler(t *testing.T) {
	_, _, code := runBinary(t, "", "envvar", "list", "--scheduler=nonexistent")
	if code == 0 {
		t.Errorf("expected non-zero exit for unknown scheduler")
	}
}

func TestEnvvarLookupWithTargetJSON(t *testing.T) {
	stdout, stderr, code := runBinary(t, "", "envvar", "lookup", "SLURM_JOB_ID", "--target=pbs", "--json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout: %s", err, stdout)
	}

	target, ok := result["target"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected 'target' object in JSON output")
	}

	if v, _ := target["variable"].(string); v != "PBS_JOBID" {
		t.Errorf("expected target variable 'PBS_JOBID', got %q", v)
	}
}
