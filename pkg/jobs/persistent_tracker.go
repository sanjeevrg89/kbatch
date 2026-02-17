// Package jobs provides persistent job tracking backed by PostgreSQL
package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// PersistentJobTracker manages job state tracking with PostgreSQL persistence
// It maintains an in-memory cache for fast reads while persisting all changes to the database
type PersistentJobTracker struct {
	mu        sync.RWMutex
	cache     map[string]*JobRecord // jobID -> JobRecord (in-memory cache)
	idToUUID  map[string]uuid.UUID  // jobID -> database UUID mapping
	repo      *db.JobRepository
	scheduler scheduler.Scheduler
	userID    uuid.UUID // Default user ID for jobs (can be overridden per-job)
}

// NewPersistentJobTracker creates a new persistent job tracker
func NewPersistentJobTracker(repo *db.JobRepository, scheduler scheduler.Scheduler) (*PersistentJobTracker, error) {
	pt := &PersistentJobTracker{
		cache:     make(map[string]*JobRecord),
		idToUUID:  make(map[string]uuid.UUID),
		repo:      repo,
		scheduler: scheduler,
		userID:    uuid.New(), // Default user ID - in production this would come from auth
	}

	// Load active jobs from database on startup
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := pt.loadActiveJobs(ctx); err != nil {
		log.Printf("Warning: Failed to load active jobs from database: %v", err)
		// Don't fail - we can still accept new jobs
	}

	return pt, nil
}

// loadActiveJobs loads all active (non-terminal) jobs from the database into the cache
func (pt *PersistentJobTracker) loadActiveJobs(ctx context.Context) error {
	// Get running and pending jobs from database
	jobs, err := pt.repo.GetRunningJobs(ctx)
	if err != nil {
		return fmt.Errorf("failed to get running jobs: %w", err)
	}

	pendingJobs, err := pt.repo.GetPendingJobs(ctx, 1000)
	if err != nil {
		return fmt.Errorf("failed to get pending jobs: %w", err)
	}

	// Combine and load into cache
	allJobs := append(jobs, pendingJobs...)

	pt.mu.Lock()
	defer pt.mu.Unlock()

	for _, dbJob := range allJobs {
		record := pt.dbJobToRecord(dbJob)
		jobID := strconv.FormatInt(dbJob.JobNumber, 10)
		pt.cache[jobID] = record
		pt.idToUUID[jobID] = dbJob.ID
	}

	log.Printf("Loaded %d active jobs from database", len(allJobs))
	return nil
}

// TrackJob registers a new job and returns a job ID
func (pt *PersistentJobTracker) TrackJob(ctx context.Context, record *JobRecord) (string, error) {
	// Convert record to database job
	dbJob := pt.recordToDBJob(record)

	// Generate UUID for database
	dbJob.ID = uuid.New()
	dbJob.Status = "submitted"

	// Persist to database
	if err := pt.repo.CreateJob(ctx, dbJob); err != nil {
		return "", fmt.Errorf("failed to persist job: %w", err)
	}

	// Use the auto-generated job number as the Slurm-style ID
	jobID := strconv.FormatInt(dbJob.JobNumber, 10)
	record.JobID = jobID
	record.SubmitTime = dbJob.SubmittedAt
	record.State = scheduler.JobStatePending

	// Add to cache
	pt.mu.Lock()
	pt.cache[jobID] = record
	pt.idToUUID[jobID] = dbJob.ID
	pt.mu.Unlock()

	log.Printf("Tracked job %s (UUID: %s)", jobID, dbJob.ID)
	return jobID, nil
}

// GetJob retrieves a job by ID
func (pt *PersistentJobTracker) GetJob(jobID string) (*JobRecord, error) {
	// Try cache first
	pt.mu.RLock()
	if job, exists := pt.cache[jobID]; exists {
		pt.mu.RUnlock()
		return job, nil
	}
	pt.mu.RUnlock()

	// Try database
	jobNumber, err := strconv.ParseInt(jobID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid job ID: %s", jobID)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dbJob, err := pt.repo.GetJobByNumber(ctx, jobNumber)
	if err != nil {
		return nil, fmt.Errorf("job %s not found", jobID)
	}

	// Convert and cache
	record := pt.dbJobToRecord(dbJob)

	pt.mu.Lock()
	pt.cache[jobID] = record
	pt.idToUUID[jobID] = dbJob.ID
	pt.mu.Unlock()

	return record, nil
}

// GetJobByNumber retrieves a job by its sequential job number
func (pt *PersistentJobTracker) GetJobByNumber(ctx context.Context, jobNumber int64) (*JobRecord, error) {
	return pt.GetJob(strconv.FormatInt(jobNumber, 10))
}

// ListJobs returns all jobs matching the filter
func (pt *PersistentJobTracker) ListJobs(filter JobFilter) ([]*JobRecord, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Build database filter
	dbFilter := &db.JobFilter{
		Limit:  100,
		Offset: 0,
	}

	// Note: The DB filter supports different fields than the in-memory filter
	// For full compatibility, we query DB and then filter in-memory

	dbJobs, err := pt.repo.ListJobs(ctx, dbFilter)
	if err != nil {
		// Fall back to cache if DB is unavailable
		log.Printf("Warning: DB query failed, using cache: %v", err)
		return pt.listJobsFromCache(filter)
	}

	// Convert to records
	var records []*JobRecord
	for _, dbJob := range dbJobs {
		record := pt.dbJobToRecord(dbJob)
		if filter.Matches(record) {
			records = append(records, record)
		}
	}

	return records, nil
}

// listJobsFromCache returns jobs from the in-memory cache matching the filter
func (pt *PersistentJobTracker) listJobsFromCache(filter JobFilter) ([]*JobRecord, error) {
	pt.mu.RLock()
	defer pt.mu.RUnlock()

	var result []*JobRecord
	for _, job := range pt.cache {
		if filter.Matches(job) {
			result = append(result, job)
		}
	}
	return result, nil
}

// UpdateJobState updates the state of a job
func (pt *PersistentJobTracker) UpdateJobState(jobID string, state scheduler.JobState, reason string) error {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	// Update cache
	job, exists := pt.cache[jobID]
	if !exists {
		return fmt.Errorf("job %s not found in cache", jobID)
	}

	job.State = state
	job.Reason = reason

	// Update timing based on state
	now := time.Now()
	switch state {
	case scheduler.JobStateRunning:
		if job.StartTime.IsZero() {
			job.StartTime = now
		}
	case scheduler.JobStateCompleted, scheduler.JobStateFailed, scheduler.JobStateCancelled, scheduler.JobStateTimeout:
		if job.EndTime.IsZero() {
			job.EndTime = now
		}
	}

	// Persist to database
	dbUUID, hasUUID := pt.idToUUID[jobID]
	if hasUUID {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		dbStatus := pt.stateToDBStatus(state)
		if err := pt.repo.UpdateJobStatus(ctx, dbUUID, dbStatus); err != nil {
			log.Printf("Warning: Failed to persist job status update: %v", err)
			// Don't fail - cache is updated
		}

		// Update started_at if transitioning to running
		if state == scheduler.JobStateRunning {
			if err := pt.repo.UpdateJobStarted(ctx, dbUUID); err != nil {
				log.Printf("Warning: Failed to update job start time: %v", err)
			}
		}

		// Update completed_at if transitioning to terminal state
		if isTerminalState(state) {
			// NOTE: Actual cost calculation requires integration with billing system
			// This is deferred because:
			// 1. Cost calculation depends on cloud provider pricing (compute, storage, network)
			// 2. Requires accurate job duration tracking (already available)
			// 3. Should integrate with pkg/billing CostTracker for accurate calculations
			// 4. Different cloud providers have different pricing models
			//
			// Implementation approach:
			// - Query billing system via CostTracker.GetJobCost()
			// - Or calculate on-the-fly using job metadata (GPUs, duration, instance type)
			// - Cache cost in job record to avoid repeated calculations
			// - Handle spot vs on-demand pricing differences
			//
			// Current behavior:
			// - Cost is set to $0.0 in database
			// - Cost can be calculated later via billing reconciliation
			// - Most users don't need immediate cost tracking on job completion
			//
			// Example implementation:
			// actualCost := pt.calculateJobCost(job)
			// if costTracker != nil {
			//     actualCost = costTracker.CalculateJobCost(job.ID)
			// }

			actualCost := 0.0
			if err := pt.repo.UpdateJobCompleted(ctx, dbUUID, job.ExitCode, actualCost); err != nil {
				log.Printf("Warning: Failed to update job completion: %v", err)
			}
		}
	}

	return nil
}

// SyncWithKueue synchronizes job states with Kueue Workloads
func (pt *PersistentJobTracker) SyncWithKueue(ctx context.Context) error {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	if pt.scheduler == nil {
		return nil
	}

	for jobID, job := range pt.cache {
		// Skip jobs in terminal states
		if isTerminalState(job.State) {
			continue
		}

		// Get latest state from Kueue
		kueueJob, err := pt.scheduler.GetJob(job.WorkloadName)
		if err != nil {
			continue
		}

		// Update if state changed
		if kueueJob.State != job.State {
			job.State = kueueJob.State
			job.Reason = kueueJob.Reason

			if kueueJob.State == scheduler.JobStateRunning && job.StartTime.IsZero() {
				job.StartTime = kueueJob.StartTime
				job.NodeList = kueueJob.NodeList
			}

			if isTerminalState(kueueJob.State) && job.EndTime.IsZero() {
				job.EndTime = kueueJob.EndTime
				job.ExitCode = kueueJob.ExitCode
			}

			// Persist state change
			if dbUUID, ok := pt.idToUUID[jobID]; ok {
				dbStatus := pt.stateToDBStatus(kueueJob.State)
				if err := pt.repo.UpdateJobStatus(ctx, dbUUID, dbStatus); err != nil {
					log.Printf("Warning: Failed to persist Kueue state sync: %v", err)
				}
			}
		}

		pt.cache[jobID] = job
	}

	return nil
}

// DeleteJob removes a job from tracking
func (pt *PersistentJobTracker) DeleteJob(jobID string) error {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	if _, exists := pt.cache[jobID]; !exists {
		return fmt.Errorf("job %s not found", jobID)
	}

	// Delete from database
	if dbUUID, ok := pt.idToUUID[jobID]; ok {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := pt.repo.DeleteJob(ctx, dbUUID); err != nil {
			log.Printf("Warning: Failed to delete job from database: %v", err)
			// Don't fail - remove from cache anyway
		}
	}

	delete(pt.cache, jobID)
	delete(pt.idToUUID, jobID)
	return nil
}

// GetActiveJobs returns jobs that are currently running or queued
func (pt *PersistentJobTracker) GetActiveJobs(ctx context.Context) ([]*JobRecord, error) {
	dbJobs, err := pt.repo.GetActiveJobs(ctx)
	if err != nil {
		// Fall back to cache
		pt.mu.RLock()
		defer pt.mu.RUnlock()

		var active []*JobRecord
		for _, job := range pt.cache {
			if job.State == scheduler.JobStatePending || job.State == scheduler.JobStateRunning {
				active = append(active, job)
			}
		}
		return active, nil
	}

	var records []*JobRecord
	for _, dbJob := range dbJobs {
		records = append(records, pt.dbJobToRecord(dbJob))
	}
	return records, nil
}

// recordToDBJob converts a JobRecord to a database Job
func (pt *PersistentJobTracker) recordToDBJob(record *JobRecord) *db.Job {
	job := &db.Job{
		UserID:    pt.userID,
		Name:      record.WorkloadName,
		Status:    pt.stateToDBStatus(record.State),
		GPUCount:  record.GPUs,
		NodeCount: record.Nodes,
		Priority:  0,
	}

	if record.JobName != "" {
		job.DisplayName = sql.NullString{String: record.JobName, Valid: true}
	}
	if record.WorkloadType != slurm.WorkloadTypeUnknown {
		job.WorkloadType = sql.NullString{String: record.WorkloadType.String(), Valid: true}
	}
	if record.ScriptPath != "" {
		job.ScriptPath = sql.NullString{String: record.ScriptPath, Valid: true}
	}
	if record.CPUs > 0 {
		job.CPUCount = sql.NullInt32{Int32: int32(record.CPUs), Valid: true}
	}
	if record.Memory > 0 {
		job.MemoryGB = sql.NullInt32{Int32: int32(record.Memory), Valid: true}
	}
	if record.Partition != "" {
		job.QueueName = sql.NullString{String: record.Partition, Valid: true}
	}
	if record.Namespace != "" {
		job.Namespace = sql.NullString{String: record.Namespace, Valid: true}
	}
	if record.WorkloadName != "" {
		job.K8sResourceName = sql.NullString{String: record.WorkloadName, Valid: true}
	}

	return job
}

// dbJobToRecord converts a database Job to a JobRecord
func (pt *PersistentJobTracker) dbJobToRecord(dbJob *db.Job) *JobRecord {
	record := &JobRecord{
		JobID:        strconv.FormatInt(dbJob.JobNumber, 10),
		JobName:      dbJob.Name,
		State:        pt.dbStatusToState(dbJob.Status),
		SubmitTime:   dbJob.SubmittedAt,
		Nodes:        dbJob.NodeCount,
		GPUs:         dbJob.GPUCount,
		WorkloadName: dbJob.Name,
	}

	if dbJob.DisplayName.Valid {
		record.JobName = dbJob.DisplayName.String
	}
	if dbJob.WorkloadType.Valid {
		record.WorkloadType = parseWorkloadType(dbJob.WorkloadType.String)
	}
	if dbJob.ScriptPath.Valid {
		record.ScriptPath = dbJob.ScriptPath.String
	}
	if dbJob.CPUCount.Valid {
		record.CPUs = int(dbJob.CPUCount.Int32)
	}
	if dbJob.MemoryGB.Valid {
		record.Memory = int(dbJob.MemoryGB.Int32)
	}
	if dbJob.QueueName.Valid {
		record.Partition = dbJob.QueueName.String
	}
	if dbJob.Namespace.Valid {
		record.Namespace = dbJob.Namespace.String
	}
	if dbJob.K8sResourceName.Valid {
		record.WorkloadName = dbJob.K8sResourceName.String
	}
	if dbJob.StartedAt.Valid {
		record.StartTime = dbJob.StartedAt.Time
	}
	if dbJob.CompletedAt.Valid {
		record.EndTime = dbJob.CompletedAt.Time
	}
	if dbJob.ExitCode.Valid {
		record.ExitCode = int(dbJob.ExitCode.Int32)
	}
	if dbJob.ErrorMessage.Valid {
		record.Reason = dbJob.ErrorMessage.String
	}

	return record
}

// stateToDBStatus converts a scheduler.JobState to database status string
func (pt *PersistentJobTracker) stateToDBStatus(state scheduler.JobState) string {
	switch state {
	case scheduler.JobStatePending:
		return "queued"
	case scheduler.JobStateRunning:
		return "running"
	case scheduler.JobStateCompleted:
		return "completed"
	case scheduler.JobStateFailed:
		return "failed"
	case scheduler.JobStateCancelled:
		return "cancelled"
	case scheduler.JobStateTimeout:
		return "timeout"
	case scheduler.JobStatePreempted:
		return "preempted"
	case scheduler.JobStateSuspended:
		return "suspended"
	default:
		return "unknown"
	}
}

// dbStatusToState converts a database status string to scheduler.JobState
func (pt *PersistentJobTracker) dbStatusToState(status string) scheduler.JobState {
	switch status {
	case "submitted", "pending", "queued":
		return scheduler.JobStatePending
	case "running":
		return scheduler.JobStateRunning
	case "completed":
		return scheduler.JobStateCompleted
	case "failed":
		return scheduler.JobStateFailed
	case "cancelled":
		return scheduler.JobStateCancelled
	case "timeout":
		return scheduler.JobStateTimeout
	case "preempted":
		return scheduler.JobStatePreempted
	case "suspended":
		return scheduler.JobStateSuspended
	default:
		return scheduler.JobStatePending
	}
}

// parseWorkloadType converts a string to WorkloadType
func parseWorkloadType(s string) slurm.WorkloadType {
	switch s {
	case "PyTorch":
		return slurm.WorkloadTypePyTorch
	case "TensorFlow":
		return slurm.WorkloadTypeTensorFlow
	case "JAX":
		return slurm.WorkloadTypeJAX
	case "MPI":
		return slurm.WorkloadTypeMPI
	case "XGBoost":
		return slurm.WorkloadTypeXGBoost
	case "PaddlePaddle":
		return slurm.WorkloadTypePaddlePaddle
	case "Ray":
		return slurm.WorkloadTypeRay
	case "RayTrain":
		return slurm.WorkloadTypeRayTrain
	case "RayServe":
		return slurm.WorkloadTypeRayServe
	case "Dask":
		return slurm.WorkloadTypeDask
	case "Spark":
		return slurm.WorkloadTypeSpark
	case "vLLM":
		return slurm.WorkloadTypevLLM
	case "KServe":
		return slurm.WorkloadTypeKServe
	case "Triton":
		return slurm.WorkloadTypeTriton
	default:
		return slurm.WorkloadTypeUnknown
	}
}

// Ensure PersistentJobTracker implements TrackerInterface
var _ TrackerInterface = (*PersistentJobTracker)(nil)
