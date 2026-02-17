// Package spot provides spot/preemptible instance management across clouds
package spot

import (
	"time"
)

// CloudProvider represents the cloud provider
type CloudProvider string

const (
	CloudAWS   CloudProvider = "aws"
	CloudGCP   CloudProvider = "gcp"
	CloudAzure CloudProvider = "azure"
)

// InstanceType represents a cloud instance type
type InstanceType struct {
	Name         string        `json:"name"`
	Cloud        CloudProvider `json:"cloud"`
	Region       string        `json:"region"`
	Zone         string        `json:"zone"`
	GPUs         int           `json:"gpus"`
	GPUType      string        `json:"gpuType"`
	CPUs         int           `json:"cpus"`
	MemoryGB     int           `json:"memoryGB"`
	OnDemandRate float64       `json:"onDemandRate"` // $/hour
}

// SpotPricing represents current spot pricing for an instance type
type SpotPricing struct {
	InstanceType     string        `json:"instanceType"`
	Cloud            CloudProvider `json:"cloud"`
	Region           string        `json:"region"`
	Zone             string        `json:"zone"`
	SpotPrice        float64       `json:"spotPrice"`        // Current $/hour
	OnDemandPrice    float64       `json:"onDemandPrice"`    // On-demand $/hour
	Savings          float64       `json:"savings"`          // Percentage savings
	InterruptionRate float64       `json:"interruptionRate"` // Historical interruption %
	AvailabilityScore float64      `json:"availabilityScore"` // 0-1, higher = more available
	LastUpdated      time.Time     `json:"lastUpdated"`
}

// SpotRecommendation represents a spot instance recommendation
type SpotRecommendation struct {
	InstanceType      string        `json:"instanceType"`
	Cloud             CloudProvider `json:"cloud"`
	Region            string        `json:"region"`
	Zone              string        `json:"zone"`
	SpotPrice         float64       `json:"spotPrice"`
	Savings           float64       `json:"savings"`
	Score             float64       `json:"score"` // Combined score (price + stability)
	RiskLevel         RiskLevel     `json:"riskLevel"`
	EstimatedUptime   time.Duration `json:"estimatedUptime"`
	Reason            string        `json:"reason"`
}

// RiskLevel represents the risk of spot interruption
type RiskLevel string

const (
	RiskLow    RiskLevel = "low"    // <5% interruption rate
	RiskMedium RiskLevel = "medium" // 5-15% interruption rate
	RiskHigh   RiskLevel = "high"   // >15% interruption rate
)

// SpotRequest represents a request for spot instances
type SpotRequest struct {
	JobID            string            `json:"jobId"`
	GPUs             int               `json:"gpus"`
	GPUType          string            `json:"gpuType"`
	CPUs             int               `json:"cpus"`
	MemoryGB         int               `json:"memoryGB"`
	Duration         time.Duration     `json:"duration"`
	MaxSpotPrice     float64           `json:"maxSpotPrice"`     // Max willing to pay
	FallbackOnDemand bool              `json:"fallbackOnDemand"` // Use on-demand if no spot
	PreferredClouds  []CloudProvider   `json:"preferredClouds"`
	PreferredRegions []string          `json:"preferredRegions"`
	Labels           map[string]string `json:"labels"`
}

// SpotAllocation represents an allocated spot instance
type SpotAllocation struct {
	AllocationID     string        `json:"allocationId"`
	JobID            string        `json:"jobId"`
	InstanceType     string        `json:"instanceType"`
	Cloud            CloudProvider `json:"cloud"`
	Region           string        `json:"region"`
	Zone             string        `json:"zone"`
	InstanceID       string        `json:"instanceId"` // Cloud-specific instance ID
	SpotRequestID    string        `json:"spotRequestId"`
	SpotPrice        float64       `json:"spotPrice"`
	OnDemandPrice    float64       `json:"onDemandPrice"`
	Status           AllocationStatus `json:"status"`
	AllocatedAt      time.Time     `json:"allocatedAt"`
	TerminatedAt     *time.Time    `json:"terminatedAt,omitempty"`
	TerminationCause string        `json:"terminationCause,omitempty"`
}

// AllocationStatus represents the status of a spot allocation
type AllocationStatus string

const (
	AllocationPending     AllocationStatus = "pending"
	AllocationFulfilled   AllocationStatus = "fulfilled"
	AllocationRunning     AllocationStatus = "running"
	AllocationTerminating AllocationStatus = "terminating"
	AllocationTerminated  AllocationStatus = "terminated"
	AllocationFailed      AllocationStatus = "failed"
)

// PreemptionNotice represents a spot termination notice
type PreemptionNotice struct {
	AllocationID   string        `json:"allocationId"`
	JobID          string        `json:"jobId"`
	InstanceID     string        `json:"instanceId"`
	Cloud          CloudProvider `json:"cloud"`
	NoticeTime     time.Time     `json:"noticeTime"`
	TerminationTime time.Time    `json:"terminationTime"` // When instance will be terminated
	WarningSeconds int           `json:"warningSeconds"`  // Seconds until termination
	Reason         string        `json:"reason"`
}

// CheckpointRequest represents a request to checkpoint a job
type CheckpointRequest struct {
	JobID          string    `json:"jobId"`
	AllocationID   string    `json:"allocationId"`
	Reason         string    `json:"reason"`
	Urgent         bool      `json:"urgent"` // If true, skip graceful shutdown
	RequestTime    time.Time `json:"requestTime"`
	DeadlineSeconds int      `json:"deadlineSeconds"`
}

// CheckpointStatus represents the status of a checkpoint operation
type CheckpointStatus struct {
	JobID          string          `json:"jobId"`
	CheckpointID   string          `json:"checkpointId"`
	Status         CheckpointState `json:"status"`
	Progress       float64         `json:"progress"` // 0-1
	StoragePath    string          `json:"storagePath"`
	SizeBytes      int64           `json:"sizeBytes"`
	StartTime      time.Time       `json:"startTime"`
	CompletionTime *time.Time      `json:"completionTime,omitempty"`
	Error          string          `json:"error,omitempty"`
}

// CheckpointState represents the state of a checkpoint
type CheckpointState string

const (
	CheckpointPending    CheckpointState = "pending"
	CheckpointInProgress CheckpointState = "in_progress"
	CheckpointCompleted  CheckpointState = "completed"
	CheckpointFailed     CheckpointState = "failed"
)

// SpotPolicy defines policies for spot instance usage
type SpotPolicy struct {
	Name                  string   `json:"name"`
	MaxSpotPercentage     float64  `json:"maxSpotPercentage"`     // Max % of cluster on spot
	MaxInterruptionRate   float64  `json:"maxInterruptionRate"`   // Max acceptable interruption rate
	MinSavingsThreshold   float64  `json:"minSavingsThreshold"`   // Min savings to use spot (e.g., 0.3 = 30%)
	PreemptionGracePeriod int      `json:"preemptionGracePeriod"` // Seconds for graceful shutdown
	CheckpointEnabled     bool     `json:"checkpointEnabled"`     // Auto-checkpoint on preemption
	CheckpointInterval    int      `json:"checkpointInterval"`    // Periodic checkpoint interval (seconds)
	FallbackToOnDemand    bool     `json:"fallbackToOnDemand"`    // Fall back if spot unavailable
	PreferredZones        []string `json:"preferredZones"`        // Zones with better spot availability
}

// SpotSavingsReport represents cost savings from spot usage
type SpotSavingsReport struct {
	Period           string  `json:"period"`
	TotalSpotHours   float64 `json:"totalSpotHours"`
	TotalOnDemandHours float64 `json:"totalOnDemandHours"`
	SpotCost         float64 `json:"spotCost"`
	OnDemandEquivalent float64 `json:"onDemandEquivalent"` // What it would have cost
	TotalSavings     float64 `json:"totalSavings"`
	SavingsPercentage float64 `json:"savingsPercentage"`
	Interruptions    int     `json:"interruptions"`
	SuccessfulCheckpoints int `json:"successfulCheckpoints"`
	FailedCheckpoints int    `json:"failedCheckpoints"`
}

// SpotInstanceCapacity represents available spot capacity in a zone
type SpotInstanceCapacity struct {
	Cloud            CloudProvider `json:"cloud"`
	Region           string        `json:"region"`
	Zone             string        `json:"zone"`
	InstanceType     string        `json:"instanceType"`
	AvailableCount   int           `json:"availableCount"`
	MaxCount         int           `json:"maxCount"`
	CurrentSpotPrice float64       `json:"currentSpotPrice"`
	PriceStability   float64       `json:"priceStability"` // 0-1, higher = more stable
	LastUpdated      time.Time     `json:"lastUpdated"`
}
