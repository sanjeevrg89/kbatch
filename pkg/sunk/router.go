// Package sunk provides intelligent workload routing between SUNK, Kueue, and Volcano
package sunk

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/quantum/quantum/pkg/scheduler"
	"github.com/quantum/quantum/pkg/slurm"
)

// BackendType represents the available scheduling backends
type BackendType string

const (
	BackendSUNK    BackendType = "sunk"    // CoreWeave SUNK (Slurm on K8s)
	BackendKueue   BackendType = "kueue"   // Native K8s Kueue scheduler
	BackendVolcano BackendType = "volcano" // Volcano batch scheduler
	BackendNative  BackendType = "native"  // Direct K8s (Job, Deployment)
)

// WorkloadCharacteristics describes a workload for routing decisions
type WorkloadCharacteristics struct {
	// Basic info
	Name        string
	Framework   slurm.WorkloadType
	Script      string

	// Resources
	Nodes       int
	GPUs        int
	GPUType     string
	CPUs        int
	Memory      string
	TimeLimit   time.Duration

	// Workload patterns
	IsMPI           bool
	IsGangScheduled bool
	IsElastic       bool
	IsPreemptible   bool
	HasCheckpoint   bool

	// Communication patterns
	CommunicationPattern CommunicationPattern
	NetworkBandwidth     string // "low", "medium", "high", "ultra"

	// Framework-specific
	DistributedStrategy string // "ddp", "fsdp", "deepspeed", "horovod"
	ModelSize           string // "small", "medium", "large", "xlarge"
}

// CommunicationPattern describes inter-node communication
type CommunicationPattern string

const (
	CommPatternNone        CommunicationPattern = "none"         // No inter-node communication
	CommPatternAllReduce   CommunicationPattern = "all_reduce"   // ML gradient sync
	CommPatternAllToAll    CommunicationPattern = "all_to_all"   // Full mesh
	CommPatternRing        CommunicationPattern = "ring"         // Ring topology
	CommPatternTreeReduce  CommunicationPattern = "tree_reduce"  // Hierarchical
	CommPatternPointToPoint CommunicationPattern = "p2p"         // Sparse communication
)

// RoutingDecision represents the router's recommendation
type RoutingDecision struct {
	Backend         BackendType
	Reason          string
	Confidence      float64 // 0-1
	AlternativeBackends []BackendAlternative
	Optimizations   []Optimization
	EstimatedCost   float64
	EstimatedTime   time.Duration
}

// BackendAlternative represents an alternative routing option
type BackendAlternative struct {
	Backend    BackendType
	Reason     string
	Confidence float64
	TradeOff   string
}

// Optimization represents a suggested optimization
type Optimization struct {
	Type        string
	Description string
	Impact      string // "high", "medium", "low"
	AutoApply   bool
}

// IntelligentRouter routes workloads to optimal backends
type IntelligentRouter struct {
	// Backend clients
	sunkClient    *Client
	kueueSched    scheduler.Scheduler
	volcanoSched  scheduler.Scheduler

	// Configuration
	config        *RouterConfig

	// ML model for routing (optional)
	routingModel  *RoutingModel
}

// RouterConfig configures the intelligent router
type RouterConfig struct {
	// Default preferences
	DefaultBackend        BackendType
	PreferNativeK8s       bool   // Prefer Kueue/Volcano over SUNK when possible
	CostOptimization      bool   // Optimize for cost
	PerformanceOptimization bool // Optimize for performance

	// Thresholds
	GPUThresholdForGang   int           // Min GPUs to require gang scheduling
	TimeThresholdForBatch time.Duration // Min time to prefer batch scheduler

	// Backend availability
	SUNKAvailable    bool
	KueueAvailable   bool
	VolcanoAvailable bool
}

// RoutingModel represents ML model for routing decisions
type RoutingModel struct {
	// Historical data for learning
	history []RoutingOutcome
}

// RoutingOutcome records the result of a routing decision
type RoutingOutcome struct {
	Characteristics WorkloadCharacteristics
	Backend         BackendType
	ActualTime      time.Duration
	ActualCost      float64
	Success         bool
	QueueWaitTime   time.Duration
}

// NewIntelligentRouter creates a new intelligent router
func NewIntelligentRouter(config *RouterConfig) *IntelligentRouter {
	if config == nil {
		config = &RouterConfig{
			DefaultBackend:        BackendKueue,
			PreferNativeK8s:       true,
			CostOptimization:      true,
			GPUThresholdForGang:   8,
			TimeThresholdForBatch: 1 * time.Hour,
			KueueAvailable:        true,
		}
	}

	return &IntelligentRouter{
		config:       config,
		routingModel: &RoutingModel{},
	}
}

// SetSUNKClient sets the SUNK client
func (r *IntelligentRouter) SetSUNKClient(client *Client) {
	r.sunkClient = client
	r.config.SUNKAvailable = true
}

// SetKueueScheduler sets the Kueue scheduler
func (r *IntelligentRouter) SetKueueScheduler(sched scheduler.Scheduler) {
	r.kueueSched = sched
	r.config.KueueAvailable = true
}

// SetVolcanoScheduler sets the Volcano scheduler
func (r *IntelligentRouter) SetVolcanoScheduler(sched scheduler.Scheduler) {
	r.volcanoSched = sched
	r.config.VolcanoAvailable = true
}

// Route analyzes a workload and returns the optimal backend
func (r *IntelligentRouter) Route(ctx context.Context, workload *WorkloadCharacteristics) (*RoutingDecision, error) {
	decision := &RoutingDecision{
		Confidence: 0.5,
	}

	// Score each backend
	scores := make(map[BackendType]float64)
	reasons := make(map[BackendType]string)

	// Score SUNK
	if r.config.SUNKAvailable {
		score, reason := r.scoreSUNK(workload)
		scores[BackendSUNK] = score
		reasons[BackendSUNK] = reason
	}

	// Score Kueue
	if r.config.KueueAvailable {
		score, reason := r.scoreKueue(workload)
		scores[BackendKueue] = score
		reasons[BackendKueue] = reason
	}

	// Score Volcano
	if r.config.VolcanoAvailable {
		score, reason := r.scoreVolcano(workload)
		scores[BackendVolcano] = score
		reasons[BackendVolcano] = reason
	}

	// Find best backend
	bestBackend := r.config.DefaultBackend
	bestScore := 0.0

	for backend, score := range scores {
		if score > bestScore {
			bestScore = score
			bestBackend = backend
		}
	}

	decision.Backend = bestBackend
	decision.Reason = reasons[bestBackend]
	decision.Confidence = bestScore / 100.0

	// Build alternatives
	for backend, score := range scores {
		if backend != bestBackend && score > 30 {
			decision.AlternativeBackends = append(decision.AlternativeBackends, BackendAlternative{
				Backend:    backend,
				Reason:     reasons[backend],
				Confidence: score / 100.0,
				TradeOff:   r.describeTradeOff(bestBackend, backend, workload),
			})
		}
	}

	// Generate optimizations
	decision.Optimizations = r.generateOptimizations(workload, bestBackend)

	// Estimate cost and time
	decision.EstimatedCost = r.estimateCost(workload, bestBackend)
	decision.EstimatedTime = r.estimateTime(workload, bestBackend)

	return decision, nil
}

// scoreSUNK scores SUNK backend for the workload
func (r *IntelligentRouter) scoreSUNK(w *WorkloadCharacteristics) (float64, string) {
	score := 50.0 // Base score
	reasons := []string{}

	// SUNK excels at:
	// 1. Traditional MPI workloads
	if w.IsMPI {
		score += 30
		reasons = append(reasons, "MPI workload benefits from Slurm's native MPI support")
	}

	// 2. Tight-coupling with high-bandwidth interconnect
	if w.CommunicationPattern == CommPatternAllToAll || w.NetworkBandwidth == "ultra" {
		score += 20
		reasons = append(reasons, "High-bandwidth communication suits SUNK's tight scheduling")
	}

	// 3. Legacy HPC codes expecting Slurm environment
	if r.isLegacyHPCCode(w) {
		score += 25
		reasons = append(reasons, "Legacy HPC code expects Slurm environment variables")
	}

	// 4. Jobs requiring reservations
	if w.IsGangScheduled && w.Nodes > 4 {
		score += 15
		reasons = append(reasons, "Large gang-scheduled jobs benefit from Slurm reservations")
	}

	// Penalties:
	// 1. Modern ML frameworks work better with native K8s
	if isModernMLFramework(w.Framework) && !w.IsMPI {
		score -= 20
		reasons = append(reasons, "Modern ML frameworks have better K8s integration")
	}

	// 2. Elastic workloads don't suit Slurm well
	if w.IsElastic {
		score -= 25
		reasons = append(reasons, "Elastic scaling is limited in Slurm")
	}

	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	return score, strings.Join(reasons, "; ")
}

// scoreKueue scores Kueue backend for the workload
func (r *IntelligentRouter) scoreKueue(w *WorkloadCharacteristics) (float64, string) {
	score := 50.0
	reasons := []string{}

	// Kueue excels at:
	// 1. PyTorch/JAX/TensorFlow distributed training
	if isModernMLFramework(w.Framework) {
		score += 30
		reasons = append(reasons, "Native K8s operators provide optimal integration")
	}

	// 2. Ray workloads
	if w.Framework == slurm.WorkloadTypeRay {
		score += 35
		reasons = append(reasons, "KubeRay provides superior Ray integration")
	}

	// 3. Preemptible workloads with priorities
	if w.IsPreemptible {
		score += 15
		reasons = append(reasons, "Kueue priority/preemption is well-suited")
	}

	// 4. Workloads with checkpointing
	if w.HasCheckpoint {
		score += 10
		reasons = append(reasons, "K8s PVC integration helps with checkpointing")
	}

	// 5. Multi-tenant fairness
	score += 10
	reasons = append(reasons, "Kueue provides good multi-tenant resource quotas")

	// Penalties:
	// 1. Traditional MPI
	if w.IsMPI && w.CommunicationPattern == CommPatternAllToAll {
		score -= 15
		reasons = append(reasons, "Complex MPI patterns may need SUNK")
	}

	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	return score, strings.Join(reasons, "; ")
}

// scoreVolcano scores Volcano backend for the workload
func (r *IntelligentRouter) scoreVolcano(w *WorkloadCharacteristics) (float64, string) {
	score := 40.0
	reasons := []string{}

	// Volcano excels at:
	// 1. Batch analytics (Spark, Flink)
	if w.Framework == slurm.WorkloadTypeSpark {
		score += 35
		reasons = append(reasons, "Volcano has native Spark operator support")
	}

	// 2. Gang scheduling for medium workloads
	if w.IsGangScheduled && w.Nodes >= 2 && w.Nodes <= 16 {
		score += 20
		reasons = append(reasons, "Volcano gang scheduling fits medium-scale jobs")
	}

	// 3. Queue-based scheduling
	if w.TimeLimit > r.config.TimeThresholdForBatch {
		score += 10
		reasons = append(reasons, "Long-running batch jobs suit Volcano queues")
	}

	// Penalties:
	// 1. Very large scale
	if w.Nodes > 32 {
		score -= 15
		reasons = append(reasons, "Very large scale may benefit from SUNK")
	}

	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	return score, strings.Join(reasons, "; ")
}

// isLegacyHPCCode detects legacy HPC patterns
func (r *IntelligentRouter) isLegacyHPCCode(w *WorkloadCharacteristics) bool {
	legacyPatterns := []string{
		"mpirun", "mpiexec", "srun",
		"SLURM_", "PBS_", "LSF_",
		"module load",
		"source /opt/",
		"LD_LIBRARY_PATH",
	}

	for _, pattern := range legacyPatterns {
		if strings.Contains(w.Script, pattern) {
			return true
		}
	}

	return false
}

// isModernMLFramework checks if this is a modern ML framework
func isModernMLFramework(framework slurm.WorkloadType) bool {
	switch framework {
	case slurm.WorkloadTypePyTorch, slurm.WorkloadTypeTensorFlow, slurm.WorkloadTypeJAX,
		slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		return true
	default:
		return false
	}
}

// describeTradeOff describes the trade-off between backends
func (r *IntelligentRouter) describeTradeOff(chosen, alternative BackendType, w *WorkloadCharacteristics) string {
	switch {
	case chosen == BackendKueue && alternative == BackendSUNK:
		return "SUNK provides tighter MPI integration but less K8s-native observability"
	case chosen == BackendSUNK && alternative == BackendKueue:
		return "Kueue offers better K8s integration but may have higher scheduling overhead for MPI"
	case chosen == BackendKueue && alternative == BackendVolcano:
		return "Volcano has stronger gang scheduling but less ML framework support"
	case chosen == BackendVolcano && alternative == BackendKueue:
		return "Kueue has better Training Operator integration but less batch-oriented"
	default:
		return "Trade-offs depend on specific workload requirements"
	}
}

// generateOptimizations generates optimization recommendations
func (r *IntelligentRouter) generateOptimizations(w *WorkloadCharacteristics, backend BackendType) []Optimization {
	var opts []Optimization

	// Framework-specific optimizations
	switch w.Framework {
	case slurm.WorkloadTypePyTorch:
		// Includes DeepSpeed optimizations
		opts = append(opts, r.pytorchOptimizations(w)...)
		opts = append(opts, r.deepspeedOptimizations(w)...)
	case slurm.WorkloadTypeRay, slurm.WorkloadTypeRayTrain:
		opts = append(opts, r.rayOptimizations(w)...)
	}

	// Backend-specific optimizations
	switch backend {
	case BackendSUNK:
		opts = append(opts, r.sunkOptimizations(w)...)
	case BackendKueue:
		opts = append(opts, r.kueueOptimizations(w)...)
	case BackendVolcano:
		opts = append(opts, r.volcanoOptimizations(w)...)
	}

	// Resource optimizations
	opts = append(opts, r.resourceOptimizations(w)...)

	return opts
}

func (r *IntelligentRouter) pytorchOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// NCCL optimizations
	if w.GPUs > 1 {
		opts = append(opts, Optimization{
			Type:        "nccl_config",
			Description: "Set NCCL_IB_DISABLE=0 and NCCL_NET_GDR_LEVEL=5 for optimal GPU Direct RDMA",
			Impact:      "high",
			AutoApply:   true,
		})
	}

	// Distributed strategy
	if w.Nodes > 1 && w.DistributedStrategy == "" {
		if w.ModelSize == "xlarge" {
			opts = append(opts, Optimization{
				Type:        "distributed_strategy",
				Description: "Use FSDP (Fully Sharded Data Parallel) for memory efficiency with large models",
				Impact:      "high",
				AutoApply:   false,
			})
		} else {
			opts = append(opts, Optimization{
				Type:        "distributed_strategy",
				Description: "Use DDP (Distributed Data Parallel) for optimal throughput",
				Impact:      "medium",
				AutoApply:   true,
			})
		}
	}

	// Gradient checkpointing
	if w.ModelSize == "large" || w.ModelSize == "xlarge" {
		opts = append(opts, Optimization{
			Type:        "gradient_checkpoint",
			Description: "Enable gradient checkpointing to reduce memory footprint",
			Impact:      "medium",
			AutoApply:   false,
		})
	}

	return opts
}

func (r *IntelligentRouter) deepspeedOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// ZeRO stage recommendation
	if w.ModelSize == "xlarge" {
		opts = append(opts, Optimization{
			Type:        "zero_stage",
			Description: "Use ZeRO Stage 3 with CPU offloading for very large models",
			Impact:      "high",
			AutoApply:   false,
		})
	} else if w.ModelSize == "large" {
		opts = append(opts, Optimization{
			Type:        "zero_stage",
			Description: "Use ZeRO Stage 2 for balanced memory/performance",
			Impact:      "high",
			AutoApply:   true,
		})
	}

	// Activation checkpointing
	opts = append(opts, Optimization{
		Type:        "activation_checkpoint",
		Description: "Enable activation checkpointing for memory savings",
		Impact:      "medium",
		AutoApply:   true,
	})

	return opts
}

func (r *IntelligentRouter) rayOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// Head node sizing
	opts = append(opts, Optimization{
		Type:        "head_node_size",
		Description: "Use smaller head node (no GPU) with larger worker nodes",
		Impact:      "medium",
		AutoApply:   true,
	})

	// Object store memory
	if w.Memory != "" {
		opts = append(opts, Optimization{
			Type:        "object_store",
			Description: "Set RAY_OBJECT_STORE_MEMORY to 30% of total memory for optimal sharing",
			Impact:      "medium",
			AutoApply:   true,
		})
	}

	return opts
}

func (r *IntelligentRouter) sunkOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// Exclusive node allocation for large jobs
	if w.GPUs >= 8 {
		opts = append(opts, Optimization{
			Type:        "exclusive_nodes",
			Description: "Request exclusive node allocation for full GPU bandwidth",
			Impact:      "high",
			AutoApply:   true,
		})
	}

	// Memory binding
	if w.IsMPI {
		opts = append(opts, Optimization{
			Type:        "memory_binding",
			Description: "Use --mem-bind=local for NUMA-aware memory allocation",
			Impact:      "medium",
			AutoApply:   true,
		})
	}

	return opts
}

func (r *IntelligentRouter) kueueOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// Pod priority
	if w.IsPreemptible {
		opts = append(opts, Optimization{
			Type:        "priority_class",
			Description: "Set appropriate PriorityClass for preemption behavior",
			Impact:      "medium",
			AutoApply:   true,
		})
	}

	// Resource flavors
	if w.GPUType != "" {
		opts = append(opts, Optimization{
			Type:        "resource_flavor",
			Description: fmt.Sprintf("Use dedicated ResourceFlavor for %s GPUs", w.GPUType),
			Impact:      "medium",
			AutoApply:   true,
		})
	}

	return opts
}

func (r *IntelligentRouter) volcanoOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// Gang scheduling policy
	if w.IsGangScheduled {
		opts = append(opts, Optimization{
			Type:        "gang_policy",
			Description: "Configure minAvailable for gang scheduling guarantee",
			Impact:      "high",
			AutoApply:   true,
		})
	}

	return opts
}

func (r *IntelligentRouter) resourceOptimizations(w *WorkloadCharacteristics) []Optimization {
	var opts []Optimization

	// GPU memory estimation
	if w.GPUs > 0 && w.GPUType == "" {
		opts = append(opts, Optimization{
			Type:        "gpu_selection",
			Description: "Specify GPU type (A100-80GB, H100) for better scheduling",
			Impact:      "medium",
			AutoApply:   false,
		})
	}

	// Over-provisioning warning
	if w.CPUs > 32 && w.GPUs > 0 && w.CPUs/w.GPUs > 16 {
		opts = append(opts, Optimization{
			Type:        "cpu_gpu_ratio",
			Description: "High CPU:GPU ratio detected - consider reducing CPUs to improve scheduling",
			Impact:      "low",
			AutoApply:   false,
		})
	}

	return opts
}

// estimateCost estimates the cost of running on a backend
func (r *IntelligentRouter) estimateCost(w *WorkloadCharacteristics, backend BackendType) float64 {
	// Base cost per GPU-hour (varies by cloud/region)
	gpuHourCost := 2.50 // Default A100 cost
	if w.GPUType == "h100" {
		gpuHourCost = 4.00
	} else if w.GPUType == "a10g" {
		gpuHourCost = 1.00
	}

	hours := w.TimeLimit.Hours()
	if hours == 0 {
		hours = 1 // Default 1 hour
	}

	gpuCost := float64(w.GPUs) * hours * gpuHourCost

	// Backend overhead
	switch backend {
	case BackendSUNK:
		// SUNK has slightly higher overhead for K8s abstraction
		gpuCost *= 1.05
	case BackendKueue:
		// Native K8s is most efficient
		gpuCost *= 1.00
	case BackendVolcano:
		// Volcano has moderate overhead
		gpuCost *= 1.02
	}

	return gpuCost
}

// estimateTime estimates queue wait + execution time
func (r *IntelligentRouter) estimateTime(w *WorkloadCharacteristics, backend BackendType) time.Duration {
	// Base execution time
	execTime := w.TimeLimit
	if execTime == 0 {
		execTime = 1 * time.Hour
	}

	// Estimated queue wait (varies by backend and cluster load)
	var queueWait time.Duration
	switch backend {
	case BackendSUNK:
		queueWait = 5 * time.Minute // Generally faster for reserved resources
	case BackendKueue:
		queueWait = 3 * time.Minute // Fast native scheduling
	case BackendVolcano:
		queueWait = 4 * time.Minute
	}

	// Large jobs wait longer
	if w.Nodes > 8 {
		queueWait *= time.Duration(w.Nodes / 4)
	}

	return execTime + queueWait
}

// AnalyzeScript analyzes a script to extract workload characteristics
func (r *IntelligentRouter) AnalyzeScript(script string, parsedSpec *slurm.JobSpec) *WorkloadCharacteristics {
	w := &WorkloadCharacteristics{
		Script: script,
	}

	if parsedSpec != nil {
		w.Name = parsedSpec.Name
		w.Nodes = parsedSpec.Nodes
		w.GPUs = parsedSpec.Nodes * parsedSpec.GPUsPerNode
		w.GPUType = parseGPUTypeFromGRES(parsedSpec.GRES) // Extract from GRES (e.g., "gpu:h100:4")
		w.CPUs = parsedSpec.CPUsPerTask
		w.Memory = parsedSpec.Memory
		w.TimeLimit = parsedSpec.TimeLimit
	}

	// Detect framework
	w.Framework = r.detectFramework(script)

	// Detect MPI
	w.IsMPI = r.detectMPI(script)

	// Detect gang scheduling requirement
	w.IsGangScheduled = w.Nodes > 1 || w.GPUs > 1

	// Detect elasticity
	w.IsElastic = r.detectElasticity(script)

	// Detect checkpointing
	w.HasCheckpoint = r.detectCheckpointing(script)

	// Detect communication pattern
	w.CommunicationPattern = r.detectCommunicationPattern(script, w.Framework)

	// Detect distributed strategy
	w.DistributedStrategy = r.detectDistributedStrategy(script)

	// Estimate model size
	w.ModelSize = r.estimateModelSize(script, w.GPUs, w.Memory)

	return w
}

// parseGPUTypeFromGRES extracts GPU type from GRES string (e.g., "gpu:h100:4" -> "h100")
func parseGPUTypeFromGRES(gres string) string {
	if gres == "" {
		return ""
	}
	// Parse "gpu:type:count" or "gpu:count"
	parts := strings.Split(gres, ":")
	if len(parts) >= 3 {
		return parts[1]
	}
	return ""
}

func (r *IntelligentRouter) detectFramework(script string) slurm.WorkloadType {
	// Check for specific frameworks first
	// DeepSpeed and Horovod are detected but mapped to their underlying frameworks

	// DeepSpeed detection (maps to PyTorch)
	deepspeedPattern := regexp.MustCompile(`(?i)(deepspeed|ds_config)`)
	if deepspeedPattern.MatchString(script) {
		return slurm.WorkloadTypePyTorch // DeepSpeed is PyTorch-based
	}

	// Horovod detection (maps to MPI)
	horovodPattern := regexp.MustCompile(`(?i)(horovod|hvd\.init)`)
	if horovodPattern.MatchString(script) {
		return slurm.WorkloadTypeMPI // Horovod uses MPI
	}

	patterns := map[slurm.WorkloadType]*regexp.Regexp{
		slurm.WorkloadTypePyTorch:    regexp.MustCompile(`(?i)(torch|pytorch|torchrun|torch\.distributed)`),
		slurm.WorkloadTypeTensorFlow: regexp.MustCompile(`(?i)(tensorflow|tf\.distribute|keras)`),
		slurm.WorkloadTypeJAX:        regexp.MustCompile(`(?i)(jax|flax|optax)`),
		slurm.WorkloadTypeRay:        regexp.MustCompile(`(?i)(ray\.|ray\.init|@ray\.remote)`),
		slurm.WorkloadTypeSpark:      regexp.MustCompile(`(?i)(pyspark|spark-submit|SparkContext)`),
		slurm.WorkloadTypeMPI:        regexp.MustCompile(`(?i)(mpirun|mpiexec|MPI_Init)`),
	}

	for framework, pattern := range patterns {
		if pattern.MatchString(script) {
			return framework
		}
	}

	return slurm.WorkloadTypeGenericBatch
}

func (r *IntelligentRouter) detectMPI(script string) bool {
	mpiPatterns := []string{
		"mpirun", "mpiexec", "srun",
		"MPI_Init", "MPI_Comm",
		"horovod", "hvd.init",
		"--use_env", "MASTER_ADDR",
	}

	for _, pattern := range mpiPatterns {
		if strings.Contains(script, pattern) {
			return true
		}
	}

	return false
}

func (r *IntelligentRouter) detectElasticity(script string) bool {
	elasticPatterns := []string{
		"elastic", "autoscale",
		"torchelastic", "torch.distributed.elastic",
		"--rdzv", "rendezvous",
		"ray.autoscaler",
	}

	for _, pattern := range elasticPatterns {
		if strings.Contains(strings.ToLower(script), pattern) {
			return true
		}
	}

	return false
}

func (r *IntelligentRouter) detectCheckpointing(script string) bool {
	checkpointPatterns := []string{
		"checkpoint", "save_checkpoint", "load_checkpoint",
		"torch.save", "torch.load",
		"ModelCheckpoint",
		"--resume", "--load",
	}

	for _, pattern := range checkpointPatterns {
		if strings.Contains(script, pattern) {
			return true
		}
	}

	return false
}

func (r *IntelligentRouter) detectCommunicationPattern(script string, framework slurm.WorkloadType) CommunicationPattern {
	// Framework-based defaults
	switch framework {
	case slurm.WorkloadTypePyTorch, slurm.WorkloadTypeTensorFlow, slurm.WorkloadTypeJAX:
		return CommPatternAllReduce
	case slurm.WorkloadTypeMPI:
		if strings.Contains(script, "MPI_Alltoall") {
			return CommPatternAllToAll
		}
		return CommPatternPointToPoint
	case slurm.WorkloadTypeRay:
		return CommPatternPointToPoint
	case slurm.WorkloadTypeSpark:
		return CommPatternPointToPoint
	}

	return CommPatternNone
}

func (r *IntelligentRouter) detectDistributedStrategy(script string) string {
	if strings.Contains(script, "FullyShardedDataParallel") || strings.Contains(script, "FSDP") {
		return "fsdp"
	}
	if strings.Contains(script, "deepspeed") || strings.Contains(script, "ds_config") {
		return "deepspeed"
	}
	if strings.Contains(script, "horovod") || strings.Contains(script, "hvd") {
		return "horovod"
	}
	if strings.Contains(script, "DistributedDataParallel") || strings.Contains(script, "DDP") {
		return "ddp"
	}

	return ""
}

func (r *IntelligentRouter) estimateModelSize(script string, gpus int, memory string) string {
	// Look for model size hints
	if strings.Contains(strings.ToLower(script), "70b") || strings.Contains(strings.ToLower(script), "llama-70") {
		return "xlarge"
	}
	if strings.Contains(strings.ToLower(script), "13b") || strings.Contains(strings.ToLower(script), "llama-13") {
		return "large"
	}
	if strings.Contains(strings.ToLower(script), "7b") || strings.Contains(strings.ToLower(script), "llama-7") {
		return "medium"
	}

	// Estimate based on GPU count
	if gpus >= 32 {
		return "xlarge"
	}
	if gpus >= 8 {
		return "large"
	}
	if gpus >= 2 {
		return "medium"
	}

	return "small"
}

// RecordOutcome records the outcome for ML-based routing improvement
func (r *IntelligentRouter) RecordOutcome(outcome RoutingOutcome) {
	r.routingModel.history = append(r.routingModel.history, outcome)

	// TODO: Periodically retrain routing model based on outcomes
}
