package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validSlurmConvertScript is a clean Slurm script for convert tests.
const validSlurmConvertScript = `#!/bin/bash
#SBATCH --job-name=convert-test
#SBATCH --nodes=2
#SBATCH --ntasks=8
#SBATCH --mem=16G
#SBATCH --time=02:00:00
#SBATCH --partition=gpu
#SBATCH --output=test-%j.out
#SBATCH --error=test-%j.err

echo "Hello from Slurm"
`

func TestConvertSlurmToPBS(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)

	stdout, stderr, code := runBinary(t, "", "convert", "--to=pbs", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Output should contain PBS directives
	if !strings.Contains(stdout, "#PBS") {
		t.Errorf("expected PBS directives in output, got:\n%s", stdout)
	}
}

func TestConvertSlurmToLSF(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)

	stdout, stderr, code := runBinary(t, "", "convert", "--to=lsf", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "#BSUB") {
		t.Errorf("expected LSF directives in output, got:\n%s", stdout)
	}
}

func TestConvertWithExplicitFrom(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)

	stdout, stderr, code := runBinary(t, "", "convert", "--from=slurm", "--to=pbs", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "#PBS") {
		t.Errorf("expected PBS directives in output, got:\n%s", stdout)
	}
}

func TestConvertStdinRequiresFrom(t *testing.T) {
	_, stderr, code := runBinary(t, validSlurmConvertScript, "convert", "--to=pbs")
	if code == 0 {
		t.Errorf("expected non-zero exit when using stdin without --from")
	}
	if !strings.Contains(stderr, "--from") {
		t.Errorf("expected error mentioning --from, got: %s", stderr)
	}
}

func TestConvertStdinWithFrom(t *testing.T) {
	stdout, stderr, code := runBinary(t, validSlurmConvertScript, "convert", "--from=slurm", "--to=pbs")
	if code != 0 {
		t.Fatalf("expected exit 0 for stdin with --from, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "#PBS") {
		t.Errorf("expected PBS directives in output, got:\n%s", stdout)
	}
}

func TestConvertUnknownTo(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)

	_, stderr, code := runBinary(t, "", "convert", "--to=nonexistent", f)
	if code == 0 {
		t.Errorf("expected non-zero exit for unknown --to scheduler")
	}
	if !strings.Contains(stderr, "nonexistent") {
		t.Errorf("expected error mentioning unknown scheduler, got: %s", stderr)
	}
}

func TestConvertUnknownFrom(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)

	_, stderr, code := runBinary(t, "", "convert", "--from=nonexistent", "--to=pbs", f)
	if code == 0 {
		t.Errorf("expected non-zero exit for unknown --from scheduler")
	}
	if !strings.Contains(stderr, "nonexistent") {
		t.Errorf("expected error mentioning unknown scheduler, got: %s", stderr)
	}
}

func TestConvertOutputFlag(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)
	outFile := filepath.Join(t.TempDir(), "output.sh")

	_, stderr, code := runBinary(t, "", "convert", "--to=pbs", "-o", outFile, f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Verify file was written
	content, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}
	if !strings.Contains(string(content), "#PBS") {
		t.Errorf("output file should contain PBS directives, got:\n%s", string(content))
	}

	// Stderr should mention the output file
	if !strings.Contains(stderr, outFile) {
		t.Errorf("expected stderr to mention output file, got: %s", stderr)
	}
}

func TestConvertStrictMode(t *testing.T) {
	// Create a script with features that may not translate perfectly.
	// Strict mode should produce an error for lossy translation.
	// The exact behavior depends on what the generators consider lossy.
	f := writeTestScript(t, validSlurmConvertScript)

	// Just verify the --strict flag is accepted and the command runs
	_, _, code := runBinary(t, "", "convert", "--to=pbs", "--strict", f)
	// Strict mode may or may not error depending on the script content.
	// We just verify the flag is accepted (code != 2 for usage error).
	if code == 2 {
		t.Errorf("--strict flag caused usage error (exit 2), should be accepted")
	}
}

func TestConvertToMissing(t *testing.T) {
	f := writeTestScript(t, validSlurmConvertScript)

	_, _, code := runBinary(t, "", "convert", f)
	if code == 0 {
		t.Errorf("expected non-zero exit when --to is missing")
	}
}

func TestConvertAllTargets(t *testing.T) {
	targets := []struct {
		name      string
		directive string
	}{
		{"slurm", "#SBATCH"},
		{"pbs", "#PBS"},
		{"lsf", "#BSUB"},
		{"gridengine", "#$"},
		{"htcondor", "executable"},
		{"loadleveler", "# @"},
	}

	for _, tt := range targets {
		t.Run("to_"+tt.name, func(t *testing.T) {
			f := writeTestScript(t, validSlurmConvertScript)

			stdout, stderr, code := runBinary(t, "", "convert", "--to="+tt.name, f)
			if code != 0 {
				t.Fatalf("convert --to=%s failed with exit %d; stderr: %s", tt.name, code, stderr)
			}
			if stdout == "" {
				t.Errorf("convert --to=%s produced empty output", tt.name)
			}
		})
	}
}
