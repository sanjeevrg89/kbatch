// Package router provides multi-cluster routing capabilities
package router

import (
	"context"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/agent"
)

// RoutingEngine routes jobs across multiple clusters with cost awareness
type RoutingEngine struct {
	mu       sync.RWMutex
	clusters map[string]*ClusterState // clusterID -> state

	// Configuration
	config *EngineConfig

	// Pricing cache
	pricingCache *PricingCache
}

// EngineConfig configures the routing engine
type EngineConfig struct {
	// Scoring weights (must sum to 1.0)
	PriceWeight        float64 // Default: 0.50
	AvailabilityWeight float64 // Default: 0.25
	ReliabilityWeight  float64 // Default: 0.15
	LatencyWeight      float64 // Default: 0.10

	// Preferences
	PreferSpot         bool              // Prefer spot/preemptible instances
	PreferredProviders []string          // Preferred cloud providers
	ExcludedProviders  []string          // Excluded cloud providers
	PreferredRegions   []string          // Preferred regions
	MaxCostPerGPUHour  float64           // Maximum acceptable cost
	CloudPrefs         map[string]float64 // Provider preference scores

	// Health thresholds
	MinReliabilityScore float64       // Minimum reliability score (0-1)
	MaxQueueTime        time.Duration // Maximum acceptable queue time
	StaleThreshold      time.Duration // How long before cluster status is stale
}

// DefaultEngineConfig returns default routing engine configuration
func DefaultEngineConfig() *EngineConfig {
	return &EngineConfig{
		PriceWeight:         0.50,
		AvailabilityWeight:  0.25,
		ReliabilityWeight:   0.15,
		LatencyWeight:       0.10,
		PreferSpot:          true,
		MinReliabilityScore: 0.5,
		MaxQueueTime:        2 * time.Hour,
		StaleThreshold:      5 * time.Minute,
		CloudPrefs: map[string]float64{
			"aws":       1.0,
			"gcp":       1.0,
			"azure":     1.0,
			"coreweave": 1.2, // Slight preference for GPU-specialized cloud
		},
	}
}

// ClusterState represents the current state of a cluster
type ClusterState struct {
	ClusterID     string
	ClusterName   string
	CloudProvider string
	Region        string
	Status        string // online, offline, degraded
	LastHeartbeat time.Time
	GPUCapacity   *agent.GPUCapacity
	JobStats      *agent.JobStats
	NodeStats     *agent.NodeStats

	// Computed metrics
	ReliabilityScore float64  // 0-1 based on job success rate
	AvgQueueTime     time.Duration
	AvgJobDuration   time.Duration
	CurrentCost      float64  // Current spot/on-demand price per GPU-hour
}

// PricingCache caches pricing information
type PricingCache struct {
	mu      sync.RWMutex
	prices  map[string]float64 // clusterID -> price per GPU-hour
	updated time.Time
	ttl     time.Duration
}

// NewRoutingEngine creates a new routing engine
func NewRoutingEngine(config *EngineConfig) *RoutingEngine {
	if config == nil {
		config = DefaultEngineConfig()
	}

	return &RoutingEngine{
		clusters: make(map[string]*ClusterState),
		config:   config,
		pricingCache: &PricingCache{
			prices: make(map[string]float64),
			ttl:    5 * time.Minute,
		},
	}
}

// RoutingRequest represents a request for routing a job
type RoutingRequest struct {
	JobID       string
	GPUCount    int
	GPUType     string // e.g., "H100", "A100", empty for any
	CPUCount    int
	MemoryGB    int
	DurationSec int // Estimated duration in seconds

	// Preferences
	PreferredProvider string
	PreferredRegion   string
	MaxCostPerHour    float64
	RequireSpot       bool
	AllowSpot         bool

	// Constraints
	ExcludeClusters []string
	RequireGPUTypes []string // Must have one of these GPU types
}

// RoutingDecision represents a routing decision
type RoutingDecision struct {
	ClusterID       string    `json:"cluster_id"`
	ClusterName     string    `json:"cluster_name"`
	CloudProvider   string    `json:"cloud_provider"`
	Region          string    `json:"region"`
	Score           float64   `json:"score"`
	EstimatedCost   float64   `json:"estimated_cost"`
	EstimatedWait   time.Duration `json:"estimated_wait"`
	Reasoning       string    `json:"reasoning"`
	Alternatives    []Alternative `json:"alternatives,omitempty"`
	DecidedAt       time.Time `json:"decided_at"`
}

// Alternative represents an alternative cluster option
type Alternative struct {
	ClusterID     string  `json:"cluster_id"`
	CloudProvider string  `json:"cloud_provider"`
	Region        string  `json:"region"`
	Score         float64 `json:"score"`
	EstimatedCost float64 `json:"estimated_cost"`
	Reason        string  `json:"reason"` // Why not selected
}

// Route routes a job to the best cluster
func (e *RoutingEngine) Route(ctx context.Context, req *RoutingRequest) (*RoutingDecision, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if len(e.clusters) == 0 {
		return nil, fmt.Errorf("no clusters available")
	}

	// Score all eligible clusters
	scores := e.scoreClusters(req)
	if len(scores) == 0 {
		return nil, fmt.Errorf("no eligible clusters found matching requirements")
	}

	// Sort by score (highest first)
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	best := scores[0]

	// Build alternatives (top 3 excluding best)
	alternatives := make([]Alternative, 0, 3)
	for i := 1; i < len(scores) && i <= 3; i++ {
		alternatives = append(alternatives, Alternative{
			ClusterID:     scores[i].ClusterID,
			CloudProvider: scores[i].CloudProvider,
			Region:        scores[i].Region,
			Score:         scores[i].Score,
			EstimatedCost: scores[i].EstimatedCost,
			Reason:        scores[i].Reason,
		})
	}

	return &RoutingDecision{
		ClusterID:     best.ClusterID,
		ClusterName:   best.ClusterName,
		CloudProvider: best.CloudProvider,
		Region:        best.Region,
		Score:         best.Score,
		EstimatedCost: best.EstimatedCost,
		EstimatedWait: best.EstimatedWait,
		Reasoning:     best.Reasoning,
		Alternatives:  alternatives,
		DecidedAt:     time.Now(),
	}, nil
}

// scoredCluster represents a cluster with its computed score
type scoredCluster struct {
	ClusterID     string
	ClusterName   string
	CloudProvider string
	Region        string
	Score         float64
	EstimatedCost float64
	EstimatedWait time.Duration
	Reasoning     string
	Reason        string // For alternatives, why not selected
}

// scoreClusters scores all clusters for the given request
func (e *RoutingEngine) scoreClusters(req *RoutingRequest) []scoredCluster {
	var results []scoredCluster

	// Track ranges for normalization
	var minCost, maxCost float64 = 1e9, 0
	var maxAvailableGPU int = 1
	var maxWait time.Duration = 1 * time.Second

	// First pass: collect metrics
	eligibleClusters := make([]*ClusterState, 0)
	for _, cluster := range e.clusters {
		if !e.isEligible(cluster, req) {
			continue
		}
		eligibleClusters = append(eligibleClusters, cluster)

		if cluster.CurrentCost < minCost {
			minCost = cluster.CurrentCost
		}
		if cluster.CurrentCost > maxCost {
			maxCost = cluster.CurrentCost
		}
		if cluster.GPUCapacity != nil && cluster.GPUCapacity.AvailableGPUs > maxAvailableGPU {
			maxAvailableGPU = cluster.GPUCapacity.AvailableGPUs
		}
		if cluster.AvgQueueTime > maxWait {
			maxWait = cluster.AvgQueueTime
		}
	}

	// Second pass: compute scores
	for _, cluster := range eligibleClusters {
		scored := e.scoreCluster(cluster, req, minCost, maxCost, maxAvailableGPU, maxWait)
		results = append(results, scored)
	}

	return results
}

// isEligible checks if a cluster is eligible for the request
func (e *RoutingEngine) isEligible(cluster *ClusterState, req *RoutingRequest) bool {
	// Check if cluster is online
	if cluster.Status != "online" {
		return false
	}

	// Check if cluster heartbeat is stale
	if time.Since(cluster.LastHeartbeat) > e.config.StaleThreshold {
		return false
	}

	// Check excluded clusters
	for _, excluded := range req.ExcludeClusters {
		if cluster.ClusterID == excluded {
			return false
		}
	}

	// Check excluded providers
	for _, excluded := range e.config.ExcludedProviders {
		if cluster.CloudProvider == excluded {
			return false
		}
	}

	// Check GPU type requirements
	if len(req.RequireGPUTypes) > 0 && cluster.GPUCapacity != nil {
		hasRequiredGPU := false
		for _, required := range req.RequireGPUTypes {
			if _, ok := cluster.GPUCapacity.GPUsByType[required]; ok {
				hasRequiredGPU = true
				break
			}
		}
		if !hasRequiredGPU {
			return false
		}
	}

	// Check GPU availability
	if cluster.GPUCapacity != nil && cluster.GPUCapacity.AvailableGPUs < req.GPUCount {
		return false
	}

	// Check cost constraints
	if req.MaxCostPerHour > 0 && cluster.CurrentCost > req.MaxCostPerHour {
		return false
	}

	// Check reliability threshold
	if cluster.ReliabilityScore < e.config.MinReliabilityScore {
		return false
	}

	return true
}

// scoreCluster computes the score for a single cluster
func (e *RoutingEngine) scoreCluster(cluster *ClusterState, req *RoutingRequest, minCost, maxCost float64, maxGPU int, maxWait time.Duration) scoredCluster {
	scored := scoredCluster{
		ClusterID:     cluster.ClusterID,
		ClusterName:   cluster.ClusterName,
		CloudProvider: cluster.CloudProvider,
		Region:        cluster.Region,
		EstimatedCost: cluster.CurrentCost * float64(req.GPUCount) * float64(req.DurationSec) / 3600,
		EstimatedWait: cluster.AvgQueueTime,
	}

	// 1. Price score (lower cost = higher score)
	var priceScore float64 = 1.0
	if maxCost > minCost {
		priceScore = 1.0 - (cluster.CurrentCost-minCost)/(maxCost-minCost)
	}

	// 2. Availability score (more GPUs = higher score)
	var availScore float64 = 1.0
	if cluster.GPUCapacity != nil && maxGPU > 0 {
		availScore = float64(cluster.GPUCapacity.AvailableGPUs) / float64(maxGPU)
	}

	// 3. Reliability score (directly use cluster's reliability)
	reliabilityScore := cluster.ReliabilityScore

	// 4. Latency/wait score (lower wait = higher score)
	var latencyScore float64 = 1.0
	if maxWait > 0 {
		latencyScore = 1.0 - float64(cluster.AvgQueueTime)/float64(maxWait)
	}

	// Apply weights
	totalScore := priceScore*e.config.PriceWeight +
		availScore*e.config.AvailabilityWeight +
		reliabilityScore*e.config.ReliabilityWeight +
		latencyScore*e.config.LatencyWeight

	// Apply provider preference bonus
	if pref, ok := e.config.CloudPrefs[cluster.CloudProvider]; ok {
		totalScore *= pref
	}

	// Apply request-specific preferences
	if req.PreferredProvider != "" && cluster.CloudProvider == req.PreferredProvider {
		totalScore *= 1.1 // 10% bonus for preferred provider
	}
	if req.PreferredRegion != "" && cluster.Region == req.PreferredRegion {
		totalScore *= 1.1 // 10% bonus for preferred region
	}

	// Normalize to 0-100
	scored.Score = totalScore * 100

	// Generate reasoning
	scored.Reasoning = fmt.Sprintf(
		"Price: $%.2f/GPU-hr (%.0f%% score), Available GPUs: %d (%.0f%% score), Reliability: %.0f%%, Est. wait: %s",
		cluster.CurrentCost,
		priceScore*100,
		cluster.GPUCapacity.AvailableGPUs,
		availScore*100,
		reliabilityScore*100,
		cluster.AvgQueueTime.Round(time.Second),
	)

	return scored
}

// UpdateClusterStatus updates the status of a cluster
func (e *RoutingEngine) UpdateClusterStatus(status *agent.ClusterStatus) {
	e.mu.Lock()
	defer e.mu.Unlock()

	cluster, exists := e.clusters[status.ClusterID]
	if !exists {
		cluster = &ClusterState{
			ClusterID:        status.ClusterID,
			ReliabilityScore: 1.0, // Start with perfect reliability
		}
		e.clusters[status.ClusterID] = cluster
	}

	cluster.ClusterName = status.ClusterName
	cluster.CloudProvider = status.CloudProvider
	cluster.Region = status.Region
	cluster.Status = status.Status
	cluster.LastHeartbeat = status.LastHeartbeat
	cluster.GPUCapacity = &status.GPUCapacity
	cluster.JobStats = &status.JobStats
	cluster.NodeStats = &status.NodeStats

	// Update reliability score based on job success rate
	if status.JobStats.CompletedJobs+status.JobStats.FailedJobs > 0 {
		total := float64(status.JobStats.CompletedJobs + status.JobStats.FailedJobs)
		cluster.ReliabilityScore = float64(status.JobStats.CompletedJobs) / total
	}

	log.Printf("Updated cluster status: %s (%s/%s) - Status: %s, Available GPUs: %d",
		status.ClusterID, status.CloudProvider, status.Region, status.Status, status.GPUCapacity.AvailableGPUs)
}

// UpdateClusterPricing updates the pricing for a cluster
func (e *RoutingEngine) UpdateClusterPricing(clusterID string, pricePerGPUHour float64) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if cluster, exists := e.clusters[clusterID]; exists {
		cluster.CurrentCost = pricePerGPUHour
	}

	e.pricingCache.mu.Lock()
	e.pricingCache.prices[clusterID] = pricePerGPUHour
	e.pricingCache.updated = time.Now()
	e.pricingCache.mu.Unlock()
}

// RemoveCluster removes a cluster from the routing engine
func (e *RoutingEngine) RemoveCluster(clusterID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.clusters, clusterID)
}

// GetClusterStatus returns the status of a specific cluster
func (e *RoutingEngine) GetClusterStatus(clusterID string) (*ClusterState, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	cluster, exists := e.clusters[clusterID]
	return cluster, exists
}

// ListClusters returns all registered clusters
func (e *RoutingEngine) ListClusters() []*ClusterState {
	e.mu.RLock()
	defer e.mu.RUnlock()

	clusters := make([]*ClusterState, 0, len(e.clusters))
	for _, cluster := range e.clusters {
		clusters = append(clusters, cluster)
	}
	return clusters
}

// GetClusterCount returns the number of registered clusters
func (e *RoutingEngine) GetClusterCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.clusters)
}

// GetTotalCapacity returns total GPU capacity across all clusters
func (e *RoutingEngine) GetTotalCapacity() *agent.GPUCapacity {
	e.mu.RLock()
	defer e.mu.RUnlock()

	total := &agent.GPUCapacity{
		GPUsByType: make(map[string]int),
	}

	for _, cluster := range e.clusters {
		if cluster.GPUCapacity == nil || cluster.Status != "online" {
			continue
		}
		total.TotalGPUs += cluster.GPUCapacity.TotalGPUs
		total.AvailableGPUs += cluster.GPUCapacity.AvailableGPUs
		total.AllocatedGPUs += cluster.GPUCapacity.AllocatedGPUs

		for gpuType, count := range cluster.GPUCapacity.GPUsByType {
			total.GPUsByType[gpuType] += count
		}
	}

	return total
}
