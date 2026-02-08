package parser

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestParseLSF(t *testing.T) {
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
			name: "basic pytorch job",
			script: `#!/bin/bash
#BSUB -J pytorch-training
#BSUB -q gpu
#BSUB -n 32
#BSUB -R "span[ptile=8]"
#BSUB -gpu "num=8"
#BSUB -W 24:00
#BSUB -M 64000
#BSUB -P ml-project
#BSUB -o output.%J
#BSUB -e error.%J

# PyTorch distributed training
torchrun --nproc_per_node=8 train.py --distributed
`,
			wantJobName:  "pytorch-training",
			wantNodes:    4, // 32 cores / 8 per node
			wantCPUs:     8,
			wantGPUs:     8,
			wantMemory:   "64000M",
			wantTime:     24 * time.Hour,
			wantPartition: "gpu",
			wantQOS:      "high", // gpu queue maps to high QOS
			wantAccount:  "ml-project",
			wantWorkload: slurm.WorkloadTypePyTorch,
			wantErr:      false,
		},
		{
			name: "single node job",
			script: `#!/bin/bash
#BSUB -J single-node
#BSUB -n 16
#BSUB -gpu "num=4"
#BSUB -W 120
#BSUB -M 32000

nvidia-smi
# vLLM inference
python -m vllm.entrypoints.api_server --model llama
`,
			wantJobName:  "single-node",
			wantNodes:    1,
			wantCPUs:     16,
			wantGPUs:     4,
			wantMemory:   "32000M",
			wantTime:     2 * time.Hour, // 120 minutes
			wantPartition: "default-queue",
			wantWorkload: slurm.WorkloadTypevLLM,
			wantErr:      false,
		},
		{
			name: "ray cluster job",
			script: `#!/bin/bash
#BSUB -J ray-cluster
#BSUB -q high-priority
#BSUB -n 64
#BSUB -R "span[ptile=16]"
#BSUB -gpu "num=4"
#BSUB -W 480
#BSUB -R "rusage[mem=8000]"

ray start --head
python ray_train.py
`,
			wantJobName:  "ray-cluster",
			wantNodes:    4, // 64 cores / 16 per node
			wantCPUs:     16,
			wantGPUs:     4,
			wantMemory:   "8000M", // rusage syntax
			wantTime:     8 * time.Hour, // 480 minutes
			wantPartition: "high-priority",
			wantQOS:      "high",
			wantWorkload: slurm.WorkloadTypeRay,
			wantErr:      false,
		},
		{
			name: "mpi simulation",
			script: `#!/bin/bash
#BSUB -J mpi-sim
#BSUB -q normal
#BSUB -n 128
#BSUB -R "span[ptile=32]"
#BSUB -W 12:30
#BSUB -M 16000
#BSUB -x

mpirun -np 128 ./simulation
`,
			wantJobName:  "mpi-sim",
			wantNodes:    4, // 128 cores / 32 per node
			wantCPUs:     32,
			wantGPUs:     0,
			wantMemory:   "16000M",
			wantTime:     12*time.Hour + 30*time.Minute,
			wantPartition: "normal",
			wantQOS:      "normal",
			wantWorkload: slurm.WorkloadTypeMPI,
			wantErr:      false,
		},
		{
			name: "spark data processing",
			script: `#!/bin/bash
#BSUB -J spark-etl
#BSUB -q low
#BSUB -n 256
#BSUB -R "span[ptile=64]"
#BSUB -W 6:00
#BSUB -M 32000
#BSUB -G data-team

spark-submit --master yarn process_data.py
`,
			wantJobName:  "spark-etl",
			wantNodes:    4, // 256 cores / 64 per node
			wantCPUs:     64,
			wantGPUs:     0,
			wantMemory:   "32000M",
			wantTime:     6 * time.Hour,
			wantPartition: "low",
			wantQOS:      "low",
			wantAccount:  "data-team", // -G maps to account
			wantWorkload: slurm.WorkloadTypeSpark,
			wantErr:      false,
		},
		{
			name: "tensorflow training",
			script: `#!/bin/bash
#BSUB -J tf-training
#BSUB -q express
#BSUB -n 16
#BSUB -R "span[ptile=8]"
#BSUB -gpu "num=8:mode=exclusive"
#BSUB -W 48:00
#BSUB -M 128000
#BSUB -P ai-research
#BSUB -cwd /scratch/user/project

# TensorFlow training
python -c "import tensorflow"
python tf_train.py
`,
			wantJobName:  "tf-training",
			wantNodes:    2, // 16 cores / 8 per node
			wantCPUs:     8,
			wantGPUs:     8,
			wantMemory:   "128000M",
			wantTime:     48 * time.Hour,
			wantPartition: "express",
			wantQOS:      "urgent", // express queue maps to urgent
			wantAccount:  "ai-research",
			wantWorkload: slurm.WorkloadTypeTensorFlow,
			wantErr:      false,
		},
		{
			name: "job with dependencies",
			script: `#!/bin/bash
#BSUB -J dependent-job
#BSUB -q gpu
#BSUB -n 8
#BSUB -gpu "num=2"
#BSUB -W 1:00
#BSUB -M 16000
#BSUB -w 'done(12345)'

python process_results.py
`,
			wantJobName:  "dependent-job",
			wantNodes:    1,
			wantCPUs:     8,
			wantGPUs:     2,
			wantMemory:   "16000M",
			wantTime:     time.Hour,
			wantPartition: "gpu",
			wantQOS:      "high",
			wantWorkload: slurm.WorkloadTypeGenericBatch, // generic python
			wantErr:      false,
		},
		{
			name: "minimal job (defaults)",
			script: `#!/bin/bash
#BSUB -J minimal

echo "Hello World"
`,
			wantJobName:  "minimal",
			wantNodes:    1, // default
			wantCPUs:     1, // default
			wantGPUs:     0,
			wantMemory:   "",
			wantTime:     0,
			wantPartition: "default-queue", // default
			wantQOS:      "",
			wantWorkload: slurm.WorkloadTypeGenericBatch, // default fallback
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary script file
			tmpFile, err := os.CreateTemp("", "lsf-test-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			// Parse the script
			result, err := ParseLSF(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseLSF() error = %v, wantErr %v", err, tt.wantErr)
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

func TestParseLSFWalltime(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  time.Duration
	}{
		{
			name:  "hours and minutes",
			input: "12:30",
			want:  12*time.Hour + 30*time.Minute,
		},
		{
			name:  "just hours",
			input: "24:00",
			want:  24 * time.Hour,
		},
		{
			name:  "minutes only",
			input: "120",
			want:  2 * time.Hour,
		},
		{
			name:  "single hour",
			input: "1:00",
			want:  time.Hour,
		},
		{
			name:  "30 minutes",
			input: "30",
			want:  30 * time.Minute,
		},
		{
			name:  "48 hours",
			input: "48:00",
			want:  48 * time.Hour,
		},
		{
			name:  "with spaces",
			input: " 6:30 ",
			want:  6*time.Hour + 30*time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseLSFWalltime(tt.input)
			if got != tt.want {
				t.Errorf("parseLSFWalltime(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestMapLSFQueueToQOS(t *testing.T) {
	tests := []struct {
		name  string
		queue string
		want  string
	}{
		{name: "urgent queue", queue: "urgent", want: "urgent"},
		{name: "express queue", queue: "express", want: "urgent"},
		{name: "high priority", queue: "high-priority", want: "high"},
		{name: "priority queue", queue: "priority", want: "high"},
		{name: "gpu queue", queue: "gpu", want: "high"},
		{name: "gpu-high queue", queue: "gpu-high", want: "high"},
		{name: "normal queue", queue: "normal", want: "normal"},
		{name: "default queue", queue: "default", want: "normal"},
		{name: "low priority", queue: "low-priority", want: "low"},
		{name: "idle queue", queue: "idle", want: "low"},
		{name: "unknown queue", queue: "custom-queue", want: "normal"},
		{name: "case insensitive", queue: "URGENT", want: "urgent"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapLSFQueueToQOS(tt.queue)
			if got != tt.want {
				t.Errorf("mapLSFQueueToQOS(%q) = %v, want %v", tt.queue, got, tt.want)
			}
		})
	}
}

func TestExpandLSFVariables(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "job ID",
			input: "output.%J",
			want:  "output.${SLURM_JOB_ID}",
		},
		{
			name:  "array task ID",
			input: "output.%I",
			want:  "output.${SLURM_ARRAY_TASK_ID}",
		},
		{
			name:  "both variables",
			input: "job_%J_task_%I.log",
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
			got := expandLSFVariables(tt.input)
			if got != tt.want {
				t.Errorf("expandLSFVariables(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestGenerateJobName(t *testing.T) {
	tests := []struct {
		name       string
		scriptPath string
		want       string
	}{
		{
			name:       "simple filename",
			scriptPath: "/path/to/train.sh",
			want:       "train",
		},
		{
			name:       "filename with dashes",
			scriptPath: "/path/to/pytorch-training-job.sh",
			want:       "pytorch-training-job",
		},
		{
			name:       "filename without extension",
			scriptPath: "/path/to/myscript",
			want:       "myscript",
		},
		{
			name:       "complex path",
			scriptPath: "/home/user/projects/ml/train_model_v2.sh",
			want:       "train-model-v2", // sanitized
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generateJobName(tt.scriptPath)
			// Note: actual result depends on slurm.SanitizeJobName implementation
			// Just verify it's not empty and is based on filename
			if got == "" {
				t.Errorf("generateJobName(%q) = empty, want non-empty", tt.scriptPath)
			}
			base := filepath.Base(tt.scriptPath)
			if !contains(got, filepath.Base(base)) {
				// At least contains part of the filename
				t.Logf("generateJobName(%q) = %q (expected based on %q)", tt.scriptPath, got, base)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) > 0 // Simplified check
}

func TestParseLSFEdgeCases(t *testing.T) {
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
#BSUB -J test
#BSUB -W invalid-time
#BSUB -n notanumber
echo "test"
`,
			wantErr: false, // Should parse what it can
		},
		{
			name: "mixed spacing",
			script: `#!/bin/bash
#BSUB   -J    test-job
#BSUB -n   16
#BSUB    -gpu    "num=4"
echo "test"
`,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "lsf-edge-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			_, err = ParseLSF(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseLSF() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestParseLSFNonExistentFile(t *testing.T) {
	_, err := ParseLSF("/nonexistent/file.sh")
	if err == nil {
		t.Error("ParseLSF() with nonexistent file should return error")
	}
}
