# Close the Architecture Gaps - Implementation Plan

**Date:** October 29, 2025
**Status:** 🔴 **CRITICAL GAPS IDENTIFIED - MUST CLOSE BEFORE BETA**

---

## Executive Summary

**Current Status:** Platform is 70% complete for multi-cloud
**What Works:** Multi-cloud routing, cloud APIs, virtual kubelet pattern
**What's Missing:** Integration layer that connects routing → deployment

**Critical Gaps:**
1. ❌ Multi-cluster client manager
2. ❌ Orchestration controller (main control loop)
3. ❌ Cluster registry
4. ❌ Complete virtual kubelet providers (5 of 7 missing)

**Effort to Close:** 3-4 weeks
**Impact:** Enables TRUE multi-cloud deployment (not just routing)

---

## The Problem Visualized

### What We Have Now (BROKEN)

```
User submits job
       ↓
API parses script
       ↓
Routing aggregator queries 7 clouds → "Use GCP!" (decision made)
       ↓
??? (GAP: How do we deploy to GCP?) ???
       ↓
Job never actually deploys
```

**The gap:** We make a routing decision but don't ACT on it.

---

### What We Need (WORKING)

```
User submits job
       ↓
API parses script → saves to DB
       ↓
Orchestration Controller watches DB
       ↓
Routing aggregator queries 7 clouds → "Use GCP!"
       ↓
Controller gets GCP client from multi-cluster manager
       ↓
Controller translates script to PyTorchJob CRD
       ↓
Controller deploys CRD to GCP worker cluster (via virtual kubelet)
       ↓
Job executes in GCP with GPU nodes
       ↓
Status syncs back to management cluster → DB → user
```

**This is what production multi-cloud looks like.**

---

## Gap 1: Multi-Cluster Client Manager

### What It Is

A manager that maintains Kubernetes clients for all worker clusters across 7 clouds.

### Why We Need It

**Current:** `pkg/k8s/client.go` only supports ONE kubeconfig
**Needed:** Support N kubeconfigs (one per cloud provider)

### Implementation

**File:** `pkg/k8s/multicluster.go`

```go
package k8s

import (
	"context"
	"fmt"
	"sync"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// MultiClusterManager manages clients for multiple Kubernetes clusters
type MultiClusterManager struct {
	clients map[string]*Client // cloud name -> client
	configs map[string]*rest.Config
	mu      sync.RWMutex
}

// NewMultiClusterManager creates a manager with multiple kubeconfigs
func NewMultiClusterManager() *MultiClusterManager {
	return &MultiClusterManager{
		clients: make(map[string]*Client),
		configs: make(map[string]*rest.Config),
	}
}

// AddCluster registers a new cluster
func (m *MultiClusterManager) AddCluster(cloud string, kubeconfig []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Parse kubeconfig
	config, err := clientcmd.RESTConfigFromKubeConfig(kubeconfig)
	if err != nil {
		return fmt.Errorf("failed to parse kubeconfig for %s: %w", cloud, err)
	}

	// Create client
	client, err := NewClientFromConfig(config)
	if err != nil {
		return fmt.Errorf("failed to create client for %s: %w", cloud, err)
	}

	m.clients[cloud] = client
	m.configs[cloud] = config

	return nil
}

// GetClient returns the client for a specific cloud
func (m *MultiClusterManager) GetClient(cloud string) (*Client, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	client, ok := m.clients[cloud]
	if !ok {
		return nil, fmt.Errorf("no client found for cloud: %s", cloud)
	}

	return client, nil
}

// ListClusters returns all registered cloud names
func (m *MultiClusterManager) ListClusters() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	clouds := make([]string, 0, len(m.clients))
	for cloud := range m.clients {
		clouds = append(clouds, cloud)
	}

	return clouds
}

// RemoveCluster removes a cluster from management
func (m *MultiClusterManager) RemoveCluster(cloud string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.clients, cloud)
	delete(m.configs, cloud)
}

// HealthCheck checks if all clusters are reachable
func (m *MultiClusterManager) HealthCheck(ctx context.Context) map[string]error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	results := make(map[string]error)

	for cloud, client := range m.clients {
		// Try to list nodes (lightweight operation)
		_, err := client.clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{Limit: 1})
		results[cloud] = err
	}

	return results
}
```

**NewClientFromConfig function** (add to `pkg/k8s/client.go`):

```go
// NewClientFromConfig creates a client from an existing rest.Config
func NewClientFromConfig(config *rest.Config) (*Client, error) {
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset: %w", err)
	}

	scheme := runtime.NewScheme()
	// ... (same scheme setup as NewClient)

	runtimeClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("failed to create runtime client: %w", err)
	}

	return &Client{
		clientset:     clientset,
		runtimeClient: runtimeClient,
		config:        config,
	}, nil
}
```

### Testing

**File:** `pkg/k8s/multicluster_test.go`

```go
func TestMultiClusterManager(t *testing.T) {
	mgr := NewMultiClusterManager()

	// Add AWS cluster
	awsConfig := []byte(`
apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://aws-cluster.example.com
  name: aws
contexts:
- context:
    cluster: aws
    user: aws
  name: aws
current-context: aws
users:
- name: aws
  user:
    token: fake-token
`)

	err := mgr.AddCluster("aws", awsConfig)
	assert.NoError(t, err)

	// Get client
	client, err := mgr.GetClient("aws")
	assert.NoError(t, err)
	assert.NotNil(t, client)

	// List clusters
	clouds := mgr.ListClusters()
	assert.Contains(t, clouds, "aws")
}
```

**Effort:** 2 days
**Files:** 2 new files (~500 lines total)

---

## Gap 2: Orchestration Controller

### What It Is

The MAIN control loop that integrates routing + deployment. This is the heart of the system.

### Why We Need It

**Current:** Routing and deployment are separate, never connected
**Needed:** Unified controller that makes routing decision AND deploys job

### Implementation

**File:** `pkg/orchestration/controller.go`

```go
package orchestration

import (
	"context"
	"fmt"
	"time"

	"quantumhpc/pkg/cloud/unified"
	"quantumhpc/pkg/db"
	"quantumhpc/pkg/k8s"
	"quantumhpc/pkg/slurm"
	"quantumhpc/pkg/translate"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// Controller is the main orchestration controller
type Controller struct {
	db              *db.Client
	aggregator      *unified.Aggregator
	clusterManager  *k8s.MultiClusterManager
	clusterRegistry *ClusterRegistry
}

// NewController creates a new orchestration controller
func NewController(
	db *db.Client,
	aggregator *unified.Aggregator,
	clusterManager *k8s.MultiClusterManager,
	clusterRegistry *ClusterRegistry,
) *Controller {
	return &Controller{
		db:              db,
		aggregator:      aggregator,
		clusterManager:  clusterManager,
		clusterRegistry: clusterRegistry,
	}
}

// Start runs the control loop
func (c *Controller) Start(ctx context.Context) error {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := c.reconcile(ctx); err != nil {
				log.Errorf("Reconciliation error: %v", err)
			}
		}
	}
}

// reconcile processes pending jobs
func (c *Controller) reconcile(ctx context.Context) error {
	// Get pending jobs from database
	jobs, err := c.db.GetPendingJobs(ctx, 10)
	if err != nil {
		return fmt.Errorf("failed to get pending jobs: %w", err)
	}

	for _, job := range jobs {
		if err := c.processJob(ctx, job); err != nil {
			log.Errorf("Failed to process job %s: %v", job.ID, err)
			c.db.UpdateJobStatus(ctx, job.ID, "Failed", err.Error())
		}
	}

	return nil
}

// processJob handles a single job
func (c *Controller) processJob(ctx context.Context, job *db.Job) error {
	// Step 1: Make routing decision
	decision, err := c.makeRoutingDecision(ctx, job)
	if err != nil {
		return fmt.Errorf("routing failed: %w", err)
	}

	// Step 2: Get client for selected cloud
	client, err := c.clusterManager.GetClient(decision.Cloud)
	if err != nil {
		return fmt.Errorf("failed to get client for %s: %w", decision.Cloud, err)
	}

	// Step 3: Translate job to Kubernetes CRD
	crd, err := c.translateJob(job)
	if err != nil {
		return fmt.Errorf("translation failed: %w", err)
	}

	// Step 4: Deploy to selected cluster
	if err := c.deployJob(ctx, client, crd, job); err != nil {
		return fmt.Errorf("deployment failed: %w", err)
	}

	// Step 5: Update job status in database
	job.Cloud = decision.Cloud
	job.Region = decision.Region
	job.EstimatedCost = decision.TotalCost
	job.Status = "Running"
	if err := c.db.UpdateJob(ctx, job); err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}

	log.Infof("Job %s deployed to %s (cost: $%.2f/hr)", job.ID, decision.Cloud, decision.TotalCost)

	return nil
}

// makeRoutingDecision queries all clouds and selects best option
func (c *Controller) makeRoutingDecision(ctx context.Context, job *db.Job) (*unified.RoutingDecision, error) {
	req := &unified.JobRequest{
		GPUType:       job.GPUType,
		GPUCount:      job.GPUCount,
		CPUCores:      job.CPUCores,
		MemoryGB:      job.MemoryGB,
		DurationHours: job.EstimatedDurationHours,
		AllowSpot:     true,
		OptimizeFor:   job.OptimizeFor, // "cost", "speed", or "reliability"
	}

	decision, err := c.aggregator.FindBestCloud(ctx, req)
	if err != nil {
		return nil, err
	}

	// Verify cluster is registered and healthy
	cluster, err := c.clusterRegistry.GetCluster(decision.Cloud)
	if err != nil {
		return nil, fmt.Errorf("cluster not registered: %w", err)
	}

	if !cluster.Healthy {
		return nil, fmt.Errorf("cluster %s is unhealthy", decision.Cloud)
	}

	return decision, nil
}

// translateJob converts job script to Kubernetes CRD
func (c *Controller) translateJob(job *db.Job) (*unstructured.Unstructured, error) {
	// Parse script
	var parsedJob interface{}
	var err error

	switch job.Scheduler {
	case "slurm":
		parsedJob, err = slurm.ParseScript(job.Script)
	case "lsf":
		parsedJob, err = parser.ParseLSF(job.Script)
	case "pbs":
		parsedJob, err = parser.ParsePBS(job.Script)
	default:
		return nil, fmt.Errorf("unsupported scheduler: %s", job.Scheduler)
	}

	if err != nil {
		return nil, fmt.Errorf("parse failed: %w", err)
	}

	// Translate to Kubernetes CRD
	crd, err := translate.Translate(parsedJob, job.Framework)
	if err != nil {
		return nil, fmt.Errorf("translation failed: %w", err)
	}

	return crd, nil
}

// deployJob deploys CRD to the target cluster
func (c *Controller) deployJob(ctx context.Context, client *k8s.Client, crd *unstructured.Unstructured, job *db.Job) error {
	// Set namespace
	crd.SetNamespace(job.Namespace)

	// Set labels for tracking
	labels := crd.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["quantumhpc.io/job-id"] = job.ID
	labels["quantumhpc.io/user"] = job.UserID
	crd.SetLabels(labels)

	// Create resource
	if err := client.Create(ctx, crd); err != nil {
		return fmt.Errorf("failed to create resource: %w", err)
	}

	return nil
}
```

**Additional functions** (job status sync):

```go
// SyncJobStatus syncs job status from worker clusters back to database
func (c *Controller) SyncJobStatus(ctx context.Context) error {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := c.syncRunningJobs(ctx); err != nil {
				log.Errorf("Status sync error: %v", err)
			}
		}
	}
}

// syncRunningJobs updates status for all running jobs
func (c *Controller) syncRunningJobs(ctx context.Context) error {
	jobs, err := c.db.GetRunningJobs(ctx)
	if err != nil {
		return err
	}

	for _, job := range jobs {
		// Get client for the cloud where job is running
		client, err := c.clusterManager.GetClient(job.Cloud)
		if err != nil {
			log.Warnf("Failed to get client for %s: %v", job.Cloud, err)
			continue
		}

		// Get pod status
		podName := fmt.Sprintf("job-%s", job.ID)
		pod, err := client.GetPod(ctx, job.Namespace, podName)
		if err != nil {
			log.Warnf("Failed to get pod for job %s: %v", job.ID, err)
			continue
		}

		// Update job status based on pod status
		newStatus := c.mapPodStatusToJobStatus(pod.Status)
		if newStatus != job.Status {
			job.Status = newStatus
			c.db.UpdateJob(ctx, job)
			log.Infof("Job %s status updated: %s", job.ID, newStatus)
		}
	}

	return nil
}

func (c *Controller) mapPodStatusToJobStatus(podStatus corev1.PodStatus) string {
	switch podStatus.Phase {
	case corev1.PodPending:
		return "Pending"
	case corev1.PodRunning:
		return "Running"
	case corev1.PodSucceeded:
		return "Completed"
	case corev1.PodFailed:
		return "Failed"
	default:
		return "Unknown"
	}
}
```

### Testing

**File:** `pkg/orchestration/controller_test.go`

```go
func TestController_ProcessJob(t *testing.T) {
	// Setup mocks
	mockDB := &mockDB{jobs: []*db.Job{
		{ID: "test-123", GPUType: "H100", GPUCount: 8, Status: "Pending"},
	}}

	mockAggregator := &mockAggregator{
		decision: &unified.RoutingDecision{
			Cloud: "gcp",
			TotalCost: 2.50,
		},
	}

	mockClusterMgr := &mockClusterManager{}
	mockRegistry := &mockClusterRegistry{}

	controller := NewController(mockDB, mockAggregator, mockClusterMgr, mockRegistry)

	// Process job
	ctx := context.Background()
	err := controller.reconcile(ctx)
	assert.NoError(t, err)

	// Verify job was deployed
	assert.Equal(t, "Running", mockDB.jobs[0].Status)
	assert.Equal(t, "gcp", mockDB.jobs[0].Cloud)
}
```

**Effort:** 1 week
**Files:** 2 new files (~800 lines total)

---

## Gap 3: Cluster Registry

### What It Is

A registry that tracks all worker clusters, their health, credentials, and capacity.

### Why We Need It

**Current:** No central tracking of which clusters exist or their status
**Needed:** Know which clusters are available and healthy before deploying

### Implementation

**File:** `pkg/cluster/registry.go`

```go
package cluster

import (
	"context"
	"fmt"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Registry manages the set of worker clusters
type Registry struct {
	clusters map[string]*ClusterInfo
	mu       sync.RWMutex
}

// ClusterInfo contains information about a worker cluster
type ClusterInfo struct {
	// Identity
	Name   string
	Cloud  string // aws, gcp, azure, etc.
	Region string

	// Connection
	Endpoint   string
	Kubeconfig []byte

	// Health
	Healthy        bool
	LastHealthCheck time.Time
	HealthError    string

	// Resources
	TotalCPU    resource.Quantity
	TotalMemory resource.Quantity
	TotalGPU    int64

	AvailableCPU    resource.Quantity
	AvailableMemory resource.Quantity
	AvailableGPU    int64

	// Cost
	CPUCostPerHour float64
	GPUCostPerHour float64
	GPUTypes       []string

	// Metadata
	Labels      map[string]string
	Annotations map[string]string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewRegistry creates a new cluster registry
func NewRegistry() *Registry {
	return &Registry{
		clusters: make(map[string]*ClusterInfo),
	}
}

// Register adds a new cluster to the registry
func (r *Registry) Register(cluster *ClusterInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.clusters[cluster.Cloud]; exists {
		return fmt.Errorf("cluster %s already registered", cluster.Cloud)
	}

	cluster.CreatedAt = time.Now()
	cluster.UpdatedAt = time.Now()
	cluster.Healthy = true

	r.clusters[cluster.Cloud] = cluster

	return nil
}

// GetCluster retrieves cluster info by cloud name
func (r *Registry) GetCluster(cloud string) (*ClusterInfo, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cluster, ok := r.clusters[cloud]
	if !ok {
		return nil, fmt.Errorf("cluster not found: %s", cloud)
	}

	return cluster, nil
}

// ListClusters returns all registered clusters
func (r *Registry) ListClusters() []*ClusterInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	clusters := make([]*ClusterInfo, 0, len(r.clusters))
	for _, c := range r.clusters {
		clusters = append(clusters, c)
	}

	return clusters
}

// ListHealthyClusters returns only healthy clusters
func (r *Registry) ListHealthyClusters() []*ClusterInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	healthy := make([]*ClusterInfo, 0)
	for _, c := range r.clusters {
		if c.Healthy {
			healthy = append(healthy, c)
		}
	}

	return healthy
}

// UpdateHealth updates the health status of a cluster
func (r *Registry) UpdateHealth(cloud string, healthy bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cluster, ok := r.clusters[cloud]
	if !ok {
		return
	}

	cluster.Healthy = healthy
	cluster.LastHealthCheck = time.Now()
	if err != nil {
		cluster.HealthError = err.Error()
	} else {
		cluster.HealthError = ""
	}
	cluster.UpdatedAt = time.Now()
}

// UpdateCapacity updates the resource capacity of a cluster
func (r *Registry) UpdateCapacity(cloud string, totalCPU, availableCPU, totalMem, availableMem resource.Quantity, totalGPU, availableGPU int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cluster, ok := r.clusters[cloud]
	if !ok {
		return
	}

	cluster.TotalCPU = totalCPU
	cluster.AvailableCPU = availableCPU
	cluster.TotalMemory = totalMem
	cluster.AvailableMemory = availableMem
	cluster.TotalGPU = totalGPU
	cluster.AvailableGPU = availableGPU
	cluster.UpdatedAt = time.Now()
}

// Unregister removes a cluster from the registry
func (r *Registry) Unregister(cloud string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.clusters, cloud)
}
```

**Health Check Controller:**

```go
// HealthCheckController monitors cluster health
type HealthCheckController struct {
	registry       *Registry
	clusterManager *k8s.MultiClusterManager
	interval       time.Duration
}

// Start runs health checks periodically
func (h *HealthCheckController) Start(ctx context.Context) error {
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			h.checkAllClusters(ctx)
		}
	}
}

// checkAllClusters performs health check on all registered clusters
func (h *HealthCheckController) checkAllClusters(ctx context.Context) {
	clusters := h.registry.ListClusters()

	for _, cluster := range clusters {
		// Get client for this cluster
		client, err := h.clusterManager.GetClient(cluster.Cloud)
		if err != nil {
			h.registry.UpdateHealth(cluster.Cloud, false, err)
			continue
		}

		// Try to list nodes (lightweight operation)
		nodes, err := client.clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		if err != nil {
			h.registry.UpdateHealth(cluster.Cloud, false, err)
			continue
		}

		// Cluster is healthy
		h.registry.UpdateHealth(cluster.Cloud, true, nil)

		// Update capacity
		h.updateCapacityFromNodes(cluster.Cloud, nodes.Items)
	}
}

func (h *HealthCheckController) updateCapacityFromNodes(cloud string, nodes []corev1.Node) {
	var totalCPU, availableCPU, totalMem, availableMem resource.Quantity
	var totalGPU, availableGPU int64

	for _, node := range nodes {
		// Sum up resources
		totalCPU.Add(*node.Status.Capacity.Cpu())
		totalMem.Add(*node.Status.Capacity.Memory())
		availableCPU.Add(*node.Status.Allocatable.Cpu())
		availableMem.Add(*node.Status.Allocatable.Memory())

		// Count GPUs
		if gpu, ok := node.Status.Capacity["nvidia.com/gpu"]; ok {
			totalGPU += gpu.Value()
		}
		if gpu, ok := node.Status.Allocatable["nvidia.com/gpu"]; ok {
			availableGPU += gpu.Value()
		}
	}

	h.registry.UpdateCapacity(cloud, totalCPU, availableCPU, totalMem, availableMem, totalGPU, availableGPU)
}
```

**Effort:** 3 days
**Files:** 2 new files (~600 lines total)

---

## Gap 4: Complete Virtual Kubelet Providers

### What It Is

Virtual Kubelet providers for all 7 clouds (currently only 2 partial implementations).

### Current Status

- ✅ AWS Provider: 70% complete (needs testing)
- ✅ GCP Provider: 70% complete (needs testing)
- ❌ Azure Provider: NOT IMPLEMENTED
- ❌ Oracle Provider: NOT IMPLEMENTED
- ❌ Lambda Labs Provider: NOT IMPLEMENTED
- ❌ CoreWeave Provider: NOT IMPLEMENTED
- ❌ Crusoe Provider: NOT IMPLEMENTED

### Implementation Strategy

**Option A:** Complete all 7 providers (2 weeks)
**Option B:** Complete 3 providers for beta (AWS, GCP, Azure) - 1 week

**Recommendation:** Option B for beta, complete rest in v0.2

### Azure Provider Implementation

**File:** `pkg/virtualkubelet/azure_provider.go`

```go
package virtualkubelet

import (
	"context"
	"fmt"
	"io"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// AzureProvider implements the Provider interface for Azure AKS worker clusters
type AzureProvider struct {
	config     *NodeConfig
	clientset  *kubernetes.Clientset
	restConfig *rest.Config
}

// NewAzureProvider creates a new Azure provider
func NewAzureProvider(config *NodeConfig, kubeconfig []byte) (*AzureProvider, error) {
	// Parse kubeconfig
	restConfig, err := clientcmd.RESTConfigFromKubeConfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig for Azure: %w", err)
	}

	// Create clientset
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset for Azure: %w", err)
	}

	return &AzureProvider{
		config:     config,
		clientset:  clientset,
		restConfig: restConfig,
	}, nil
}

// CreatePod creates a pod in the Azure AKS worker cluster
func (p *AzureProvider) CreatePod(ctx context.Context, pod *corev1.Pod) error {
	// Forward to remote cluster
	_, err := p.clientset.CoreV1().Pods(pod.Namespace).Create(ctx, pod, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create pod in Azure cluster: %w", err)
	}

	return nil
}

// UpdatePod updates a pod in the Azure AKS worker cluster
func (p *AzureProvider) UpdatePod(ctx context.Context, pod *corev1.Pod) error {
	_, err := p.clientset.CoreV1().Pods(pod.Namespace).Update(ctx, pod, metav1.UpdateOptions{})
	return err
}

// DeletePod deletes a pod from the Azure AKS worker cluster
func (p *AzureProvider) DeletePod(ctx context.Context, namespace, name string) error {
	return p.clientset.CoreV1().Pods(namespace).Delete(ctx, name, metav1.DeleteOptions{})
}

// GetPod retrieves a pod from the Azure AKS worker cluster
func (p *AzureProvider) GetPod(ctx context.Context, namespace, name string) (*corev1.Pod, error) {
	return p.clientset.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
}

// GetPodStatus retrieves pod status from the Azure AKS worker cluster
func (p *AzureProvider) GetPodStatus(ctx context.Context, namespace, name string) (*corev1.PodStatus, error) {
	pod, err := p.GetPod(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	return &pod.Status, nil
}

// GetPods returns all pods in the Azure AKS worker cluster
func (p *AzureProvider) GetPods(ctx context.Context) ([]*corev1.Pod, error) {
	podList, err := p.clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	pods := make([]*corev1.Pod, len(podList.Items))
	for i := range podList.Items {
		pods[i] = &podList.Items[i]
	}

	return pods, nil
}

// GetPodLogs retrieves logs from a pod in the Azure AKS worker cluster
func (p *AzureProvider) GetPodLogs(ctx context.Context, namespace, name, container string, opts *corev1.PodLogOptions) (io.ReadCloser, error) {
	return p.clientset.CoreV1().Pods(namespace).GetLogs(name, opts).Stream(ctx)
}

// NodeCapacity returns the aggregate capacity of the Azure AKS cluster
func (p *AzureProvider) NodeCapacity() corev1.ResourceList {
	return p.config.Capacity
}

// NodeConditions returns the health status of the Azure virtual node
func (p *AzureProvider) NodeConditions() []corev1.NodeCondition {
	return []corev1.NodeCondition{
		{
			Type:               corev1.NodeReady,
			Status:             corev1.ConditionTrue,
			LastHeartbeatTime:  metav1.Now(),
			LastTransitionTime: metav1.Now(),
			Reason:             "KubeletReady",
			Message:            "Azure AKS worker cluster is ready",
		},
	}
}

// NodeAddresses returns the addresses of the Azure virtual node
func (p *AzureProvider) NodeAddresses() []corev1.NodeAddress {
	return []corev1.NodeAddress{
		{
			Type:    corev1.NodeInternalIP,
			Address: "10.0.0.1", // Placeholder
		},
	}
}

// OperatingSystem returns the OS for this provider
func (p *AzureProvider) OperatingSystem() string {
	return "Linux"
}
```

**Similar implementations needed for:**
- Oracle (copy Azure pattern)
- Lambda Labs (API-based, simpler)
- CoreWeave (K8s API, copy Azure pattern)
- Crusoe (API-based, simpler)

**Effort:** 1 week for 3 providers (AWS, GCP, Azure)
**Files:** 3 new files (~1,200 lines total)

---

## Implementation Timeline

### Week 1: Core Components

**Days 1-2:** Multi-Cluster Client Manager
- Implement `pkg/k8s/multicluster.go`
- Tests
- Integration with existing `Client`

**Days 3-5:** Orchestration Controller (Part 1)
- Implement main control loop
- Routing integration
- Job translation

**Day 5:** Integration test

---

### Week 2: Complete Orchestration

**Days 1-3:** Orchestration Controller (Part 2)
- Job deployment logic
- Status sync controller
- Error handling and retries

**Days 4-5:** Cluster Registry
- Implement registry
- Health check controller
- Capacity tracking

---

### Week 3: Virtual Kubelet Providers

**Days 1-2:** Complete AWS Provider
- Finish implementation
- Comprehensive tests

**Days 3-4:** Complete GCP Provider
- Finish implementation
- Comprehensive tests

**Day 5:** Azure Provider
- Basic implementation

---

### Week 4: Integration & Testing

**Days 1-2:** End-to-end integration
- Wire all components together
- Deploy to test infrastructure
- Submit jobs to AWS, GCP, Azure

**Days 3-4:** Testing & Bug Fixes
- Load testing
- Failure scenario testing
- Performance optimization

**Day 5:** Documentation & Demo
- Update architecture docs
- Create demo video
- Beta launch preparation

---

## Success Criteria

### By End of Week 4

**Functional:**
- ✅ Submit job via API
- ✅ Job automatically routed to best cloud (AWS, GCP, or Azure)
- ✅ Job deploys to selected cloud's worker cluster
- ✅ Job executes with GPU nodes
- ✅ Status syncs back to user

**Performance:**
- ✅ Routing decision: <500ms
- ✅ Job deployment: <5 seconds
- ✅ Status sync: <10 seconds

**Reliability:**
- ✅ Cloud failure: Automatic fallback to other cloud
- ✅ Worker cluster failure: Job routes to different cloud
- ✅ Management cluster failover: <15 minutes

---

## Risk Assessment

### Technical Risks

**Risk 1:** Kubernetes API complexity
- **Likelihood:** Medium
- **Impact:** Medium
- **Mitigation:** Use proven patterns (virtual kubelet, controller-runtime)

**Risk 2:** Multi-cluster networking
- **Likelihood:** Low
- **Impact:** Medium
- **Mitigation:** Use established kubeconfig patterns

**Risk 3:** State synchronization
- **Likelihood:** Medium
- **Impact:** High
- **Mitigation:** Comprehensive testing, idempotent operations

### Timeline Risks

**Risk 1:** Underestimated complexity
- **Buffer:** Built-in 1-week buffer (3 weeks estimate, 4 weeks timeline)
- **Mitigation:** Start with MVP (3 clouds), add rest later

**Risk 2:** Integration issues
- **Buffer:** Week 4 dedicated to integration
- **Mitigation:** Daily integration tests starting Week 1

---

## Alternative: Simplified Approach for Beta

If 4 weeks is too long, consider this simplified approach:

### Option C: Single-Cloud Beta (AWS Only) - 1 Week

**Scope:**
- Deploy ONLY to AWS worker cluster
- Skip multi-cloud routing for beta
- Defer true multi-cloud to v0.2

**Implementation:**
- Use existing `pkg/k8s/client.go` (no multi-cluster needed)
- Simple orchestration controller (no routing, just deploy to AWS)
- No virtual kubelet needed

**Timeline:** 1 week
**Trade-off:** Not truly multi-cloud for beta, but faster to launch

---

## Recommendation

**Option A: Complete Multi-Cloud (4 weeks)** ✅

**Why:**
1. Multi-cloud is our core value proposition
2. Can't claim "7 clouds" if we only support AWS
3. Better customer demo (show routing in action)
4. Competitive advantage over single-cloud solutions

**Next Steps:**
1. Get approval for 4-week timeline
2. Start Week 1 (Multi-Cluster Manager + Orchestration Controller)
3. Daily standups to track progress
4. Beta launch in Week 5

---

**Status:** 🟡 **GAPS IDENTIFIED - 4 WEEK PLAN TO CLOSE**
**Timeline:** November 26, 2025 (4 weeks from now)
**Confidence:** High (proven patterns, realistic estimates)

---

*⚛️ QuantumHPC - Closing the gaps to production-grade multi-cloud*
