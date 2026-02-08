package router

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/lifeiscrazy/quantumhpc/pkg/virtualkubelet"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
)

// ClusterRouter routes jobs to optimal clusters based on cost, availability, and queue depth
type ClusterRouter struct {
	providers map[string]Provider // cluster name -> provider interface
	config    *RouterConfig
}

// Provider interface for querying cluster information
type Provider interface {
	GetClusterInfo(ctx context.Context) (*virtualkubelet.ClusterInfo, error)
}

// RouterConfig contains configuration for the router
type RouterConfig struct {
	// Scoring weights (must sum to 1.0)
	GPUAvailabilityWeight float64 // Default: 0.40
	CostWeight            float64 // Default: 0.30
	QueueDepthWeight      float64 // Default: 0.20
	PreferenceWeight      float64 // Default: 0.10

	// User preferences (optional)
	PreferredCloud  string            // "aws", "gcp", or ""
	PreferredRegion string            // "us-east-1", etc.
	CloudPrefs      map[string]float64 // e.g., {"aws": 1.0, "gcp": 0.8}

	// Cost thresholds
	MaxCostPerHour float64 // Max acceptable cost per hour (0 = no limit)

	// Splitting configuration
	EnableJobSplitting bool // Allow splitting large job arrays across clouds
	MinTasksPerCluster int  // Minimum tasks to send to a cluster (default: 100)
}

// DefaultRouterConfig returns default router configuration
func DefaultRouterConfig() *RouterConfig {
	return &RouterConfig{
		GPUAvailabilityWeight: 0.40,
		CostWeight:            0.30,
		QueueDepthWeight:      0.20,
		PreferenceWeight:      0.10,
		CloudPrefs: map[string]float64{
			"aws": 1.0,
			"gcp": 1.0,
		},
		EnableJobSplitting: true,
		MinTasksPerCluster: 100,
	}
}

// NewClusterRouter creates a new cluster router
func NewClusterRouter(config *RouterConfig) *ClusterRouter {
	if config == nil {
		config = DefaultRouterConfig()
	}

	return &ClusterRouter{
		providers: make(map[string]Provider),
		config:    config,
	}
}

// RegisterProvider registers a Virtual Kubelet provider for routing
func (r *ClusterRouter) RegisterProvider(clusterName string, provider Provider) {
	r.providers[clusterName] = provider
}

// ClusterScore represents the score for a cluster
type ClusterScore struct {
	ClusterName string
	Cloud       string
	Region      string

	// Raw metrics
	AvailableGPU   int64
	GPUCostPerHour float64
	QueueDepth     int
	GPUTypes       []string

	// Normalized scores (0-1)
	AvailabilityScore float64
	CostScore         float64
	QueueScore        float64
	PreferenceScore   float64

	// Total weighted score (0-100)
	TotalScore float64

	// Reasoning
	Reason string
}

// RouteJob routes a Job to the optimal cluster
func (r *ClusterRouter) RouteJob(ctx context.Context, job *batchv1.Job) (string, error) {
	scores, err := r.ScoreClusters(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to score clusters: %w", err)
	}

	if len(scores) == 0 {
		return "", fmt.Errorf("no clusters available")
	}

	// Pick highest scoring cluster
	best := scores[0]

	// Add node selector to route to that cluster's Virtual Kubelet
	if job.Spec.Template.Spec.NodeSelector == nil {
		job.Spec.Template.Spec.NodeSelector = make(map[string]string)
	}
	job.Spec.Template.Spec.NodeSelector["type"] = "virtual-kubelet"
	job.Spec.Template.Spec.NodeSelector["quantum.io/cluster"] = best.ClusterName

	return best.ClusterName, nil
}

// RoutePod routes a single Pod to the optimal cluster
func (r *ClusterRouter) RoutePod(ctx context.Context, pod *corev1.Pod) (string, error) {
	scores, err := r.ScoreClusters(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to score clusters: %w", err)
	}

	if len(scores) == 0 {
		return "", fmt.Errorf("no clusters available")
	}

	best := scores[0]

	if pod.Spec.NodeSelector == nil {
		pod.Spec.NodeSelector = make(map[string]string)
	}
	pod.Spec.NodeSelector["type"] = "virtual-kubelet"
	pod.Spec.NodeSelector["quantum.io/cluster"] = best.ClusterName

	return best.ClusterName, nil
}

// SplitDecision represents how to split a job across clusters
type SplitDecision struct {
	ClusterName string
	Replicas    int32
	Score       float64
}

// RouteJobSetWithSplitting routes a JobSet, potentially splitting across clusters
func (r *ClusterRouter) RouteJobSetWithSplitting(ctx context.Context, totalReplicas int32) ([]SplitDecision, error) {
	scores, err := r.ScoreClusters(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to score clusters: %w", err)
	}

	if len(scores) == 0 {
		return nil, fmt.Errorf("no clusters available")
	}

	// If splitting is disabled, use only the best cluster
	if !r.config.EnableJobSplitting || totalReplicas < int32(r.config.MinTasksPerCluster*2) {
		return []SplitDecision{
			{
				ClusterName: scores[0].ClusterName,
				Replicas:    totalReplicas,
				Score:       scores[0].TotalScore,
			},
		}, nil
	}

	// Split proportionally based on available GPUs
	var totalAvailableGPU int64
	for _, score := range scores {
		totalAvailableGPU += score.AvailableGPU
	}

	decisions := make([]SplitDecision, 0)
	remainingReplicas := totalReplicas

	for _, score := range scores {
		if remainingReplicas <= 0 {
			break
		}

		// Calculate proportion
		proportion := float64(score.AvailableGPU) / float64(totalAvailableGPU)
		replicas := int32(float64(totalReplicas) * proportion)

		// Enforce minimum
		if replicas > 0 && replicas < int32(r.config.MinTasksPerCluster) {
			replicas = int32(r.config.MinTasksPerCluster)
		}

		// Don't exceed remaining
		if replicas > remainingReplicas {
			replicas = remainingReplicas
		}

		if replicas > 0 {
			decisions = append(decisions, SplitDecision{
				ClusterName: score.ClusterName,
				Replicas:    replicas,
				Score:       score.TotalScore,
			})
			remainingReplicas -= replicas
		}
	}

	// Assign any remaining replicas to the best cluster
	if remainingReplicas > 0 && len(decisions) > 0 {
		decisions[0].Replicas += remainingReplicas
	}

	return decisions, nil
}

// ScoreClusters scores all registered clusters and returns them sorted by score (highest first)
func (r *ClusterRouter) ScoreClusters(ctx context.Context) ([]ClusterScore, error) {
	if len(r.providers) == 0 {
		return nil, fmt.Errorf("no providers registered")
	}

	scores := make([]ClusterScore, 0, len(r.providers))
	var maxAvailableGPU int64 = 1
	var minCost, maxCost float64 = math.MaxFloat64, 0
	var maxQueueDepth int = 1

	// Collect cluster info
	clusterInfos := make([]*virtualkubelet.ClusterInfo, 0, len(r.providers))
	for clusterName, provider := range r.providers {
		info, err := provider.GetClusterInfo(ctx)
		if err != nil {
			// Skip clusters that are unavailable
			continue
		}
		info.Name = clusterName
		clusterInfos = append(clusterInfos, info)

		// Track ranges for normalization
		if info.AvailableGPU > maxAvailableGPU {
			maxAvailableGPU = info.AvailableGPU
		}
		if info.GPUCostPerHour < minCost {
			minCost = info.GPUCostPerHour
		}
		if info.GPUCostPerHour > maxCost {
			maxCost = info.GPUCostPerHour
		}
		if info.QueueDepth > maxQueueDepth {
			maxQueueDepth = info.QueueDepth
		}
	}

	if len(clusterInfos) == 0 {
		return nil, fmt.Errorf("no clusters available")
	}

	// Score each cluster
	for _, info := range clusterInfos {
		score := ClusterScore{
			ClusterName:    info.Name,
			Cloud:          info.Cloud,
			Region:         info.Region,
			AvailableGPU:   info.AvailableGPU,
			GPUCostPerHour: info.GPUCostPerHour,
			QueueDepth:     info.QueueDepth,
			GPUTypes:       info.GPUTypes,
		}

		// 1. Availability score (more GPUs = higher score)
		score.AvailabilityScore = float64(info.AvailableGPU) / float64(maxAvailableGPU)

		// 2. Cost score (lower cost = higher score)
		// Inverse: cheap is good
		if maxCost > minCost {
			score.CostScore = 1.0 - ((info.GPUCostPerHour - minCost) / (maxCost - minCost))
		} else {
			score.CostScore = 1.0
		}

		// 3. Queue score (lower queue depth = higher score)
		if maxQueueDepth > 0 {
			score.QueueScore = 1.0 - (float64(info.QueueDepth) / float64(maxQueueDepth))
		} else {
			score.QueueScore = 1.0
		}

		// 4. Preference score
		if pref, ok := r.config.CloudPrefs[info.Cloud]; ok {
			score.PreferenceScore = pref
		} else {
			score.PreferenceScore = 0.5
		}

		// Calculate total weighted score (0-100)
		score.TotalScore = (score.AvailabilityScore * r.config.GPUAvailabilityWeight +
			score.CostScore * r.config.CostWeight +
			score.QueueScore * r.config.QueueDepthWeight +
			score.PreferenceScore * r.config.PreferenceWeight) * 100

		// Generate reasoning
		score.Reason = fmt.Sprintf("Availability: %.0f%%, Cost: $%.2f/hr (%.0f%% score), Queue: %d (%.0f%% score)",
			score.AvailabilityScore*100,
			info.GPUCostPerHour,
			score.CostScore*100,
			info.QueueDepth,
			score.QueueScore*100)

		// Check cost threshold
		if r.config.MaxCostPerHour > 0 && info.GPUCostPerHour > r.config.MaxCostPerHour {
			score.TotalScore = 0
			score.Reason = fmt.Sprintf("Exceeds max cost (%.2f > %.2f)", info.GPUCostPerHour, r.config.MaxCostPerHour)
		}

		scores = append(scores, score)
	}

	// Sort by total score (highest first)
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].TotalScore > scores[j].TotalScore
	})

	return scores, nil
}

// GetBestCluster returns the name of the best cluster
func (r *ClusterRouter) GetBestCluster(ctx context.Context) (string, error) {
	scores, err := r.ScoreClusters(ctx)
	if err != nil {
		return "", err
	}
	if len(scores) == 0 {
		return "", fmt.Errorf("no clusters available")
	}
	return scores[0].ClusterName, nil
}
