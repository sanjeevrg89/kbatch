package main

import (
	"strings"
	"testing"
)

const validSlurmValidateScript = `#!/bin/bash
#SBATCH --job-name=validate-test
#SBATCH --nodes=2
#SBATCH --ntasks=4
#SBATCH --mem=16G
#SBATCH --time=02:00:00
#SBATCH --partition=gpu

echo "Hello from Slurm"
`

const validPBSValidateScript = `#!/bin/bash
#PBS -N pbs-validate-test
#PBS -l nodes=2:ppn=4
#PBS -l walltime=02:00:00
#PBS -l mem=16gb
#PBS -q batch

echo "Hello from PBS"
`

func TestValidateValidSlurmScript(t *testing.T) {
	f := writeTestScript(t, validSlurmValidateScript)

	_, stderr, code := runBinary(t, "", "validate", f)
	if code != 0 {
		t.Errorf("expected exit 0 for valid script, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stderr, "OK: valid") {
		t.Errorf("expected 'OK: valid' in stderr, got: %s", stderr)
	}
}

func TestValidateValidPBSScript(t *testing.T) {
	f := writeTestScript(t, validPBSValidateScript)

	_, stderr, code := runBinary(t, "", "validate", f)
	if code != 0 {
		t.Errorf("expected exit 0 for valid PBS script, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stderr, "OK: valid") {
		t.Errorf("expected 'OK: valid' in stderr, got: %s", stderr)
	}
}

func TestValidateMissingFile(t *testing.T) {
	_, _, code := runBinary(t, "", "validate", "/nonexistent/path/job.sh")
	if code == 0 {
		t.Errorf("expected non-zero exit for missing file, got 0")
	}
}

func TestValidateWithSchedulerFlag(t *testing.T) {
	f := writeTestScript(t, validSlurmValidateScript)

	_, stderr, code := runBinary(t, "", "validate", "--scheduler=slurm", f)
	if code != 0 {
		t.Errorf("expected exit 0 with --scheduler=slurm, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stderr, "OK: valid") {
		t.Errorf("expected 'OK: valid' in stderr, got: %s", stderr)
	}
}

func TestValidateUnknownScheduler(t *testing.T) {
	f := writeTestScript(t, validSlurmValidateScript)

	_, _, code := runBinary(t, "", "validate", "--scheduler=nonexistent", f)
	if code != 2 {
		t.Errorf("expected exit 2 for unknown scheduler, got %d", code)
	}
}

func TestValidateStdinInput(t *testing.T) {
	_, stderr, code := runBinary(t, validSlurmValidateScript, "validate")
	if code != 0 {
		t.Errorf("expected exit 0 for stdin input, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stderr, "OK: valid") {
		t.Errorf("expected 'OK: valid' in stderr, got: %s", stderr)
	}
}

func TestValidateUndetectableScript(t *testing.T) {
	f := writeTestScript(t, "#!/bin/bash\necho hello\n")

	_, _, code := runBinary(t, "", "validate", f)
	if code == 0 {
		t.Errorf("expected non-zero exit for undetectable script, got 0")
	}
}
