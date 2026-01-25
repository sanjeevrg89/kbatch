// Package orchestration provides multi-cloud status sync
package orchestration

import (
	"context"
	"fmt"

	"github.com/quantumhpc/quantum/pkg/db"
)

// MultiCloudStatusSyncController extends StatusSyncController for multi-cloud
type MultiCloudStatusSyncController struct {
	*StatusSyncController
	oracleClient OracleClient
	gcpClient    GCPClient
}

// NewMultiCloudStatusSyncController creates a new multi-cloud status sync controller
func NewMultiCloudStatusSyncController(
	dbRepo *db.JobRepository,
	cwClient interface{}, // CoreWeave client
	oracleClient OracleClient,
	gcpClient GCPClient,
) *MultiCloudStatusSyncController {
	// TODO: Fix type conversion for cwClient
	// baseController := NewStatusSyncController(dbRepo, cwClient)

	return &MultiCloudStatusSyncController{
		// StatusSyncController: baseController,
		oracleClient: oracleClient,
		gcpClient:    gcpClient,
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
		return s.handleJobNotFound(ctx, job)
	}

	// Map Kubernetes status to our status
	newStatus := s.mapKubernetesStatus(k8sStatus)

	// Update database if status changed
	if newStatus != job.Status {
		log.Infof("Job %s status changed: %s → %s (cloud: %s)", job.Name, job.Status, newStatus, cloudProvider)

		switch newStatus {
		case "completed":
			return s.db.UpdateJobCompleted(ctx, job.ID, 0, 0.0)
		case "failed":
			return s.db.UpdateJobCompleted(ctx, job.ID, 1, 0.0)
		case "running":
			if job.Status == "queued" || job.Status == "submitted" {
				return s.db.UpdateJobStarted(ctx, job.ID)
			}
		default:
			return s.db.UpdateJobStatus(ctx, job.ID, newStatus)
		}
	}

	return nil
}

// syncJobsMultiCloud syncs all running jobs across multiple clouds
func (s *MultiCloudStatusSyncController) syncJobsMultiCloud(ctx context.Context) error {
	// Get all running jobs
	jobs, err := s.db.GetRunningJobs(ctx)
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
