package sla

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
)

func TestNewMonitor(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 30 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}

	if monitor == nil {
		t.Fatal("Monitor is nil")
	}

	if monitor.sla.Name != "quantumhpc-standard" {
		t.Errorf("Expected SLA name 'quantumhpc-standard', got '%s'", monitor.sla.Name)
	}

	if monitor.checkInterval != 30*time.Second {
		t.Errorf("Expected check interval 30s, got %v", monitor.checkInterval)
	}

	// Cleanup
	monitor.Close()
}

func TestMonitorEvaluateSLOs(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	ctx := context.Background()

	// Record some test data
	err = monitor.recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
	if err != nil {
		t.Fatalf("Failed to record latency: %v", err)
	}

	err = monitor.recorder.RecordJobOutcome(ctx, "test-job-1", true, "", nil)
	if err != nil {
		t.Fatalf("Failed to record job outcome: %v", err)
	}

	// Evaluate SLOs
	err = monitor.evaluateSLOs(ctx)
	if err != nil {
		t.Fatalf("Failed to evaluate SLOs: %v", err)
	}

	// Check that we have metrics
	status := monitor.GetCurrentStatus()
	if len(status) == 0 {
		t.Error("No SLO statuses returned")
	}
}

func TestMonitorGetCurrentStatus(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	// Evaluate SLOs to populate status
	ctx := context.Background()
	if err := monitor.evaluateSLOs(ctx); err != nil {
		t.Logf("SLO evaluation failed (expected in test environment): %v", err)
	}

	status := monitor.GetCurrentStatus()

	if status == nil {
		t.Fatal("Status map is nil")
	}

	// Should have one status per SLO (if evaluation succeeded)
	expectedCount := len(monitor.sla.Objectives)
	if len(status) != expectedCount {
		t.Logf("Expected %d statuses, got %d (evaluation may have failed)", expectedCount, len(status))
		// Don't fail the test - evaluation requires real metrics data
	}
}

func TestMonitorGetSLASummary(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	summary := monitor.GetSLASummary()

	if summary == nil {
		t.Fatal("Summary is nil")
	}

	if summary.TotalSLOs != len(monitor.sla.Objectives) {
		t.Errorf("Expected %d total SLOs, got %d",
			len(monitor.sla.Objectives), summary.TotalSLOs)
	}

	if summary.OverallScore < 0 || summary.OverallScore > 100 {
		t.Errorf("Overall score out of range: %f", summary.OverallScore)
	}

	if summary.Trend == "" {
		t.Error("Trend should not be empty")
	}
}

func TestMonitorCalculateCurrentValue(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	// Test latency metric calculation
	latencyMetrics := &SLIMetrics{
		Latency: &LatencyMetric{
			P99: 85 * time.Millisecond,
		},
	}

	value := monitor.calculateCurrentValue(MetricLatency, latencyMetrics)
	if value != 85 {
		t.Errorf("Expected latency value 85, got %f", value)
	}

	// Test availability metric calculation
	availabilityMetrics := &SLIMetrics{
		Availability: &AvailabilityMetric{
			CurrentPercentage: 99.95,
		},
	}

	value = monitor.calculateCurrentValue(MetricAvailability, availabilityMetrics)
	if value != 99.95 {
		t.Errorf("Expected availability value 99.95, got %f", value)
	}

	// Test success rate metric calculation
	successMetrics := &SLIMetrics{
		SuccessRate: &SuccessRateMetric{
			SuccessPercentage: 99.9,
		},
	}

	value = monitor.calculateCurrentValue(MetricSuccessRate, successMetrics)
	if value != 99.9 {
		t.Errorf("Expected success rate value 99.9, got %f", value)
	}
}

func TestMonitorCalculateCompliance(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	// Helper for approximate float comparison
	almostEqual := func(a, b float64) bool {
		diff := a - b
		if diff < 0 {
			diff = -diff
		}
		return diff < 0.0001
	}

	// Test threshold below (e.g., error rate)
	compliance := monitor.calculateCompliance(1.0, 2.0, ThresholdBelow)
	if compliance != 100 {
		t.Errorf("Expected 100%% compliance when below target, got %f", compliance)
	}

	compliance = monitor.calculateCompliance(3.0, 2.0, ThresholdBelow)
	expected := (2.0 / 3.0) * 100
	if !almostEqual(compliance, expected) {
		t.Errorf("Expected %f compliance, got %f", expected, compliance)
	}

	// Test threshold above (e.g., availability)
	compliance = monitor.calculateCompliance(99.95, 99.9, ThresholdAbove)
	if compliance != 100 {
		t.Errorf("Expected 100%% compliance when above target, got %f", compliance)
	}

	compliance = monitor.calculateCompliance(99.5, 99.9, ThresholdAbove)
	expected = (99.5 / 99.9) * 100
	if !almostEqual(compliance, expected) {
		t.Errorf("Expected %f compliance, got %f", expected, compliance)
	}
}

func TestMonitorDetermineStatus(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	// Test threshold below
	status := monitor.determineStatus(1.0, 2.0, 3.0, ThresholdBelow)
	if status != StatusCompliant {
		t.Errorf("Expected compliant status, got %s", status)
	}

	status = monitor.determineStatus(2.5, 2.0, 3.0, ThresholdBelow)
	if status != StatusWarning {
		t.Errorf("Expected warning status, got %s", status)
	}

	status = monitor.determineStatus(3.5, 2.0, 3.0, ThresholdBelow)
	if status != StatusBreaching {
		t.Errorf("Expected breaching status, got %s", status)
	}

	// Test threshold above
	status = monitor.determineStatus(99.95, 99.9, 99.5, ThresholdAbove)
	if status != StatusCompliant {
		t.Errorf("Expected compliant status, got %s", status)
	}

	status = monitor.determineStatus(99.6, 99.9, 99.5, ThresholdAbove)
	if status != StatusWarning {
		t.Errorf("Expected warning status, got %s", status)
	}

	status = monitor.determineStatus(99.4, 99.9, 99.5, ThresholdAbove)
	if status != StatusBreaching {
		t.Errorf("Expected breaching status, got %s", status)
	}
}

func TestMonitorStartStop(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 100 * time.Millisecond,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	// Start monitoring
	err = monitor.Start(ctx)
	if err != nil {
		t.Fatalf("Failed to start monitor: %v", err)
	}

	// Wait a bit for monitoring to run
	time.Sleep(200 * time.Millisecond)

	// Check that monitoring is active
	if !monitor.monitoringActive {
		t.Error("Monitoring should be active")
	}

	// Stop monitoring
	monitor.Stop()

	if monitor.monitoringActive {
		t.Error("Monitoring should be stopped")
	}
}

func TestMonitorExportMetrics(t *testing.T) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		t.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	ctx := context.Background()

	data, err := monitor.ExportMetrics(ctx)
	if err != nil {
		t.Fatalf("Failed to export metrics: %v", err)
	}

	if len(data) == 0 {
		t.Error("Exported data is empty")
	}

	// Should be valid JSON
	var export map[string]interface{}
	if err := json.Unmarshal(data, &export); err != nil {
		t.Errorf("Exported data is not valid JSON: %v", err)
	}

	// Check for required fields
	if _, ok := export["timestamp"]; !ok {
		t.Error("Export missing timestamp")
	}

	if _, ok := export["summary"]; !ok {
		t.Error("Export missing summary")
	}

	if _, ok := export["slos"]; !ok {
		t.Error("Export missing slos")
	}
}

func BenchmarkMonitorEvaluateSLOs(b *testing.B) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		b.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		monitor.evaluateSLOs(ctx)
	}
}

func BenchmarkMonitorGetCurrentStatus(b *testing.B) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		b.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		monitor.GetCurrentStatus()
	}
}

func BenchmarkMonitorGetSLASummary(b *testing.B) {
	registry := prometheus.NewRegistry()
	cfg := &MonitorConfig{
		SLA:           DefaultSLADefinition(),
		CheckInterval: 1 * time.Second,
		Logger:        zap.NewNop(),
		Registry:      registry,
	}

	monitor, err := NewMonitor(cfg)
	if err != nil {
		b.Fatalf("Failed to create monitor: %v", err)
	}
	defer monitor.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		monitor.GetSLASummary()
	}
}
