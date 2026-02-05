package sla

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"
)

// Reporter generates SLA compliance reports
type Reporter struct {
	recorder *Recorder
	logger   *zap.Logger
}

// ReporterConfig configures the SLA reporter
type ReporterConfig struct {
	Recorder *Recorder
	Logger   *zap.Logger
}

// NewReporter creates a new SLA reporter
func NewReporter(cfg *ReporterConfig) *Reporter {
	if cfg.Logger == nil {
		logger, err := zap.NewProduction()
		if err != nil {
			cfg.Logger = zap.NewNop()
		} else {
			cfg.Logger = logger
		}
	}

	return &Reporter{
		recorder: cfg.Recorder,
		logger:   cfg.Logger,
	}
}

// GenerateReport generates an SLA compliance report for a time period
func (r *Reporter) GenerateReport(ctx context.Context, sla *SLADefinition, period ReportPeriod) (*SLAReport, error) {
	r.logger.Info("Generating SLA report",
		zap.String("sla", sla.Name),
		zap.Time("start", period.StartTime),
		zap.Time("end", period.EndTime),
	)

	report := &SLAReport{
		ReportID:          fmt.Sprintf("%s-%d", sla.Name, period.StartTime.Unix()),
		Period:            period,
		SLAName:           sla.Name,
		SLAVersion:        sla.Version,
		SLOStatuses:       make([]SLOStatus, 0),
		Breaches:          make([]BreachEvent, 0),
		Credits:           make([]CreditApplied, 0),
		Recommendations:   make([]string, 0),
		Metadata:          make(map[string]string),
		GeneratedAt:       time.Now(),
	}

	totalCompliance := 0.0
	totalWeight := 0.0

	// Evaluate each SLO
	for _, slo := range sla.Objectives {
		if !slo.Enabled {
			continue
		}

		// Get metrics for the period
		window := MeasurementWindow{
			Duration: period.EndTime.Sub(period.StartTime),
			Rolling:  false,
		}

		metrics, err := r.recorder.GetAggregatedMetrics(ctx, slo.MetricType, window)
		if err != nil {
			r.logger.Error("Failed to get metrics for SLO",
				zap.String("slo_id", slo.ID),
				zap.Error(err),
			)
			continue
		}

		// Calculate current value
		currentValue := r.calculateCurrentValue(slo.MetricType, metrics)

		// Calculate compliance
		compliancePercent := r.calculateCompliance(currentValue, slo.Target, slo.ThresholdType)

		// Determine status and breach level
		status := r.determineStatus(currentValue, slo.Target, slo.Threshold, slo.ThresholdType)
		breachLevel := r.determineBreachLevel(currentValue, slo.Target, status)

		// Create SLO status
		sloStatus := SLOStatus{
			SLOId:             slo.ID,
			SLOName:           slo.Name,
			CurrentValue:      currentValue,
			TargetValue:       slo.Target,
			CompliancePercent: compliancePercent,
			Status:            status,
			BreachLevel:       breachLevel,
			MeasurementWindow: window,
			LastUpdated:       time.Now(),
		}

		report.SLOStatuses = append(report.SLOStatuses, sloStatus)

		// Track breaches
		if status == StatusBreaching {
			breach := BreachEvent{
				EventID:      fmt.Sprintf("breach-%s-%d", slo.ID, time.Now().Unix()),
				SLOId:        slo.ID,
				SLOName:      slo.Name,
				BreachLevel:  breachLevel,
				StartTime:    period.StartTime,
				EndTime:      period.EndTime,
				Duration:     period.EndTime.Sub(period.StartTime),
				CurrentValue: currentValue,
				TargetValue:  slo.Target,
				Impact:       r.assessBreachImpact(slo, breachLevel),
				Resolved:     false,
			}
			report.Breaches = append(report.Breaches, breach)
		}

		// Calculate weighted compliance
		totalCompliance += compliancePercent * slo.Weight
		totalWeight += slo.Weight
	}

	// Calculate overall compliance
	if totalWeight > 0 {
		report.OverallCompliance = totalCompliance / totalWeight
	} else {
		report.OverallCompliance = 100
	}

	// Generate recommendations
	report.Recommendations = r.generateRecommendations(report)

	// Calculate credits if needed
	report.Credits = r.calculateCredits(sla, report.Breaches)

	r.logger.Info("SLA report generated",
		zap.String("report_id", report.ReportID),
		zap.Float64("overall_compliance", report.OverallCompliance),
		zap.Int("breaches", len(report.Breaches)),
	)

	return report, nil
}

// calculateCurrentValue computes the current value for a metric type
func (r *Reporter) calculateCurrentValue(metricType MetricType, metrics *SLIMetrics) float64 {
	switch metricType {
	case MetricLatency:
		if metrics.Latency != nil {
			return float64(metrics.Latency.P99.Milliseconds())
		}
	case MetricAvailability:
		if metrics.Availability != nil {
			return metrics.Availability.CurrentPercentage
		}
	case MetricSuccessRate:
		if metrics.SuccessRate != nil {
			return metrics.SuccessRate.SuccessPercentage
		}
	case MetricErrorRate:
		if metrics.ErrorRate != nil {
			return metrics.ErrorRate.ErrorPercentage
		}
	case MetricThroughput:
		if metrics.Throughput != nil {
			return metrics.Throughput.RequestsPerSecond
		}
	case MetricQueueDepth:
		if metrics.QueueDepth != nil {
			return float64(metrics.QueueDepth.CurrentDepth)
		}
	case MetricCapacity:
		if metrics.ResourceUtilization != nil {
			return (metrics.ResourceUtilization.CPUPercentage +
				metrics.ResourceUtilization.MemoryPercentage +
				metrics.ResourceUtilization.GPUPercentage) / 3
		}
	}
	return 0
}

// calculateCompliance calculates compliance percentage
func (r *Reporter) calculateCompliance(current, target float64, thresholdType ThresholdType) float64 {
	switch thresholdType {
	case ThresholdBelow:
		if current <= target {
			return 100
		}
		return (target / current) * 100
	case ThresholdAbove:
		if current >= target {
			return 100
		}
		return (current / target) * 100
	default:
		return 100
	}
}

// determineStatus determines the compliance status
func (r *Reporter) determineStatus(current, target, threshold float64, thresholdType ThresholdType) ComplianceStatus {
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

// determineBreachLevel calculates the breach severity
func (r *Reporter) determineBreachLevel(current, target float64, status ComplianceStatus) BreachLevel {
	if status != StatusBreaching {
		return ""
	}

	var deviationPercent float64
	if target != 0 {
		deviationPercent = ((current - target) / target) * 100
	}

	if deviationPercent > 25 {
		return BreachCritical
	}
	if deviationPercent > 10 {
		return BreachMajor
	}
	return BreachMinor
}

// assessBreachImpact assesses the impact of a breach
func (r *Reporter) assessBreachImpact(slo SLO, level BreachLevel) string {
	switch slo.MetricType {
	case MetricLatency:
		return "Users experiencing slow job submissions and queue times"
	case MetricAvailability:
		return "System partially or fully unavailable, disrupting workflow"
	case MetricSuccessRate:
		return "Increased job failures, requiring manual intervention and resubmission"
	case MetricErrorRate:
		return "Elevated error rates affecting user experience"
	case MetricThroughput:
		return "Reduced system capacity and longer queue times"
	default:
		return "Service degradation affecting user experience"
	}
}

// generateRecommendations generates recommendations based on report findings
func (r *Reporter) generateRecommendations(report *SLAReport) []string {
	recommendations := []string{}

	// Analyze each SLO status
	for _, status := range report.SLOStatuses {
		if status.Status == StatusBreaching {
			switch status.SLOId {
			case "job-submission-latency":
				recommendations = append(recommendations,
					"Job submission latency is exceeding target. Consider optimizing database queries, adding caching, or scaling horizontally.",
				)
			case "job-success-rate":
				recommendations = append(recommendations,
					"Job success rate is below target. Review job failure patterns, improve validation, and enhance error handling.",
				)
			case "scheduler-uptime":
				recommendations = append(recommendations,
					"Scheduler uptime is below target. Improve fault tolerance, add health checks, and implement auto-recovery mechanisms.",
				)
			case "api-availability":
				recommendations = append(recommendations,
					"API availability is below target. Review infrastructure redundancy, load balancer configuration, and failover mechanisms.",
				)
			}
		} else if status.Status == StatusWarning {
			recommendations = append(recommendations,
				fmt.Sprintf("%s is approaching threshold. Monitor closely and prepare remediation plans.", status.SLOName),
			)
		}
	}

	// General recommendations based on overall compliance
	if report.OverallCompliance < 95 {
		recommendations = append(recommendations,
			"Overall SLA compliance is critically low. Immediate action required to prevent service credit penalties.",
		)
	} else if report.OverallCompliance < 99 {
		recommendations = append(recommendations,
			"SLA compliance is below target. Review infrastructure capacity and consider optimization efforts.",
		)
	}

	return recommendations
}

// calculateCredits calculates service credits based on breaches
func (r *Reporter) calculateCredits(sla *SLADefinition, breaches []BreachEvent) []CreditApplied {
	credits := []CreditApplied{}

	for _, breach := range breaches {
		// Find applicable penalty
		for _, penalty := range sla.Penalties {
			// Check if penalty applies to this SLO or all SLOs
			applies := penalty.SLOId == "*" || penalty.SLOId == breach.SLOId
			if !applies {
				continue
			}

			// Check if breach level matches
			if penalty.BreachLevel != breach.BreachLevel {
				continue
			}

			// Calculate credit amount (this would typically come from billing)
			credit := CreditApplied{
				EventID:     breach.EventID,
				Amount:      penalty.CreditPercentage, // This would be actual dollar amount
				Currency:    "USD",
				AppliedDate: time.Now(),
				ExpiresDate: time.Now().Add(90 * 24 * time.Hour), // Credits expire in 90 days
				Description: fmt.Sprintf("%s credit for %s breach of %s SLO",
					penalty.Action, breach.BreachLevel, breach.SLOName),
			}

			credits = append(credits, credit)
		}
	}

	return credits
}

// ExportJSON exports the report as JSON
func (r *Reporter) ExportJSON(report *SLAReport) ([]byte, error) {
	return json.MarshalIndent(report, "", "  ")
}

// ExportCSV exports the report as CSV
func (r *Reporter) ExportCSV(report *SLAReport) ([]byte, error) {
	var csv strings.Builder

	// Header
	csv.WriteString("Report ID,Period Start,Period End,SLA Name,Overall Compliance\n")
	csv.WriteString(fmt.Sprintf("%s,%s,%s,%s,%.2f%%\n\n",
		report.ReportID,
		report.Period.StartTime.Format(time.RFC3339),
		report.Period.EndTime.Format(time.RFC3339),
		report.SLAName,
		report.OverallCompliance,
	))

	// SLO Statuses
	csv.WriteString("SLO ID,SLO Name,Current Value,Target Value,Compliance %,Status,Breach Level\n")
	for _, status := range report.SLOStatuses {
		csv.WriteString(fmt.Sprintf("%s,%s,%.2f,%.2f,%.2f%%,%s,%s\n",
			status.SLOId,
			status.SLOName,
			status.CurrentValue,
			status.TargetValue,
			status.CompliancePercent,
			status.Status,
			status.BreachLevel,
		))
	}

	csv.WriteString("\n")

	// Breaches
	if len(report.Breaches) > 0 {
		csv.WriteString("Breach ID,SLO Name,Level,Start Time,Duration,Impact\n")
		for _, breach := range report.Breaches {
			csv.WriteString(fmt.Sprintf("%s,%s,%s,%s,%s,%s\n",
				breach.EventID,
				breach.SLOName,
				breach.BreachLevel,
				breach.StartTime.Format(time.RFC3339),
				breach.Duration.String(),
				breach.Impact,
			))
		}
	}

	return []byte(csv.String()), nil
}

// ExportPrometheus exports metrics in Prometheus format
func (r *Reporter) ExportPrometheus(report *SLAReport) ([]byte, error) {
	var prom strings.Builder

	timestamp := time.Now().Unix()

	for _, status := range report.SLOStatuses {
		// Compliance metric
		prom.WriteString(fmt.Sprintf("# HELP quantumhpc_sla_compliance SLA compliance percentage\n"))
		prom.WriteString(fmt.Sprintf("# TYPE quantumhpc_sla_compliance gauge\n"))
		prom.WriteString(fmt.Sprintf("quantumhpc_sla_compliance{slo_id=\"%s\",slo_name=\"%s\",sla=\"%s\"} %.2f %d\n\n",
			status.SLOId,
			status.SLOName,
			report.SLAName,
			status.CompliancePercent,
			timestamp,
		))

		// Current value metric
		prom.WriteString(fmt.Sprintf("# HELP quantumhpc_sla_current_value Current SLO metric value\n"))
		prom.WriteString(fmt.Sprintf("# TYPE quantumhpc_sla_current_value gauge\n"))
		prom.WriteString(fmt.Sprintf("quantumhpc_sla_current_value{slo_id=\"%s\",slo_name=\"%s\"} %.2f %d\n\n",
			status.SLOId,
			status.SLOName,
			status.CurrentValue,
			timestamp,
		))

		// Breach indicator
		breach := 0
		if status.Status == StatusBreaching {
			breach = 1
		}
		prom.WriteString(fmt.Sprintf("# HELP quantumhpc_sla_breaching Whether SLO is in breach state\n"))
		prom.WriteString(fmt.Sprintf("# TYPE quantumhpc_sla_breaching gauge\n"))
		prom.WriteString(fmt.Sprintf("quantumhpc_sla_breaching{slo_id=\"%s\",slo_name=\"%s\"} %d %d\n\n",
			status.SLOId,
			status.SLOName,
			breach,
			timestamp,
		))
	}

	// Overall compliance
	prom.WriteString(fmt.Sprintf("# HELP quantumhpc_sla_overall_compliance Overall SLA compliance percentage\n"))
	prom.WriteString(fmt.Sprintf("# TYPE quantumhpc_sla_overall_compliance gauge\n"))
	prom.WriteString(fmt.Sprintf("quantumhpc_sla_overall_compliance{sla=\"%s\"} %.2f %d\n",
		report.SLAName,
		report.OverallCompliance,
		timestamp,
	))

	return []byte(prom.String()), nil
}

// GenerateDailyReport generates a daily SLA report
func (r *Reporter) GenerateDailyReport(ctx context.Context, sla *SLADefinition) (*SLAReport, error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	period := ReportPeriod{
		StartTime: startOfDay,
		EndTime:   now,
		Type:      "daily",
	}

	return r.GenerateReport(ctx, sla, period)
}

// GenerateWeeklyReport generates a weekly SLA report
func (r *Reporter) GenerateWeeklyReport(ctx context.Context, sla *SLADefinition) (*SLAReport, error) {
	now := time.Now()
	// Start of week (Monday)
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	startOfWeek := time.Date(now.Year(), now.Month(), now.Day()-weekday+1, 0, 0, 0, 0, now.Location())

	period := ReportPeriod{
		StartTime: startOfWeek,
		EndTime:   now,
		Type:      "weekly",
	}

	return r.GenerateReport(ctx, sla, period)
}

// GenerateMonthlyReport generates a monthly SLA report
func (r *Reporter) GenerateMonthlyReport(ctx context.Context, sla *SLADefinition) (*SLAReport, error) {
	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	period := ReportPeriod{
		StartTime: startOfMonth,
		EndTime:   now,
		Type:      "monthly",
	}

	return r.GenerateReport(ctx, sla, period)
}

// GetComplianceTrend returns compliance trend over multiple periods
func (r *Reporter) GetComplianceTrend(ctx context.Context, sla *SLADefinition, periods int, interval time.Duration) ([]*SLAReport, error) {
	reports := make([]*SLAReport, 0, periods)

	now := time.Now()

	for i := 0; i < periods; i++ {
		endTime := now.Add(-time.Duration(i) * interval)
		startTime := endTime.Add(-interval)

		period := ReportPeriod{
			StartTime: startTime,
			EndTime:   endTime,
			Type:      fmt.Sprintf("%s_interval", interval.String()),
		}

		report, err := r.GenerateReport(ctx, sla, period)
		if err != nil {
			r.logger.Warn("Failed to generate trend report",
				zap.Int("period", i),
				zap.Error(err),
			)
			continue
		}

		reports = append(reports, report)
	}

	return reports, nil
}

// GetSLOSummary returns a summary of SLO statuses
func (r *Reporter) GetSLOSummary(ctx context.Context, sla *SLADefinition) (*SLASummary, error) {
	report, err := r.GenerateDailyReport(ctx, sla)
	if err != nil {
		return nil, err
	}

	summary := &SLASummary{
		TotalSLOs:     len(sla.Objectives),
		CompliantSLOs: 0,
		WarningSLOs:   0,
		BreachingSLOs: 0,
		OverallScore:  report.OverallCompliance,
		Trend:         "stable",
		TopBreaches:   []string{},
	}

	for _, status := range report.SLOStatuses {
		switch status.Status {
		case StatusCompliant:
			summary.CompliantSLOs++
		case StatusWarning:
			summary.WarningSLOs++
		case StatusBreaching:
			summary.BreachingSLOs++
			if len(summary.TopBreaches) < 5 {
				summary.TopBreaches = append(summary.TopBreaches, status.SLOName)
			}
		}
	}

	return summary, nil
}
