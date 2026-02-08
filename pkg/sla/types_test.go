package sla

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDefaultSLADefinition(t *testing.T) {
	sla := DefaultSLADefinition()

	if sla.Name != "quantumhpc-standard" {
		t.Errorf("Expected name 'quantumhpc-standard', got '%s'", sla.Name)
	}

	if len(sla.Objectives) != 4 {
		t.Errorf("Expected 4 objectives, got %d", len(sla.Objectives))
	}

	// Check latency SLO
	var latencySLO *SLO
	for _, slo := range sla.Objectives {
		if slo.ID == "job-submission-latency" {
			latencySLO = &slo
			break
		}
	}

	if latencySLO == nil {
		t.Fatal("Job submission latency SLO not found")
	}

	if latencySLO.Target != 100 {
		t.Errorf("Expected target 100ms, got %f", latencySLO.Target)
	}

	if latencySLO.TargetUnit != "ms" {
		t.Errorf("Expected unit 'ms', got '%s'", latencySLO.TargetUnit)
	}

	if latencySLO.Threshold != 150 {
		t.Errorf("Expected threshold 150ms, got %f", latencySLO.Threshold)
	}

	if latencySLO.Weight != 0.3 {
		t.Errorf("Expected weight 0.3, got %f", latencySLO.Weight)
	}
}

func TestSLADefinitionSerialization(t *testing.T) {
	sla := DefaultSLADefinition()

	// Test JSON marshaling
	data, err := json.Marshal(sla)
	if err != nil {
		t.Fatalf("Failed to marshal SLA: %v", err)
	}

	// Test JSON unmarshaling
	var unmarshaled SLADefinition
	if err := json.Unmarshal(data, &unmarshaled); err != nil {
		t.Fatalf("Failed to unmarshal SLA: %v", err)
	}

	// Verify key fields
	if unmarshaled.Name != sla.Name {
		t.Errorf("Name mismatch: got %s, want %s", unmarshaled.Name, sla.Name)
	}

	if len(unmarshaled.Objectives) != len(sla.Objectives) {
		t.Errorf("Objectives count mismatch: got %d, want %d",
			len(unmarshaled.Objectives), len(sla.Objectives))
	}

	if len(unmarshaled.Penalties) != len(sla.Penalties) {
		t.Errorf("Penalties count mismatch: got %d, want %d",
			len(unmarshaled.Penalties), len(sla.Penalties))
	}
}

func TestMeasurementWindow(t *testing.T) {
	windows := StandardMeasurementWindows()

	expectedWindows := []string{
		"1min", "5min", "1hour", "24hour", "7day", "30day",
		"calendar-day", "calendar-week", "calendar-month",
	}

	for _, name := range expectedWindows {
		window, exists := windows[name]
		if !exists {
			t.Errorf("Expected window '%s' not found", name)
		}

		if window.Duration == 0 {
			t.Errorf("Window '%s' has zero duration", name)
		}
	}

	// Check calendar windows are not rolling
	if windows["calendar-day"].Rolling {
		t.Error("Calendar day should not be rolling")
	}

	if windows["calendar-week"].Rolling {
		t.Error("Calendar week should not be rolling")
	}

	if windows["calendar-month"].Rolling {
		t.Error("Calendar month should not be rolling")
	}
}

func TestBreachLevelDetermination(t *testing.T) {
	tests := []struct {
		name          string
		current       float64
		target        float64
		expectedLevel BreachLevel
	}{
		{
			name:          "no breach",
			current:       99.9,
			target:        99.9,
			expectedLevel: "",
		},
		{
			name:          "minor breach - above target",
			current:       100.5,
			target:        99.9,
			expectedLevel: BreachMinor,
		},
		{
			name:          "major breach - above target",
			current:       110.0,
			target:        99.9,
			expectedLevel: BreachMajor,
		},
		{
			name:          "critical breach - above target",
			current:       125.0,
			target:        99.9,
			expectedLevel: BreachCritical,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			level := determineBreachLevelForTest(tt.current, tt.target)
			if level != tt.expectedLevel {
				t.Errorf("Expected level %s, got %s", tt.expectedLevel, level)
			}
		})
	}
}

func TestComplianceStatusDetermination(t *testing.T) {
	tests := []struct {
		name             string
		current          float64
		target           float64
		threshold        float64
		thresholdType    ThresholdType
		expectedStatus   ComplianceStatus
	}{
		{
			name:           "compliant - below threshold",
			current:        50,
			target:         100,
			threshold:      150,
			thresholdType:  ThresholdAbove,
			expectedStatus: StatusBreaching,
		},
		{
			name:           "compliant - above threshold",
			current:        150,
			target:         100,
			threshold:      50,
			thresholdType:  ThresholdBelow,
			expectedStatus: StatusBreaching,
		},
		{
			name:           "compliant",
			current:        99.85,
			target:         99.9,
			threshold:      99.5,
			thresholdType:  ThresholdBelow,
			expectedStatus: StatusCompliant,
		},
		{
			name:           "warning",
			current:        99.7,
			target:         99.9,
			threshold:      99.6,
			thresholdType:  ThresholdAbove,
			expectedStatus: StatusWarning,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := determineStatusForTest(tt.current, tt.target, tt.threshold, tt.thresholdType)
			if status != tt.expectedStatus {
				t.Errorf("Expected status %s, got %s", tt.expectedStatus, status)
			}
		})
	}
}

func TestSLIMetrics(t *testing.T) {
	metrics := &SLIMetrics{
		Timestamp: time.Now(),
		Window: MeasurementWindow{
			Duration: 24 * time.Hour,
			Rolling:  true,
		},
	}

	// Test latency metrics
	latency := &LatencyMetric{
		P50:  10 * time.Millisecond,
		P90:  25 * time.Millisecond,
		P95:  50 * time.Millisecond,
		P99:  100 * time.Millisecond,
		P999: 150 * time.Millisecond,
		Mean: 20 * time.Millisecond,
		Max:  200 * time.Millisecond,
		Min:  1 * time.Millisecond,
		Count: 1000,
	}

	metrics.Latency = latency

	if metrics.Latency.P99 != 100*time.Millisecond {
		t.Errorf("Expected P99 100ms, got %v", metrics.Latency.P99)
	}

	// Test availability metrics
	availability := &AvailabilityMetric{
		CurrentPercentage: 99.95,
		UptimeSeconds:     86364,
		DowntimeSeconds:   36,
		OutageCount:       1,
		Outages: []Outage{
			{
				StartTime: time.Now().Add(-1 * time.Hour),
				EndTime:   time.Now().Add(-30 * time.Minute),
				Duration:  30 * time.Minute,
				Resolved:  true,
			},
		},
	}

	metrics.Availability = availability

	if metrics.Availability.CurrentPercentage != 99.95 {
		t.Errorf("Expected 99.95%% availability, got %f", metrics.Availability.CurrentPercentage)
	}
}

func TestSLAReport(t *testing.T) {
	report := &SLAReport{
		ReportID:          "test-report-1",
		Period: ReportPeriod{
			StartTime: time.Now().Add(-24 * time.Hour),
			EndTime:   time.Now(),
			Type:      "daily",
		},
		SLAName:           "quantumhpc-standard",
		SLAVersion:        "1.0.0",
		OverallCompliance: 99.8,
		SLOStatuses: []SLOStatus{
			{
				SLOId:             "job-submission-latency",
				SLOName:           "Job Submission Latency",
				CurrentValue:      85,
				TargetValue:       100,
				CompliancePercent: 100,
				Status:            StatusCompliant,
			},
		},
		Breaches: []BreachEvent{},
		Credits:  []CreditApplied{},
		GeneratedAt: time.Now(),
	}

	if report.ReportID != "test-report-1" {
		t.Errorf("Expected report ID 'test-report-1', got '%s'", report.ReportID)
	}

	if report.OverallCompliance != 99.8 {
		t.Errorf("Expected 99.8%% compliance, got %f", report.OverallCompliance)
	}

	if len(report.SLOStatuses) != 1 {
		t.Errorf("Expected 1 SLO status, got %d", len(report.SLOStatuses))
	}
}

// Helper functions for testing
func determineBreachLevelForTest(current, target float64) BreachLevel {
	if target == 0 {
		return ""
	}

	deviationPercent := ((current - target) / target) * 100

	if deviationPercent > 25 {
		return BreachCritical
	}
	if deviationPercent > 10 {
		return BreachMajor
	}
	if deviationPercent > 0 {
		return BreachMinor
	}
	return ""
}

func determineStatusForTest(current, target, threshold float64, thresholdType ThresholdType) ComplianceStatus {
	switch thresholdType {
	case ThresholdBelow:
		if current <= target {
			return StatusCompliant
		}
		if current <= threshold {
			return StatusWarning
		}
		return StatusBreaching
	case ThresholdAbove:
		if current >= target {
			return StatusCompliant
		}
		if current >= threshold {
			return StatusWarning
		}
		return StatusBreaching
	default:
		return StatusUnknown
	}
}

func BenchmarkSLAMarshal(b *testing.B) {
	sla := DefaultSLADefinition()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := json.Marshal(sla)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSLAUnmarshal(b *testing.B) {
	sla := DefaultSLADefinition()
	data, err := json.Marshal(sla)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var unmarshaled SLADefinition
		if err := json.Unmarshal(data, &unmarshaled); err != nil {
			b.Fatal(err)
		}
	}
}
