package sla

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestNewReporter(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	if reporter == nil {
		t.Fatal("Reporter is nil")
	}

	if reporter.recorder == nil {
		t.Error("Reporter recorder is nil")
	}
}

func TestReporterGenerateReport(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	// Record some test data
	for i := 0; i < 100; i++ {
		recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
		recorder.RecordJobOutcome(ctx, "test-job", true, "", nil)
		recorder.RecordAvailability(ctx, "scheduler", true, nil)
	}

	period := ReportPeriod{
		StartTime: time.Now().Add(-24 * time.Hour),
		EndTime:   time.Now(),
		Type:      "daily",
	}

	report, err := reporter.GenerateReport(ctx, sla, period)
	if err != nil {
		t.Fatalf("Failed to generate report: %v", err)
	}

	if report == nil {
		t.Fatal("Report is nil")
	}

	if report.SLAName != sla.Name {
		t.Errorf("Expected SLA name '%s', got '%s'", sla.Name, report.SLAName)
	}

	if report.SLAVersion != sla.Version {
		t.Errorf("Expected SLA version '%s', got '%s'", sla.Version, report.SLAVersion)
	}

	if len(report.SLOStatuses) != len(sla.Objectives) {
		t.Errorf("Expected %d SLO statuses, got %d",
			len(sla.Objectives), len(report.SLOStatuses))
	}

	if report.OverallCompliance < 0 || report.OverallCompliance > 100 {
		t.Errorf("Overall compliance out of range: %f", report.OverallCompliance)
	}
}

func TestReporterGenerateDailyReport(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateDailyReport(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to generate daily report: %v", err)
	}

	if report == nil {
		t.Fatal("Report is nil")
	}

	if report.Period.Type != "daily" {
		t.Errorf("Expected period type 'daily', got '%s'", report.Period.Type)
	}
}

func TestReporterGenerateWeeklyReport(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateWeeklyReport(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to generate weekly report: %v", err)
	}

	if report == nil {
		t.Fatal("Report is nil")
	}

	if report.Period.Type != "weekly" {
		t.Errorf("Expected period type 'weekly', got '%s'", report.Period.Type)
	}
}

func TestReporterGenerateMonthlyReport(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateMonthlyReport(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to generate monthly report: %v", err)
	}

	if report == nil {
		t.Fatal("Report is nil")
	}

	if report.Period.Type != "monthly" {
		t.Errorf("Expected period type 'monthly', got '%s'", report.Period.Type)
	}
}

func TestReporterExportJSON(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateDailyReport(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to generate report: %v", err)
	}

	data, err := reporter.ExportJSON(report)
	if err != nil {
		t.Fatalf("Failed to export JSON: %v", err)
	}

	if len(data) == 0 {
		t.Error("Exported JSON is empty")
	}

	// Verify it's valid JSON
	var unmarshaled SLAReport
	if err := json.Unmarshal(data, &unmarshaled); err != nil {
		t.Errorf("Exported data is not valid JSON: %v", err)
	}

	if unmarshaled.ReportID != report.ReportID {
		t.Errorf("Report ID mismatch after unmarshal")
	}
}

func TestReporterExportCSV(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateDailyReport(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to generate report: %v", err)
	}

	data, err := reporter.ExportCSV(report)
	if err != nil {
		t.Fatalf("Failed to export CSV: %v", err)
	}

	if len(data) == 0 {
		t.Error("Exported CSV is empty")
	}

	// Verify it looks like CSV
	csvString := string(data)
	if csvString[0] != 'R' || csvString[1] != 'e' || csvString[2] != 'p' {
		t.Error("CSV doesn't start with expected header")
	}
}

func TestReporterExportPrometheus(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateDailyReport(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to generate report: %v", err)
	}

	data, err := reporter.ExportPrometheus(report)
	if err != nil {
		t.Fatalf("Failed to export Prometheus: %v", err)
	}

	if len(data) == 0 {
		t.Error("Exported Prometheus data is empty")
	}

	// Verify it looks like Prometheus format
	promString := string(data)
	if promString[0] != '#' {
		t.Error("Prometheus export doesn't start with comment")
	}
}

func TestReporterCalculateCurrentValue(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	// Test latency metric
	latencyMetrics := &SLIMetrics{
		Latency: &LatencyMetric{
			P99: 85 * time.Millisecond,
		},
	}

	value := reporter.calculateCurrentValue(MetricLatency, latencyMetrics)
	if value != 85 {
		t.Errorf("Expected latency value 85, got %f", value)
	}

	// Test availability metric
	availabilityMetrics := &SLIMetrics{
		Availability: &AvailabilityMetric{
			CurrentPercentage: 99.95,
		},
	}

	value = reporter.calculateCurrentValue(MetricAvailability, availabilityMetrics)
	if value != 99.95 {
		t.Errorf("Expected availability value 99.95, got %f", value)
	}
}

func TestReporterCalculateCompliance(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	// Helper for approximate float comparison
	almostEqual := func(a, b float64) bool {
		diff := a - b
		if diff < 0 {
			diff = -diff
		}
		return diff < 0.0001
	}

	// Test threshold below
	compliance := reporter.calculateCompliance(1.0, 2.0, ThresholdBelow)
	if compliance != 100 {
		t.Errorf("Expected 100%% compliance, got %f", compliance)
	}

	compliance = reporter.calculateCompliance(3.0, 2.0, ThresholdBelow)
	expected := (2.0 / 3.0) * 100
	if !almostEqual(compliance, expected) {
		t.Errorf("Expected %f%% compliance, got %f", expected, compliance)
	}

	// Test threshold above
	compliance = reporter.calculateCompliance(99.95, 99.9, ThresholdAbove)
	if compliance != 100 {
		t.Errorf("Expected 100%% compliance, got %f", compliance)
	}

	compliance = reporter.calculateCompliance(99.5, 99.9, ThresholdAbove)
	expected = (99.5 / 99.9) * 100
	if !almostEqual(compliance, expected) {
		t.Errorf("Expected %f%% compliance, got %f", expected, compliance)
	}
}

func TestReporterDetermineStatus(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	// Test threshold below
	status := reporter.determineStatus(1.0, 2.0, 3.0, ThresholdBelow)
	if status != StatusCompliant {
		t.Errorf("Expected compliant status, got %s", status)
	}

	status = reporter.determineStatus(2.5, 2.0, 3.0, ThresholdBelow)
	if status != StatusWarning {
		t.Errorf("Expected warning status, got %s", status)
	}

	status = reporter.determineStatus(3.5, 2.0, 3.0, ThresholdBelow)
	if status != StatusBreaching {
		t.Errorf("Expected breaching status, got %s", status)
	}

	// Test threshold above
	status = reporter.determineStatus(99.95, 99.9, 99.5, ThresholdAbove)
	if status != StatusCompliant {
		t.Errorf("Expected compliant status, got %s", status)
	}

	status = reporter.determineStatus(99.6, 99.9, 99.5, ThresholdAbove)
	if status != StatusWarning {
		t.Errorf("Expected warning status, got %s", status)
	}

	status = reporter.determineStatus(99.4, 99.9, 99.5, ThresholdAbove)
	if status != StatusBreaching {
		t.Errorf("Expected breaching status, got %s", status)
	}
}

func TestReporterGenerateRecommendations(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	// Record some test data
	for i := 0; i < 100; i++ {
		recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
		recorder.RecordJobOutcome(ctx, "test-job", true, "", nil)
		recorder.RecordAvailability(ctx, "scheduler", true, nil)
	}

	period := ReportPeriod{
		StartTime: time.Now().Add(-24 * time.Hour),
		EndTime:   time.Now(),
		Type:      "daily",
	}

	report, err := reporter.GenerateReport(ctx, sla, period)
	if err != nil {
		t.Fatalf("Failed to generate report: %v", err)
	}

	recommendations := reporter.generateRecommendations(report)

	if recommendations == nil {
		t.Fatal("Recommendations is nil")
	}

	// If overall compliance is low, we should have recommendations
	if report.OverallCompliance < 95 && len(recommendations) == 0 {
		t.Error("Expected recommendations for low compliance")
	}
}

func TestReporterCalculateCredits(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()

	breaches := []BreachEvent{
		{
			EventID:      "breach-1",
			SLOId:        "job-submission-latency",
			SLOName:      "Job Submission Latency",
			BreachLevel:  BreachMinor,
			StartTime:    time.Now().Add(-1 * time.Hour),
			EndTime:      time.Now(),
			Duration:     1 * time.Hour,
			CurrentValue: 150,
			TargetValue:  100,
		},
		{
			EventID:      "breach-2",
			SLOId:        "scheduler-uptime",
			SLOName:      "Scheduler Availability",
			BreachLevel:  BreachCritical,
			StartTime:    time.Now().Add(-2 * time.Hour),
			EndTime:      time.Now(),
			Duration:     2 * time.Hour,
			CurrentValue: 74,
			TargetValue:  99.95,
		},
	}

	credits := reporter.calculateCredits(sla, breaches)

	if credits == nil {
		t.Fatal("Credits is nil")
	}

	// Should have credits for both breaches
	if len(credits) != 2 {
		t.Errorf("Expected 2 credits, got %d", len(credits))
	}

	// Verify credit amounts
	for _, credit := range credits {
		if credit.Amount <= 0 {
			t.Errorf("Credit amount should be positive, got %f", credit.Amount)
		}

		if credit.Currency == "" {
			t.Error("Credit currency is empty")
		}

		if credit.EventID == "" {
			t.Error("Credit event ID is empty")
		}
	}
}

func TestReporterGetSLOSummary(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	// Record some test data
	for i := 0; i < 100; i++ {
		recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
		recorder.RecordJobOutcome(ctx, "test-job", true, "", nil)
		recorder.RecordAvailability(ctx, "scheduler", true, nil)
	}

	summary, err := reporter.GetSLOSummary(ctx, sla)
	if err != nil {
		t.Fatalf("Failed to get SLO summary: %v", err)
	}

	if summary == nil {
		t.Fatal("Summary is nil")
	}

	if summary.TotalSLOs != len(sla.Objectives) {
		t.Errorf("Expected %d total SLOs, got %d",
			len(sla.Objectives), summary.TotalSLOs)
	}

	if summary.OverallScore < 0 || summary.OverallScore > 100 {
		t.Errorf("Overall score out of range: %f", summary.OverallScore)
	}

	if summary.Trend == "" {
		t.Error("Trend should not be empty")
	}

	// Check that sum of statuses equals total
	statusSum := summary.CompliantSLOs + summary.WarningSLOs + summary.BreachingSLOs
	if statusSum != summary.TotalSLOs {
		t.Errorf("Status sum (%d) doesn't equal total SLOs (%d)",
			statusSum, summary.TotalSLOs)
	}
}

func TestReporterGetComplianceTrend(t *testing.T) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	// Record some test data
	for i := 0; i < 100; i++ {
		recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
		recorder.RecordJobOutcome(ctx, "test-job", true, "", nil)
		recorder.RecordAvailability(ctx, "scheduler", true, nil)
	}

	// Get trend over 7 periods with 1 day interval
	reports, err := reporter.GetComplianceTrend(ctx, sla, 7, 24*time.Hour)
	if err != nil {
		t.Fatalf("Failed to get compliance trend: %v", err)
	}

	if reports == nil {
		t.Fatal("Reports is nil")
	}

	if len(reports) != 7 {
		t.Errorf("Expected 7 reports, got %d", len(reports))
	}

	// Verify each report
	for _, report := range reports {
		if report == nil {
			t.Error("Report in trend is nil")
		}

		if report.Period.Type != "24h0m0s_interval" {
			t.Errorf("Expected period type '24h0m0s_interval', got '%s'", report.Period.Type)
		}
	}
}

func BenchmarkReporterGenerateReport(b *testing.B) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		b.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	// Pre-populate with data
	for i := 0; i < 10000; i++ {
		recorder.RecordLatency(ctx, 50*time.Millisecond, "submit_job", nil)
		recorder.RecordJobOutcome(ctx, "test-job", true, "", nil)
		recorder.RecordAvailability(ctx, "scheduler", true, nil)
	}

	period := ReportPeriod{
		StartTime: time.Now().Add(-24 * time.Hour),
		EndTime:   time.Now(),
		Type:      "daily",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reporter.GenerateReport(ctx, sla, period)
	}
}

func BenchmarkReporterExportJSON(b *testing.B) {
	recorder, err := NewRecorder(&RecorderConfig{
		Logger: zap.NewNop(),
	})
	if err != nil {
		b.Fatalf("Failed to create recorder: %v", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   zap.NewNop(),
	})

	sla := DefaultSLADefinition()
	ctx := context.Background()

	report, err := reporter.GenerateDailyReport(ctx, sla)
	if err != nil {
		b.Fatalf("Failed to generate report: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reporter.ExportJSON(report)
	}
}
