// Package jobs provides job tracking interfaces and implementations
package jobs

import (
	"context"

	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
)

// TrackerInterface defines the interface for job tracking
// This allows switching between in-memory and persistent implementations
type TrackerInterface interface {
	// TrackJob registers a new job and returns a job ID
	TrackJob(ctx context.Context, record *JobRecord) (string, error)

	// GetJob retrieves a job by ID
	GetJob(jobID string) (*JobRecord, error)

	// GetJobByNumber retrieves a job by its sequential job number
	GetJobByNumber(ctx context.Context, jobNumber int64) (*JobRecord, error)

	// ListJobs returns all jobs matching the filter
	ListJobs(filter JobFilter) ([]*JobRecord, error)

	// UpdateJobState updates the state of a job
	UpdateJobState(jobID string, state scheduler.JobState, reason string) error

	// SyncWithKueue synchronizes job states with Kueue Workloads
	SyncWithKueue(ctx context.Context) error

	// DeleteJob removes a job from tracking
	DeleteJob(jobID string) error

	// GetActiveJobs returns jobs that are currently running or queued
	GetActiveJobs(ctx context.Context) ([]*JobRecord, error)
}

// Ensure JobTracker implements TrackerInterface
var _ TrackerInterface = (*JobTracker)(nil)
