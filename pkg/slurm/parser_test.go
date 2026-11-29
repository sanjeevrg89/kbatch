package slurm

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseSbatch_FullScript(t *testing.T) {
	script := `#!/bin/bash
#SBATCH --job-name=llama-70b
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=16
#SBATCH --ntasks-per-node=8
#SBATCH --mem=512G
#SBATCH --time=24:00:00
#SBATCH --partition=gpu
#SBATCH --account=ml-team
#SBATCH --qos=high
#SBATCH --output=logs/%j.out
#SBATCH --error=logs/%j.err
#SBATCH --chdir=/work/llama
#SBATCH --mail-user=ml@example.com
#SBATCH --mail-type=FAIL
#SBATCH --dependency=afterok:12345
#SBATCH --exclusive
#SBATCH --requeue
#SBATCH --constraint=h100
#SBATCH --array=1-10%2
#SBATCH --container=pytorch/pytorch:2.5.0

module load cuda/12.4
torchrun --nproc_per_node=8 train.py
`
	tmpFile := filepath.Join(t.TempDir(), "train.sbatch")
	if err := os.WriteFile(tmpFile, []byte(script), 0644); err != nil {
		t.Fatalf("write temp script: %v", err)
	}

	res, err := ParseSbatch(tmpFile)
	if err != nil {
		t.Fatalf("ParseSbatch failed: %v", err)
	}
	spec := res.Spec

	if spec.JobName != "llama-70b" {
		t.Errorf("JobName = %q, want llama-70b", spec.JobName)
	}
	if spec.Nodes != 4 || spec.GPUsPerNode != 8 || spec.TotalGPUs() != 32 {
		t.Errorf("Nodes=%d GPUsPerNode=%d TotalGPUs=%d", spec.Nodes, spec.GPUsPerNode, spec.TotalGPUs())
	}
	if spec.CPUsPerTask != 16 || spec.TotalCPUs() != 64 {
		t.Errorf("CPUsPerTask=%d TotalCPUs=%d", spec.CPUsPerTask, spec.TotalCPUs())
	}
	if spec.TasksPerNode != 8 {
		t.Errorf("TasksPerNode = %d, want 8", spec.TasksPerNode)
	}
	if spec.TimeLimit != 24*time.Hour {
		t.Errorf("TimeLimit = %v, want 24h", spec.TimeLimit)
	}
	if spec.Partition != "gpu" || spec.Account != "ml-team" || spec.QOS != "high" {
		t.Errorf("queue/account/qos mismatch: %q %q %q", spec.Partition, spec.Account, spec.QOS)
	}
	if !spec.Exclusive || !spec.Requeue || spec.Constraint != "h100" || spec.ArraySpec != "1-10%2" {
		t.Errorf("flags mismatch: excl=%v req=%v constraint=%q array=%q", spec.Exclusive, spec.Requeue, spec.Constraint, spec.ArraySpec)
	}
	if spec.Image != "pytorch/pytorch:2.5.0" {
		t.Errorf("Image = %q", spec.Image)
	}
	if len(spec.ModuleLoads) == 0 {
		t.Error("expected module load cuda/12.4 extracted")
	}
	if res.WorkloadType != WorkloadTypePyTorch {
		t.Errorf("WorkloadType = %v, want PyTorch", res.WorkloadType)
	}
}

func TestJobSpec_MemoryGB(t *testing.T) {
	tests := []struct {
		mem  string
		want int64
	}{
		{"", 0},
		{"64G", 64},
		{"512g", 512},
		{"16384M", 16},
		{"2T", 2048},
	}
	for _, tc := range tests {
		s := &JobSpec{Memory: tc.mem}
		if got := s.MemoryGB(); got != tc.want {
			t.Errorf("MemoryGB(%q) = %d, want %d", tc.mem, got, tc.want)
		}
	}
}

func TestWorkloadType_DetectAndMetadata(t *testing.T) {
	cases := []struct {
		script string
		want   WorkloadType
	}{
		{"torchrun --nproc_per_node=8 train.py", WorkloadTypePyTorch},
		{"import tensorflow as tf\ntf.distribute.MirroredStrategy()", WorkloadTypeTensorFlow},
		{"import jax\njax.pmap(step)", WorkloadTypeJAX},
		{"mpirun -np 64 ./a.out", WorkloadTypeMPI},
		{"ray start --head\npython tune.py", WorkloadTypeRay},
		{"spark-submit --master yarn etl.py", WorkloadTypeSpark},
		{"vllm serve meta-llama/Llama-3-8B", WorkloadTypevLLM},
		{"echo hello world", WorkloadTypeGenericBatch},
	}

	for _, tc := range cases {
		got := DetectWorkloadType(tc.script)
		if got != tc.want {
			t.Errorf("DetectWorkloadType(%q) = %v, want %v", tc.script, got, tc.want)
		}
		if got.String() == "" || got.Category() == "" {
			t.Errorf("empty String/Category for %v", got)
		}
	}

	for _, wt := range []WorkloadType{WorkloadTypeJobSet, WorkloadTypeLeaderWorkerSet, WorkloadTypeTrainJob} {
		if wt.String() == "Unknown" {
			t.Errorf("modern workload type %d returned Unknown", wt)
		}
	}
}
