//go:build ignore

// Package orchestration provides multi-cloud status sync
package orchestration

import (
	"context"
	"fmt"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/db"
)

// MultiCloudStatusSyncController extends StateSyncController for multi-cloud support
type MultiCloudStatusSyncController struct {
	*StateSyncController
	dbRepo        *db.JobRepository
	coreweaveClient CoreWeaveClient
	oracleClient  OracleClient
	gcpClient     GCPClient
}

// NewMultiCloudStatusSyncController creates a new multi-cloud status sync controller
func NewMultiCloudStatusSyncController(
	dbRepo *db.JobRepository,
	cwClient CoreWeaveClient,
	oracleClient OracleClient,
	gcpClient GCPClient,
) *MultiCloudStatusSyncController {
	baseController := NewStateSyncController()

	return &MultiCloudStatusSyncController{
		StateSyncController: baseController,
		dbRepo:              dbRepo,
		coreweaveClient:     cwClient,
		oracleClient:        oracleClient,
		gcpClient:           gcpClient,
	}
}

// syncJobStatusMultiCloud syncs status for a job across multiple clouds
func (s *MultiCloudStatusSyncController) syncJobStatusMultiCloud(ctx context.Context, job *db.Job) error {
	// Determine which cloud the job is running on
	cloudProvider := job.CloudProvider.String
	if !job.CloudProvider.Valid || cloudProvider == "" {
		log.Warnf("Job %s has no cloud provider set, skipping sync", job.Name)
		return nil
	}

	// Get job status from the appropriate cloud
	var k8sStatus string
	var err error

	jobName := job.Name
	if job.K8sResourceName.Valid && job.K8sResourceName.String != "" {
		jobName = job.K8sResourceName.String
	}

	apiVersion := "kubeflow.org/v1"
	kind := "PyTorchJob"
	if job.K8sResourceType.Valid && job.K8sResourceType.String != "" {
		kind = job.K8sResourceType.String
	}

	switch cloudProvider {
	case "coreweave":
		// Use existing CoreWeave client
		if s.coreweaveClient == nil {
			return fmt.Errorf("CoreWeave client not configured")
		}
		k8sStatus, err = s.coreweaveClient.GetJobStatus(ctx, jobName, apiVersion, kind)

	case "oracle":
		if s.oracleClient == nil {
			return fmt.Errorf("Oracle client not configured")
		}
		k8sStatus, err = s.oracleClient.GetJobStatus(ctx, jobName, apiVersion, kind)

	case "gcp":
		if s.gcpClient == nil {
			return fmt.Errorf("GCP client not configured")
		}
		k8sStatus, err = s.gcpClient.GetJobStatus(ctx, jobName, apiVersion, kind)

	default:
		return fmt.Errorf("unsupported cloud provider: %s", cloudProvider)
	}

	if err != nil {
		log.Warnf("Failed to get status for job %s on %s: %v", jobName, cloudProvider, err)
		return s.handleJobNotFoundMultiCloud(ctx, job)
	}

	// Map Kubernetes status to our status
	newStatus := mapKubernetesStatus(k8sStatus)

	// Update database if status changed
	if newStatus != job.Status {
		log.Infof("Job %s status changed: %s → %s (cloud: %s)", job.Name, job.Status, newStatus, cloudProvider)

		switch newStatus {
		case "completed":
			return s.dbRepo.UpdateJobCompleted(ctx, job.ID, 0, 0.0)
		case "failed":
			return s.dbRepo.UpdateJobCompleted(ctx, job.ID, 1, 0.0)
		case "running":
			if job.Status == "queued" || job.Status == "submitted" {
				return s.dbRepo.UpdateJobStarted(ctx, job.ID)
			}
		default:
			return s.dbRepo.UpdateJobStatus(ctx, job.ID, newStatus)
		}
	}

	return nil
}

// handleJobNotFoundMultiCloud handles the case where a job is not found in the cloud
func (s *MultiCloudStatusSyncController) handleJobNotFoundMultiCloud(ctx context.Context, job *db.Job) error {
	// If the job has been running for less than 1 minute, it might just be starting
	if job.StartedAt.Valid && job.StartedAt.Time.After(time.Now().Add(-1*time.Minute)) {
		log.Debugf("Job %s not found but recently started, skipping", job.Name)
		return nil
	}

	// Mark as failed
	log.Warnf("Job %s not found in cloud, marking as failed", job.Name)

	// Update the job with error message
	if err := s.dbRepo.UpdateJobCompleted(ctx, job.ID, 1, 0.0); err != nil {
		return err
	}

	// Set error message
	errorMsg := fmt.Sprintf("Job not found in %s cluster (may have been deleted)", job.CloudProvider.String)
	return s.dbRepo.UpdateJobError(ctx, job.ID, errorMsg)
}

// mapKubernetesStatus maps Kubernetes pod status to our job status
func mapKubernetesStatus(k8sStatus string) string {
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

// syncJobsMultiCloud syncs all running jobs across multiple clouds
func (s *MultiCloudStatusSyncController) syncJobsMultiCloud(ctx context.Context) error {
	// Get all running jobs
	jobs, err := s.dbRepo.GetRunningJobs(ctx)
	if err != nil {
		return fmt.Errorf("failed to get running jobs: %w", err)
	}

	log.Debugf("Syncing status for %d running jobs across multiple clouds", len(jobs))

	syncedCount := 0
	errorCount := 0

	for _, job := range jobs {
		if err := s.syncJobStatusMultiCloud(ctx, job); err != nil {
			log.Errorf("Failed to sync job %s: %v", job.Name, err)
			errorCount++
		} else {
			syncedCount++
		}
	}

	if errorCount > 0 {
		log.Warnf("Multi-cloud status sync completed: %d synced, %d errors", syncedCount, errorCount)
	} else if syncedCount > 0 {
		log.Debugf("Multi-cloud status sync completed: %d jobs synced", syncedCount)
	}

	return nil
}

// StartMultiCloudSync starts the multi-cloud sync loop
func (s *MultiCloudStatusSyncController) StartMultiCloudSync(ctx context.Context) error {
	log.Info("Starting multi-cloud status sync controller")

	ticker := time.NewTicker(s.syncInterval)
	defer ticker.Stop()

	// Do an initial sync immediately
	if err := s.syncJobsMultiCloud(ctx); err != nil {
		log.Errorf("Initial multi-cloud sync error: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			log.Info("Multi-cloud status sync controller stopped")
			return ctx.Err()
		case <-s.stopCh:
			log.Info("Multi-cloud status sync controller stopped via stop channel")
			return nil
		case <-ticker.C:
			if err := s.syncJobsMultiCloud(ctx); err != nil {
				log.Errorf("Multi-cloud sync error: %v", err)
			}
		}
	}
}
