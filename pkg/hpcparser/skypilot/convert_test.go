package skypilot

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvert_BasicJobSpec(t *testing.T) {
	spec := &ir.JobSpec{
		JobName:           "my-training-job",
		SourceScheduler:   "slurm",
		DetectedScheduler: "slurm",
		Resources: ir.Resources{
			NodeCount: 1,
			CpuCount:  4,
			GpuCount:  2,
			Memory:    "16G",
			Walltime:  2 * time.Hour,
		},
		Environment: map[string]string{
			"CUDA_VISIBLE_DEVICES": "0,1",
			"BATCH_SIZE":           "64",
		},
		ScriptBody: "python train.py --epochs 100",
		Directives: []ir.Directive{
			{Key: "job-name", Value: "my-training-job", Raw: "#SBATCH --job-name=my-training-job", Explicit: true},
			{Key: "cpus", Value: "4", Raw: "#SBATCH --cpus-per-task=4", Explicit: true},
			{Key: "mem", Value: "16G", Raw: "#SBATCH --mem=16G", Explicit: true},
			{Key: "gres", Value: "gpu:2", Raw: "#SBATCH --gres=gpu:2", Explicit: true},
			{Key: "time", Value: "02:00:00", Raw: "#SBATCH --time=02:00:00", Explicit: true},
		},
	}

	task, warnings := Convert(spec, "job.sh", ConvertOptions{})

	require.NotNil(t, task)
	assert.Equal(t, "my-training-job", task.Name)
	assert.Equal(t, "4+", task.Resources.Cpus)
	assert.Equal(t, "16GB", task.Resources.Memory)
	assert.Equal(t, "GPU:2", task.Resources.Accelerators)
	assert.NotNil(t, task.Autostop)
	assert.Equal(t, 120, task.Autostop.IdleMinutes)
	assert.True(t, task.Autostop.Down)
	assert.Equal(t, 0, task.NumNodes) // single node, no num_nodes
	assert.Equal(t, "python train.py --epochs 100", task.Run)
	assert.Equal(t, "0,1", task.Envs["CUDA_VISIBLE_DEVICES"])
	assert.Equal(t, "64", task.Envs["BATCH_SIZE"])

	// Check provenance
	assert.Equal(t, "slurm", task.Provenance["scheduler"])
	assert.Equal(t, "#SBATCH --job-name=my-training-job", task.Provenance["name"])
	assert.Equal(t, "#SBATCH --cpus-per-task=4", task.Provenance["cpus"])
	assert.Equal(t, "#SBATCH --mem=16G", task.Provenance["memory"])
	assert.Equal(t, "#SBATCH --gres=gpu:2", task.Provenance["accelerators"])
	assert.Equal(t, "#SBATCH --time=02:00:00", task.Provenance["walltime"])

	// No warnings expected for a clean job
	for _, w := range warnings {
		assert.NotEqual(t, "run", w.Field, "unexpected run warning")
		assert.NotEqual(t, "num_nodes", w.Field, "unexpected multi-node warning")
	}
}

func TestConvert_MultiNodeWarning(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "distributed-job",
		Resources: ir.Resources{
			NodeCount: 4,
			CpuCount:  8,
		},
		ScriptBody: "python distributed_train.py",
	}

	task, warnings := Convert(spec, "dist.sh", ConvertOptions{})

	assert.Equal(t, 4, task.NumNodes)

	// Should warn about multi-node coordination
	found := false
	for _, w := range warnings {
		if w.Field == "num_nodes" {
			found = true
			assert.Contains(t, w.Message, "distributed coordination")
			assert.Contains(t, w.Message, "4 nodes")
		}
	}
	assert.True(t, found, "expected multi-node warning")
}

func TestConvert_MultiNodeWithHPCCommandsNoCoordinationWarning(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "distributed-hpc",
		Resources: ir.Resources{
			NodeCount: 4,
			CpuCount:  8,
		},
		ScriptBody: "srun --ntasks=4 python train.py",
	}

	task, warnings := Convert(spec, "dist.sh", ConvertOptions{})

	assert.Equal(t, 4, task.NumNodes)
	assert.Contains(t, task.Run, "torchrun")

	// Should NOT have multi-node coordination warning since HPC commands were translated
	for _, w := range warnings {
		if w.Field == "num_nodes" {
			t.Error("should not have multi-node coordination warning when HPC commands were translated")
		}
	}
}

func TestConvert_HPCCommandsTranslated(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "hpc-job",
		Resources: ir.Resources{
			CpuCount: 4,
		},
		ScriptBody: `module load cuda/11.8
srun --ntasks=4 python train.py
module purge`,
	}

	task, warnings := Convert(spec, "hpc.sh", ConvertOptions{})

	// Script should be translated: module commands removed, srun replaced with torchrun
	assert.Contains(t, task.Run, "torchrun")
	assert.Contains(t, task.Run, "[hpcparser] Removed")
	assert.Contains(t, task.Run, "[hpcparser] Translated from")
	// Original srun should not appear as an executable line (only in comments)
	for _, line := range strings.Split(task.Run, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		assert.NotContains(t, trimmed, "srun", "srun should be translated, not left as executable")
		assert.NotContains(t, trimmed, "module load", "module load should be removed")
	}

	// Should have translation warnings from TranslateHPCCommands
	foundSrun := false
	foundModule := false
	for _, w := range warnings {
		if w.Field == "run" {
			if strings.Contains(w.Message, "srun") {
				foundSrun = true
			}
			if strings.Contains(w.Message, "module") {
				foundModule = true
			}
		}
	}
	assert.True(t, foundSrun, "expected srun translation warning")
	assert.True(t, foundModule, "expected module removal warning")
}

func TestConvert_ArrayJobWarning(t *testing.T) {
	spec := &ir.JobSpec{
		JobName:    "array-job",
		ArrayIndex: "1-100:2",
		Resources: ir.Resources{
			CpuCount: 1,
		},
	}

	_, warnings := Convert(spec, "array.sh", ConvertOptions{})

	found := false
	for _, w := range warnings {
		if w.Field == "array" {
			found = true
			assert.Contains(t, w.Message, "1-100:2")
		}
	}
	assert.True(t, found, "expected array job warning")
}

func TestConvert_EmptySpec(t *testing.T) {
	spec := &ir.JobSpec{}

	task, _ := Convert(spec, "empty.sh", ConvertOptions{})

	assert.Empty(t, task.Name)
	assert.Empty(t, task.Resources.Cpus)
	assert.Empty(t, task.Resources.Memory)
	assert.Nil(t, task.Autostop)
	assert.Equal(t, 0, task.NumNodes)
	assert.Empty(t, task.Run)
	assert.Nil(t, task.Envs)
}

func TestConvert_DetectedSchedulerFallback(t *testing.T) {
	spec := &ir.JobSpec{
		DetectedScheduler: "pbs",
		Resources: ir.Resources{
			CpuCount: 2,
		},
	}

	task, _ := Convert(spec, "pbs.sh", ConvertOptions{})

	assert.Equal(t, "pbs", task.Provenance["scheduler"])
}

func TestConvert_NoEnvironment(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "simple",
		Resources: ir.Resources{
			CpuCount: 1,
		},
	}

	task, _ := Convert(spec, "simple.sh", ConvertOptions{})

	assert.Nil(t, task.Envs)
}

func TestSanitizeClusterName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "already valid",
			input:    "my-job",
			expected: "my-job",
		},
		{
			name:     "uppercase to lowercase",
			input:    "MY-TRAINING-JOB",
			expected: "my-training-job",
		},
		{
			name:     "spaces to hyphens",
			input:    "my training job",
			expected: "my-training-job",
		},
		{
			name:     "underscores to hyphens",
			input:    "my_training_job",
			expected: "my-training-job",
		},
		{
			name:     "special characters",
			input:    "job@v2.0!test",
			expected: "job-v2-0-test",
		},
		{
			name:     "multiple consecutive special chars",
			input:    "job---name___here",
			expected: "job-name-here",
		},
		{
			name:     "leading/trailing special chars",
			input:    "---my-job---",
			expected: "my-job",
		},
		{
			name:     "empty string fallback",
			input:    "",
			expected: "hpcparser-job",
		},
		{
			name:     "all special chars fallback",
			input:    "!!!@@@",
			expected: "hpcparser-job",
		},
		{
			name:     "truncate long name",
			input:    "this-is-a-very-long-job-name-that-exceeds-the-forty-character-limit",
			expected: "this-is-a-very-long-job-name-that-exceed",
		},
		{
			name:     "truncate removes trailing hyphen",
			input:    "this-is-a-very-long-job-name-that-exceed-s-more",
			expected: "this-is-a-very-long-job-name-that-exceed",
		},
		{
			name:     "numeric only",
			input:    "12345",
			expected: "12345",
		},
		{
			name:     "mixed case with numbers",
			input:    "GPU_Job_V2",
			expected: "gpu-job-v2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SanitizeClusterName(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestConvert_ConstraintsWarning(t *testing.T) {
	spec := &ir.JobSpec{
		JobName:     "constrained-job",
		Constraints: "gpu-v100",
		Resources: ir.Resources{
			CpuCount: 4,
		},
	}

	_, warnings := Convert(spec, "job.sh", ConvertOptions{})

	found := false
	for _, w := range warnings {
		if w.Field == "constraints" {
			found = true
			assert.Contains(t, w.Message, "gpu-v100")
		}
	}
	assert.True(t, found, "expected constraints warning from MapResources")
}

func TestConvert_ProvenanceMapFromDirectives(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "prov-test",
		Resources: ir.Resources{
			NodeCount: 2,
			CpuCount:  8,
			Memory:    "32G",
			Walltime:  1 * time.Hour,
		},
		Directives: []ir.Directive{
			{Key: "job-name", Value: "prov-test", Raw: "#SBATCH -J prov-test", Explicit: true},
			{Key: "nodes", Value: "2", Raw: "#SBATCH -N 2", Explicit: true},
			{Key: "ntasks", Value: "8", Raw: "#SBATCH --ntasks=8", Explicit: true},
			{Key: "memory", Value: "32G", Raw: "#SBATCH --mem=32G", Explicit: true},
			{Key: "time", Value: "01:00:00", Raw: "#SBATCH --time=01:00:00", Explicit: true},
		},
	}

	task, _ := Convert(spec, "prov.sh", ConvertOptions{})

	assert.Equal(t, "#SBATCH -J prov-test", task.Provenance["name"])
	assert.Equal(t, "#SBATCH -N 2", task.Provenance["num_nodes"])
	assert.Equal(t, "#SBATCH --ntasks=8", task.Provenance["cpus"])
	assert.Equal(t, "#SBATCH --mem=32G", task.Provenance["memory"])
	assert.Equal(t, "#SBATCH --time=01:00:00", task.Provenance["walltime"])
}

func TestConvert_NonExplicitDirectivesIgnored(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "defaults",
		Resources: ir.Resources{
			CpuCount: 1,
		},
		Directives: []ir.Directive{
			{Key: "cpus", Value: "1", Raw: "#SBATCH --cpus-per-task=1", Explicit: false},
		},
	}

	task, _ := Convert(spec, "defaults.sh", ConvertOptions{})

	// Non-explicit directives should not appear in provenance
	_, hasCpus := task.Provenance["cpus"]
	assert.False(t, hasCpus, "non-explicit directive should not be in provenance")
}

func TestConvertWithInfra(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "infra-test",
		Resources: ir.Resources{
			CpuCount: 4,
		},
		ScriptBody: "echo hello",
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{Infra: "aws/us-west-2"})

	assert.Equal(t, "aws/us-west-2", task.Infra)
}

func TestConvertWithEmptyInfra(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "no-infra",
		Resources: ir.Resources{
			CpuCount: 2,
		},
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{})

	assert.Empty(t, task.Infra)
}

func TestConvertKubernetesPathWarning(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "k8s-job",
		Resources: ir.Resources{
			CpuCount: 4,
		},
		ScriptBody: "python /scratch/user/data/train.py",
	}

	_, warnings := Convert(spec, "job.sh", ConvertOptions{Infra: "kubernetes"})

	found := false
	for _, w := range warnings {
		if w.Field == "infra" {
			found = true
			assert.Contains(t, w.Message, "absolute paths")
			assert.Contains(t, w.Message, "Kubernetes")
		}
	}
	assert.True(t, found, "expected K8s absolute path warning")
}

func TestConvertKubernetesNoWarningForRelativePaths(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "k8s-relative",
		Resources: ir.Resources{
			CpuCount: 2,
		},
		ScriptBody: "python train.py --config config.yaml",
	}

	_, warnings := Convert(spec, "job.sh", ConvertOptions{Infra: "kubernetes"})

	for _, w := range warnings {
		if w.Field == "infra" {
			t.Errorf("unexpected K8s path warning: %s", w.Message)
		}
	}
}

func TestConvertGPUTypeFlowsToAccelerators(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "gpu-job",
		Resources: ir.Resources{
			GpuCount: 2,
			GpuType:  "a100",
			CpuCount: 4,
		},
		Directives: []ir.Directive{
			{Key: "gres", Value: "gpu:a100:2", Raw: "#SBATCH --gres=gpu:a100:2", Explicit: true},
		},
	}

	task, _ := Convert(spec, "gpu.sh", ConvertOptions{})

	assert.Equal(t, "A100:2", task.Resources.Accelerators)
}

func TestConvertWithSpotOption(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "spot-job",
		Resources: ir.Resources{
			CpuCount: 4,
		},
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{Spot: true})

	assert.True(t, task.Resources.UseSpot)
	assert.Equal(t, "FAILOVER", task.Resources.JobRecovery)
}

func TestConvertWithoutSpotOption(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "no-spot",
		Resources: ir.Resources{
			CpuCount: 2,
		},
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{})

	assert.False(t, task.Resources.UseSpot)
	assert.Empty(t, task.Resources.JobRecovery)
}

func TestConvertWithMaxCost(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "cost-job",
		Resources: ir.Resources{
			CpuCount: 4,
		},
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{MaxCost: 3.50})

	assert.Equal(t, 3.50, task.MaxCost)
}

func TestConvertWithZeroMaxCost(t *testing.T) {
	spec := &ir.JobSpec{
		JobName: "no-cost",
		Resources: ir.Resources{
			CpuCount: 2,
		},
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{MaxCost: 0})

	assert.Equal(t, 0.0, task.MaxCost)
}

func TestConvert_DistributedTranslation(t *testing.T) {
	// Multi-node job with srun should be translated to torchrun
	spec := &ir.JobSpec{
		JobName: "distributed-train",
		Resources: ir.Resources{
			NodeCount: 2,
			CpuCount:  8,
			GpuCount:  4,
		},
		ScriptBody: "srun python train.py --distributed",
	}

	task, warnings := Convert(spec, "dist.sh", ConvertOptions{})

	// srun should be translated to torchrun
	assert.Contains(t, task.Run, "torchrun")
	assert.NotContains(t, task.Run, "\nsrun ") // srun should not appear as executable line

	// Should have translation warning about srun
	foundSrun := false
	for _, w := range warnings {
		if w.Field == "run" && strings.Contains(w.Message, "srun") {
			foundSrun = true
		}
	}
	assert.True(t, foundSrun, "expected srun translation warning")
}

func TestConvert_SingleNodeNoTranslation(t *testing.T) {
	// Single-node job with no HPC commands should pass script through unchanged
	scriptBody := "python train.py --epochs 50 --lr 0.001"
	spec := &ir.JobSpec{
		JobName: "single-node",
		Resources: ir.Resources{
			NodeCount: 1,
			CpuCount:  4,
		},
		ScriptBody: scriptBody,
	}

	task, warnings := Convert(spec, "single.sh", ConvertOptions{})

	assert.Equal(t, scriptBody, task.Run)

	// No run or num_nodes warnings expected
	for _, w := range warnings {
		if w.Field == "run" {
			t.Errorf("unexpected run warning: %s", w.Message)
		}
		if w.Field == "num_nodes" {
			t.Errorf("unexpected num_nodes warning: %s", w.Message)
		}
	}
}

func TestConvert_ConvertOptionsInfra(t *testing.T) {
	// Verify ConvertOptions.Infra flows through correctly (backward compat)
	spec := &ir.JobSpec{
		JobName: "opts-infra-test",
		Resources: ir.Resources{
			CpuCount: 2,
		},
		ScriptBody: "echo hello",
	}

	task, _ := Convert(spec, "job.sh", ConvertOptions{Infra: "aws"})

	assert.Equal(t, "aws", task.Infra)
}

func TestConvert_SpotWithDistributed(t *testing.T) {
	// Spot + distributed: both features should work together
	spec := &ir.JobSpec{
		JobName: "spot-distributed",
		Resources: ir.Resources{
			NodeCount: 2,
			CpuCount:  8,
			GpuCount:  4,
		},
		ScriptBody: "srun python train.py",
	}

	task, warnings := Convert(spec, "job.sh", ConvertOptions{Spot: true, MaxCost: 2.50})

	// Spot fields
	assert.True(t, task.Resources.UseSpot)
	assert.Equal(t, "FAILOVER", task.Resources.JobRecovery)
	assert.Equal(t, 2.50, task.MaxCost)

	// Distributed translation
	assert.Contains(t, task.Run, "torchrun")

	// Should have translation warning
	foundSrun := false
	for _, w := range warnings {
		if w.Field == "run" && strings.Contains(w.Message, "srun") {
			foundSrun = true
		}
	}
	assert.True(t, foundSrun, "expected srun translation warning")
}
