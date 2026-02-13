// QuantumHPC - Cost Tracking Engine
// Real-time job cost tracking with cloud pricing integration
package billing

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

// CloudProvider represents a cloud provider
type CloudProvider string

const (
	CloudAWS   CloudProvider = "aws"
	CloudGCP   CloudProvider = "gcp"
	CloudAzure CloudProvider = "azure"

	// Aliases for compatibility
	ProviderAWS   = CloudAWS
	ProviderGCP   = CloudGCP
	ProviderAzure = CloudAzure
)

// Framework represents a workload framework
type Framework string

const (
	FrameworkPyTorch    Framework = "pytorch"
	FrameworkTensorFlow Framework = "tensorflow"
	FrameworkRay        Framework = "ray"
	FrameworkMPI        Framework = "mpi"
	FrameworkSpark      Framework = "spark"
	FrameworkDask       Framework = "dask"
	FrameworkJAX        Framework = "jax"
	FrameworkVLLM       Framework = "vllm"
	FrameworkGeneric    Framework = "generic"
)

// JobResources represents resources requested by a job
type JobResources struct {
	CPUCores        int
	MemoryGB        int
	GPUCount        int
	GPUType         string
	StorageGB       int
	NetworkGbps     int
	Replicas        int
	InferentiaCount int
	TPUCount        int
	AcceleratorType string
	InstanceType    string
}

// JobCost tracks the cost of a single job
type JobCost struct {
	JobID        string
	CustomerID   string
	Cloud        CloudProvider
	Framework    Framework
	Resources    JobResources
	StartTime    time.Time
	EndTime      *time.Time

	// Actual costs from cloud provider
	ComputeCostActual  float64
	StorageCostActual  float64
	NetworkCostActual  float64
	TotalCostActual    float64

	// Billed costs (with margin)
	Margin            float64  // e.g., 1.5 = 50% margin
	TotalCostBilled   float64

	// Metadata
	ClusterName string
	Namespace   string
	JobType     string  // PyTorchJob, RayJob, etc.
}

// CostTracker manages job cost tracking
type CostTracker struct {
	db              *sql.DB
	pricingProvider PricingProvider
}

// PricingProvider interface for cloud pricing APIs
type PricingProvider interface {
	GetComputePrice(ctx context.Context, cloud CloudProvider, instanceType string, region string) (float64, error)
	GetStoragePrice(ctx context.Context, cloud CloudProvider, storageType string, region string) (float64, error)
	GetNetworkPrice(ctx context.Context, cloud CloudProvider, region string) (float64, error)
}

// NewCostTracker creates a new cost tracker
func NewCostTracker(dbConnString string, pricing PricingProvider) (*CostTracker, error) {
	db, err := sql.Open("postgres", dbConnString)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	tracker := &CostTracker{
		db:              db,
		pricingProvider: pricing,
	}

	// Initialize database schema
	if err := tracker.initSchema(); err != nil {
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return tracker, nil
}

// initSchema creates database tables
func (t *CostTracker) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS job_costs (
		id SERIAL PRIMARY KEY,
		job_id VARCHAR(255) UNIQUE NOT NULL,
		customer_id VARCHAR(255) NOT NULL,
		cloud VARCHAR(50) NOT NULL,
		framework VARCHAR(50) NOT NULL,
		cluster_name VARCHAR(255) NOT NULL,
		namespace VARCHAR(255) NOT NULL,
		job_type VARCHAR(100) NOT NULL,

		cpu_cores INT,
		memory_gb INT,
		gpu_count INT,
		gpu_type VARCHAR(100),
		storage_gb INT,
		network_gbps INT,

		start_time TIMESTAMP NOT NULL,
		end_time TIMESTAMP,

		compute_cost_actual DECIMAL(12, 4) DEFAULT 0,
		storage_cost_actual DECIMAL(12, 4) DEFAULT 0,
		network_cost_actual DECIMAL(12, 4) DEFAULT 0,
		total_cost_actual DECIMAL(12, 4) DEFAULT 0,

		margin DECIMAL(5, 2) DEFAULT 1.5,
		total_cost_billed DECIMAL(12, 4) DEFAULT 0,

		created_at TIMESTAMP DEFAULT NOW(),
		updated_at TIMESTAMP DEFAULT NOW()
	);

	CREATE INDEX IF NOT EXISTS idx_job_costs_customer ON job_costs(customer_id);
	CREATE INDEX IF NOT EXISTS idx_job_costs_cloud ON job_costs(cloud);
	CREATE INDEX IF NOT EXISTS idx_job_costs_start_time ON job_costs(start_time);
	CREATE INDEX IF NOT EXISTS idx_job_costs_end_time ON job_costs(end_time);
	`

	_, err := t.db.Exec(schema)
	return err
}

// StartTracking begins tracking a new job
func (t *CostTracker) StartTracking(ctx context.Context, job *JobCost) error {
	query := `
		INSERT INTO job_costs (
			job_id, customer_id, cloud, framework, cluster_name, namespace, job_type,
			cpu_cores, memory_gb, gpu_count, gpu_type, storage_gb, network_gbps,
			start_time, margin
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`

	_, err := t.db.ExecContext(ctx, query,
		job.JobID, job.CustomerID, job.Cloud, job.Framework, job.ClusterName, job.Namespace, job.JobType,
		job.Resources.CPUCores, job.Resources.MemoryGB, job.Resources.GPUCount, job.Resources.GPUType,
		job.Resources.StorageGB, job.Resources.NetworkGbps, job.StartTime, job.Margin,
	)

	return err
}

// UpdateCost updates the cost of a running job
func (t *CostTracker) UpdateCost(ctx context.Context, jobID string) error {
	// Get job from database
	job, err := t.GetJobCost(ctx, jobID)
	if err != nil {
		return fmt.Errorf("failed to get job: %w", err)
	}

	// Calculate duration
	var duration time.Duration
	if job.EndTime != nil {
		duration = job.EndTime.Sub(job.StartTime)
	} else {
		duration = time.Since(job.StartTime)
	}
	hours := duration.Hours()

	// Get pricing from cloud provider
	// NOTE: The PricingProvider interface is designed to abstract cloud pricing APIs
	// Current implementation uses a stub pricing provider that returns static rates
	//
	// Production implementation should use one of these approaches:
	//
	// 1. AWS Pricing API Integration:
	//    - Use AWS Price List Query API (bulk API)
	//    - Or use AWS Pricing Client library
	//    - Cache pricing data locally (prices don't change frequently)
	//    - Example: https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/using-pricing.html
	//
	// 2. GCP Cloud Billing API:
	//    - Use Cloud Billing Catalog API
	//    - Requires Service Account with billing.viewer role
	//    - Example: https://cloud.google.com/billing/docs/reference/rest/v1
	//
	// 3. Azure Rate Card API:
	//    - Use Azure Rate Card API via Azure SDK
	//    - Requires EA (Enterprise Agreement) enrollment
	//    - Example: https://docs.microsoft.com/en-us/rest/api/billing/enterprise/billing-enterprise-api
	//
	// 4. Oracle Cloud Pricing:
	//    - Use OCI Pricing API (if available)
	//    - Or parse published pricing pages
	//
	// 5. Third-party pricing databases:
	//    - Infracost (https://www.infracost.io/)
	//    - CloudQuery (https://cloudquery.io/)
	//    - Custom pricing database updated periodically
	//
	// Current implementation:
	// - Uses PricingProvider interface for extensibility
	// - Default implementation returns static pricing data
	// - Region selection is hardcoded (should come from job metadata)
	// - Spot vs on-demand pricing not differentiated

	instanceType := t.getInstanceType(job.Resources)
	computeRatePerHour, err := t.pricingProvider.GetComputePrice(ctx, job.Cloud, instanceType, "us-east-1")
	if err != nil {
		return fmt.Errorf("failed to get compute price: %w", err)
	}

	// Calculate costs
	job.ComputeCostActual = computeRatePerHour * hours
	job.StorageCostActual = float64(job.Resources.StorageGB) * 0.023 / 730 * hours  // S3 pricing estimate

	// NOTE: Network cost tracking requires integration with cloud monitoring APIs
	// This is deferred because:
	// 1. Network costs are typically small compared to compute for HPC workloads
	// 2. Requires CloudWatch (AWS) / Stackdriver (GCP) / Monitor (Azure) integration
	// 3. Network pricing is complex (data transfer in/out, inter-zone, inter-region, internet)
	// 4. Most HPC jobs don't have significant network egress costs
	//
	// Implementation approach when needed:
	//
	// 1. AWS CloudWatch Metrics:
	//    - Metric: "NetworkOut" for pod/node
	//    - Use cloudwatch.GetMetricStatistics API
	//    - Apply AWS data transfer pricing tiers
	//
	// 2. GCP Stackdriver:
	//    - Metric: "compute.googleapis.com/instance/network/sent_bytes_count"
	//    - Use Cloud Monitoring API
	//    - Apply GCP network pricing (free egress up to 100GB/month)
	//
	// 3. Azure Monitor:
	//    - Metric: "Network Out Total"
	//    - Use Azure Monitor REST API
	//    - Apply Azure data transfer pricing
	//
	// Current approximation:
	// - Network costs set to $0 (acceptable for most HPC workloads)
	// - Can be estimated based on job type (data-intensive jobs)
	// - Or use flat rate per GB transferred if needed
	//
	// Future enhancement:
	// - Add network tracking option for data-intensive jobs (e.g., data processing pipelines)
	// - Integrate with cloud cost APIs for accurate network billing
	job.NetworkCostActual = 0

	job.TotalCostActual = job.ComputeCostActual + job.StorageCostActual + job.NetworkCostActual
	job.TotalCostBilled = job.TotalCostActual * job.Margin

	// Update database
	query := `
		UPDATE job_costs SET
			compute_cost_actual = $1,
			storage_cost_actual = $2,
			network_cost_actual = $3,
			total_cost_actual = $4,
			total_cost_billed = $5,
			updated_at = NOW()
		WHERE job_id = $6
	`

	_, err = t.db.ExecContext(ctx, query,
		job.ComputeCostActual, job.StorageCostActual, job.NetworkCostActual,
		job.TotalCostActual, job.TotalCostBilled, jobID,
	)

	return err
}

// StopTracking marks a job as completed and calculates final cost
func (t *CostTracker) StopTracking(ctx context.Context, jobID string, endTime time.Time) error {
	query := `
		UPDATE job_costs SET
			end_time = $1,
			updated_at = NOW()
		WHERE job_id = $2
	`

	_, err := t.db.ExecContext(ctx, query, endTime, jobID)
	if err != nil {
		return err
	}

	// Update final cost
	return t.UpdateCost(ctx, jobID)
}

// GetJobCost retrieves cost information for a job
func (t *CostTracker) GetJobCost(ctx context.Context, jobID string) (*JobCost, error) {
	query := `
		SELECT job_id, customer_id, cloud, framework, cluster_name, namespace, job_type,
			   cpu_cores, memory_gb, gpu_count, gpu_type, storage_gb, network_gbps,
			   start_time, end_time,
			   compute_cost_actual, storage_cost_actual, network_cost_actual, total_cost_actual,
			   margin, total_cost_billed
		FROM job_costs
		WHERE job_id = $1
	`

	job := &JobCost{}
	err := t.db.QueryRowContext(ctx, query, jobID).Scan(
		&job.JobID, &job.CustomerID, &job.Cloud, &job.Framework, &job.ClusterName, &job.Namespace, &job.JobType,
		&job.Resources.CPUCores, &job.Resources.MemoryGB, &job.Resources.GPUCount, &job.Resources.GPUType,
		&job.Resources.StorageGB, &job.Resources.NetworkGbps,
		&job.StartTime, &job.EndTime,
		&job.ComputeCostActual, &job.StorageCostActual, &job.NetworkCostActual, &job.TotalCostActual,
		&job.Margin, &job.TotalCostBilled,
	)

	if err != nil {
		return nil, err
	}

	return job, nil
}

// GetCustomerCosts retrieves total costs for a customer
func (t *CostTracker) GetCustomerCosts(ctx context.Context, customerID string, from, to time.Time) (float64, error) {
	query := `
		SELECT COALESCE(SUM(total_cost_billed), 0)
		FROM job_costs
		WHERE customer_id = $1 AND start_time >= $2 AND start_time <= $3
	`

	var totalCost float64
	err := t.db.QueryRowContext(ctx, query, customerID, from, to).Scan(&totalCost)
	return totalCost, err
}

// getInstanceType maps resources to cloud instance type
func (t *CostTracker) getInstanceType(resources JobResources) string {
	if resources.GPUCount > 0 {
		// GPU instances
		switch resources.GPUType {
		case "a100":
			if resources.GPUCount == 8 {
				return "p4d.24xlarge"  // AWS
			}
		case "h100":
			if resources.GPUCount == 8 {
				return "p5.48xlarge"  // AWS
			}
		}
	}

	// CPU instances
	if resources.CPUCores <= 8 {
		return "m5.2xlarge"
	} else if resources.CPUCores <= 16 {
		return "m5.4xlarge"
	} else {
		return "m5.8xlarge"
	}
}

// Close closes the database connection
func (t *CostTracker) Close() error {
	return t.db.Close()
}
