package sla

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
)

// Monitor tracks SLA compliance in real-time
type Monitor struct {
	sla          *SLADefinition
	recorder     *Recorder
	reporter     *Reporter
	alert        *Alerter
	redisClient  *redis.Client
	logger       *zap.Logger
	mu           sync.RWMutex

	// Real-time metrics
	currentMetrics map[string]*SLOStatus
	metricHistory  map[string][]float64 // For trend analysis

	// Monitoring state
	monitoringActive bool
	stopChan         chan struct{}
	checkInterval    time.Duration

	// Prometheus metrics and registry
	sloCompliance   *prometheus.GaugeVec
	sloCurrentValue *prometheus.GaugeVec
	sloBreaches     *prometheus.CounterVec
	registry        prometheus.Registerer
}

// MonitorConfig configures the SLA monitor
type MonitorConfig struct {
	SLA            *SLADefinition
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	CheckInterval  time.Duration
	Logger         *zap.Logger
	Registry       prometheus.Registerer // Optional, defaults to prometheus.DefaultRegisterer
}

// NewMonitor creates a new SLA monitor
func NewMonitor(cfg *MonitorConfig) (*Monitor, error) {
	if cfg.CheckInterval == 0 {
		cfg.CheckInterval = 30 * time.Second
	}
	if cfg.Logger == nil {
		logger, err := zap.NewProduction()
		if err != nil {
			return nil, fmt.Errorf("failed to create logger: %w", err)
		}
		cfg.Logger = logger
	}

	// Initialize Redis client
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		cfg.Logger.Warn("Redis connection failed, using in-memory storage", zap.Error(err))
		redisClient = nil // Will use in-memory fallback
	}

	// Create recorder and reporter
	recorder, err := NewRecorder(&RecorderConfig{
		RedisClient: redisClient,
		Logger:      cfg.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create recorder: %w", err)
	}

	reporter := NewReporter(&ReporterConfig{
		Recorder: recorder,
		Logger:   cfg.Logger,
	})

	alerter := NewAlerter(&AlerterConfig{
		Logger: cfg.Logger,
	})

	// Use provided registry or default
	registry := cfg.Registry
	if registry == nil {
		registry = prometheus.DefaultRegisterer
	}

	monitor := &Monitor{
		sla:             cfg.SLA,
		recorder:        recorder,
		reporter:        reporter,
		alert:           alerter,
		redisClient:     redisClient,
		logger:          cfg.Logger,
		currentMetrics:  make(map[string]*SLOStatus),
		metricHistory:   make(map[string][]float64),
		stopChan:        make(chan struct{}),
		checkInterval:   cfg.CheckInterval,
		monitoringActive: false,
		registry:        registry,
	}

	// Initialize Prometheus metrics
	monitor.initPrometheusMetrics()

	return monitor, nil
}

// initPrometheusMetrics initializes Prometheus metrics
func (m *Monitor) initPrometheusMetrics() {
	labels := []string{"slo_id", "slo_name", "window"}

	m.sloCompliance = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantumhpc_sla_compliance_percent",
			Help: "SLA compliance percentage per SLO",
		},
		labels,
	)

	m.sloCurrentValue = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantumhpc_sla_current_value",
			Help: "Current value of SLO metric",
		},
		append(labels, "unit"),
	)

	m.sloBreaches = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumhpc_sla_breaches_total",
			Help: "Total number of SLO breaches",
		},
		append(labels, "level"),
	)

	// Register metrics with the configured registry
	m.registry.MustRegister(m.sloCompliance)
	m.registry.MustRegister(m.sloCurrentValue)
	m.registry.MustRegister(m.sloBreaches)
}

// Start begins monitoring SLOs
func (m *Monitor) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.monitoringActive {
		m.mu.Unlock()
		return fmt.Errorf("monitoring already active")
	}
	m.monitoringActive = true
	m.mu.Unlock()

	m.logger.Info("Starting SLA monitoring",
		zap.String("sla", m.sla.Name),
		zap.Int("slos", len(m.sla.Objectives)),
	)

	// Initial evaluation (must be done outside the write lock to avoid deadlock)
	if err := m.evaluateSLOs(ctx); err != nil {
		m.logger.Error("Initial SLO evaluation failed", zap.Error(err))
	}

	// Start background monitoring
	go m.monitorLoop(ctx)

	return nil
}

// Stop halts monitoring
func (m *Monitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.monitoringActive {
		return
	}

	m.logger.Info("Stopping SLA monitoring")
	close(m.stopChan)
	m.monitoringActive = false
}

// monitorLoop runs the continuous monitoring loop
func (m *Monitor) monitorLoop(ctx context.Context) {
	ticker := time.NewTicker(m.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := m.evaluateSLOs(ctx); err != nil {
				m.logger.Error("SLO evaluation failed", zap.Error(err))
			}
		case <-m.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}

// evaluateSLOs evaluates all SLOs against current metrics
func (m *Monitor) evaluateSLOs(ctx context.Context) error {
	m.logger.Debug("Evaluating SLOs")

	for _, slo := range m.sla.Objectives {
		if !slo.Enabled {
			continue
		}

		status, err := m.evaluateSLO(ctx, &slo)
		if err != nil {
			m.logger.Error("Failed to evaluate SLO",
				zap.String("slo_id", slo.ID),
				zap.Error(err),
			)
			continue
		}

		// Update current metrics
		m.mu.Lock()
		m.currentMetrics[slo.ID] = status

		// Update trend history
		history := m.metricHistory[slo.ID]
		maxHistory := 100 // Keep last 100 data points
		if len(history) >= maxHistory {
			history = history[1:]
		}
		history = append(history, status.CurrentValue)
		m.metricHistory[slo.ID] = history
		m.mu.Unlock()

		// Update Prometheus metrics
		m.updatePrometheusMetrics(&slo, status)

		// Check for breaches and alert
		if err := m.checkAndAlert(&slo, status); err != nil {
			m.logger.Error("Failed to send alert",
				zap.String("slo_id", slo.ID),
				zap.Error(err),
			)
		}
	}

	return nil
}

// evaluateSLO evaluates a single SLO
func (m *Monitor) evaluateSLO(ctx context.Context, slo *SLO) (*SLOStatus, error) {
	now := time.Now()

	// Get metrics for the measurement window
	metrics, err := m.recorder.GetAggregatedMetrics(ctx, slo.MetricType, slo.MeasurementWindow)
	if err != nil {
		return nil, fmt.Errorf("failed to get metrics: %w", err)
	}

	// Calculate current value based on metric type
	currentValue := m.calculateCurrentValue(slo.MetricType, metrics)

	// Calculate compliance
	compliancePercent := m.calculateCompliance(currentValue, slo.Target, slo.ThresholdType)

	// Determine status
	status := m.determineStatus(currentValue, slo.Target, slo.Threshold, slo.ThresholdType)

	// Calculate breach duration
	var breachDuration time.Duration
	var breachingSince *time.Time
	if status == StatusBreaching {
		if prevStatus, exists := m.currentMetrics[slo.ID]; exists {
			if prevStatus.Status == StatusBreaching && prevStatus.BreachingSince != nil {
				breachingSince = prevStatus.BreachingSince
				breachDuration = now.Sub(*breachingSince)
			} else {
				breachingSince = &now
				breachDuration = 0
			}
		} else {
			breachingSince = &now
			breachDuration = 0
		}
	}

	// Determine breach level
	breachLevel := m.determineBreachLevel(currentValue, slo.Target, status)

	// Get trend history
	m.mu.RLock()
	trend := make([]float64, len(m.metricHistory[slo.ID]))
	copy(trend, m.metricHistory[slo.ID])
	m.mu.RUnlock()

	return &SLOStatus{
		SLOId:             slo.ID,
		SLOName:           slo.Name,
		CurrentValue:      currentValue,
		TargetValue:       slo.Target,
		CompliancePercent: compliancePercent,
		Status:            status,
		BreachingSince:    breachingSince,
		BreachDuration:    breachDuration,
		BreachLevel:       breachLevel,
		MeasurementWindow: slo.MeasurementWindow,
		LastUpdated:       now,
		Trend:             trend,
	}, nil
}

// calculateCurrentValue computes the current value for a metric type
func (m *Monitor) calculateCurrentValue(metricType MetricType, metrics *SLIMetrics) float64 {
	switch metricType {
	case MetricLatency:
		if metrics.Latency != nil {
			// Return P99 latency in milliseconds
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
			// Return average utilization
			return (metrics.ResourceUtilization.CPUPercentage +
				metrics.ResourceUtilization.MemoryPercentage +
				metrics.ResourceUtilization.GPUPercentage) / 3
		}
	}
	return 0
}

// calculateCompliance calculates compliance percentage
func (m *Monitor) calculateCompliance(current, target float64, thresholdType ThresholdType) float64 {
	switch thresholdType {
	case ThresholdBelow:
		// For metrics like error rate, we want current <= target
		if current <= target {
			return 100
		}
		return (target / current) * 100
	case ThresholdAbove:
		// For metrics like availability, we want current >= target
		if current >= target {
			return 100
		}
		return (current / target) * 100
	default:
		return 100
	}
}

// determineStatus determines the compliance status
func (m *Monitor) determineStatus(current, target, threshold float64, thresholdType ThresholdType) ComplianceStatus {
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
func (m *Monitor) determineBreachLevel(current, target float64, status ComplianceStatus) BreachLevel {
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

// checkAndAlert checks for SLO breaches and sends alerts
func (m *Monitor) checkAndAlert(slo *SLO, status *SLOStatus) error {
	// Check if this is a new breach or existing breach
	prevStatus, exists := m.currentMetrics[slo.ID]
	wasBreaching := exists && prevStatus.Status == StatusBreaching
	isBreaching := status.Status == StatusBreaching

	switch {
	case isBreaching && !wasBreaching:
		// New breach - send alert
		m.logger.Warn("SLO breach detected",
			zap.String("slo_id", slo.ID),
			zap.String("slo_name", slo.Name),
			zap.Float64("current", status.CurrentValue),
			zap.Float64("target", status.TargetValue),
			zap.String("level", string(status.BreachLevel)),
		)

		// Increment breach counter
		m.sloBreaches.WithLabelValues(
			slo.ID,
			slo.Name,
			slo.MeasurementWindow.Duration.String(),
			string(status.BreachLevel),
		).Inc()

		// Send alert
		alert := Alert{
			AlertID:     fmt.Sprintf("slo-%s-%d", slo.ID, time.Now().Unix()),
			SLOId:       slo.ID,
			SLOName:     slo.Name,
			Level:       status.BreachLevel,
			Status:      status.Status,
			CurrentValue: status.CurrentValue,
			TargetValue: status.TargetValue,
			Timestamp:   time.Now(),
			Description: fmt.Sprintf("%s SLO breach: current=%.2f, target=%.2f",
				slo.Name, status.CurrentValue, status.TargetValue),
		}

		if err := m.alert.SendAlert(context.Background(), &alert); err != nil {
			return fmt.Errorf("failed to send alert: %w", err)
		}

	case isBreaching && wasBreaching:
		// Ongoing breach - check if we need to escalate
		if status.BreachDuration > 1*time.Hour && status.BreachLevel != BreachCritical {
			// Escalate after 1 hour
			m.logger.Warn("SLO breach escalation",
				zap.String("slo_id", slo.ID),
				zap.Duration("duration", status.BreachDuration),
			)

			// Send escalation alert
			alert := Alert{
				AlertID:     fmt.Sprintf("slo-%s-escalate-%d", slo.ID, time.Now().Unix()),
				SLOId:       slo.ID,
				SLOName:     slo.Name,
				Level:       BreachMajor,
				Status:      status.Status,
				CurrentValue: status.CurrentValue,
				TargetValue: status.TargetValue,
				Timestamp:   time.Now(),
				Description: fmt.Sprintf("%s SLO breach escalation ongoing for %v",
					slo.Name, status.BreachDuration),
			}

			if err := m.alert.SendAlert(context.Background(), &alert); err != nil {
				return fmt.Errorf("failed to send escalation: %w", err)
			}
		}

	case !isBreaching && wasBreaching:
		// Breach recovered
		m.logger.Info("SLO breach recovered",
			zap.String("slo_id", slo.ID),
			zap.Duration("breach_duration", prevStatus.BreachDuration),
		)

		// Send recovery alert
		alert := Alert{
			AlertID:     fmt.Sprintf("slo-%s-recovered-%d", slo.ID, time.Now().Unix()),
			SLOId:       slo.ID,
			SLOName:     slo.Name,
			Level:       prevStatus.BreachLevel,
			Status:      StatusCompliant,
			CurrentValue: status.CurrentValue,
			TargetValue: status.TargetValue,
			Timestamp:   time.Now(),
			Description: fmt.Sprintf("%s SLO recovered after %v breach",
				slo.Name, prevStatus.BreachDuration),
		}

		if err := m.alert.SendAlert(context.Background(), &alert); err != nil {
			return fmt.Errorf("failed to send recovery: %w", err)
		}
	}

	return nil
}

// updatePrometheusMetrics updates Prometheus metrics for an SLO
func (m *Monitor) updatePrometheusMetrics(slo *SLO, status *SLOStatus) {
	labels := prometheus.Labels{
		"slo_id":   slo.ID,
		"slo_name": slo.Name,
		"window":   slo.MeasurementWindow.Duration.String(),
	}

	m.sloCompliance.With(labels).Set(status.CompliancePercent)
	m.sloCurrentValue.With(prometheus.Labels{
		"slo_id":   slo.ID,
		"slo_name": slo.Name,
		"window":   slo.MeasurementWindow.Duration.String(),
		"unit":     slo.TargetUnit,
	}).Set(status.CurrentValue)
}

// GetCurrentStatus returns current SLO statuses
func (m *Monitor) GetCurrentStatus() map[string]*SLOStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string]*SLOStatus)
	for k, v := range m.currentMetrics {
		result[k] = v
	}
	return result
}

// GetSLASummary returns a summary of SLA compliance
func (m *Monitor) GetSLASummary() *SLASummary {
	m.mu.RLock()
	defer m.mu.RUnlock()

	summary := &SLASummary{
		TotalSLOs:     len(m.sla.Objectives),
		CompliantSLOs: 0,
		WarningSLOs:   0,
		BreachingSLOs: 0,
	}

	totalScore := 0.0
	var topBreaches []string

	for _, status := range m.currentMetrics {
		switch status.Status {
		case StatusCompliant:
			summary.CompliantSLOs++
		case StatusWarning:
			summary.WarningSLOs++
		case StatusBreaching:
			summary.BreachingSLOs++
			if len(topBreaches) < 5 {
				topBreaches = append(topBreaches, status.SLOName)
			}
		}

		// Calculate weighted score
		var weight float64 = 1.0
		for _, slo := range m.sla.Objectives {
			if slo.ID == status.SLOId {
				weight = slo.Weight
				break
			}
		}
		totalScore += status.CompliancePercent * weight
	}

	if summary.TotalSLOs > 0 {
		summary.OverallScore = totalScore / float64(summary.TotalSLOs)
	}

	// Determine trend
	summary.Trend = m.determineTrend()
	summary.TopBreaches = topBreaches

	return summary
}

// determineTrend analyzes historical trends
func (m *Monitor) determineTrend() string {
	if len(m.metricHistory) == 0 {
		return "stable"
	}

	improving := 0
	declining := 0

	for _, history := range m.metricHistory {
		if len(history) < 10 {
			continue
		}

		// Compare recent 5 values to previous 5 values
		recentAvg := average(history[len(history)-5:])
		previousAvg := average(history[len(history)-10 : len(history)-5])

		if recentAvg > previousAvg*1.05 { // 5% improvement
			improving++
		} else if recentAvg < previousAvg*0.95 { // 5% decline
			declining++
		}
	}

	if improving > declining {
		return "improving"
	}
	if declining > improving {
		return "declining"
	}
	return "stable"
}

// average calculates the average of a slice
func average(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// ExportMetrics exports metrics in JSON format
func (m *Monitor) ExportMetrics(ctx context.Context) ([]byte, error) {
	summary := m.GetSLASummary()
	statuses := m.GetCurrentStatus()

	export := struct {
		Timestamp time.Time              `json:"timestamp"`
		Summary   *SLASummary            `json:"summary"`
		SLOs      map[string]*SLOStatus  `json:"slos"`
	}{
		Timestamp: time.Now(),
		Summary:   summary,
		SLOs:      statuses,
	}

	return json.MarshalIndent(export, "", "  ")
}

// Close closes the monitor and releases resources
func (m *Monitor) Close() error {
	m.Stop()

	// Unregister Prometheus metrics
	if m.registry != nil {
		m.registry.Unregister(m.sloCompliance)
		m.registry.Unregister(m.sloCurrentValue)
		m.registry.Unregister(m.sloBreaches)
	}

	if m.redisClient != nil {
		return m.redisClient.Close()
	}

	return nil
}
