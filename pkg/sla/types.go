package sla

import (
	"time"
)

// SLADefinition represents a complete Service Level Agreement
type SLADefinition struct {
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Version      string           `json:"version"`
	Effective    time.Time        `json:"effective"`
	Objectives   []SLO            `json:"objectives"`
	Penalties    []SLAPenalty     `json:"penalties"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

// SLO (Service Level Objective) defines a specific performance goal
type SLO struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	MetricType       MetricType        `json:"metricType"`
	Target           float64           `json:"target"`           // e.g., 99.9 for availability
	TargetUnit       string            `json:"targetUnit"`       // %, ms, count
	MeasurementWindow MeasurementWindow `json:"measurementWindow"`
	Threshold        float64           `json:"threshold"`        // Alert threshold
	ThresholdType    ThresholdType     `json:"thresholdType"`    // Below or Above
	Enabled          bool              `json:"enabled"`
	Weight           float64           `json:"weight"`           // For composite SLOs (0-1)
	Tags             []string          `json:"tags,omitempty"`
}

// MetricType defines the types of metrics we track
type MetricType string

const (
	MetricAvailability      MetricType = "availability"       // System uptime %
	MetricLatency          MetricType = "latency"           // Response time
	MetricSuccessRate      MetricType = "success_rate"      // Job success %
	MetricThroughput       MetricType = "throughput"        // Jobs per second
	MetricErrorRate        MetricType = "error_rate"        // Error percentage
	MetricCapacity         MetricType = "capacity"          // Resource utilization
	MetricQueueDepth       MetricType = "queue_depth"       // Pending jobs
	MetricResourceWaitTime MetricType = "resource_wait_time" // Time to get resources
)

// MeasurementWindow defines the time period for SLO measurement
type MeasurementWindow struct {
	Duration  time.Duration `json:"duration"`  // 1m, 5m, 1h, 24h, 7d, 30d
	Rolling   bool          `json:"rolling"`   // Rolling window vs calendar alignment
	Alignment string        `json:"alignment"` // For calendar windows: "daily", "weekly", "monthly"
}

// ThresholdType defines how to evaluate the threshold
type ThresholdType string

const (
	ThresholdBelow  ThresholdType = "below"  // Alert when metric falls below threshold
	ThresholdAbove  ThresholdType = "above"  // Alert when metric exceeds threshold
	ThresholdEquals ThresholdType = "equals" // Alert when metric equals threshold
)

// SLAPenalty defines consequences for SLO breaches
type SLAPenalty struct {
	ID              string         `json:"id"`
	SLOId           string         `json:"sloId"`
	BreachLevel     BreachLevel    `json:"breachLevel"`
	Description     string         `json:"description"`
	CreditPercentage float64       `json:"creditPercentage"` // % refund
	Action          PenaltyAction  `json:"action"`
	Conditions      []string       `json:"conditions,omitempty"`
}

// BreachLevel defines severity of SLO breach
type BreachLevel string

const (
	BreachMinor    BreachLevel = "minor"    // 0-10% below target
	BreachMajor    BreachLevel = "major"    // 10-25% below target
	BreachCritical BreachLevel = "critical" // >25% below target
)

// PenaltyAction defines what happens on breach
type PenaltyAction string

const (
	PenaltyCredit          PenaltyAction = "credit"            // Account credit
	PenaltyRefund          PenaltyAction = "refund"            // Direct refund
	PenaltyServiceUpgrade  PenaltyAction = "service_upgrade"  // Free upgrade
	PenaltyExtendedSupport PenaltyAction = "extended_support" // Extended support
	PenaltySLAAdjustment   PenaltyAction = "sla_adjustment"   // Adjust SLO
)

// SLIMetrics represents current Service Level Indicator values
type SLIMetrics struct {
	Timestamp          time.Time              `json:"timestamp"`
	Window             MeasurementWindow      `json:"window"`
	Availability       *AvailabilityMetric    `json:"availability,omitempty"`
	Latency            *LatencyMetric         `json:"latency,omitempty"`
	SuccessRate        *SuccessRateMetric     `json:"successRate,omitempty"`
	ErrorRate          *ErrorRateMetric       `json:"errorRate,omitempty"`
	Throughput         *ThroughputMetric      `json:"throughput,omitempty"`
	ResourceUtilization *ResourceUtilMetric   `json:"resourceUtilization,omitempty"`
	QueueDepth         *QueueDepthMetric      `json:"queueDepth,omitempty"`
	CustomMetrics      map[string]MetricValue `json:"customMetrics,omitempty"`
}

// AvailabilityMetric tracks system availability
type AvailabilityMetric struct {
	CurrentPercentage float64   `json:"currentPercentage"` // 0-100
	UptimeSeconds     float64   `json:"uptimeSeconds"`
	DowntimeSeconds   float64   `json:"downtimeSeconds"`
	OutageCount       int       `json:"outageCount"`
	Outages           []Outage  `json:"outages,omitempty"`
}

// Outage represents a downtime period
type Outage struct {
	StartTime   time.Time `json:"startTime"`
	EndTime     time.Time `json:"endTime,omitempty"`
	Duration    time.Duration `json:"duration"`
	AffectedSystems []string `json:"affectedSystems"`
	Reason      string    `json:"reason,omitempty"`
	Resolved    bool      `json:"resolved"`
}

// LatencyMetric tracks response times
type LatencyMetric struct {
	P50  time.Duration `json:"p50"`  // Median
	P90  time.Duration `json:"p90"`  // 90th percentile
	P95  time.Duration `json:"p95"`  // 95th percentile
	P99  time.Duration `json:"p99"`  // 99th percentile
	P999 time.Duration `json:"p999"` // 99.9th percentile
	Mean time.Duration `json:"mean"`
	Max  time.Duration `json:"max"`
	Min  time.Duration `json:"min"`
	Count int64        `json:"count"` // Total measurements
}

// SuccessRateMetric tracks job/policy success rates
type SuccessRateMetric struct {
	SuccessPercentage float64 `json:"successPercentage"` // 0-100
	TotalRequests     int64   `json:"totalRequests"`
	SuccessfulCount   int64   `json:"successfulCount"`
	FailedCount       int64   `json:"failedCount"`
}

// ErrorRateMetric tracks error rates
type ErrorRateMetric struct {
	ErrorPercentage float64            `json:"errorPercentage"` // 0-100
	TotalRequests   int64              `json:"totalRequests"`
	ErrorCount      int64              `json:"errorCount"`
	ErrorsByType    map[string]int64   `json:"errorsByType,omitempty"`
	ErrorsByCode    map[string]int64   `json:"errorsByCode,omitempty"`
}

// ThroughputMetric tracks processing rate
type ThroughputMetric struct {
	RequestsPerSecond float64 `json:"requestsPerSecond"`
	TotalRequests     int64   `json:"totalRequests"`
	AverageDuration   time.Duration `json:"averageDuration"`
	PeakRPS           float64 `json:"peakRPS"` // Peak requests per second
}

// ResourceUtilMetric tracks resource utilization
type ResourceUtilMetric struct {
	CPUPercentage    float64 `json:"cpuPercentage"`
	MemoryPercentage float64 `json:"memoryPercentage"`
	GPUPercentage    float64 `json:"gpuPercentage"`
	StoragePercentage float64 `json:"storagePercentage"`
	NetworkPercentage float64 `json:"networkPercentage"`
}

// QueueDepthMetric tracks queue length
type QueueDepthMetric struct {
	CurrentDepth   int     `json:"currentDepth"`
	AverageDepth   float64 `json:"averageDepth"`
	PeakDepth      int     `json:"peakDepth"`
	WaitTimeP50    time.Duration `json:"waitTimeP50"`
	WaitTimeP95    time.Duration `json:"waitTimeP95"`
	WaitTimeP99    time.Duration `json:"waitTimeP99"`
}

// MetricValue represents a generic metric value
type MetricValue struct {
	Value     float64   `json:"value"`
	Timestamp time.Time `json:"timestamp"`
	Labels    map[string]string `json:"labels,omitempty"`
}

// SLOStatus represents the current status of an SLO
type SLOStatus struct {
	SLOId              string        `json:"sloId"`
	SLOName            string        `json:"sloName"`
	CurrentValue       float64       `json:"currentValue"`
	TargetValue        float64       `json:"targetValue"`
	CompliancePercent  float64       `json:"compliancePercent"` // % of time meeting target
	Status             ComplianceStatus `json:"status"`
	BreachingSince     *time.Time    `json:"breachingSince,omitempty"`
	BreachDuration     time.Duration `json:"breachDuration"`
	BreachLevel        BreachLevel   `json:"breachLevel,omitempty"`
	MeasurementWindow  MeasurementWindow `json:"measurementWindow"`
	LastUpdated        time.Time     `json:"lastUpdated"`
	Trend              []float64     `json:"trend,omitempty"` // Historical values
}

// ComplianceStatus represents SLO compliance state
type ComplianceStatus string

const (
	StatusCompliant    ComplianceStatus = "compliant"     // Meeting target
	StatusWarning      ComplianceStatus = "warning"       // Near threshold
	StatusBreaching    ComplianceStatus = "breaching"     // Below target
	StatusUnknown      ComplianceStatus = "unknown"       // Insufficient data
)

// SLAReport represents a comprehensive SLA compliance report
type SLAReport struct {
	ReportID          string           `json:"reportId"`
	Period            ReportPeriod     `json:"period"`
	SLAName           string           `json:"slaName"`
	SLAVersion        string           `json:"slaVersion"`
	OverallCompliance float64          `json:"overallCompliance"` // 0-100
	SLOStatuses       []SLOStatus      `json:"sloStatuses"`
	Breaches          []BreachEvent    `json:"breaches"`
	Credits           []CreditApplied  `json:"credits,omitempty"`
	Recommendations   []string         `json:"recommendations,omitempty"`
	Metadata          map[string]string `json:"metadata,omitempty"`
	GeneratedAt       time.Time        `json:"generatedAt"`
}

// ReportPeriod defines the reporting time period
type ReportPeriod struct {
	StartTime time.Time `json:"startTime"`
	EndTime   time.Time `json:"endTime"`
	Type      string    `json:"type"` // daily, weekly, monthly, custom
}

// BreachEvent represents an SLO breach occurrence
type BreachEvent struct {
	EventID       string         `json:"eventId"`
	SLOId         string         `json:"sloId"`
	SLOName       string         `json:"sloName"`
	BreachLevel   BreachLevel    `json:"breachLevel"`
	StartTime     time.Time      `json:"startTime"`
	EndTime       time.Time      `json:"endTime,omitempty"`
	Duration      time.Duration  `json:"duration"`
	CurrentValue  float64        `json:"currentValue"`
	TargetValue   float64        `json:"targetValue"`
	Impact        string         `json:"impact"`
	Resolved      bool           `json:"resolved"`
	AffectedUsers []string       `json:"affectedUsers,omitempty"`
}

// CreditApplied represents a credit/payout applied due to breach
type CreditApplied struct {
	EventID         string    `json:"eventId"`
	Amount          float64   `json:"amount"`
	Currency        string    `json:"currency"`
	AppliedDate     time.Time `json:"appliedDate"`
	ExpiresDate     time.Time `json:"expiresDate,omitempty"`
	Description     string    `json:"description"`
	InvoiceID       string    `json:"invoiceId,omitempty"`
}

// SLASummary represents a high-level SLA summary
type SLASummary struct {
	TotalSLOs        int              `json:"totalSLOs"`
	CompliantSLOs    int              `json:"compliantSLOs"`
	WarningSLOs      int              `json:"warningSLOs"`
	BreachingSLOs    int              `json:"breachingSLOs"`
	OverallScore     float64          `json:"overallScore"`     // 0-100
	Trend            string           `json:"trend"`            // improving, stable, declining
	TopBreaches      []string         `json:"topBreaches,omitempty"`
}

// DefaultSLADefinition returns the standard SLA definition for QuantumHPC
func DefaultSLADefinition() *SLADefinition {
	now := time.Now()
	return &SLADefinition{
		Name:        "quantumhpc-standard",
		Description: "Standard Service Level Agreement for QuantumHPC Scheduler",
		Version:     "1.0.0",
		Effective:   now,
		Objectives: []SLO{
			{
				ID:          "job-submission-latency",
				Name:        "Job Submission Latency",
				Description: "Time to accept and queue a job submission",
				MetricType:  MetricLatency,
				Target:      100, // 100ms
				TargetUnit:  "ms",
				MeasurementWindow: MeasurementWindow{
					Duration: 24 * time.Hour,
					Rolling:  true,
				},
				Threshold:     150, // Alert at 150ms
				ThresholdType: ThresholdAbove,
				Enabled:       true,
				Weight:        0.3,
				Tags:          []string{"latency", "performance", "critical"},
			},
			{
				ID:          "job-success-rate",
				Name:        "Job Success Rate",
				Description: "Percentage of jobs that complete successfully",
				MetricType:  MetricSuccessRate,
				Target:      99.9, // 99.9%
				TargetUnit:  "%",
				MeasurementWindow: MeasurementWindow{
					Duration: 30 * 24 * time.Hour, // Monthly
					Rolling:  true,
				},
				Threshold:     99.5, // Alert at 99.5%
				ThresholdType: ThresholdBelow,
				Enabled:       true,
				Weight:        0.3,
				Tags:          []string{"reliability", "critical"},
			},
			{
				ID:          "scheduler-uptime",
				Name:        "Scheduler Availability",
				Description: "Percentage of time the scheduler is operational",
				MetricType:  MetricAvailability,
				Target:      99.95, // 99.95%
				TargetUnit:  "%",
				MeasurementWindow: MeasurementWindow{
					Duration: 30 * 24 * time.Hour, // Monthly
					Rolling:  true,
				},
				Threshold:     99.9, // Alert at 99.9%
				ThresholdType: ThresholdBelow,
				Enabled:       true,
				Weight:        0.25,
				Tags:          []string{"availability", "critical"},
			},
			{
				ID:          "api-availability",
				Name:        "API Availability",
				Description: "Percentage of time the API is accessible",
				MetricType:  MetricAvailability,
				Target:      99.9, // 99.9%
				TargetUnit:  "%",
				MeasurementWindow: MeasurementWindow{
					Duration: 30 * 24 * time.Hour, // Monthly
					Rolling:  true,
				},
				Threshold:     99.5, // Alert at 99.5%
				ThresholdType: ThresholdBelow,
				Enabled:       true,
				Weight:        0.15,
				Tags:          []string{"availability", "api"},
			},
		},
		Penalties: []SLAPenalty{
			{
				ID:           "credit-minor",
				SLOId:        "*",
				BreachLevel:  BreachMinor,
				Description:  "5% service credit for minor breaches",
				CreditPercentage: 5.0,
				Action:       PenaltyCredit,
			},
			{
				ID:           "credit-major",
				SLOId:        "*",
				BreachLevel:  BreachMajor,
				Description:  "15% service credit for major breaches",
				CreditPercentage: 15.0,
				Action:       PenaltyCredit,
			},
			{
				ID:           "credit-critical",
				SLOId:        "*",
				BreachLevel:  BreachCritical,
				Description:  "50% service credit for critical breaches",
				CreditPercentage: 50.0,
				Action:       PenaltyCredit,
			},
		},
		Metadata: map[string]string{
			"environment": "production",
			"service":     "quantumhpc-scheduler",
			"version":     "1.0.0",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// StandardMeasurementWindows returns predefined measurement windows
func StandardMeasurementWindows() map[string]MeasurementWindow {
	return map[string]MeasurementWindow{
		"1min": {
			Duration: 1 * time.Minute,
			Rolling:  true,
		},
		"5min": {
			Duration: 5 * time.Minute,
			Rolling:  true,
		},
		"1hour": {
			Duration: 1 * time.Hour,
			Rolling:  true,
		},
		"24hour": {
			Duration: 24 * time.Hour,
			Rolling:  true,
		},
		"7day": {
			Duration: 7 * 24 * time.Hour,
			Rolling:  true,
		},
		"30day": {
			Duration: 30 * 24 * time.Hour,
			Rolling:  true,
		},
		"calendar-day": {
			Duration:  24 * time.Hour,
			Rolling:   false,
			Alignment: "daily",
		},
		"calendar-week": {
			Duration:  7 * 24 * time.Hour,
			Rolling:   false,
			Alignment: "weekly",
		},
		"calendar-month": {
			Duration:  30 * 24 * time.Hour,
			Rolling:   false,
			Alignment: "monthly",
		},
	}
}
