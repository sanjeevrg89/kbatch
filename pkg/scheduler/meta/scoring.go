// Package meta provides the unified meta-scheduler for Quantum.
//
// This file implements multi-factor scoring for cluster and backend selection.
// The scoring system considers:
//   - Resource availability (GPU, CPU, memory)
//   - Cost efficiency (spot pricing, reserved capacity)
//   - Latency and queue wait times
//   - Topology and affinity requirements
//   - Historical performance
package meta

import (
	"math"
	"time"
)

// ScoringConfig configures the multi-factor scoring weights
type ScoringConfig struct {
	// Weights for different scoring factors (should sum to 1.0)
	CapacityWeight    float64 `json:"capacity_weight"`     // Resource availability
	CostWeight        float64 `json:"cost_weight"`         // Cost efficiency
	LatencyWeight     float64 `json:"latency_weight"`      // Queue wait time
	ReliabilityWeight float64 `json:"reliability_weight"`  // Historical success rate
	AffinityWeight    float64 `json:"affinity_weight"`     // Topology/affinity match
	LoadBalanceWeight float64 `json:"load_balance_weight"` // Spread across clusters

	// Thresholds
	MinAcceptableScore float64 `json:"min_acceptable_score"` // Reject below this
	SpotDiscountFactor float64 `json:"spot_discount_factor"` // Weight for spot pricing
}

// DefaultScoringConfig returns production-ready defaults
func DefaultScoringConfig() *ScoringConfig {
	return &ScoringConfig{
		CapacityWeight:     0.30, // 30% weight on resource availability
		CostWeight:         0.25, // 25% weight on cost
		LatencyWeight:      0.20, // 20% weight on queue time
		ReliabilityWeight:  0.15, // 15% weight on reliability
		AffinityWeight:     0.05, // 5% weight on affinity
		LoadBalanceWeight:  0.05, // 5% weight on load balancing
		MinAcceptableScore: 0.30, // Reject clusters scoring below 30%
		SpotDiscountFactor: 0.40, // Spot instances get 40% cost reduction
	}
}

// ClusterScore represents a scored cluster for scheduling
type ClusterScore struct {
	// Cluster identification
	ClusterID   string `json:"cluster_id"`
	ClusterName string `json:"cluster_name"`
	Backend     SchedulerBackend `json:"backend"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`

	// Resource capacity
	TotalGPUs       int `json:"total_gpus"`
	AvailableGPUs   int `json:"available_gpus"`
	RequestedGPUs   int `json:"requested_gpus"`

	// Cost information
	HourlyCost       float64 `json:"hourly_cost"`
	EstimatedJobCost float64 `json:"estimated_job_cost"`
	SpotAvailable    bool    `json:"spot_available"`
	SpotCost         float64 `json:"spot_cost"`

	// Queue information
	QueueDepth       int           `json:"queue_depth"`
	EstimatedWait    time.Duration `json:"estimated_wait"`
	AvgJobDuration   time.Duration `json:"avg_job_duration"`

	// Reliability metrics
	SuccessRate    float64 `json:"success_rate"`    // 0.0-1.0
	AvgCompletionTime time.Duration `json:"avg_completion_time"`
	RecentFailures int     `json:"recent_failures"`

	// Affinity
	TopologyMatch   bool `json:"topology_match"`
	RegionMatch     bool `json:"region_match"`
	GPUTypeMatch    bool `json:"gpu_type_match"`

	// Final scores
	CapacityScore    float64 `json:"capacity_score"`
	CostScore        float64 `json:"cost_score"`
	LatencyScore     float64 `json:"latency_score"`
	ReliabilityScore float64 `json:"reliability_score"`
	AffinityScore    float64 `json:"affinity_score"`
	LoadBalanceScore float64 `json:"load_balance_score"`
	TotalScore       float64 `json:"total_score"`

	// Selection reason
	Reason string `json:"reason"`
}

// Scorer calculates multi-factor scores for clusters
type Scorer struct {
	config *ScoringConfig
}

// NewScorer creates a new scorer with the given config
func NewScorer(config *ScoringConfig) *Scorer {
	if config == nil {
		config = DefaultScoringConfig()
	}
	return &Scorer{config: config}
}

// ScoreCluster calculates all scores for a cluster
func (s *Scorer) ScoreCluster(
	cluster *ClusterScore,
	workload *WorkloadCharacteristics,
	allClusters []*ClusterScore,
) {
	// Calculate individual scores
	cluster.CapacityScore = s.calculateCapacityScore(cluster, workload)
	cluster.CostScore = s.calculateCostScore(cluster, workload)
	cluster.LatencyScore = s.calculateLatencyScore(cluster, workload)
	cluster.ReliabilityScore = s.calculateReliabilityScore(cluster)
	cluster.AffinityScore = s.calculateAffinityScore(cluster, workload)
	cluster.LoadBalanceScore = s.calculateLoadBalanceScore(cluster, allClusters)

	// Calculate weighted total
	cluster.TotalScore =
		cluster.CapacityScore * s.config.CapacityWeight +
		cluster.CostScore * s.config.CostWeight +
		cluster.LatencyScore * s.config.LatencyWeight +
		cluster.ReliabilityScore * s.config.ReliabilityWeight +
		cluster.AffinityScore * s.config.AffinityWeight +
		cluster.LoadBalanceScore * s.config.LoadBalanceWeight

	// Generate reason
	cluster.Reason = s.generateReason(cluster)
}

// calculateCapacityScore scores based on resource availability
func (s *Scorer) calculateCapacityScore(cluster *ClusterScore, workload *WorkloadCharacteristics) float64 {
	if cluster.AvailableGPUs < workload.GPUCount {
		return 0.0 // Cannot satisfy requirement
	}

	// Calculate how well the cluster can handle the request
	// Score higher if cluster has headroom but penalize excessive capacity (wasteful)

	ratio := float64(workload.GPUCount) / float64(cluster.AvailableGPUs)

	// Sweet spot is 50-80% utilization
	if ratio >= 0.5 && ratio <= 0.8 {
		return 1.0
	} else if ratio < 0.5 {
		// Underutilization - still good but not optimal
		return 0.8 + (ratio * 0.4)
	} else {
		// Near capacity - risky
		return 1.0 - ((ratio - 0.8) * 2.5)
	}
}

// calculateCostScore scores based on cost efficiency
func (s *Scorer) calculateCostScore(cluster *ClusterScore, workload *WorkloadCharacteristics) float64 {
	if cluster.HourlyCost <= 0 {
		return 0.5 // Unknown cost, neutral score
	}

	// Calculate estimated job cost
	estimatedHours := workload.EstimatedDuration.Hours()
	if estimatedHours <= 0 {
		estimatedHours = 1.0 // Default 1 hour
	}

	baseCost := cluster.HourlyCost * float64(workload.GPUCount) * estimatedHours

	// Apply spot discount if available and workload is preemptible
	if cluster.SpotAvailable && workload.Preemptible {
		cluster.EstimatedJobCost = baseCost * s.config.SpotDiscountFactor
	} else {
		cluster.EstimatedJobCost = baseCost
	}

	// Score inversely proportional to cost
	// Normalize against expected cost range (assume $1-100 per GPU-hour)
	normalizedCost := cluster.EstimatedJobCost / (100.0 * float64(workload.GPUCount) * estimatedHours)

	score := 1.0 - math.Min(normalizedCost, 1.0)
	return math.Max(0.0, score)
}

// calculateLatencyScore scores based on queue wait time
func (s *Scorer) calculateLatencyScore(cluster *ClusterScore, workload *WorkloadCharacteristics) float64 {
	if cluster.QueueDepth == 0 {
		return 1.0 // No queue, immediate start
	}

	// Penalize long queue waits
	// Assume 1 hour wait is acceptable, 4+ hours is very bad
	maxAcceptableWait := 1 * time.Hour
	veryBadWait := 4 * time.Hour

	if cluster.EstimatedWait <= maxAcceptableWait {
		// Linear degradation within acceptable range
		ratio := float64(cluster.EstimatedWait) / float64(maxAcceptableWait)
		return 1.0 - (ratio * 0.3) // Score 0.7-1.0
	} else if cluster.EstimatedWait <= veryBadWait {
		// Steeper degradation
		ratio := float64(cluster.EstimatedWait-maxAcceptableWait) / float64(veryBadWait-maxAcceptableWait)
		return 0.7 - (ratio * 0.5) // Score 0.2-0.7
	} else {
		// Very long wait
		return 0.1
	}
}

// calculateReliabilityScore scores based on historical reliability
func (s *Scorer) calculateReliabilityScore(cluster *ClusterScore) float64 {
	// Start with success rate
	score := cluster.SuccessRate

	// Penalize recent failures
	if cluster.RecentFailures > 0 {
		penalty := math.Min(float64(cluster.RecentFailures) * 0.1, 0.5)
		score -= penalty
	}

	return math.Max(0.0, score)
}

// calculateAffinityScore scores based on topology and affinity requirements
func (s *Scorer) calculateAffinityScore(cluster *ClusterScore, workload *WorkloadCharacteristics) float64 {
	score := 0.0
	maxScore := 3.0

	// GPU type match
	if cluster.GPUTypeMatch {
		score += 1.0
	}

	// Region match
	if cluster.RegionMatch {
		score += 1.0
	}

	// Topology match (for large jobs requiring specific interconnect)
	if workload.RequiresGangScheduling && cluster.TopologyMatch {
		score += 1.0
	} else if !workload.RequiresGangScheduling {
		score += 0.5 // Neutral if not required
	}

	return score / maxScore
}

// calculateLoadBalanceScore scores to spread load across clusters
func (s *Scorer) calculateLoadBalanceScore(cluster *ClusterScore, allClusters []*ClusterScore) float64 {
	if len(allClusters) <= 1 {
		return 1.0 // Only one cluster, no balancing needed
	}

	// Calculate current utilization
	utilization := 1.0 - (float64(cluster.AvailableGPUs) / float64(max(cluster.TotalGPUs, 1)))

	// Find average utilization across all clusters
	totalUtil := 0.0
	for _, c := range allClusters {
		totalUtil += 1.0 - (float64(c.AvailableGPUs) / float64(max(c.TotalGPUs, 1)))
	}
	avgUtil := totalUtil / float64(len(allClusters))

	// Score higher if this cluster is less utilized than average
	// This encourages spreading load
	if utilization < avgUtil {
		return 1.0 - (utilization * 0.5)
	} else {
		return 0.5 - ((utilization - avgUtil) * 0.5)
	}
}

// generateReason generates a human-readable reason for the score
func (s *Scorer) generateReason(cluster *ClusterScore) string {
	if cluster.TotalScore >= 0.8 {
		return "Excellent match: high capacity, good cost, low latency"
	} else if cluster.TotalScore >= 0.6 {
		if cluster.CostScore > 0.7 {
			return "Good match: cost-effective option"
		} else if cluster.CapacityScore > 0.7 {
			return "Good match: adequate capacity"
		}
		return "Good match: balanced option"
	} else if cluster.TotalScore >= s.config.MinAcceptableScore {
		if cluster.LatencyScore < 0.5 {
			return "Acceptable: long queue wait expected"
		} else if cluster.ReliabilityScore < 0.5 {
			return "Acceptable: reliability concerns"
		}
		return "Acceptable: limited resources"
	}
	return "Below threshold: not recommended"
}

// SelectBestCluster selects the best cluster from scored options
func (s *Scorer) SelectBestCluster(clusters []*ClusterScore) (*ClusterScore, error) {
	if len(clusters) == 0 {
		return nil, nil
	}

	var best *ClusterScore
	for _, c := range clusters {
		if c.TotalScore < s.config.MinAcceptableScore {
			continue // Skip unacceptable clusters
		}
		if best == nil || c.TotalScore > best.TotalScore {
			best = c
		}
	}

	return best, nil
}

// RankClusters returns clusters sorted by score (highest first)
func (s *Scorer) RankClusters(clusters []*ClusterScore) []*ClusterScore {
	// Simple bubble sort (for small cluster counts)
	result := make([]*ClusterScore, len(clusters))
	copy(result, clusters)

	for i := 0; i < len(result)-1; i++ {
		for j := 0; j < len(result)-i-1; j++ {
			if result[j].TotalScore < result[j+1].TotalScore {
				result[j], result[j+1] = result[j+1], result[j]
			}
		}
	}

	return result
}

// max returns the maximum of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ScoreBackends scores different scheduling backends for a workload
func (s *Scorer) ScoreBackends(workload *WorkloadCharacteristics, available []SchedulerBackend) map[SchedulerBackend]float64 {
	scores := make(map[SchedulerBackend]float64)

	for _, backend := range available {
		scores[backend] = s.scoreBackend(backend, workload)
	}

	return scores
}

// scoreBackend calculates a score for a specific backend
func (s *Scorer) scoreBackend(backend SchedulerBackend, workload *WorkloadCharacteristics) float64 {
	score := 0.5 // Base score

	switch backend {
	case BackendSlurm:
		// Best for large training
		if workload.GPUCount >= 256 {
			score += 0.4 // Large jobs strongly prefer Slurm
		} else if workload.GPUCount >= 64 {
			score += 0.2
		}
		if workload.RequiresTopologyAware {
			score += 0.1
		}
		if workload.EstimatedDuration > 24*time.Hour {
			score += 0.1 // Long jobs benefit from Slurm checkpointing
		}

	case BackendVolcano:
		// Best for gang scheduling on K8s
		if workload.RequiresGangScheduling && workload.GPUCount < 256 {
			score += 0.3
		}
		if workload.GPUCount >= 32 && workload.GPUCount < 256 {
			score += 0.2
		}

	case BackendKueue:
		// Best for batch/queue workloads
		if workload.Class == ClassETL || workload.Class == ClassSmallTraining {
			score += 0.3
		}
		if workload.GPUCount < 64 {
			score += 0.2
		}

	case BackendNativeK8s:
		// Best for inference
		if workload.Class == ClassRealtimeInference ||
		   workload.Class == ClassBatchInference ||
		   workload.Class == ClassStreamInference {
			score += 0.4
		}
		// Good for stateless workloads
		if workload.Preemptible {
			score += 0.1
		}

	case BackendArmada:
		// Best for multi-cluster batch
		if len(workload.PreferredClusters) > 1 {
			score += 0.3
		}
		// Good for large batch queues
		if workload.Class == ClassETL {
			score += 0.2
		}
	}

	return math.Min(1.0, score)
}

// BestBackend returns the best backend for a workload
func (s *Scorer) BestBackend(workload *WorkloadCharacteristics, available []SchedulerBackend) SchedulerBackend {
	scores := s.ScoreBackends(workload, available)

	var best SchedulerBackend
	bestScore := 0.0

	for backend, score := range scores {
		if score > bestScore {
			best = backend
			bestScore = score
		}
	}

	return best
}
