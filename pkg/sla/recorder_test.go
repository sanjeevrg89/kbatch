package sla

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestNewRecorder(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	if recorder == nil {
		t.Fatal("Recorder is nil")
	}

	if recorder.memoryStore == nil {
		t.Error("Memory store not initialized")
	}
}

func TestRecorderRecordLatency(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record some latency samples
	samples := []time.Duration{
		10 * time.Millisecond,
		25 * time.Millisecond,
		50 * time.Millisecond,
		100 * time.Millisecond,
		150 * time.Millisecond,
	}

	for _, duration := range samples {
		err := recorder.RecordLatency(ctx, duration, "submit_job", nil)
		if err != nil {
			t.Fatalf("Failed to record latency: %v", err)
		}
	}

	// Check that samples were recorded
	if len(recorder.memoryStore.latencySamples) != len(samples) {
		t.Errorf("Expected %d samples, got %d",
			len(samples), len(recorder.memoryStore.latencySamples))
	}
}

func TestRecorderRecordJobOutcome(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record successful job
	err = recorder.RecordJobOutcome(ctx, "job-1", true, "", nil)
	if err != nil {
		t.Fatalf("Failed to record successful job: %v", err)
	}

	// Record failed job
	err = recorder.RecordJobOutcome(ctx, "job-2", false, "out of memory", nil)
	if err != nil {
		t.Fatalf("Failed to record failed job: %v", err)
	}

	// Check that outcomes were recorded
	if len(recorder.memoryStore.successRecords) != 2 {
		t.Errorf("Expected 2 records, got %d", len(recorder.memoryStore.successRecords))
	}

	// Check first record
	if recorder.memoryStore.successRecords[0].JobID != "job-1" {
		t.Errorf("Expected job ID 'job-1', got '%s'",
			recorder.memoryStore.successRecords[0].JobID)
	}

	if !recorder.memoryStore.successRecords[0].Success {
		t.Error("Expected first job to be successful")
	}
}

func TestRecorderRecordError(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record an error
	err = recorder.RecordError(ctx, "validation", "VALIDATION_ERROR",
		"invalid job specification", nil)
	if err != nil {
		t.Fatalf("Failed to record error: %v", err)
	}

	// Check that error was recorded
	if len(recorder.memoryStore.errorRecords) != 1 {
		t.Fatalf("Expected 1 error record, got %d",
			len(recorder.memoryStore.errorRecords))
	}

	record := recorder.memoryStore.errorRecords[0]
	if record.ErrorType != "validation" {
		t.Errorf("Expected error type 'validation', got '%s'", record.ErrorType)
	}

	if record.ErrorCode != "VALIDATION_ERROR" {
		t.Errorf("Expected error code 'VALIDATION_ERROR', got '%s'", record.ErrorCode)
	}
}

func TestRecorderRecordAvailability(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record availability
	err = recorder.RecordAvailability(ctx, "scheduler", true, nil)
	if err != nil {
		t.Fatalf("Failed to record availability: %v", err)
	}

	// Check that availability was recorded
	if len(recorder.memoryStore.availabilityRecords) != 1 {
		t.Fatalf("Expected 1 availability record, got %d",
			len(recorder.memoryStore.availabilityRecords))
	}

	record := recorder.memoryStore.availabilityRecords[0]
	if record.System != "scheduler" {
		t.Errorf("Expected system 'scheduler', got '%s'", record.System)
	}

	if !record.Available {
		t.Error("Expected system to be available")
	}
}

func TestRecorderRecordThroughput(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record throughput
	err = recorder.RecordThroughput(ctx, "submit_job", 1000, 10*time.Second, nil)
	if err != nil {
		t.Fatalf("Failed to record throughput: %v", err)
	}

	// Check that throughput was recorded
	if len(recorder.memoryStore.throughputRecords) != 1 {
		t.Fatalf("Expected 1 throughput record, got %d",
			len(recorder.memoryStore.throughputRecords))
	}

	record := recorder.memoryStore.throughputRecords[0]
	if record.Operation != "submit_job" {
		t.Errorf("Expected operation 'submit_job', got '%s'", record.Operation)
	}

	if record.RequestCount != 1000 {
		t.Errorf("Expected 1000 requests, got %d", record.RequestCount)
	}
}

func TestRecorderGetLatencyMetrics(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record latency samples
	samples := []time.Duration{
		10 * time.Millisecond,
		20 * time.Millisecond,
		30 * time.Millisecond,
		40 * time.Millisecond,
		50 * time.Millisecond,
		60 * time.Millisecond,
		70 * time.Millisecond,
		80 * time.Millisecond,
		90 * time.Millisecond,
		100 * time.Millisecond,
	}

	for _, duration := range samples {
		err = recorder.RecordLatency(ctx, duration, "submit_job", nil)
		if err != nil {
			t.Fatalf("Failed to record latency: %v", err)
		}
	}

	// Get latency metrics
	now := time.Now()
	startTime := now.Add(-1 * time.Hour)

	metrics, err := recorder.getLatencyMetrics(ctx, startTime, now)
	if err != nil {
		t.Fatalf("Failed to get latency metrics: %v", err)
	}

	if metrics == nil {
		t.Fatal("Metrics is nil")
	}

	if metrics.Count != int64(len(samples)) {
		t.Errorf("Expected %d samples, got %d", len(samples), metrics.Count)
	}

	// Check percentiles (using actual calculated values)
	if metrics.P50 != 50*time.Millisecond {
		t.Errorf("Expected P50 50ms, got %v", metrics.P50)
	}

	if metrics.P99 != 90*time.Millisecond {
		t.Errorf("Expected P99 90ms, got %v", metrics.P99)
	}

	if metrics.Min != 10*time.Millisecond {
		t.Errorf("Expected min 10ms, got %v", metrics.Min)
	}

	if metrics.Max != 100*time.Millisecond {
		t.Errorf("Expected max 100ms, got %v", metrics.Max)
	}
}

func TestRecorderGetAvailabilityMetrics(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record availability (all available)
	for i := 0; i < 100; i++ {
		err = recorder.RecordAvailability(ctx, "scheduler", true, nil)
		if err != nil {
			t.Fatalf("Failed to record availability: %v", err)
		}
	}

	// Get availability metrics
	now := time.Now()
	startTime := now.Add(-1 * time.Hour)

	metrics, err := recorder.getAvailabilityMetrics(ctx, startTime, now)
	if err != nil {
		t.Fatalf("Failed to get availability metrics: %v", err)
	}

	if metrics == nil {
		t.Fatal("Metrics is nil")
	}

	if metrics.CurrentPercentage != 100 {
		t.Errorf("Expected 100%% availability, got %f", metrics.CurrentPercentage)
	}

	if metrics.OutageCount != 0 {
		t.Errorf("Expected 0 outages, got %d", metrics.OutageCount)
	}
}

func TestRecorderGetSuccessRateMetrics(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record 99 successful jobs and 1 failed job
	for i := 0; i < 99; i++ {
		err = recorder.RecordJobOutcome(ctx, "job-1", true, "", nil)
		if err != nil {
			t.Fatalf("Failed to record success: %v", err)
		}
	}

	err = recorder.RecordJobOutcome(ctx, "job-2", false, "error", nil)
	if err != nil {
		t.Fatalf("Failed to record failure: %v", err)
	}

	// Get success rate metrics
	now := time.Now()
	startTime := now.Add(-1 * time.Hour)

	metrics, err := recorder.getSuccessRateMetrics(ctx, startTime, now)
	if err != nil {
		t.Fatalf("Failed to get success rate metrics: %v", err)
	}

	if metrics == nil {
		t.Fatal("Metrics is nil")
	}

	if metrics.TotalRequests != 100 {
		t.Errorf("Expected 100 total requests, got %d", metrics.TotalRequests)
	}

	if metrics.SuccessfulCount != 99 {
		t.Errorf("Expected 99 successful, got %d", metrics.SuccessfulCount)
	}

	if metrics.FailedCount != 1 {
		t.Errorf("Expected 1 failed, got %d", metrics.FailedCount)
	}

	expectedPercentage := 99.0
	if metrics.SuccessPercentage != expectedPercentage {
		t.Errorf("Expected %f%% success rate, got %f",
			expectedPercentage, metrics.SuccessPercentage)
	}
}

func TestRecorderCleanup(t *testing.T) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Record some data
	for i := 0; i < 100; i++ {
		recorder.RecordLatency(ctx, 10*time.Millisecond, "submit_job", nil)
		recorder.RecordJobOutcome(ctx, "job-1", true, "", nil)
		recorder.RecordError(ctx, "test", "TEST", "test error", nil)
		recorder.RecordAvailability(ctx, "scheduler", true, nil)
		recorder.RecordThroughput(ctx, "submit_job", 100, 1*time.Second, nil)
	}

	// Verify data was recorded
	if len(recorder.memoryStore.latencySamples) != 100 {
		t.Errorf("Expected 100 latency samples, got %d",
			len(recorder.memoryStore.latencySamples))
	}

	// Cleanup old records (older than 1 hour)
	err = recorder.Cleanup(ctx, 1*time.Hour)
	if err != nil {
		t.Fatalf("Failed to cleanup: %v", err)
	}

	// All records should still be there (they're recent)
	if len(recorder.memoryStore.latencySamples) != 100 {
		t.Errorf("Expected 100 latency samples after cleanup, got %d",
			len(recorder.memoryStore.latencySamples))
	}
}

func TestCalculatePercentiles(t *testing.T) {
	samples := []time.Duration{
		10 * time.Millisecond,
		20 * time.Millisecond,
		30 * time.Millisecond,
		40 * time.Millisecond,
		50 * time.Millisecond,
		60 * time.Millisecond,
		70 * time.Millisecond,
		80 * time.Millisecond,
		90 * time.Millisecond,
		100 * time.Millisecond,
	}

	metrics := calculatePercentiles(samples)

	if metrics.P50 != 50*time.Millisecond {
		t.Errorf("Expected P50 50ms, got %v", metrics.P50)
	}

	if metrics.P90 != 90*time.Millisecond {
		t.Errorf("Expected P90 90ms, got %v", metrics.P90)
	}

	if metrics.P95 != 90*time.Millisecond {
		t.Errorf("Expected P95 90ms, got %v", metrics.P95)
	}

	if metrics.P99 != 90*time.Millisecond {
		t.Errorf("Expected P99 90ms, got %v", metrics.P99)
	}

	if metrics.Count != 10 {
		t.Errorf("Expected count 10, got %d", metrics.Count)
	}
}

func BenchmarkRecorderRecordLatency(b *testing.B) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		b.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
	}
}

func BenchmarkRecorderGetLatencyMetrics(b *testing.B) {
	cfg := &RecorderConfig{
		Logger: zap.NewNop(),
	}

	recorder, err := NewRecorder(cfg)
	if err != nil {
		b.Fatalf("Failed to create recorder: %v", err)
	}

	ctx := context.Background()

	// Pre-populate with samples
	for i := 0; i < 10000; i++ {
		recorder.RecordLatency(ctx, time.Duration(i)*time.Microsecond, "submit_job", nil)
	}

	now := time.Now()
	startTime := now.Add(-1 * time.Hour)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		recorder.getLatencyMetrics(ctx, startTime, now)
	}
}

func BenchmarkCalculatePercentiles(b *testing.B) {
	samples := make([]time.Duration, 10000)
	for i := 0; i < len(samples); i++ {
		samples[i] = time.Duration(i) * time.Millisecond
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		calculatePercentiles(samples)
	}
}
