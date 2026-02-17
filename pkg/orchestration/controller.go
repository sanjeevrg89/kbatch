// Package orchestration provides the controller that orchestrates job submission flow
package orchestration

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/parser"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/lifeiscrazy/quantumhpc/pkg/translate"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
)

// JobRepository interface for database operations
type JobRepository interface {
	GetPendingJobs(ctx context.Context, limit int) ([]*db.Job, error)
	GetJob(ctx context.Context, id uuid.UUID) (*db.Job, error)
	UpdateJob(ctx context.Context, job *db.Job) error
	UpdateJobStatus(ctx context.Context, id uuid.UUID, status string) error
}

// CoreWeaveClient interface for CoreWeave operations
type CoreWeaveClient interface {
	DeployJob(ctx context.Context, resource interface{}) error
	GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error)
}

// Controller is the main orchestration controller that watches for pending jobs
// and deploys them to CoreWeave
type Controller struct {
	db              JobRepository
	coreweaveClient CoreWeaveClient
	pollInterval    time.Duration
	maxRetries      int
}

// Config holds configuration for the controller
type Config struct {
	PollInterval time.Duration
	MaxRetries   int
}

// DefaultConfig returns default controller configuration
func DefaultConfig() *Config {
	return &Config{
		PollInterval: 5 * time.Second,
		MaxRetries:   3,
	}
}

// NewController creates a new orchestration controller
func NewController(dbRepo JobRepository, cwClient CoreWeaveClient, cfg *Config) *Controller {
	if cfg == nil {
		cfg = DefaultConfig()
	}

	return &Controller{
		db:              dbRepo,
		coreweaveClient: cwClient,
		pollInterval:    cfg.PollInterval,
		maxRetries:      cfg.MaxRetries,
	}
}

// Start runs the main control loop
func (c *Controller) Start(ctx context.Context) error {
	klog.Info("Starting orchestration controller")

	ticker := time.NewTicker(c.pollInterval)
	defer ticker.Stop()

	// Initial reconciliation
	if err := c.reconcile(ctx); err != nil {
		klog.Errorf("Initial reconciliation error: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			klog.Info("Shutting down orchestration controller")
			return ctx.Err()
		case <-ticker.C:
			if err := c.reconcile(ctx); err != nil {
				klog.Errorf("Reconciliation error: %v", err)
			}
		}
	}
}

// reconcile processes pending jobs from the database
func (c *Controller) reconcile(ctx context.Context) error {
	// Get pending jobs from database (batch of 10)
	jobs, err := c.db.GetPendingJobs(ctx, 10)
	if err != nil {
		return fmt.Errorf("failed to get pending jobs: %w", err)
	}

	if len(jobs) == 0 {
		return nil
	}

	klog.Infof("Processing %d pending jobs", len(jobs))

	// Process each job
	for _, job := range jobs {
		if err := c.processJob(ctx, job); err != nil {
			klog.Errorf("Failed to process job %s: %v", job.ID, err)
			// Mark job as failed
			if updateErr := c.markJobFailed(ctx, job.ID, err); updateErr != nil {
				klog.Errorf("Failed to mark job %s as failed: %v", job.ID, updateErr)
			}
		}
	}

	return nil
}

// processJob handles a single job through the entire pipeline
func (c *Controller) processJob(ctx context.Context, job *db.Job) error {
	klog.Infof("Processing job %s (name: %s)", job.ID, job.Name)

	// Step 1: Parse the job script to get JobSpec
	jobSpec, workloadType, err := c.parseJobScript(job)
	if err != nil {
		return fmt.Errorf("failed to parse job script: %w", err)
	}

	klog.Infof("Job %s parsed as %s workload", job.ID, workloadType)

	// Step 2: Translate JobSpec to Kubernetes CRD
	k8sResource, err := c.translateJob(jobSpec, workloadType)
	if err != nil {
		return fmt.Errorf("failed to translate job: %w", err)
	}

	klog.Infof("Job %s translated to %s", job.ID, getResourceType(k8sResource))

	// Step 3: Deploy to CoreWeave
	if err := c.deployJob(ctx, job, k8sResource); err != nil {
		return fmt.Errorf("failed to deploy job: %w", err)
	}

	klog.Infof("Job %s deployed successfully to CoreWeave", job.ID)

	// Step 4: Update job status in database
	if err := c.updateJobRunning(ctx, job, workloadType); err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}

	klog.Infof("Job %s status updated to running", job.ID)

	return nil
}

// parseJobScript parses the job script and returns JobSpec and WorkloadType
func (c *Controller) parseJobScript(job *db.Job) (*slurm.JobSpec, slurm.WorkloadType, error) {
	// If script path is provided, use universal parser
	if job.ScriptPath.Valid && job.ScriptPath.String != "" {
		universalParser := parser.NewUniversalParser()
		result, err := universalParser.Parse(job.ScriptPath.String)
		if err != nil {
			return nil, slurm.WorkloadTypeUnknown, fmt.Errorf("failed to parse script: %w", err)
		}
		return result.Spec, result.WorkloadType, nil
	}

	// Otherwise, construct JobSpec from job metadata
	jobSpec := &slurm.JobSpec{
		Name:        job.Name,
		Nodes:       job.NodeCount,
		GPUsPerNode: job.GPUCount / max(job.NodeCount, 1),
		CPUsPerTask: int(job.CPUCount.Int32),
		Memory:      fmt.Sprintf("%dG", job.MemoryGB.Int32),
		Partition:   job.QueueName.String,
		// NOTE: Account field is used for quota tracking and chargeback in HPC systems
		// This is deferred because:
		// 1. Requires user/account management system integration
		// 2. Jobs table doesn't currently have an account_id field
		// 3. Account-based quotas need to be enforced at scheduling time
		// 4. Most cloud-native HPC systems don't use traditional Slurm accounts
		//
		// Implementation approach when needed:
		// - Add account_id foreign key to jobs table
		// - Link to user management system (LDAP, OAuth, etc.)
		// - Enforce account quotas via Kueue ResourceFlavor
		// - Track usage per account for billing/reporting
		//
		// Current behavior:
		// - Account is left empty (default account)
		// - Jobs are not restricted by account quotas
		// - All jobs are treated equally for scheduling
		// - Cost tracking is done via customer_id instead
		Account: "",
	}

	// Determine workload type from job metadata
	workloadType := slurm.WorkloadTypeGenericBatch
	if job.WorkloadType.Valid && job.WorkloadType.String != "" {
		workloadType = parseWorkloadType(job.WorkloadType.String)
	}

	return jobSpec, workloadType, nil
}

// translateJob converts JobSpec to Kubernetes CRD
func (c *Controller) translateJob(spec *slurm.JobSpec, workloadType slurm.WorkloadType) (runtime.Object, error) {
	// Use existing translation code from pkg/translate
	resource, err := translate.TranslateJob(spec, workloadType)
	if err != nil {
		return nil, fmt.Errorf("translation failed: %w", err)
	}

	return resource, nil
}

// deployJob deploys the Kubernetes resource to CoreWeave
func (c *Controller) deployJob(ctx context.Context, job *db.Job, resource runtime.Object) error {
	// Convert runtime.Object to unstructured.Unstructured
	unstructuredObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(resource)
	if err != nil {
		return fmt.Errorf("failed to convert to unstructured: %w", err)
	}

	unstructuredResource := &unstructured.Unstructured{Object: unstructuredObj}

	// Deploy to CoreWeave using the client
	if err := c.coreweaveClient.DeployJob(ctx, unstructuredResource); err != nil {
		return fmt.Errorf("failed to deploy to CoreWeave: %w", err)
	}

	return nil
}

// updateJobRunning updates the job status to running in the database
func (c *Controller) updateJobRunning(ctx context.Context, job *db.Job, workloadType slurm.WorkloadType) error {
	// Update job with running status and cloud provider info
	job.Status = "running"
	job.CloudProvider.String = "coreweave"
	job.CloudProvider.Valid = true
	job.WorkloadType.String = workloadType.String()
	job.WorkloadType.Valid = true

	// Update the job in database
	if err := c.db.UpdateJob(ctx, job); err != nil {
		return fmt.Errorf("failed to update job in database: %w", err)
	}

	return nil
}

// markJobFailed marks a job as failed in the database
func (c *Controller) markJobFailed(ctx context.Context, jobID uuid.UUID, jobErr error) error {
	job, err := c.db.GetJob(ctx, jobID)
	if err != nil {
		return fmt.Errorf("failed to get job: %w", err)
	}

	job.Status = "failed"
	job.ErrorMessage.String = jobErr.Error()
	job.ErrorMessage.Valid = true

	if err := c.db.UpdateJob(ctx, job); err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}

	return nil
}

// Helper functions

// parseWorkloadType converts string to WorkloadType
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
	default:
		return slurm.WorkloadTypeGenericBatch
	}
}

// getResourceType returns the type of Kubernetes resource
func getResourceType(obj runtime.Object) string {
	if obj == nil {
		return "Unknown"
	}

	unstructuredObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return "Unknown"
	}

	u := &unstructured.Unstructured{Object: unstructuredObj}
	return u.GetKind()
}

// max returns the maximum of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
