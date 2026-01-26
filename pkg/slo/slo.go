// Package slo provides comprehensive SLO (Service Level Objective) management
// for HPC workloads including latency targets, availability guarantees,
// throughput commitments, and error budget tracking.
//
// Key capabilities:
// - Multi-tenant SLO definitions with inheritance
// - Real-time SLI (Service Level Indicator) collection
// - Error budget calculation and burn rate alerting
// - GPU utilization and scheduling latency SLOs
// - Integration with Prometheus/alerting systems
package slo

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// SLOType represents different types of SLOs
type SLOType string

const (
	SLOTypeAvailability      SLOType = "availability"
	SLOTypeLatency           SLOType = "latency"
	SLOTypeThroughput        SLOType = "throughput"
	SLOTypeErrorRate         SLOType = "error_rate"
	SLOTypeGPUUtilization    SLOType = "gpu_utilization"
	SLOTypeSchedulingLatency SLOType = "scheduling_latency"
	SLOTypeJobCompletion     SLOType = "job_completion"
	SLOTypeQueueWaitTime     SLOType = "queue_wait_time"
	SLOTypePreemptionRate    SLOType = "preemption_rate"
)

// SLOWindow represents the time window for SLO measurement
type SLOWindow string

const (
	WindowRolling1Hour  SLOWindow = "1h"
	WindowRolling6Hour  SLOWindow = "6h"
	WindowRolling24Hour SLOWindow = "24h"
	WindowRolling7Day   SLOWindow = "7d"
	WindowRolling30Day  SLOWindow = "30d"
	WindowCalendarDay   SLOWindow = "calendar_day"
	WindowCalendarWeek  SLOWindow = "calendar_week"
	WindowCalendarMonth SLOWindow = "calendar_month"
)

// AlertSeverity represents alert severity levels
type AlertSeverity string

const (
	SeverityInfo     AlertSeverity = "info"
	SeverityWarning  AlertSeverity = "warning"
	SeverityCritical AlertSeverity = "critical"
	SeverityPage     AlertSeverity = "page"
)

// SLODefinition defines a Service Level Objective
type SLODefinition struct {
	// Identity
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	TenantID    string `json:"tenant_id,omitempty"` // Empty = global
	ServiceName string `json:"service_name"`

	// SLO specification
	Type      SLOType   `json:"type"`
	Target    float64   `json:"target"`    // Target percentage (e.g., 99.9)
	Window    SLOWindow `json:"window"`    // Measurement window
	Threshold float64   `json:"threshold"` // Absolute threshold (e.g., 100ms for latency)

	// Error budget configuration
	ErrorBudgetPolicy *ErrorBudgetPolicy `json:"error_budget_policy,omitempty"`

	// Alert configuration
	Alerts []AlertRule `json:"alerts"`

	// Metadata
	Labels    map[string]string `json:"labels,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Enabled   bool              `json:"enabled"`
}

// ErrorBudgetPolicy defines how error budget is managed
type ErrorBudgetPolicy struct {
	// Budget allocation
	MonthlyBudgetMinutes float64 `json:"monthly_budget_minutes"` // Calculated from target

	// Burn rate alerts (Google SRE book style)
	FastBurnThreshold float64       `json:"fast_burn_threshold"` // e.g., 14.4x (2% budget in 1 hour)
	FastBurnWindow    time.Duration `json:"fast_burn_window"`    // e.g., 1 hour
	SlowBurnThreshold float64       `json:"slow_burn_threshold"` // e.g., 6x (5% budget in 6 hours)
	SlowBurnWindow    time.Duration `json:"slow_burn_window"`    // e.g., 6 hours

	// Actions when budget is exhausted
	ExhaustionActions []string `json:"exhaustion_actions"` // freeze_deployments, page_oncall, etc.
}

// AlertRule defines when to trigger alerts
type AlertRule struct {
	Name        string        `json:"name"`
	Condition   string        `json:"condition"` // Expression like "burn_rate > 14.4"
	Duration    time.Duration `json:"duration"`  // How long condition must be true
	Severity    AlertSeverity `json:"severity"`
	Annotations map[string]string `json:"annotations,omitempty"`
	Runbook     string            `json:"runbook,omitempty"`
}

// SLI represents a Service Level Indicator measurement
type SLI struct {
	Timestamp time.Time `json:"timestamp"`
	SLORef    string    `json:"slo_ref"` // Reference to SLO definition
	TenantID  string    `json:"tenant_id,omitempty"`

	// Measurement
	Value      float64 `json:"value"`       // The measured value
	Good       int64   `json:"good"`        // Count of good events
	Total      int64   `json:"total"`       // Count of total events
	Percentage float64 `json:"percentage"`  // Good/Total * 100

	// Context
	Labels map[string]string `json:"labels,omitempty"`
}

// SLOStatus represents the current status of an SLO
type SLOStatus struct {
	SLO *SLODefinition `json:"slo"`

	// Current measurements
	CurrentValue      float64   `json:"current_value"`
	TargetValue       float64   `json:"target_value"`
	IsCompliant       bool      `json:"is_compliant"`
	CompliancePercent float64   `json:"compliance_percent"`
	LastMeasurement   time.Time `json:"last_measurement"`

	// Error budget
	ErrorBudgetTotal     float64 `json:"error_budget_total"`     // Total budget (minutes)
	ErrorBudgetRemaining float64 `json:"error_budget_remaining"` // Remaining budget
	ErrorBudgetConsumed  float64 `json:"error_budget_consumed"`  // Consumed percentage
	BurnRate             float64 `json:"burn_rate"`              // Current burn rate

	// Historical
	ComplianceHistory []CompliancePoint `json:"compliance_history,omitempty"`

	// Alerts
	ActiveAlerts []Alert `json:"active_alerts,omitempty"`
}

// CompliancePoint represents a historical compliance measurement
type CompliancePoint struct {
	Timestamp  time.Time `json:"timestamp"`
	Compliance float64   `json:"compliance"`
	BurnRate   float64   `json:"burn_rate"`
}

// Alert represents an active alert
type Alert struct {
	ID        string            `json:"id"`
	SLOID     string            `json:"slo_id"`
	Rule      string            `json:"rule"`
	Severity  AlertSeverity     `json:"severity"`
	FiredAt   time.Time         `json:"fired_at"`
	Message   string            `json:"message"`
	Labels    map[string]string `json:"labels,omitempty"`
	Runbook   string            `json:"runbook,omitempty"`
	Silenced  bool              `json:"silenced"`
	SilenceID string            `json:"silence_id,omitempty"`
}

// SLOManager manages all SLOs and their measurements
type SLOManager struct {
	config *SLOConfig

	// Storage
	definitions   map[string]*SLODefinition
	tenantSLOs    map[string][]string // tenant -> SLO IDs
	sliBuffer     *SLIBuffer
	statusCache   map[string]*SLOStatus

	// Alert state
	activeAlerts map[string]*Alert
	silences     map[string]*AlertSilence

	// Metrics collection
	collectors []SLICollector

	// Notification
	notifiers []AlertNotifier

	mu sync.RWMutex

	// Background workers
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// SLOConfig configures the SLO manager
type SLOConfig struct {
	// Collection settings
	CollectionInterval time.Duration `json:"collection_interval"`
	RetentionPeriod    time.Duration `json:"retention_period"`

	// Default error budget policy
	DefaultErrorBudgetPolicy *ErrorBudgetPolicy `json:"default_error_budget_policy"`

	// Alert settings
	AlertEvaluationInterval time.Duration `json:"alert_evaluation_interval"`
	AlertCooldownPeriod     time.Duration `json:"alert_cooldown_period"`

	// Global defaults
	DefaultSLOs []SLODefinition `json:"default_slos"`
}

// SLICollector collects SLI metrics from various sources
type SLICollector interface {
	Name() string
	Collect(ctx context.Context) ([]SLI, error)
	SupportedTypes() []SLOType
}

// AlertNotifier sends alert notifications
type AlertNotifier interface {
	Name() string
	Notify(ctx context.Context, alert *Alert) error
	Resolve(ctx context.Context, alert *Alert) error
}

// AlertSilence represents a silenced alert
type AlertSilence struct {
	ID        string            `json:"id"`
	Matchers  map[string]string `json:"matchers"`
	StartsAt  time.Time         `json:"starts_at"`
	EndsAt    time.Time         `json:"ends_at"`
	CreatedBy string            `json:"created_by"`
	Comment   string            `json:"comment"`
}

// SLIBuffer stores SLI measurements with windowed aggregation
type SLIBuffer struct {
	mu       sync.RWMutex
	data     map[string][]SLI // SLO ID -> measurements
	maxSize  int
	maxAge   time.Duration
}

// NewSLOManager creates a new SLO manager
func NewSLOManager(config *SLOConfig) *SLOManager {
	if config == nil {
		config = defaultSLOConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	manager := &SLOManager{
		config:       config,
		definitions:  make(map[string]*SLODefinition),
		tenantSLOs:   make(map[string][]string),
		sliBuffer:    newSLIBuffer(100000, config.RetentionPeriod),
		statusCache:  make(map[string]*SLOStatus),
		activeAlerts: make(map[string]*Alert),
		silences:     make(map[string]*AlertSilence),
		collectors:   make([]SLICollector, 0),
		notifiers:    make([]AlertNotifier, 0),
		ctx:          ctx,
		cancel:       cancel,
	}

	// Register default SLOs
	for _, slo := range config.DefaultSLOs {
		sloCopy := slo
		manager.RegisterSLO(ctx, &sloCopy)
	}

	return manager
}

func defaultSLOConfig() *SLOConfig {
	return &SLOConfig{
		CollectionInterval: 10 * time.Second,
		RetentionPeriod:    30 * 24 * time.Hour, // 30 days
		DefaultErrorBudgetPolicy: &ErrorBudgetPolicy{
			FastBurnThreshold: 14.4, // 2% in 1 hour
			FastBurnWindow:    1 * time.Hour,
			SlowBurnThreshold: 6.0, // 5% in 6 hours
			SlowBurnWindow:    6 * time.Hour,
			ExhaustionActions: []string{"page_oncall", "freeze_non_critical"},
		},
		AlertEvaluationInterval: 30 * time.Second,
		AlertCooldownPeriod:     5 * time.Minute,
		DefaultSLOs:             defaultHPCSLOs(),
	}
}

// defaultHPCSLOs returns default SLOs for HPC workloads
func defaultHPCSLOs() []SLODefinition {
	now := time.Now()
	return []SLODefinition{
		{
			ID:          "slo-scheduling-latency-p99",
			Name:        "Scheduling Latency P99",
			Description: "99th percentile job scheduling latency under 100ms",
			ServiceName: "quantum-scheduler",
			Type:        SLOTypeSchedulingLatency,
			Target:      99.0,
			Window:      WindowRolling24Hour,
			Threshold:   100, // 100ms
			ErrorBudgetPolicy: &ErrorBudgetPolicy{
				FastBurnThreshold: 14.4,
				FastBurnWindow:    1 * time.Hour,
				SlowBurnThreshold: 6.0,
				SlowBurnWindow:    6 * time.Hour,
			},
			Alerts: []AlertRule{
				{
					Name:      "SchedulingLatencyFastBurn",
					Condition: "burn_rate > 14.4",
					Duration:  2 * time.Minute,
					Severity:  SeverityPage,
					Annotations: map[string]string{
						"summary": "Scheduling latency SLO burning budget fast",
					},
					Runbook: "https://runbooks.quantum.io/scheduling-latency",
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
			Enabled:   true,
		},
		{
			ID:          "slo-job-success-rate",
			Name:        "Job Success Rate",
			Description: "99.9% of jobs complete successfully",
			ServiceName: "quantum-jobs",
			Type:        SLOTypeJobCompletion,
			Target:      99.9,
			Window:      WindowRolling7Day,
			ErrorBudgetPolicy: &ErrorBudgetPolicy{
				FastBurnThreshold: 14.4,
				FastBurnWindow:    1 * time.Hour,
				SlowBurnThreshold: 6.0,
				SlowBurnWindow:    6 * time.Hour,
			},
			Alerts: []AlertRule{
				{
					Name:      "JobSuccessRateCritical",
					Condition: "compliance < 99.0",
					Duration:  5 * time.Minute,
					Severity:  SeverityCritical,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
			Enabled:   true,
		},
		{
			ID:          "slo-gpu-availability",
			Name:        "GPU Availability",
			Description: "99.9% GPU availability for allocated workloads",
			ServiceName: "quantum-gpu",
			Type:        SLOTypeAvailability,
			Target:      99.9,
			Window:      WindowRolling30Day,
			ErrorBudgetPolicy: &ErrorBudgetPolicy{
				MonthlyBudgetMinutes: 43.2, // 30 days * 24 hours * 60 min * 0.001
				FastBurnThreshold:    14.4,
				FastBurnWindow:       1 * time.Hour,
				SlowBurnThreshold:    6.0,
				SlowBurnWindow:       6 * time.Hour,
				ExhaustionActions:    []string{"page_oncall", "disable_spot"},
			},
			Alerts: []AlertRule{
				{
					Name:      "GPUAvailabilityBurn",
					Condition: "burn_rate > 6",
					Duration:  30 * time.Minute,
					Severity:  SeverityWarning,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
			Enabled:   true,
		},
		{
			ID:          "slo-queue-wait-time-p95",
			Name:        "Queue Wait Time P95",
			Description: "95% of jobs start within 5 minutes of submission",
			ServiceName: "quantum-queue",
			Type:        SLOTypeQueueWaitTime,
			Target:      95.0,
			Window:      WindowRolling24Hour,
			Threshold:   300, // 5 minutes in seconds
			Alerts: []AlertRule{
				{
					Name:      "QueueWaitTimeHigh",
					Condition: "compliance < 90",
					Duration:  15 * time.Minute,
					Severity:  SeverityWarning,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
			Enabled:   true,
		},
		{
			ID:          "slo-gpu-utilization",
			Name:        "GPU Utilization",
			Description: "Average GPU utilization above 70% for training jobs",
			ServiceName: "quantum-gpu",
			Type:        SLOTypeGPUUtilization,
			Target:      70.0,
			Window:      WindowRolling24Hour,
			Labels: map[string]string{
				"workload_type": "training",
			},
			CreatedAt: now,
			UpdatedAt: now,
			Enabled:   true,
		},
		{
			ID:          "slo-preemption-rate",
			Name:        "Preemption Rate",
			Description: "Less than 5% of jobs preempted",
			ServiceName: "quantum-scheduler",
			Type:        SLOTypePreemptionRate,
			Target:      95.0, // 95% NOT preempted = 5% preemption rate
			Window:      WindowRolling7Day,
			Alerts: []AlertRule{
				{
					Name:      "PreemptionRateHigh",
					Condition: "preemption_rate > 10",
					Duration:  1 * time.Hour,
					Severity:  SeverityWarning,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
			Enabled:   true,
		},
	}
}

// RegisterSLO registers a new SLO definition
func (m *SLOManager) RegisterSLO(ctx context.Context, slo *SLODefinition) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if slo.ID == "" {
		return fmt.Errorf("SLO ID is required")
	}

	// Apply default error budget policy if not specified
	if slo.ErrorBudgetPolicy == nil && m.config.DefaultErrorBudgetPolicy != nil {
		slo.ErrorBudgetPolicy = m.config.DefaultErrorBudgetPolicy
	}

	// Calculate monthly budget if not set
	if slo.ErrorBudgetPolicy != nil && slo.ErrorBudgetPolicy.MonthlyBudgetMinutes == 0 {
		// Calculate from target: (100 - target) / 100 * 30 days * 24 hours * 60 minutes
		errorRate := (100 - slo.Target) / 100
		slo.ErrorBudgetPolicy.MonthlyBudgetMinutes = errorRate * 30 * 24 * 60
	}

	m.definitions[slo.ID] = slo

	// Index by tenant
	if slo.TenantID != "" {
		m.tenantSLOs[slo.TenantID] = append(m.tenantSLOs[slo.TenantID], slo.ID)
	}

	// Initialize status cache
	m.statusCache[slo.ID] = &SLOStatus{
		SLO:           slo,
		TargetValue:   slo.Target,
		IsCompliant:   true,
		LastMeasurement: time.Now(),
	}

	return nil
}

// GetSLO returns an SLO definition by ID
func (m *SLOManager) GetSLO(ctx context.Context, id string) (*SLODefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	slo, ok := m.definitions[id]
	if !ok {
		return nil, fmt.Errorf("SLO not found: %s", id)
	}
	return slo, nil
}

// GetTenantSLOs returns all SLOs for a tenant (including global ones)
func (m *SLOManager) GetTenantSLOs(ctx context.Context, tenantID string) ([]*SLODefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var slos []*SLODefinition

	// Add global SLOs (empty tenant)
	for _, slo := range m.definitions {
		if slo.TenantID == "" {
			slos = append(slos, slo)
		}
	}

	// Add tenant-specific SLOs
	if tenantIDs, ok := m.tenantSLOs[tenantID]; ok {
		for _, id := range tenantIDs {
			if slo, ok := m.definitions[id]; ok {
				slos = append(slos, slo)
			}
		}
	}

	return slos, nil
}

// RecordSLI records a new SLI measurement
func (m *SLOManager) RecordSLI(ctx context.Context, sli *SLI) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Validate SLO exists
	slo, ok := m.definitions[sli.SLORef]
	if !ok {
		return fmt.Errorf("SLO not found: %s", sli.SLORef)
	}

	if !slo.Enabled {
		return nil // Silently ignore disabled SLOs
	}

	// Calculate percentage if not set
	if sli.Total > 0 && sli.Percentage == 0 {
		sli.Percentage = float64(sli.Good) / float64(sli.Total) * 100
	}

	// Store in buffer
	m.sliBuffer.Add(sli.SLORef, *sli)

	// Update status cache
	m.updateStatusCache(sli.SLORef)

	return nil
}

// GetSLOStatus returns the current status of an SLO
func (m *SLOManager) GetSLOStatus(ctx context.Context, id string) (*SLOStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	status, ok := m.statusCache[id]
	if !ok {
		return nil, fmt.Errorf("SLO not found: %s", id)
	}

	// Clone to avoid races
	statusCopy := *status
	return &statusCopy, nil
}

// GetAllSLOStatuses returns status for all SLOs
func (m *SLOManager) GetAllSLOStatuses(ctx context.Context) ([]*SLOStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]*SLOStatus, 0, len(m.statusCache))
	for _, status := range m.statusCache {
		statusCopy := *status
		statuses = append(statuses, &statusCopy)
	}
	return statuses, nil
}

// updateStatusCache recalculates SLO status from SLI buffer
func (m *SLOManager) updateStatusCache(sloID string) {
	slo, ok := m.definitions[sloID]
	if !ok {
		return
	}

	status, ok := m.statusCache[sloID]
	if !ok {
		status = &SLOStatus{SLO: slo}
		m.statusCache[sloID] = status
	}

	// Get SLIs for the window
	windowDuration := windowToDuration(slo.Window)
	slis := m.sliBuffer.GetWindow(sloID, windowDuration)

	if len(slis) == 0 {
		return
	}

	// Calculate compliance based on SLO type
	switch slo.Type {
	case SLOTypeAvailability, SLOTypeJobCompletion:
		// Ratio-based: sum(good) / sum(total)
		var totalGood, totalCount int64
		for _, sli := range slis {
			totalGood += sli.Good
			totalCount += sli.Total
		}
		if totalCount > 0 {
			status.CurrentValue = float64(totalGood) / float64(totalCount) * 100
		}

	case SLOTypeLatency, SLOTypeSchedulingLatency, SLOTypeQueueWaitTime:
		// Percentile-based: percentage meeting threshold
		var goodCount, totalCount int64
		for _, sli := range slis {
			if sli.Value <= slo.Threshold {
				goodCount++
			}
			totalCount++
		}
		if totalCount > 0 {
			status.CurrentValue = float64(goodCount) / float64(totalCount) * 100
		}

	case SLOTypeGPUUtilization:
		// Average-based
		var sum float64
		for _, sli := range slis {
			sum += sli.Value
		}
		if len(slis) > 0 {
			status.CurrentValue = sum / float64(len(slis))
		}

	case SLOTypePreemptionRate:
		// Inverse ratio: we track non-preempted
		var notPreempted, total int64
		for _, sli := range slis {
			notPreempted += sli.Good
			total += sli.Total
		}
		if total > 0 {
			status.CurrentValue = float64(notPreempted) / float64(total) * 100
		}

	case SLOTypeThroughput, SLOTypeErrorRate:
		// Use the percentage directly
		var sum float64
		for _, sli := range slis {
			sum += sli.Percentage
		}
		if len(slis) > 0 {
			status.CurrentValue = sum / float64(len(slis))
		}
	}

	// Update compliance
	status.IsCompliant = status.CurrentValue >= slo.Target
	status.CompliancePercent = status.CurrentValue
	status.TargetValue = slo.Target
	status.LastMeasurement = time.Now()

	// Calculate error budget
	if slo.ErrorBudgetPolicy != nil {
		m.calculateErrorBudget(status, slis)
	}
}

// calculateErrorBudget calculates error budget consumption and burn rate
func (m *SLOManager) calculateErrorBudget(status *SLOStatus, slis []SLI) {
	policy := status.SLO.ErrorBudgetPolicy
	if policy == nil || policy.MonthlyBudgetMinutes == 0 {
		return
	}

	// Total budget in the measurement window
	windowDuration := windowToDuration(status.SLO.Window)
	windowMinutes := windowDuration.Minutes()
	errorBudgetMinutes := (100 - status.SLO.Target) / 100 * windowMinutes

	status.ErrorBudgetTotal = errorBudgetMinutes

	// Calculate consumed budget
	var errorMinutes float64
	for i := 1; i < len(slis); i++ {
		prev := slis[i-1]
		curr := slis[i]
		interval := curr.Timestamp.Sub(prev.Timestamp).Minutes()

		// If SLI was bad, count the time
		if curr.Percentage < status.SLO.Target {
			errorMinutes += interval
		}
	}

	status.ErrorBudgetConsumed = (errorMinutes / errorBudgetMinutes) * 100
	if status.ErrorBudgetConsumed > 100 {
		status.ErrorBudgetConsumed = 100
	}
	status.ErrorBudgetRemaining = errorBudgetMinutes - errorMinutes
	if status.ErrorBudgetRemaining < 0 {
		status.ErrorBudgetRemaining = 0
	}

	// Calculate burn rate (rate of budget consumption relative to expected)
	// A burn rate of 1.0 means consuming budget exactly as expected
	// A burn rate > 1.0 means consuming faster than sustainable
	if len(slis) > 1 {
		measuredDuration := slis[len(slis)-1].Timestamp.Sub(slis[0].Timestamp)
		if measuredDuration > 0 {
			expectedBurnMinutes := (100 - status.SLO.Target) / 100 * measuredDuration.Minutes()
			if expectedBurnMinutes > 0 {
				status.BurnRate = errorMinutes / expectedBurnMinutes
			}
		}
	}
}

// RegisterCollector adds an SLI collector
func (m *SLOManager) RegisterCollector(collector SLICollector) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.collectors = append(m.collectors, collector)
}

// RegisterNotifier adds an alert notifier
func (m *SLOManager) RegisterNotifier(notifier AlertNotifier) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notifiers = append(m.notifiers, notifier)
}

// Start begins background collection and evaluation
func (m *SLOManager) Start() {
	// Collection loop
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(m.config.CollectionInterval)
		defer ticker.Stop()

		for {
			select {
			case <-m.ctx.Done():
				return
			case <-ticker.C:
				m.collectAll()
			}
		}
	}()

	// Alert evaluation loop
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(m.config.AlertEvaluationInterval)
		defer ticker.Stop()

		for {
			select {
			case <-m.ctx.Done():
				return
			case <-ticker.C:
				m.evaluateAlerts()
			}
		}
	}()

	// Cleanup loop
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		for {
			select {
			case <-m.ctx.Done():
				return
			case <-ticker.C:
				m.sliBuffer.Cleanup()
			}
		}
	}()
}

// Stop halts background workers
func (m *SLOManager) Stop() {
	m.cancel()
	m.wg.Wait()
}

// collectAll runs all registered collectors
func (m *SLOManager) collectAll() {
	m.mu.RLock()
	collectors := make([]SLICollector, len(m.collectors))
	copy(collectors, m.collectors)
	m.mu.RUnlock()

	for _, collector := range collectors {
		slis, err := collector.Collect(m.ctx)
		if err != nil {
			continue // Log in production
		}

		for _, sli := range slis {
			m.RecordSLI(m.ctx, &sli)
		}
	}
}

// evaluateAlerts checks all SLOs and fires/resolves alerts
func (m *SLOManager) evaluateAlerts() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for sloID, status := range m.statusCache {
		slo := m.definitions[sloID]
		if slo == nil || !slo.Enabled {
			continue
		}

		for _, rule := range slo.Alerts {
			alertKey := fmt.Sprintf("%s/%s", sloID, rule.Name)
			shouldFire := m.evaluateAlertCondition(status, rule)

			existingAlert, exists := m.activeAlerts[alertKey]

			if shouldFire && !exists {
				// Fire new alert
				alert := &Alert{
					ID:       alertKey,
					SLOID:    sloID,
					Rule:     rule.Name,
					Severity: rule.Severity,
					FiredAt:  time.Now(),
					Message:  fmt.Sprintf("SLO %s: %s triggered", slo.Name, rule.Name),
					Labels:   slo.Labels,
					Runbook:  rule.Runbook,
				}

				if !m.isSilenced(alert) {
					m.activeAlerts[alertKey] = alert
					m.notifyAlertFired(alert)
				}
			} else if !shouldFire && exists {
				// Resolve alert
				delete(m.activeAlerts, alertKey)
				m.notifyAlertResolved(existingAlert)
			}
		}
	}
}

// evaluateAlertCondition checks if an alert condition is met
func (m *SLOManager) evaluateAlertCondition(status *SLOStatus, rule AlertRule) bool {
	// Simple condition evaluation
	switch {
	case rule.Condition == "burn_rate > 14.4":
		return status.BurnRate > 14.4
	case rule.Condition == "burn_rate > 6":
		return status.BurnRate > 6.0
	case rule.Condition == "compliance < 99.0":
		return status.CompliancePercent < 99.0
	case rule.Condition == "compliance < 90":
		return status.CompliancePercent < 90.0
	case rule.Condition == "preemption_rate > 10":
		return (100 - status.CompliancePercent) > 10.0
	default:
		return false
	}
}

// isSilenced checks if an alert matches any active silence
func (m *SLOManager) isSilenced(alert *Alert) bool {
	now := time.Now()
	for _, silence := range m.silences {
		if now.After(silence.EndsAt) || now.Before(silence.StartsAt) {
			continue
		}

		// Check matchers
		matches := true
		for key, value := range silence.Matchers {
			if alert.Labels[key] != value {
				matches = false
				break
			}
		}
		if matches {
			alert.Silenced = true
			alert.SilenceID = silence.ID
			return true
		}
	}
	return false
}

// notifyAlertFired sends notifications for a new alert
func (m *SLOManager) notifyAlertFired(alert *Alert) {
	for _, notifier := range m.notifiers {
		go notifier.Notify(m.ctx, alert)
	}
}

// notifyAlertResolved sends resolution notifications
func (m *SLOManager) notifyAlertResolved(alert *Alert) {
	for _, notifier := range m.notifiers {
		go notifier.Resolve(m.ctx, alert)
	}
}

// CreateSilence creates an alert silence
func (m *SLOManager) CreateSilence(ctx context.Context, silence *AlertSilence) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if silence.ID == "" {
		silence.ID = fmt.Sprintf("silence-%d", time.Now().UnixNano())
	}

	m.silences[silence.ID] = silence
	return nil
}

// DeleteSilence removes an alert silence
func (m *SLOManager) DeleteSilence(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.silences, id)
	return nil
}

// GetActiveAlerts returns all active alerts
func (m *SLOManager) GetActiveAlerts(ctx context.Context) ([]*Alert, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	alerts := make([]*Alert, 0, len(m.activeAlerts))
	for _, alert := range m.activeAlerts {
		alertCopy := *alert
		alerts = append(alerts, &alertCopy)
	}
	return alerts, nil
}

// SLI Buffer implementation

func newSLIBuffer(maxSize int, maxAge time.Duration) *SLIBuffer {
	return &SLIBuffer{
		data:    make(map[string][]SLI),
		maxSize: maxSize,
		maxAge:  maxAge,
	}
}

func (b *SLIBuffer) Add(sloID string, sli SLI) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.data[sloID] = append(b.data[sloID], sli)

	// Trim if too large
	if len(b.data[sloID]) > b.maxSize {
		b.data[sloID] = b.data[sloID][len(b.data[sloID])-b.maxSize:]
	}
}

func (b *SLIBuffer) GetWindow(sloID string, window time.Duration) []SLI {
	b.mu.RLock()
	defer b.mu.RUnlock()

	slis, ok := b.data[sloID]
	if !ok {
		return nil
	}

	cutoff := time.Now().Add(-window)
	var result []SLI
	for _, sli := range slis {
		if sli.Timestamp.After(cutoff) {
			result = append(result, sli)
		}
	}
	return result
}

func (b *SLIBuffer) Cleanup() {
	b.mu.Lock()
	defer b.mu.Unlock()

	cutoff := time.Now().Add(-b.maxAge)
	for sloID, slis := range b.data {
		var kept []SLI
		for _, sli := range slis {
			if sli.Timestamp.After(cutoff) {
				kept = append(kept, sli)
			}
		}
		b.data[sloID] = kept
	}
}

// Helper functions

func windowToDuration(window SLOWindow) time.Duration {
	switch window {
	case WindowRolling1Hour:
		return 1 * time.Hour
	case WindowRolling6Hour:
		return 6 * time.Hour
	case WindowRolling24Hour:
		return 24 * time.Hour
	case WindowRolling7Day:
		return 7 * 24 * time.Hour
	case WindowRolling30Day:
		return 30 * 24 * time.Hour
	case WindowCalendarDay:
		return 24 * time.Hour
	case WindowCalendarWeek:
		return 7 * 24 * time.Hour
	case WindowCalendarMonth:
		return 30 * 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// ============================================================================
// Built-in SLI Collectors
// ============================================================================

// SchedulingLatencyCollector collects scheduling latency metrics
type SchedulingLatencyCollector struct {
	// In production, this would connect to the scheduler metrics
	latencyChannel chan float64
	mu             sync.Mutex
	samples        []float64
}

// NewSchedulingLatencyCollector creates a new scheduling latency collector
func NewSchedulingLatencyCollector() *SchedulingLatencyCollector {
	return &SchedulingLatencyCollector{
		latencyChannel: make(chan float64, 10000),
		samples:        make([]float64, 0),
	}
}

func (c *SchedulingLatencyCollector) Name() string {
	return "scheduling_latency"
}

func (c *SchedulingLatencyCollector) SupportedTypes() []SLOType {
	return []SLOType{SLOTypeSchedulingLatency}
}

// RecordLatency records a scheduling latency sample
func (c *SchedulingLatencyCollector) RecordLatency(latencyMs float64) {
	select {
	case c.latencyChannel <- latencyMs:
	default:
		// Channel full, drop sample
	}
}

func (c *SchedulingLatencyCollector) Collect(ctx context.Context) ([]SLI, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Drain channel
	for {
		select {
		case latency := <-c.latencyChannel:
			c.samples = append(c.samples, latency)
		default:
			goto done
		}
	}
done:

	if len(c.samples) == 0 {
		return nil, nil
	}

	// Calculate percentiles
	sort.Float64s(c.samples)

	p50 := percentile(c.samples, 50)
	p99 := percentile(c.samples, 99)

	now := time.Now()
	slis := []SLI{
		{
			Timestamp: now,
			SLORef:    "slo-scheduling-latency-p99",
			Value:     p99,
			Labels: map[string]string{
				"percentile": "p99",
			},
		},
	}

	// For threshold-based SLO, count good/bad
	threshold := 100.0 // 100ms
	var good int64
	for _, s := range c.samples {
		if s <= threshold {
			good++
		}
	}
	slis[0].Good = good
	slis[0].Total = int64(len(c.samples))
	slis[0].Percentage = float64(good) / float64(len(c.samples)) * 100

	// Keep p50 for reference
	_ = p50

	// Clear samples
	c.samples = c.samples[:0]

	return slis, nil
}

// JobCompletionCollector collects job completion metrics
type JobCompletionCollector struct {
	mu         sync.Mutex
	succeeded  int64
	failed     int64
	total      int64
}

// NewJobCompletionCollector creates a new job completion collector
func NewJobCompletionCollector() *JobCompletionCollector {
	return &JobCompletionCollector{}
}

func (c *JobCompletionCollector) Name() string {
	return "job_completion"
}

func (c *JobCompletionCollector) SupportedTypes() []SLOType {
	return []SLOType{SLOTypeJobCompletion}
}

// RecordJobCompletion records a job completion event
func (c *JobCompletionCollector) RecordJobCompletion(success bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.total++
	if success {
		c.succeeded++
	} else {
		c.failed++
	}
}

func (c *JobCompletionCollector) Collect(ctx context.Context) ([]SLI, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.total == 0 {
		return nil, nil
	}

	sli := SLI{
		Timestamp:  time.Now(),
		SLORef:     "slo-job-success-rate",
		Good:       c.succeeded,
		Total:      c.total,
		Percentage: float64(c.succeeded) / float64(c.total) * 100,
	}

	// Reset counters
	c.succeeded = 0
	c.failed = 0
	c.total = 0

	return []SLI{sli}, nil
}

// GPUUtilizationCollector collects GPU utilization metrics
type GPUUtilizationCollector struct {
	mu      sync.Mutex
	samples []float64
}

// NewGPUUtilizationCollector creates a new GPU utilization collector
func NewGPUUtilizationCollector() *GPUUtilizationCollector {
	return &GPUUtilizationCollector{
		samples: make([]float64, 0),
	}
}

func (c *GPUUtilizationCollector) Name() string {
	return "gpu_utilization"
}

func (c *GPUUtilizationCollector) SupportedTypes() []SLOType {
	return []SLOType{SLOTypeGPUUtilization}
}

// RecordUtilization records a GPU utilization sample
func (c *GPUUtilizationCollector) RecordUtilization(utilization float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.samples = append(c.samples, utilization)
}

func (c *GPUUtilizationCollector) Collect(ctx context.Context) ([]SLI, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.samples) == 0 {
		return nil, nil
	}

	// Calculate average
	var sum float64
	for _, s := range c.samples {
		sum += s
	}
	avg := sum / float64(len(c.samples))

	sli := SLI{
		Timestamp: time.Now(),
		SLORef:    "slo-gpu-utilization",
		Value:     avg,
		Labels: map[string]string{
			"metric": "average",
		},
	}

	// Clear samples
	c.samples = c.samples[:0]

	return []SLI{sli}, nil
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}

	index := (p / 100) * float64(len(sorted)-1)
	lower := int(math.Floor(index))
	upper := int(math.Ceil(index))

	if lower == upper {
		return sorted[lower]
	}

	weight := index - float64(lower)
	return sorted[lower]*(1-weight) + sorted[upper]*weight
}

// ============================================================================
// Built-in Alert Notifiers
// ============================================================================

// LogNotifier logs alerts (for development/testing)
type LogNotifier struct {
	logger func(format string, args ...interface{})
}

// NewLogNotifier creates a new log notifier
func NewLogNotifier(logger func(format string, args ...interface{})) *LogNotifier {
	return &LogNotifier{logger: logger}
}

func (n *LogNotifier) Name() string {
	return "log"
}

func (n *LogNotifier) Notify(ctx context.Context, alert *Alert) error {
	n.logger("[ALERT FIRED] %s: %s (severity=%s)", alert.SLOID, alert.Message, alert.Severity)
	return nil
}

func (n *LogNotifier) Resolve(ctx context.Context, alert *Alert) error {
	n.logger("[ALERT RESOLVED] %s: %s", alert.SLOID, alert.Rule)
	return nil
}

// WebhookNotifier sends alerts to a webhook
type WebhookNotifier struct {
	webhookURL string
	client     interface{} // *http.Client in production
}

// NewWebhookNotifier creates a new webhook notifier
func NewWebhookNotifier(url string) *WebhookNotifier {
	return &WebhookNotifier{
		webhookURL: url,
	}
}

func (n *WebhookNotifier) Name() string {
	return "webhook"
}

func (n *WebhookNotifier) Notify(ctx context.Context, alert *Alert) error {
	// In production: HTTP POST to webhookURL with alert payload
	return nil
}

func (n *WebhookNotifier) Resolve(ctx context.Context, alert *Alert) error {
	// In production: HTTP POST to webhookURL with resolution payload
	return nil
}

// PagerDutyNotifier sends alerts to PagerDuty
type PagerDutyNotifier struct {
	routingKey string
	client     interface{} // PagerDuty client
}

// NewPagerDutyNotifier creates a new PagerDuty notifier
func NewPagerDutyNotifier(routingKey string) *PagerDutyNotifier {
	return &PagerDutyNotifier{
		routingKey: routingKey,
	}
}

func (n *PagerDutyNotifier) Name() string {
	return "pagerduty"
}

func (n *PagerDutyNotifier) Notify(ctx context.Context, alert *Alert) error {
	// In production: Create PagerDuty incident
	// Only page for SeverityPage alerts
	if alert.Severity != SeverityPage {
		return nil
	}
	return nil
}

func (n *PagerDutyNotifier) Resolve(ctx context.Context, alert *Alert) error {
	// In production: Resolve PagerDuty incident
	return nil
}

// SlackNotifier sends alerts to Slack
type SlackNotifier struct {
	webhookURL string
	channel    string
}

// NewSlackNotifier creates a new Slack notifier
func NewSlackNotifier(webhookURL, channel string) *SlackNotifier {
	return &SlackNotifier{
		webhookURL: webhookURL,
		channel:    channel,
	}
}

func (n *SlackNotifier) Name() string {
	return "slack"
}

func (n *SlackNotifier) Notify(ctx context.Context, alert *Alert) error {
	// In production: Send Slack message with alert details
	return nil
}

func (n *SlackNotifier) Resolve(ctx context.Context, alert *Alert) error {
	// In production: Send Slack message with resolution
	return nil
}
