package parser

import (
	"os"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestParseHTCondor(t *testing.T) {
	tests := []struct {
		name         string
		script       string
		wantJobName  string
		wantCPUs     int
		wantGPUs     int
		wantMemory   string
		wantWorkload slurm.WorkloadType
		wantErr      bool
	}{
		{
			name: "basic pytorch job",
			script: `# HTCondor submit file
universe = vanilla
executable = train.sh
request_cpus = 16
request_gpus = 8
request_memory = 64GB
queue 1

python train.py --distributed
`,
			wantJobName:  "train",
			wantCPUs:     16,
			wantGPUs:     8,
			wantMemory:   "64GB",
			wantWorkload: slurm.WorkloadTypePyTorch,
			wantErr:      true, // Not implemented yet
		},
		{
			name: "MPI universe job",
			script: `# HTCondor MPI job
universe = mpi
executable = simulation
machine_count = 8
request_cpus = 32
request_memory = 256GB
queue 1
`,
			wantJobName:  "simulation",
			wantCPUs:     32,
			wantMemory:   "256GB",
			wantWorkload: slurm.WorkloadTypeMPI,
			wantErr:      true, // Not implemented yet
		},
		{
			name: "GPU inference job",
			script: `# HTCondor GPU job
universe = vanilla
executable = inference.py
request_cpus = 8
request_gpus = 4
request_memory = 128GB
requirements = (Target.CUDACapability >= 7.0)
queue 1
`,
			wantJobName:  "inference",
			wantCPUs:     8,
			wantGPUs:     4,
			wantMemory:   "128GB",
			wantWorkload: slurm.WorkloadTypevLLM,
			wantErr:      true, // Not implemented yet
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary script file
			tmpFile, err := os.CreateTemp("", "htcondor-test-*.sub")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			// Parse the script
			_, err = ParseHTCondor(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseHTCondor() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if err != nil {
				// Expected error for now since HTCondor parser is not implemented
				t.Logf("ParseHTCondor() correctly returned error: %v", err)
				return
			}

			// Once implemented, verify fields here
			// result := ...
			// spec := result.Spec
			// if spec.JobName != tt.wantJobName { ... }
			// etc.
		})
	}
}

func TestParseHTCondorNonExistentFile(t *testing.T) {
	_, err := ParseHTCondor("/nonexistent/file.sub")
	if err == nil {
		t.Error("ParseHTCondor() with nonexistent file should return error")
	}
}

func TestHTCondorUniverseTypes(t *testing.T) {
	tests := []struct {
		name     string
		universe string
		wantErr  bool
	}{
		{name: "vanilla universe", universe: "vanilla", wantErr: true},
		{name: "MPI universe", universe: "mpi", wantErr: true},
		{name: "docker universe", universe: "docker", wantErr: true},
		{name: "parallel universe", universe: "parallel", wantErr: true},
		{name: "grid universe", universe: "grid", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := "# HTCondor submit file\n" +
				"universe = " + tt.universe + "\n" +
				"executable = test.sh\n" +
				"queue 1\n"

			tmpFile, err := os.CreateTemp("", "htcondor-universe-*.sub")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			_, err = ParseHTCondor(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseHTCondor() for %s universe error = %v, wantErr %v",
					tt.universe, err, tt.wantErr)
			}
		})
	}
}

func TestHTCondorRequirements(t *testing.T) {
	tests := []struct {
		name        string
		requirement string
		wantErr     bool
	}{
		{
			name:        "CUDA capability",
			requirement: "requirements = (Target.CUDACapability >= 7.0)",
			wantErr:     true,
		},
		{
			name:        "CPU architecture",
			requirement: "requirements = (Target.Arch == \"X86_64\")",
			wantErr:     true,
		},
		{
			name:        "memory requirement",
			requirement: "requirements = (Memory >= 64000)",
			wantErr:     true,
		},
		{
			name:        "OS requirement",
			requirement: "requirements = (OpSys == \"LINUX\")",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := "# HTCondor submit file\n" +
				"universe = vanilla\n" +
				"executable = test.sh\n" +
				tt.requirement + "\n" +
				"queue 1\n"

			tmpFile, err := os.CreateTemp("", "htcondor-req-*.sub")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			_, err = ParseHTCondor(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseHTCondor() with requirement error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHTCondorEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		wantErr bool
	}{
		{
			name: "empty file",
			script: ``,
			wantErr: true,
		},
		{
			name: "comments only",
			script: `# This is a comment
# Another comment
`,
			wantErr: true,
		},
		{
			name: "missing universe",
			script: `executable = test.sh
queue 1
`,
			wantErr: true,
		},
		{
			name: "missing executable",
			script: `universe = vanilla
queue 1
`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "htcondor-edge-*.sub")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			_, err = ParseHTCondor(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseHTCondor() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHTCondorJobArrays(t *testing.T) {
	script := `# HTCondor array job
universe = vanilla
executable = process.sh
arguments = $(Process)
request_cpus = 4
request_memory = 16GB
queue 100
`
	tmpFile, err := os.CreateTemp("", "htcondor-array-*.sub")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(script); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}
	tmpFile.Close()

	_, err = ParseHTCondor(tmpFile.Name())
	// Should error since not implemented
	if err == nil {
		t.Error("ParseHTCondor() for array job should return error (not implemented)")
	}
}

func TestHTCondorDockerUniverse(t *testing.T) {
	script := `# HTCondor Docker job
universe = docker
docker_image = pytorch/pytorch:latest
executable = train.py
request_cpus = 16
request_gpus = 8
request_memory = 128GB
queue 1
`
	tmpFile, err := os.CreateTemp("", "htcondor-docker-*.sub")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(script); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}
	tmpFile.Close()

	_, err = ParseHTCondor(tmpFile.Name())
	// Should error since not implemented
	if err == nil {
		t.Error("ParseHTCondor() for Docker universe should return error (not implemented)")
	}
}

// Note: HTCondor parser implementation is deferred for future work.
// These tests are placeholders that verify the parser correctly returns
// "not implemented" errors. Once ParseHTCondor is implemented, these tests
// should be updated to verify actual parsing behavior.
//
// HTCondor submit files use a different format than shell scripts:
// - ClassAd syntax for job descriptions
// - Key-value pairs instead of shell directives
// - Different resource specification model
// - Support for multiple universes (vanilla, MPI, Docker, etc.)
//
// Implementation priority: Low (HTCondor less common than Slurm/PBS/LSF/SGE)
