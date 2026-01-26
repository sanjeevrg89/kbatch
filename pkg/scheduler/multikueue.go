// Package scheduler provides MultiKueue support for cross-cluster workload distribution.
// Enables automatic workload placement across multiple Kubernetes clusters.
package scheduler

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// MultiKueueConfig configures MultiKueue
type MultiKueueConfig struct {
	Enabled              bool          `json:"enabled"`
	AdmissionCheckName   string        `json:"admission_check_name"`
	WorkerClusters       []WorkerCluster `json:"worker_clusters"`
	DefaultClusterQueue  string        `json:"default_cluster_queue"`
	DispatchStrategy     DispatchStrategy `json:"dispatch_strategy"`
	CrossClusterPreemption bool        `json:"cross_cluster_preemption"`
}

// WorkerCluster represents a worker cluster in MultiKueue
type WorkerCluster struct {
	Name            string            `json:"name"`
	KubeConfig      string            `json:"kubeconfig"`
	Region          string            `json:"region"`
	Provider        string            `json:"provider"`
	Priority        int               `json:"priority"`       // Lower = higher priority
	Weight          int               `json:"weight"`         // For weighted dispatch
	Labels          map[string]string `json:"labels"`
	Capacity        ClusterResourceCapacity `json:"capacity"`
	Status          ClusterConnectionStatus `json:"status"`
	LastHealthCheck time.Time         `json:"last_health_check"`
}

// ClusterResourceCapacity represents cluster resource capacity
type ClusterResourceCapacity struct {
	TotalCPU      int64   `json:"total_cpu"`       // Millicores
	TotalMemory   int64   `json:"total_memory"`    // Bytes
	TotalGPUs     int     `json:"total_gpus"`
	AvailableCPU  int64   `json:"available_cpu"`
	AvailableMemory int64 `json:"available_memory"`
	AvailableGPUs int     `json:"available_gpus"`
	GPUTypes      map[string]int `json:"gpu_types"` // GPU type -> count
}

// ClusterConnectionStatus represents cluster connection status
type ClusterConnectionStatus string

const (
	ClusterConnected    ClusterConnectionStatus = "connected"
	ClusterDisconnected ClusterConnectionStatus = "disconnected"
	ClusterDegraded     ClusterConnectionStatus = "degraded"
)

// DispatchStrategy defines how workloads are dispatched across clusters
type DispatchStrategy string

const (
	// StrategyLeastLoaded dispatches to cluster with most available resources
	StrategyLeastLoaded DispatchStrategy = "least-loaded"

	// StrategyRoundRobin dispatches in round-robin fashion
	StrategyRoundRobin DispatchStrategy = "round-robin"

	// StrategyWeighted dispatches based on cluster weights
	StrategyWeighted DispatchStrategy = "weighted"

	// StrategyCostOptimized dispatches to cheapest cluster
	StrategyCostOptimized DispatchStrategy = "cost-optimized"

	// StrategyLatencyOptimized dispatches to closest cluster
	StrategyLatencyOptimized DispatchStrategy = "latency-optimized"

	// StrategyResourceFit dispatches to cluster that best fits the workload
	StrategyResourceFit DispatchStrategy = "resource-fit"
)

// AdmissionCheck represents a Kueue AdmissionCheck for MultiKueue
type AdmissionCheck struct {
	Name               string   `json:"name"`
	ControllerName     string   `json:"controller_name"`
	RetryDelayMinutes  int      `json:"retry_delay_minutes"`
	ClusterQueues      []string `json:"cluster_queues"`
}

// MultiKueueManager manages MultiKueue operations
type MultiKueueManager struct {
	mu sync.RWMutex

	config         *MultiKueueConfig
	clusters       map[string]*WorkerCluster
	admissionChecks map[string]*AdmissionCheck
	workloadQueue  []*QueuedWorkload
	roundRobinIdx  int
}

// QueuedWorkload represents a workload waiting for dispatch
type QueuedWorkload struct {
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	Namespace       string                 `json:"namespace"`
	ClusterQueue    string                 `json:"cluster_queue"`
	Priority        int                    `json:"priority"`
	Resources       WorkloadResources      `json:"resources"`
	Constraints     WorkloadConstraints    `json:"constraints"`
	Status          WorkloadDispatchStatus `json:"status"`
	AssignedCluster string                 `json:"assigned_cluster,omitempty"`
	QueuedAt        time.Time              `json:"queued_at"`
	DispatchedAt    time.Time              `json:"dispatched_at,omitempty"`
}

// WorkloadResources specifies resource requirements
type WorkloadResources struct {
	CPUMillicores int64  `json:"cpu_millicores"`
	MemoryBytes   int64  `json:"memory_bytes"`
	GPUs          int    `json:"gpus"`
	GPUType       string `json:"gpu_type,omitempty"`
}

// WorkloadConstraints specifies placement constraints
type WorkloadConstraints struct {
	PreferredClusters []string          `json:"preferred_clusters,omitempty"`
	ExcludedClusters  []string          `json:"excluded_clusters,omitempty"`
	RequiredLabels    map[string]string `json:"required_labels,omitempty"`
	MaxCostPerHour    float64           `json:"max_cost_per_hour,omitempty"`
	MaxLatencyMS      int               `json:"max_latency_ms,omitempty"`
}

// WorkloadDispatchStatus represents workload dispatch status
type WorkloadDispatchStatus string

const (
	WorkloadPending    WorkloadDispatchStatus = "pending"
	WorkloadDispatched WorkloadDispatchStatus = "dispatched"
	WorkloadAdmitted   WorkloadDispatchStatus = "admitted"
	WorkloadRejected   WorkloadDispatchStatus = "rejected"
)

// NewMultiKueueManager creates a new MultiKueue manager
func NewMultiKueueManager(config *MultiKueueConfig) *MultiKueueManager {
	if config == nil {
		config = &MultiKueueConfig{
			Enabled:          true,
			DispatchStrategy: StrategyLeastLoaded,
		}
	}

	mgr := &MultiKueueManager{
		config:          config,
		clusters:        make(map[string]*WorkerCluster),
		admissionChecks: make(map[string]*AdmissionCheck),
		workloadQueue:   make([]*QueuedWorkload, 0),
	}

	// Register initial clusters
	for i := range config.WorkerClusters {
		cluster := &config.WorkerClusters[i]
		cluster.Status = ClusterConnected
		mgr.clusters[cluster.Name] = cluster
	}

	return mgr
}

// RegisterCluster registers a worker cluster
func (m *MultiKueueManager) RegisterCluster(ctx context.Context, cluster *WorkerCluster) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if cluster.Name == "" {
		return fmt.Errorf("cluster name is required")
	}

	cluster.Status = ClusterConnected
	cluster.LastHealthCheck = time.Now()
	m.clusters[cluster.Name] = cluster

	return nil
}

// UpdateClusterCapacity updates cluster resource capacity
func (m *MultiKueueManager) UpdateClusterCapacity(ctx context.Context, clusterName string, capacity ClusterResourceCapacity) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cluster, exists := m.clusters[clusterName]
	if !exists {
		return fmt.Errorf("cluster not found: %s", clusterName)
	}

	cluster.Capacity = capacity
	cluster.LastHealthCheck = time.Now()

	return nil
}

// DispatchWorkload dispatches a workload to the best cluster
func (m *MultiKueueManager) DispatchWorkload(ctx context.Context, workload *QueuedWorkload) (*DispatchResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Get eligible clusters
	eligibleClusters := m.getEligibleClusters(workload)
	if len(eligibleClusters) == 0 {
		workload.Status = WorkloadRejected
		return nil, fmt.Errorf("no eligible clusters for workload %s", workload.ID)
	}

	// Select cluster based on strategy
	var selectedCluster *WorkerCluster
	switch m.config.DispatchStrategy {
	case StrategyLeastLoaded:
		selectedCluster = m.selectLeastLoaded(eligibleClusters, workload)
	case StrategyRoundRobin:
		selectedCluster = m.selectRoundRobin(eligibleClusters)
	case StrategyWeighted:
		selectedCluster = m.selectWeighted(eligibleClusters)
	case StrategyCostOptimized:
		selectedCluster = m.selectCostOptimized(eligibleClusters, workload)
	case StrategyResourceFit:
		selectedCluster = m.selectResourceFit(eligibleClusters, workload)
	default:
		selectedCluster = m.selectLeastLoaded(eligibleClusters, workload)
	}

	if selectedCluster == nil {
		return nil, fmt.Errorf("failed to select cluster for workload %s", workload.ID)
	}

	// Update workload status
	workload.Status = WorkloadDispatched
	workload.AssignedCluster = selectedCluster.Name
	workload.DispatchedAt = time.Now()

	result := &DispatchResult{
		WorkloadID:    workload.ID,
		ClusterName:   selectedCluster.Name,
		ClusterRegion: selectedCluster.Region,
		Strategy:      m.config.DispatchStrategy,
		Timestamp:     time.Now(),
	}

	return result, nil
}

// DispatchResult contains the result of a dispatch operation
type DispatchResult struct {
	WorkloadID    string           `json:"workload_id"`
	ClusterName   string           `json:"cluster_name"`
	ClusterRegion string           `json:"cluster_region"`
	Strategy      DispatchStrategy `json:"strategy"`
	Timestamp     time.Time        `json:"timestamp"`
}

// getEligibleClusters filters clusters based on workload constraints
func (m *MultiKueueManager) getEligibleClusters(workload *QueuedWorkload) []*WorkerCluster {
	var eligible []*WorkerCluster

	for _, cluster := range m.clusters {
		// Skip disconnected clusters
		if cluster.Status == ClusterDisconnected {
			continue
		}

		// Check excluded clusters
		excluded := false
		for _, excl := range workload.Constraints.ExcludedClusters {
			if cluster.Name == excl {
				excluded = true
				break
			}
		}
		if excluded {
			continue
		}

		// Check required labels
		if len(workload.Constraints.RequiredLabels) > 0 {
			labelsMatch := true
			for key, value := range workload.Constraints.RequiredLabels {
				if cluster.Labels[key] != value {
					labelsMatch = false
					break
				}
			}
			if !labelsMatch {
				continue
			}
		}

		// Check resource availability
		if cluster.Capacity.AvailableGPUs < workload.Resources.GPUs {
			continue
		}
		if cluster.Capacity.AvailableCPU < workload.Resources.CPUMillicores {
			continue
		}
		if cluster.Capacity.AvailableMemory < workload.Resources.MemoryBytes {
			continue
		}

		// Check GPU type if specified
		if workload.Resources.GPUType != "" {
			gpuCount, hasType := cluster.Capacity.GPUTypes[workload.Resources.GPUType]
			if !hasType || gpuCount < workload.Resources.GPUs {
				continue
			}
		}

		eligible = append(eligible, cluster)
	}

	// Prioritize preferred clusters
	if len(workload.Constraints.PreferredClusters) > 0 {
		sort.Slice(eligible, func(i, j int) bool {
			iPref := contains(workload.Constraints.PreferredClusters, eligible[i].Name)
			jPref := contains(workload.Constraints.PreferredClusters, eligible[j].Name)
			if iPref && !jPref {
				return true
			}
			if jPref && !iPref {
				return false
			}
			return eligible[i].Priority < eligible[j].Priority
		})
	}

	return eligible
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// selectLeastLoaded selects the cluster with most available resources
func (m *MultiKueueManager) selectLeastLoaded(clusters []*WorkerCluster, workload *QueuedWorkload) *WorkerCluster {
	if len(clusters) == 0 {
		return nil
	}

	var best *WorkerCluster
	bestScore := -1.0

	for _, cluster := range clusters {
		// Calculate availability score
		gpuScore := float64(cluster.Capacity.AvailableGPUs) / float64(max(int64(cluster.Capacity.TotalGPUs), int64(1)))
		cpuScore := float64(cluster.Capacity.AvailableCPU) / float64(max(cluster.Capacity.TotalCPU, int64(1)))
		memScore := float64(cluster.Capacity.AvailableMemory) / float64(max(cluster.Capacity.TotalMemory, int64(1)))

		// Weight GPU availability higher for GPU workloads
		var score float64
		if workload.Resources.GPUs > 0 {
			score = gpuScore*0.6 + cpuScore*0.2 + memScore*0.2
		} else {
			score = cpuScore*0.5 + memScore*0.5
		}

		if score > bestScore {
			bestScore = score
			best = cluster
		}
	}

	return best
}

// selectRoundRobin selects clusters in round-robin fashion
func (m *MultiKueueManager) selectRoundRobin(clusters []*WorkerCluster) *WorkerCluster {
	if len(clusters) == 0 {
		return nil
	}

	selected := clusters[m.roundRobinIdx%len(clusters)]
	m.roundRobinIdx++

	return selected
}

// selectWeighted selects clusters based on weights
func (m *MultiKueueManager) selectWeighted(clusters []*WorkerCluster) *WorkerCluster {
	if len(clusters) == 0 {
		return nil
	}

	// Calculate total weight
	totalWeight := 0
	for _, c := range clusters {
		totalWeight += c.Weight
	}

	if totalWeight == 0 {
		return clusters[0]
	}

	// Simple weighted selection (deterministic based on round-robin index)
	target := m.roundRobinIdx % totalWeight
	m.roundRobinIdx++

	cumulative := 0
	for _, c := range clusters {
		cumulative += c.Weight
		if target < cumulative {
			return c
		}
	}

	return clusters[0]
}

// selectCostOptimized selects the cheapest cluster
func (m *MultiKueueManager) selectCostOptimized(clusters []*WorkerCluster, workload *QueuedWorkload) *WorkerCluster {
	if len(clusters) == 0 {
		return nil
	}

	// Simple cost estimation based on provider
	// In production, would use real pricing data
	providerCosts := map[string]float64{
		"lambda":    1.0, // Cheapest
		"coreweave": 1.2,
		"gcp":       1.5,
		"aws":       1.8,
		"azure":     1.9,
	}

	var best *WorkerCluster
	bestCost := 999.0

	for _, cluster := range clusters {
		cost := providerCosts[cluster.Provider]
		if cost == 0 {
			cost = 2.0 // Default
		}

		// Adjust for region
		if cluster.Region == "us-east-1" || cluster.Region == "us-central1" {
			cost *= 0.95 // Cheaper regions
		}

		if cost < bestCost {
			bestCost = cost
			best = cluster
		}
	}

	return best
}

// selectResourceFit selects the cluster that best fits the workload
func (m *MultiKueueManager) selectResourceFit(clusters []*WorkerCluster, workload *QueuedWorkload) *WorkerCluster {
	if len(clusters) == 0 {
		return nil
	}

	var best *WorkerCluster
	bestFit := 999.0 // Lower is better

	for _, cluster := range clusters {
		// Calculate "waste" - resources that would be unused
		gpuWaste := float64(cluster.Capacity.AvailableGPUs-workload.Resources.GPUs) / float64(max(int64(cluster.Capacity.TotalGPUs), int64(1)))
		cpuWaste := float64(cluster.Capacity.AvailableCPU-workload.Resources.CPUMillicores) / float64(max(cluster.Capacity.TotalCPU, int64(1)))
		memWaste := float64(cluster.Capacity.AvailableMemory-workload.Resources.MemoryBytes) / float64(max(cluster.Capacity.TotalMemory, int64(1)))

		// Prefer clusters where workload fits tightly
		waste := gpuWaste*0.5 + cpuWaste*0.25 + memWaste*0.25

		if waste < bestFit && waste >= 0 {
			bestFit = waste
			best = cluster
		}
	}

	return best
}

// CreateAdmissionCheck creates a MultiKueue admission check
func (m *MultiKueueManager) CreateAdmissionCheck(ctx context.Context, check *AdmissionCheck) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if check.Name == "" {
		return fmt.Errorf("admission check name is required")
	}

	if check.ControllerName == "" {
		check.ControllerName = "kueue.x-k8s.io/multikueue"
	}

	m.admissionChecks[check.Name] = check

	return nil
}

// GetClusterStatus returns status of all clusters
func (m *MultiKueueManager) GetClusterStatus(ctx context.Context) []*ClusterStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]*ClusterStatus, 0, len(m.clusters))
	for _, cluster := range m.clusters {
		status := &ClusterStatus{
			Name:            cluster.Name,
			Region:          cluster.Region,
			Provider:        cluster.Provider,
			ConnectionStatus: cluster.Status,
			AvailableGPUs:   cluster.Capacity.AvailableGPUs,
			TotalGPUs:       cluster.Capacity.TotalGPUs,
			LastHealthCheck: cluster.LastHealthCheck,
		}
		statuses = append(statuses, status)
	}

	return statuses
}

// ClusterStatus contains cluster status information
type ClusterStatus struct {
	Name             string                  `json:"name"`
	Region           string                  `json:"region"`
	Provider         string                  `json:"provider"`
	ConnectionStatus ClusterConnectionStatus `json:"connection_status"`
	AvailableGPUs    int                     `json:"available_gpus"`
	TotalGPUs        int                     `json:"total_gpus"`
	LastHealthCheck  time.Time               `json:"last_health_check"`
}

// GenerateMultiKueueManifests generates Kubernetes manifests for MultiKueue setup
func GenerateMultiKueueManifests(config *MultiKueueConfig) map[string]interface{} {
	manifests := make(map[string]interface{})

	// AdmissionCheck
	admissionCheck := map[string]interface{}{
		"apiVersion": "kueue.x-k8s.io/v1beta1",
		"kind":       "AdmissionCheck",
		"metadata": map[string]interface{}{
			"name": config.AdmissionCheckName,
		},
		"spec": map[string]interface{}{
			"controllerName": "kueue.x-k8s.io/multikueue",
		},
	}
	manifests["admissionCheck"] = admissionCheck

	// MultiKueueConfig
	mkConfig := map[string]interface{}{
		"apiVersion": "kueue.x-k8s.io/v1alpha1",
		"kind":       "MultiKueueConfig",
		"metadata": map[string]interface{}{
			"name": "quantum-multikueue",
		},
		"spec": map[string]interface{}{
			"clusters": []interface{}{},
		},
	}

	// Add cluster configs
	clusterConfigs := make([]interface{}, 0)
	for _, cluster := range config.WorkerClusters {
		clusterConfig := map[string]interface{}{
			"name": cluster.Name,
			"kubeConfig": map[string]interface{}{
				"locationType": "Secret",
				"location":     fmt.Sprintf("%s-kubeconfig", cluster.Name),
			},
		}
		clusterConfigs = append(clusterConfigs, clusterConfig)
	}
	mkConfig["spec"].(map[string]interface{})["clusters"] = clusterConfigs
	manifests["multiKueueConfig"] = mkConfig

	// MultiKueueCluster for each worker
	for _, cluster := range config.WorkerClusters {
		mkCluster := map[string]interface{}{
			"apiVersion": "kueue.x-k8s.io/v1alpha1",
			"kind":       "MultiKueueCluster",
			"metadata": map[string]interface{}{
				"name": cluster.Name,
			},
			"spec": map[string]interface{}{
				"kubeConfig": map[string]interface{}{
					"locationType": "Secret",
					"location":     fmt.Sprintf("%s-kubeconfig", cluster.Name),
				},
			},
		}
		manifests[fmt.Sprintf("cluster-%s", cluster.Name)] = mkCluster
	}

	return manifests
}

func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
