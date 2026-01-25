// Package orchestration provides job orchestration and status synchronization
package orchestration

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/quantumhpc/quantum/pkg/coreweave"
	"github.com/quantumhpc/quantum/pkg/db"
	"github.com/sirupsen/logrus"
)

var log = logrus.New()

// StatusSyncController watches jobs in CoreWeave and syncs status to database
type StatusSyncController struct {
	db              *db.JobRepository
	coreweaveClient *coreweave.Client
	syncInterval    time.Duration
	stopCh          chan struct{}
}

// NewStatusSyncController creates a new status sync controller
func NewStatusSyncController(dbClient *db.JobRepository, cwClient *coreweave.Client) *StatusSyncController {
	return &StatusSyncController{
		db:              dbClient,
		coreweaveClient: cwClient,
		syncInterval:    10 * time.Second,
		stopCh:          make(chan struct{}),
	}
}

// SetSyncInterval sets the sync interval (useful for testing)
func (s *StatusSyncController) SetSyncInterval(interval time.Duration) {
	s.syncInterval = interval
}

// Start runs the status sync loop
func (s *StatusSyncController) Start(ctx context.Context) error {
	log.Info("Status sync controller started")

	ticker := time.NewTicker(s.syncInterval)
	defer ticker.Stop()

	// Do an initial sync immediately
	if err := s.syncJobs(ctx); err != nil {
		log.Errorf("Initial status sync error: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			log.Info("Status sync controller stopped")
			return ctx.Err()
		case <-s.stopCh:
			log.Info("Status sync controller stopped via stop channel")
			return nil
		case <-ticker.C:
			if err := s.syncJobs(ctx); err != nil {
				log.Errorf("Status sync error: %v", err)
			}
		}
	}
}

// Stop stops the status sync controller
func (s *StatusSyncController) Stop() {
	close(s.stopCh)
}

// syncJobs syncs status for all running jobs
func (s *StatusSyncController) syncJobs(ctx context.Context) error {
	// Get all running jobs from database
	jobs, err := s.db.GetRunningJobs(ctx)
	if err != nil {
		return fmt.Errorf("failed to get running jobs: %w", err)
	}

	log.Debugf("Syncing status for %d running jobs", len(jobs))

	// Sync each job
	syncedCount := 0
	errorCount := 0

	for _, job := range jobs {
		if err := s.syncJobStatus(ctx, job); err != nil {
			log.Errorf("Failed to sync job %s: %v", job.Name, err)
			errorCount++
		} else {
			syncedCount++
		}
	}

	if errorCount > 0 {
		log.Warnf("Status sync completed: %d synced, %d errors", syncedCount, errorCount)
	} else if syncedCount > 0 {
		log.Debugf("Status sync completed: %d jobs synced", syncedCount)
	}

	return nil
}

// syncJobStatus syncs status for a single job
func (s *StatusSyncController) syncJobStatus(ctx context.Context, job *db.Job) error {
	// Get job status from CoreWeave
	// Use the k8s_resource_name if available, otherwise use job name
	jobName := job.Name
	if job.K8sResourceName.Valid && job.K8sResourceName.String != "" {
		jobName = job.K8sResourceName.String
	}

	// Determine API version and kind from job metadata
	apiVersion := "kubeflow.org/v1"
	kind := "PyTorchJob"
	if job.K8sResourceType.Valid && job.K8sResourceType.String != "" {
		kind = job.K8sResourceType.String
	}

	k8sStatus, err := s.coreweaveClient.GetJobStatus(ctx, jobName, apiVersion, kind)
	if err != nil {
		// Job might have been deleted - mark as failed
		log.Warnf("Failed to get status for job %s: %v", jobName, err)
		return s.handleJobNotFound(ctx, job)
	}

	// Map Kubernetes status to our status
	newStatus := s.mapKubernetesStatus(k8sStatus)

	// Update database if status changed
	if newStatus != job.Status {
		log.Infof("Job %s status changed: %s → %s", job.Name, job.Status, newStatus)

		switch newStatus {
		case "completed":
			// Job completed successfully
			return s.db.UpdateJobCompleted(ctx, job.ID, 0, 0.0) // exitCode=0, actualCost will be calculated later
		case "failed":
			// Job failed
			return s.db.UpdateJobCompleted(ctx, job.ID, 1, 0.0) // exitCode=1
		case "running":
			// Job started running
			if job.Status == "queued" || job.Status == "submitted" {
				return s.db.UpdateJobStarted(ctx, job.ID)
			}
		default:
			// Just update status
			return s.db.UpdateJobStatus(ctx, job.ID, newStatus)
		}
	}

	return nil
}

// handleJobNotFound handles the case where a job is not found in CoreWeave
func (s *StatusSyncController) handleJobNotFound(ctx context.Context, job *db.Job) error {
	// If the job has been running for less than 1 minute, it might just be starting
	if job.StartedAt.Valid && time.Since(job.StartedAt.Time) < time.Minute {
		log.Debugf("Job %s not found but recently started, skipping", job.Name)
		return nil
	}

	// Mark as failed
	log.Warnf("Job %s not found in CoreWeave, marking as failed", job.Name)

	// Set error message
	errorMsg := sql.NullString{
		String: "Job not found in cluster (may have been deleted)",
		Valid:  true,
	}

	// Update the job with error message
	// Use UpdateJobCompleted with exitCode=1 to mark as failed
	if err := s.db.UpdateJobCompleted(ctx, job.ID, 1, 0.0); err != nil {
		return err
	}

	// Update error message
	return s.db.UpdateJobError(ctx, job.ID, errorMsg.String)
}

// mapKubernetesStatus maps Kubernetes pod status to our job status
func (s *StatusSyncController) mapKubernetesStatus(k8sStatus string) string {
	// Map Kubernetes status to database status
	switch k8sStatus {
	case "Pending":
		return "queued" // Waiting to be scheduled
	case "Running":
		return "running"
	case "Completed", "Succeeded":
		return "completed"
	case "Failed":
		return "failed"
	case "Unknown":
		return "running" // Keep as running, will check again next cycle
	default:
		return "running"
	}
}

// SyncJobNow immediately syncs a specific job (useful for testing)
func (s *StatusSyncController) SyncJobNow(ctx context.Context, jobID string) error {
	// This would need to fetch the job by ID and sync it
	// For now, trigger a full sync
	return s.syncJobs(ctx)
}

// GetSyncStats returns statistics about the sync controller
type SyncStats struct {
	LastSyncTime    time.Time
	TotalJobsSynced int64
	ErrorCount      int64
	ActiveJobs      int
}

func (s *StatusSyncController) GetSyncStats(ctx context.Context) (*SyncStats, error) {
	jobs, err := s.db.GetRunningJobs(ctx)
	if err != nil {
		return nil, err
	}

	return &SyncStats{
		LastSyncTime: time.Now(),
		ActiveJobs:   len(jobs),
	}, nil
}
