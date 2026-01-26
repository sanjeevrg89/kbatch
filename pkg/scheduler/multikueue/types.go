// Package multikueue provides cross-cluster job dispatch using Multi-Kueue
package multikueue

import (
	"time"
)

// Cluster represents a remote Kubernetes cluster with Kueue
type Cluster struct {
	Name           string            `json:"name"`
	Cloud          CloudProvider     `json:"cloud"`
	Region         string            `json:"region"`
	Endpoint       string            `json:"endpoint"`
	KubeconfigPath string            `json:"-"`
	Labels         map[string]string `json:"labels"`
	Status         ClusterStatus     `json:"status"`
	Resources      ClusterResources  `json:"resources"`
	Pricing        ClusterPricing    `json:"pricing"`
}

// CloudProvider represents a cloud provider
type CloudProvider string

const (
	CloudAWS       CloudProvider = "aws"
	CloudGCP       CloudProvider = "gcp"
	CloudAzure     CloudProvider = "azure"
	CloudOracle    CloudProvider = "oracle"
	CloudLambda    CloudProvider = "lambda"
	CloudCoreWeave CloudProvider = "coreweave"
)

// ClusterStatus represents the status of a cluster
type ClusterStatus struct {
	Phase          ClusterPhase `json:"phase"`
	LastHeartbeat  time.Time    `json:"lastHeartbeat"`
	Message        string       `json:"message"`
	HealthScore    float64      `json:"healthScore"` // 0-1
	QueueDepth     int          `json:"queueDepth"`
	AdmittedJobs   int          `json:"admittedJobs"`
	PendingJobs    int          `json:"pendingJobs"`
}

// ClusterPhase represents the phase of a cluster
type ClusterPhase string

const (
	ClusterPhaseHealthy     ClusterPhase = "Healthy"
	ClusterPhaseDegraded    ClusterPhase = "Degraded"
	ClusterPhaseUnreachable ClusterPhase = "Unreachable"
	ClusterPhaseUnknown     ClusterPhase = "Unknown"
)

// ClusterResources represents available resources in a cluster
type ClusterResources struct {
	// Total capacity
	TotalGPUs   int `json:"totalGPUs"`
	TotalCPUs   int `json:"totalCPUs"`
	TotalMemory int `json:"totalMemoryGB"`

	// Available resources
	AvailableGPUs   int `json:"availableGPUs"`
	AvailableCPUs   int `json:"availableCPUs"`
	AvailableMemory int `json:"availableMemoryGB"`

	// GPU types available
	GPUTypes []GPUInfo `json:"gpuTypes"`

	// Special capabilities
	HasNVLink      bool `json:"hasNVLink"`
	HasInfiniBand  bool `json:"hasInfiniBand"`
	HasEFA         bool `json:"hasEFA"`
	HasTPU         bool `json:"hasTPU"`
}

// GPUInfo represents information about available GPUs
type GPUInfo struct {
	Type       string `json:"type"` // A100, H100, etc.
	Memory     int    `json:"memoryGB"`
	Count      int    `json:"count"`
	Available  int    `json:"available"`
	Generation string `json:"generation"` // Ampere, Hopper, etc.
}

// ClusterPricing represents pricing information for a cluster
type ClusterPricing struct {
	GPUHourlyRate     map[string]float64 `json:"gpuHourlyRate"`     // GPU type -> $/hour
	CPUHourlyRate     float64            `json:"cpuHourlyRate"`     // $/vCPU/hour
	MemoryHourlyRate  float64            `json:"memoryHourlyRate"`  // $/GB/hour
	SpotDiscount      float64            `json:"spotDiscount"`      // 0-1
	ReservedDiscount  float64            `json:"reservedDiscount"`  // 0-1
	EgressCostPerGB   float64            `json:"egressCostPerGB"`
	LastUpdated       time.Time          `json:"lastUpdated"`
}

// DispatchRequest represents a request to dispatch a job
type DispatchRequest struct {
	JobID         string            `json:"jobId"`
	JobName       string            `json:"jobName"`
	Resources     ResourceRequest   `json:"resources"`
	Constraints   DispatchConstraints `json:"constraints"`
	Preferences   DispatchPreferences `json:"preferences"`
	Metadata      map[string]string `json:"metadata"`
}

// ResourceRequest represents resource requirements
type ResourceRequest struct {
	GPUs          int           `json:"gpus"`
	GPUType       string        `json:"gpuType"`
	GPUMemory     int           `json:"gpuMemoryGB"`
	CPUs          int           `json:"cpus"`
	Memory        int           `json:"memoryGB"`
	Nodes         int           `json:"nodes"`
	Duration      time.Duration `json:"duration"`
	NVLinkRequired bool         `json:"nvlinkRequired"`
	RDMARequired   bool         `json:"rdmaRequired"`
}

// DispatchConstraints represents hard constraints for dispatch
type DispatchConstraints struct {
	AllowedClouds    []CloudProvider `json:"allowedClouds"`
	AllowedRegions   []string        `json:"allowedRegions"`
	AllowedClusters  []string        `json:"allowedClusters"`
	ExcludedClusters []string        `json:"excludedClusters"`
	RequiredLabels   map[string]string `json:"requiredLabels"`
	MaxCostPerHour   float64         `json:"maxCostPerHour"`
	MaxQueueTime     time.Duration   `json:"maxQueueTime"`
	DataLocality     string          `json:"dataLocality"` // Cluster name where data resides
}

// DispatchPreferences represents soft preferences for dispatch
type DispatchPreferences struct {
	OptimizeFor      OptimizationGoal   `json:"optimizeFor"`
	PreferredClouds  []CloudProvider    `json:"preferredClouds"`
	PreferredRegions []string           `json:"preferredRegions"`
	SpotTolerance    float64            `json:"spotTolerance"` // 0-1, willingness to use spot
	Weights          PreferenceWeights  `json:"weights"`
}

// OptimizationGoal represents what to optimize for
type OptimizationGoal string

const (
	OptimizeCost         OptimizationGoal = "cost"
	OptimizeSpeed        OptimizationGoal = "speed"
	OptimizeAvailability OptimizationGoal = "availability"
	OptimizeBalanced     OptimizationGoal = "balanced"
)

// PreferenceWeights represents weights for scoring
type PreferenceWeights struct {
	Cost          float64 `json:"cost"`
	QueueTime     float64 `json:"queueTime"`
	Availability  float64 `json:"availability"`
	DataLocality  float64 `json:"dataLocality"`
	HealthScore   float64 `json:"healthScore"`
}

// DefaultWeights returns default preference weights
func DefaultWeights() PreferenceWeights {
	return PreferenceWeights{
		Cost:         0.3,
		QueueTime:    0.25,
		Availability: 0.2,
		DataLocality: 0.15,
		HealthScore:  0.1,
	}
}

// DispatchDecision represents the decision of where to dispatch a job
type DispatchDecision struct {
	ClusterName      string          `json:"clusterName"`
	Cloud            CloudProvider   `json:"cloud"`
	Region           string          `json:"region"`
	Score            float64         `json:"score"`
	EstimatedCost    float64         `json:"estimatedCost"`
	EstimatedWait    time.Duration   `json:"estimatedWait"`
	UseSpot          bool            `json:"useSpot"`
	Reasons          []string        `json:"reasons"`
	Alternatives     []ClusterScore  `json:"alternatives"`
}

// ClusterScore represents a scored cluster option
type ClusterScore struct {
	ClusterName   string        `json:"clusterName"`
	Cloud         CloudProvider `json:"cloud"`
	Score         float64       `json:"score"`
	CostScore     float64       `json:"costScore"`
	SpeedScore    float64       `json:"speedScore"`
	AvailScore    float64       `json:"availScore"`
	EstimatedCost float64       `json:"estimatedCost"`
	EstimatedWait time.Duration `json:"estimatedWait"`
	Disqualified  bool          `json:"disqualified"`
	Reason        string        `json:"reason"`
}

// AdmissionPolicy defines how jobs are admitted across clusters
type AdmissionPolicy struct {
	Name                string                 `json:"name"`
	LoadBalancing       LoadBalancingStrategy  `json:"loadBalancing"`
	PreemptionPolicy    PreemptionPolicy       `json:"preemptionPolicy"`
	FairShare           map[string]float64     `json:"fairShare"` // Team -> share
	PriorityClasses     []PriorityClass        `json:"priorityClasses"`
}

// LoadBalancingStrategy defines how to balance load across clusters
type LoadBalancingStrategy string

const (
	LoadBalanceRoundRobin    LoadBalancingStrategy = "round-robin"
	LoadBalanceLeastPending  LoadBalancingStrategy = "least-pending"
	LoadBalanceCostOptimized LoadBalancingStrategy = "cost-optimized"
	LoadBalanceLatencyBased  LoadBalancingStrategy = "latency-based"
)

// PreemptionPolicy defines cross-cluster preemption behavior
type PreemptionPolicy struct {
	Enabled           bool   `json:"enabled"`
	AllowCrossCluster bool   `json:"allowCrossCluster"`
	GracePeriod       string `json:"gracePeriod"`
}

// PriorityClass defines a priority class for jobs
type PriorityClass struct {
	Name     string `json:"name"`
	Priority int32  `json:"priority"`
	Preempt  bool   `json:"preempt"`
}

// WorkloadStatus represents the status of a dispatched workload
type WorkloadStatus struct {
	JobID           string        `json:"jobId"`
	JobName         string        `json:"jobName"`
	Cluster         string        `json:"cluster"`
	Phase           WorkloadPhase `json:"phase"`
	Message         string        `json:"message"`
	StartTime       *time.Time    `json:"startTime,omitempty"`
	CompletionTime  *time.Time    `json:"completionTime,omitempty"`
	AccumulatedCost float64       `json:"accumulatedCost"`
}

// WorkloadPhase represents the phase of a workload
type WorkloadPhase string

const (
	WorkloadPhasePending   WorkloadPhase = "Pending"
	WorkloadPhaseAdmitted  WorkloadPhase = "Admitted"
	WorkloadPhaseRunning   WorkloadPhase = "Running"
	WorkloadPhaseSucceeded WorkloadPhase = "Succeeded"
	WorkloadPhaseFailed    WorkloadPhase = "Failed"
	WorkloadPhaseSuspended WorkloadPhase = "Suspended"
)
