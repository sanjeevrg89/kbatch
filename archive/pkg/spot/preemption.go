// Package spot provides spot/preemptible instance management across clouds
package spot

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// PreemptionHandler handles spot instance preemption events
type PreemptionHandler struct {
	allocations     map[string]*SpotAllocation
	handlers        []PreemptionCallback
	checkpointer    Checkpointer
	rescheduleFunc  RescheduleFunc
	mu              sync.RWMutex
	notificationCh  chan *PreemptionNotice
	policy          *SpotPolicy
}

// PreemptionCallback is called when a preemption notice is received
type PreemptionCallback func(notice *PreemptionNotice) error

// Checkpointer interface for saving job state
type Checkpointer interface {
	CreateCheckpoint(ctx context.Context, req *CheckpointRequest) (*CheckpointStatus, error)
	GetCheckpointStatus(ctx context.Context, checkpointID string) (*CheckpointStatus, error)
	RestoreFromCheckpoint(ctx context.Context, checkpointID string) error
}

// RescheduleFunc is called to reschedule a preempted job
type RescheduleFunc func(ctx context.Context, jobID string, checkpoint *CheckpointStatus) error

// NewPreemptionHandler creates a new preemption handler
func NewPreemptionHandler(policy *SpotPolicy, checkpointer Checkpointer, rescheduleFunc RescheduleFunc) *PreemptionHandler {
	return &PreemptionHandler{
		allocations:    make(map[string]*SpotAllocation),
		handlers:       make([]PreemptionCallback, 0),
		checkpointer:   checkpointer,
		rescheduleFunc: rescheduleFunc,
		notificationCh: make(chan *PreemptionNotice, 100),
		policy:         policy,
	}
}

// RegisterAllocation registers a spot allocation for monitoring
func (h *PreemptionHandler) RegisterAllocation(allocation *SpotAllocation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.allocations[allocation.AllocationID] = allocation
}

// UnregisterAllocation removes an allocation from monitoring
func (h *PreemptionHandler) UnregisterAllocation(allocationID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.allocations, allocationID)
}

// AddCallback adds a preemption callback
func (h *PreemptionHandler) AddCallback(callback PreemptionCallback) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.handlers = append(h.handlers, callback)
}

// HandleNotice processes a preemption notice
func (h *PreemptionHandler) HandleNotice(ctx context.Context, notice *PreemptionNotice) error {
	h.mu.RLock()
	allocation, exists := h.allocations[notice.AllocationID]
	handlers := h.handlers
	h.mu.RUnlock()

	if !exists {
		return fmt.Errorf("allocation %s not found", notice.AllocationID)
	}

	// Update allocation status
	h.mu.Lock()
	allocation.Status = AllocationTerminating
	h.mu.Unlock()

	// Calculate time until termination
	timeUntilTermination := time.Until(notice.TerminationTime)

	// Determine if we have enough time for graceful checkpoint
	gracefulCheckpoint := timeUntilTermination > time.Duration(h.policy.PreemptionGracePeriod)*time.Second

	// Create checkpoint if enabled
	var checkpointStatus *CheckpointStatus
	if h.policy.CheckpointEnabled && h.checkpointer != nil {
		checkpointReq := &CheckpointRequest{
			JobID:           notice.JobID,
			AllocationID:    notice.AllocationID,
			Reason:          fmt.Sprintf("spot preemption: %s", notice.Reason),
			Urgent:          !gracefulCheckpoint,
			RequestTime:     time.Now(),
			DeadlineSeconds: int(timeUntilTermination.Seconds()) - 10, // Leave 10s buffer
		}

		var err error
		checkpointStatus, err = h.checkpointer.CreateCheckpoint(ctx, checkpointReq)
		if err != nil {
			// Log but don't fail - checkpoint is best effort
			fmt.Printf("Warning: checkpoint failed for job %s: %v\n", notice.JobID, err)
		}
	}

	// Call registered handlers
	for _, handler := range handlers {
		if err := handler(notice); err != nil {
			fmt.Printf("Warning: preemption handler failed: %v\n", err)
		}
	}

	// Schedule job rescheduling
	if h.rescheduleFunc != nil {
		go func() {
			// Wait for termination plus small buffer
			time.Sleep(timeUntilTermination + 5*time.Second)

			if err := h.rescheduleFunc(ctx, notice.JobID, checkpointStatus); err != nil {
				fmt.Printf("Error rescheduling job %s: %v\n", notice.JobID, err)
			}
		}()
	}

	// Update allocation status
	h.mu.Lock()
	now := time.Now()
	allocation.TerminatedAt = &now
	allocation.TerminationCause = notice.Reason
	allocation.Status = AllocationTerminated
	h.mu.Unlock()

	return nil
}

// NotificationChannel returns the channel for preemption notices
func (h *PreemptionHandler) NotificationChannel() <-chan *PreemptionNotice {
	return h.notificationCh
}

// SendNotification sends a preemption notice
func (h *PreemptionHandler) SendNotification(notice *PreemptionNotice) {
	select {
	case h.notificationCh <- notice:
	default:
		fmt.Printf("Warning: preemption notification channel full, dropping notice for %s\n", notice.AllocationID)
	}
}

// Start starts the preemption handler
func (h *PreemptionHandler) Start(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case notice := <-h.notificationCh:
			if err := h.HandleNotice(ctx, notice); err != nil {
				fmt.Printf("Error handling preemption notice: %v\n", err)
			}
		}
	}
}

// GetAllocation returns an allocation by ID
func (h *PreemptionHandler) GetAllocation(allocationID string) (*SpotAllocation, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	allocation, ok := h.allocations[allocationID]
	return allocation, ok
}

// GetJobAllocation returns the allocation for a job
func (h *PreemptionHandler) GetJobAllocation(jobID string) (*SpotAllocation, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, allocation := range h.allocations {
		if allocation.JobID == jobID {
			return allocation, true
		}
	}
	return nil, false
}

// AWSMetadataWatcher watches AWS spot termination metadata endpoint
type AWSMetadataWatcher struct {
	handler  *PreemptionHandler
	interval time.Duration
}

// NewAWSMetadataWatcher creates a new AWS metadata watcher
func NewAWSMetadataWatcher(handler *PreemptionHandler) *AWSMetadataWatcher {
	return &AWSMetadataWatcher{
		handler:  handler,
		interval: 5 * time.Second,
	}
}

// Watch starts watching the AWS metadata endpoint for termination notices
func (w *AWSMetadataWatcher) Watch(ctx context.Context, allocationID, instanceID string) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Check AWS metadata endpoint
			// In production, this would call:
			// http://169.254.169.254/latest/meta-data/spot/termination-time
			// For now, this is a placeholder
			if termTime := w.checkTerminationNotice(); termTime != nil {
				allocation, ok := w.handler.GetAllocation(allocationID)
				if !ok {
					continue
				}

				notice := &PreemptionNotice{
					AllocationID:    allocationID,
					JobID:           allocation.JobID,
					InstanceID:      instanceID,
					Cloud:           CloudAWS,
					NoticeTime:      time.Now(),
					TerminationTime: *termTime,
					WarningSeconds:  int(time.Until(*termTime).Seconds()),
					Reason:          "EC2 Spot Instance interruption",
				}
				w.handler.SendNotification(notice)
				return // Stop watching after notification
			}
		}
	}
}

func (w *AWSMetadataWatcher) checkTerminationNotice() *time.Time {
	// In production, this would HTTP GET the metadata endpoint
	// and parse the response. For now, returns nil (no termination).
	return nil
}

// GCPMetadataWatcher watches GCP preemption metadata
type GCPMetadataWatcher struct {
	handler  *PreemptionHandler
	interval time.Duration
}

// NewGCPMetadataWatcher creates a new GCP metadata watcher
func NewGCPMetadataWatcher(handler *PreemptionHandler) *GCPMetadataWatcher {
	return &GCPMetadataWatcher{
		handler:  handler,
		interval: 5 * time.Second,
	}
}

// Watch starts watching the GCP metadata endpoint
func (w *GCPMetadataWatcher) Watch(ctx context.Context, allocationID, instanceID string) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Check GCP metadata endpoint
			// http://metadata.google.internal/computeMetadata/v1/instance/preempted
			if preempted := w.checkPreemption(); preempted {
				allocation, ok := w.handler.GetAllocation(allocationID)
				if !ok {
					continue
				}

				// GCP gives 30 seconds warning
				termTime := time.Now().Add(30 * time.Second)
				notice := &PreemptionNotice{
					AllocationID:    allocationID,
					JobID:           allocation.JobID,
					InstanceID:      instanceID,
					Cloud:           CloudGCP,
					NoticeTime:      time.Now(),
					TerminationTime: termTime,
					WarningSeconds:  30,
					Reason:          "GCP preemptible instance termination",
				}
				w.handler.SendNotification(notice)
				return
			}
		}
	}
}

func (w *GCPMetadataWatcher) checkPreemption() bool {
	// In production, this would HTTP GET the metadata endpoint
	return false
}

// AzureScheduledEventsWatcher watches Azure scheduled events
type AzureScheduledEventsWatcher struct {
	handler  *PreemptionHandler
	interval time.Duration
}

// NewAzureScheduledEventsWatcher creates a new Azure watcher
func NewAzureScheduledEventsWatcher(handler *PreemptionHandler) *AzureScheduledEventsWatcher {
	return &AzureScheduledEventsWatcher{
		handler:  handler,
		interval: 5 * time.Second,
	}
}

// Watch starts watching Azure scheduled events
func (w *AzureScheduledEventsWatcher) Watch(ctx context.Context, allocationID, instanceID string) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Check Azure scheduled events endpoint
			// http://169.254.169.254/metadata/scheduledevents?api-version=2020-07-01
			if termTime := w.checkScheduledEvents(); termTime != nil {
				allocation, ok := w.handler.GetAllocation(allocationID)
				if !ok {
					continue
				}

				notice := &PreemptionNotice{
					AllocationID:    allocationID,
					JobID:           allocation.JobID,
					InstanceID:      instanceID,
					Cloud:           CloudAzure,
					NoticeTime:      time.Now(),
					TerminationTime: *termTime,
					WarningSeconds:  int(time.Until(*termTime).Seconds()),
					Reason:          "Azure Spot VM eviction",
				}
				w.handler.SendNotification(notice)
				return
			}
		}
	}
}

func (w *AzureScheduledEventsWatcher) checkScheduledEvents() *time.Time {
	// In production, this would parse Azure scheduled events JSON
	return nil
}
