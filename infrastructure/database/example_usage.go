// Example usage of the Quantum HPC database layer
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
)

func main() {
	ctx := context.Background()

	// ========================================================================
	// 1. CONNECT TO DATABASE
	// ========================================================================

	fmt.Println("=== Connecting to Database ===")

	cfg := db.DefaultConfig()
	cfg.Host = "localhost"
	cfg.Database = "quantum"
	cfg.User = "quantum"
	cfg.Password = "quantum"

	client, err := db.NewClient(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer client.Close()

	fmt.Println("✓ Connected to database")

	// Health check
	if err := client.HealthCheck(ctx); err != nil {
		log.Fatalf("Database health check failed: %v", err)
	}

	fmt.Println("✓ Database is healthy")

	// ========================================================================
	// 2. CREATE REPOSITORIES
	// ========================================================================

	jobRepo := db.NewJobRepository(client)
	eventRepo := db.NewEventRepository(client)
	metricsRepo := db.NewMetricsRepository(client)
	userRepo := db.NewUserRepository(client)

	// ========================================================================
	// 3. CREATE USER
	// ========================================================================

	fmt.Println("\n=== Creating User ===")

	user := &db.User{
		Email:             "demo@quantumhpc.io",
		Name:              "Demo User",
		Organization:      "Quantum HPC",
		PasswordHash:      "hashed_password_here",
		MaxConcurrentJobs: 100,
		MaxGPUs:           1000,
		Status:            "active",
		Tier:              "pro",
	}

	if err := userRepo.CreateUser(ctx, user); err != nil {
		log.Printf("Warning: Could not create user (may already exist): %v", err)
		// Try to get existing user
		user, err = userRepo.GetUserByEmail(ctx, "demo@quantumhpc.io")
		if err != nil {
			log.Fatalf("Failed to get user: %v", err)
		}
	}

	fmt.Printf("✓ User created/retrieved: %s (ID: %s)\n", user.Email, user.ID)

	// ========================================================================
	// 4. CREATE JOB
	// ========================================================================

	fmt.Println("\n=== Creating Job ===")

	job := &db.Job{
		ID:            uuid.New(),
		UserID:        user.ID,
		Name:          "pytorch-distributed-training",
		DisplayName:   sql.NullString{String: "PyTorch Distributed Training", Valid: true},
		Status:        "submitted",
		Framework:     sql.NullString{String: "pytorch", Valid: true},
		WorkloadType:  sql.NullString{String: "training", Valid: true},
		CPUCount:      sql.NullInt32{Int32: 32, Valid: true},
		MemoryGB:      sql.NullInt32{Int32: 128, Valid: true},
		GPUCount:      8,
		GPUType:       sql.NullString{String: "a100", Valid: true},
		NodeCount:     1,
		CloudProvider: sql.NullString{String: "aws", Valid: true},
		Region:        sql.NullString{String: "us-east-1", Valid: true},
		InstanceType:  sql.NullString{String: "p4d.24xlarge", Valid: true},
		SpotInstance:  true,
		QueueName:     sql.NullString{String: "gpu-queue", Valid: true},
		Priority:      10,
		EstimatedCost: sql.NullFloat64{Float64: 24.50, Valid: true},
		Labels: map[string]interface{}{
			"project":     "ml-training",
			"team":        "research",
			"experiment":  "exp-123",
		},
		Tags: []string{"pytorch", "distributed", "training"},
	}

	if err := jobRepo.CreateJob(ctx, job); err != nil {
		log.Fatalf("Failed to create job: %v", err)
	}

	fmt.Printf("✓ Job created: %s (ID: %s, Job Number: %d)\n",
		job.Name, job.ID, job.JobNumber)

	// ========================================================================
	// 5. RECORD EVENTS
	// ========================================================================

	fmt.Println("\n=== Recording Job Events ===")

	events := []*db.JobEvent{
		{
			JobID:         job.ID,
			EventType:     "submitted",
			EventCategory: "state_change",
			Message:       "Job submitted to queue",
			Source:        "cli",
		},
		{
			JobID:         job.ID,
			EventType:     "queued",
			EventCategory: "state_change",
			Message:       "Job queued, waiting for resources",
			Source:        "scheduler",
		},
		{
			JobID:         job.ID,
			EventType:     "scheduled",
			EventCategory: "state_change",
			Message:       "Job scheduled to cluster",
			Source:        "kueue",
			Details: map[string]interface{}{
				"cluster": "aws-us-east-1",
				"queue":   "gpu-queue",
			},
		},
	}

	if err := eventRepo.RecordEventBatch(ctx, events); err != nil {
		log.Fatalf("Failed to record events: %v", err)
	}

	fmt.Printf("✓ Recorded %d events\n", len(events))

	// ========================================================================
	// 6. UPDATE JOB STATUS
	// ========================================================================

	fmt.Println("\n=== Updating Job Status ===")

	// Mark job as running
	if err := jobRepo.UpdateJobStarted(ctx, job.ID); err != nil {
		log.Fatalf("Failed to update job status: %v", err)
	}

	fmt.Println("✓ Job marked as running")

	// Record running event
	runningEvent := &db.JobEvent{
		JobID:         job.ID,
		EventType:     "running",
		EventCategory: "state_change",
		Message:       "Job started running on cluster",
		Source:        "controller",
		NodeName:      "ip-10-0-1-100.ec2.internal",
		PodName:       "pytorch-training-worker-0",
	}

	if err := eventRepo.RecordEvent(ctx, runningEvent); err != nil {
		log.Fatalf("Failed to record running event: %v", err)
	}

	// ========================================================================
	// 7. RECORD METRICS
	// ========================================================================

	fmt.Println("\n=== Recording Job Metrics ===")

	// Simulate recording metrics over time
	baseTime := time.Now()
	metrics := []*db.JobMetric{}

	for i := 0; i < 10; i++ {
		// GPU utilization metrics
		for gpu := 0; gpu < 8; gpu++ {
			metrics = append(metrics, &db.JobMetric{
				Time:        baseTime.Add(time.Duration(i) * time.Minute),
				JobID:       job.ID,
				MetricName:  "gpu_utilization",
				MetricValue: 85.0 + float64(i) + float64(gpu)*0.5,
				Unit:        "percent",
				Labels: map[string]interface{}{
					"gpu":  fmt.Sprintf("%d", gpu),
					"node": "worker-0",
				},
			})
		}

		// Memory usage
		metrics = append(metrics, &db.JobMetric{
			Time:        baseTime.Add(time.Duration(i) * time.Minute),
			JobID:       job.ID,
			MetricName:  "memory_usage",
			MetricValue: 100.0 + float64(i)*2,
			Unit:        "GB",
		})

		// Training loss (decreasing over time)
		metrics = append(metrics, &db.JobMetric{
			Time:        baseTime.Add(time.Duration(i) * time.Minute),
			JobID:       job.ID,
			MetricName:  "training_loss",
			MetricValue: 2.5 - float64(i)*0.2,
			Unit:        "loss",
		})
	}

	// Use batch insert for efficiency
	if err := metricsRepo.RecordJobMetrics(ctx, metrics); err != nil {
		log.Fatalf("Failed to record metrics: %v", err)
	}

	fmt.Printf("✓ Recorded %d metrics\n", len(metrics))

	// ========================================================================
	// 8. QUERY JOB DATA
	// ========================================================================

	fmt.Println("\n=== Querying Job Data ===")

	// Get job details
	retrievedJob, err := jobRepo.GetJob(ctx, job.ID)
	if err != nil {
		log.Fatalf("Failed to get job: %v", err)
	}

	fmt.Printf("Job: %s (Status: %s)\n", retrievedJob.Name, retrievedJob.Status)
	fmt.Printf("  Resources: %d x %s GPUs\n", retrievedJob.GPUCount, retrievedJob.GPUType.String)
	fmt.Printf("  Cloud: %s (%s)\n", retrievedJob.CloudProvider.String, retrievedJob.Region.String)

	// Get job events
	jobEvents, err := eventRepo.GetJobEvents(ctx, job.ID)
	if err != nil {
		log.Fatalf("Failed to get job events: %v", err)
	}

	fmt.Printf("\nEvents (%d total):\n", len(jobEvents))
	for _, event := range jobEvents {
		fmt.Printf("  [%s] %s: %s\n",
			event.Timestamp.Format("15:04:05"),
			event.EventType,
			event.Message)
	}

	// Get latest metrics
	latestMetrics, err := metricsRepo.GetLatestJobMetrics(ctx, job.ID, nil)
	if err != nil {
		log.Fatalf("Failed to get latest metrics: %v", err)
	}

	fmt.Printf("\nLatest Metrics:\n")
	for _, metric := range latestMetrics {
		fmt.Printf("  %s: %.2f %s\n",
			metric.MetricName,
			metric.MetricValue,
			metric.Unit)
	}

	// Get metric statistics
	stats, err := metricsRepo.GetMetricStatistics(ctx, job.ID, "gpu_utilization",
		baseTime, time.Now())
	if err != nil {
		log.Fatalf("Failed to get metric statistics: %v", err)
	}

	fmt.Printf("\nGPU Utilization Statistics:\n")
	fmt.Printf("  Avg: %.2f%%\n", stats["avg"])
	fmt.Printf("  Min: %.2f%%\n", stats["min"])
	fmt.Printf("  Max: %.2f%%\n", stats["max"])
	fmt.Printf("  P95: %.2f%%\n", stats["p95"])

	// ========================================================================
	// 9. LIST USER'S JOBS
	// ========================================================================

	fmt.Println("\n=== Listing User's Jobs ===")

	filter := &db.JobFilter{
		UserID: &user.ID,
		Limit:  10,
		Offset: 0,
	}

	jobs, err := jobRepo.ListJobs(ctx, filter)
	if err != nil {
		log.Fatalf("Failed to list jobs: %v", err)
	}

	fmt.Printf("User has %d jobs:\n", len(jobs))
	for _, j := range jobs {
		fmt.Printf("  [%d] %s - %s (GPUs: %d)\n",
			j.JobNumber, j.Name, j.Status, j.GPUCount)
	}

	// ========================================================================
	// 10. CHECK USER QUOTA
	// ========================================================================

	fmt.Println("\n=== Checking User Quota ===")

	user, quota, err := userRepo.GetUserWithQuota(ctx, user.ID)
	if err != nil {
		log.Fatalf("Failed to get user quota: %v", err)
	}

	fmt.Printf("Quota for %s:\n", user.Email)
	fmt.Printf("  Jobs: %d / %d\n", quota.CurrentJobs, quota.MaxConcurrentJobs)
	fmt.Printf("  GPUs: %d / %d\n", quota.CurrentGPUs, quota.MaxConcurrentGPUs)
	fmt.Printf("  Cost (Month): $%.2f\n", quota.CurrentCostMonthUSD)

	// ========================================================================
	// 11. COMPLETE JOB
	// ========================================================================

	fmt.Println("\n=== Completing Job ===")

	// Simulate job completion
	time.Sleep(time.Second * 2)

	actualCost := 18.75 // Cheaper than estimated due to spot instances
	if err := jobRepo.UpdateJobCompleted(ctx, job.ID, 0, actualCost); err != nil {
		log.Fatalf("Failed to complete job: %v", err)
	}

	completedEvent := &db.JobEvent{
		JobID:         job.ID,
		EventType:     "completed",
		EventCategory: "state_change",
		Message:       "Job completed successfully",
		Source:        "controller",
		Details: map[string]interface{}{
			"exit_code":    0,
			"duration":     123,
			"actual_cost":  actualCost,
		},
	}

	if err := eventRepo.RecordEvent(ctx, completedEvent); err != nil {
		log.Fatalf("Failed to record completion event: %v", err)
	}

	fmt.Printf("✓ Job completed (Cost: $%.2f)\n", actualCost)

	// ========================================================================
	// 12. TRANSACTION EXAMPLE
	// ========================================================================

	fmt.Println("\n=== Transaction Example ===")

	// Example: Create job and record event in a single transaction
	err = client.WithTransaction(ctx, func(tx pgx.Tx) error {
		// Create new job
		newJob := &db.Job{
			ID:       uuid.New(),
			UserID:   user.ID,
			Name:     "transactional-job",
			Status:   "submitted",
			GPUCount: 4,
		}

		query := `
			INSERT INTO jobs (id, user_id, name, status, gpu_count)
			VALUES ($1, $2, $3, $4, $5)
		`
		_, err := tx.Exec(ctx, query, newJob.ID, newJob.UserID, newJob.Name,
			newJob.Status, newJob.GPUCount)
		if err != nil {
			return err
		}

		// Record event
		eventQuery := `
			INSERT INTO job_events (job_id, event_type, message)
			VALUES ($1, $2, $3)
		`
		_, err = tx.Exec(ctx, eventQuery, newJob.ID, "submitted",
			"Job submitted via transaction")
		if err != nil {
			return err
		}

		fmt.Printf("✓ Created job and event in transaction: %s\n", newJob.ID)
		return nil
	})

	if err != nil {
		log.Fatalf("Transaction failed: %v", err)
	}

	// ========================================================================
	// 13. CONNECTION POOL METRICS
	// ========================================================================

	fmt.Println("\n=== Connection Pool Metrics ===")

	poolMetrics := client.Metrics()
	fmt.Printf("Total Connections: %d\n", poolMetrics["total_conns"])
	fmt.Printf("Idle Connections: %d\n", poolMetrics["idle_conns"])
	fmt.Printf("Acquired Connections: %d\n", poolMetrics["acquired_conns"])
	fmt.Printf("Max Connections: %d\n", poolMetrics["max_conns"])

	// ========================================================================
	// DONE
	// ========================================================================

	fmt.Println("\n=== Example Complete ===")
	fmt.Println("✓ All database operations completed successfully!")
}
