// Package spot provides spot/preemptible instance management across clouds
package spot

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Manager coordinates spot instance lifecycle
type Manager struct {
	advisor            *Advisor
	preemptionHandler  *PreemptionHandler
	checkpointManager  *CheckpointManager
	allocations        map[string]*SpotAllocation
	policy             *SpotPolicy
	metrics            *SpotMetrics
	mu                 sync.RWMutex
}

// SpotMetrics tracks spot usage metrics
type SpotMetrics struct {
	TotalAllocations     int64
	ActiveAllocations    int64
	TerminatedAllocations int64
	SuccessfulCheckpoints int64
	FailedCheckpoints    int64
	TotalSavings         float64
	TotalSpotHours       float64
	mu                   sync.RWMutex
}

// NewManager creates a new spot manager
func NewManager(policy *SpotPolicy, storage CheckpointStorage) *Manager {
	checkpointManager := NewCheckpointManager(storage)

	m := &Manager{
		advisor:           NewAdvisor(policy),
		checkpointManager: checkpointManager,
		allocations:       make(map[string]*SpotAllocation),
		policy:            policy,
		metrics:           &SpotMetrics{},
	}

	// Create preemption handler with reschedule function
	m.preemptionHandler = NewPreemptionHandler(
		policy,
		checkpointManager,
		m.rescheduleJob,
	)

	return m
}

// RequestSpotInstance requests a spot instance for a job
func (m *Manager) RequestSpotInstance(ctx context.Context, req *SpotRequest) (*SpotAllocation, error) {
	// Get best spot option
	recommendation, err := m.advisor.GetBestOption(ctx, req)
	if err != nil {
		if req.FallbackOnDemand {
			// Fall back to on-demand
			return m.allocateOnDemand(ctx, req)
		}
		return nil, fmt.Errorf("no spot instances available: %w", err)
	}

	// Create allocation
	allocation := &SpotAllocation{
		AllocationID:  uuid.New().String(),
		JobID:         req.JobID,
		InstanceType:  recommendation.InstanceType,
		Cloud:         recommendation.Cloud,
		Region:        recommendation.Region,
		Zone:          recommendation.Zone,
		SpotPrice:     recommendation.SpotPrice,
		OnDemandPrice: recommendation.SpotPrice / (1 - recommendation.Savings),
		Status:        AllocationPending,
		AllocatedAt:   time.Now(),
	}

	m.mu.Lock()
	m.allocations[allocation.AllocationID] = allocation
	m.metrics.TotalAllocations++
	m.metrics.ActiveAllocations++
	m.mu.Unlock()

	// Register for preemption monitoring
	m.preemptionHandler.RegisterAllocation(allocation)

	// Start cloud-specific preemption watcher
	go m.startPreemptionWatcher(ctx, allocation)

	return allocation, nil
}

// allocateOnDemand allocates an on-demand instance as fallback
func (m *Manager) allocateOnDemand(ctx context.Context, req *SpotRequest) (*SpotAllocation, error) {
	// In production, this would request an on-demand instance
	allocation := &SpotAllocation{
		AllocationID:  uuid.New().String(),
		JobID:         req.JobID,
		InstanceType:  "p4d.24xlarge", // Default
		Cloud:         CloudAWS,
		Region:        "us-east-1",
		SpotPrice:     0, // On-demand
		OnDemandPrice: 32.77,
		Status:        AllocationFulfilled,
		AllocatedAt:   time.Now(),
	}

	m.mu.Lock()
	m.allocations[allocation.AllocationID] = allocation
	m.metrics.TotalAllocations++
	m.metrics.ActiveAllocations++
	m.mu.Unlock()

	return allocation, nil
}

// startPreemptionWatcher starts the appropriate cloud watcher
func (m *Manager) startPreemptionWatcher(ctx context.Context, allocation *SpotAllocation) {
	switch allocation.Cloud {
	case CloudAWS:
		watcher := NewAWSMetadataWatcher(m.preemptionHandler)
		watcher.Watch(ctx, allocation.AllocationID, allocation.InstanceID)
	case CloudGCP:
		watcher := NewGCPMetadataWatcher(m.preemptionHandler)
		watcher.Watch(ctx, allocation.AllocationID, allocation.InstanceID)
	case CloudAzure:
		watcher := NewAzureScheduledEventsWatcher(m.preemptionHandler)
		watcher.Watch(ctx, allocation.AllocationID, allocation.InstanceID)
	}
}

// rescheduleJob reschedules a preempted job
func (m *Manager) rescheduleJob(ctx context.Context, jobID string, checkpoint *CheckpointStatus) error {
	// Get original request (in production, would fetch from storage)
	req := &SpotRequest{
		JobID:            jobID,
		FallbackOnDemand: true, // More likely to use on-demand after preemption
	}

	// Try to allocate again
	newAllocation, err := m.RequestSpotInstance(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to reschedule job %s: %w", jobID, err)
	}

	// Restore from checkpoint if available
	if checkpoint != nil && checkpoint.Status == CheckpointCompleted {
		if err := m.checkpointManager.RestoreFromCheckpoint(ctx, checkpoint.CheckpointID); err != nil {
			return fmt.Errorf("failed to restore checkpoint: %w", err)
		}
	}

	fmt.Printf("Job %s rescheduled to allocation %s\n", jobID, newAllocation.AllocationID)
	return nil
}

// ReleaseAllocation releases a spot allocation
func (m *Manager) ReleaseAllocation(allocationID string) error {
	m.mu.Lock()
	allocation, ok := m.allocations[allocationID]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("allocation %s not found", allocationID)
	}

	now := time.Now()
	allocation.Status = AllocationTerminated
	allocation.TerminatedAt = &now
	allocation.TerminationCause = "released by user"

	m.metrics.ActiveAllocations--
	m.metrics.TerminatedAllocations++

	// Calculate and track savings
	if allocation.SpotPrice > 0 {
		duration := now.Sub(allocation.AllocatedAt).Hours()
		savings := (allocation.OnDemandPrice - allocation.SpotPrice) * duration
		m.metrics.TotalSavings += savings
		m.metrics.TotalSpotHours += duration
	}

	m.mu.Unlock()

	m.preemptionHandler.UnregisterAllocation(allocationID)

	return nil
}

// GetAllocation returns an allocation by ID
func (m *Manager) GetAllocation(allocationID string) (*SpotAllocation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	allocation, ok := m.allocations[allocationID]
	if !ok {
		return nil, fmt.Errorf("allocation %s not found", allocationID)
	}

	return allocation, nil
}

// GetJobAllocation returns the active allocation for a job
func (m *Manager) GetJobAllocation(jobID string) (*SpotAllocation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, allocation := range m.allocations {
		if allocation.JobID == jobID && allocation.Status != AllocationTerminated {
			return allocation, nil
		}
	}

	return nil, fmt.Errorf("no active allocation for job %s", jobID)
}

// GetRecommendations returns spot recommendations for a request
func (m *Manager) GetRecommendations(ctx context.Context, req *SpotRequest) ([]SpotRecommendation, error) {
	return m.advisor.GetRecommendations(ctx, req)
}

// ShouldUseSpot determines if spot should be used
func (m *Manager) ShouldUseSpot(ctx context.Context, req *SpotRequest) (bool, string) {
	return m.advisor.ShouldUseSpot(ctx, req)
}

// GetMetrics returns spot usage metrics
func (m *Manager) GetMetrics() *SpotMetrics {
	m.metrics.mu.RLock()
	defer m.metrics.mu.RUnlock()

	return &SpotMetrics{
		TotalAllocations:      m.metrics.TotalAllocations,
		ActiveAllocations:     m.metrics.ActiveAllocations,
		TerminatedAllocations: m.metrics.TerminatedAllocations,
		SuccessfulCheckpoints: m.metrics.SuccessfulCheckpoints,
		FailedCheckpoints:     m.metrics.FailedCheckpoints,
		TotalSavings:          m.metrics.TotalSavings,
		TotalSpotHours:        m.metrics.TotalSpotHours,
	}
}

// GetSavingsReport returns a savings report
func (m *Manager) GetSavingsReport(period string) *SpotSavingsReport {
	metrics := m.GetMetrics()

	var onDemandEquivalent float64
	if metrics.TotalSpotHours > 0 && metrics.TotalSavings > 0 {
		// Estimate what on-demand would have cost
		avgSavingsRate := metrics.TotalSavings / metrics.TotalSpotHours
		onDemandEquivalent = metrics.TotalSpotHours * avgSavingsRate / 0.6 // Assume 60% average savings
	}

	return &SpotSavingsReport{
		Period:                period,
		TotalSpotHours:        metrics.TotalSpotHours,
		SpotCost:              onDemandEquivalent - metrics.TotalSavings,
		OnDemandEquivalent:    onDemandEquivalent,
		TotalSavings:          metrics.TotalSavings,
		SavingsPercentage:     0.6, // Placeholder
		Interruptions:         int(metrics.TerminatedAllocations),
		SuccessfulCheckpoints: int(metrics.SuccessfulCheckpoints),
		FailedCheckpoints:     int(metrics.FailedCheckpoints),
	}
}

// RegisterProvider registers a cloud price provider
func (m *Manager) RegisterProvider(cloud CloudProvider, provider PriceProvider) {
	m.advisor.RegisterProvider(cloud, provider)
}

// Start starts the spot manager background processes
func (m *Manager) Start(ctx context.Context) {
	// Start advisor background price updates
	go m.advisor.Start(ctx)

	// Start preemption handler
	go m.preemptionHandler.Start(ctx)

	// Start periodic checkpoint if enabled
	if m.policy.CheckpointEnabled && m.policy.CheckpointInterval > 0 {
		go m.periodicCheckpoint(ctx)
	}
}

// periodicCheckpoint creates periodic checkpoints for all active allocations
func (m *Manager) periodicCheckpoint(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(m.policy.CheckpointInterval) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.checkpointAllActiveJobs(ctx)
		}
	}
}

// checkpointAllActiveJobs creates checkpoints for all active spot jobs
func (m *Manager) checkpointAllActiveJobs(ctx context.Context) {
	m.mu.RLock()
	var activeAllocations []*SpotAllocation
	for _, allocation := range m.allocations {
		if allocation.Status == AllocationRunning {
			activeAllocations = append(activeAllocations, allocation)
		}
	}
	m.mu.RUnlock()

	for _, allocation := range activeAllocations {
		req := &CheckpointRequest{
			JobID:           allocation.JobID,
			AllocationID:    allocation.AllocationID,
			Reason:          "periodic checkpoint",
			Urgent:          false,
			RequestTime:     time.Now(),
			DeadlineSeconds: 300, // 5 minute deadline
		}

		_, err := m.checkpointManager.CreateCheckpoint(ctx, req)
		if err != nil {
			m.metrics.mu.Lock()
			m.metrics.FailedCheckpoints++
			m.metrics.mu.Unlock()
		} else {
			m.metrics.mu.Lock()
			m.metrics.SuccessfulCheckpoints++
			m.metrics.mu.Unlock()
		}
	}
}

// UpdateAllocationStatus updates the status of an allocation
func (m *Manager) UpdateAllocationStatus(allocationID string, status AllocationStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	allocation, ok := m.allocations[allocationID]
	if !ok {
		return fmt.Errorf("allocation %s not found", allocationID)
	}

	allocation.Status = status
	return nil
}

// ListActiveAllocations returns all active allocations
func (m *Manager) ListActiveAllocations() []*SpotAllocation {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var active []*SpotAllocation
	for _, allocation := range m.allocations {
		if allocation.Status != AllocationTerminated && allocation.Status != AllocationFailed {
			active = append(active, allocation)
		}
	}
	return active
}
