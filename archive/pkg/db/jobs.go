//go:build ignore

// Package db provides job repository for database operations
package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JobRepository handles all job-related database operations
type JobRepository struct {
	client *Client
}

// NewJobRepository creates a new job repository
func NewJobRepository(client *Client) *JobRepository {
	return &JobRepository{client: client}
}

// Job represents a job in the database
type Job struct {
	ID              uuid.UUID              `json:"id"`
	UserID          uuid.UUID              `json:"user_id"`
	Name            string                 `json:"name"`
	DisplayName     sql.NullString         `json:"display_name,omitempty"`
	JobNumber       int64                  `json:"job_number"`
	Status          string                 `json:"status"`
	ExitCode        sql.NullInt32          `json:"exit_code,omitempty"`
	ErrorMessage    sql.NullString         `json:"error_message,omitempty"`
	Framework       sql.NullString         `json:"framework,omitempty"`
	WorkloadType    sql.NullString         `json:"workload_type,omitempty"`
	ScriptPath      sql.NullString         `json:"script_path,omitempty"`
	ScriptHash      sql.NullString         `json:"script_hash,omitempty"`
	Command         []string               `json:"command,omitempty"`
	CPUCount        sql.NullInt32          `json:"cpu_count,omitempty"`
	MemoryGB        sql.NullInt32          `json:"memory_gb,omitempty"`
	GPUCount        int                    `json:"gpu_count"`
	GPUType         sql.NullString         `json:"gpu_type,omitempty"`
	NodeCount       int                    `json:"node_count"`
	CloudProvider   sql.NullString         `json:"cloud_provider,omitempty"`
	Region          sql.NullString         `json:"region,omitempty"`
	InstanceType    sql.NullString         `json:"instance_type,omitempty"`
	SpotInstance    bool                   `json:"spot_instance"`
	QueueName       sql.NullString         `json:"queue_name,omitempty"`
	Priority        int                    `json:"priority"`
	SubmittedAt     time.Time              `json:"submitted_at"`
	StartedAt       sql.NullTime           `json:"started_at,omitempty"`
	CompletedAt     sql.NullTime           `json:"completed_at,omitempty"`
	DurationSeconds sql.NullInt32          `json:"duration_seconds,omitempty"`
	EstimatedCost   sql.NullFloat64        `json:"estimated_cost_usd,omitempty"`
	ActualCost      sql.NullFloat64        `json:"actual_cost_usd,omitempty"`
	SavingsPercent  sql.NullFloat64        `json:"savings_percent,omitempty"`
	Namespace       sql.NullString         `json:"namespace,omitempty"`
	K8sResourceType sql.NullString         `json:"k8s_resource_type,omitempty"`
	K8sResourceName sql.NullString         `json:"k8s_resource_name,omitempty"`
	ClusterName     sql.NullString         `json:"cluster_name,omitempty"`
	Labels          map[string]interface{} `json:"labels,omitempty"`
	Tags            []string               `json:"tags,omitempty"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

// JobFilter represents filters for listing jobs
type JobFilter struct {
	UserID        *uuid.UUID
	Status        *string
	Framework     *string
	CloudProvider *string
	SubmittedFrom *time.Time
	SubmittedTo   *time.Time
	Limit         int
	Offset        int
}

// CreateJob creates a new job in the database
func (r *JobRepository) CreateJob(ctx context.Context, job *Job) error {
	query := `
		INSERT INTO jobs (
			id, user_id, name, display_name, status, framework, workload_type,
			script_path, script_hash, command, cpu_count, memory_gb, gpu_count,
			gpu_type, node_count, cloud_provider, region, instance_type,
			spot_instance, queue_name, priority, estimated_cost_usd, labels, tags
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15,
			$16, $17, $18, $19, $20, $21, $22, $23, $24
		)
		RETURNING id, job_number, submitted_at, created_at, updated_at
	`

	err := r.client.QueryRow(ctx, query,
		job.ID, job.UserID, job.Name, job.DisplayName, job.Status,
		job.Framework, job.WorkloadType, job.ScriptPath, job.ScriptHash,
		job.Command, job.CPUCount, job.MemoryGB, job.GPUCount, job.GPUType,
		job.NodeCount, job.CloudProvider, job.Region, job.InstanceType,
		job.SpotInstance, job.QueueName, job.Priority, job.EstimatedCost,
		job.Labels, job.Tags,
	).Scan(&job.ID, &job.JobNumber, &job.SubmittedAt, &job.CreatedAt, &job.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create job: %w", err)
	}

	return nil
}

// GetJob retrieves a job by ID
func (r *JobRepository) GetJob(ctx context.Context, id uuid.UUID) (*Job, error) {
	query := `
		SELECT
			id, user_id, name, display_name, job_number, status, exit_code,
			error_message, framework, workload_type, script_path, script_hash,
			command, cpu_count, memory_gb, gpu_count, gpu_type, node_count,
			cloud_provider, region, instance_type, spot_instance, queue_name,
			priority, submitted_at, started_at, completed_at, duration_seconds,
			estimated_cost_usd, actual_cost_usd, savings_percent, namespace,
			k8s_resource_type, k8s_resource_name, cluster_name, labels, tags,
			created_at, updated_at
		FROM jobs
		WHERE id = $1
	`

	job := &Job{}
	err := r.client.QueryRow(ctx, query, id).Scan(
		&job.ID, &job.UserID, &job.Name, &job.DisplayName, &job.JobNumber,
		&job.Status, &job.ExitCode, &job.ErrorMessage, &job.Framework,
		&job.WorkloadType, &job.ScriptPath, &job.ScriptHash, &job.Command,
		&job.CPUCount, &job.MemoryGB, &job.GPUCount, &job.GPUType,
		&job.NodeCount, &job.CloudProvider, &job.Region, &job.InstanceType,
		&job.SpotInstance, &job.QueueName, &job.Priority, &job.SubmittedAt,
		&job.StartedAt, &job.CompletedAt, &job.DurationSeconds,
		&job.EstimatedCost, &job.ActualCost, &job.SavingsPercent,
		&job.Namespace, &job.K8sResourceType, &job.K8sResourceName,
		&job.ClusterName, &job.Labels, &job.Tags, &job.CreatedAt, &job.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("job not found: %s", id)
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	return job, nil
}

// GetJobByNumber retrieves a job by job number
func (r *JobRepository) GetJobByNumber(ctx context.Context, jobNumber int64) (*Job, error) {
	query := `
		SELECT
			id, user_id, name, display_name, job_number, status, exit_code,
			error_message, framework, workload_type, cpu_count, memory_gb,
			gpu_count, gpu_type, cloud_provider, region, submitted_at,
			started_at, completed_at, duration_seconds, actual_cost_usd,
			savings_percent, created_at, updated_at
		FROM jobs
		WHERE job_number = $1
	`

	job := &Job{}
	err := r.client.QueryRow(ctx, query, jobNumber).Scan(
		&job.ID, &job.UserID, &job.Name, &job.DisplayName, &job.JobNumber,
		&job.Status, &job.ExitCode, &job.ErrorMessage, &job.Framework,
		&job.WorkloadType, &job.CPUCount, &job.MemoryGB, &job.GPUCount,
		&job.GPUType, &job.CloudProvider, &job.Region, &job.SubmittedAt,
		&job.StartedAt, &job.CompletedAt, &job.DurationSeconds,
		&job.ActualCost, &job.SavingsPercent, &job.CreatedAt, &job.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("job not found: %d", jobNumber)
		}
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	return job, nil
}

// ListJobs lists jobs with filters and pagination
func (r *JobRepository) ListJobs(ctx context.Context, filter *JobFilter) ([]*Job, error) {
	query := `
		SELECT
			id, user_id, name, status, framework, gpu_count, gpu_type,
			cloud_provider, region, submitted_at, started_at, completed_at,
			duration_seconds, actual_cost_usd, savings_percent
		FROM jobs
		WHERE
			($1::UUID IS NULL OR user_id = $1)
			AND ($2::VARCHAR IS NULL OR status = $2)
			AND ($3::VARCHAR IS NULL OR framework = $3)
			AND ($4::VARCHAR IS NULL OR cloud_provider = $4)
			AND ($5::TIMESTAMPTZ IS NULL OR submitted_at >= $5)
			AND ($6::TIMESTAMPTZ IS NULL OR submitted_at <= $6)
		ORDER BY submitted_at DESC
		LIMIT $7 OFFSET $8
	`

	limit := filter.Limit
	if limit == 0 {
		limit = 50 // default limit
	}

	rows, err := r.client.Query(ctx, query,
		filter.UserID, filter.Status, filter.Framework, filter.CloudProvider,
		filter.SubmittedFrom, filter.SubmittedTo, limit, filter.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer rows.Close()

	jobs := []*Job{}
	for rows.Next() {
		job := &Job{}
		err := rows.Scan(
			&job.ID, &job.UserID, &job.Name, &job.Status, &job.Framework,
			&job.GPUCount, &job.GPUType, &job.CloudProvider, &job.Region,
			&job.SubmittedAt, &job.StartedAt, &job.CompletedAt,
			&job.DurationSeconds, &job.ActualCost, &job.SavingsPercent,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// UpdateJobStatus updates the status of a job
func (r *JobRepository) UpdateJobStatus(ctx context.Context, id uuid.UUID, status string) error {
	query := `
		UPDATE jobs
		SET status = $2, updated_at = NOW()
		WHERE id = $1
	`

	tag, err := r.client.Exec(ctx, query, id, status)
	if err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found: %s", id)
	}

	return nil
}

// UpdateJobStarted marks a job as started
func (r *JobRepository) UpdateJobStarted(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE jobs
		SET
			status = 'running',
			started_at = NOW(),
			queue_time_seconds = EXTRACT(EPOCH FROM (NOW() - submitted_at)),
			updated_at = NOW()
		WHERE id = $1
	`

	tag, err := r.client.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to update job started: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found: %s", id)
	}

	return nil
}

// UpdateJobCompleted marks a job as completed
func (r *JobRepository) UpdateJobCompleted(ctx context.Context, id uuid.UUID, exitCode int, actualCost float64) error {
	query := `
		UPDATE jobs
		SET
			status = CASE WHEN $2 = 0 THEN 'completed' ELSE 'failed' END,
			exit_code = $2,
			completed_at = NOW(),
			duration_seconds = EXTRACT(EPOCH FROM (NOW() - started_at)),
			actual_cost_usd = $3,
			updated_at = NOW()
		WHERE id = $1
	`

	tag, err := r.client.Exec(ctx, query, id, exitCode, actualCost)
	if err != nil {
		return fmt.Errorf("failed to update job completed: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found: %s", id)
	}

	return nil
}

// UpdateJobError updates the error message for a job
func (r *JobRepository) UpdateJobError(ctx context.Context, id uuid.UUID, errorMsg string) error {
	query := `
		UPDATE jobs
		SET error_message = $2, updated_at = NOW()
		WHERE id = $1
	`

	tag, err := r.client.Exec(ctx, query, id, errorMsg)
	if err != nil {
		return fmt.Errorf("failed to update job error: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found: %s", id)
	}

	return nil
}

// GetActiveJobs returns all jobs that are currently queued or running
func (r *JobRepository) GetActiveJobs(ctx context.Context) ([]*Job, error) {
	query := `
		SELECT
			id, user_id, name, status, gpu_count, gpu_type, submitted_at,
			started_at, priority, queue_name
		FROM jobs
		WHERE status IN ('queued', 'running')
		ORDER BY submitted_at ASC
	`

	rows, err := r.client.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get active jobs: %w", err)
	}
	defer rows.Close()

	jobs := []*Job{}
	for rows.Next() {
		job := &Job{}
		err := rows.Scan(
			&job.ID, &job.UserID, &job.Name, &job.Status, &job.GPUCount,
			&job.GPUType, &job.SubmittedAt, &job.StartedAt, &job.Priority,
			&job.QueueName,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}
		jobs = append(jobs, job)
	}

	return jobs, nil
}

// CancelJob cancels a job
func (r *JobRepository) CancelJob(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE jobs
		SET
			status = 'cancelled',
			completed_at = NOW(),
			duration_seconds = CASE
				WHEN started_at IS NOT NULL THEN EXTRACT(EPOCH FROM (NOW() - started_at))
				ELSE NULL
			END,
			updated_at = NOW()
		WHERE id = $1 AND status IN ('submitted', 'queued', 'running')
	`

	tag, err := r.client.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to cancel job: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found or already completed: %s", id)
	}

	return nil
}

// DeleteJob deletes a job (soft delete - use with caution)
func (r *JobRepository) DeleteJob(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM jobs WHERE id = $1`

	tag, err := r.client.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete job: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found: %s", id)
	}

	return nil
}

// CountJobs counts jobs matching a filter
func (r *JobRepository) CountJobs(ctx context.Context, filter *JobFilter) (int64, error) {
	query := `
		SELECT COUNT(*)
		FROM jobs
		WHERE
			($1::UUID IS NULL OR user_id = $1)
			AND ($2::VARCHAR IS NULL OR status = $2)
			AND ($3::VARCHAR IS NULL OR framework = $3)
	`

	var count int64
	err := r.client.QueryRow(ctx, query,
		filter.UserID, filter.Status, filter.Framework,
	).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf("failed to count jobs: %w", err)
	}

	return count, nil
}

// GetRunningJobs gets all jobs with status "running" or "queued"
// These are the jobs that need status monitoring
func (r *JobRepository) GetRunningJobs(ctx context.Context) ([]*Job, error) {
	query := `
		SELECT
			id, user_id, name, display_name, job_number, status, exit_code,
			error_message, framework, workload_type, script_path, script_hash,
			command, cpu_count, memory_gb, gpu_count, gpu_type, node_count,
			cloud_provider, region, instance_type, spot_instance, queue_name,
			priority, submitted_at, started_at, completed_at, duration_seconds,
			estimated_cost_usd, actual_cost_usd, savings_percent, namespace,
			k8s_resource_type, k8s_resource_name, cluster_name, labels, tags,
			created_at, updated_at
		FROM jobs
		WHERE status IN ('running', 'queued')
		ORDER BY submitted_at ASC
	`

	rows, err := r.client.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get running jobs: %w", err)
	}
	defer rows.Close()

	jobs := []*Job{}
	for rows.Next() {
		job := &Job{}
		err := rows.Scan(
			&job.ID, &job.UserID, &job.Name, &job.DisplayName, &job.JobNumber,
			&job.Status, &job.ExitCode, &job.ErrorMessage, &job.Framework,
			&job.WorkloadType, &job.ScriptPath, &job.ScriptHash, &job.Command,
			&job.CPUCount, &job.MemoryGB, &job.GPUCount, &job.GPUType,
			&job.NodeCount, &job.CloudProvider, &job.Region, &job.InstanceType,
			&job.SpotInstance, &job.QueueName, &job.Priority, &job.SubmittedAt,
			&job.StartedAt, &job.CompletedAt, &job.DurationSeconds,
			&job.EstimatedCost, &job.ActualCost, &job.SavingsPercent,
			&job.Namespace, &job.K8sResourceType, &job.K8sResourceName,
			&job.ClusterName, &job.Labels, &job.Tags, &job.CreatedAt, &job.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job: %w", err)
		}
		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating jobs: %w", err)
	}

	return jobs, nil
}

// GetPendingJobs retrieves jobs with status 'pending' or 'submitted'
// These are jobs that need to be processed by the orchestration controller
func (r *JobRepository) GetPendingJobs(ctx context.Context, limit int) ([]*Job, error) {
	if limit <= 0 {
		limit = 10 // default limit
	}

	query := `
		SELECT
			id, user_id, name, display_name, job_number, status, exit_code,
			error_message, framework, workload_type, script_path, script_hash,
			command, cpu_count, memory_gb, gpu_count, gpu_type, node_count,
			cloud_provider, region, instance_type, spot_instance, queue_name,
			priority, submitted_at, started_at, completed_at, duration_seconds,
			estimated_cost_usd, actual_cost_usd, savings_percent, namespace,
			k8s_resource_type, k8s_resource_name, cluster_name, labels, tags,
			created_at, updated_at
		FROM jobs
		WHERE status IN ('pending', 'submitted', 'queued')
		ORDER BY priority DESC, submitted_at ASC
		LIMIT $1
	`

	rows, err := r.client.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending jobs: %w", err)
	}
	defer rows.Close()

	jobs := []*Job{}
	for rows.Next() {
		job := &Job{}
		err := rows.Scan(
			&job.ID, &job.UserID, &job.Name, &job.DisplayName, &job.JobNumber,
			&job.Status, &job.ExitCode, &job.ErrorMessage, &job.Framework,
			&job.WorkloadType, &job.ScriptPath, &job.ScriptHash, &job.Command,
			&job.CPUCount, &job.MemoryGB, &job.GPUCount, &job.GPUType,
			&job.NodeCount, &job.CloudProvider, &job.Region, &job.InstanceType,
			&job.SpotInstance, &job.QueueName, &job.Priority, &job.SubmittedAt,
			&job.StartedAt, &job.CompletedAt, &job.DurationSeconds,
			&job.EstimatedCost, &job.ActualCost, &job.SavingsPercent,
			&job.Namespace, &job.K8sResourceType, &job.K8sResourceName,
			&job.ClusterName, &job.Labels, &job.Tags, &job.CreatedAt, &job.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan job row: %w", err)
		}
		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating job rows: %w", err)
	}

	return jobs, nil
}

// UpdateJob updates a job record in the database
// This is a full update operation - use specific update methods for partial updates
func (r *JobRepository) UpdateJob(ctx context.Context, job *Job) error {
	query := `
		UPDATE jobs
		SET
			status = $2,
			exit_code = $3,
			error_message = $4,
			framework = $5,
			workload_type = $6,
			cloud_provider = $7,
			region = $8,
			instance_type = $9,
			namespace = $10,
			k8s_resource_type = $11,
			k8s_resource_name = $12,
			cluster_name = $13,
			started_at = $14,
			completed_at = $15,
			duration_seconds = $16,
			actual_cost_usd = $17,
			updated_at = NOW()
		WHERE id = $1
	`

	tag, err := r.client.Exec(ctx, query,
		job.ID, job.Status, job.ExitCode, job.ErrorMessage,
		job.Framework, job.WorkloadType, job.CloudProvider,
		job.Region, job.InstanceType, job.Namespace,
		job.K8sResourceType, job.K8sResourceName, job.ClusterName,
		job.StartedAt, job.CompletedAt, job.DurationSeconds,
		job.ActualCost,
	)

	if err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("job not found: %s", job.ID)
	}

	return nil
}
