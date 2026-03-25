package intelligence

import (
	"fmt"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// ElasticConfig holds auto-configured elastic training settings for
// multi-node distributed training jobs. It detects the ML framework in use
// and generates the appropriate environment variables and scaling bounds.
type ElasticConfig struct {
	Enabled           bool
	MinWorkers        int
	MaxWorkers        int
	Framework         string // "torchrun", "horovod", "ray"
	RendezvousBackend string // "c10d", "etcd"
	EnvVars           map[string]string
	Recommendations   []string
}

// supportedElasticWorkloads returns true for workload types that support
// elastic training configuration.
func supportedElasticWorkloads(wt slurm.WorkloadType) bool {
	switch wt {
	case slurm.WorkloadTypePyTorch, slurm.WorkloadTypeMPI,
		slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		return true
	default:
		return false
	}
}

// RecommendElastic analyzes a parsed Slurm job spec and its detected workload
// type, returning an ElasticConfig with scaling bounds, framework-specific
// environment variables, and actionable recommendations.
//
// Elastic training is only enabled for multi-node jobs (nodes > 1) using a
// supported framework (PyTorch, Horovod via MPI, Ray).
func RecommendElastic(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *ElasticConfig {
	cfg := &ElasticConfig{
		EnvVars: make(map[string]string),
	}

	// Elastic training requires multi-node and a supported framework.
	if spec.Nodes <= 1 || !supportedElasticWorkloads(workloadType) {
		return cfg
	}

	cfg.Enabled = true

	// Determine min/max worker bounds.
	cfg.MinWorkers = max(1, spec.Nodes/2)
	cfg.MaxWorkers = spec.Nodes * 2

	// Spot instances allow degraded single-worker operation.
	isSpot := detectSpot(spec)
	if isSpot {
		cfg.MinWorkers = 1
	}

	// Detect framework from script content.
	cfg.Framework = detectFramework(spec.Script, workloadType)

	// Determine rendezvous backend.
	cfg.RendezvousBackend = detectRendezvous(spec.Script, cfg.Framework)

	// Populate framework-specific environment variables.
	switch cfg.Framework {
	case "torchrun":
		cfg.EnvVars["TORCH_ELASTIC_MIN_WORKERS"] = fmt.Sprintf("%d", cfg.MinWorkers)
		cfg.EnvVars["TORCH_ELASTIC_MAX_WORKERS"] = fmt.Sprintf("%d", cfg.MaxWorkers)
		cfg.EnvVars["TORCH_ELASTIC_RENDEZVOUS_BACKEND"] = cfg.RendezvousBackend
		cfg.EnvVars["TORCH_ELASTIC_MAX_RESTARTS"] = "3"
		cfg.EnvVars["TORCHELASTIC_ERROR_FILE"] = "/tmp/torch_elastic_error.json"
	case "horovod":
		cfg.EnvVars["HOROVOD_ELASTIC"] = "1"
		cfg.EnvVars["HOROVOD_MIN_NP"] = fmt.Sprintf("%d", cfg.MinWorkers)
		cfg.EnvVars["HOROVOD_MAX_NP"] = fmt.Sprintf("%d", cfg.MaxWorkers)
	}
	// Ray handles its own elasticity; no env vars injected.

	// Build recommendations.
	if isSpot {
		cfg.Recommendations = append(cfg.Recommendations,
			fmt.Sprintf("Elastic training enabled -- workers can scale 1 to %d for spot resilience", cfg.MaxWorkers))
	} else {
		cfg.Recommendations = append(cfg.Recommendations,
			fmt.Sprintf("Elastic training allows dynamic scaling %d-%d workers", cfg.MinWorkers, cfg.MaxWorkers))
	}

	switch cfg.Framework {
	case "torchrun":
		cfg.Recommendations = append(cfg.Recommendations,
			"Ensure training code handles worker join/leave (torch.distributed.elastic)")
	case "horovod":
		cfg.Recommendations = append(cfg.Recommendations,
			"Ensure training code uses Horovod Elastic callbacks for worker changes")
	case "ray":
		cfg.Recommendations = append(cfg.Recommendations,
			"Ray handles elastic scaling natively; verify fault tolerance in Ray Train config")
	}

	return cfg
}

// detectSpot returns true if the job appears to target preemptible/spot nodes.
func detectSpot(spec *slurm.JobSpec) bool {
	// Check partition name.
	p := strings.ToLower(spec.Partition)
	if strings.Contains(p, "spot") || strings.Contains(p, "preempt") {
		return true
	}
	// Check QOS.
	q := strings.ToLower(spec.QOS)
	if strings.Contains(q, "spot") || strings.Contains(q, "preempt") {
		return true
	}
	// Check constraint field.
	c := strings.ToLower(spec.Constraint)
	if strings.Contains(c, "spot") {
		return true
	}
	return false
}

// detectFramework identifies the elastic training framework from the job
// script content and workload type.
func detectFramework(script string, wt slurm.WorkloadType) string {
	lower := strings.ToLower(script)

	// Check for explicit framework indicators in the script.
	if strings.Contains(lower, "horovodrun") || strings.Contains(lower, "horovod") {
		return "horovod"
	}
	if strings.Contains(lower, "ray") && (wt == slurm.WorkloadTypeRay || wt == slurm.WorkloadTypeRayTrain) {
		return "ray"
	}
	if strings.Contains(lower, "torchrun") || strings.Contains(lower, "torch.distributed") {
		return "torchrun"
	}

	// Fall back to workload type when script has no clear indicators.
	switch wt {
	case slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		return "ray"
	case slurm.WorkloadTypeMPI:
		return "horovod"
	default:
		// PyTorch and other ML training default to torchrun.
		return "torchrun"
	}
}

// detectRendezvous picks the rendezvous backend for the given framework.
func detectRendezvous(script string, framework string) string {
	if framework != "torchrun" {
		return ""
	}
	lower := strings.ToLower(script)
	if strings.Contains(lower, "etcd") {
		return "etcd"
	}
	return "c10d"
}

// max returns the larger of two ints.
// (Go 1.21+ has built-in max; kept here for compatibility.)
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
