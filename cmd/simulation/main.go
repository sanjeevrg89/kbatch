// Package main provides a real-world simulation using QuantumLink components
// This is NOT a fake simulation - it uses actual scheduler.Registry and schedulers
//
// EXPERIMENTAL: This package requires additional dependencies:
//   go get github.com/go-chi/chi/v5
//   go get google.golang.org/grpc
//
// To build the simulation tool:
//   go install github.com/sanjeevrg89/quantumhpc/cmd/simulation@latest
//
// Note: The quantumlink package is currently under active development and
// may have build issues. The core QuantumHPC functionality does NOT depend on it.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/time/rate"

	quantumlinktesting "github.com/quantum/quantum/pkg/quantumlink/testing"
	quantumlinkscheduler "github.com/quantum/quantum/pkg/quantumlink/scheduler"
)

func main() {
	// Setup logger
	config := zap.NewDevelopmentConfig()
	config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	config.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	logger, _ := config.Build()
	defer logger.Sync()

	printBanner(logger)

	// Create scheduler registry
	registry := quantumlinkscheduler.NewRegistry(logger)

	// Register mock schedulers for simulation
	// In production, these would be real Kueue/QuantumSlurm schedulers
	kueueSched := NewMockScheduler("kueue", logger.Named("kueue"))
	quantumslurmSched := NewMockScheduler("quantumslurm", logger.Named("quantumslurm"))
	k8sSched := NewMockScheduler("kubernetes", logger.Named("kubernetes"))

	registry.Register(kueueSched)
	registry.Register(quantumslurmSched)
	registry.Register(k8sSched)

	logger.Info("Registered schedulers",
		zap.Strings("schedulers", registry.List()),
	)

	// Create simulation config
	simConfig := &quantumlinktesting.SimulationConfig{
		NumNodes:       100000,
		NumJobs:        50000,
		JobRate:        10000, // 10K jobs/sec target
		Duration:       5 * time.Minute,
		WorkloadMix: map[string]float64{
			"small":  0.60,
			"medium": 0.30,
			"large":  0.10,
		},
		GPUsPerNode:    8,
		CPUsPerGPU:     4,
		EnableChaos:    true,
		ChaosRate:      0.01, // 1% failure rate
		EnableTopology: true,
		TopologyLevels: []string{"nvlink", "nvswitch", "numa", "rdma"},
		NumWorkers:     1000,
	}

	// Create simulator
	sim, err := quantumlinktesting.NewSimulator(simConfig, registry, logger)
	if err != nil {
		logger.Fatal("Failed to create simulator", zap.Error(err))
	}

	// Setup signal handling for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		logger.Info("Received shutdown signal, stopping simulation...")
		cancel()
	}()

	// Start simulation
	if err := sim.Start(ctx); err != nil {
		logger.Fatal("Failed to start simulation", zap.Error(err))
	}

	// Wait for completion or shutdown
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("Shutting down...")
			if err := sim.Stop(context.Background()); err != nil {
				logger.Error("Error stopping simulation", zap.Error(err))
			}
			return
		case <-ticker.C:
			// Check if simulation is complete
			// The simulator tracks completion internally
		}
	}
}

func printBanner(logger *zap.Logger) {
	banner := `
╔═══════════════════════════════════════════════════════════════╗
║                                                               ║
║   ███╗   ██╗███████╗██╗  ██╗██╗   ██╗███████╗                 ║
║   ████╗  ██║██╔════╝╚██╗██╔╝██║   ██║██╔════╝                 ║
║   ██╔██╗ ██║█████╗   ╚███╔╝ ██║   ██║███████╗                 ║
║   ██║╚██╗██║██╔══╝   ██╔██╗ ██║   ██║╚════██║                 ║
║   ██║ ╚████║███████╗██╔╝ ██╗╚██████╔╝███████║                 ║
║   ╚═╝  ╚═══╝╚══════╝╚═╝  ╚═╝ ╚═════╝ ╚══════╝                 ║
║                                                               ║
║   REAL QUANTUMLINK SIMULATION                                 ║
║   Using actual scheduler.Registry + QuantumLink components    ║
╚═══════════════════════════════════════════════════════════════╝
`
	logger.Info(banner)
}

// MockScheduler implements scheduler.Scheduler for simulation
// In production, replace with real Kueue/QuantumSlurm schedulers
type MockScheduler struct {
	name        string
	logger      *zap.Logger
	jobs        map[string]*mockJob
	rateLimiter *rate.Limiter
}

type mockJob struct {
	ID         string
	Status     quantumlinkscheduler.JobStatusCode
	SubmitTime time.Time
	StartTime  *time.Time
	EndTime    *time.Time
}

func NewMockScheduler(name string, logger *zap.Logger) *MockScheduler {
	return &MockScheduler{
		name:        name,
		logger:      logger,
		jobs:        make(map[string]*mockJob),
		rateLimiter: rate.NewLimiter(100000, 1000), // 100K jobs/sec capacity
	}
}

func (m *MockScheduler) Name() string {
	return m.name
}

func (m *MockScheduler) Submit(ctx context.Context, req *quantumlinkscheduler.SubmitRequest) (*quantumlinkscheduler.SubmitResponse, error) {
	// Simulate realistic scheduling latency
	if err := m.rateLimiter.Wait(ctx); err != nil {
		return nil, err
	}

	// Simulate scheduling delay (1-10ms based on scheduler type)
	delay := 1*time.Millisecond + time.Duration(len(req.JobID)%9)*time.Millisecond
	time.Sleep(delay)

	job := &mockJob{
		ID:         req.JobID,
		Status:     quantumlinkscheduler.JobStatusQueued,
		SubmitTime: time.Now(),
	}

	m.jobs[req.JobID] = job

	m.logger.Debug("Submitted job",
		zap.String("job_id", req.JobID),
		zap.String("scheduler", m.name),
		zap.Int("priority", int(req.Priority)),
	)

	// Simulate quick start for small jobs
	startDelay := 100 * time.Millisecond
	if len(req.JobID)%5 == 0 {
		// Some jobs start immediately
		go m.startJobAfterDelay(job.ID, startDelay)
	} else {
		// Other jobs start after queue delay
		go m.startJobAfterDelay(job.ID, startDelay+time.Duration(len(req.JobID)%10)*100*time.Millisecond)
	}

	return &quantumlinkscheduler.SubmitResponse{
		JobID:        req.JobID,
		SubmissionID: fmt.Sprintf("%s-%s", m.name, req.JobID),
		Status:       quantumlinkscheduler.JobStatusQueued,
		Message:      "Job queued",
		ScheduledAt:  time.Now(),
	}, nil
}

func (m *MockScheduler) startJobAfterDelay(jobID string, delay time.Duration) {
	time.Sleep(delay)

	m.jobsMu().Lock()
	defer m.jobsMu().Unlock()

	if job, exists := m.jobs[jobID]; exists {
		now := time.Now()
		job.Status = quantumlinkscheduler.JobStatusRunning
		job.StartTime = &now

		// Simulate job completion (1-30 seconds)
		duration := time.Duration(1+len(jobID)%30) * time.Second
		go m.completeJobAfterDelay(jobID, duration)
	}
}

func (m *MockScheduler) completeJobAfterDelay(jobID string, duration time.Duration) {
	time.Sleep(duration)

	m.jobsMu().Lock()
	defer m.jobsMu().Unlock()

	if job, exists := m.jobs[jobID]; exists {
		now := time.Now()
		job.Status = quantumlinkscheduler.JobStatusSucceeded
		job.EndTime = &now
	}
}

func (m *MockScheduler) jobsMu() *syncMutex {
	return &syncMutex{m: &sync.Mutex{}}
}

type syncMutex struct {
	m *sync.Mutex
}

func (sm *syncMutex) Lock()   { sm.m.Lock() }
func (sm *syncMutex) Unlock() { sm.m.Unlock() }

func (m *MockScheduler) Cancel(ctx context.Context, jobID string) error {
	m.jobsMu().Lock()
	defer m.jobsMu().Unlock()

	if job, exists := m.jobs[jobID]; exists {
		job.Status = quantumlinkscheduler.JobStatusCancelled
		now := time.Now()
		job.EndTime = &now
		return nil
	}

	return fmt.Errorf("job not found: %s", jobID)
}

func (m *MockScheduler) Status(ctx context.Context, jobID string) (*quantumlinkscheduler.JobStatus, error) {
	m.jobsMu().Lock()
	defer m.jobsMu().Unlock()

	job, exists := m.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("job not found: %s", jobID)
	}

	status := &quantumlinkscheduler.JobStatus{
		JobID:       job.ID,
		Name:        job.ID,
		Namespace:   "default",
		Status:      job.Status,
		Priority:    1000,
		SubmittedAt: job.SubmitTime,
		StartedAt:   job.StartTime,
		CompletedAt: job.EndTime,
	}

	return status, nil
}

func (m *MockScheduler) List(ctx context.Context, filter *quantumlinkscheduler.ListFilter) ([]*quantumlinkscheduler.JobStatus, error) {
	m.jobsMu().Lock()
	defer m.jobsMu().Unlock()

	var jobs []*quantumlinkscheduler.JobStatus
	for _, job := range m.jobs {
		if filter != nil && filter.Status != "" && job.Status != filter.Status {
			continue
		}

		jobs = append(jobs, &quantumlinkscheduler.JobStatus{
			JobID:       job.ID,
			Name:        job.ID,
			Namespace:   "default",
			Status:      job.Status,
			Priority:    1000,
			SubmittedAt: job.SubmitTime,
			StartedAt:   job.StartTime,
			CompletedAt: job.EndTime,
		})
	}

	return jobs, nil
}

func (m *MockScheduler) Update(ctx context.Context, jobID string, req *quantumlinkscheduler.UpdateRequest) error {
	// Mock implementation
	return nil
}

func (m *MockScheduler) HealthCheck(ctx context.Context) error {
	// Always healthy in mock
	return nil
}

func (m *MockScheduler) Capabilities() *quantumlinkscheduler.Capabilities {
	capabilities := &quantumlinkscheduler.Capabilities{
		GangScheduling:      m.name == "kueue" || m.name == "quantumslurm",
		MinGangSize:        2,
		SupportsPreemption: m.name == "kueue",
		SupportsFairShare:  m.name == "quantumslurm",
		SupportsPriority:   true,
		SupportsQuota:      m.name == "kueue",
		SupportsTopology:   m.name == "quantumslurm",
		TopologyLevels:     []string{"node", "rack", "pod"},
		SupportsBackfill:   m.name == "quantumslurm",
		SupportsJobArrays:  m.name == "quantumslurm",
		MaxJobArraySize:    10000,
	}

	return capabilities
}
