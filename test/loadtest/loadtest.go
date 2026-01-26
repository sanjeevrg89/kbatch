// Package loadtest provides load testing for Quantum HPC
// Supports 10K+ concurrent job submissions with detailed metrics
package loadtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// LOAD TEST CONFIGURATION
// ============================================================================

// Config configures the load test
type Config struct {
	// Target
	BaseURL string
	APIKey  string

	// Load parameters
	TotalJobs          int           // Total jobs to submit
	ConcurrentWorkers  int           // Number of concurrent workers
	RampUpDuration     time.Duration // Time to ramp up to full load
	TestDuration       time.Duration // Total test duration (0 = submit all jobs)
	RequestTimeout     time.Duration // Timeout per request

	// Job parameters
	JobTypes    []string // Types of jobs to submit
	GPURange    [2]int   // Min/max GPUs per job
	ScriptSizes []int    // Script sizes in bytes

	// Callbacks
	OnJobSubmitted func(jobID string, duration time.Duration)
	OnJobFailed    func(err error, duration time.Duration)
	OnProgress     func(stats *Stats)
}

// DefaultConfig returns production load test defaults
func DefaultConfig() *Config {
	return &Config{
		BaseURL:           "http://localhost:8080",
		TotalJobs:         10000,
		ConcurrentWorkers: 100,
		RampUpDuration:    30 * time.Second,
		TestDuration:      0, // Submit all jobs
		RequestTimeout:    30 * time.Second,
		JobTypes:          []string{"pytorch", "tensorflow", "mpi", "ray"},
		GPURange:          [2]int{1, 8},
		ScriptSizes:       []int{500, 1000, 2000, 5000},
	}
}

// ============================================================================
// STATS
// ============================================================================

// Stats contains load test statistics
type Stats struct {
	// Counters
	TotalSubmitted   int64
	TotalSucceeded   int64
	TotalFailed      int64
	TotalInFlight    int64

	// Timing
	StartTime        time.Time
	Duration         time.Duration
	AvgLatency       time.Duration
	P50Latency       time.Duration
	P95Latency       time.Duration
	P99Latency       time.Duration
	MinLatency       time.Duration
	MaxLatency       time.Duration

	// Throughput
	RequestsPerSec   float64
	SuccessRate      float64

	// Errors
	ErrorCounts      map[string]int64
	LastError        string
}

// ============================================================================
// LOAD TESTER
// ============================================================================

// LoadTester runs load tests against Quantum API
type LoadTester struct {
	config *Config
	client *http.Client

	// Stats
	stats      Stats
	latencies  []time.Duration
	latencyMu  sync.Mutex

	// Control
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	jobQueue   chan *jobRequest
	resultCh   chan *jobResult

	// Rate limiting for ramp-up
	rateLimiter *rateLimiter
}

type jobRequest struct {
	ID     int
	Script string
	Type   string
	GPUs   int
}

type jobResult struct {
	JobID    string
	Duration time.Duration
	Error    error
}

// NewLoadTester creates a new load tester
func NewLoadTester(config *Config) *LoadTester {
	if config == nil {
		config = DefaultConfig()
	}

	return &LoadTester{
		config: config,
		client: &http.Client{
			Timeout: config.RequestTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        config.ConcurrentWorkers * 2,
				MaxIdleConnsPerHost: config.ConcurrentWorkers * 2,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		stats: Stats{
			ErrorCounts: make(map[string]int64),
		},
		jobQueue: make(chan *jobRequest, config.ConcurrentWorkers*2),
		resultCh: make(chan *jobResult, config.ConcurrentWorkers*2),
	}
}

// Run runs the load test
func (lt *LoadTester) Run(ctx context.Context) (*Stats, error) {
	lt.ctx, lt.cancel = context.WithCancel(ctx)
	lt.stats.StartTime = time.Now()

	// Initialize rate limiter for ramp-up
	lt.rateLimiter = newRateLimiter(lt.config.ConcurrentWorkers, lt.config.RampUpDuration)

	// Start workers
	for i := 0; i < lt.config.ConcurrentWorkers; i++ {
		lt.wg.Add(1)
		go lt.worker(i)
	}

	// Start result collector
	lt.wg.Add(1)
	go lt.collectResults()

	// Start progress reporter
	lt.wg.Add(1)
	go lt.reportProgress()

	// Generate jobs
	lt.generateJobs()

	// Wait for all jobs to complete
	close(lt.jobQueue)
	lt.wg.Wait()
	close(lt.resultCh)

	// Calculate final stats
	lt.calculateFinalStats()

	return &lt.stats, nil
}

// Stop stops the load test
func (lt *LoadTester) Stop() {
	if lt.cancel != nil {
		lt.cancel()
	}
}

// GetStats returns current stats
func (lt *LoadTester) GetStats() *Stats {
	stats := lt.stats
	stats.Duration = time.Since(lt.stats.StartTime)
	return &stats
}

// ============================================================================
// WORKERS
// ============================================================================

func (lt *LoadTester) worker(id int) {
	defer lt.wg.Done()

	for {
		select {
		case <-lt.ctx.Done():
			return
		case job, ok := <-lt.jobQueue:
			if !ok {
				return
			}

			// Wait for rate limiter
			lt.rateLimiter.Wait(lt.ctx)

			// Submit job
			atomic.AddInt64(&lt.stats.TotalInFlight, 1)
			result := lt.submitJob(job)
			atomic.AddInt64(&lt.stats.TotalInFlight, -1)

			// Send result
			select {
			case lt.resultCh <- result:
			case <-lt.ctx.Done():
				return
			}
		}
	}
}

func (lt *LoadTester) submitJob(job *jobRequest) *jobResult {
	start := time.Now()

	// Build request body
	reqBody := map[string]interface{}{
		"script": job.Script,
		"name":   fmt.Sprintf("loadtest-job-%d", job.ID),
		"resources": map[string]interface{}{
			"gpus": job.GPUs,
		},
		"metadata": map[string]string{
			"loadtest":   "true",
			"loadtest_id": fmt.Sprintf("%d", job.ID),
		},
	}

	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(lt.ctx, "POST", lt.config.BaseURL+"/v1/jobs", bytes.NewReader(body))
	if err != nil {
		return &jobResult{Error: err, Duration: time.Since(start)}
	}

	req.Header.Set("Content-Type", "application/json")
	if lt.config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+lt.config.APIKey)
	}

	resp, err := lt.client.Do(req)
	if err != nil {
		return &jobResult{Error: err, Duration: time.Since(start)}
	}
	defer resp.Body.Close()

	duration := time.Since(start)

	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return &jobResult{
			Error:    fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(bodyBytes)),
			Duration: duration,
		}
	}

	var respBody struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&respBody)

	return &jobResult{
		JobID:    respBody.ID,
		Duration: duration,
	}
}

func (lt *LoadTester) generateJobs() {
	for i := 0; i < lt.config.TotalJobs; i++ {
		select {
		case <-lt.ctx.Done():
			return
		default:
		}

		job := &jobRequest{
			ID:     i,
			Type:   lt.config.JobTypes[rand.Intn(len(lt.config.JobTypes))],
			GPUs:   lt.config.GPURange[0] + rand.Intn(lt.config.GPURange[1]-lt.config.GPURange[0]+1),
			Script: generateScript(lt.config.ScriptSizes[rand.Intn(len(lt.config.ScriptSizes))]),
		}

		lt.jobQueue <- job
	}
}

func (lt *LoadTester) collectResults() {
	defer lt.wg.Done()

	for result := range lt.resultCh {
		atomic.AddInt64(&lt.stats.TotalSubmitted, 1)

		if result.Error != nil {
			atomic.AddInt64(&lt.stats.TotalFailed, 1)

			// Track error types
			errKey := result.Error.Error()
			if len(errKey) > 50 {
				errKey = errKey[:50]
			}
			lt.latencyMu.Lock()
			lt.stats.ErrorCounts[errKey]++
			lt.stats.LastError = result.Error.Error()
			lt.latencyMu.Unlock()

			if lt.config.OnJobFailed != nil {
				lt.config.OnJobFailed(result.Error, result.Duration)
			}
		} else {
			atomic.AddInt64(&lt.stats.TotalSucceeded, 1)

			// Record latency
			lt.latencyMu.Lock()
			lt.latencies = append(lt.latencies, result.Duration)
			lt.latencyMu.Unlock()

			if lt.config.OnJobSubmitted != nil {
				lt.config.OnJobSubmitted(result.JobID, result.Duration)
			}
		}
	}
}

func (lt *LoadTester) reportProgress() {
	defer lt.wg.Done()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-lt.ctx.Done():
			return
		case <-ticker.C:
			if lt.config.OnProgress != nil {
				lt.config.OnProgress(lt.GetStats())
			}
		}
	}
}

func (lt *LoadTester) calculateFinalStats() {
	lt.stats.Duration = time.Since(lt.stats.StartTime)

	// Calculate throughput
	if lt.stats.Duration.Seconds() > 0 {
		lt.stats.RequestsPerSec = float64(lt.stats.TotalSubmitted) / lt.stats.Duration.Seconds()
	}

	// Calculate success rate
	if lt.stats.TotalSubmitted > 0 {
		lt.stats.SuccessRate = float64(lt.stats.TotalSucceeded) / float64(lt.stats.TotalSubmitted)
	}

	// Calculate latency percentiles
	lt.latencyMu.Lock()
	defer lt.latencyMu.Unlock()

	if len(lt.latencies) == 0 {
		return
	}

	// Sort latencies
	sorted := make([]time.Duration, len(lt.latencies))
	copy(sorted, lt.latencies)
	sortDurations(sorted)

	lt.stats.MinLatency = sorted[0]
	lt.stats.MaxLatency = sorted[len(sorted)-1]
	lt.stats.P50Latency = sorted[len(sorted)*50/100]
	lt.stats.P95Latency = sorted[len(sorted)*95/100]
	lt.stats.P99Latency = sorted[len(sorted)*99/100]

	// Calculate average
	var total time.Duration
	for _, d := range sorted {
		total += d
	}
	lt.stats.AvgLatency = total / time.Duration(len(sorted))
}

// ============================================================================
// HELPERS
// ============================================================================

func generateScript(size int) string {
	script := `#!/bin/bash
#SBATCH --job-name=loadtest
#SBATCH --gpus=4
#SBATCH --nodes=1

python train.py --epochs=10
`
	// Pad to desired size
	for len(script) < size {
		script += "# padding\n"
	}
	return script[:size]
}

func sortDurations(d []time.Duration) {
	for i := 0; i < len(d); i++ {
		for j := i + 1; j < len(d); j++ {
			if d[j] < d[i] {
				d[i], d[j] = d[j], d[i]
			}
		}
	}
}

// ============================================================================
// RATE LIMITER
// ============================================================================

type rateLimiter struct {
	maxRate    int
	rampUp     time.Duration
	startTime  time.Time
	tokens     chan struct{}
	stopCh     chan struct{}
}

func newRateLimiter(maxRate int, rampUp time.Duration) *rateLimiter {
	rl := &rateLimiter{
		maxRate:   maxRate,
		rampUp:    rampUp,
		startTime: time.Now(),
		tokens:    make(chan struct{}, maxRate),
		stopCh:    make(chan struct{}),
	}

	// Fill initial tokens
	for i := 0; i < maxRate; i++ {
		rl.tokens <- struct{}{}
	}

	// Start token refiller
	go rl.refill()

	return rl
}

func (rl *rateLimiter) Wait(ctx context.Context) {
	select {
	case <-rl.tokens:
	case <-ctx.Done():
	}
}

func (rl *rateLimiter) refill() {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-rl.stopCh:
			return
		case <-ticker.C:
			// Calculate current rate based on ramp-up
			elapsed := time.Since(rl.startTime)
			rampFactor := float64(1)
			if elapsed < rl.rampUp {
				rampFactor = float64(elapsed) / float64(rl.rampUp)
			}
			currentRate := int(float64(rl.maxRate) * rampFactor)
			if currentRate < 1 {
				currentRate = 1
			}

			// Refill tokens
			for i := 0; i < currentRate/100; i++ {
				select {
				case rl.tokens <- struct{}{}:
				default:
				}
			}
		}
	}
}

func (rl *rateLimiter) Stop() {
	close(rl.stopCh)
}

// ============================================================================
// CLI RUNNER
// ============================================================================

// RunCLI runs the load test from command line
func RunCLI(baseURL string, totalJobs, concurrency int, apiKey string) {
	config := DefaultConfig()
	config.BaseURL = baseURL
	config.TotalJobs = totalJobs
	config.ConcurrentWorkers = concurrency
	config.APIKey = apiKey

	config.OnProgress = func(stats *Stats) {
		fmt.Printf("\rProgress: %d/%d (%.1f%%) | Success: %.1f%% | Throughput: %.1f req/s | p99: %v",
			stats.TotalSubmitted, config.TotalJobs,
			float64(stats.TotalSubmitted)*100/float64(config.TotalJobs),
			stats.SuccessRate*100,
			stats.RequestsPerSec,
			stats.P99Latency,
		)
	}

	lt := NewLoadTester(config)
	fmt.Printf("Starting load test: %d jobs with %d workers\n", totalJobs, concurrency)
	fmt.Printf("Target: %s\n\n", baseURL)

	stats, err := lt.Run(context.Background())
	if err != nil {
		fmt.Printf("\nError: %v\n", err)
		return
	}

	fmt.Printf("\n\n=== LOAD TEST RESULTS ===\n")
	fmt.Printf("Duration:        %v\n", stats.Duration)
	fmt.Printf("Total Submitted: %d\n", stats.TotalSubmitted)
	fmt.Printf("Total Succeeded: %d\n", stats.TotalSucceeded)
	fmt.Printf("Total Failed:    %d\n", stats.TotalFailed)
	fmt.Printf("Success Rate:    %.2f%%\n", stats.SuccessRate*100)
	fmt.Printf("Throughput:      %.2f req/s\n", stats.RequestsPerSec)
	fmt.Printf("\nLatency:\n")
	fmt.Printf("  Min: %v\n", stats.MinLatency)
	fmt.Printf("  Avg: %v\n", stats.AvgLatency)
	fmt.Printf("  p50: %v\n", stats.P50Latency)
	fmt.Printf("  p95: %v\n", stats.P95Latency)
	fmt.Printf("  p99: %v\n", stats.P99Latency)
	fmt.Printf("  Max: %v\n", stats.MaxLatency)

	if len(stats.ErrorCounts) > 0 {
		fmt.Printf("\nErrors:\n")
		for err, count := range stats.ErrorCounts {
			fmt.Printf("  %s: %d\n", err, count)
		}
	}
}

// ============================================================================
// INFERENCE LOAD TESTER (Continuous Service Testing - NOT Jobs)
// ============================================================================

// InferenceConfig configures inference load testing
type InferenceConfig struct {
	// Target
	InferenceURL string // e.g., https://llama-serve.example.com/v1/completions
	APIKey       string

	// Load parameters
	RequestsPerSecond  int           // Target RPS
	Duration           time.Duration // How long to run
	ConcurrentClients  int           // Number of concurrent connections
	RequestTimeout     time.Duration

	// Request parameters
	Model       string   // Model name
	Prompts     []string // Sample prompts to use
	MaxTokens   int      // Max tokens per request
	Stream      bool     // Use streaming responses

	// Callbacks
	OnRequest  func(latency time.Duration, tokens int, err error)
	OnProgress func(stats *InferenceStats)
}

// InferenceStats contains inference load test statistics
type InferenceStats struct {
	// Counters
	TotalRequests   int64
	TotalSucceeded  int64
	TotalFailed     int64
	TotalTokens     int64

	// Timing
	StartTime       time.Time
	Duration        time.Duration
	AvgLatency      time.Duration
	P50Latency      time.Duration
	P95Latency      time.Duration
	P99Latency      time.Duration
	MinLatency      time.Duration
	MaxLatency      time.Duration

	// TTFT (Time to First Token) for streaming
	AvgTTFT         time.Duration
	P50TTFT         time.Duration
	P99TTFT         time.Duration

	// Throughput
	RequestsPerSec  float64
	TokensPerSec    float64
	SuccessRate     float64

	// Errors
	ErrorCounts     map[string]int64
}

// DefaultInferenceConfig returns default inference load test config
func DefaultInferenceConfig() *InferenceConfig {
	return &InferenceConfig{
		InferenceURL:      "http://localhost:8000/v1/completions",
		RequestsPerSecond: 100,
		Duration:          5 * time.Minute,
		ConcurrentClients: 50,
		RequestTimeout:    30 * time.Second,
		Model:             "llama-2-70b",
		Prompts: []string{
			"Explain quantum computing in simple terms.",
			"Write a Python function to sort a list.",
			"What are the benefits of Kubernetes for ML workloads?",
			"Describe the difference between training and inference.",
		},
		MaxTokens: 256,
		Stream:    true,
	}
}

// InferenceLoadTester tests inference endpoints (Services, not Jobs)
type InferenceLoadTester struct {
	config    *InferenceConfig
	client    *http.Client
	stats     InferenceStats
	latencies []time.Duration
	ttfts     []time.Duration
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewInferenceLoadTester creates a new inference load tester
func NewInferenceLoadTester(config *InferenceConfig) *InferenceLoadTester {
	if config == nil {
		config = DefaultInferenceConfig()
	}

	return &InferenceLoadTester{
		config: config,
		client: &http.Client{
			Timeout: config.RequestTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        config.ConcurrentClients * 2,
				MaxIdleConnsPerHost: config.ConcurrentClients * 2,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		stats: InferenceStats{
			ErrorCounts: make(map[string]int64),
		},
	}
}

// Run runs the inference load test
func (lt *InferenceLoadTester) Run(ctx context.Context) (*InferenceStats, error) {
	lt.ctx, lt.cancel = context.WithTimeout(ctx, lt.config.Duration)
	lt.stats.StartTime = time.Now()

	var wg sync.WaitGroup

	// Calculate delay between requests to hit target RPS
	delay := time.Second / time.Duration(lt.config.RequestsPerSecond)

	// Start request generator
	requestCh := make(chan struct{}, lt.config.ConcurrentClients*2)

	// Request generator goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(delay)
		defer ticker.Stop()

		for {
			select {
			case <-lt.ctx.Done():
				close(requestCh)
				return
			case <-ticker.C:
				select {
				case requestCh <- struct{}{}:
				default:
					// Drop if channel full (back pressure)
				}
			}
		}
	}()

	// Start workers
	for i := 0; i < lt.config.ConcurrentClients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range requestCh {
				lt.sendInferenceRequest()
			}
		}()
	}

	// Progress reporter
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-lt.ctx.Done():
				return
			case <-ticker.C:
				if lt.config.OnProgress != nil {
					lt.config.OnProgress(lt.GetStats())
				}
			}
		}
	}()

	wg.Wait()
	lt.calculateFinalStats()

	return &lt.stats, nil
}

func (lt *InferenceLoadTester) sendInferenceRequest() {
	start := time.Now()

	// Pick random prompt
	prompt := lt.config.Prompts[rand.Intn(len(lt.config.Prompts))]

	// Build OpenAI-compatible request
	reqBody := map[string]interface{}{
		"model":      lt.config.Model,
		"prompt":     prompt,
		"max_tokens": lt.config.MaxTokens,
		"stream":     lt.config.Stream,
	}

	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(lt.ctx, "POST", lt.config.InferenceURL, bytes.NewReader(body))
	if err != nil {
		lt.recordError(err, time.Since(start))
		return
	}

	req.Header.Set("Content-Type", "application/json")
	if lt.config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+lt.config.APIKey)
	}

	resp, err := lt.client.Do(req)
	if err != nil {
		lt.recordError(err, time.Since(start))
		return
	}
	defer resp.Body.Close()

	latency := time.Since(start)

	if resp.StatusCode >= 400 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		lt.recordError(fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(bodyBytes)), latency)
		return
	}

	// Parse response to get token count
	var respBody struct {
		Usage struct {
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	json.NewDecoder(resp.Body).Decode(&respBody)

	tokens := respBody.Usage.CompletionTokens
	if tokens == 0 {
		tokens = lt.config.MaxTokens / 2 // Estimate if not provided
	}

	lt.recordSuccess(latency, tokens)
}

func (lt *InferenceLoadTester) recordSuccess(latency time.Duration, tokens int) {
	atomic.AddInt64(&lt.stats.TotalRequests, 1)
	atomic.AddInt64(&lt.stats.TotalSucceeded, 1)
	atomic.AddInt64(&lt.stats.TotalTokens, int64(tokens))

	lt.mu.Lock()
	lt.latencies = append(lt.latencies, latency)
	lt.mu.Unlock()

	if lt.config.OnRequest != nil {
		lt.config.OnRequest(latency, tokens, nil)
	}
}

func (lt *InferenceLoadTester) recordError(err error, latency time.Duration) {
	atomic.AddInt64(&lt.stats.TotalRequests, 1)
	atomic.AddInt64(&lt.stats.TotalFailed, 1)

	errKey := err.Error()
	if len(errKey) > 50 {
		errKey = errKey[:50]
	}

	lt.mu.Lock()
	lt.stats.ErrorCounts[errKey]++
	lt.mu.Unlock()

	if lt.config.OnRequest != nil {
		lt.config.OnRequest(latency, 0, err)
	}
}

func (lt *InferenceLoadTester) calculateFinalStats() {
	lt.stats.Duration = time.Since(lt.stats.StartTime)

	// Throughput
	if lt.stats.Duration.Seconds() > 0 {
		lt.stats.RequestsPerSec = float64(lt.stats.TotalRequests) / lt.stats.Duration.Seconds()
		lt.stats.TokensPerSec = float64(lt.stats.TotalTokens) / lt.stats.Duration.Seconds()
	}

	// Success rate
	if lt.stats.TotalRequests > 0 {
		lt.stats.SuccessRate = float64(lt.stats.TotalSucceeded) / float64(lt.stats.TotalRequests)
	}

	// Latency percentiles
	lt.mu.Lock()
	defer lt.mu.Unlock()

	if len(lt.latencies) == 0 {
		return
	}

	sorted := make([]time.Duration, len(lt.latencies))
	copy(sorted, lt.latencies)
	sortDurations(sorted)

	lt.stats.MinLatency = sorted[0]
	lt.stats.MaxLatency = sorted[len(sorted)-1]
	lt.stats.P50Latency = sorted[len(sorted)*50/100]
	lt.stats.P95Latency = sorted[len(sorted)*95/100]
	lt.stats.P99Latency = sorted[len(sorted)*99/100]

	var total time.Duration
	for _, d := range sorted {
		total += d
	}
	lt.stats.AvgLatency = total / time.Duration(len(sorted))
}

// GetStats returns current stats
func (lt *InferenceLoadTester) GetStats() *InferenceStats {
	stats := lt.stats
	stats.Duration = time.Since(lt.stats.StartTime)
	if stats.Duration.Seconds() > 0 {
		stats.RequestsPerSec = float64(stats.TotalRequests) / stats.Duration.Seconds()
		stats.TokensPerSec = float64(stats.TotalTokens) / stats.Duration.Seconds()
	}
	return &stats
}

// Stop stops the inference load test
func (lt *InferenceLoadTester) Stop() {
	if lt.cancel != nil {
		lt.cancel()
	}
}

// RunInferenceCLI runs inference load test from CLI
func RunInferenceCLI(inferenceURL string, rps int, duration time.Duration, model, apiKey string) {
	config := DefaultInferenceConfig()
	config.InferenceURL = inferenceURL
	config.RequestsPerSecond = rps
	config.Duration = duration
	config.Model = model
	config.APIKey = apiKey

	config.OnProgress = func(stats *InferenceStats) {
		fmt.Printf("\rRequests: %d | Success: %.1f%% | RPS: %.1f | Tokens/s: %.1f | p99: %v",
			stats.TotalRequests,
			stats.SuccessRate*100,
			stats.RequestsPerSec,
			stats.TokensPerSec,
			stats.P99Latency,
		)
	}

	lt := NewInferenceLoadTester(config)
	fmt.Printf("Starting INFERENCE load test: %d RPS for %v\n", rps, duration)
	fmt.Printf("Target: %s\n", inferenceURL)
	fmt.Printf("Model: %s\n\n", model)

	stats, err := lt.Run(context.Background())
	if err != nil {
		fmt.Printf("\nError: %v\n", err)
		return
	}

	fmt.Printf("\n\n=== INFERENCE LOAD TEST RESULTS ===\n")
	fmt.Printf("Duration:         %v\n", stats.Duration)
	fmt.Printf("Total Requests:   %d\n", stats.TotalRequests)
	fmt.Printf("Total Succeeded:  %d\n", stats.TotalSucceeded)
	fmt.Printf("Total Failed:     %d\n", stats.TotalFailed)
	fmt.Printf("Success Rate:     %.2f%%\n", stats.SuccessRate*100)
	fmt.Printf("\nThroughput:\n")
	fmt.Printf("  Requests/s:     %.2f\n", stats.RequestsPerSec)
	fmt.Printf("  Tokens/s:       %.2f\n", stats.TokensPerSec)
	fmt.Printf("  Total Tokens:   %d\n", stats.TotalTokens)
	fmt.Printf("\nLatency:\n")
	fmt.Printf("  Min: %v\n", stats.MinLatency)
	fmt.Printf("  Avg: %v\n", stats.AvgLatency)
	fmt.Printf("  p50: %v\n", stats.P50Latency)
	fmt.Printf("  p95: %v\n", stats.P95Latency)
	fmt.Printf("  p99: %v\n", stats.P99Latency)
	fmt.Printf("  Max: %v\n", stats.MaxLatency)

	if len(stats.ErrorCounts) > 0 {
		fmt.Printf("\nErrors:\n")
		for err, count := range stats.ErrorCounts {
			fmt.Printf("  %s: %d\n", err, count)
		}
	}
}
