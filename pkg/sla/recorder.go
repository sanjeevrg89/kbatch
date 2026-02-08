package sla

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
)

// Recorder records SLI (Service Level Indicator) metrics
type Recorder struct {
	redisClient *redis.Client
	logger      *zap.Logger
	mu          sync.RWMutex

	// In-memory fallback
	memoryStore *MemoryStore
}

// RecorderConfig configures the metrics recorder
type RecorderConfig struct {
	RedisClient *redis.Client
	Logger      *zap.Logger
}

// MemoryStore provides in-memory metric storage
type MemoryStore struct {
	latencySamples      []LatencySample
	successRecords      []SuccessRecord
	errorRecords        []ErrorRecord
	availabilityRecords []AvailabilityRecord
	throughputRecords   []ThroughputRecord
	mu                  sync.RWMutex
}

// LatencySample represents a single latency measurement
type LatencySample struct {
	Timestamp   time.Time `json:"timestamp"`
	Duration    time.Duration `json:"duration"`
	Operation   string   `json:"operation"` // submit_job, cancel_job, etc.
	Labels      map[string]string `json:"labels,omitempty"`
}

// SuccessRecord represents a job completion record
type SuccessRecord struct {
	Timestamp   time.Time `json:"timestamp"`
	JobID       string   `json:"jobId"`
	Success     bool     `json:"success"`
	Reason      string   `json:"reason,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// ErrorRecord represents an error occurrence
type ErrorRecord struct {
	Timestamp   time.Time `json:"timestamp"`
	ErrorType   string   `json:"errorType"`
	ErrorCode   string   `json:"errorCode"`
	Message     string   `json:"message"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// AvailabilityRecord represents uptime/downtime
type AvailabilityRecord struct {
	Timestamp   time.Time `json:"timestamp"`
	Available   bool     `json:"available"`
	System      string   `json:"system"` // scheduler, api, controller
	Labels      map[string]string `json:"labels,omitempty"`
}

// ThroughputRecord represents throughput measurement
type ThroughputRecord struct {
	Timestamp       time.Time `json:"timestamp"`
	RequestCount    int64    `json:"requestCount"`
	Duration        time.Duration `json:"duration"`
	Operation       string   `json:"operation"`
	Labels          map[string]string `json:"labels,omitempty"`
}

// NewRecorder creates a new metrics recorder
func NewRecorder(cfg *RecorderConfig) (*Recorder, error) {
	if cfg.Logger == nil {
		logger, err := zap.NewProduction()
		if err != nil {
			return nil, fmt.Errorf("failed to create logger: %w", err)
		}
		cfg.Logger = logger
	}

	return &Recorder{
		redisClient: cfg.RedisClient,
		logger:      cfg.Logger,
		memoryStore: &MemoryStore{
			latencySamples:      make([]LatencySample, 0, 10000),
			successRecords:      make([]SuccessRecord, 0, 10000),
			errorRecords:        make([]ErrorRecord, 0, 10000),
			availabilityRecords: make([]AvailabilityRecord, 0, 10000),
			throughputRecords:   make([]ThroughputRecord, 0, 10000),
		},
	}, nil
}

// RecordLatency records a latency measurement
func (r *Recorder) RecordLatency(ctx context.Context, duration time.Duration, operation string, labels map[string]string) error {
	sample := LatencySample{
		Timestamp: time.Now(),
		Duration:  duration,
		Operation: operation,
		Labels:    labels,
	}

	// Store in Redis
	if r.redisClient != nil {
		key := fmt.Sprintf("sla:latency:%s", operation)
		data, err := json.Marshal(sample)
		if err != nil {
			return fmt.Errorf("failed to marshal latency: %w", err)
		}

		// Add to sorted set with timestamp as score
		if err := r.redisClient.ZAdd(ctx, key, &redis.Z{
			Score:  float64(sample.Timestamp.Unix()),
			Member: data,
		}).Err(); err != nil {
			r.logger.Warn("Failed to store latency in Redis", zap.Error(err))
		}

		// Expire old data (keep 30 days)
		if err := r.redisClient.Expire(ctx, key, 30*24*time.Hour).Err(); err != nil {
			r.logger.Warn("Failed to set expiry", zap.Error(err))
		}
	}

	// Store in memory
	r.memoryStore.mu.Lock()
	r.memoryStore.latencySamples = append(r.memoryStore.latencySamples, sample)
	// Keep only last 10000 samples in memory
	if len(r.memoryStore.latencySamples) > 10000 {
		r.memoryStore.latencySamples = r.memoryStore.latencySamples[len(r.memoryStore.latencySamples)-10000:]
	}
	r.memoryStore.mu.Unlock()

	r.logger.Debug("Recorded latency",
		zap.Duration("duration", duration),
		zap.String("operation", operation),
	)

	return nil
}

// RecordJobOutcome records a job completion outcome
func (r *Recorder) RecordJobOutcome(ctx context.Context, jobID string, success bool, reason string, labels map[string]string) error {
	record := SuccessRecord{
		Timestamp: time.Now(),
		JobID:     jobID,
		Success:   success,
		Reason:    reason,
		Labels:    labels,
	}

	// Store in Redis
	if r.redisClient != nil {
		key := "sla:jobs:outcomes"
		data, err := json.Marshal(record)
		if err != nil {
			return fmt.Errorf("failed to marshal outcome: %w", err)
		}

		if err := r.redisClient.ZAdd(ctx, key, &redis.Z{
			Score:  float64(record.Timestamp.Unix()),
			Member: data,
		}).Err(); err != nil {
			r.logger.Warn("Failed to store outcome in Redis", zap.Error(err))
		}

		if err := r.redisClient.Expire(ctx, key, 30*24*time.Hour).Err(); err != nil {
			r.logger.Warn("Failed to set expiry", zap.Error(err))
		}
	}

	// Store in memory
	r.memoryStore.mu.Lock()
	r.memoryStore.successRecords = append(r.memoryStore.successRecords, record)
	if len(r.memoryStore.successRecords) > 10000 {
		r.memoryStore.successRecords = r.memoryStore.successRecords[len(r.memoryStore.successRecords)-10000:]
	}
	r.memoryStore.mu.Unlock()

	r.logger.Debug("Recorded job outcome",
		zap.String("job_id", jobID),
		zap.Bool("success", success),
	)

	return nil
}

// RecordError records an error occurrence
func (r *Recorder) RecordError(ctx context.Context, errorType, errorCode, message string, labels map[string]string) error {
	record := ErrorRecord{
		Timestamp: time.Now(),
		ErrorType: errorType,
		ErrorCode: errorCode,
		Message:   message,
		Labels:    labels,
	}

	// Store in Redis
	if r.redisClient != nil {
		key := fmt.Sprintf("sla:errors:%s", errorType)
		data, err := json.Marshal(record)
		if err != nil {
			return fmt.Errorf("failed to marshal error: %w", err)
		}

		if err := r.redisClient.ZAdd(ctx, key, &redis.Z{
			Score:  float64(record.Timestamp.Unix()),
			Member: data,
		}).Err(); err != nil {
			r.logger.Warn("Failed to store error in Redis", zap.Error(err))
		}

		if err := r.redisClient.Expire(ctx, key, 30*24*time.Hour).Err(); err != nil {
			r.logger.Warn("Failed to set expiry", zap.Error(err))
		}
	}

	// Store in memory
	r.memoryStore.mu.Lock()
	r.memoryStore.errorRecords = append(r.memoryStore.errorRecords, record)
	if len(r.memoryStore.errorRecords) > 10000 {
		r.memoryStore.errorRecords = r.memoryStore.errorRecords[len(r.memoryStore.errorRecords)-10000:]
	}
	r.memoryStore.mu.Unlock()

	r.logger.Debug("Recorded error",
		zap.String("type", errorType),
		zap.String("code", errorCode),
	)

	return nil
}

// RecordAvailability records system availability
func (r *Recorder) RecordAvailability(ctx context.Context, system string, available bool, labels map[string]string) error {
	record := AvailabilityRecord{
		Timestamp: time.Now(),
		Available: available,
		System:    system,
		Labels:    labels,
	}

	// Store in Redis
	if r.redisClient != nil {
		key := fmt.Sprintf("sla:availability:%s", system)
		data, err := json.Marshal(record)
		if err != nil {
			return fmt.Errorf("failed to marshal availability: %w", err)
		}

		if err := r.redisClient.ZAdd(ctx, key, &redis.Z{
			Score:  float64(record.Timestamp.Unix()),
			Member: data,
		}).Err(); err != nil {
			r.logger.Warn("Failed to store availability in Redis", zap.Error(err))
		}

		if err := r.redisClient.Expire(ctx, key, 30*24*time.Hour).Err(); err != nil {
			r.logger.Warn("Failed to set expiry", zap.Error(err))
		}
	}

	// Store in memory
	r.memoryStore.mu.Lock()
	r.memoryStore.availabilityRecords = append(r.memoryStore.availabilityRecords, record)
	if len(r.memoryStore.availabilityRecords) > 10000 {
		r.memoryStore.availabilityRecords = r.memoryStore.availabilityRecords[len(r.memoryStore.availabilityRecords)-10000:]
	}
	r.memoryStore.mu.Unlock()

	r.logger.Debug("Recorded availability",
		zap.String("system", system),
		zap.Bool("available", available),
	)

	return nil
}

// RecordThroughput records throughput metrics
func (r *Recorder) RecordThroughput(ctx context.Context, operation string, requestCount int64, duration time.Duration, labels map[string]string) error {
	record := ThroughputRecord{
		Timestamp:    time.Now(),
		RequestCount: requestCount,
		Duration:     duration,
		Operation:    operation,
		Labels:       labels,
	}

	// Store in Redis
	if r.redisClient != nil {
		key := fmt.Sprintf("sla:throughput:%s", operation)
		data, err := json.Marshal(record)
		if err != nil {
			return fmt.Errorf("failed to marshal throughput: %w", err)
		}

		if err := r.redisClient.ZAdd(ctx, key, &redis.Z{
			Score:  float64(record.Timestamp.Unix()),
			Member: data,
		}).Err(); err != nil {
			r.logger.Warn("Failed to store throughput in Redis", zap.Error(err))
		}

		if err := r.redisClient.Expire(ctx, key, 30*24*time.Hour).Err(); err != nil {
			r.logger.Warn("Failed to set expiry", zap.Error(err))
		}
	}

	// Store in memory
	r.memoryStore.mu.Lock()
	r.memoryStore.throughputRecords = append(r.memoryStore.throughputRecords, record)
	if len(r.memoryStore.throughputRecords) > 10000 {
		r.memoryStore.throughputRecords = r.memoryStore.throughputRecords[len(r.memoryStore.throughputRecords)-10000:]
	}
	r.memoryStore.mu.Unlock()

	r.logger.Debug("Recorded throughput",
		zap.String("operation", operation),
		zap.Int64("count", requestCount),
		zap.Duration("duration", duration),
	)

	return nil
}

// GetAggregatedMetrics retrieves aggregated metrics for a time window
func (r *Recorder) GetAggregatedMetrics(ctx context.Context, metricType MetricType, window MeasurementWindow) (*SLIMetrics, error) {
	now := time.Now()
	startTime := now.Add(-window.Duration)

	metrics := &SLIMetrics{
		Timestamp: now,
		Window:    window,
	}

	switch metricType {
	case MetricLatency:
		latency, err := r.getLatencyMetrics(ctx, startTime, now)
		if err != nil {
			return nil, fmt.Errorf("failed to get latency metrics: %w", err)
		}
		metrics.Latency = latency

	case MetricAvailability:
		availability, err := r.getAvailabilityMetrics(ctx, startTime, now)
		if err != nil {
			return nil, fmt.Errorf("failed to get availability metrics: %w", err)
		}
		metrics.Availability = availability

	case MetricSuccessRate:
		successRate, err := r.getSuccessRateMetrics(ctx, startTime, now)
		if err != nil {
			return nil, fmt.Errorf("failed to get success rate metrics: %w", err)
		}
		metrics.SuccessRate = successRate

	case MetricErrorRate:
		errorRate, err := r.getErrorRateMetrics(ctx, startTime, now)
		if err != nil {
			return nil, fmt.Errorf("failed to get error rate metrics: %w", err)
		}
		metrics.ErrorRate = errorRate

	case MetricThroughput:
		throughput, err := r.getThroughputMetrics(ctx, startTime, now)
		if err != nil {
			return nil, fmt.Errorf("failed to get throughput metrics: %w", err)
		}
		metrics.Throughput = throughput
	}

	return metrics, nil
}

// getLatencyMetrics retrieves and aggregates latency metrics
func (r *Recorder) getLatencyMetrics(ctx context.Context, startTime, endTime time.Time) (*LatencyMetric, error) {
	var samples []time.Duration

	// Try Redis first
	if r.redisClient != nil {
		operations := []string{"submit_job", "cancel_job", "get_job", "list_jobs"}

		for _, op := range operations {
			key := fmt.Sprintf("sla:latency:%s", op)
			results, err := r.redisClient.ZRangeByScore(ctx, key, &redis.ZRangeBy{
				Min: fmt.Sprintf("%d", startTime.Unix()),
				Max: fmt.Sprintf("%d", endTime.Unix()),
			}).Result()
			if err != nil {
				r.logger.Warn("Failed to get latency from Redis", zap.Error(err))
				continue
			}

			for _, result := range results {
				var sample LatencySample
				if err := json.Unmarshal([]byte(result), &sample); err != nil {
					continue
				}
				samples = append(samples, sample.Duration)
			}
		}
	}

	// Fall back to memory store
	if len(samples) == 0 {
		r.memoryStore.mu.RLock()
		for _, sample := range r.memoryStore.latencySamples {
			if sample.Timestamp.After(startTime) && sample.Timestamp.Before(endTime) {
				samples = append(samples, sample.Duration)
			}
		}
		r.memoryStore.mu.RUnlock()
	}

	if len(samples) == 0 {
		return &LatencyMetric{}, nil
	}

	// Calculate percentiles
	return calculatePercentiles(samples), nil
}

// getAvailabilityMetrics retrieves and aggregates availability metrics
func (r *Recorder) getAvailabilityMetrics(ctx context.Context, startTime, endTime time.Time) (*AvailabilityMetric, error) {
	var records []AvailabilityRecord

	// Try Redis first
	if r.redisClient != nil {
		systems := []string{"scheduler", "api", "controller"}

		for _, system := range systems {
			key := fmt.Sprintf("sla:availability:%s", system)
			results, err := r.redisClient.ZRangeByScore(ctx, key, &redis.ZRangeBy{
				Min: fmt.Sprintf("%d", startTime.Unix()),
				Max: fmt.Sprintf("%d", endTime.Unix()),
			}).Result()
			if err != nil {
				r.logger.Warn("Failed to get availability from Redis", zap.Error(err))
				continue
			}

			for _, result := range results {
				var record AvailabilityRecord
				if err := json.Unmarshal([]byte(result), &record); err != nil {
					continue
				}
				records = append(records, record)
			}
		}
	}

	// Fall back to memory store
	if len(records) == 0 {
		r.memoryStore.mu.RLock()
		for _, record := range r.memoryStore.availabilityRecords {
			if record.Timestamp.After(startTime) && record.Timestamp.Before(endTime) {
				records = append(records, record)
			}
		}
		r.memoryStore.mu.RUnlock()
	}

	if len(records) == 0 {
		// Assume 100% availability if no data
		return &AvailabilityMetric{
			CurrentPercentage: 100,
			UptimeSeconds:     float64(endTime.Sub(startTime).Seconds()),
			DowntimeSeconds:   0,
			OutageCount:       0,
		}, nil
	}

	// Calculate availability
	uptime := 0.0
	downtime := 0.0
	outageCount := 0
	var outages []Outage

	lastAvailable := true
	lastTime := startTime

	for _, record := range records {
		duration := record.Timestamp.Sub(lastTime).Seconds()

		if record.Available {
			if lastAvailable {
				uptime += duration
			} else {
				// Transition from down to up
				downtime += duration
				outageCount++
				if len(outages) > 0 {
					outages[len(outages)-1].EndTime = record.Timestamp
					outages[len(outages)-1].Duration = record.Timestamp.Sub(outages[len(outages)-1].StartTime)
				}
				lastAvailable = true
			}
		} else {
			if !lastAvailable {
				// Still down
				downtime += duration
			} else {
				// New outage starts
				outages = append(outages, Outage{
					StartTime: record.Timestamp,
					Resolved:  false,
				})
				downtime += duration
				lastAvailable = false
			}
		}

		lastTime = record.Timestamp
	}

	total := uptime + downtime
	percentage := 100.0
	if total > 0 {
		percentage = (uptime / total) * 100
	}

	return &AvailabilityMetric{
		CurrentPercentage: percentage,
		UptimeSeconds:     uptime,
		DowntimeSeconds:   downtime,
		OutageCount:       outageCount,
		Outages:           outages,
	}, nil
}

// getSuccessRateMetrics retrieves and aggregates success rate metrics
func (r *Recorder) getSuccessRateMetrics(ctx context.Context, startTime, endTime time.Time) (*SuccessRateMetric, error) {
	var records []SuccessRecord

	// Try Redis first
	if r.redisClient != nil {
		key := "sla:jobs:outcomes"
		results, err := r.redisClient.ZRangeByScore(ctx, key, &redis.ZRangeBy{
			Min: fmt.Sprintf("%d", startTime.Unix()),
			Max: fmt.Sprintf("%d", endTime.Unix()),
		}).Result()
		if err != nil {
			r.logger.Warn("Failed to get outcomes from Redis", zap.Error(err))
		} else {
			for _, result := range results {
				var record SuccessRecord
				if err := json.Unmarshal([]byte(result), &record); err != nil {
					continue
				}
				records = append(records, record)
			}
		}
	}

	// Fall back to memory store
	if len(records) == 0 {
		r.memoryStore.mu.RLock()
		for _, record := range r.memoryStore.successRecords {
			if record.Timestamp.After(startTime) && record.Timestamp.Before(endTime) {
				records = append(records, record)
			}
		}
		r.memoryStore.mu.RUnlock()
	}

	if len(records) == 0 {
		return &SuccessRateMetric{}, nil
	}

	// Calculate success rate
	successful := int64(0)
	failed := int64(0)

	for _, record := range records {
		if record.Success {
			successful++
		} else {
			failed++
		}
	}

	total := successful + failed
	percentage := 100.0
	if total > 0 {
		percentage = (float64(successful) / float64(total)) * 100
	}

	return &SuccessRateMetric{
		SuccessPercentage: percentage,
		TotalRequests:     total,
		SuccessfulCount:   successful,
		FailedCount:       failed,
	}, nil
}

// getErrorRateMetrics retrieves and aggregates error rate metrics
func (r *Recorder) getErrorRateMetrics(ctx context.Context, startTime, endTime time.Time) (*ErrorRateMetric, error) {
	var records []ErrorRecord

	// Try Redis first
	if r.redisClient != nil {
		keys := []string{"sla:errors:validation", "sla:errors:execution", "sla:errors:system"}

		for _, key := range keys {
			results, err := r.redisClient.ZRangeByScore(ctx, key, &redis.ZRangeBy{
				Min: fmt.Sprintf("%d", startTime.Unix()),
				Max: fmt.Sprintf("%d", endTime.Unix()),
			}).Result()
			if err != nil {
				r.logger.Warn("Failed to get errors from Redis", zap.Error(err))
				continue
			}

			for _, result := range results {
				var record ErrorRecord
				if err := json.Unmarshal([]byte(result), &record); err != nil {
					continue
				}
				records = append(records, record)
			}
		}
	}

	// Fall back to memory store
	if len(records) == 0 {
		r.memoryStore.mu.RLock()
		for _, record := range r.memoryStore.errorRecords {
			if record.Timestamp.After(startTime) && record.Timestamp.Before(endTime) {
				records = append(records, record)
			}
		}
		r.memoryStore.mu.RUnlock()
	}

	if len(records) == 0 {
		return &ErrorRateMetric{}, nil
	}

	// Calculate error rate
	errorsByType := make(map[string]int64)
	errorsByCode := make(map[string]int64)

	for _, record := range records {
		errorsByType[record.ErrorType]++
		errorsByCode[record.ErrorCode]++
	}

	return &ErrorRateMetric{
		ErrorCount:    int64(len(records)),
		ErrorsByType:  errorsByType,
		ErrorsByCode:  errorsByCode,
	}, nil
}

// getThroughputMetrics retrieves and aggregates throughput metrics
func (r *Recorder) getThroughputMetrics(ctx context.Context, startTime, endTime time.Time) (*ThroughputMetric, error) {
	var records []ThroughputRecord

	// Try Redis first
	if r.redisClient != nil {
		operations := []string{"submit_job", "cancel_job", "get_job"}

		for _, op := range operations {
			key := fmt.Sprintf("sla:throughput:%s", op)
			results, err := r.redisClient.ZRangeByScore(ctx, key, &redis.ZRangeBy{
				Min: fmt.Sprintf("%d", startTime.Unix()),
				Max: fmt.Sprintf("%d", endTime.Unix()),
			}).Result()
			if err != nil {
				r.logger.Warn("Failed to get throughput from Redis", zap.Error(err))
				continue
			}

			for _, result := range results {
				var record ThroughputRecord
				if err := json.Unmarshal([]byte(result), &record); err != nil {
					continue
				}
				records = append(records, record)
			}
		}
	}

	// Fall back to memory store
	if len(records) == 0 {
		r.memoryStore.mu.RLock()
		for _, record := range r.memoryStore.throughputRecords {
			if record.Timestamp.After(startTime) && record.Timestamp.Before(endTime) {
				records = append(records, record)
			}
		}
		r.memoryStore.mu.RUnlock()
	}

	if len(records) == 0 {
		return &ThroughputMetric{}, nil
	}

	// Calculate throughput
	totalRequests := int64(0)
	totalDuration := time.Duration(0)
	peakRPS := 0.0

	for _, record := range records {
		totalRequests += record.RequestCount
		totalDuration += record.Duration

		rps := float64(record.RequestCount) / record.Duration.Seconds()
		if rps > peakRPS {
			peakRPS = rps
		}
	}

	avgDuration := time.Duration(0)
	if len(records) > 0 {
		avgDuration = totalDuration / time.Duration(len(records))
	}

	rps := 0.0
	if totalDuration.Seconds() > 0 {
		rps = float64(totalRequests) / totalDuration.Seconds()
	}

	return &ThroughputMetric{
		RequestsPerSecond: rps,
		TotalRequests:     totalRequests,
		AverageDuration:   avgDuration,
		PeakRPS:           peakRPS,
	}, nil
}

// calculatePercentiles calculates latency percentiles
func calculatePercentiles(samples []time.Duration) *LatencyMetric {
	if len(samples) == 0 {
		return &LatencyMetric{}
	}

	// Sort samples
	sorted := make([]time.Duration, len(samples))
	copy(sorted, samples)

	// Simple sort (for production, use more efficient algorithm)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[i] > sorted[j] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	getPercentile := func(p float64) time.Duration {
		idx := int(float64(len(sorted)-1) * p / 100)
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}

	sum := time.Duration(0)
	for _, s := range samples {
		sum += s
	}

	return &LatencyMetric{
		P50:  getPercentile(50),
		P90:  getPercentile(90),
		P95:  getPercentile(95),
		P99:  getPercentile(99),
		P999: getPercentile(99.9),
		Mean: sum / time.Duration(len(samples)),
		Max:  sorted[len(sorted)-1],
		Min:  sorted[0],
		Count: int64(len(samples)),
	}
}

// Cleanup removes old records from memory
func (r *Recorder) Cleanup(ctx context.Context, olderThan time.Duration) error {
	cutoff := time.Now().Add(-olderThan)

	r.memoryStore.mu.Lock()
	defer r.memoryStore.mu.Unlock()

	// Filter latency samples
	filtered := r.memoryStore.latencySamples[:0]
	for _, sample := range r.memoryStore.latencySamples {
		if sample.Timestamp.After(cutoff) {
			filtered = append(filtered, sample)
		}
	}
	r.memoryStore.latencySamples = filtered

	// Filter success records
	successFiltered := r.memoryStore.successRecords[:0]
	for _, record := range r.memoryStore.successRecords {
		if record.Timestamp.After(cutoff) {
			successFiltered = append(successFiltered, record)
		}
	}
	r.memoryStore.successRecords = successFiltered

	// Filter error records
	errorFiltered := r.memoryStore.errorRecords[:0]
	for _, record := range r.memoryStore.errorRecords {
		if record.Timestamp.After(cutoff) {
			errorFiltered = append(errorFiltered, record)
		}
	}
	r.memoryStore.errorRecords = errorFiltered

	// Filter availability records
	availFiltered := r.memoryStore.availabilityRecords[:0]
	for _, record := range r.memoryStore.availabilityRecords {
		if record.Timestamp.After(cutoff) {
			availFiltered = append(availFiltered, record)
		}
	}
	r.memoryStore.availabilityRecords = availFiltered

	// Filter throughput records
	throughputFiltered := r.memoryStore.throughputRecords[:0]
	for _, record := range r.memoryStore.throughputRecords {
		if record.Timestamp.After(cutoff) {
			throughputFiltered = append(throughputFiltered, record)
		}
	}
	r.memoryStore.throughputRecords = throughputFiltered

	r.logger.Info("Cleaned up old records",
		zap.Duration("older_than", olderThan),
	)

	return nil
}
