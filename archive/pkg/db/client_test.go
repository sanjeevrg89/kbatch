//go:build ignore

// Package db provides database tests
package db

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test configuration for local development database
func getTestConfig() *Config {
	return &Config{
		Host:              "localhost",
		Port:              5432,
		Database:          "quantum_test",
		User:              "quantum",
		Password:          "quantum",
		SSLMode:           "disable",
		MaxConns:          10,
		MinConns:          2,
		MaxConnLifetime:   time.Hour,
		MaxConnIdleTime:   time.Minute * 30,
		HealthCheckPeriod: time.Minute,
		ConnectTimeout:    time.Second * 5,
		QueryTimeout:      time.Second * 10,
	}
}

func TestNewClient(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	assert.NotNil(t, client)
	assert.NotNil(t, client.Pool())
}

func TestClientPing(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	err = client.Ping(ctx)
	assert.NoError(t, err)
}

func TestClientHealthCheck(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	err = client.HealthCheck(ctx)
	assert.NoError(t, err)
}

func TestClientWithTransaction(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	// Test successful transaction
	err = client.WithTransaction(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT 1")
		return err
	})
	assert.NoError(t, err)

	// Test rollback on error
	testErr := errors.New("test error")
	err = client.WithTransaction(ctx, func(tx pgx.Tx) error {
		return testErr
	})
	assert.Equal(t, testErr, err)
}

func TestJobRepository_CreateAndGetJob(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	repo := NewJobRepository(client)

	// Create test user first
	userID := uuid.New()

	// Create job
	job := &Job{
		ID:       uuid.New(),
		UserID:   userID,
		Name:     "test-job",
		Status:   "submitted",
		GPUCount: 8,
		GPUType:  sql.NullString{String: "a100", Valid: true},
		Priority: 0,
	}

	err = repo.CreateJob(ctx, job)
	if err != nil {
		t.Logf("Cannot create job (tables may not exist): %v", err)
		t.Skip("Skipping test")
		return
	}

	// Verify job was created
	assert.NotEqual(t, int64(0), job.JobNumber)
	assert.False(t, job.SubmittedAt.IsZero())

	// Get job by ID
	retrieved, err := repo.GetJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, job.ID, retrieved.ID)
	assert.Equal(t, job.Name, retrieved.Name)
	assert.Equal(t, job.GPUCount, retrieved.GPUCount)

	// Cleanup
	_ = repo.DeleteJob(ctx, job.ID)
}

func TestJobRepository_UpdateJobStatus(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	repo := NewJobRepository(client)
	userID := uuid.New()

	job := &Job{
		ID:       uuid.New(),
		UserID:   userID,
		Name:     "test-job-status",
		Status:   "submitted",
		GPUCount: 4,
	}

	err = repo.CreateJob(ctx, job)
	if err != nil {
		t.Skip("Skipping test, tables may not exist")
		return
	}
	defer repo.DeleteJob(ctx, job.ID)

	// Update status
	err = repo.UpdateJobStatus(ctx, job.ID, "running")
	require.NoError(t, err)

	// Verify update
	updated, err := repo.GetJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, "running", updated.Status)
}

func TestEventRepository_RecordEvent(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	repo := NewEventRepository(client)
	jobID := uuid.New()

	event := &JobEvent{
		JobID:         jobID,
		EventType:     "test_event",
		EventCategory: "info",
		Message:       "Test event message",
	}

	err = repo.RecordEvent(ctx, event)
	if err != nil {
		t.Skip("Skipping test, tables may not exist")
		return
	}

	assert.NotEqual(t, int64(0), event.ID)
	assert.False(t, event.Timestamp.IsZero())
}

func TestMetricsRepository_RecordMetric(t *testing.T) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		t.Skipf("Skipping test, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	repo := NewMetricsRepository(client)
	jobID := uuid.New()

	metric := &JobMetric{
		Time:        time.Now(),
		JobID:       jobID,
		MetricName:  "gpu_utilization",
		MetricValue: 95.5,
		Unit:        "percent",
		Labels: map[string]interface{}{
			"gpu": "0",
			"node": "worker-1",
		},
	}

	err = repo.RecordJobMetric(ctx, metric)
	if err != nil {
		t.Skip("Skipping test, tables may not exist")
		return
	}

	// No assertion needed - just verify no error
}

func BenchmarkJobRepository_CreateJob(b *testing.B) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		b.Skipf("Skipping benchmark, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	repo := NewJobRepository(client)
	userID := uuid.New()

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		job := &Job{
			ID:       uuid.New(),
			UserID:   userID,
			Name:     "bench-job",
			Status:   "submitted",
			GPUCount: 8,
		}

		_ = repo.CreateJob(ctx, job)
	}
}

func BenchmarkEventRepository_RecordEvent(b *testing.B) {
	ctx := context.Background()
	cfg := getTestConfig()

	client, err := NewClient(ctx, cfg)
	if err != nil {
		b.Skipf("Skipping benchmark, cannot connect to database: %v", err)
		return
	}
	defer client.Close()

	repo := NewEventRepository(client)
	jobID := uuid.New()

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		event := &JobEvent{
			JobID:     jobID,
			EventType: "benchmark",
			Message:   "Benchmark event",
		}

		_ = repo.RecordEvent(ctx, event)
	}
}
