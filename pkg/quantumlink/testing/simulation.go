// Package testing provides simulation and testing capabilities for QuantumLink
// This is critical for validating world-class performance at scale
package testing

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"golang.org/x/time/rate"

	"github.com/lifeiscrazy/quantumhpc/pkg/quantumlink/scheduler"
)

// Simulator simulates high-load scenarios for testing QuantumLink at scale
// Targets: 100K nodes, 10K jobs/sec throughput
type Simulator struct {
	mu              sync.RWMutex
	logger          *zap.Logger
	config          *SimulationConfig
	metrics         *SimulationMetrics

	// Scheduler registry for job submission
	schedulerRegistry *scheduler.Registry

	// Lifecycle
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup

	// Workload generators
	jobGenerators   map[string]JobGenerator

	// Chaos injection
	chaosEngine     *ChaosEngine
}

// SimulationConfig holds simulation configuration
type SimulationConfig struct {
	// Scale parameters
	NumNodes         int           `json:"num_nodes" default:"100000"`
	NumJobs          int           `json:"num_jobs" default:"1000000"`
	JobRate          int           `json:"job_rate" default:"10000"` // jobs per second
	Duration         time.Duration `json:"duration" default:"1h"`

	// Workload distribution
	WorkloadMix      map[string]float64 `json:"workload_mix"` // small: 0.6, medium: 0.3, large: 0.1

	// Resource distribution
	GPUsPerNode      int           `json:"gpus_per_node" default:"8"`
	CPUsPerGPU       int           `json:"cpus_per_gpu" default:"4"`
	MemoryPerGPU     string        `json:"memory_per_gpu" default:"16Gi"`

	// Job duration distribution
	MinJobDuration   time.Duration `json:"min_job_duration" default:"1m"`
	MaxJobDuration   time.Duration `json:"max_job_duration" default:"1h"`

	// Failure injection
	EnableChaos      bool          `json:"enable_chaos" default:"true"`
	ChaosRate        float64       `json:"chaos_rate" default:"0.01"` // 1% failure rate

	// Topology simulation
	EnableTopology   bool          `json:"enable_topology" default:"true"`
	TopologyLevels   []string      `json:"topology_levels"`

	// Concurrency
	NumWorkers       int           `json:"num_workers" default:"1000"`
}

// SimulationMetrics holds simulation metrics
type SimulationMetrics struct {
	mu                  sync.RWMutex
	JobsSubmitted       atomic.Int64
	JobsCompleted       atomic.Int64
	JobsFailed          atomic.Int64
	JobsCancelled       atomic.Int64

	SubmitLatency       *LatencyHistogram
	CompletionLatency   *LatencyHistogram

	Throughput          *ThroughputCounter
	ErrorRate           *ErrorCounter

	StartTime           time.Time
	EndTime             *time.Time
}

// LatencyHistogram tracks latency percentiles
type LatencyHistogram struct {
	mu      sync.RWMutex
	buckets []*atomic.Int64
	min     time.Duration
	max     time.Duration
}

// ThroughputCounter tracks throughput over time
type ThroughputCounter struct {
	mu       sync.RWMutex
	counters map[int64]*atomic.Int64  // second -> count
	window   time.Duration
}

// ErrorCounter tracks error rates
type ErrorCounter struct {
	mu        sync.RWMutex
	errors    map[string]*atomic.Int64
	total     atomic.Int64
}

// JobGenerator generates synthetic jobs for simulation
type JobGenerator interface {
	Generate(ctx context.Context) (*scheduler.SubmitRequest, error)
	Type() string
}

// ChaosEngine injects failures into the system
type ChaosEngine struct {
	mu        sync.RWMutex
	logger    *zap.Logger
	config    *ChaosConfig
	rand      *rand.Rand
}

// ChaosConfig holds chaos configuration
type ChaosConfig struct {
	// Failure rates
	PodFailureRate      float64 `json:"pod_failure_rate" default:"0.001"`
	NodeFailureRate     float64 `json:"node_failure_rate" default:"0.0001"`
	NetworkFailureRate  float64 `json:"network_failure_rate" default:"0.01"`

	// Latency injection
	EnableLatency       bool    `json:"enable_latency" default:"true"`
	MinLatency          time.Duration `json:"min_latency" default:"10ms"`
	MaxLatency          time.Duration `json:"max_latency" default:"1s"`

	// Resource exhaustion
	EnableExhaustion    bool    `json:"enable_exhaustion" default:"false"`
}

// NewSimulator creates a new simulator
func NewSimulator(config *SimulationConfig, schedulerRegistry *scheduler.Registry, logger *zap.Logger) (*Simulator, error) {
	if config == nil {
		config = &SimulationConfig{}
	}

	sim := &Simulator{
		config:            config,
		schedulerRegistry: schedulerRegistry,
		logger:            logger.Named("simulator"),
		jobGenerators:     make(map[string]JobGenerator),
		metrics: &SimulationMetrics{
			SubmitLatency:     NewLatencyHistogram(time.Microsecond, time.Minute, 100),
			CompletionLatency: NewLatencyHistogram(time.Second, 24*time.Hour, 100),
			Throughput:        NewThroughputCounter(time.Minute),
			ErrorRate:         NewErrorCounter(),
			StartTime:         time.Now(),
		},
	}

	// Initialize job generators
	sim.initJobGenerators()

	// Initialize chaos engine
	if config.EnableChaos {
		sim.chaosEngine = NewChaosEngine(&ChaosConfig{}, logger.Named("chaos"))
	}

	return sim, nil
}

// Start starts the simulation
func (s *Simulator) Start(ctx context.Context) error {
	s.logger.Info("Starting simulation",
		zap.Int("num_nodes", s.config.NumNodes),
		zap.Int("num_jobs", s.config.NumJobs),
		zap.Int("job_rate", s.config.JobRate),
		zap.Duration("duration", s.config.Duration),
	)

	s.ctx, s.cancel = context.WithTimeout(ctx, s.config.Duration)

	// Start metrics reporter
	s.wg.Add(1)
	go s.reportMetrics()

	// Start workers
	for i := 0; i < s.config.NumWorkers; i++ {
		s.wg.Add(1)
		go s.worker(i)
	}

	// Start chaos engine if enabled
	if s.chaosEngine != nil {
		s.wg.Add(1)
		go s.chaosEngine.Start(s.ctx)
	}

	s.logger.Info("Simulation started")
	return nil
}

// Stop stops the simulation
func (s *Simulator) Stop(ctx context.Context) error {
	s.logger.Info("Stopping simulation")

	s.cancel()

	// Wait for workers
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		now := time.Now()
		s.metrics.EndTime = &now
		s.logger.Info("Simulation stopped")
		s.printFinalReport()
		return nil
	case <-ctx.Done():
		return fmt.Errorf("timeout waiting for simulation to stop")
	}
}

// worker submits jobs at the configured rate
func (s *Simulator) worker(id int) {
	defer s.wg.Done()

	// Create rate limiter
	limiter := rate.NewLimiter(rate.Limit(float64(s.config.JobRate)/float64(s.config.NumWorkers)), 1)

	logger := s.logger.With(zap.Int("worker_id", id))

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
			// Wait for rate limit
			if err := limiter.Wait(s.ctx); err != nil {
				return
			}

			// Generate and submit job
			start := time.Now()
			job, err := s.generateJob()
			if err != nil {
				logger.Error("Failed to generate job", zap.Error(err))
				s.metrics.ErrorRate.Record("generate_error")
				continue
			}

			// Submit to appropriate scheduler
			sched, err := s.schedulerRegistry.Select(s.ctx, job)
			if err != nil {
				logger.Error("Failed to select scheduler", zap.Error(err))
				s.metrics.ErrorRate.Record("scheduler_select_error")
				continue
			}

			// Submit job
			resp, err := sched.Submit(s.ctx, job)
			submitLatency := time.Since(start)

			if err != nil {
				logger.Error("Failed to submit job",
					zap.String("job_id", job.JobID),
					zap.Error(err),
				)
				s.metrics.ErrorRate.Record("submit_error")
				s.metrics.JobsFailed.Add(1)
				continue
			}

			// Record metrics
			s.metrics.JobsSubmitted.Add(1)
			s.metrics.SubmitLatency.Record(submitLatency)
			s.metrics.Throughput.Increment()

			logger.Debug("Submitted job",
				zap.String("job_id", job.JobID),
				zap.String("scheduler", sched.Name()),
				zap.Duration("latency", submitLatency),
			)

			// Track completion asynchronously
			s.wg.Add(1)
			go s.trackJobCompletion(sched, resp.JobID, start)
		}
	}
}

// trackJobCompletion tracks job completion
func (s *Simulator) trackJobCompletion(sched scheduler.Scheduler, jobID string, submitTime time.Time) {
	defer s.wg.Done()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			status, err := sched.Status(s.ctx, jobID)
			if err != nil {
				s.logger.Warn("Failed to get job status",
					zap.String("job_id", jobID),
					zap.Error(err),
				)
				continue
			}

			// Check if job is complete
			if status.Status == scheduler.JobStatusSucceeded {
				completionLatency := time.Since(submitTime)
				s.metrics.JobsCompleted.Add(1)
				s.metrics.CompletionLatency.Record(completionLatency)
				return
			}

			if status.Status == scheduler.JobStatusFailed {
				s.metrics.JobsFailed.Add(1)
				return
			}
		}
	}
}

// generateJob generates a random job
func (s *Simulator) generateJob() (*scheduler.SubmitRequest, error) {
	// Select workload type based on configured mix
	workloadType := s.selectWorkloadType()

	generator, exists := s.jobGenerators[workloadType]
	if !exists {
		return nil, fmt.Errorf("unknown workload type: %s", workloadType)
	}

	return generator.Generate(s.ctx)
}

// selectWorkloadType selects a workload type based on configured distribution
func (s *Simulator) selectWorkloadType() string {
	r := rand.Float64()
	cumulative := 0.0

	for workloadType, probability := range s.config.WorkloadMix {
		cumulative += probability
		if r < cumulative {
			return workloadType
		}
	}

	// Default to small jobs
	return "small"
}

// initJobGenerators initializes job generators
func (s *Simulator) initJobGenerators() {
	// Small jobs (CPU-only, < 4 GPUs)
	s.jobGenerators["small"] = &SmallJobGenerator{
		config: s.config,
		logger: s.logger.Named("small_job_generator"),
	}

	// Medium jobs (4-32 GPUs)
	s.jobGenerators["medium"] = &MediumJobGenerator{
		config: s.config,
		logger: s.logger.Named("medium_job_generator"),
	}

	// Large jobs (32+ GPUs with topology awareness)
	s.jobGenerators["large"] = &LargeJobGenerator{
		config: s.config,
		logger: s.logger.Named("large_job_generator"),
	}
}

// reportMetrics reports metrics periodically
func (s *Simulator) reportMetrics() {
	defer s.wg.Done()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.printMetricsReport()
		}
	}
}

// printMetricsReport prints a metrics report
func (s *Simulator) printMetricsReport() {
	submitted := s.metrics.JobsSubmitted.Load()
	completed := s.metrics.JobsCompleted.Load()
	failed := s.metrics.JobsFailed.Load()

	submitP50 := s.metrics.SubmitLatency.Percentile(0.50)
	submitP99 := s.metrics.SubmitLatency.Percentile(0.99)
	submitP999 := s.metrics.SubmitLatency.Percentile(0.999)

	throughput := s.metrics.Throughput.Rate()

	s.logger.Info("Simulation metrics",
		zap.Int64("jobs_submitted", submitted),
		zap.Int64("jobs_completed", completed),
		zap.Int64("jobs_failed", failed),
		zap.Duration("submit_p50", submitP50),
		zap.Duration("submit_p99", submitP99),
		zap.Duration("submit_p999", submitP999),
		zap.Float64("throughput_per_sec", throughput),
	)
}

// printFinalReport prints the final simulation report
func (s *Simulator) printFinalReport() {
	submitted := s.metrics.JobsSubmitted.Load()
	completed := s.metrics.JobsCompleted.Load()
	failed := s.metrics.JobsFailed.Load()

	duration := s.metrics.EndTime.Sub(s.metrics.StartTime)

	s.logger.Info("=== FINAL SIMULATION REPORT ===",
		zap.Duration("duration", duration),
		zap.Int64("total_jobs_submitted", submitted),
		zap.Int64("total_jobs_completed", completed),
		zap.Int64("total_jobs_failed", failed),
		zap.Float64("success_rate", float64(completed)/float64(submitted)),
		zap.Float64("jobs_per_second", float64(submitted)/duration.Seconds()),
	)

	s.logger.Info("Submit Latency",
		zap.Duration("p50", s.metrics.SubmitLatency.Percentile(0.50)),
		zap.Duration("p90", s.metrics.SubmitLatency.Percentile(0.90)),
		zap.Duration("p95", s.metrics.SubmitLatency.Percentile(0.95)),
		zap.Duration("p99", s.metrics.SubmitLatency.Percentile(0.99)),
		zap.Duration("p999", s.metrics.SubmitLatency.Percentile(0.999)),
		zap.Duration("max", s.metrics.SubmitLatency.Max()),
	)

	s.logger.Info("Completion Latency",
		zap.Duration("p50", s.metrics.CompletionLatency.Percentile(0.50)),
		zap.Duration("p90", s.metrics.CompletionLatency.Percentile(0.90)),
		zap.Duration("p95", s.metrics.CompletionLatency.Percentile(0.95)),
		zap.Duration("p99", s.metrics.CompletionLatency.Percentile(0.99)),
	)

	s.logger.Info("Error Breakdown",
		zap.Any("errors", s.metrics.ErrorRate.Summary()),
	)
}

// Job Generator implementations

// SmallJobGenerator generates small CPU/GPU jobs
type SmallJobGenerator struct {
	config *SimulationConfig
	logger *zap.Logger
}

func (g *SmallJobGenerator) Generate(ctx context.Context) (*scheduler.SubmitRequest, error) {
	jobID := fmt.Sprintf("small-job-%d", time.Now().UnixNano())

	gpus := rand.Intn(4) // 0-3 GPUs
	if gpus == 0 {
		gpus = 1 // At least 1 GPU for GPU jobs
	}

	return &scheduler.SubmitRequest{
		JobID:     jobID,
		Name:      jobID,
		Namespace: "default",
		Priority:  rand.Int31n(1000),
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    fmt.Sprintf("%d", g.config.CPUsPerGPU*gpus),
			Memory: fmt.Sprintf("%dGi", gpus*16),
			GPU:    fmt.Sprintf("%d", gpus),
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:  "train",
					Image: "pytorch/pytorch:latest",
					Command: []string{"python", "-c", fmt.Sprintf("import time; time.sleep(%d)", rand.Intn(300)+60)},
				},
			},
		},
	}, nil
}

func (g *SmallJobGenerator) Type() string {
	return "small"
}

// MediumJobGenerator generates medium GPU jobs (4-32 GPUs)
type MediumJobGenerator struct {
	config *SimulationConfig
	logger *zap.Logger
}

func (g *MediumJobGenerator) Generate(ctx context.Context) (*scheduler.SubmitRequest, error) {
	jobID := fmt.Sprintf("medium-job-%d", time.Now().UnixNano())

	gpus := 4 + rand.Intn(29) // 4-32 GPUs

	return &scheduler.SubmitRequest{
		JobID:     jobID,
		Name:      jobID,
		Namespace: "default",
		Priority:  rand.Int31n(2000),
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    fmt.Sprintf("%d", g.config.CPUsPerGPU*gpus),
			Memory: fmt.Sprintf("%dGi", gpus*16),
			GPU:    fmt.Sprintf("%d", gpus),
		},
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:  "train",
					Image: "pytorch/pytorch:latest",
					Command: []string{"python", "-c", fmt.Sprintf("import time; time.sleep(%d)", rand.Intn(600)+300)},
				},
			},
		},
	}, nil
}

func (g *MediumJobGenerator) Type() string {
	return "medium"
}

// LargeJobGenerator generates large GPU jobs (32+ GPUs) with topology awareness
type LargeJobGenerator struct {
	config *SimulationConfig
	logger *zap.Logger
}

func (g *LargeJobGenerator) Generate(ctx context.Context) (*scheduler.SubmitRequest, error) {
	jobID := fmt.Sprintf("large-job-%d", time.Now().UnixNano())

	gpus := 32 + rand.Intn(224) // 32-256 GPUs
	_ = (gpus + g.config.GPUsPerNode - 1) / g.config.GPUsPerNode // Calculate nodes for topology

	constraints := []scheduler.Constraint{
		{Type: scheduler.ConstraintTopology, Key: "nvlink", Operator: "Exists"},
		{Type: scheduler.ConstraintTopology, Key: "nvswitch", Operator: "Exists"},
	}

	return &scheduler.SubmitRequest{
		JobID:     jobID,
		Name:      jobID,
		Namespace: "default",
		Priority:  rand.Int31n(3000) + 1000, // Higher priority for large jobs
		ResourceRequirements: &scheduler.ResourceRequirements{
			CPU:    fmt.Sprintf("%d", g.config.CPUsPerGPU*gpus),
			Memory: fmt.Sprintf("%dGi", gpus*16),
			GPU:    fmt.Sprintf("%d", gpus),
		},
		Constraints: constraints,
		PodTemplate: &scheduler.PodTemplate{
			Containers: []scheduler.ContainerSpec{
				{
					Name:  "train",
					Image: "pytorch/pytorch:latest",
					Command: []string{"python", "-c", fmt.Sprintf("import time; time.sleep(%d)", rand.Intn(3600)+600)},
				},
			},
		},
	}, nil
}

func (g *LargeJobGenerator) Type() string {
	return "large"
}

// Helper functions

func NewLatencyHistogram(min, max time.Duration, buckets int) *LatencyHistogram {
	b := make([]*atomic.Int64, buckets)
	for i := range b {
		b[i] = &atomic.Int64{}
	}
	return &LatencyHistogram{
		buckets: b,
		min:     min,
		max:     max,
	}
}

func (h *LatencyHistogram) Record(duration time.Duration) {
	bucket := int(float64(len(h.buckets)) * float64(duration-h.min) / float64(h.max-h.min))
	if bucket < 0 {
		bucket = 0
	}
	if bucket >= len(h.buckets) {
		bucket = len(h.buckets) - 1
	}
	h.buckets[bucket].Add(1)
}

func (h *LatencyHistogram) Percentile(p float64) time.Duration {
	h.mu.RLock()
	defer h.mu.RUnlock()

	total := int64(0)
	for _, b := range h.buckets {
		total += b.Load()
	}

	if total == 0 {
		return 0
	}

	target := int64(float64(total) * p)
	count := int64(0)
	for i, b := range h.buckets {
		count += b.Load()
		if count >= target {
			return h.min + time.Duration(float64(h.max-h.min)*float64(i+1)/float64(len(h.buckets)))
		}
	}

	return h.max
}

func (h *LatencyHistogram) Max() time.Duration {
	return h.max
}

func NewThroughputCounter(window time.Duration) *ThroughputCounter {
	return &ThroughputCounter{
		counters: make(map[int64]*atomic.Int64),
		window:   window,
	}
}

func (c *ThroughputCounter) Increment() {
	second := time.Now().Unix()
	val, ok := c.counters[second]
	if !ok {
		val = &atomic.Int64{}
		c.counters[second] = val
	}
	val.Add(1)

	// Clean old counters
	c.mu.Lock()
	defer c.mu.Unlock()
	for s := range c.counters {
		if s < second-int64(c.window.Seconds()) {
			delete(c.counters, s)
		}
	}
}

func (c *ThroughputCounter) Rate() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	total := int64(0)
	for _, counter := range c.counters {
		total += counter.Load()
	}

	return float64(total) / c.window.Seconds()
}

func NewErrorCounter() *ErrorCounter {
	return &ErrorCounter{
		errors: make(map[string]*atomic.Int64),
	}
}

func (e *ErrorCounter) Record(errorType string) {
	e.total.Add(1)

	val, ok := e.errors[errorType]
	if !ok {
		val = &atomic.Int64{}
		e.errors[errorType] = val
	}
	val.Add(1)
}

func (e *ErrorCounter) Summary() map[string]int64 {
	e.mu.RLock()
	defer e.mu.RUnlock()

	summary := make(map[string]int64)
	for k, v := range e.errors {
		summary[k] = v.Load()
	}
	return summary
}

// NewChaosEngine creates a new chaos engine
func NewChaosEngine(config *ChaosConfig, logger *zap.Logger) *ChaosEngine {
	return &ChaosEngine{
		config: config,
		logger: logger,
		rand:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Start starts the chaos engine
func (c *ChaosEngine) Start(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.injectChaos()
		}
	}
}

// injectChaos injects random failures
func (c *ChaosEngine) injectChaos() {
	// Pod failures
	if c.rand.Float64() < c.config.PodFailureRate {
		c.logger.Debug("Injecting pod failure")
		// Would actually delete pods in real simulation
	}

	// Node failures
	if c.rand.Float64() < c.config.NodeFailureRate {
		c.logger.Debug("Injecting node failure")
		// Would mark nodes as unschedulable
	}

	// Network failures
	if c.rand.Float64() < c.config.NetworkFailureRate {
		c.logger.Debug("Injecting network failure")
		// Would add network delays
	}
}
