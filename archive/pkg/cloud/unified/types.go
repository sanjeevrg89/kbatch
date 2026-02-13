package unified

import (
	"context"
	"time"
)

// ProviderType indicates whether this is a hyperscaler spot instance or neocloud on-demand
type ProviderType string

const (
	ProviderTypeHyperscalerSpot  ProviderType = "hyperscaler-spot"
	ProviderTypeNeocloudOnDemand ProviderType = "neocloud-ondemand"
)

// CloudProvider is the unified interface for all cloud providers
// Supports: AWS Spot, GCP Preemptible, Azure Spot, Oracle Spot, Lambda Labs, CoreWeave, RunPod
type CloudProvider interface {
	// Metadata
	Name() string
	Type() ProviderType

	// Pricing (must complete in < 200ms)
	GetPricing(ctx context.Context, req *PricingRequest) (*PricingResponse, error)

	// Availability (must complete in < 100ms)
	CheckAvailability(ctx context.Context, req *AvailabilityRequest) (*AvailabilityResponse, error)

	// Instance lifecycle
	LaunchInstance(ctx context.Context, req *LaunchRequest) (*Instance, error)
	GetInstanceStatus(ctx context.Context, instanceID string) (*InstanceStatus, error)
	TerminateInstance(ctx context.Context, instanceID string) error

	// Workload deployment
	DeployWorkload(ctx context.Context, instance *Instance, workload *Workload) error

	// Monitoring (for spot instances)
	MonitorInterruptions(ctx context.Context, instanceID string) (<-chan InterruptionEvent, error)
}

// PricingRequest specifies requirements for pricing query
type PricingRequest struct {
	GPUType       string   // "H100", "A100", "A10", "L4", etc.
	GPUCount      int      // Number of GPUs needed
	CPUCores      int      // Minimum CPU cores
	MemoryGB      int      // Minimum RAM in GB
	DurationHours float64  // Expected job duration
	Regions       []string // Preferred regions (empty = any)
	SpotOnly      bool     // Only consider spot/preemptible instances
}

// PricingResponse contains pricing information from a provider
type PricingResponse struct {
	Provider         string        // "AWS", "GCP", "Lambda Labs", etc.
	Region           string        // Actual region selected
	InstanceType     string        // Cloud-specific instance type (e.g., "p4d.24xlarge")
	PricePerHour     float64       // USD per hour
	SpotPrice        float64       // USD per hour (0 if on-demand)
	InterruptionRate float64       // Historical interruption probability (0.0 to 1.0)
	EstimatedCost    float64       // Total cost for requested duration
	Latency          time.Duration // API response time
	Available        bool          // Whether capacity is currently available
}

// AvailabilityRequest checks if resources are available
type AvailabilityRequest struct {
	GPUType  string   // "H100", "A100", etc.
	GPUCount int      // Number of GPUs
	Regions  []string // Preferred regions (empty = any)
}

// AvailabilityResponse indicates resource availability
type AvailabilityResponse struct {
	Available        bool          // Whether capacity is available now
	EstimatedWait    time.Duration // Expected wait time if not available
	AvailableRegions []string      // Regions with capacity
	Message          string        // Human-readable status
}

// LaunchRequest specifies parameters for launching an instance
type LaunchRequest struct {
	GPUType      string            // "H100", "A100", etc.
	GPUCount     int               // Number of GPUs
	CPUCores     int               // Minimum CPU cores
	MemoryGB     int               // Minimum RAM
	Region       string            // Target region
	InstanceType string            // Specific instance type (optional)
	SpotInstance bool              // Use spot/preemptible pricing
	MaxPrice     float64           // Maximum bid price for spot (USD/hour)
	Tags         map[string]string // Tags/labels for the instance

	// Networking
	VPCConfig    *VPCConfig    // Network configuration
	SSHKeyName   string        // SSH key for access

	// Storage
	DiskSizeGB   int           // Root disk size
	MountNFS     bool          // Mount shared NFS storage
}

// VPCConfig specifies network configuration
type VPCConfig struct {
	VPCID            string   // Existing VPC ID
	SubnetIDs        []string // Subnet IDs for instance
	SecurityGroupIDs []string // Security group IDs
}

// Instance represents a launched cloud instance
type Instance struct {
	InstanceID   string            // Cloud-specific instance ID
	Provider     string            // "AWS", "GCP", etc.
	Region       string            // Region where instance is running
	InstanceType string            // Cloud-specific instance type
	GPUType      string            // GPU type
	GPUCount     int               // Number of GPUs
	PublicIP     string            // Public IP address
	PrivateIP    string            // Private IP address
	State        string            // "pending", "running", "stopping", "terminated"
	LaunchedAt   time.Time         // Launch timestamp
	SpotInstance bool              // Whether this is a spot instance
	PricePerHour float64           // Current price per hour (USD)
	Tags         map[string]string // Instance tags
}

// InstanceStatus represents the current status of an instance
type InstanceStatus struct {
	InstanceID     string        // Instance identifier
	State          string        // "pending", "running", "stopping", "terminated"
	RunningTime    time.Duration // How long instance has been running
	CostSoFar      float64       // Total cost accumulated (USD)
	InterruptionAt *time.Time    // Predicted interruption time (spot instances)
	Message        string        // Status message
}

// Workload represents the job/workload to deploy on an instance
type Workload struct {
	Name        string            // Workload name
	Type        string            // "pytorch", "tensorflow", "mpi", "inference", etc.
	Image       string            // Container image
	Command     []string          // Command to run
	Env         map[string]string // Environment variables
	MountPaths  map[string]string // Volume mounts (host -> container)
	GPUs        int               // Number of GPUs to use

	// Multi-node configuration
	Distributed bool              // Whether this is a distributed job
	WorldSize   int               // Total number of nodes
	Rank        int               // Node rank (0 to WorldSize-1)
	MasterAddr  string            // Master node address
	MasterPort  int               // Master node port
}

// InterruptionEvent indicates a spot/preemptible instance interruption
type InterruptionEvent struct {
	InstanceID      string    // Instance being interrupted
	InterruptionAt  time.Time // When interruption will occur
	WarningTime     time.Duration // How much advance warning (e.g., 2 minutes for AWS)
	Reason          string    // Reason for interruption
	RecommendedAction string  // Suggested action (checkpoint, migrate, etc.)
}

// JobRequest represents a request to run a workload across clouds
type JobRequest struct {
	// Resource requirements
	GPUType       string   // "H100", "A100", etc.
	GPUCount      int      // Total GPUs needed
	CPUCores      int      // CPU cores per GPU node
	MemoryGB      int      // RAM per GPU node
	DurationHours float64  // Expected runtime

	// Workload details
	Workload      *Workload

	// Preferences
	PreferredClouds []string  // Preferred cloud providers
	PreferredRegions []string // Preferred regions
	MaxPricePerHour float64   // Budget constraint

	// Fault tolerance
	AllowSpot       bool      // Allow spot/preemptible instances
	CheckpointEvery time.Duration // Checkpoint frequency
}

// RoutingDecision represents the aggregator's decision on where to run a job
type RoutingDecision struct {
	// Selected provider
	Provider         string        // "AWS", "GCP", etc.
	ProviderType     ProviderType  // hyperscaler-spot vs neocloud-ondemand
	Region           string        // Selected region
	InstanceType     string        // Instance type

	// Pricing
	PricePerHour     float64       // USD per hour
	EstimatedCost    float64       // Total estimated cost
	SpotInstance     bool          // Whether using spot pricing
	InterruptionRate float64       // Risk of interruption (0-1)

	// Score components (for transparency)
	Score            float64       // Overall score (lower is better)
	PriceScore       float64       // Price component
	AvailabilityScore float64      // Availability component
	ReliabilityScore float64       // Reliability component
	SpeedScore       float64       // Performance component

	// Explanation
	Reasoning        string        // Human-readable explanation
	Alternatives     []Alternative // Other viable options

	// Metadata
	DecisionTime     time.Duration // How long decision took
	ProvidersQueried int           // How many providers responded
}

// Alternative represents an alternative cloud provider option
type Alternative struct {
	Provider     string  // Provider name
	Region       string  // Region
	InstanceType string  // Instance type
	PricePerHour float64 // Price
	Score        float64 // Overall score
	Reasoning    string  // Why this is an alternative
}

// ProviderHealth tracks the health status of a cloud provider
type ProviderHealth struct {
	Provider         string        // Provider name
	Healthy          bool          // Overall health status
	LastSuccess      time.Time     // Last successful API call
	LastFailure      time.Time     // Last failed API call
	FailureCount     int           // Consecutive failures
	AvgResponseTime  time.Duration // Average response time
	CircuitOpen      bool          // Circuit breaker status
}
