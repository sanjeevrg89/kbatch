// Package scheduler - Scheduling Explainability
// Implements McCarthy's requirement for interpretable AI decisions
package scheduler

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// Explainer provides explanations for scheduling decisions
type Explainer struct {
	scheduler Scheduler
}

// NewExplainer creates a scheduling explainer
func NewExplainer(scheduler Scheduler) *Explainer {
	return &Explainer{scheduler: scheduler}
}

// SchedulingExplanation explains why a job was scheduled a certain way
type SchedulingExplanation struct {
	// Decision made
	JobID        string `json:"job_id"`
	Decision     string `json:"decision"`        // e.g., "Routed to Slurm backend"
	Backend      string `json:"backend"`         // slurm, kueue, volcano, native-k8s
	Timestamp    time.Time `json:"timestamp"`

	// Reasons (human-readable)
	Reasons      []string `json:"reasons"`

	// Decision factors with weights
	Factors      []DecisionFactor `json:"factors"`
	TotalScore   float64 `json:"total_score"`

	// Alternatives considered
	Alternatives []AlternativeOption `json:"alternatives"`

	// Job characteristics that influenced the decision
	Characteristics *JobCharacteristics `json:"characteristics"`
}

// DecisionFactor represents a factor that influenced the routing decision
type DecisionFactor struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Value       interface{} `json:"value"`       // The actual value
	Threshold   interface{} `json:"threshold,omitempty"`  // Threshold for comparison
	Weight      float64 `json:"weight"`        // 0.0 - 1.0
	Score       float64 `json:"score"`         // Contribution to total
	Matched     bool    `json:"matched"`       // Did this factor trigger
}

// AlternativeOption represents an alternative scheduling option that was considered
type AlternativeOption struct {
	Backend     string  `json:"backend"`
	Score       float64 `json:"score"`
	Reason      string  `json:"reason"`         // Why not chosen
	Viable      bool    `json:"viable"`         // Could this have worked
}

// JobCharacteristics describes the job properties used for routing
type JobCharacteristics struct {
	GPUCount         int           `json:"gpu_count"`
	GPUType          string        `json:"gpu_type,omitempty"`
	NodeCount        int           `json:"node_count"`
	NVLinkRequired   bool          `json:"nvlink_required"`
	EstimatedRuntime time.Duration `json:"estimated_runtime"`
	WorkloadType     string        `json:"workload_type"`   // training, inference, etl
	Framework        string        `json:"framework"`       // pytorch, tensorflow, ray
	GangScheduling   bool          `json:"gang_scheduling"`
	Preemptible      bool          `json:"preemptible"`
	Priority         int32         `json:"priority"`
}

// ExplainRouting explains why a job was routed to a specific backend
func (e *Explainer) ExplainRouting(ctx context.Context, jobID string, spec *JobCharacteristics) (*SchedulingExplanation, error) {
	explanation := &SchedulingExplanation{
		JobID:           jobID,
		Timestamp:       time.Now(),
		Characteristics: spec,
		Factors:         make([]DecisionFactor, 0),
		Alternatives:    make([]AlternativeOption, 0),
		Reasons:         make([]string, 0),
	}

	// Evaluate each backend
	backends := []string{"slurm", "volcano", "kueue", "native-k8s"}
	scores := make(map[string]float64)
	viability := make(map[string]bool)

	for _, backend := range backends {
		score, viable, factors := e.evaluateBackend(backend, spec)
		scores[backend] = score
		viability[backend] = viable

		if backend == "slurm" && viable {
			explanation.Factors = append(explanation.Factors, factors...)
		}
	}

	// Determine best backend
	bestBackend := ""
	bestScore := -1.0
	for backend, score := range scores {
		if viability[backend] && score > bestScore {
			bestScore = score
			bestBackend = backend
		}
	}

	if bestBackend == "" {
		bestBackend = "kueue" // Default fallback
	}

	explanation.Backend = bestBackend
	explanation.TotalScore = bestScore
	explanation.Decision = fmt.Sprintf("Routed to %s backend", bestBackend)

	// Generate human-readable reasons
	explanation.Reasons = e.generateReasons(bestBackend, spec)

	// Add alternatives
	for backend, score := range scores {
		if backend != bestBackend {
			reason := e.whyNotChosen(backend, bestBackend, spec)
			explanation.Alternatives = append(explanation.Alternatives, AlternativeOption{
				Backend: backend,
				Score:   score,
				Reason:  reason,
				Viable:  viability[backend],
			})
		}
	}

	// Sort alternatives by score descending
	sort.Slice(explanation.Alternatives, func(i, j int) bool {
		return explanation.Alternatives[i].Score > explanation.Alternatives[j].Score
	})

	return explanation, nil
}

func (e *Explainer) evaluateBackend(backend string, spec *JobCharacteristics) (float64, bool, []DecisionFactor) {
	var score float64
	var viable bool = true
	factors := make([]DecisionFactor, 0)

	switch backend {
	case "slurm":
		// Slurm is best for large-scale training
		score, viable, factors = e.evaluateSlurm(spec)
	case "volcano":
		// Volcano is best for gang scheduling on K8s
		score, viable, factors = e.evaluateVolcano(spec)
	case "kueue":
		// Kueue is best for batch training queues
		score, viable, factors = e.evaluateKueue(spec)
	case "native-k8s":
		// Native K8s is best for inference
		score, viable, factors = e.evaluateNativeK8s(spec)
	}

	return score, viable, factors
}

func (e *Explainer) evaluateSlurm(spec *JobCharacteristics) (float64, bool, []DecisionFactor) {
	score := 0.0
	viable := true
	factors := make([]DecisionFactor, 0)

	// GPU count factor (weight: 0.3)
	gpuFactor := DecisionFactor{
		Name:        "gpu_count",
		Description: "Number of GPUs requested",
		Value:       spec.GPUCount,
		Threshold:   256,
		Weight:      0.3,
	}
	if spec.GPUCount >= 256 {
		gpuFactor.Score = 0.3
		gpuFactor.Matched = true
		score += 0.3
	} else if spec.GPUCount >= 64 {
		gpuFactor.Score = 0.15
		gpuFactor.Matched = true
		score += 0.15
	}
	factors = append(factors, gpuFactor)

	// NVLink requirement (weight: 0.25)
	nvlinkFactor := DecisionFactor{
		Name:        "nvlink_required",
		Description: "NVLink topology requirement for efficient NCCL",
		Value:       spec.NVLinkRequired,
		Weight:      0.25,
	}
	if spec.NVLinkRequired {
		nvlinkFactor.Score = 0.25
		nvlinkFactor.Matched = true
		score += 0.25
	}
	factors = append(factors, nvlinkFactor)

	// Duration factor (weight: 0.2)
	durationFactor := DecisionFactor{
		Name:        "estimated_runtime",
		Description: "Expected job duration",
		Value:       spec.EstimatedRuntime.String(),
		Threshold:   "24h",
		Weight:      0.2,
	}
	if spec.EstimatedRuntime >= 24*time.Hour {
		durationFactor.Score = 0.2
		durationFactor.Matched = true
		score += 0.2
	} else if spec.EstimatedRuntime >= 8*time.Hour {
		durationFactor.Score = 0.1
		durationFactor.Matched = true
		score += 0.1
	}
	factors = append(factors, durationFactor)

	// Workload type (weight: 0.15)
	workloadFactor := DecisionFactor{
		Name:        "workload_type",
		Description: "Type of workload (training benefits from Slurm)",
		Value:       spec.WorkloadType,
		Weight:      0.15,
	}
	if spec.WorkloadType == "training" || spec.WorkloadType == "pretraining" {
		workloadFactor.Score = 0.15
		workloadFactor.Matched = true
		score += 0.15
	}
	factors = append(factors, workloadFactor)

	// Gang scheduling (weight: 0.1)
	gangFactor := DecisionFactor{
		Name:        "gang_scheduling",
		Description: "All pods must start together",
		Value:       spec.GangScheduling,
		Weight:      0.1,
	}
	if spec.GangScheduling {
		gangFactor.Score = 0.1
		gangFactor.Matched = true
		score += 0.1
	}
	factors = append(factors, gangFactor)

	return score, viable, factors
}

func (e *Explainer) evaluateVolcano(spec *JobCharacteristics) (float64, bool, []DecisionFactor) {
	score := 0.0
	viable := true
	factors := make([]DecisionFactor, 0)

	// Gang scheduling is Volcano's strength
	if spec.GangScheduling && spec.GPUCount >= 8 && spec.GPUCount < 256 {
		score = 0.7
	} else if spec.GangScheduling {
		score = 0.5
	}

	// Volcano struggles with very large jobs
	if spec.GPUCount >= 256 {
		viable = false
	}

	return score, viable, factors
}

func (e *Explainer) evaluateKueue(spec *JobCharacteristics) (float64, bool, []DecisionFactor) {
	score := 0.0
	viable := true
	factors := make([]DecisionFactor, 0)

	// Kueue is good for batch training queues
	if spec.WorkloadType == "training" && spec.GPUCount < 64 {
		score = 0.6
	} else if spec.GPUCount < 32 {
		score = 0.5
	}

	// Kueue handles preemptible workloads well
	if spec.Preemptible {
		score += 0.1
	}

	return score, viable, factors
}

func (e *Explainer) evaluateNativeK8s(spec *JobCharacteristics) (float64, bool, []DecisionFactor) {
	score := 0.0
	viable := true
	factors := make([]DecisionFactor, 0)

	// Native K8s is best for inference
	if spec.WorkloadType == "inference" || spec.WorkloadType == "serving" {
		score = 0.9
	}

	// Not suitable for large training
	if spec.GPUCount >= 64 || spec.GangScheduling {
		viable = false
	}

	return score, viable, factors
}

func (e *Explainer) generateReasons(backend string, spec *JobCharacteristics) []string {
	reasons := make([]string, 0)

	switch backend {
	case "slurm":
		if spec.GPUCount >= 256 {
			reasons = append(reasons, fmt.Sprintf("Job requests %d GPUs (threshold: 256 for Slurm routing)", spec.GPUCount))
		}
		if spec.NVLinkRequired {
			reasons = append(reasons, "NVLink topology required for efficient NCCL all-reduce")
		}
		if spec.EstimatedRuntime >= 24*time.Hour {
			reasons = append(reasons, fmt.Sprintf("Estimated duration %v exceeds 24h (benefits from Slurm checkpointing)", spec.EstimatedRuntime))
		}
		if spec.WorkloadType == "training" || spec.WorkloadType == "pretraining" {
			reasons = append(reasons, "Training workload benefits from Slurm's backfill scheduling")
		}

	case "volcano":
		if spec.GangScheduling {
			reasons = append(reasons, "Gang scheduling required - Volcano provides best K8s-native support")
		}
		reasons = append(reasons, fmt.Sprintf("Medium-scale job (%d GPUs) suitable for Volcano on Kubernetes", spec.GPUCount))

	case "kueue":
		reasons = append(reasons, "Batch training job suitable for Kueue queue management")
		if spec.Preemptible {
			reasons = append(reasons, "Preemptible workload can leverage Kueue's preemption policies")
		}

	case "native-k8s":
		if spec.WorkloadType == "inference" || spec.WorkloadType == "serving" {
			reasons = append(reasons, "Inference workload routed to Native K8s for HPA + Karpenter autoscaling")
		}
		reasons = append(reasons, "Job can use DRA (Dynamic Resource Allocation) for GPU sharing")
	}

	return reasons
}

func (e *Explainer) whyNotChosen(backend, chosenBackend string, spec *JobCharacteristics) string {
	switch backend {
	case "slurm":
		if spec.GPUCount < 64 {
			return "GPU count too low for Slurm benefits"
		}
		if spec.WorkloadType == "inference" {
			return "Inference workloads don't need Slurm's training optimizations"
		}
		return "Better fit found with " + chosenBackend

	case "volcano":
		if spec.GPUCount >= 256 {
			return "Job too large for Kubernetes-based Volcano"
		}
		if !spec.GangScheduling {
			return "Gang scheduling not required"
		}
		return "Better fit found with " + chosenBackend

	case "kueue":
		if spec.GPUCount >= 64 {
			return "Large job benefits from Slurm topology awareness"
		}
		return "Better fit found with " + chosenBackend

	case "native-k8s":
		if spec.WorkloadType == "training" {
			return "Training workloads need batch scheduling"
		}
		if spec.GangScheduling {
			return "Gang scheduling not supported by native K8s"
		}
		return "Better fit found with " + chosenBackend
	}

	return "Not the optimal choice"
}

// PendingExplanation explains why a job is pending
type PendingExplanation struct {
	JobID           string    `json:"job_id"`
	Status          string    `json:"status"`
	Timestamp       time.Time `json:"timestamp"`

	// Reasons for pending
	Reasons         []PendingReason `json:"reasons"`

	// Resource availability
	ResourceStatus  *ResourceStatus `json:"resource_status"`

	// Queue information
	QueuePosition   int       `json:"queue_position"`
	EstimatedWait   time.Duration `json:"estimated_wait"`
	JobsAhead       int       `json:"jobs_ahead"`

	// Suggestions
	Suggestions     []string  `json:"suggestions"`
}

// PendingReason explains one reason why a job is pending
type PendingReason struct {
	Type        string `json:"type"`        // resource, quota, dependency, policy
	Description string `json:"description"`
	Blocking    bool   `json:"blocking"`    // Is this the main blocker
	Resource    string `json:"resource,omitempty"`   // cpu, gpu, memory
	Requested   int64  `json:"requested,omitempty"`
	Available   int64  `json:"available,omitempty"`
}

// ResourceStatus describes resource availability
type ResourceStatus struct {
	// GPU availability
	GPUsRequested   int   `json:"gpus_requested"`
	GPUsAvailable   int   `json:"gpus_available"`
	GPUType         string `json:"gpu_type,omitempty"`

	// CPU availability
	CPUsRequested   int   `json:"cpus_requested"`
	CPUsAvailable   int   `json:"cpus_available"`

	// Memory availability
	MemoryRequested int64 `json:"memory_requested_gb"`
	MemoryAvailable int64 `json:"memory_available_gb"`

	// Quota status
	QuotaUsed       float64 `json:"quota_used_percent"`
	QuotaRemaining  float64 `json:"quota_remaining_percent"`
}

// ExplainPending explains why a job is pending
func (e *Explainer) ExplainPending(ctx context.Context, jobID string) (*PendingExplanation, error) {
	explanation := &PendingExplanation{
		JobID:     jobID,
		Status:    "pending",
		Timestamp: time.Now(),
		Reasons:   make([]PendingReason, 0),
		Suggestions: make([]string, 0),
	}

	// Get queue position
	position, err := e.scheduler.GetQueuePosition(jobID)
	if err == nil {
		explanation.QueuePosition = position
		explanation.JobsAhead = position - 1
	}

	// Get estimated start time
	startTime, err := e.scheduler.GetEstimatedStartTime(jobID)
	if err == nil && !startTime.IsZero() {
		explanation.EstimatedWait = time.Until(startTime)
	}

	// Get job info
	jobInfo, err := e.scheduler.GetJob(jobID)
	if err != nil {
		return explanation, err
	}

	// Check for specific pending reasons
	if jobInfo.Reason != "" {
		explanation.Reasons = append(explanation.Reasons, PendingReason{
			Type:        e.classifyReason(jobInfo.Reason),
			Description: jobInfo.Reason,
			Blocking:    true,
		})
	}

	// Resource-based analysis
	if partition := jobInfo.Partition; partition != "" {
		resources, err := e.scheduler.GetAvailableResources(partition)
		if err == nil {
			explanation.ResourceStatus = &ResourceStatus{
				CPUsAvailable:   resources.MaxCPU,
				GPUsAvailable:   resources.MaxGPUs,
				MemoryAvailable: int64(resources.MaxMemory),
			}

			// Check if resources are the blocker
			if resources.MaxGPUs == 0 {
				explanation.Reasons = append(explanation.Reasons, PendingReason{
					Type:        "resource",
					Description: "No GPUs currently available in partition",
					Blocking:    true,
					Resource:    "gpu",
					Available:   int64(resources.MaxGPUs),
				})
				explanation.Suggestions = append(explanation.Suggestions,
					"Consider using a different partition with available GPUs",
					"Wait for running jobs to complete")
			}
		}
	}

	// Add generic suggestions if still pending with no clear reason
	if len(explanation.Reasons) == 0 {
		explanation.Reasons = append(explanation.Reasons, PendingReason{
			Type:        "queue",
			Description: "Job is waiting in queue for available resources",
			Blocking:    false,
		})
	}

	if explanation.JobsAhead > 0 {
		explanation.Suggestions = append(explanation.Suggestions,
			fmt.Sprintf("There are %d jobs ahead in the queue", explanation.JobsAhead))
	}

	if explanation.EstimatedWait > 1*time.Hour {
		explanation.Suggestions = append(explanation.Suggestions,
			"Consider reducing resource requirements if possible",
			"Try submitting during off-peak hours")
	}

	return explanation, nil
}

func (e *Explainer) classifyReason(reason string) string {
	// Classify the reason string into categories
	switch {
	case containsAny(reason, []string{"resource", "cpu", "gpu", "memory", "node"}):
		return "resource"
	case containsAny(reason, []string{"quota", "limit", "budget"}):
		return "quota"
	case containsAny(reason, []string{"depend", "wait", "after"}):
		return "dependency"
	case containsAny(reason, []string{"policy", "admission", "reject"}):
		return "policy"
	default:
		return "other"
	}
}

func containsAny(s string, substrs []string) bool {
	for _, substr := range substrs {
		if len(s) >= len(substr) {
			for i := 0; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
		}
	}
	return false
}
