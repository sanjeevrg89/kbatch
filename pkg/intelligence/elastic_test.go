package intelligence

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestElastic_SingleNode_Disabled(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		Script:      "torchrun --nproc_per_node=4 train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypePyTorch)

	if cfg.Enabled {
		t.Error("elastic training should be disabled for single-node jobs")
	}
	if len(cfg.EnvVars) != 0 {
		t.Errorf("expected no env vars for disabled config, got %d", len(cfg.EnvVars))
	}
}

func TestElastic_MultiNode_PyTorch(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		Script:      "torchrun --nnodes=4 --nproc_per_node=8 train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypePyTorch)

	if !cfg.Enabled {
		t.Fatal("elastic training should be enabled for multi-node PyTorch")
	}
	if cfg.Framework != "torchrun" {
		t.Errorf("expected framework torchrun, got %s", cfg.Framework)
	}
	if cfg.RendezvousBackend != "c10d" {
		t.Errorf("expected rendezvous c10d, got %s", cfg.RendezvousBackend)
	}
	if cfg.MinWorkers != 2 {
		t.Errorf("expected MinWorkers=2 (4/2), got %d", cfg.MinWorkers)
	}
	if cfg.MaxWorkers != 8 {
		t.Errorf("expected MaxWorkers=8 (4*2), got %d", cfg.MaxWorkers)
	}
}

func TestElastic_MultiNode_Horovod(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 4,
		Script:      "horovodrun -np 16 python train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypeMPI)

	if !cfg.Enabled {
		t.Fatal("elastic training should be enabled for multi-node Horovod")
	}
	if cfg.Framework != "horovod" {
		t.Errorf("expected framework horovod, got %s", cfg.Framework)
	}
	if cfg.EnvVars["HOROVOD_ELASTIC"] != "1" {
		t.Errorf("expected HOROVOD_ELASTIC=1, got %s", cfg.EnvVars["HOROVOD_ELASTIC"])
	}
	if cfg.EnvVars["HOROVOD_MIN_NP"] != "2" {
		t.Errorf("expected HOROVOD_MIN_NP=2, got %s", cfg.EnvVars["HOROVOD_MIN_NP"])
	}
	if cfg.EnvVars["HOROVOD_MAX_NP"] != "8" {
		t.Errorf("expected HOROVOD_MAX_NP=8, got %s", cfg.EnvVars["HOROVOD_MAX_NP"])
	}
	// Horovod should not have torchrun env vars.
	if _, ok := cfg.EnvVars["TORCH_ELASTIC_MIN_WORKERS"]; ok {
		t.Error("Horovod config should not contain TORCH_ELASTIC env vars")
	}
}

func TestElastic_MultiNode_Ray(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       3,
		GPUsPerNode: 8,
		Script:      "ray start --head && python ray_train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypeRay)

	if !cfg.Enabled {
		t.Fatal("elastic training should be enabled for multi-node Ray")
	}
	if cfg.Framework != "ray" {
		t.Errorf("expected framework ray, got %s", cfg.Framework)
	}
	// Ray manages its own elasticity; no framework env vars should be set.
	if len(cfg.EnvVars) != 0 {
		t.Errorf("Ray should have no injected env vars, got %d", len(cfg.EnvVars))
	}
	if cfg.RendezvousBackend != "" {
		t.Errorf("Ray should have empty rendezvous backend, got %s", cfg.RendezvousBackend)
	}
}

func TestElastic_SpotInstance_MinWorkersOne(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		Partition:   "spot-gpu",
		Script:      "torchrun --nnodes=4 train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypePyTorch)

	if !cfg.Enabled {
		t.Fatal("elastic training should be enabled")
	}
	if cfg.MinWorkers != 1 {
		t.Errorf("expected MinWorkers=1 for spot instances, got %d", cfg.MinWorkers)
	}
	if cfg.MaxWorkers != 8 {
		t.Errorf("expected MaxWorkers=8, got %d", cfg.MaxWorkers)
	}
	// Check that the spot recommendation is present.
	foundSpot := false
	for _, r := range cfg.Recommendations {
		if contains(r, "spot resilience") {
			foundSpot = true
			break
		}
	}
	if !foundSpot {
		t.Error("expected spot resilience recommendation")
	}
}

func TestElastic_LargeCluster(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       32,
		GPUsPerNode: 8,
		Script:      "torchrun --nnodes=32 --nproc_per_node=8 train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypePyTorch)

	if !cfg.Enabled {
		t.Fatal("elastic training should be enabled for large cluster")
	}
	if cfg.MinWorkers != 16 {
		t.Errorf("expected MinWorkers=16 (32/2), got %d", cfg.MinWorkers)
	}
	if cfg.MaxWorkers != 64 {
		t.Errorf("expected MaxWorkers=64 (32*2), got %d", cfg.MaxWorkers)
	}
	if cfg.EnvVars["TORCH_ELASTIC_MAX_RESTARTS"] != "3" {
		t.Errorf("expected TORCH_ELASTIC_MAX_RESTARTS=3, got %s", cfg.EnvVars["TORCH_ELASTIC_MAX_RESTARTS"])
	}
}

func TestElastic_NonTrainingWorkload_Disabled(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 4,
		Script:      "python serve_model.py --port 8080",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypevLLM)

	if cfg.Enabled {
		t.Error("elastic training should be disabled for inference workloads")
	}
	if len(cfg.Recommendations) != 0 {
		t.Errorf("expected no recommendations for disabled config, got %d", len(cfg.Recommendations))
	}
}

func TestElastic_EnvVarCorrectness(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       8,
		GPUsPerNode: 4,
		Script:      "torchrun --nnodes=8 --rdzv_backend=etcd train.py",
	}

	cfg := RecommendElastic(spec, slurm.WorkloadTypePyTorch)

	if !cfg.Enabled {
		t.Fatal("elastic training should be enabled")
	}

	// Verify all expected torchrun env vars are present and correct.
	expected := map[string]string{
		"TORCH_ELASTIC_MIN_WORKERS":          "4",
		"TORCH_ELASTIC_MAX_WORKERS":          "16",
		"TORCH_ELASTIC_RENDEZVOUS_BACKEND":   "etcd",
		"TORCH_ELASTIC_MAX_RESTARTS":         "3",
		"TORCHELASTIC_ERROR_FILE":            "/tmp/torch_elastic_error.json",
	}

	for key, want := range expected {
		got, ok := cfg.EnvVars[key]
		if !ok {
			t.Errorf("missing env var %s", key)
			continue
		}
		if got != want {
			t.Errorf("env var %s: expected %q, got %q", key, want, got)
		}
	}

	// Ensure no unexpected env vars leaked in.
	if len(cfg.EnvVars) != len(expected) {
		t.Errorf("expected exactly %d env vars, got %d", len(expected), len(cfg.EnvVars))
	}

	// Verify etcd rendezvous was detected from script.
	if cfg.RendezvousBackend != "etcd" {
		t.Errorf("expected etcd rendezvous backend, got %s", cfg.RendezvousBackend)
	}
}

