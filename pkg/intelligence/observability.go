// Package intelligence provides unified observability for HPC workloads
package intelligence

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ObservabilityHub provides unified observability across all backends
type ObservabilityHub struct {
	mu sync.RWMutex

	// Metrics collectors
	gpuCollector    *GPUMetricsCollector
	costCollector   *CostCollector
	carbonCollector *CarbonCollector

	// Alert manager
	alertManager    *AlertManager

	// Data storage
	metricsStore    []MetricPoint
	maxMetrics      int

	// Configuration
	config          *ObservabilityConfig
}

// ObservabilityConfig configures the observability hub
type ObservabilityConfig struct {
	CollectionInterval time.Duration
	RetentionPeriod    time.Duration
	MaxMetrics         int
	EnableGPUMetrics   bool
	EnableCostTracking bool
	EnableCarbonTracking bool
	AlertWebhookURL    string
}

// MetricPoint represents a single metric measurement
type MetricPoint struct {
	Timestamp time.Time         `json:"timestamp"`
	JobID     string            `json:"job_id"`
	Metric    string            `json:"metric"`
	Value     float64           `json:"value"`
	Labels    map[string]string `json:"labels"`
}

// NewObservabilityHub creates a new observability hub
func NewObservabilityHub(config *ObservabilityConfig) *ObservabilityHub {
	if config == nil {
		config = &ObservabilityConfig{
			CollectionInterval: 30 * time.Second,
			RetentionPeriod:    7 * 24 * time.Hour,
			MaxMetrics:         1000000,
			EnableGPUMetrics:   true,
			EnableCostTracking: true,
			EnableCarbonTracking: true,
		}
	}

	hub := &ObservabilityHub{
		gpuCollector:    NewGPUMetricsCollector(),
		costCollector:   NewCostCollector(),
		carbonCollector: NewCarbonCollector(),
		alertManager:    NewAlertManager(config.AlertWebhookURL),
		metricsStore:    make([]MetricPoint, 0),
		maxMetrics:      config.MaxMetrics,
		config:          config,
	}

	return hub
}

// ============================================
// GPU Metrics Collection (DCGM/NVML)
// ============================================

// GPUMetricsCollector collects GPU metrics
type GPUMetricsCollector struct {
	mu sync.RWMutex

	// Current metrics by job
	jobMetrics map[string]*GPUMetrics
}

// GPUMetrics represents GPU metrics for a job
type GPUMetrics struct {
	JobID             string    `json:"job_id"`
	Timestamp         time.Time `json:"timestamp"`

	// Utilization
	GPUUtilization    float64   `json:"gpu_utilization"`      // 0-100%
	MemoryUtilization float64   `json:"memory_utilization"`   // 0-100%
	TensorCoreUtil    float64   `json:"tensor_core_util"`     // 0-100%

	// Memory
	MemoryUsedGB      float64   `json:"memory_used_gb"`
	MemoryTotalGB     float64   `json:"memory_total_gb"`

	// Power & Temperature
	PowerWatts        float64   `json:"power_watts"`
	TemperatureC      float64   `json:"temperature_c"`

	// Throughput
	PCIeTxGB          float64   `json:"pcie_tx_gb"`
	PCIeRxGB          float64   `json:"pcie_rx_gb"`
	NVLinkTxGB        float64   `json:"nvlink_tx_gb"`
	NVLinkRxGB        float64   `json:"nvlink_rx_gb"`

	// Per-GPU breakdown
	PerGPU            []SingleGPUMetrics `json:"per_gpu,omitempty"`

	// Aggregates
	TotalGPUs         int       `json:"total_gpus"`
	ActiveGPUs        int       `json:"active_gpus"` // GPUs with >5% utilization
}

// SingleGPUMetrics represents metrics for a single GPU
type SingleGPUMetrics struct {
	Index             int       `json:"index"`
	UUID              string    `json:"uuid"`
	Name              string    `json:"name"`
	Utilization       float64   `json:"utilization"`
	MemoryUsedGB      float64   `json:"memory_used_gb"`
	MemoryTotalGB     float64   `json:"memory_total_gb"`
	PowerWatts        float64   `json:"power_watts"`
	TemperatureC      float64   `json:"temperature_c"`
}

// NewGPUMetricsCollector creates a new GPU metrics collector
func NewGPUMetricsCollector() *GPUMetricsCollector {
	return &GPUMetricsCollector{
		jobMetrics: make(map[string]*GPUMetrics),
	}
}

// CollectForJob collects GPU metrics for a specific job
func (c *GPUMetricsCollector) CollectForJob(ctx context.Context, jobID string, podName string, namespace string) (*GPUMetrics, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// In production, this would query DCGM exporter or NVML directly
	// For now, return simulated metrics
	metrics := &GPUMetrics{
		JobID:     jobID,
		Timestamp: time.Now(),
	}

	// Store for tracking
	c.jobMetrics[jobID] = metrics

	return metrics, nil
}

// GetJobMetrics returns current metrics for a job
func (c *GPUMetricsCollector) GetJobMetrics(jobID string) *GPUMetrics {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.jobMetrics[jobID]
}

// GetAllMetrics returns all current metrics
func (c *GPUMetricsCollector) GetAllMetrics() map[string]*GPUMetrics {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make(map[string]*GPUMetrics)
	for k, v := range c.jobMetrics {
		result[k] = v
	}
	return result
}

// ============================================
// Cost Tracking
// ============================================

// CostCollector tracks job costs
type CostCollector struct {
	mu sync.RWMutex

	// Cost by job
	jobCosts map[string]*JobCost

	// Cost by team/project
	teamCosts    map[string]float64
	projectCosts map[string]float64

	// Pricing data
	pricing *PricingData
}

// JobCost represents cost tracking for a job
type JobCost struct {
	JobID            string    `json:"job_id"`
	User             string    `json:"user"`
	Team             string    `json:"team"`
	Project          string    `json:"project"`
	StartTime        time.Time `json:"start_time"`
	EndTime          *time.Time `json:"end_time,omitempty"`

	// Resource usage
	GPUHours         float64   `json:"gpu_hours"`
	CPUHours         float64   `json:"cpu_hours"`
	MemoryGBHours    float64   `json:"memory_gb_hours"`
	StorageGBHours   float64   `json:"storage_gb_hours"`

	// Costs
	GPUCost          float64   `json:"gpu_cost_usd"`
	CPUCost          float64   `json:"cpu_cost_usd"`
	MemoryCost       float64   `json:"memory_cost_usd"`
	StorageCost      float64   `json:"storage_cost_usd"`
	NetworkCost      float64   `json:"network_cost_usd"`
	TotalCost        float64   `json:"total_cost_usd"`

	// Cloud info
	Cloud            string    `json:"cloud"`
	Region           string    `json:"region"`
	InstanceType     string    `json:"instance_type"`
	SpotInstance     bool      `json:"spot_instance"`
	SpotSavings      float64   `json:"spot_savings_usd"`
}

// PricingData holds pricing information
type PricingData struct {
	// GPU pricing per hour by type
	GPUPricing map[string]float64

	// Instance pricing per hour
	InstancePricing map[string]map[string]float64 // cloud -> instance -> price

	// Memory pricing per GB-hour
	MemoryPricing float64

	// Storage pricing per GB-hour
	StoragePricing float64

	// Last updated
	LastUpdated time.Time
}

// NewCostCollector creates a new cost collector
func NewCostCollector() *CostCollector {
	return &CostCollector{
		jobCosts:     make(map[string]*JobCost),
		teamCosts:    make(map[string]float64),
		projectCosts: make(map[string]float64),
		pricing:      defaultPricing(),
	}
}

func defaultPricing() *PricingData {
	return &PricingData{
		GPUPricing: map[string]float64{
			"a100-40gb": 2.50,
			"a100-80gb": 3.50,
			"h100":      4.50,
			"a10g":      1.00,
			"t4":        0.35,
			"v100":      1.50,
			"l4":        0.75,
		},
		InstancePricing: map[string]map[string]float64{
			"aws": {
				"p4d.24xlarge":  32.77,
				"p5.48xlarge":   98.32,
				"g5.48xlarge":   16.29,
			},
			"gcp": {
				"a2-highgpu-8g":  29.39,
				"a3-highgpu-8g":  40.00,
			},
			"azure": {
				"Standard_ND96asr_v4": 27.20,
			},
			"coreweave": {
				"a100-40gb": 2.06,
				"a100-80gb": 2.21,
				"h100":      4.25,
			},
		},
		MemoryPricing:  0.004, // per GB-hour
		StoragePricing: 0.0001, // per GB-hour
		LastUpdated:    time.Now(),
	}
}

// StartTracking starts cost tracking for a job
func (c *CostCollector) StartTracking(jobID, user, team, project, cloud, region, instanceType string, spotInstance bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.jobCosts[jobID] = &JobCost{
		JobID:        jobID,
		User:         user,
		Team:         team,
		Project:      project,
		StartTime:    time.Now(),
		Cloud:        cloud,
		Region:       region,
		InstanceType: instanceType,
		SpotInstance: spotInstance,
	}
}

// UpdateCost updates cost for a running job
func (c *CostCollector) UpdateCost(jobID string, gpus int, gpuType string, memoryGB, storageGB float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cost, exists := c.jobCosts[jobID]
	if !exists {
		return
	}

	// Calculate hours since start
	hours := time.Since(cost.StartTime).Hours()

	// GPU cost
	gpuPrice := c.pricing.GPUPricing[gpuType]
	if gpuPrice == 0 {
		gpuPrice = 2.50 // Default A100 price
	}
	cost.GPUHours = hours * float64(gpus)
	cost.GPUCost = cost.GPUHours * gpuPrice

	// Spot savings
	if cost.SpotInstance {
		onDemandCost := cost.GPUCost
		cost.GPUCost *= 0.3 // ~70% savings with spot
		cost.SpotSavings = onDemandCost - cost.GPUCost
	}

	// Memory cost
	cost.MemoryGBHours = hours * memoryGB
	cost.MemoryCost = cost.MemoryGBHours * c.pricing.MemoryPricing

	// Storage cost
	cost.StorageGBHours = hours * storageGB
	cost.StorageCost = cost.StorageGBHours * c.pricing.StoragePricing

	// Total
	cost.TotalCost = cost.GPUCost + cost.MemoryCost + cost.StorageCost + cost.NetworkCost

	// Update team/project totals
	if cost.Team != "" {
		c.teamCosts[cost.Team] = 0
		for _, jc := range c.jobCosts {
			if jc.Team == cost.Team {
				c.teamCosts[cost.Team] += jc.TotalCost
			}
		}
	}
	if cost.Project != "" {
		c.projectCosts[cost.Project] = 0
		for _, jc := range c.jobCosts {
			if jc.Project == cost.Project {
				c.projectCosts[cost.Project] += jc.TotalCost
			}
		}
	}
}

// StopTracking stops cost tracking for a job
func (c *CostCollector) StopTracking(jobID string) *JobCost {
	c.mu.Lock()
	defer c.mu.Unlock()

	cost, exists := c.jobCosts[jobID]
	if !exists {
		return nil
	}

	now := time.Now()
	cost.EndTime = &now

	return cost
}

// GetJobCost returns cost for a job
func (c *CostCollector) GetJobCost(jobID string) *JobCost {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.jobCosts[jobID]
}

// GetTeamCosts returns costs by team
func (c *CostCollector) GetTeamCosts() map[string]float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make(map[string]float64)
	for k, v := range c.teamCosts {
		result[k] = v
	}
	return result
}

// GetProjectCosts returns costs by project
func (c *CostCollector) GetProjectCosts() map[string]float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make(map[string]float64)
	for k, v := range c.projectCosts {
		result[k] = v
	}
	return result
}

// ============================================
// Carbon Footprint Tracking
// ============================================

// CarbonCollector tracks carbon emissions
type CarbonCollector struct {
	mu sync.RWMutex

	// Carbon by job
	jobCarbon map[string]*CarbonFootprint

	// Regional carbon intensity (gCO2/kWh)
	carbonIntensity map[string]float64
}

// CarbonFootprint represents carbon emissions for a job
type CarbonFootprint struct {
	JobID            string    `json:"job_id"`
	StartTime        time.Time `json:"start_time"`

	// Energy consumption
	EnergyKWh        float64   `json:"energy_kwh"`
	GPUEnergyKWh     float64   `json:"gpu_energy_kwh"`
	CPUEnergyKWh     float64   `json:"cpu_energy_kwh"`
	CoolingEnergyKWh float64   `json:"cooling_energy_kwh"`

	// Carbon emissions
	CarbonGrams      float64   `json:"carbon_grams"`
	CarbonKg         float64   `json:"carbon_kg"`

	// Region info
	Cloud            string    `json:"cloud"`
	Region           string    `json:"region"`
	CarbonIntensity  float64   `json:"carbon_intensity_gco2_kwh"`

	// Equivalents
	TreeMonths       float64   `json:"tree_months_to_offset"` // Tree-months needed to offset
	CarKm            float64   `json:"equivalent_car_km"`     // Equivalent car travel
}

// NewCarbonCollector creates a new carbon collector
func NewCarbonCollector() *CarbonCollector {
	return &CarbonCollector{
		jobCarbon: make(map[string]*CarbonFootprint),
		carbonIntensity: map[string]float64{
			// gCO2/kWh by region (approximate 2024 values)
			"us-east-1":      379,  // Virginia
			"us-west-2":      103,  // Oregon (lots of hydro)
			"eu-west-1":      296,  // Ireland
			"eu-north-1":     8,    // Stockholm (very clean grid)
			"ap-southeast-1": 408,  // Singapore
			"us-central1":    394,  // Iowa
			"europe-west4":   335,  // Netherlands
			"northeurope":    95,   // Ireland/Norway
			"westeurope":     280,  // Netherlands
			"coreweave-us":   350,  // Estimate
		},
	}
}

// StartTracking starts carbon tracking for a job
func (c *CarbonCollector) StartTracking(jobID, cloud, region string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	intensity := c.carbonIntensity[region]
	if intensity == 0 {
		intensity = 400 // Default global average
	}

	c.jobCarbon[jobID] = &CarbonFootprint{
		JobID:           jobID,
		StartTime:       time.Now(),
		Cloud:           cloud,
		Region:          region,
		CarbonIntensity: intensity,
	}
}

// UpdateCarbon updates carbon footprint based on power consumption
func (c *CarbonCollector) UpdateCarbon(jobID string, gpuPowerWatts float64, gpuCount int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	carbon, exists := c.jobCarbon[jobID]
	if !exists {
		return
	}

	hours := time.Since(carbon.StartTime).Hours()

	// GPU energy
	carbon.GPUEnergyKWh = (gpuPowerWatts * float64(gpuCount) * hours) / 1000.0

	// Estimate CPU energy (typically 10% of GPU)
	carbon.CPUEnergyKWh = carbon.GPUEnergyKWh * 0.1

	// Estimate cooling (PUE of 1.2-1.5)
	pue := 1.3
	carbon.CoolingEnergyKWh = (carbon.GPUEnergyKWh + carbon.CPUEnergyKWh) * (pue - 1)

	// Total energy
	carbon.EnergyKWh = carbon.GPUEnergyKWh + carbon.CPUEnergyKWh + carbon.CoolingEnergyKWh

	// Carbon emissions
	carbon.CarbonGrams = carbon.EnergyKWh * carbon.CarbonIntensity
	carbon.CarbonKg = carbon.CarbonGrams / 1000.0

	// Equivalents
	carbon.TreeMonths = carbon.CarbonKg / 0.83 // A tree absorbs ~10kg CO2/year = 0.83kg/month
	carbon.CarKm = carbon.CarbonKg / 0.12      // ~120g CO2/km for average car
}

// GetJobCarbon returns carbon footprint for a job
func (c *CarbonCollector) GetJobCarbon(jobID string) *CarbonFootprint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.jobCarbon[jobID]
}

// ============================================
// Alert Management
// ============================================

// AlertManager manages observability alerts
type AlertManager struct {
	mu sync.RWMutex

	// Active alerts
	activeAlerts map[string]*Alert

	// Alert rules
	rules []AlertRule

	// Webhook URL for notifications
	webhookURL string
}

// Alert represents an active alert
type Alert struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Severity    AlertSeverity     `json:"severity"`
	Message     string            `json:"message"`
	JobID       string            `json:"job_id,omitempty"`
	Labels      map[string]string `json:"labels"`
	StartTime   time.Time         `json:"start_time"`
	ResolvedAt  *time.Time        `json:"resolved_at,omitempty"`
	Acknowledged bool             `json:"acknowledged"`
}

// AlertSeverity represents alert severity levels
type AlertSeverity string

const (
	AlertSeverityCritical AlertSeverity = "critical"
	AlertSeverityWarning  AlertSeverity = "warning"
	AlertSeverityInfo     AlertSeverity = "info"
)

// AlertRule defines when to trigger an alert
type AlertRule struct {
	Name        string
	Condition   func(metrics *GPUMetrics, cost *JobCost) bool
	Severity    AlertSeverity
	Message     string
	Cooldown    time.Duration
	LastFired   time.Time
}

// NewAlertManager creates a new alert manager
func NewAlertManager(webhookURL string) *AlertManager {
	am := &AlertManager{
		activeAlerts: make(map[string]*Alert),
		webhookURL:   webhookURL,
	}

	// Add default rules
	am.rules = []AlertRule{
		{
			Name: "low_gpu_utilization",
			Condition: func(metrics *GPUMetrics, cost *JobCost) bool {
				return metrics != nil && metrics.GPUUtilization < 20
			},
			Severity: AlertSeverityWarning,
			Message:  "GPU utilization below 20% - consider reducing GPU allocation",
			Cooldown: 10 * time.Minute,
		},
		{
			Name: "high_gpu_memory",
			Condition: func(metrics *GPUMetrics, cost *JobCost) bool {
				return metrics != nil && metrics.MemoryUtilization > 95
			},
			Severity: AlertSeverityWarning,
			Message:  "GPU memory utilization above 95% - risk of OOM",
			Cooldown: 5 * time.Minute,
		},
		{
			Name: "high_temperature",
			Condition: func(metrics *GPUMetrics, cost *JobCost) bool {
				return metrics != nil && metrics.TemperatureC > 85
			},
			Severity: AlertSeverityCritical,
			Message:  "GPU temperature above 85°C - risk of thermal throttling",
			Cooldown: 5 * time.Minute,
		},
		{
			Name: "cost_threshold_exceeded",
			Condition: func(metrics *GPUMetrics, cost *JobCost) bool {
				return cost != nil && cost.TotalCost > 1000 // $1000 threshold
			},
			Severity: AlertSeverityWarning,
			Message:  "Job cost exceeded $1000",
			Cooldown: 1 * time.Hour,
		},
		{
			Name: "idle_gpu",
			Condition: func(metrics *GPUMetrics, cost *JobCost) bool {
				return metrics != nil && metrics.GPUUtilization < 5 && metrics.ActiveGPUs == 0
			},
			Severity: AlertSeverityCritical,
			Message:  "All GPUs idle - job may be stuck or misconfigured",
			Cooldown: 5 * time.Minute,
		},
	}

	return am
}

// EvaluateRules evaluates alert rules against current metrics
func (am *AlertManager) EvaluateRules(jobID string, metrics *GPUMetrics, cost *JobCost) {
	am.mu.Lock()
	defer am.mu.Unlock()

	now := time.Now()

	for i := range am.rules {
		rule := &am.rules[i]

		// Check cooldown
		if now.Sub(rule.LastFired) < rule.Cooldown {
			continue
		}

		// Evaluate condition
		if rule.Condition(metrics, cost) {
			alertID := fmt.Sprintf("%s-%s", rule.Name, jobID)

			// Check if alert already exists
			if _, exists := am.activeAlerts[alertID]; !exists {
				am.activeAlerts[alertID] = &Alert{
					ID:        alertID,
					Name:      rule.Name,
					Severity:  rule.Severity,
					Message:   rule.Message,
					JobID:     jobID,
					Labels:    make(map[string]string),
					StartTime: now,
				}

				rule.LastFired = now

				// Send notification (async)
				go am.sendNotification(am.activeAlerts[alertID])
			}
		}
	}
}

// ResolveAlert resolves an active alert
func (am *AlertManager) ResolveAlert(alertID string) {
	am.mu.Lock()
	defer am.mu.Unlock()

	if alert, exists := am.activeAlerts[alertID]; exists {
		now := time.Now()
		alert.ResolvedAt = &now
	}
}

// GetActiveAlerts returns all active alerts
func (am *AlertManager) GetActiveAlerts() []*Alert {
	am.mu.RLock()
	defer am.mu.RUnlock()

	var alerts []*Alert
	for _, alert := range am.activeAlerts {
		if alert.ResolvedAt == nil {
			alerts = append(alerts, alert)
		}
	}
	return alerts
}

// sendNotification sends alert notification
func (am *AlertManager) sendNotification(alert *Alert) {
	// In production, this would send to webhook, Slack, PagerDuty, etc.
	fmt.Printf("[ALERT] %s: %s (job: %s)\n", alert.Severity, alert.Message, alert.JobID)
}

// AddCustomRule adds a custom alert rule
func (am *AlertManager) AddCustomRule(rule AlertRule) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.rules = append(am.rules, rule)
}

// ============================================
// Unified Dashboard Data
// ============================================

// DashboardData provides aggregated data for dashboards
type DashboardData struct {
	// Summary
	TotalRunningJobs  int     `json:"total_running_jobs"`
	TotalGPUsInUse    int     `json:"total_gpus_in_use"`
	TotalCostToday    float64 `json:"total_cost_today_usd"`
	TotalCarbonToday  float64 `json:"total_carbon_today_kg"`

	// Utilization
	AvgGPUUtilization float64 `json:"avg_gpu_utilization"`
	AvgMemoryUtil     float64 `json:"avg_memory_utilization"`

	// Top consumers
	TopCostJobs       []JobCostSummary   `json:"top_cost_jobs"`
	TopGPUJobs        []JobGPUSummary    `json:"top_gpu_jobs"`
	CostByTeam        map[string]float64 `json:"cost_by_team"`
	CostByProject     map[string]float64 `json:"cost_by_project"`

	// Alerts
	ActiveAlerts      []*Alert `json:"active_alerts"`

	// Trends (hourly for last 24h)
	CostTrend         []TrendPoint `json:"cost_trend"`
	UtilizationTrend  []TrendPoint `json:"utilization_trend"`
}

// JobCostSummary summarizes job cost
type JobCostSummary struct {
	JobID     string  `json:"job_id"`
	JobName   string  `json:"job_name"`
	User      string  `json:"user"`
	TotalCost float64 `json:"total_cost_usd"`
}

// JobGPUSummary summarizes job GPU usage
type JobGPUSummary struct {
	JobID        string  `json:"job_id"`
	JobName      string  `json:"job_name"`
	GPUs         int     `json:"gpus"`
	Utilization  float64 `json:"utilization"`
}

// TrendPoint represents a point in a time series
type TrendPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     float64   `json:"value"`
}

// GetDashboardData returns aggregated dashboard data
func (h *ObservabilityHub) GetDashboardData(ctx context.Context) *DashboardData {
	data := &DashboardData{
		CostByTeam:    h.costCollector.GetTeamCosts(),
		CostByProject: h.costCollector.GetProjectCosts(),
		ActiveAlerts:  h.alertManager.GetActiveAlerts(),
	}

	// Aggregate GPU metrics
	gpuMetrics := h.gpuCollector.GetAllMetrics()
	data.TotalRunningJobs = len(gpuMetrics)

	var totalUtil float64
	var totalMemUtil float64
	for _, m := range gpuMetrics {
		data.TotalGPUsInUse += m.TotalGPUs
		totalUtil += m.GPUUtilization
		totalMemUtil += m.MemoryUtilization
	}
	if len(gpuMetrics) > 0 {
		data.AvgGPUUtilization = totalUtil / float64(len(gpuMetrics))
		data.AvgMemoryUtil = totalMemUtil / float64(len(gpuMetrics))
	}

	return data
}
