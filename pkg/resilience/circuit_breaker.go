// Package resilience implements fault tolerance patterns
// Circuit Breaker, Bulkhead, Retry, and Timeout patterns
package resilience

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// CIRCUIT BREAKER
// ============================================================================

// CircuitState represents the state of a circuit breaker
type CircuitState string

const (
	CircuitClosed   CircuitState = "closed"    // Normal operation
	CircuitOpen     CircuitState = "open"      // Failing, reject requests
	CircuitHalfOpen CircuitState = "half-open" // Testing if service recovered
)

// CircuitBreaker implements the circuit breaker pattern
// Prevents cascade failures by failing fast when a service is unhealthy
type CircuitBreaker struct {
	name string

	// Configuration
	config CircuitBreakerConfig

	// State
	state           CircuitState
	failures        int64
	successes       int64
	consecutiveFail int64
	lastFailureTime time.Time
	lastStateChange time.Time

	mu       sync.RWMutex
	counters *slidingWindowCounter

	// Callbacks
	onStateChange func(name string, from, to CircuitState)
}

// CircuitBreakerConfig configures a circuit breaker
type CircuitBreakerConfig struct {
	// Thresholds
	FailureThreshold    int     // Failures to trip circuit (default: 5)
	SuccessThreshold    int     // Successes to close circuit (default: 2)
	FailureRateThreshold float64 // Failure rate to trip (0-1, default: 0.5)

	// Timing
	Timeout       time.Duration // Timeout for requests (default: 30s)
	ResetTimeout  time.Duration // Time to wait before trying again (default: 60s)
	SamplingWindow time.Duration // Window for calculating failure rate (default: 60s)

	// Minimum samples before applying failure rate
	MinimumRequests int // Minimum requests before tripping (default: 10)
}

// DefaultCircuitBreakerConfig returns sensible defaults
func DefaultCircuitBreakerConfig() CircuitBreakerConfig {
	return CircuitBreakerConfig{
		FailureThreshold:     5,
		SuccessThreshold:     2,
		FailureRateThreshold: 0.5,
		Timeout:              30 * time.Second,
		ResetTimeout:         60 * time.Second,
		SamplingWindow:       60 * time.Second,
		MinimumRequests:      10,
	}
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(name string, config CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		name:            name,
		config:          config,
		state:           CircuitClosed,
		lastStateChange: time.Now(),
		counters:        newSlidingWindowCounter(config.SamplingWindow),
	}
}

// Execute runs a function through the circuit breaker
func (cb *CircuitBreaker) Execute(ctx context.Context, fn func(context.Context) error) error {
	// Check if circuit allows request
	if !cb.allowRequest() {
		return &CircuitOpenError{
			CircuitName: cb.name,
			State:       cb.State(),
			LastFailure: cb.lastFailureTime,
			RetryAfter:  cb.retryAfter(),
		}
	}

	// Create timeout context
	timeoutCtx, cancel := context.WithTimeout(ctx, cb.config.Timeout)
	defer cancel()

	// Execute the function
	done := make(chan error, 1)
	go func() {
		done <- fn(timeoutCtx)
	}()

	select {
	case err := <-done:
		if err != nil {
			cb.recordFailure()
			return err
		}
		cb.recordSuccess()
		return nil

	case <-timeoutCtx.Done():
		cb.recordFailure()
		return &TimeoutError{
			CircuitName: cb.name,
			Timeout:     cb.config.Timeout,
		}
	}
}

// allowRequest checks if a request should be allowed
func (cb *CircuitBreaker) allowRequest() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case CircuitClosed:
		return true

	case CircuitOpen:
		// Check if we should transition to half-open
		if time.Since(cb.lastStateChange) > cb.config.ResetTimeout {
			cb.setState(CircuitHalfOpen)
			return true
		}
		return false

	case CircuitHalfOpen:
		// Allow limited requests in half-open state
		return true

	default:
		return false
	}
}

// recordSuccess records a successful call
func (cb *CircuitBreaker) recordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.counters.RecordSuccess()
	atomic.AddInt64(&cb.successes, 1)
	atomic.StoreInt64(&cb.consecutiveFail, 0)

	if cb.state == CircuitHalfOpen {
		// Check if we have enough successes to close
		if int(atomic.LoadInt64(&cb.successes)) >= cb.config.SuccessThreshold {
			cb.setState(CircuitClosed)
			atomic.StoreInt64(&cb.successes, 0)
			atomic.StoreInt64(&cb.failures, 0)
		}
	}
}

// recordFailure records a failed call
func (cb *CircuitBreaker) recordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.counters.RecordFailure()
	atomic.AddInt64(&cb.failures, 1)
	atomic.AddInt64(&cb.consecutiveFail, 1)
	cb.lastFailureTime = time.Now()

	// Check if we should trip the circuit
	shouldTrip := false

	// Check consecutive failures
	if int(atomic.LoadInt64(&cb.consecutiveFail)) >= cb.config.FailureThreshold {
		shouldTrip = true
	}

	// Check failure rate
	total, failures := cb.counters.Counts()
	if total >= cb.config.MinimumRequests {
		failureRate := float64(failures) / float64(total)
		if failureRate >= cb.config.FailureRateThreshold {
			shouldTrip = true
		}
	}

	if shouldTrip && cb.state != CircuitOpen {
		cb.setState(CircuitOpen)
	}
}

// setState changes the circuit state
func (cb *CircuitBreaker) setState(state CircuitState) {
	oldState := cb.state
	cb.state = state
	cb.lastStateChange = time.Now()

	if cb.onStateChange != nil && oldState != state {
		go cb.onStateChange(cb.name, oldState, state)
	}
}

// State returns the current circuit state
func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// Stats returns circuit breaker statistics
func (cb *CircuitBreaker) Stats() CircuitBreakerStats {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	total, failures := cb.counters.Counts()
	failureRate := float64(0)
	if total > 0 {
		failureRate = float64(failures) / float64(total)
	}

	return CircuitBreakerStats{
		Name:            cb.name,
		State:           cb.state,
		TotalRequests:   total,
		Failures:        failures,
		FailureRate:     failureRate,
		ConsecutiveFail: int(atomic.LoadInt64(&cb.consecutiveFail)),
		LastFailure:     cb.lastFailureTime,
		LastStateChange: cb.lastStateChange,
	}
}

// retryAfter returns when to retry
func (cb *CircuitBreaker) retryAfter() time.Time {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.lastStateChange.Add(cb.config.ResetTimeout)
}

// OnStateChange sets a callback for state changes
func (cb *CircuitBreaker) OnStateChange(fn func(name string, from, to CircuitState)) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.onStateChange = fn
}

// CircuitBreakerStats contains circuit breaker statistics
type CircuitBreakerStats struct {
	Name            string
	State           CircuitState
	TotalRequests   int
	Failures        int
	FailureRate     float64
	ConsecutiveFail int
	LastFailure     time.Time
	LastStateChange time.Time
}

// ============================================================================
// ERRORS
// ============================================================================

// CircuitOpenError is returned when circuit is open
type CircuitOpenError struct {
	CircuitName string
	State       CircuitState
	LastFailure time.Time
	RetryAfter  time.Time
}

func (e *CircuitOpenError) Error() string {
	return fmt.Sprintf("circuit %s is %s (last failure: %v, retry after: %v)",
		e.CircuitName, e.State, e.LastFailure.Format(time.RFC3339), e.RetryAfter.Format(time.RFC3339))
}

// TimeoutError is returned when a request times out
type TimeoutError struct {
	CircuitName string
	Timeout     time.Duration
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("circuit %s request timed out after %v", e.CircuitName, e.Timeout)
}

// IsCircuitOpenError checks if an error is a circuit open error
func IsCircuitOpenError(err error) bool {
	var coe *CircuitOpenError
	return errors.As(err, &coe)
}

// IsTimeoutError checks if an error is a timeout error
func IsTimeoutError(err error) bool {
	var toe *TimeoutError
	return errors.As(err, &toe)
}

// ============================================================================
// SLIDING WINDOW COUNTER
// ============================================================================

type slidingWindowCounter struct {
	window   time.Duration
	buckets  []bucket
	mu       sync.Mutex
	lastTick time.Time
}

type bucket struct {
	success int
	failure int
	time    time.Time
}

func newSlidingWindowCounter(window time.Duration) *slidingWindowCounter {
	return &slidingWindowCounter{
		window:   window,
		buckets:  make([]bucket, 0, 60), // 1 bucket per second
		lastTick: time.Now(),
	}
}

func (c *slidingWindowCounter) RecordSuccess() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tick()
	if len(c.buckets) > 0 {
		c.buckets[len(c.buckets)-1].success++
	}
}

func (c *slidingWindowCounter) RecordFailure() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tick()
	if len(c.buckets) > 0 {
		c.buckets[len(c.buckets)-1].failure++
	}
}

func (c *slidingWindowCounter) Counts() (total, failures int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tick()

	cutoff := time.Now().Add(-c.window)
	for _, b := range c.buckets {
		if b.time.After(cutoff) {
			total += b.success + b.failure
			failures += b.failure
		}
	}
	return
}

func (c *slidingWindowCounter) tick() {
	now := time.Now()
	if now.Sub(c.lastTick) < time.Second {
		if len(c.buckets) == 0 {
			c.buckets = append(c.buckets, bucket{time: now})
		}
		return
	}

	// Add new bucket
	c.buckets = append(c.buckets, bucket{time: now})
	c.lastTick = now

	// Remove old buckets
	cutoff := now.Add(-c.window)
	newBuckets := make([]bucket, 0, len(c.buckets))
	for _, b := range c.buckets {
		if b.time.After(cutoff) {
			newBuckets = append(newBuckets, b)
		}
	}
	c.buckets = newBuckets
}

// ============================================================================
// CIRCUIT BREAKER REGISTRY
// ============================================================================

// CircuitBreakerRegistry manages multiple circuit breakers
type CircuitBreakerRegistry struct {
	breakers map[string]*CircuitBreaker
	mu       sync.RWMutex
	config   CircuitBreakerConfig
}

// NewCircuitBreakerRegistry creates a new registry
func NewCircuitBreakerRegistry(defaultConfig CircuitBreakerConfig) *CircuitBreakerRegistry {
	return &CircuitBreakerRegistry{
		breakers: make(map[string]*CircuitBreaker),
		config:   defaultConfig,
	}
}

// Get returns a circuit breaker by name, creating one if needed
func (r *CircuitBreakerRegistry) Get(name string) *CircuitBreaker {
	r.mu.RLock()
	cb, ok := r.breakers[name]
	r.mu.RUnlock()

	if ok {
		return cb
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Double-check after acquiring write lock
	if cb, ok = r.breakers[name]; ok {
		return cb
	}

	cb = NewCircuitBreaker(name, r.config)
	r.breakers[name] = cb
	return cb
}

// Stats returns stats for all circuit breakers
func (r *CircuitBreakerRegistry) Stats() map[string]CircuitBreakerStats {
	r.mu.RLock()
	defer r.mu.RUnlock()

	stats := make(map[string]CircuitBreakerStats, len(r.breakers))
	for name, cb := range r.breakers {
		stats[name] = cb.Stats()
	}
	return stats
}

// ============================================================================
// BULKHEAD
// ============================================================================

// Bulkhead implements the bulkhead pattern to limit concurrent requests
type Bulkhead struct {
	name       string
	maxConcurrent int
	semaphore  chan struct{}
	waiting    int64
	executing  int64
}

// NewBulkhead creates a new bulkhead
func NewBulkhead(name string, maxConcurrent int) *Bulkhead {
	return &Bulkhead{
		name:       name,
		maxConcurrent: maxConcurrent,
		semaphore:  make(chan struct{}, maxConcurrent),
	}
}

// Execute runs a function with bulkhead protection
func (b *Bulkhead) Execute(ctx context.Context, fn func(context.Context) error) error {
	atomic.AddInt64(&b.waiting, 1)
	defer atomic.AddInt64(&b.waiting, -1)

	select {
	case b.semaphore <- struct{}{}:
		// Acquired slot
		defer func() { <-b.semaphore }()
		atomic.AddInt64(&b.executing, 1)
		defer atomic.AddInt64(&b.executing, -1)
		return fn(ctx)

	case <-ctx.Done():
		return &BulkheadFullError{
			BulkheadName:  b.name,
			MaxConcurrent: b.maxConcurrent,
			Waiting:       int(atomic.LoadInt64(&b.waiting)),
		}
	}
}

// TryExecute attempts to execute without waiting
func (b *Bulkhead) TryExecute(ctx context.Context, fn func(context.Context) error) error {
	select {
	case b.semaphore <- struct{}{}:
		defer func() { <-b.semaphore }()
		atomic.AddInt64(&b.executing, 1)
		defer atomic.AddInt64(&b.executing, -1)
		return fn(ctx)

	default:
		return &BulkheadFullError{
			BulkheadName:  b.name,
			MaxConcurrent: b.maxConcurrent,
			Waiting:       int(atomic.LoadInt64(&b.waiting)),
		}
	}
}

// Stats returns bulkhead statistics
func (b *Bulkhead) Stats() BulkheadStats {
	return BulkheadStats{
		Name:          b.name,
		MaxConcurrent: b.maxConcurrent,
		Executing:     int(atomic.LoadInt64(&b.executing)),
		Waiting:       int(atomic.LoadInt64(&b.waiting)),
		Available:     b.maxConcurrent - int(atomic.LoadInt64(&b.executing)),
	}
}

// BulkheadStats contains bulkhead statistics
type BulkheadStats struct {
	Name          string
	MaxConcurrent int
	Executing     int
	Waiting       int
	Available     int
}

// BulkheadFullError is returned when bulkhead is full
type BulkheadFullError struct {
	BulkheadName  string
	MaxConcurrent int
	Waiting       int
}

func (e *BulkheadFullError) Error() string {
	return fmt.Sprintf("bulkhead %s is full (max: %d, waiting: %d)",
		e.BulkheadName, e.MaxConcurrent, e.Waiting)
}

// ============================================================================
// RETRY
// ============================================================================

// RetryConfig configures retry behavior
type RetryConfig struct {
	MaxAttempts     int
	InitialBackoff  time.Duration
	MaxBackoff      time.Duration
	BackoffMultiplier float64
	Jitter          float64 // 0-1, percentage of backoff to jitter
	RetryableErrors func(error) bool
}

// DefaultRetryConfig returns sensible defaults
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts:       3,
		InitialBackoff:    100 * time.Millisecond,
		MaxBackoff:        30 * time.Second,
		BackoffMultiplier: 2.0,
		Jitter:            0.1,
		RetryableErrors:   func(err error) bool { return true },
	}
}

// Retry executes a function with retry logic
func Retry(ctx context.Context, config RetryConfig, fn func(context.Context) error) error {
	var lastErr error
	backoff := config.InitialBackoff

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if error is retryable
		if config.RetryableErrors != nil && !config.RetryableErrors(err) {
			return err
		}

		// Check context
		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Last attempt, don't wait
		if attempt == config.MaxAttempts {
			break
		}

		// Wait with backoff
		select {
		case <-time.After(backoff):
			backoff = time.Duration(float64(backoff) * config.BackoffMultiplier)
			if backoff > config.MaxBackoff {
				backoff = config.MaxBackoff
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return fmt.Errorf("all %d attempts failed: %w", config.MaxAttempts, lastErr)
}

// ============================================================================
// COMBINED: RESILIENT CALL
// ============================================================================

// ResilientCallConfig combines circuit breaker, bulkhead, and retry
type ResilientCallConfig struct {
	CircuitBreaker *CircuitBreaker
	Bulkhead       *Bulkhead
	Retry          *RetryConfig
}

// ResilientCall executes a function with full resilience
func ResilientCall(ctx context.Context, config ResilientCallConfig, fn func(context.Context) error) error {
	// Wrap function with retry if configured
	callFn := fn
	if config.Retry != nil {
		callFn = func(ctx context.Context) error {
			return Retry(ctx, *config.Retry, fn)
		}
	}

	// Wrap with bulkhead if configured
	if config.Bulkhead != nil {
		innerFn := callFn
		callFn = func(ctx context.Context) error {
			return config.Bulkhead.Execute(ctx, innerFn)
		}
	}

	// Wrap with circuit breaker if configured
	if config.CircuitBreaker != nil {
		return config.CircuitBreaker.Execute(ctx, callFn)
	}

	return callFn(ctx)
}
