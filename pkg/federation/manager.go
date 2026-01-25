// Package federation provides multi-cluster federation for Quantum.
// This addresses Sam Altman's requirement: global scale orchestration.
package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

// ClusterStatus represents the current status of a cluster
type ClusterStatus string

const (
	ClusterStatusHealthy     ClusterStatus = "healthy"
	ClusterStatusDegraded    ClusterStatus = "degraded"
	ClusterStatusUnreachable ClusterStatus = "unreachable"
	ClusterStatusDraining    ClusterStatus = "draining"
	ClusterStatusMaintenance ClusterStatus = "maintenance"
)

// ClusterType represents the type of cluster
type ClusterType string

const (
	ClusterTypeEKS        ClusterType = "eks"
	ClusterTypeGKE        ClusterType = "gke"
	ClusterTypeAKS        ClusterType = "aks"
	ClusterTypeOnPrem     ClusterType = "on-prem"
	ClusterTypeCoreWeave  ClusterType = "coreweave"
	ClusterTypeLambdaLabs ClusterType = "lambda-labs"
	ClusterTypeCrusoe     ClusterType = "crusoe"
	ClusterTypeOracle     ClusterType = "oracle"
)

// Cluster represents a federated cluster
type Cluster struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        ClusterType       `json:"type"`
	Region      string            `json:"region"`
	Zone        string            `json:"zone,omitempty"`
	Provider    string            `json:"provider"` // aws, gcp, azure, coreweave, etc.
	Endpoint    string            `json:"endpoint"` // API server endpoint
	Status      ClusterStatus     `json:"status"`
	Priority    int               `json:"priority"` // Lower = higher priority
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`

	// Resource capacity
	Capacity    ClusterCapacity   `json:"capacity"`
	Allocatable ClusterCapacity   `json:"allocatable"`
	Used        ClusterCapacity   `json:"used"`

	// GPU inventory
	GPUInventory map[string]GPUPool `json:"gpu_inventory"` // GPU type -> pool

	// Networking
	NetworkConfig NetworkConfig `json:"network_config"`

	// Cost
	CostMultiplier float64 `json:"cost_multiplier"` // 1.0 = baseline
	SpotAvailable  bool    `json:"spot_available"`
	SpotDiscount   float64 `json:"spot_discount"` // 0.7 = 70% discount

	// Scheduling backends available
	Backends []string `json:"backends"` // kueue, volcano, slurm, native-k8s

	// Health
	LastHealthCheck time.Time `json:"last_health_check"`
	HealthScore     float64   `json:"health_score"` // 0-1

	// Timestamps
	RegisteredAt time.Time `json:"registered_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ClusterCapacity represents cluster resource capacity
type ClusterCapacity struct {
	Nodes      int     `json:"nodes"`
	CPUCores   int     `json:"cpu_cores"`
	MemoryGB   float64 `json:"memory_gb"`
	GPUs       int     `json:"gpus"`
	StorageTB  float64 `json:"storage_tb"`
}

// GPUPool represents a pool of GPUs of the same type
type GPUPool struct {
	Type       string `json:"type"`       // A100, H100, etc.
	Total      int    `json:"total"`
	Available  int    `json:"available"`
	MemoryGB   int    `json:"memory_gb"`  // Per GPU
	NVLinkPods int    `json:"nvlink_pods"` // Pods with NVLink
}

// NetworkConfig represents cluster networking configuration
type NetworkConfig struct {
	PodCIDR        string `json:"pod_cidr"`
	ServiceCIDR    string `json:"service_cidr"`
	InterClusterVPN bool   `json:"inter_cluster_vpn"` // VPN mesh between clusters
	RDMA           bool   `json:"rdma"`              // RDMA support (EFA, InfiniBand)
	Bandwidth      string `json:"bandwidth"`         // e.g., "100Gbps"
}

// FederatedJob represents a job that spans multiple clusters
type FederatedJob struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Namespace     string            `json:"namespace"`
	Type          string            `json:"type"` // single-cluster, multi-cluster, failover
	TotalReplicas int               `json:"total_replicas"`
	Labels        map[string]string `json:"labels"`
	Annotations   map[string]string `json:"annotations"`

	// Placement
	Placements     []JobPlacement     `json:"placements"`
	PlacementPolicy PlacementPolicy   `json:"placement_policy"`

	// Status
	Status        FederatedJobStatus `json:"status"`
	FailoverCount int                `json:"failover_count"`

	// Timestamps
	SubmittedAt time.Time `json:"submitted_at"`
	StartedAt   time.Time `json:"started_at,omitempty"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
}

// JobPlacement represents job placement in a specific cluster
type JobPlacement struct {
	ClusterID   string    `json:"cluster_id"`
	ClusterName string    `json:"cluster_name"`
	Replicas    int       `json:"replicas"`
	Status      string    `json:"status"` // pending, running, completed, failed
	JobID       string    `json:"job_id"` // Local job ID in cluster
	StartedAt   time.Time `json:"started_at,omitempty"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
}

// PlacementPolicy defines how jobs should be placed across clusters
type PlacementPolicy struct {
	Strategy        PlacementStrategy   `json:"strategy"`
	PreferredClusters []string          `json:"preferred_clusters,omitempty"`
	ExcludeClusters   []string          `json:"exclude_clusters,omitempty"`
	RegionAffinity    []string          `json:"region_affinity,omitempty"`
	GPUType           string            `json:"gpu_type,omitempty"`
	MinGPUsPerCluster int               `json:"min_gpus_per_cluster,omitempty"`
	MaxClusters       int               `json:"max_clusters,omitempty"`
	CostOptimize      bool              `json:"cost_optimize"`
	SpotAllowed       bool              `json:"spot_allowed"`
	Constraints       []PlacementConstraint `json:"constraints,omitempty"`
}

// PlacementStrategy defines the placement strategy
type PlacementStrategy string

const (
	// StrategyLowestCost places jobs on the cheapest clusters
	StrategyLowestCost PlacementStrategy = "lowest-cost"

	// StrategyLowestLatency places jobs closest to data/users
	StrategyLowestLatency PlacementStrategy = "lowest-latency"

	// StrategySpread spreads jobs across multiple clusters
	StrategySpread PlacementStrategy = "spread"

	// StrategyPack packs jobs into fewest clusters
	StrategyPack PlacementStrategy = "pack"

	// StrategyFailover runs on primary, fails over to secondary
	StrategyFailover PlacementStrategy = "failover"

	// StrategyAffinity places near specified resources
	StrategyAffinity PlacementStrategy = "affinity"
)

// PlacementConstraint represents a placement constraint
type PlacementConstraint struct {
	Type     string `json:"type"`     // required, preferred, anti-affinity
	Key      string `json:"key"`      // label key
	Operator string `json:"operator"` // In, NotIn, Exists, DoesNotExist
	Values   []string `json:"values"`
}

// FederatedJobStatus represents the status of a federated job
type FederatedJobStatus string

const (
	FederatedJobPending   FederatedJobStatus = "pending"
	FederatedJobPlacing   FederatedJobStatus = "placing"
	FederatedJobRunning   FederatedJobStatus = "running"
	FederatedJobCompleted FederatedJobStatus = "completed"
	FederatedJobFailed    FederatedJobStatus = "failed"
	FederatedJobFailover  FederatedJobStatus = "failover"
)

// FederationManager manages the cluster federation
type FederationManager struct {
	mu sync.RWMutex

	// Registered clusters
	clusters map[string]*Cluster

	// Federated jobs
	jobs map[string]*FederatedJob

	// Configuration
	config *FederationConfig

	// Health check interval
	healthCheckInterval time.Duration

	// Event callbacks
	onClusterStatusChange func(cluster *Cluster, oldStatus, newStatus ClusterStatus)
	onJobFailover         func(job *FederatedJob, fromCluster, toCluster string)
}

// FederationConfig configures the federation manager
type FederationConfig struct {
	HealthCheckInterval time.Duration `json:"health_check_interval"`
	FailoverTimeout     time.Duration `json:"failover_timeout"`
	MaxFailovers        int           `json:"max_failovers"`
	EnableCostOptimization bool       `json:"enable_cost_optimization"`
	EnableAutoFailover  bool          `json:"enable_auto_failover"`
	DefaultStrategy     PlacementStrategy `json:"default_strategy"`
}

// NewFederationManager creates a new federation manager
func NewFederationManager(config *FederationConfig) *FederationManager {
	if config == nil {
		config = &FederationConfig{
			HealthCheckInterval: 30 * time.Second,
			FailoverTimeout:     5 * time.Minute,
			MaxFailovers:        3,
			EnableCostOptimization: true,
			EnableAutoFailover:  true,
			DefaultStrategy:     StrategyLowestCost,
		}
	}

	fm := &FederationManager{
		clusters:            make(map[string]*Cluster),
		jobs:               make(map[string]*FederatedJob),
		config:             config,
		healthCheckInterval: config.HealthCheckInterval,
	}

	return fm
}

// RegisterCluster registers a new cluster with the federation
func (fm *FederationManager) RegisterCluster(ctx context.Context, cluster *Cluster) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	// Validate cluster
	if cluster.ID == "" {
		return fmt.Errorf("cluster ID is required")
	}
	if cluster.Endpoint == "" {
		return fmt.Errorf("cluster endpoint is required")
	}

	// Check if already exists
	if _, exists := fm.clusters[cluster.ID]; exists {
		return fmt.Errorf("cluster %s already registered", cluster.ID)
	}

	// Set defaults
	now := time.Now()
	cluster.RegisteredAt = now
	cluster.UpdatedAt = now
	cluster.Status = ClusterStatusHealthy
	cluster.HealthScore = 1.0

	if cluster.Labels == nil {
		cluster.Labels = make(map[string]string)
	}
	if cluster.Annotations == nil {
		cluster.Annotations = make(map[string]string)
	}
	if cluster.GPUInventory == nil {
		cluster.GPUInventory = make(map[string]GPUPool)
	}
	if cluster.CostMultiplier == 0 {
		cluster.CostMultiplier = 1.0
	}

	fm.clusters[cluster.ID] = cluster

	return nil
}

// UnregisterCluster removes a cluster from the federation
func (fm *FederationManager) UnregisterCluster(ctx context.Context, clusterID string) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	cluster, exists := fm.clusters[clusterID]
	if !exists {
		return fmt.Errorf("cluster %s not found", clusterID)
	}

	// Check for active jobs
	for _, job := range fm.jobs {
		for _, placement := range job.Placements {
			if placement.ClusterID == clusterID && placement.Status == "running" {
				return fmt.Errorf("cluster %s has active jobs, drain first", clusterID)
			}
		}
	}

	delete(fm.clusters, clusterID)

	// Trigger callback if set
	if fm.onClusterStatusChange != nil {
		fm.onClusterStatusChange(cluster, cluster.Status, ClusterStatusUnreachable)
	}

	return nil
}

// GetCluster retrieves a cluster by ID
func (fm *FederationManager) GetCluster(clusterID string) (*Cluster, error) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	cluster, exists := fm.clusters[clusterID]
	if !exists {
		return nil, fmt.Errorf("cluster %s not found", clusterID)
	}

	return cluster, nil
}

// ListClusters returns all registered clusters
func (fm *FederationManager) ListClusters(ctx context.Context) []*Cluster {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	clusters := make([]*Cluster, 0, len(fm.clusters))
	for _, c := range fm.clusters {
		clusters = append(clusters, c)
	}

	// Sort by priority
	sort.Slice(clusters, func(i, j int) bool {
		return clusters[i].Priority < clusters[j].Priority
	})

	return clusters
}

// UpdateClusterStatus updates cluster status and resources
func (fm *FederationManager) UpdateClusterStatus(ctx context.Context, clusterID string, status ClusterStatus, capacity, used ClusterCapacity) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	cluster, exists := fm.clusters[clusterID]
	if !exists {
		return fmt.Errorf("cluster %s not found", clusterID)
	}

	oldStatus := cluster.Status
	cluster.Status = status
	cluster.Capacity = capacity
	cluster.Used = used
	cluster.Allocatable = ClusterCapacity{
		Nodes:    capacity.Nodes,
		CPUCores: capacity.CPUCores - used.CPUCores,
		MemoryGB: capacity.MemoryGB - used.MemoryGB,
		GPUs:     capacity.GPUs - used.GPUs,
		StorageTB: capacity.StorageTB - used.StorageTB,
	}
	cluster.LastHealthCheck = time.Now()
	cluster.UpdatedAt = time.Now()

	// Calculate health score
	cluster.HealthScore = fm.calculateHealthScore(cluster)

	// Trigger callback if status changed
	if oldStatus != status && fm.onClusterStatusChange != nil {
		fm.onClusterStatusChange(cluster, oldStatus, status)
	}

	// Check if failover needed
	if status == ClusterStatusUnreachable && fm.config.EnableAutoFailover {
		go fm.triggerFailover(ctx, clusterID)
	}

	return nil
}

// calculateHealthScore calculates a health score for a cluster
func (fm *FederationManager) calculateHealthScore(cluster *Cluster) float64 {
	score := 1.0

	switch cluster.Status {
	case ClusterStatusHealthy:
		score = 1.0
	case ClusterStatusDegraded:
		score = 0.7
	case ClusterStatusDraining:
		score = 0.3
	case ClusterStatusMaintenance:
		score = 0.1
	case ClusterStatusUnreachable:
		score = 0.0
	}

	// Penalize if highly utilized
	if cluster.Capacity.GPUs > 0 {
		gpuUtil := float64(cluster.Used.GPUs) / float64(cluster.Capacity.GPUs)
		if gpuUtil > 0.9 {
			score *= 0.8
		} else if gpuUtil > 0.8 {
			score *= 0.9
		}
	}

	return score
}

// PlaceJob determines optimal placement for a job
func (fm *FederationManager) PlaceJob(ctx context.Context, job *FederatedJob) ([]JobPlacement, error) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	policy := job.PlacementPolicy
	if policy.Strategy == "" {
		policy.Strategy = fm.config.DefaultStrategy
	}

	// Get eligible clusters
	eligibleClusters := fm.getEligibleClusters(job)
	if len(eligibleClusters) == 0 {
		return nil, fmt.Errorf("no eligible clusters found for job %s", job.ID)
	}

	// Score and rank clusters
	rankedClusters := fm.rankClusters(eligibleClusters, &policy)

	// Generate placements based on strategy
	var placements []JobPlacement

	switch policy.Strategy {
	case StrategyLowestCost:
		placements = fm.placeLowestCost(job, rankedClusters)
	case StrategySpread:
		placements = fm.placeSpread(job, rankedClusters)
	case StrategyPack:
		placements = fm.placePack(job, rankedClusters)
	case StrategyFailover:
		placements = fm.placeFailover(job, rankedClusters)
	default:
		placements = fm.placeLowestCost(job, rankedClusters)
	}

	if len(placements) == 0 {
		return nil, fmt.Errorf("could not place job %s on any cluster", job.ID)
	}

	return placements, nil
}

// getEligibleClusters filters clusters based on job requirements
func (fm *FederationManager) getEligibleClusters(job *FederatedJob) []*Cluster {
	policy := job.PlacementPolicy
	var eligible []*Cluster

	for _, cluster := range fm.clusters {
		// Skip unhealthy clusters
		if cluster.Status != ClusterStatusHealthy && cluster.Status != ClusterStatusDegraded {
			continue
		}

		// Skip excluded clusters
		excluded := false
		for _, excl := range policy.ExcludeClusters {
			if cluster.ID == excl || cluster.Name == excl {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}

		// Check region affinity
		if len(policy.RegionAffinity) > 0 {
			regionMatch := false
			for _, region := range policy.RegionAffinity {
				if cluster.Region == region {
					regionMatch = true
					break
				}
			}
			if !regionMatch {
				continue
			}
		}

		// Check GPU type availability
		if policy.GPUType != "" {
			pool, hasGPU := cluster.GPUInventory[policy.GPUType]
			if !hasGPU || pool.Available == 0 {
				continue
			}
		}

		// Check minimum GPU availability
		if policy.MinGPUsPerCluster > 0 {
			if cluster.Allocatable.GPUs < policy.MinGPUsPerCluster {
				continue
			}
		}

		// Check constraints
		if !fm.satisfiesConstraints(cluster, policy.Constraints) {
			continue
		}

		eligible = append(eligible, cluster)
	}

	return eligible
}

// satisfiesConstraints checks if a cluster satisfies placement constraints
func (fm *FederationManager) satisfiesConstraints(cluster *Cluster, constraints []PlacementConstraint) bool {
	for _, constraint := range constraints {
		if constraint.Type == "required" {
			value, hasLabel := cluster.Labels[constraint.Key]

			switch constraint.Operator {
			case "In":
				found := false
				for _, v := range constraint.Values {
					if value == v {
						found = true
						break
					}
				}
				if !found {
					return false
				}
			case "NotIn":
				for _, v := range constraint.Values {
					if value == v {
						return false
					}
				}
			case "Exists":
				if !hasLabel {
					return false
				}
			case "DoesNotExist":
				if hasLabel {
					return false
				}
			}
		}
	}
	return true
}

// ClusterScore holds a cluster with its computed score
type ClusterScore struct {
	Cluster *Cluster
	Score   float64
}

// rankClusters scores and ranks clusters based on policy
func (fm *FederationManager) rankClusters(clusters []*Cluster, policy *PlacementPolicy) []ClusterScore {
	scores := make([]ClusterScore, 0, len(clusters))

	for _, cluster := range clusters {
		score := fm.scoreCluster(cluster, policy)
		scores = append(scores, ClusterScore{
			Cluster: cluster,
			Score:   score,
		})
	}

	// Sort by score (higher is better)
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	return scores
}

// scoreCluster computes a score for a cluster based on policy
func (fm *FederationManager) scoreCluster(cluster *Cluster, policy *PlacementPolicy) float64 {
	score := 0.0

	// Base score from health
	score += cluster.HealthScore * 30

	// Availability score
	if cluster.Capacity.GPUs > 0 {
		availRatio := float64(cluster.Allocatable.GPUs) / float64(cluster.Capacity.GPUs)
		score += availRatio * 20
	}

	// Cost score (if cost optimization enabled)
	if policy.CostOptimize {
		costScore := (2.0 - cluster.CostMultiplier) * 25 // Lower cost = higher score
		if policy.SpotAllowed && cluster.SpotAvailable {
			costScore += cluster.SpotDiscount * 15
		}
		score += costScore
	}

	// Preferred cluster bonus
	for _, pref := range policy.PreferredClusters {
		if cluster.ID == pref || cluster.Name == pref {
			score += 20
			break
		}
	}

	// Priority bonus (lower priority value = higher score)
	score += float64(10 - cluster.Priority)

	return score
}

// placeLowestCost places job on cheapest available cluster(s)
func (fm *FederationManager) placeLowestCost(job *FederatedJob, ranked []ClusterScore) []JobPlacement {
	var placements []JobPlacement
	remaining := job.TotalReplicas

	for _, cs := range ranked {
		if remaining <= 0 {
			break
		}

		available := cs.Cluster.Allocatable.GPUs
		if available <= 0 {
			continue
		}

		replicas := remaining
		if replicas > available {
			replicas = available
		}

		placements = append(placements, JobPlacement{
			ClusterID:   cs.Cluster.ID,
			ClusterName: cs.Cluster.Name,
			Replicas:    replicas,
			Status:      "pending",
		})

		remaining -= replicas
	}

	return placements
}

// placeSpread spreads job across multiple clusters
func (fm *FederationManager) placeSpread(job *FederatedJob, ranked []ClusterScore) []JobPlacement {
	var placements []JobPlacement
	remaining := job.TotalReplicas

	maxClusters := job.PlacementPolicy.MaxClusters
	if maxClusters == 0 {
		maxClusters = len(ranked)
	}

	// Calculate replicas per cluster
	perCluster := remaining / maxClusters
	if perCluster < 1 {
		perCluster = 1
	}

	clusterCount := 0
	for _, cs := range ranked {
		if remaining <= 0 || clusterCount >= maxClusters {
			break
		}

		available := cs.Cluster.Allocatable.GPUs
		if available < perCluster {
			continue
		}

		replicas := perCluster
		if remaining < replicas {
			replicas = remaining
		}

		placements = append(placements, JobPlacement{
			ClusterID:   cs.Cluster.ID,
			ClusterName: cs.Cluster.Name,
			Replicas:    replicas,
			Status:      "pending",
		})

		remaining -= replicas
		clusterCount++
	}

	// Place remaining on best cluster
	if remaining > 0 && len(ranked) > 0 {
		placements[0].Replicas += remaining
	}

	return placements
}

// placePack packs job into fewest clusters
func (fm *FederationManager) placePack(job *FederatedJob, ranked []ClusterScore) []JobPlacement {
	var placements []JobPlacement
	remaining := job.TotalReplicas

	for _, cs := range ranked {
		if remaining <= 0 {
			break
		}

		available := cs.Cluster.Allocatable.GPUs
		if available <= 0 {
			continue
		}

		replicas := remaining
		if replicas > available {
			replicas = available
		}

		placements = append(placements, JobPlacement{
			ClusterID:   cs.Cluster.ID,
			ClusterName: cs.Cluster.Name,
			Replicas:    replicas,
			Status:      "pending",
		})

		remaining -= replicas

		// Pack prefers fewer clusters
		if remaining > 0 && available >= remaining {
			break
		}
	}

	return placements
}

// placeFailover places on primary and designates failover cluster
func (fm *FederationManager) placeFailover(job *FederatedJob, ranked []ClusterScore) []JobPlacement {
	if len(ranked) < 2 {
		// Not enough clusters for failover, fall back to pack
		return fm.placePack(job, ranked)
	}

	// Primary placement
	placements := []JobPlacement{
		{
			ClusterID:   ranked[0].Cluster.ID,
			ClusterName: ranked[0].Cluster.Name,
			Replicas:    job.TotalReplicas,
			Status:      "pending",
		},
	}

	// Designate failover cluster (don't place yet)
	// The failover cluster is stored in job annotations
	job.Annotations["failover_cluster"] = ranked[1].Cluster.ID

	return placements
}

// SubmitFederatedJob submits a job to the federation
func (fm *FederationManager) SubmitFederatedJob(ctx context.Context, job *FederatedJob) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	// Generate ID if not provided
	if job.ID == "" {
		job.ID = fmt.Sprintf("fj-%d", time.Now().UnixNano())
	}

	job.Status = FederatedJobPending
	job.SubmittedAt = time.Now()

	if job.Labels == nil {
		job.Labels = make(map[string]string)
	}
	if job.Annotations == nil {
		job.Annotations = make(map[string]string)
	}

	fm.jobs[job.ID] = job

	return nil
}

// GetFederatedJob retrieves a federated job by ID
func (fm *FederationManager) GetFederatedJob(jobID string) (*FederatedJob, error) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	job, exists := fm.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("job %s not found", jobID)
	}

	return job, nil
}

// ListFederatedJobs lists all federated jobs
func (fm *FederationManager) ListFederatedJobs(ctx context.Context) []*FederatedJob {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	jobs := make([]*FederatedJob, 0, len(fm.jobs))
	for _, j := range fm.jobs {
		jobs = append(jobs, j)
	}

	// Sort by submission time
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].SubmittedAt.After(jobs[j].SubmittedAt)
	})

	return jobs
}

// UpdateJobPlacement updates the placement status of a job
func (fm *FederationManager) UpdateJobPlacement(ctx context.Context, jobID, clusterID, status string, localJobID string) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	job, exists := fm.jobs[jobID]
	if !exists {
		return fmt.Errorf("job %s not found", jobID)
	}

	for i, placement := range job.Placements {
		if placement.ClusterID == clusterID {
			job.Placements[i].Status = status
			job.Placements[i].JobID = localJobID

			if status == "running" && placement.StartedAt.IsZero() {
				job.Placements[i].StartedAt = time.Now()
				if job.StartedAt.IsZero() {
					job.StartedAt = time.Now()
					job.Status = FederatedJobRunning
				}
			}

			if status == "completed" || status == "failed" {
				job.Placements[i].CompletedAt = time.Now()
			}

			break
		}
	}

	// Update overall job status
	fm.updateJobStatus(job)

	return nil
}

// updateJobStatus updates the overall status of a federated job
func (fm *FederationManager) updateJobStatus(job *FederatedJob) {
	allCompleted := true
	anyRunning := false
	anyFailed := false

	for _, placement := range job.Placements {
		switch placement.Status {
		case "completed":
			// Continue
		case "running":
			allCompleted = false
			anyRunning = true
		case "failed":
			allCompleted = false
			anyFailed = true
		default:
			allCompleted = false
		}
	}

	if allCompleted {
		job.Status = FederatedJobCompleted
		job.CompletedAt = time.Now()
	} else if anyFailed {
		job.Status = FederatedJobFailed
	} else if anyRunning {
		job.Status = FederatedJobRunning
	}
}

// triggerFailover triggers failover for jobs on an unreachable cluster
func (fm *FederationManager) triggerFailover(ctx context.Context, clusterID string) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	for _, job := range fm.jobs {
		if job.Status != FederatedJobRunning {
			continue
		}

		for _, placement := range job.Placements {
			if placement.ClusterID == clusterID && placement.Status == "running" {
				// Check if failover is allowed
				if job.FailoverCount >= fm.config.MaxFailovers {
					continue
				}

				// Get failover cluster
				failoverClusterID := job.Annotations["failover_cluster"]
				if failoverClusterID == "" {
					// Find best available cluster
					eligible := fm.getEligibleClusters(job)
					if len(eligible) > 0 {
						failoverClusterID = eligible[0].ID
					}
				}

				if failoverClusterID == "" {
					continue
				}

				// Trigger failover
				job.Status = FederatedJobFailover
				job.FailoverCount++

				// Add new placement
				failoverCluster := fm.clusters[failoverClusterID]
				if failoverCluster != nil {
					job.Placements = append(job.Placements, JobPlacement{
						ClusterID:   failoverClusterID,
						ClusterName: failoverCluster.Name,
						Replicas:    placement.Replicas,
						Status:      "pending",
					})
				}

				// Callback
				if fm.onJobFailover != nil {
					fm.onJobFailover(job, clusterID, failoverClusterID)
				}
			}
		}
	}
}

// DrainCluster marks a cluster for draining (no new jobs)
func (fm *FederationManager) DrainCluster(ctx context.Context, clusterID string) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	cluster, exists := fm.clusters[clusterID]
	if !exists {
		return fmt.Errorf("cluster %s not found", clusterID)
	}

	oldStatus := cluster.Status
	cluster.Status = ClusterStatusDraining
	cluster.UpdatedAt = time.Now()

	if fm.onClusterStatusChange != nil {
		fm.onClusterStatusChange(cluster, oldStatus, ClusterStatusDraining)
	}

	return nil
}

// GetAggregatedResources returns aggregated resources across all clusters
func (fm *FederationManager) GetAggregatedResources(ctx context.Context) *AggregatedResources {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	agg := &AggregatedResources{
		Clusters:     len(fm.clusters),
		GPUsByType:   make(map[string]GPUAggregation),
		ByProvider:   make(map[string]ProviderAggregation),
		ByRegion:     make(map[string]RegionAggregation),
	}

	for _, cluster := range fm.clusters {
		// Total capacity
		agg.TotalCapacity.Nodes += cluster.Capacity.Nodes
		agg.TotalCapacity.CPUCores += cluster.Capacity.CPUCores
		agg.TotalCapacity.MemoryGB += cluster.Capacity.MemoryGB
		agg.TotalCapacity.GPUs += cluster.Capacity.GPUs
		agg.TotalCapacity.StorageTB += cluster.Capacity.StorageTB

		// Available
		agg.TotalAvailable.Nodes += cluster.Allocatable.Nodes
		agg.TotalAvailable.CPUCores += cluster.Allocatable.CPUCores
		agg.TotalAvailable.MemoryGB += cluster.Allocatable.MemoryGB
		agg.TotalAvailable.GPUs += cluster.Allocatable.GPUs
		agg.TotalAvailable.StorageTB += cluster.Allocatable.StorageTB

		// Used
		agg.TotalUsed.Nodes += cluster.Used.Nodes
		agg.TotalUsed.CPUCores += cluster.Used.CPUCores
		agg.TotalUsed.MemoryGB += cluster.Used.MemoryGB
		agg.TotalUsed.GPUs += cluster.Used.GPUs
		agg.TotalUsed.StorageTB += cluster.Used.StorageTB

		// Healthy clusters
		if cluster.Status == ClusterStatusHealthy {
			agg.HealthyClusters++
		}

		// GPU inventory by type
		for gpuType, pool := range cluster.GPUInventory {
			existing := agg.GPUsByType[gpuType]
			existing.Type = gpuType
			existing.Total += pool.Total
			existing.Available += pool.Available
			agg.GPUsByType[gpuType] = existing
		}

		// By provider
		provAgg := agg.ByProvider[cluster.Provider]
		provAgg.Provider = cluster.Provider
		provAgg.Clusters++
		provAgg.TotalGPUs += cluster.Capacity.GPUs
		provAgg.AvailableGPUs += cluster.Allocatable.GPUs
		agg.ByProvider[cluster.Provider] = provAgg

		// By region
		regAgg := agg.ByRegion[cluster.Region]
		regAgg.Region = cluster.Region
		regAgg.Clusters++
		regAgg.TotalGPUs += cluster.Capacity.GPUs
		regAgg.AvailableGPUs += cluster.Allocatable.GPUs
		agg.ByRegion[cluster.Region] = regAgg
	}

	return agg
}

// AggregatedResources represents aggregated resources across federation
type AggregatedResources struct {
	Clusters        int                           `json:"clusters"`
	HealthyClusters int                           `json:"healthy_clusters"`
	TotalCapacity   ClusterCapacity               `json:"total_capacity"`
	TotalAvailable  ClusterCapacity               `json:"total_available"`
	TotalUsed       ClusterCapacity               `json:"total_used"`
	GPUsByType      map[string]GPUAggregation     `json:"gpus_by_type"`
	ByProvider      map[string]ProviderAggregation `json:"by_provider"`
	ByRegion        map[string]RegionAggregation  `json:"by_region"`
}

// GPUAggregation holds aggregated GPU counts by type
type GPUAggregation struct {
	Type      string `json:"type"`
	Total     int    `json:"total"`
	Available int    `json:"available"`
}

// ProviderAggregation holds aggregated data by cloud provider
type ProviderAggregation struct {
	Provider      string `json:"provider"`
	Clusters      int    `json:"clusters"`
	TotalGPUs     int    `json:"total_gpus"`
	AvailableGPUs int    `json:"available_gpus"`
}

// RegionAggregation holds aggregated data by region
type RegionAggregation struct {
	Region        string `json:"region"`
	Clusters      int    `json:"clusters"`
	TotalGPUs     int    `json:"total_gpus"`
	AvailableGPUs int    `json:"available_gpus"`
}

// SetCallbacks sets event callbacks
func (fm *FederationManager) SetCallbacks(
	onClusterStatusChange func(cluster *Cluster, oldStatus, newStatus ClusterStatus),
	onJobFailover func(job *FederatedJob, fromCluster, toCluster string),
) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	fm.onClusterStatusChange = onClusterStatusChange
	fm.onJobFailover = onJobFailover
}

// Export exports federation state for backup/migration
func (fm *FederationManager) Export() ([]byte, error) {
	fm.mu.RLock()
	defer fm.mu.RUnlock()

	state := struct {
		Clusters map[string]*Cluster      `json:"clusters"`
		Jobs     map[string]*FederatedJob `json:"jobs"`
		Config   *FederationConfig        `json:"config"`
	}{
		Clusters: fm.clusters,
		Jobs:     fm.jobs,
		Config:   fm.config,
	}

	return json.Marshal(state)
}

// Import imports federation state
func (fm *FederationManager) Import(data []byte) error {
	var state struct {
		Clusters map[string]*Cluster      `json:"clusters"`
		Jobs     map[string]*FederatedJob `json:"jobs"`
		Config   *FederationConfig        `json:"config"`
	}

	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}

	fm.mu.Lock()
	defer fm.mu.Unlock()

	fm.clusters = state.Clusters
	fm.jobs = state.Jobs
	if state.Config != nil {
		fm.config = state.Config
	}

	return nil
}
