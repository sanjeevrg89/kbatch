// Package agent provides cluster agent functionality
package agent

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	"github.com/lifeiscrazy/quantumhpc/pkg/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/translate"
)

// Controller manages job lifecycle on a single cluster
type Controller struct {
	config       *AgentConfig
	k8sClient    *k8s.Client
	scheduler    scheduler.Scheduler
	controlPlane *ControlPlaneClient

	// Job tracking
	mu           sync.RWMutex
	activeJobs   map[string]*ManagedJob // jobID -> managed job
	pendingJobs  chan *JobAssignment

	// Metrics collector
	metrics      *MetricsCollector

	// Heartbeat manager
	heartbeat    *HeartbeatManager
}

// ManagedJob represents a job being managed by this agent
type ManagedJob struct {
	Assignment      *JobAssignment
	K8sResourceType string
	K8sResourceName string
	Status          string
	StartedAt       time.Time
	LastUpdated     time.Time
}

// NewController creates a new cluster agent controller
func NewController(config *AgentConfig, k8sClient *k8s.Client, sched scheduler.Scheduler) (*Controller, error) {
	if config.ClusterID == "" {
		return nil, fmt.Errorf("cluster ID is required")
	}

	controlPlane := NewControlPlaneClient(config.ControlPlaneURL, config.ControlPlaneToken, config.ClusterID)

	c := &Controller{
		config:       config,
		k8sClient:    k8sClient,
		scheduler:    sched,
		controlPlane: controlPlane,
		activeJobs:   make(map[string]*ManagedJob),
		pendingJobs:  make(chan *JobAssignment, 100),
	}

	// Initialize metrics collector
	c.metrics = NewMetricsCollector(k8sClient, config.ClusterID)

	// Initialize heartbeat manager
	c.heartbeat = NewHeartbeatManager(controlPlane, config, c)

	return c, nil
}

// Run starts the controller and all its components
func (c *Controller) Run(ctx context.Context) error {
	log.Printf("Starting cluster agent for cluster %s (%s)", c.config.ClusterID, c.config.ClusterName)

	// Register with control plane
	if err := c.register(ctx); err != nil {
		return fmt.Errorf("failed to register with control plane: %w", err)
	}

	// Start components
	var wg sync.WaitGroup

	// Start heartbeat manager
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.heartbeat.Run(ctx)
	}()

	// Start job assignment poller
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.pollJobAssignments(ctx)
	}()

	// Start job processor
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.processJobs(ctx)
	}()

	// Start job status syncer
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.syncJobStatuses(ctx)
	}()

	// Start metrics reporter
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.reportMetrics(ctx)
	}()

	// Wait for all components
	wg.Wait()

	log.Println("Cluster agent stopped")
	return nil
}

// register registers this cluster with the control plane
func (c *Controller) register(ctx context.Context) error {
	status := c.GetClusterStatus(ctx)
	return c.controlPlane.Register(ctx, status)
}

// pollJobAssignments polls the control plane for new job assignments
func (c *Controller) pollJobAssignments(ctx context.Context) {
	ticker := time.NewTicker(c.config.SyncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			assignments, err := c.controlPlane.GetJobAssignments(ctx)
			if err != nil {
				log.Printf("Error polling job assignments: %v", err)
				continue
			}

			for _, assignment := range assignments {
				// Check if we're already managing this job
				c.mu.RLock()
				_, exists := c.activeJobs[assignment.JobID]
				c.mu.RUnlock()

				if !exists {
					select {
					case c.pendingJobs <- assignment:
						log.Printf("Received job assignment: %s", assignment.JobID)
					default:
						log.Printf("Warning: pending jobs queue full, dropping assignment %s", assignment.JobID)
					}
				}
			}
		}
	}
}

// processJobs processes pending job assignments
func (c *Controller) processJobs(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case assignment := <-c.pendingJobs:
			if err := c.processJob(ctx, assignment); err != nil {
				log.Printf("Error processing job %s: %v", assignment.JobID, err)
				// Report failure to control plane
				c.controlPlane.UpdateJobStatus(ctx, &JobStatusUpdate{
					JobID:        assignment.JobID,
					ClusterID:    c.config.ClusterID,
					Status:       "failed",
					ErrorMessage: err.Error(),
				})
			}
		}
	}
}

// processJob processes a single job assignment
func (c *Controller) processJob(ctx context.Context, assignment *JobAssignment) error {
	log.Printf("Processing job %s (framework: %s)", assignment.JobID, assignment.Framework)

	// Parse the script
	universalParser := parser.NewUniversalParser()
	result, err := universalParser.ParseString(assignment.Script)
	if err != nil {
		return fmt.Errorf("failed to parse script: %w", err)
	}

	spec := result.Spec

	// Apply resource overrides from assignment
	if assignment.Resources.Nodes > 0 {
		spec.Nodes = assignment.Resources.Nodes
	}
	if assignment.Resources.GPUs > 0 {
		spec.GPUsPerNode = assignment.Resources.GPUs
	}
	if assignment.Resources.CPUs > 0 {
		spec.CPUsPerTask = assignment.Resources.CPUs
	}

	// Translate to Kubernetes resource
	k8sResource, err := translate.TranslateJob(spec, result.WorkloadType)
	if err != nil {
		return fmt.Errorf("failed to translate job: %w", err)
	}

	// Determine namespace
	namespace := assignment.Namespace
	if namespace == "" {
		namespace = c.config.Namespace
	}

	// Create the resource in Kubernetes
	if err := c.k8sClient.CreateResource(ctx, k8sResource); err != nil {
		return fmt.Errorf("failed to create K8s resource: %w", err)
	}

	// Get resource name and type
	resourceName := spec.Name
	resourceType := result.WorkloadType.String()

	// Track the job
	c.mu.Lock()
	c.activeJobs[assignment.JobID] = &ManagedJob{
		Assignment:      assignment,
		K8sResourceType: resourceType,
		K8sResourceName: resourceName,
		Status:          "running",
		StartedAt:       time.Now(),
		LastUpdated:     time.Now(),
	}
	c.mu.Unlock()

	// Report status to control plane
	now := time.Now()
	c.controlPlane.UpdateJobStatus(ctx, &JobStatusUpdate{
		JobID:           assignment.JobID,
		ClusterID:       c.config.ClusterID,
		Status:          "running",
		K8sResourceType: resourceType,
		K8sResourceName: resourceName,
		StartedAt:       &now,
	})

	log.Printf("Job %s started (K8s resource: %s/%s)", assignment.JobID, resourceType, resourceName)
	return nil
}

// syncJobStatuses syncs job statuses with Kueue/K8s and reports to control plane
func (c *Controller) syncJobStatuses(ctx context.Context) {
	ticker := time.NewTicker(c.config.SyncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.mu.RLock()
			jobs := make([]*ManagedJob, 0, len(c.activeJobs))
			for _, job := range c.activeJobs {
				jobs = append(jobs, job)
			}
			c.mu.RUnlock()

			for _, job := range jobs {
				status, err := c.getJobStatus(ctx, job)
				if err != nil {
					log.Printf("Error getting status for job %s: %v", job.Assignment.JobID, err)
					continue
				}

				// Check if status changed
				if status.Status != job.Status {
					c.mu.Lock()
					job.Status = status.Status
					job.LastUpdated = time.Now()
					c.mu.Unlock()

					// Report to control plane
					c.controlPlane.UpdateJobStatus(ctx, status)

					// Remove completed/failed jobs from tracking
					if status.Status == "completed" || status.Status == "failed" || status.Status == "cancelled" {
						c.mu.Lock()
						delete(c.activeJobs, job.Assignment.JobID)
						c.mu.Unlock()
						log.Printf("Job %s %s", job.Assignment.JobID, status.Status)
					}
				}
			}
		}
	}
}

// getJobStatus gets the current status of a job from Kueue/K8s
func (c *Controller) getJobStatus(ctx context.Context, job *ManagedJob) (*JobStatusUpdate, error) {
	// Get job status from scheduler
	kueueJob, err := c.scheduler.GetJob(job.K8sResourceName)
	if err != nil {
		return nil, err
	}

	status := &JobStatusUpdate{
		JobID:           job.Assignment.JobID,
		ClusterID:       c.config.ClusterID,
		K8sResourceType: job.K8sResourceType,
		K8sResourceName: job.K8sResourceName,
	}

	// Map Kueue state to our status
	switch kueueJob.State {
	case scheduler.JobStatePending:
		status.Status = "pending"
	case scheduler.JobStateRunning:
		status.Status = "running"
		if !kueueJob.StartTime.IsZero() {
			status.StartedAt = &kueueJob.StartTime
		}
		status.NodeList = kueueJob.NodeList
	case scheduler.JobStateCompleted:
		status.Status = "completed"
		if !kueueJob.EndTime.IsZero() {
			status.CompletedAt = &kueueJob.EndTime
		}
		exitCode := kueueJob.ExitCode
		status.ExitCode = &exitCode
	case scheduler.JobStateFailed:
		status.Status = "failed"
		if !kueueJob.EndTime.IsZero() {
			status.CompletedAt = &kueueJob.EndTime
		}
		exitCode := kueueJob.ExitCode
		status.ExitCode = &exitCode
		status.ErrorMessage = kueueJob.Reason
	case scheduler.JobStateCancelled:
		status.Status = "cancelled"
		if !kueueJob.EndTime.IsZero() {
			status.CompletedAt = &kueueJob.EndTime
		}
	default:
		status.Status = "unknown"
	}

	return status, nil
}

// reportMetrics collects and reports metrics to the control plane
func (c *Controller) reportMetrics(ctx context.Context) {
	ticker := time.NewTicker(c.config.MetricsInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			report, err := c.metrics.Collect(ctx)
			if err != nil {
				log.Printf("Error collecting metrics: %v", err)
				continue
			}

			if err := c.controlPlane.ReportMetrics(ctx, report); err != nil {
				log.Printf("Error reporting metrics: %v", err)
			}
		}
	}
}

// GetClusterStatus returns the current cluster status
func (c *Controller) GetClusterStatus(ctx context.Context) *ClusterStatus {
	c.mu.RLock()
	runningJobs := 0
	pendingJobs := len(c.pendingJobs)
	for _, job := range c.activeJobs {
		if job.Status == "running" {
			runningJobs++
		}
	}
	c.mu.RUnlock()

	// Get GPU capacity (simplified - in production, query K8s nodes)
	gpuCapacity := GPUCapacity{
		TotalGPUs:     0,
		AvailableGPUs: 0,
		AllocatedGPUs: 0,
		GPUsByType:    make(map[string]int),
	}

	return &ClusterStatus{
		ClusterID:     c.config.ClusterID,
		ClusterName:   c.config.ClusterName,
		Status:        "online",
		CloudProvider: c.config.CloudProvider,
		Region:        c.config.Region,
		LastHeartbeat: time.Now(),
		GPUCapacity:   gpuCapacity,
		JobStats: JobStats{
			RunningJobs: runningJobs,
			PendingJobs: pendingJobs,
		},
	}
}

// GetActiveJobCount returns the number of active jobs
func (c *Controller) GetActiveJobCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.activeJobs)
}
