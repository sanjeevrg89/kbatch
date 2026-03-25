package intelligence

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestGenerateProfilingConfig_PyTorch(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       2,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:4",
	}

	cfg := GenerateProfilingConfig(spec, slurm.WorkloadTypePyTorch)

	if !cfg.Enabled {
		t.Error("expected profiling to be enabled")
	}
	if cfg.Framework != "pytorch" {
		t.Errorf("expected framework pytorch, got %s", cfg.Framework)
	}
	if cfg.ProfileSteps != 20 {
		t.Errorf("expected 20 profile steps, got %d", cfg.ProfileSteps)
	}
	if cfg.WarmupSteps != 5 {
		t.Errorf("expected 5 warmup steps, got %d", cfg.WarmupSteps)
	}
	if !cfg.WithStack {
		t.Error("expected stack traces enabled for PyTorch")
	}
	if len(cfg.Activities) != 2 {
		t.Errorf("expected 2 activities (cpu, cuda), got %d", len(cfg.Activities))
	}
	if cfg.SetupCode == "" {
		t.Error("expected non-empty setup code for PyTorch")
	}
}

func TestGenerateProfilingConfig_TensorFlow(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		GRES:        "gpu:a100:8",
	}

	cfg := GenerateProfilingConfig(spec, slurm.WorkloadTypeTensorFlow)

	if cfg.Framework != "tensorflow" {
		t.Errorf("expected framework tensorflow, got %s", cfg.Framework)
	}
	if cfg.WithStack {
		t.Error("expected stack traces disabled for TensorFlow")
	}
	if cfg.SetupCode == "" {
		t.Error("expected non-empty setup code for TensorFlow")
	}
}

func TestGenerateProfilingConfig_JAX(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:h100:4",
	}

	cfg := GenerateProfilingConfig(spec, slurm.WorkloadTypeJAX)

	if cfg.Framework != "jax" {
		t.Errorf("expected framework jax, got %s", cfg.Framework)
	}
	if cfg.SetupCode == "" {
		t.Error("expected non-empty setup code for JAX")
	}
}

func TestGenerateProfilingConfig_EnvVars(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 1,
		CPUsPerTask: 4,
		GRES:        "gpu:a100:1",
	}

	cfg := GenerateProfilingConfig(spec, slurm.WorkloadTypePyTorch)

	if cfg.EnvVars["TAKSHA_PROFILE_ENABLED"] != "1" {
		t.Errorf("expected TAKSHA_PROFILE_ENABLED=1, got %s", cfg.EnvVars["TAKSHA_PROFILE_ENABLED"])
	}
	if cfg.EnvVars["TAKSHA_PROFILE_STEPS"] != "20" {
		t.Errorf("expected TAKSHA_PROFILE_STEPS=20, got %s", cfg.EnvVars["TAKSHA_PROFILE_STEPS"])
	}
	if cfg.EnvVars["TAKSHA_PROFILE_OUTPUT"] != "/profiling" {
		t.Errorf("expected TAKSHA_PROFILE_OUTPUT=/profiling, got %s", cfg.EnvVars["TAKSHA_PROFILE_OUTPUT"])
	}
	if cfg.OutputDir != "/profiling" {
		t.Errorf("expected output dir /profiling, got %s", cfg.OutputDir)
	}
}

func TestAnalyzeProfile_DataloaderBottleneck(t *testing.T) {
	analysis := AnalyzeProfile(85, 10, 35, 40)

	if analysis.Bottleneck != "dataloader" {
		t.Errorf("expected dataloader bottleneck, got %s", analysis.Bottleneck)
	}
	if len(analysis.Recommendations) != 4 {
		t.Errorf("expected 4 dataloader recommendations, got %d", len(analysis.Recommendations))
	}
	for _, r := range analysis.Recommendations {
		if r.Category != "data" {
			t.Errorf("expected all recommendations in data category, got %s", r.Category)
		}
	}
}

func TestAnalyzeProfile_CommunicationBottleneck(t *testing.T) {
	analysis := AnalyzeProfile(70, 45, 10, 50)

	if analysis.Bottleneck != "communication" {
		t.Errorf("expected communication bottleneck, got %s", analysis.Bottleneck)
	}
	if len(analysis.Recommendations) != 4 {
		t.Errorf("expected 4 communication recommendations, got %d", len(analysis.Recommendations))
	}
	for _, r := range analysis.Recommendations {
		if r.Category != "network" {
			t.Errorf("expected all recommendations in network category, got %s", r.Category)
		}
	}
}

func TestAnalyzeProfile_ComputeBottleneck(t *testing.T) {
	analysis := AnalyzeProfile(40, 10, 5, 30)

	if analysis.Bottleneck != "compute" {
		t.Errorf("expected compute bottleneck, got %s", analysis.Bottleneck)
	}
	if len(analysis.Recommendations) != 4 {
		t.Errorf("expected 4 compute recommendations, got %d", len(analysis.Recommendations))
	}
}

func TestAnalyzeProfile_MemoryBottleneck(t *testing.T) {
	analysis := AnalyzeProfile(80, 10, 5, 95)

	if analysis.Bottleneck != "memory" {
		t.Errorf("expected memory bottleneck, got %s", analysis.Bottleneck)
	}
	if len(analysis.Recommendations) != 4 {
		t.Errorf("expected 4 memory recommendations, got %d", len(analysis.Recommendations))
	}
}

func TestAnalyzeProfile_Balanced(t *testing.T) {
	analysis := AnalyzeProfile(75, 20, 15, 60)

	if analysis.Bottleneck != "balanced" {
		t.Errorf("expected balanced classification, got %s", analysis.Bottleneck)
	}
	if len(analysis.Recommendations) != 1 {
		t.Errorf("expected 1 balanced recommendation, got %d", len(analysis.Recommendations))
	}
	if analysis.Recommendations[0].EnvVar != "TAKSHA_TORCH_COMPILE" {
		t.Errorf("expected torch.compile recommendation, got env var %s", analysis.Recommendations[0].EnvVar)
	}
}

func TestAnalyzeProfile_RecommendationEnvVars(t *testing.T) {
	analysis := AnalyzeProfile(85, 10, 35, 40)

	for _, r := range analysis.Recommendations {
		if r.EnvVar == "" {
			t.Errorf("recommendation %q missing env var", r.Fix)
		}
		if r.Value == "" {
			t.Errorf("recommendation %q missing value", r.Fix)
		}
		if r.Impact == "" {
			t.Errorf("recommendation %q missing impact", r.Fix)
		}
	}
}
