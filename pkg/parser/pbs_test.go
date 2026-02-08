package parser

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestParsePBS(t *testing.T) {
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
			name: "basic pytorch job with select",
			script: `#!/bin/bash
#PBS -N pytorch-training
#PBS -q gpu
#PBS -l select=4:ncpus=16:mem=64gb:ngpus=8
#PBS -l walltime=24:00:00
#PBS -A ml-project
#PBS -o output.$PBS_JOBID
#PBS -e error.$PBS_JOBID

# PyTorch distributed training
torchrun --nproc_per_node=8 train.py --distributed
`,
			wantJobName:  "pytorch-training",
			wantNodes:    4,
			wantCPUs:     16,
			wantGPUs:     8,
			wantMemory:   "64gb",
			wantTime:     24 * time.Hour,
			wantPartition: "gpu",
			wantQOS:      "high",
			wantAccount:  "ml-project",
			wantWorkload: slurm.WorkloadTypePyTorch,
			wantErr:      false,
		},
		{
			name: "classic nodes syntax with ppn",
			script: `#!/bin/bash
#PBS -N mpi-simulation
#PBS -q normal
#PBS -l nodes=8:ppn=32
#PBS -l walltime=12:30:00
#PBS -l mem=256gb
#PBS -A research-team

mpirun -np 256 ./simulation
`,
			wantJobName:  "mpi-simulation",
			wantNodes:    8,
			wantCPUs:     32,
			wantGPUs:     0,
			wantMemory:   "256gb",
			wantTime:     12*time.Hour + 30*time.Minute,
			wantPartition: "normal",
			wantQOS:      "normal",
			wantAccount:  "research-team",
			wantWorkload: slurm.WorkloadTypeMPI,
			wantErr:      false,
		},
		{
			name: "single node with gpus classic syntax",
			script: `#!/bin/bash
#PBS -N gpu-inference
#PBS -q gpu-priority
#PBS -l nodes=1:ppn=16:gpus=4
#PBS -l walltime=02:00:00
#PBS -l mem=128gb
#PBS -M user@example.com
#PBS -m abe

# vLLM inference server
python -m vllm.entrypoints.api_server --model llama
`,
			wantJobName:  "gpu-inference",
			wantNodes:    1,
			wantCPUs:     16,
			wantGPUs:     4,
			wantMemory:   "128gb",
			wantTime:     2 * time.Hour,
			wantPartition: "gpu-priority",
			wantQOS:      "high",
			wantWorkload: slurm.WorkloadTypevLLM,
			wantErr:      false,
		},
		{
			name: "ray cluster job",
			script: `#!/bin/bash
#PBS -N ray-cluster
#PBS -q high
#PBS -l select=4:ncpus=32:mem=128gb:ngpus=2
#PBS -l walltime=08:00:00
#PBS -A ai-lab
#PBS -o logs/ray_$PBS_JOBID.out
#PBS -e logs/ray_$PBS_JOBID.err

ray start --head
python ray_train.py
`,
			wantJobName:  "ray-cluster",
			wantNodes:    4,
			wantCPUs:     32,
			wantGPUs:     2,
			wantMemory:   "128gb",
			wantTime:     8 * time.Hour,
			wantPartition: "high",
			wantQOS:      "high",
			wantAccount:  "ai-lab",
			wantWorkload: slurm.WorkloadTypeRay,
			wantErr:      false,
		},
		{
			name: "tensorflow distributed training",
			script: `#!/bin/bash
#PBS -N tf-training
#PBS -q express
#PBS -l select=2:ncpus=8:mem=64gb:ngpus=8
#PBS -l walltime=48:00:00
#PBS -P deep-learning
#PBS -o tf_output.$PBS_JOBNAME
#PBS -e tf_error.$PBS_JOBNAME

# TensorFlow distributed training with mirrored strategy
python -c "import tensorflow as tf; tf.distribute.MirroredStrategy()"
python train.py --strategy=mirrored
`,
			wantJobName:  "tf-training",
			wantNodes:    2,
			wantCPUs:     8,
			wantGPUs:     8,
			wantMemory:   "64gb",
			wantTime:     48 * time.Hour,
			wantPartition: "express",
			wantQOS:      "urgent",
			wantAccount:  "deep-learning", // -P maps to account
			wantWorkload: slurm.WorkloadTypeTensorFlow,
			wantErr:      false,
		},
		{
			name: "spark data processing",
			script: `#!/bin/bash
#PBS -N spark-etl
#PBS -q background
#PBS -l select=8:ncpus=64:mem=256gb
#PBS -l walltime=06:00:00
#PBS -A data-team

spark-submit --master yarn process_data.py
`,
			wantJobName:  "spark-etl",
			wantNodes:    8,
			wantCPUs:     64,
			wantGPUs:     0,
			wantMemory:   "256gb",
			wantTime:     6 * time.Hour,
			wantPartition: "background",
			wantQOS:      "low",
			wantAccount:  "data-team",
			wantWorkload: slurm.WorkloadTypeSpark,
			wantErr:      false,
		},
		{
			name: "dask analytics job",
			script: `#!/bin/bash
#PBS -N dask-analytics
#PBS -q normal
#PBS -l nodes=4:ppn=16
#PBS -l walltime=4:30:00
#PBS -l mem=512gb
#PBS -A analytics

python -m dask.distributed
python analyze_data.py
`,
			wantJobName:  "dask-analytics",
			wantNodes:    4,
			wantCPUs:     16,
			wantGPUs:     0,
			wantMemory:   "512gb",
			wantTime:     4*time.Hour + 30*time.Minute,
			wantPartition: "normal",
			wantQOS:      "normal",
			wantAccount:  "analytics",
			wantWorkload: slurm.WorkloadTypeDask,
			wantErr:      false,
		},
		{
			name: "job with dependency",
			script: `#!/bin/bash
#PBS -N dependent-job
#PBS -q gpu
#PBS -l select=1:ncpus=8:ngpus=2
#PBS -l walltime=1:00:00
#PBS -W depend=afterok:12345:12346

python process_results.py
`,
			wantJobName:  "dependent-job",
			wantNodes:    1,
			wantCPUs:     8,
			wantGPUs:     2,
			wantTime:     time.Hour,
			wantPartition: "gpu",
			wantQOS:      "high",
			wantWorkload: slurm.WorkloadTypeGenericBatch,
			wantErr:      false,
		},
		{
			name: "minimal job with defaults",
			script: `#!/bin/bash
#PBS -N minimal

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
			name: "walltime in DD:HH:MM:SS format",
			script: `#!/bin/bash
#PBS -N long-job
#PBS -l nodes=2:ppn=16
#PBS -l walltime=03:12:30:45

echo "Long running job"
`,
			wantJobName:  "long-job",
			wantNodes:    2,
			wantCPUs:     16,
			wantTime:     3*24*time.Hour + 12*time.Hour + 30*time.Minute + 45*time.Second,
			wantPartition: "default-queue",
			wantWorkload: slurm.WorkloadTypeGenericBatch,
			wantErr:      false,
		},
		{
			name: "JAX training job",
			script: `#!/bin/bash
#PBS -N jax-training
#PBS -q gpu
#PBS -l select=4:ncpus=16:ngpus=8:mem=128gb
#PBS -l walltime=24:00:00
#PBS -A ml-research

# JAX distributed training
python -c "import jax; jax.distributed.initialize()"
python jax_train.py
`,
			wantJobName:  "jax-training",
			wantNodes:    4,
			wantCPUs:     16,
			wantGPUs:     8,
			wantMemory:   "128gb",
			wantTime:     24 * time.Hour,
			wantPartition: "gpu",
			wantQOS:      "high",
			wantAccount:  "ml-research",
			wantWorkload: slurm.WorkloadTypeJAX,
			wantErr:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary script file
			tmpFile, err := os.CreateTemp("", "pbs-test-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			// Parse the script
			result, err := ParsePBS(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParsePBS() error = %v, wantErr %v", err, tt.wantErr)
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

func TestParsePBSWalltime(t *testing.T) {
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
			name:  "HH:MM:SS - 24 hours",
			input: "24:00:00",
			want:  24 * time.Hour,
		},
		{
			name:  "DD:HH:MM:SS format",
			input: "02:12:30:00",
			want:  2*24*time.Hour + 12*time.Hour + 30*time.Minute,
		},
		{
			name:  "DD:HH:MM:SS - 10 days",
			input: "10:00:00:00",
			want:  10 * 24 * time.Hour,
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
			name:  "3 days 6 hours",
			input: "03:06:00:00",
			want:  3*24*time.Hour + 6*time.Hour,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsePBSWalltime(tt.input)
			if got != tt.want {
				t.Errorf("parsePBSWalltime(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestMapPBSQueueToQOS(t *testing.T) {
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
		{name: "low priority", queue: "low-priority", want: "high"}, // Contains "priority" - matches high first
		{name: "background queue", queue: "background", want: "low"},
		{name: "unknown queue", queue: "custom-queue", want: "normal"},
		{name: "case insensitive", queue: "URGENT", want: "urgent"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapPBSQueueToQOS(tt.queue)
			if got != tt.want {
				t.Errorf("mapPBSQueueToQOS(%q) = %v, want %v", tt.queue, got, tt.want)
			}
		})
	}
}

func TestExpandPBSVariables(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "PBS_JOBID with $",
			input: "output.$PBS_JOBID",
			want:  "output.${SLURM_JOB_ID}",
		},
		{
			name:  "PBS_JOBID with braces",
			input: "output.${PBS_JOBID}",
			want:  "output.${SLURM_JOB_ID}",
		},
		{
			name:  "PBS_JOBNAME",
			input: "$PBS_JOBNAME.log",
			want:  "${SLURM_JOB_NAME}.log",
		},
		{
			name:  "PBS_O_WORKDIR",
			input: "$PBS_O_WORKDIR/data",
			want:  "${SLURM_SUBMIT_DIR}/data",
		},
		{
			name:  "PBS_ARRAYID",
			input: "output.$PBS_ARRAYID",
			want:  "output.${SLURM_ARRAY_TASK_ID}",
		},
		{
			name:  "multiple variables",
			input: "job_$PBS_JOBID_task_$PBS_ARRAYID.log",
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
			got := expandPBSVariables(tt.input)
			if got != tt.want {
				t.Errorf("expandPBSVariables(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParsePBSDependency(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "afterok with single job",
			input: "afterok:12345",
			want:  "afterok:12345",
		},
		{
			name:  "afterok with multiple jobs",
			input: "afterok:12345:12346",
			want:  "afterok:12345:12346",
		},
		{
			name:  "with depend= prefix",
			input: "depend=afterok:12345",
			want:  "afterok:12345",
		},
		{
			name:  "afterany",
			input: "afterany:12345",
			want:  "afterany:12345",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsePBSDependency(tt.input)
			if got != tt.want {
				t.Errorf("parsePBSDependency(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParsePBSEdgeCases(t *testing.T) {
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
#PBS -N test
#PBS -l walltime=invalid-time
#PBS -l nodes=notanumber
echo "test"
`,
			wantErr: false, // Should parse what it can
		},
		{
			name: "mixed spacing",
			script: `#!/bin/bash
#PBS   -N    test-job
#PBS -l   select=2:ncpus=16
#PBS    -l    walltime=01:00:00
echo "test"
`,
			wantErr: false,
		},
		{
			name: "both select and nodes",
			script: `#!/bin/bash
#PBS -N mixed-syntax
#PBS -l select=2:ncpus=16
#PBS -l nodes=4:ppn=8
echo "test"
`,
			wantErr: false, // Last one wins
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "pbs-edge-*.sh")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if _, err := tmpFile.WriteString(tt.script); err != nil {
				t.Fatalf("Failed to write script: %v", err)
			}
			tmpFile.Close()

			_, err = ParsePBS(tmpFile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("ParsePBS() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestParsePBSNonExistentFile(t *testing.T) {
	_, err := ParsePBS("/nonexistent/file.sh")
	if err == nil {
		t.Error("ParsePBS() with nonexistent file should return error")
	}
}

func TestParsePBSWithProjectAndAccount(t *testing.T) {
	script := `#!/bin/bash
#PBS -N test-job
#PBS -A account-name
#PBS -P project-name
echo "test"
`
	tmpFile, err := os.CreateTemp("", "pbs-project-*.sh")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(script); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}
	tmpFile.Close()

	result, err := ParsePBS(tmpFile.Name())
	if err != nil {
		t.Fatalf("ParsePBS() error = %v", err)
	}

	// -P should overwrite -A (last one wins in current implementation)
	if result.Spec.Account != "project-name" {
		t.Errorf("Account = %v, want project-name (from -P)", result.Spec.Account)
	}
}

func TestPBSJobNameGeneration(t *testing.T) {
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
