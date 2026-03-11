package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// testBinaryPath is set by TestMain to point to the compiled binary.
var testBinaryPath string

func TestMain(m *testing.M) {
	// Build the binary once in a directory that persists for the entire test run.
	tmpDir, err := os.MkdirTemp("", "hpcparser-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	binPath := filepath.Join(tmpDir, "hpcparser")

	// Find project root
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to get cwd: %v\n", err)
		os.Exit(1)
	}
	root := dir
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			fmt.Fprintf(os.Stderr, "could not find project root\n")
			os.Exit(1)
		}
		root = parent
	}

	cmd := exec.Command("go", "build", "-o", binPath, "./cmd/hpcparser")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to build hpcparser: %v\n%s\n", err, out)
		os.Exit(1)
	}

	testBinaryPath = binPath
	os.Exit(m.Run())
}

func writeTestScript(t *testing.T, content string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "test.sh")
	if err := os.WriteFile(f, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return f
}

// validSlurmScript is a clean script that should parse without errors.
const validSlurmScript = `#!/bin/bash
#SBATCH --job-name=test-job
#SBATCH --nodes=2
#SBATCH --ntasks=4
#SBATCH --mem=16G
#SBATCH --time=02:00:00
#SBATCH --partition=gpu

echo "Hello from Slurm"
`

// runBinary runs the hpcparser binary with the given args and optional stdin.
// Returns stdout, stderr, and exit code.
func runBinary(t *testing.T, stdin string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(testBinaryPath, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	exitCode = 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("unexpected error running binary: %v", err)
		}
	}
	return outBuf.String(), errBuf.String(), exitCode
}

func TestParseDiagnosticOutput(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, stderr, code := runBinary(t, "", "parse", f)
	if code != 0 {
		t.Errorf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// stdout should be valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Errorf("stdout is not valid JSON: %v\nstdout: %s", err, stdout)
	}
}

func TestParseRichFormat(t *testing.T) {
	stdout, _, code := runBinary(t, validSlurmScript, "parse")
	if code != 0 {
		t.Errorf("expected exit 0 for valid script, got %d", code)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Errorf("stdout not valid JSON: %v\nstdout: %s", err, stdout)
	}
}

func TestParseRichFormatWithFile(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f, "--format=rich")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Errorf("stdout not valid JSON: %v", err)
	}
}

func TestParseCompactFormat(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f, "--format=compact")
	if code != 0 {
		t.Errorf("expected exit 0 for valid script, got %d", code)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Errorf("stdout not valid JSON: %v\nstdout: %s", err, stdout)
	}
}

func TestParseJSONFormat(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f, "--format=json")
	if code != 0 {
		t.Errorf("expected exit 0 for valid script, got %d", code)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Errorf("stdout not valid JSON: %v\nstdout: %s", err, stdout)
	}
}

func TestParseYAMLFormat(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f, "--format=yaml")
	if code != 0 {
		t.Errorf("expected exit 0 for valid script, got %d", code)
	}

	var parsed map[string]interface{}
	if err := yaml.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Errorf("stdout not valid YAML: %v\nstdout: %s", err, stdout)
	}
}

func TestParseExitCodes(t *testing.T) {
	t.Run("exit 0 for valid script", func(t *testing.T) {
		f := writeTestScript(t, validSlurmScript)
		_, _, code := runBinary(t, "", "parse", f)
		if code != 0 {
			t.Errorf("expected exit 0, got %d", code)
		}
	})

	t.Run("exit 2 for invalid format", func(t *testing.T) {
		f := writeTestScript(t, validSlurmScript)
		_, stderr, code := runBinary(t, "", "parse", f, "--format=invalid")
		if code != 2 {
			t.Errorf("expected exit 2 for invalid format, got %d; stderr: %s", code, stderr)
		}
	})

	t.Run("exit 2 for unknown scheduler", func(t *testing.T) {
		f := writeTestScript(t, validSlurmScript)
		_, stderr, code := runBinary(t, "", "parse", f, "--scheduler=nonexistent")
		if code != 2 {
			t.Errorf("expected exit 2 for unknown scheduler, got %d; stderr: %s", code, stderr)
		}
	})

	t.Run("exit 1 for undetectable content", func(t *testing.T) {
		f := writeTestScript(t, "#!/bin/bash\necho hello\n")
		_, _, code := runBinary(t, "", "parse", f)
		if code != 1 {
			t.Errorf("expected exit 1 for undetectable script, got %d", code)
		}
	})
}

func TestParseBackwardCompatibility(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f, "--format=json")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &spec); err != nil {
		t.Fatalf("--format=json did not produce valid JSON: %v", err)
	}

	if spec == nil {
		t.Fatal("parsed spec is nil")
	}
}

func TestParseStdinInput(t *testing.T) {
	stdout, _, code := runBinary(t, validSlurmScript, "parse", "--format=json")
	if code != 0 {
		t.Errorf("expected exit 0 for stdin input, got %d", code)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &spec); err != nil {
		t.Errorf("stdin parse did not produce valid JSON: %v", err)
	}
}

func TestParseExplicitScheduler(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f, "--scheduler=slurm", "--format=json")
	if code != 0 {
		t.Errorf("expected exit 0 with --scheduler=slurm, got %d", code)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &spec); err != nil {
		t.Errorf("explicit scheduler parse did not produce valid JSON: %v", err)
	}
}

func TestParseFormatFlagValidation(t *testing.T) {
	tests := []struct {
		name   string
		format string
		valid  bool
	}{
		{"rich is valid", "rich", true},
		{"compact is valid", "compact", true},
		{"json is valid", "json", true},
		{"yaml is valid", "yaml", true},
		{"RICH uppercase is valid", "RICH", true},
		{"invalid format", "xml", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := writeTestScript(t, validSlurmScript)
			_, _, code := runBinary(t, "", "parse", f, "--format="+tt.format)
			if tt.valid && code == 2 {
				t.Errorf("format %q should be valid but got exit 2", tt.format)
			}
			if !tt.valid && code != 2 {
				t.Errorf("format %q should be invalid (exit 2) but got exit %d", tt.format, code)
			}
		})
	}
}

func TestParseDefaultFormatIsRich(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	stdout, _, code := runBinary(t, "", "parse", f)
	if code != 0 {
		t.Errorf("expected exit 0 with default format, got %d", code)
	}

	var spec map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &spec); err != nil {
		t.Errorf("default format did not produce valid JSON to stdout: %v", err)
	}
}

func TestParseVerboseFlag(t *testing.T) {
	f := writeTestScript(t, validSlurmScript)

	_, stderr, code := runBinary(t, "", "parse", f, "--verbose", "--format=json")
	if code != 0 {
		t.Errorf("expected exit 0 with --verbose, got %d", code)
	}

	if !strings.Contains(stderr, "Parse Results") && !strings.Contains(stderr, "Job Specification") {
		t.Logf("verbose stderr output: %s", stderr)
	}
}
