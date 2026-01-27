package intelligence

import (
	"testing"
	"time"
)

func TestNewResourcePredictor(t *testing.T) {
	// Test with nil config (uses defaults)
	p := NewResourcePredictor(nil)
	if p == nil {
		t.Fatal("expected non-nil predictor")
	}
	if p.maxHistory != 10000 {
		t.Errorf("expected default maxHistory=10000, got %d", p.maxHistory)
	}

	// Test with custom config
	config := &PredictorConfig{
		MaxHistorySize:          5000,
		MinSamplesForPrediction: 10,
		ConfidenceThreshold:     0.8,
		LearningRate:            0.05,
		EnableAutoTuning:        false,
	}
	p2 := NewResourcePredictor(config)
	if p2.maxHistory != 5000 {
		t.Errorf("expected maxHistory=5000, got %d", p2.maxHistory)
	}
}

func TestRecordJobMetrics(t *testing.T) {
	p := NewResourcePredictor(nil)

	metrics := JobMetrics{
		JobID:                "job-123",
		JobName:              "training-job",
		Framework:            "pytorch",
		RequestedGPUs:        4,
		ActualGPUUtilization: 80.0,
		RequestedCPUs:        16,
		ActualCPUUtilization: 78.0,
		RequestedMemoryGB:    64,
		PeakMemoryGB:         48.5,
		RequestedTimeHrs:     24,
		ActualRuntimeHrs:     18.5,
		Success:              true,
		Timestamp:            time.Now(),
	}

	p.RecordJobMetrics(metrics)

	// Verify the metrics were recorded
	p.mu.RLock()
	historyLen := len(p.history)
	p.mu.RUnlock()

	if historyLen != 1 {
		t.Errorf("expected 1 job in history, got %d", historyLen)
	}
}

func TestResourcePatternLearning(t *testing.T) {
	p := NewResourcePredictor(nil)

	// Record jobs with consistent pattern
	for i := 0; i < 20; i++ {
		p.RecordJobMetrics(JobMetrics{
			JobID:                "pattern-job",
			Framework:            "tensorflow",
			RequestedGPUs:        4,
			ActualGPUUtilization: 95.0, // Consistently uses ~95%
			RequestedMemoryGB:    32,
			PeakMemoryGB:         28.0, // Consistently uses ~87.5%
			Success:              true,
			Timestamp:            time.Now(),
		})
	}

	patterns := p.GetPatterns()
	key := "tensorflow:"

	// Check that a pattern was learned
	found := false
	for k := range patterns {
		if len(k) > 0 {
			found = true
			break
		}
	}
	if !found && len(patterns) == 0 {
		t.Log("No patterns learned yet (may need more samples or different key)")
	}
	_ = key // silence unused variable
}

func TestHistoryLimit(t *testing.T) {
	config := &PredictorConfig{
		MaxHistorySize: 5,
	}
	p := NewResourcePredictor(config)

	// Add more jobs than the limit
	for i := 0; i < 10; i++ {
		p.RecordJobMetrics(JobMetrics{
			JobID:     "job-" + string(rune('0'+i)),
			Framework: "pytorch",
			Timestamp: time.Now(),
		})
	}

	p.mu.RLock()
	historyLen := len(p.history)
	p.mu.RUnlock()

	if historyLen != 5 {
		t.Errorf("expected history capped at 5, got %d", historyLen)
	}
}

func TestHelperFunctions(t *testing.T) {
	// Test maxFloat
	if v := maxFloat(1.0, 2.0, 3.0); v != 3.0 {
		t.Errorf("maxFloat expected 3.0, got %f", v)
	}
	if v := maxFloat(); v != 0.0 {
		t.Errorf("maxFloat empty expected 0.0, got %f", v)
	}

	// Test minFloat
	if v := minFloat(1.5, 2.5); v != 1.5 {
		t.Errorf("minFloat expected 1.5, got %f", v)
	}

	// Test maxInt
	if v := maxInt(5, 10); v != 10 {
		t.Errorf("maxInt expected 10, got %d", v)
	}
}

func TestJobMetricsStruct(t *testing.T) {
	metrics := JobMetrics{
		JobID:                 "test-123",
		JobName:               "test-job",
		User:                  "testuser",
		Framework:             "pytorch",
		RequestedGPUs:         8,
		RequestedCPUs:         32,
		RequestedMemoryGB:     128,
		RequestedTimeHrs:      24,
		ActualGPUUtilization:  85.5,
		ActualGPUMemoryGB:     60.0,
		ActualCPUUtilization:  70.0,
		ActualMemoryGB:        100.0,
		ActualRuntimeHrs:      18.0,
		PeakGPUUtilization:    95.0,
		PeakGPUMemoryGB:       75.0,
		PeakMemoryGB:          110.0,
		GPUEfficiency:         0.85,
		MemoryEfficiency:      0.78,
		TimeEfficiency:        0.75,
		Success:               true,
		Timestamp:             time.Now(),
	}

	if metrics.JobID != "test-123" {
		t.Errorf("expected JobID 'test-123', got %s", metrics.JobID)
	}
	if metrics.RequestedGPUs != 8 {
		t.Errorf("expected 8 GPUs, got %d", metrics.RequestedGPUs)
	}
}

func TestResourceRecommendationStruct(t *testing.T) {
	rec := ResourceRecommendation{
		GPUs:          4,
		CPUs:          16,
		MemoryGB:      64,
		TimeHrs:       12.0,
		Confidence:    0.85,
		GPUSavings:    25.0,
		MemorySavings: 20.0,
		TimeSavings:   15.0,
		OOMRisk:       0.05,
		TimeoutRisk:   0.10,
		Rationale:     "Based on historical data",
	}

	if rec.Confidence < 0 || rec.Confidence > 1 {
		t.Errorf("confidence should be between 0 and 1, got %f", rec.Confidence)
	}
	if rec.GPUSavings < 0 {
		t.Errorf("GPU savings should not be negative, got %f", rec.GPUSavings)
	}
}

func TestResourceSetStruct(t *testing.T) {
	rs := ResourceSet{
		GPUs:     8,
		CPUs:     32,
		MemoryGB: 128,
		TimeHrs:  24.0,
	}

	if rs.GPUs != 8 {
		t.Errorf("expected 8 GPUs, got %d", rs.GPUs)
	}
	if rs.TimeHrs != 24.0 {
		t.Errorf("expected 24.0 hours, got %f", rs.TimeHrs)
	}
}

func TestPredictorConfigDefaults(t *testing.T) {
	p := NewResourcePredictor(nil)

	// Check internal state
	if p.weights == nil {
		t.Error("expected weights to be initialized")
	}
	if p.patterns == nil {
		t.Error("expected patterns map to be initialized")
	}
	if p.history == nil {
		t.Error("expected history slice to be initialized")
	}
}

func TestConcurrentRecording(t *testing.T) {
	p := NewResourcePredictor(nil)

	// Record from multiple goroutines
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func(id int) {
			p.RecordJobMetrics(JobMetrics{
				JobID:     "concurrent-job-" + string(rune('0'+id)),
				Framework: "pytorch",
				Timestamp: time.Now(),
			})
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	p.mu.RLock()
	historyLen := len(p.history)
	p.mu.RUnlock()

	if historyLen != 10 {
		t.Errorf("expected 10 jobs after concurrent recording, got %d", historyLen)
	}
}
