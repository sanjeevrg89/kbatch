// Package multikueue provides cross-cluster job dispatch using Multi-Kueue
package multikueue

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// Dispatcher handles cross-cluster job dispatch
type Dispatcher struct {
	clusters      map[string]*Cluster
	policy        *AdmissionPolicy
	mu            sync.RWMutex
	statusCache   map[string]*WorkloadStatus
	healthChecker *HealthChecker
}

// NewDispatcher creates a new multi-cluster dispatcher
func NewDispatcher(policy *AdmissionPolicy) *Dispatcher {
	d := &Dispatcher{
		clusters:    make(map[string]*Cluster),
		policy:      policy,
		statusCache: make(map[string]*WorkloadStatus),
	}

	d.healthChecker = NewHealthChecker(d)

	return d
}

// RegisterCluster registers a cluster for dispatch
func (d *Dispatcher) RegisterCluster(cluster *Cluster) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, exists := d.clusters[cluster.Name]; exists {
		return fmt.Errorf("cluster %s already registered", cluster.Name)
	}

	cluster.Status.Phase = ClusterPhaseUnknown
	cluster.Status.LastHeartbeat = time.Now()
	d.clusters[cluster.Name] = cluster

	return nil
}

// UnregisterCluster removes a cluster from dispatch
func (d *Dispatcher) UnregisterCluster(name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, exists := d.clusters[name]; !exists {
		return fmt.Errorf("cluster %s not found", name)
	}

	delete(d.clusters, name)
	return nil
}

// GetClusters returns all registered clusters
func (d *Dispatcher) GetClusters() []*Cluster {
	d.mu.RLock()
	defer d.mu.RUnlock()

	clusters := make([]*Cluster, 0, len(d.clusters))
	for _, c := range d.clusters {
		clusters = append(clusters, c)
	}
	return clusters
}

// Dispatch decides which cluster to dispatch a job to
func (d *Dispatcher) Dispatch(ctx context.Context, req *DispatchRequest) (*DispatchDecision, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if len(d.clusters) == 0 {
		return nil, fmt.Errorf("no clusters available for dispatch")
	}

	// Score all clusters
	scores := d.scoreAllClusters(req)

	// Filter out disqualified clusters
	qualified := make([]ClusterScore, 0)
	for _, s := range scores {
		if !s.Disqualified {
			qualified = append(qualified, s)
		}
	}

	if len(qualified) == 0 {
		reasons := make([]string, 0)
		for _, s := range scores {
			if s.Disqualified {
				reasons = append(reasons, fmt.Sprintf("%s: %s", s.ClusterName, s.Reason))
			}
		}
		return nil, fmt.Errorf("no clusters qualified: %v", reasons)
	}

	// Sort by score (highest first)
	sort.Slice(qualified, func(i, j int) bool {
		return qualified[i].Score > qualified[j].Score
	})

	best := qualified[0]
	cluster := d.clusters[best.ClusterName]

	decision := &DispatchDecision{
		ClusterName:   best.ClusterName,
		Cloud:         cluster.Cloud,
		Region:        cluster.Region,
		Score:         best.Score,
		EstimatedCost: best.EstimatedCost,
		EstimatedWait: best.EstimatedWait,
		UseSpot:       req.Preferences.SpotTolerance > 0.5,
		Reasons:       d.buildReasons(best, req),
		Alternatives:  qualified[1:min(4, len(qualified))], // Top 3 alternatives
	}

	return decision, nil
}

// scoreAllClusters scores all clusters for a request
func (d *Dispatcher) scoreAllClusters(req *DispatchRequest) []ClusterScore {
	scores := make([]ClusterScore, 0, len(d.clusters))

	for _, cluster := range d.clusters {
		score := d.scoreCluster(cluster, req)
		scores = append(scores, score)
	}

	return scores
}

// scoreCluster scores a single cluster for a request
func (d *Dispatcher) scoreCluster(cluster *Cluster, req *DispatchRequest) ClusterScore {
	score := ClusterScore{
		ClusterName: cluster.Name,
		Cloud:       cluster.Cloud,
	}

	// Check hard constraints
	if disqualified, reason := d.checkConstraints(cluster, req); disqualified {
		score.Disqualified = true
		score.Reason = reason
		return score
	}

	// Calculate individual scores
	weights := req.Preferences.Weights
	if weights.Cost == 0 && weights.QueueTime == 0 {
		weights = DefaultWeights()
	}

	// Cost score (lower is better, normalized to 0-1)
	costPerHour := d.estimateCostPerHour(cluster, req.Resources)
	score.EstimatedCost = costPerHour * req.Resources.Duration.Hours()
	maxCost := 100.0 // Normalize against $100/hour
	score.CostScore = 1 - math.Min(costPerHour/maxCost, 1)

	// Speed score (queue depth affects this)
	queueRatio := float64(cluster.Status.QueueDepth) / float64(max(cluster.Resources.TotalGPUs, 1))
	score.SpeedScore = 1 - math.Min(queueRatio, 1)
	score.EstimatedWait = time.Duration(cluster.Status.PendingJobs*5) * time.Minute

	// Availability score (based on available resources)
	gpuAvailRatio := float64(cluster.Resources.AvailableGPUs) / float64(max(cluster.Resources.TotalGPUs, 1))
	score.AvailScore = gpuAvailRatio * cluster.Status.HealthScore

	// Data locality score
	localityScore := 0.0
	if req.Constraints.DataLocality != "" && req.Constraints.DataLocality == cluster.Name {
		localityScore = 1.0
	}

	// Combine scores
	score.Score = weights.Cost*score.CostScore +
		weights.QueueTime*score.SpeedScore +
		weights.Availability*score.AvailScore +
		weights.DataLocality*localityScore +
		weights.HealthScore*cluster.Status.HealthScore

	// Boost for preferred clouds
	for _, preferred := range req.Preferences.PreferredClouds {
		if cluster.Cloud == preferred {
			score.Score *= 1.1 // 10% boost
			break
		}
	}

	return score
}

// checkConstraints checks if a cluster meets hard constraints
func (d *Dispatcher) checkConstraints(cluster *Cluster, req *DispatchRequest) (bool, string) {
	constraints := req.Constraints

	// Check allowed clouds
	if len(constraints.AllowedClouds) > 0 {
		allowed := false
		for _, cloud := range constraints.AllowedClouds {
			if cluster.Cloud == cloud {
				allowed = true
				break
			}
		}
		if !allowed {
			return true, fmt.Sprintf("cloud %s not in allowed list", cluster.Cloud)
		}
	}

	// Check allowed regions
	if len(constraints.AllowedRegions) > 0 {
		allowed := false
		for _, region := range constraints.AllowedRegions {
			if cluster.Region == region {
				allowed = true
				break
			}
		}
		if !allowed {
			return true, fmt.Sprintf("region %s not in allowed list", cluster.Region)
		}
	}

	// Check allowed clusters
	if len(constraints.AllowedClusters) > 0 {
		allowed := false
		for _, name := range constraints.AllowedClusters {
			if cluster.Name == name {
				allowed = true
				break
			}
		}
		if !allowed {
			return true, "cluster not in allowed list"
		}
	}

	// Check excluded clusters
	for _, name := range constraints.ExcludedClusters {
		if cluster.Name == name {
			return true, "cluster is excluded"
		}
	}

	// Check required labels
	for key, value := range constraints.RequiredLabels {
		if cluster.Labels[key] != value {
			return true, fmt.Sprintf("missing required label %s=%s", key, value)
		}
	}

	// Check health
	if cluster.Status.Phase == ClusterPhaseUnreachable {
		return true, "cluster is unreachable"
	}

	// Check resource availability
	if cluster.Resources.AvailableGPUs < req.Resources.GPUs {
		// Check if cluster can scale
		if cluster.Resources.TotalGPUs < req.Resources.GPUs {
			return true, fmt.Sprintf("insufficient GPU capacity: need %d, max %d",
				req.Resources.GPUs, cluster.Resources.TotalGPUs)
		}
		// Cluster can scale, don't disqualify but lower score
	}

	// Check GPU type availability
	if req.Resources.GPUType != "" {
		found := false
		for _, gpu := range cluster.Resources.GPUTypes {
			if gpu.Type == req.Resources.GPUType {
				found = true
				break
			}
		}
		if !found {
			return true, fmt.Sprintf("GPU type %s not available", req.Resources.GPUType)
		}
	}

	// Check max cost constraint
	if constraints.MaxCostPerHour > 0 {
		cost := d.estimateCostPerHour(cluster, req.Resources)
		if cost > constraints.MaxCostPerHour {
			return true, fmt.Sprintf("cost $%.2f/hr exceeds max $%.2f/hr",
				cost, constraints.MaxCostPerHour)
		}
	}

	// Check special requirements
	if req.Resources.NVLinkRequired && !cluster.Resources.HasNVLink {
		return true, "NVLink required but not available"
	}

	if req.Resources.RDMARequired && !cluster.Resources.HasInfiniBand && !cluster.Resources.HasEFA {
		return true, "RDMA required but no InfiniBand/EFA available"
	}

	return false, ""
}

// estimateCostPerHour estimates the hourly cost for a workload on a cluster
func (d *Dispatcher) estimateCostPerHour(cluster *Cluster, resources ResourceRequest) float64 {
	var cost float64

	// GPU cost
	gpuRate, ok := cluster.Pricing.GPUHourlyRate[resources.GPUType]
	if !ok {
		// Use average if specific type not found
		gpuRate = 2.0 // Default $2/GPU/hour
		for _, rate := range cluster.Pricing.GPUHourlyRate {
			gpuRate = rate
			break
		}
	}
	cost += gpuRate * float64(resources.GPUs)

	// CPU cost
	cost += cluster.Pricing.CPUHourlyRate * float64(resources.CPUs)

	// Memory cost
	cost += cluster.Pricing.MemoryHourlyRate * float64(resources.Memory)

	return cost
}

// buildReasons builds a list of reasons for the dispatch decision
func (d *Dispatcher) buildReasons(score ClusterScore, req *DispatchRequest) []string {
	reasons := make([]string, 0)

	cluster := d.clusters[score.ClusterName]

	reasons = append(reasons, fmt.Sprintf("Score: %.2f", score.Score))
	reasons = append(reasons, fmt.Sprintf("Estimated cost: $%.2f", score.EstimatedCost))
	reasons = append(reasons, fmt.Sprintf("Estimated wait: %s", score.EstimatedWait))

	if score.CostScore > 0.7 {
		reasons = append(reasons, "Low cost option")
	}
	if score.SpeedScore > 0.7 {
		reasons = append(reasons, "Low queue depth")
	}
	if score.AvailScore > 0.7 {
		reasons = append(reasons, "High availability")
	}

	for _, preferred := range req.Preferences.PreferredClouds {
		if cluster.Cloud == preferred {
			reasons = append(reasons, fmt.Sprintf("Preferred cloud: %s", preferred))
			break
		}
	}

	if req.Constraints.DataLocality != "" && req.Constraints.DataLocality == cluster.Name {
		reasons = append(reasons, "Data locality match")
	}

	return reasons
}

// GetWorkloadStatus returns the status of a dispatched workload
func (d *Dispatcher) GetWorkloadStatus(ctx context.Context, jobID string) (*WorkloadStatus, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	status, ok := d.statusCache[jobID]
	if !ok {
		return nil, fmt.Errorf("workload %s not found", jobID)
	}

	return status, nil
}

// UpdateClusterStatus updates the status of a cluster
func (d *Dispatcher) UpdateClusterStatus(name string, status ClusterStatus) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	cluster, ok := d.clusters[name]
	if !ok {
		return fmt.Errorf("cluster %s not found", name)
	}

	cluster.Status = status
	cluster.Status.LastHeartbeat = time.Now()

	return nil
}

// UpdateClusterResources updates the resources of a cluster
func (d *Dispatcher) UpdateClusterResources(name string, resources ClusterResources) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	cluster, ok := d.clusters[name]
	if !ok {
		return fmt.Errorf("cluster %s not found", name)
	}

	cluster.Resources = resources

	return nil
}

// Start starts background processes
func (d *Dispatcher) Start(ctx context.Context) error {
	// Start health checker
	go d.healthChecker.Run(ctx)

	return nil
}

// Stop stops the dispatcher
func (d *Dispatcher) Stop() {
	// Cleanup
}

// HealthChecker periodically checks cluster health
type HealthChecker struct {
	dispatcher *Dispatcher
	interval   time.Duration
}

// NewHealthChecker creates a new health checker
func NewHealthChecker(dispatcher *Dispatcher) *HealthChecker {
	return &HealthChecker{
		dispatcher: dispatcher,
		interval:   30 * time.Second,
	}
}

// Run runs the health checker
func (h *HealthChecker) Run(ctx context.Context) {
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.checkAllClusters(ctx)
		}
	}
}

func (h *HealthChecker) checkAllClusters(ctx context.Context) {
	clusters := h.dispatcher.GetClusters()

	for _, cluster := range clusters {
		// Check if cluster is reachable
		// In a real implementation, this would ping the cluster's API server

		// Update status based on last heartbeat
		if time.Since(cluster.Status.LastHeartbeat) > 2*time.Minute {
			h.dispatcher.UpdateClusterStatus(cluster.Name, ClusterStatus{
				Phase:   ClusterPhaseUnreachable,
				Message: "No heartbeat received",
			})
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
