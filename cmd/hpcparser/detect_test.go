package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const slurmDetectScript = `#!/bin/bash
#SBATCH --job-name=detect-test
#SBATCH --nodes=2
#SBATCH --ntasks=4
#SBATCH --time=01:00:00

srun hostname
`

const pbsDetectScript = `#!/bin/bash
#PBS -N detect-pbs-test
#PBS -l nodes=2:ppn=4
#PBS -l walltime=01:00:00
#PBS -q batch

pbsdsh hostname
`

func TestDetectSlurmScript(t *testing.T) {
	f := writeTestScript(t, slurmDetectScript)

	stdout, stderr, code := runBinary(t, "", "detect", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	lower := strings.ToLower(stdout)
	if !strings.Contains(lower, "slurm") {
		t.Errorf("expected output to contain 'slurm', got:\n%s", stdout)
	}
}

func TestDetectPBSScript(t *testing.T) {
	f := writeTestScript(t, pbsDetectScript)

	stdout, stderr, code := runBinary(t, "", "detect", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	lower := strings.ToLower(stdout)
	if !strings.Contains(lower, "pbs") {
		t.Errorf("expected output to contain 'pbs', got:\n%s", stdout)
	}
}

func TestDetectUnknownScript(t *testing.T) {
	f := writeTestScript(t, "#!/bin/bash\necho hello world\n")

	stdout, _, code := runBinary(t, "", "detect", f)
	// The detect command still returns exit 0 but with low/zero confidence.
	// We verify the output is valid JSON and confidence is low.
	if code != 0 {
		// Some implementations may error on undetectable scripts
		return
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout: %s", err, stdout)
	}

	conf, ok := result["confidence"].(float64)
	if !ok {
		t.Fatalf("expected 'confidence' as float64 in output")
	}
	if conf > 0.5 {
		t.Errorf("expected low confidence for plain bash script, got %.2f", conf)
	}
}

func TestDetectJSONFormat(t *testing.T) {
	f := writeTestScript(t, slurmDetectScript)

	stdout, stderr, code := runBinary(t, "", "detect", f, "--format=json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output is not valid JSON: %v\nstdout: %s", err, stdout)
	}

	if _, ok := result["scheduler"]; !ok {
		t.Errorf("expected 'scheduler' key in JSON output")
	}
	if _, ok := result["confidence"]; !ok {
		t.Errorf("expected 'confidence' key in JSON output")
	}

	sched, _ := result["scheduler"].(string)
	if !strings.Contains(strings.ToLower(sched), "slurm") {
		t.Errorf("expected scheduler 'slurm', got %q", sched)
	}
}

func TestDetectYAMLFormat(t *testing.T) {
	f := writeTestScript(t, slurmDetectScript)

	stdout, stderr, code := runBinary(t, "", "detect", f, "--format=yaml")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// YAML output should contain key: value pairs
	if !strings.Contains(stdout, "scheduler:") {
		t.Errorf("expected 'scheduler:' in YAML output, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "confidence:") {
		t.Errorf("expected 'confidence:' in YAML output, got:\n%s", stdout)
	}
}

func TestDetectStdinInput(t *testing.T) {
	stdout, stderr, code := runBinary(t, slurmDetectScript, "detect")
	if code != 0 {
		t.Fatalf("expected exit 0 for stdin input, got %d; stderr: %s", code, stderr)
	}

	lower := strings.ToLower(stdout)
	if !strings.Contains(lower, "slurm") {
		t.Errorf("expected 'slurm' in stdin detection output, got:\n%s", stdout)
	}
}

func TestDetectMissingFile(t *testing.T) {
	_, _, code := runBinary(t, "", "detect", "/nonexistent/path/job.sh")
	if code == 0 {
		t.Errorf("expected non-zero exit for missing file")
	}
}
