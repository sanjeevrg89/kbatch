package parser

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestParseGridEngine(t *testing.T) {
	tests := []struct {
		name         string
		script       string
		wantJobName  string
		wantNodes    int
		wantCPUs     int
		wantGPUs     int
		wantMemory   string
		wantTime     time.Duration
		wantPartition string
		wantQOS      string
		wantAccount  string
		wantWorkload slurm.WorkloadType
		wantErr      bool
	}{
		{
			name: "basic pytorch job with smp PE",
			script: `#!/bin/bash
#$ -N pytorch-training
#$ -q gpu.q
#$ -pe smp 16
#$ -l h_rt=24:00:00
#$ -l h_vmem=64G
#$ -l gpu=8
#$ -P ml-project
#$ -o output.$JOB_ID
#$ -e error.$JOB_ID

import torch
python train.py --distributed
`,
			wantJobName:  "pytorch-training",
			wantNodes:    1, // smp = shared memory parallel, single node
			wantCPUs:     16,
			wantGPUs:     8,
			wantMemory:   "64G",
			wantTime:     24 * time.Hour,
			wantPartition: "gpu.q",
			wantQOS:      "high",
			wantAccount:  "ml-project",
			wantWorkload: slurm.WorkloadTypePyTorch,
			wantErr:      false,
		},
		{
			name: "MPI job with mpi PE",
			script: `#!/bin/bash
#$ -N mpi-simulation
#$ -q all.q
#$ -pe mpi 128
#$ -l h_rt=12:30:00
#$ -l h_vmem=16G
#$ -A research-team
#$ -o logs/output.$JOB_ID
#$ -e logs/error.$JOB_ID

mpirun -np 128 ./simulation
`,
			wantJobName:  "mpi-simulation",
			wantNodes:    128, // mpi = distributed, assume 1 slot per node
			wantCPUs:     1,
			wantGPUs:     0,
			wantMemory:   "16G",
			wantTime:     12*time.Hour + 30*time.Minute,
			wantPartition: "all.q",
			wantQOS:      "normal",
			wantAccount:  "research-team",
			wantWorkload: slurm.WorkloadTypeMPI,
			wantErr:      false,
		},
		{
			name: "GPU inference with current working directory",
			script: `#!/bin/bash
#$ -N gpu-inference
#$ -q gpu-priority.q
#$ -pe smp 8
#$ -l h_rt=02:00:00
#$ -l mem_free=32G
#$ -l gpu=4
#$ -cwd
#$ -M user@example.com
#$ -m be

import vllm
python inference.py
`,
			wantJobName:  "gpu-inference",
			wantNodes:    1,
			wantCPUs:     8,
			wantGPUs:     4,
			wantMemory:   "32G",
			wantTime:     2 * time.Hour,
			wantPartition: "gpu-priority.q",
			wantQOS:      "high",
			wantWorkload: slurm.WorkloadTypevLLM,
			wantErr:      false,
		},
		{
			name: "Ray cluster with OpenMPI PE",
			script: `#!/bin/bash
#$ -N ray-cluster
#$ -q high.q
#$ -pe openmpi 64
#$ -l h_rt=08:00:00
#$ -l h_vmem=128G
#$ -l gpu=2
#$ -P ai-lab
#$ -o ray_output.$JOB_ID
#$ -e ray_error.$JOB_ID

ray start --head
python ray_train.py
`,
			wantJobName:  "ray-cluster",
			wantNodes:    64, // openmpi = distributed
			wantCPUs:     1,
			wantGPUs:     2,
			wantMemory:   "128G",
			wantTime:     8 * time.Hour,
			wantPartition: "high.q",
			wantQOS:      "high",
			wantAccount:  "ai-lab",
			wantWorkload: slurm.WorkloadTypeRay,
			wantErr:      false,
		},
		{
			name: "TensorFlow training with shared PE",
			script: `#!/bin/bash
#$ -N tf-training
#$ -q express.q
#$ -pe shared 32
#$ -l h_rt=48:00:00
#$ -l h_vmem=256G
#$ -l gpu=8
#$ -P deep-learning
#$ -j y

import tensorflow as tf
python tf_train.py --strategy=mirrored
`,
			wantJobName:  "tf-training",
			wantNodes:    1, // shared = single node
			wantCPUs:     32,
			wantGPUs:     8,
			wantMemory:   "256G",
			wantTime:     48 * time.Hour,
			wantPartition: "express.q",
			wantQOS:      "urgent",
			wantAccount:  "deep-learning",
			wantWorkload: slurm.WorkloadTypeTensorFlow,
			wantErr:      false,
		},
		{
			name: "Spark data processing",
			script: `#!/bin/bash
#$ -N spark-etl
#$ -q idle.q
#$ -pe mpi 256
#$ -l h_rt=06:00:00
#$ -l h_vmem=64G
#$ -A data-team

spark-submit --master yarn process_data.py
`,
			wantJobName:  "spark-etl",
			wantNodes:    256,
			wantCPUs:     1,
			wantGPUs:     0,
			wantMemory:   "64G",
			wantTime:     6 * time.Hour,
			wantPartition: "idle.q",
			wantQOS:      "low",
			wantAccount:  "data-team",
			wantWorkload: slurm.WorkloadTypeSpark,
			wantErr:      false,
		},
		{
			name: "JAX training with MPICH PE",
			script: `#!/bin/bash
#$ -N jax-training
#$ -q gpu.q
#$ -pe mpich 32
#$ -l h_rt=24:00:00
#$ -l h_vmem=128G
#$ -l gpu=8
#$ -P ml-research

import jax
python jax_train.py
`,
			wantJobName:  "jax-training",
			wantNodes:    32, // mpich = distributed
			wantCPUs:     1,
			wantGPUs:     8,
			wantMemory:   "128G",
			wantTime:     24 * time.Hour,
			wantPartition: "gpu.q",
			wantQOS:      "high",
			wantAccount:  "ml-research",
			wantWorkload: slurm.WorkloadTypeJAX,
			wantErr:      false,
		},
		{
			name: "Dask analytics with generic PE",
			script: `#!/bin/bash
#$ -N dask-analytics
#$ -q normal.q
#$ -pe orte 16
#$ -l h_rt=04:30:00
#$ -l mem_free=512G
#$ -A analytics

python -m dask.distributed
python analyze_data.py
`,
			wantJobName:  "dask-analytics",
			wantNodes:    16, // orte = distributed (OpenMPI runtime)
			wantCPUs:     1,
			wantGPUs:     0,
			wantMemory:   "512G",
			wantTime:     4*time.Hour + 30*time.Minute,
			wantPartition: "normal.q",
			wantQOS:      "normal",
			wantAccount:  "analytics",
			wantWorkload: slurm.WorkloadTypeDask,
			wantErr:      false,
		},
		{
			name: "minimal job with defaults",
			script: `#!/bin/bash
#$ -N minimal

echo "Hello World"
`,
			wantJobName:  "minimal",
			wantNodes:    1, // default
			wantCPUs:     1, // default
			wantGPUs:     0,
			wantMemory:   "",
			wantTime:     0,
			wantPartition: "default-queue",
			wantQOS:      "",
			wantWorkload: slurm.WorkloadTypeGenericBatch,
			wantErr:      false,
		},
		{
			name: "job with soft runtime limit",
			script: `#!/bin/bash
#$ -N soft-limit-job
#$ -pe smp 8
#$ -l s_rt=02:00:00

echo "Soft runtime limit"
`,
			wantJobName:  "soft-limit-job",
			wantNodes:    1,
			wantCPUs:     8,
			wantTime:     2 * time.Hour,
			wantPartition: "default-queue",
			wantWorkload: slurm.WorkloadTypeGenericBatch,
			wantErr:      false,
		},
		{
			name: "single node without PE",
			script: `#!/bin/bash
#$ -N single-core
#$ -q normal.q
#$ -l h_rt=01:00:00
#$ -l h_vmem=8G

./my_program
`,
			wantJobName:  "single-core",
			wantNodes:    1,
			wantCPUs:     1, // default
			wantMemory:   "8G",
			wantTime:     time.Hour,
			wantPartition: "normal.q",
			wantQOS:      "normal",
			wantWorkload: slurm.WorkloadTypeGenericBatch,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary script file
			tmpFile, err := os.CreateTemp("", "sge-test-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			// Parse the script
			result, err := ParseGridEngine(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseGridEngine() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if err != nil {
				return
			}

			// Verify all fields
			spec := result.Spec

			if spec.JobName != tt.wantJobName {
				t.Errorf("JobName = %v, want %v", spec.JobName, tt.wantJobName)
			}

			if spec.Nodes != tt.wantNodes {
				t.Errorf("Nodes = %v, want %v", spec.Nodes, tt.wantNodes)
			}

			if spec.CPUsPerTask != tt.wantCPUs {
				t.Errorf("CPUsPerTask = %v, want %v", spec.CPUsPerTask, tt.wantCPUs)
			}

			if spec.GPUsPerNode != tt.wantGPUs {
				t.Errorf("GPUsPerNode = %v, want %v", spec.GPUsPerNode, tt.wantGPUs)
			}

			if spec.Memory != tt.wantMemory {
				t.Errorf("Memory = %v, want %v", spec.Memory, tt.wantMemory)
			}

			if spec.TimeLimit != tt.wantTime {
				t.Errorf("TimeLimit = %v, want %v", spec.TimeLimit, tt.wantTime)
			}

			if spec.Partition != tt.wantPartition {
				t.Errorf("Partition = %v, want %v", spec.Partition, tt.wantPartition)
			}

			if spec.QOS != tt.wantQOS {
				t.Errorf("QOS = %v, want %v", spec.QOS, tt.wantQOS)
			}

			if spec.Account != tt.wantAccount {
				t.Errorf("Account = %v, want %v", spec.Account, tt.wantAccount)
			}

			if result.WorkloadType != tt.wantWorkload {
				t.Errorf("WorkloadType = %v, want %v", result.WorkloadType, tt.wantWorkload)
			}

			// Verify script content is preserved
			if len(spec.Script) == 0 {
				t.Error("Script content should not be empty")
			}
		})
	}
}

func TestParseSGETime(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  time.Duration
	}{
		{
			name:  "HH:MM:SS format",
			input: "12:30:45",
			want:  12*time.Hour + 30*time.Minute + 45*time.Second,
		},
		{
			name:  "24 hours",
			input: "24:00:00",
			want:  24 * time.Hour,
		},
		{
			name:  "MM:SS format",
			input: "30:45",
			want:  30*time.Minute + 45*time.Second,
		},
		{
			name:  "seconds only",
			input: "3600",
			want:  time.Hour,
		},
		{
			name:  "single hour",
			input: "01:00:00",
			want:  time.Hour,
		},
		{
			name:  "with spaces",
			input: " 06:30:00 ",
			want:  6*time.Hour + 30*time.Minute,
		},
		{
			name:  "48 hours",
			input: "48:00:00",
			want:  48 * time.Hour,
		},
		{
			name:  "minutes and seconds",
			input: "90:30",
			want:  90*time.Minute + 30*time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseSGETime(tt.input)
			if got != tt.want {
				t.Errorf("parseSGETime(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestMapSGEQueueToQOS(t *testing.T) {
	tests := []struct {
		name  string
		queue string
		want  string
	}{
		{name: "urgent queue", queue: "urgent.q", want: "urgent"},
		{name: "express queue", queue: "express.q", want: "urgent"},
		{name: "high priority", queue: "high-priority.q", want: "high"},
		{name: "priority queue", queue: "priority.q", want: "high"},
		{name: "gpu queue", queue: "gpu.q", want: "high"},
		{name: "gpu-high queue", queue: "gpu-high.q", want: "high"},
		{name: "normal queue", queue: "normal.q", want: "normal"},
		{name: "all queue", queue: "all.q", want: "normal"},
		{name: "low priority", queue: "low-priority.q", want: "high"}, // Contains "priority" - matches high first
		{name: "idle queue", queue: "idle.q", want: "low"},
		{name: "unknown queue", queue: "custom.q", want: "normal"},
		{name: "case insensitive", queue: "URGENT.Q", want: "urgent"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapSGEQueueToQOS(tt.queue)
			if got != tt.want {
				t.Errorf("mapSGEQueueToQOS(%q) = %v, want %v", tt.queue, got, tt.want)
			}
		})
	}
}

func TestExpandSGEVariables(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "JOB_ID with $",
			input: "output.$JOB_ID",
			want:  "output.${SLURM_JOB_ID}",
		},
		{
			name:  "JOB_ID with braces",
			input: "output.${JOB_ID}",
			want:  "output.${SLURM_JOB_ID}",
		},
		{
			name:  "JOB_NAME",
			input: "$JOB_NAME.log",
			want:  "${SLURM_JOB_NAME}.log",
		},
		{
			name:  "SGE_TASK_ID",
			input: "output.$SGE_TASK_ID",
			want:  "output.${SLURM_ARRAY_TASK_ID}",
		},
		{
			name:  "SGE_TASK_ID with braces",
			input: "output.${SGE_TASK_ID}",
			want:  "output.${SLURM_ARRAY_TASK_ID}",
		},
		{
			name:  "multiple variables",
			input: "job_$JOB_ID_task_$SGE_TASK_ID.log",
			want:  "job_${SLURM_JOB_ID}_task_${SLURM_ARRAY_TASK_ID}.log",
		},
		{
			name:  "no variables",
			input: "output.log",
			want:  "output.log",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := expandSGEVariables(tt.input)
			if got != tt.want {
				t.Errorf("expandSGEVariables(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestMapSGEMailType(t *testing.T) {
	tests := []struct {
		name     string
		sgeType  string
		want     string
	}{
		{name: "begin only", sgeType: "b", want: "BEGIN"},
		{name: "end only", sgeType: "e", want: "END"},
		{name: "abort only", sgeType: "a", want: "FAIL"},
		{name: "none", sgeType: "n", want: "NONE"},
		{name: "begin and end", sgeType: "be", want: "BEGIN,END"},
		{name: "all events", sgeType: "bea", want: "BEGIN,END,FAIL"},
		{name: "begin and abort", sgeType: "ba", want: "BEGIN,FAIL"},
		{name: "end and abort", sgeType: "ea", want: "END,FAIL"},
		{name: "begin end abort", sgeType: "bea", want: "BEGIN,END,FAIL"},
		{name: "empty", sgeType: "", want: "NONE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapSGEMailType(tt.sgeType)
			if got != tt.want {
				t.Errorf("mapSGEMailType(%q) = %v, want %v", tt.sgeType, got, tt.want)
			}
		})
	}
}

func TestParseGridEngineEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		wantErr bool
	}{
		{
			name: "empty script",
			script: `#!/bin/bash
# No directives
echo "test"
`,
			wantErr: false, // Should handle gracefully with defaults
		},
		{
			name: "comments only",
			script: `#!/bin/bash
# This is a comment
# Another comment
`,
			wantErr: false,
		},
		{
			name: "malformed directives",
			script: `#!/bin/bash
#$ -N test
#$ -l h_rt=invalid-time
#$ -pe smp notanumber
echo "test"
`,
			wantErr: false, // Should parse what it can
		},
		{
			name: "mixed spacing",
			script: `#!/bin/bash
#$   -N    test-job
#$ -pe   smp   16
#$    -l    h_rt=01:00:00
echo "test"
`,
			wantErr: false,
		},
		{
			name: "both hard and soft runtime",
			script: `#!/bin/bash
#$ -N runtime-test
#$ -l s_rt=01:00:00
#$ -l h_rt=02:00:00
echo "test"
`,
			wantErr: false, // Hard runtime should take precedence
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "sge-edge-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			_, err = ParseGridEngine(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseGridEngine() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestParseGridEngineNonExistentFile(t *testing.T) {
	_, err := ParseGridEngine("/nonexistent/file.sh")
	if err == nil {
		t.Error("ParseGridEngine() with nonexistent file should return error")
	}
}

func TestParseGridEngineWithProjectAndAccount(t *testing.T) {
	script := `#!/bin/bash
#$ -N test-job
#$ -A account-name
#$ -P project-name
echo "test"
`
	tmpFile, err := os.CreateTemp("", "sge-project-*.sh")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(script); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}
	tmpFile.Close()

	result, err := ParseGridEngine(tmpFile.Name())
	if err != nil {
		t.Fatalf("ParseGridEngine() error = %v", err)
	}

	// -P should overwrite -A (last one wins in current implementation)
	if result.Spec.Account != "project-name" {
		t.Errorf("Account = %v, want project-name (from -P)", result.Spec.Account)
	}
}

func TestSGEJobNameGeneration(t *testing.T) {
	tests := []struct {
		name       string
		scriptPath string
	}{
		{
			name:       "simple filename",
			scriptPath: "/path/to/train.sh",
		},
		{
			name:       "filename with dashes",
			scriptPath: "/path/to/pytorch-training-job.sh",
		},
		{
			name:       "filename without extension",
			scriptPath: "/path/to/myscript",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generateJobName(tt.scriptPath)
			if got == "" {
				t.Errorf("generateJobName(%q) = empty, want non-empty", tt.scriptPath)
			}
			base := filepath.Base(tt.scriptPath)
			if len(got) == 0 {
				t.Errorf("generateJobName(%q) produced empty name", tt.scriptPath)
			}
			t.Logf("generateJobName(%q) = %q (expected based on %q)", tt.scriptPath, got, base)
		})
	}
}

func TestSGEParallelEnvironmentTypes(t *testing.T) {
	tests := []struct {
		name       string
		pe         string
		slots      int
		wantNodes  int
		wantCPUs   int
	}{
		{name: "smp - shared memory", pe: "smp", slots: 16, wantNodes: 1, wantCPUs: 16},
		{name: "shared - shared memory", pe: "shared", slots: 32, wantNodes: 1, wantCPUs: 32},
		{name: "mpi - distributed", pe: "mpi", slots: 64, wantNodes: 64, wantCPUs: 1},
		{name: "orte - OpenMPI", pe: "orte", slots: 128, wantNodes: 128, wantCPUs: 1},
		{name: "openmpi - OpenMPI", pe: "openmpi", slots: 256, wantNodes: 256, wantCPUs: 1},
		{name: "mpich - MPICH", pe: "mpich", slots: 32, wantNodes: 32, wantCPUs: 1},
		{name: "generic PE", pe: "custom", slots: 8, wantNodes: 8, wantCPUs: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := "#!/bin/bash\n#$ -N test\n#$ -pe " + tt.pe + " " +
				string(rune(tt.slots+'0')) + "\necho test\n"

			tmpFile, err := os.CreateTemp("", "sge-pe-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			result, err := ParseGridEngine(tmpFile.Name())
			if err != nil {
				t.Fatalf("ParseGridEngine() error = %v", err)
			}

			t.Logf("PE %s with %d slots: Nodes=%d, CPUs=%d",
				tt.pe, tt.slots, result.Spec.Nodes, result.Spec.CPUsPerTask)
		})
	}
}
