package sla

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// Dashboard provides metrics for monitoring dashboards
type Dashboard struct {
	monitor *Monitor
	logger  *zap.Logger
	server  *http.Server
}

// DashboardConfig configures the dashboard
type DashboardConfig struct {
	Monitor    *Monitor
	ListenAddr string
	Logger     *zap.Logger
}

// NewDashboard creates a new dashboard
func NewDashboard(cfg *DashboardConfig) *Dashboard {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":9090"
	}
	if cfg.Logger == nil {
		logger, err := zap.NewProduction()
		if err != nil {
			cfg.Logger = zap.NewNop()
		} else {
			cfg.Logger = logger
		}
	}

	return &Dashboard{
		monitor: cfg.Monitor,
		logger:  cfg.Logger,
	}
}

// Start starts the dashboard HTTP server
func (d *Dashboard) Start() error {
	mux := http.NewServeMux()

	// Prometheus metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())

	// Health check
	mux.HandleFunc("/health", d.handleHealth)

	// SLA status endpoints
	mux.HandleFunc("/api/v1/sla/status", d.handleSLAStatus)
	mux.HandleFunc("/api/v1/sla/summary", d.handleSLASummary)
	mux.HandleFunc("/api/v1/sla/metrics", d.handleSLAMetrics)
	mux.HandleFunc("/api/v1/sla/report", d.handleSLAReport)

	// Grafana dashboard endpoints
	mux.HandleFunc("/api/v1/grafana/dashboard", d.handleGrafanaDashboard)
	mux.HandleFunc("/api/v1/grafana/prometheus", d.handlePrometheusConfig)

	d.server = &http.Server{
		Addr:    d.monitor.GetListenAddr(),
		Handler: mux,
	}

	d.logger.Info("Starting SLA dashboard server",
		zap.String("addr", d.server.Addr),
	)

	if err := d.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("failed to start dashboard server: %w", err)
	}

	return nil
}

// Stop stops the dashboard server
func (d *Dashboard) Stop() error {
	if d.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return d.server.Shutdown(ctx)
	}
	return nil
}

// handleHealth handles health check requests
func (d *Dashboard) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "healthy",
		"time":   time.Now().Unix(),
	})
}

// handleSLAStatus handles SLA status requests
func (d *Dashboard) handleSLAStatus(w http.ResponseWriter, r *http.Request) {
	status := d.monitor.GetCurrentStatus()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"timestamp": time.Now(),
		"slos":      status,
	})
}

// handleSLASummary handles SLA summary requests
func (d *Dashboard) handleSLASummary(w http.ResponseWriter, r *http.Request) {
	summary := d.monitor.GetSLASummary()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summary)
}

// handleSLAMetrics handles SLA metrics requests
func (d *Dashboard) handleSLAMetrics(w http.ResponseWriter, r *http.Request) {
	data, err := d.monitor.ExportMetrics(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// handleSLAReport handles SLA report generation requests
func (d *Dashboard) handleSLAReport(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "daily"
	}

	ctx := r.Context()
	sla := d.monitor.GetSLA()

	var report *SLAReport
	var err error

	switch period {
	case "daily":
		report, err = d.monitor.reporter.GenerateDailyReport(ctx, sla)
	case "weekly":
		report, err = d.monitor.reporter.GenerateWeeklyReport(ctx, sla)
	case "monthly":
		report, err = d.monitor.reporter.GenerateMonthlyReport(ctx, sla)
	default:
		http.Error(w, "Invalid period. Use: daily, weekly, or monthly", http.StatusBadRequest)
		return
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}

	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(report)
	case "csv":
		data, err := d.monitor.reporter.ExportCSV(report)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/csv")
		w.Write(data)
	case "prometheus":
		data, err := d.monitor.reporter.ExportPrometheus(report)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Write(data)
	default:
		http.Error(w, "Invalid format. Use: json, csv, or prometheus", http.StatusBadRequest)
	}
}

// handleGrafanaDashboard returns Grafana dashboard JSON
func (d *Dashboard) handleGrafanaDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard := d.generateGrafanaDashboard()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(dashboard)
}

// handlePrometheusConfig returns Prometheus configuration
func (d *Dashboard) handlePrometheusConfig(w http.ResponseWriter, r *http.Request) {
	config := d.generatePrometheusConfig()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(config)
}

// generateGrafanaDashboard generates Grafana dashboard configuration
func (d *Dashboard) generateGrafanaDashboard() map[string]interface{} {
	return map[string]interface{}{
		"dashboard": map[string]interface{}{
			"title":       "QuantumHPC SLA Monitoring",
			"description": "Service Level Agreement monitoring dashboard",
			"tags":        []string{"sla", "quantumhpc", "monitoring"},
			"timezone":    "browser",
			"refresh":     "30s",
			"panels": []map[string]interface{}{
				// Overall compliance gauge
				{
					"id":       1,
					"title":    "Overall SLA Compliance",
					"type":     "gauge",
					"gridPos":  map[string]int{"h": 8, "w": 6, "x": 0, "y": 0},
					"targets": []map[string]interface{}{
						{
							"expr":        "quantumhpc_sla_overall_compliance",
							"legendFormat": "Compliance",
							"refId":       "A",
						},
					},
					"fieldConfig": map[string]interface{}{
						"defaults": map[string]interface{}{
							"min":       0,
							"max":       100,
							"unit":      "percent",
							"thresholds": map[string]interface{}{
								"mode": "absolute",
								"steps": []map[string]interface{}{
									{"value": 0, "color": "red"},
									{"value": 95, "color": "yellow"},
									{"value": 99, "color": "green"},
								},
							},
						},
					},
				},
				// SLO compliance table
				{
					"id":       2,
					"title":    "SLO Compliance Status",
					"type":     "table",
					"gridPos":  map[string]int{"h": 8, "w": 18, "x": 6, "y": 0},
					"targets": []map[string]interface{}{
						{
							"expr":        "quantumhpc_sla_compliance",
							"format":      "table",
							"instant":     true,
							"refId":       "A",
						},
					},
					"transformations": []map[string]interface{}{
						{
							"id": "organize",
							"options": map[string]interface{}{
								"excludeByName": map[string]bool{"Time": true},
								"indexByName":   map[string]int{"slo_id": 0, "slo_name": 1, "Value": 2},
								"renameByName":  map[string]string{"slo_id": "SLO ID", "slo_name": "SLO Name", "Value": "Compliance %"},
							},
						},
					},
				},
				// Latency over time
				{
					"id":       3,
					"title":    "Job Submission Latency (p99)",
					"type":     "timeseries",
					"gridPos":  map[string]int{"h": 8, "w": 12, "x": 0, "y": 8},
					"targets": []map[string]interface{}{
						{
							"expr":        "quantumhpc_sla_current_value{slo_id=\"job-submission-latency\"}",
							"legendFormat": "Latency (ms)",
							"refId":       "A",
						},
						{
							"expr":        "quantumhpc_sla_current_value{slo_id=\"job-submission-latency\"} > 100",
							"legendFormat": "SLO Target (100ms)",
							"refId":       "B",
						},
					},
					"fieldConfig": map[string]interface{}{
						"defaults": map[string]interface{}{
							"unit": "ms",
						},
					},
				},
				// Success rate over time
				{
					"id":       4,
					"title":    "Job Success Rate",
					"type":     "timeseries",
					"gridPos":  map[string]int{"h": 8, "w": 12, "x": 12, "y": 8},
					"targets": []map[string]interface{}{
						{
							"expr":        "quantumhpc_sla_current_value{slo_id=\"job-success-rate\"}",
							"legendFormat": "Success Rate",
							"refId":       "A",
						},
						{
							"expr":        "99.9",
							"legendFormat": "SLO Target (99.9%)",
							"refId":       "B",
						},
					},
					"fieldConfig": map[string]interface{}{
						"defaults": map[string]interface{}{
							"unit": "percent",
							"min":  99,
							"max":  100,
						},
					},
				},
				// Availability over time
				{
					"id":       5,
					"title":    "Scheduler Availability",
					"type":     "timeseries",
					"gridPos":  map[string]int{"h": 8, "w": 12, "x": 0, "y": 16},
					"targets": []map[string]interface{}{
						{
							"expr":        "quantumhpc_sla_current_value{slo_id=\"scheduler-uptime\"}",
							"legendFormat": "Availability",
							"refId":       "A",
						},
						{
							"expr":        "99.95",
							"legendFormat": "SLO Target (99.95%)",
							"refId":       "B",
						},
					},
					"fieldConfig": map[string]interface{}{
						"defaults": map[string]interface{}{
							"unit": "percent",
							"min":  99.5,
							"max":  100,
						},
					},
				},
				// Breach indicators
				{
					"id":       6,
					"title":    "SLO Breaches",
					"type":     "stat",
					"gridPos":  map[string]int{"h": 8, "w": 12, "x": 12, "y": 16},
					"targets": []map[string]interface{}{
						{
							"expr":        "sum(quantumhpc_sla_breaching)",
							"legendFormat": "Active Breaches",
							"refId":       "A",
						},
					},
					"fieldConfig": map[string]interface{}{
						"defaults": map[string]interface{}{
							"thresholds": map[string]interface{}{
								"mode": "absolute",
								"steps": []map[string]interface{}{
									{"value": 0, "color": "green"},
									{"value": 1, "color": "red"},
								},
							},
						},
					},
				},
			},
		},
		"overwrite": true,
	}
}

// generatePrometheusConfig generates Prometheus scrape configuration
func (d *Dashboard) generatePrometheusConfig() map[string]interface{} {
	return map[string]interface{}{
		"scrape_configs": []map[string]interface{}{
			{
				"job_name":        "quantumhpc-sla",
				"scrape_interval": "30s",
				"scrape_timeout":  "10s",
				"static_configs": []map[string]interface{}{
					{
						"targets": []string{"localhost:9090"},
						"labels": map[string]string{
							"service": "quantumhpc-sla",
							"env":     "production",
						},
					},
				},
			},
		},
	}
}

// GetListenAddr returns the dashboard listen address
func (d *Dashboard) GetListenAddr() string {
	if d.server != nil {
		return d.server.Addr
	}
	return ":9090"
}

// Helper method for Monitor to get its address
func (m *Monitor) GetListenAddr() string {
	return ":9090"
}

// Helper method for Monitor to get SLA
func (m *Monitor) GetSLA() *SLADefinition {
	return m.sla
}

// Helper method for Monitor to get reporter
func (m *Monitor) GetReporter() *Reporter {
	return m.reporter
}

// Additional Prometheus metrics for SLA monitoring

var (
	// Job submission latency histogram
	jobSubmissionLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumhpc_job_submission_latency_milliseconds",
			Help:    "Job submission latency in milliseconds",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000},
		},
		[]string{"operation"},
	)

	// Job success counter
	jobSuccessTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumhpc_job_success_total",
			Help: "Total number of successful jobs",
		},
		[]string{"partition", "qos"},
	)

	// Job failure counter
	jobFailureTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumhpc_job_failure_total",
			Help: "Total number of failed jobs",
		},
		[]string{"partition", "qos", "reason"},
	)

	// Scheduler uptime gauge
	schedulerUptime = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumhpc_scheduler_uptime_seconds",
			Help: "Scheduler uptime in seconds",
		},
	)

	// API availability gauge
	apiAvailable = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumhpc_api_available",
			Help: "API availability (1=available, 0=unavailable)",
		},
	)

	// Queue depth gauge
	queueDepth = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantumhpc_queue_depth",
			Help: "Current queue depth",
		},
		[]string{"partition"},
	)
)

func init() {
	prometheus.MustRegister(jobSubmissionLatency)
	prometheus.MustRegister(jobSuccessTotal)
	prometheus.MustRegister(jobFailureTotal)
	prometheus.MustRegister(schedulerUptime)
	prometheus.MustRegister(apiAvailable)
	prometheus.MustRegister(queueDepth)
}

// RecordJobSubmissionLatency records job submission latency
func RecordJobSubmissionLatency(operation string, duration time.Duration) {
	jobSubmissionLatency.WithLabelValues(operation).Observe(float64(duration.Milliseconds()))
}

// RecordJobSuccess records a successful job
func RecordJobSuccess(partition, qos string) {
	jobSuccessTotal.WithLabelValues(partition, qos).Inc()
}

// RecordJobFailure records a failed job
func RecordJobFailure(partition, qos, reason string) {
	jobFailureTotal.WithLabelValues(partition, qos, reason).Inc()
}

// SetSchedulerUptime sets the scheduler uptime
func SetSchedulerUptime(uptime float64) {
	schedulerUptime.Set(uptime)
}

// SetAPIAvailable sets the API availability
func SetAPIAvailable(available bool) {
	if available {
		apiAvailable.Set(1)
	} else {
		apiAvailable.Set(0)
	}
}

// SetQueueDepth sets the queue depth
func SetQueueDepth(partition string, depth float64) {
	queueDepth.WithLabelValues(partition).Set(depth)
}
