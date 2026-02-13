// Package metrics provides Prometheus metrics export for QuantumLink
// This enables production observability and alerting
package metrics

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// Exporter manages Prometheus metrics export
type Exporter struct {
	mu        sync.RWMutex
	logger    *zap.Logger
	registry  *prometheus.Registry

	// HTTP server for /metrics
	server    *http.Server
	metrics   *QuantumLinkMetrics
}

// QuantumLinkMetrics contains all Prometheus metrics
type QuantumLinkMetrics struct {
	// Job metrics
	JobsSubmitted     *prometheus.CounterVec
	JobsRunning       prometheus.Gauge
	JobsCompleted     *prometheus.CounterVec
	JobsFailed        *prometheus.CounterVec
	JobsCancelled     *prometheus.CounterVec
	JobsByState       *prometheus.GaugeVec
	JobsByScheduler   *prometheus.GaugeVec

	// API metrics
	APILatency        *prometheus.HistogramVec
	APIRequests       *prometheus.CounterVec
	APIErrors         *prometheus.CounterVec

	// Admission metrics
	AdmissionLatency  *prometheus.HistogramVec
	AdmissionDecisions *prometheus.CounterVec
	ValidationErrors  *prometheus.CounterVec

	// Scheduler metrics
	SchedulerLatency  *prometheus.HistogramVec
	SchedulerDecisions *prometheus.CounterVec
	SchedulerErrors   *prometheus.CounterVec

	// State sync metrics
	SyncLatency       *prometheus.HistogramVec
	SyncErrors        *prometheus.CounterVec
	SyncConflicts     *prometheus.CounterVec

	// Topology metrics
	TopologyDiscoveryDuration *prometheus.HistogramVec
	NVLinkDomains      prometheus.Gauge
	NVSwitches         prometheus.Gauge
	NUMANodes          prometheus.Gauge

	// Resource metrics
	NodeGPUsTotal      prometheus.Gauge
	NodeGPUsAvailable  prometheus.Gauge
	NodeCPUsTotal      prometheus.Gauge
	NodeCPUsAvailable  prometheus.Gauge

	// Queue metrics
	QueueDepth         *prometheus.GaugeVec
	QueueWaitTime      *prometheus.HistogramVec

	// System metrics
	ControllerUptime   prometheus.Counter
	LeaderElection     prometheus.Gauge

	// Health metrics
	HealthStatus       prometheus.Gauge
	ReadinessStatus    prometheus.Gauge
}

// NewExporter creates a new Prometheus metrics exporter
func NewExporter(logger *zap.Logger) (*Exporter, error) {
	registry := prometheus.NewRegistry()

	exporter := &Exporter{
		logger:   logger.Named("metrics_exporter"),
		registry: registry,
		metrics:  newQuantumLinkMetrics(),
	}

	// Register metrics
	if err := exporter.registerMetrics(); err != nil {
		return nil, fmt.Errorf("failed to register metrics: %w", err)
	}

	return exporter, nil
}

// newQuantumLinkMetrics creates and initializes all metrics
func newQuantumLinkMetrics() *QuantumLinkMetrics {
	m := &QuantumLinkMetrics{}

	// Job metrics
	m.JobsSubmitted = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_jobs_submitted_total",
			Help: "Total number of jobs submitted",
		},
		[]string{"scheduler", "partition"},
	)

	m.JobsRunning = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_jobs_running",
			Help: "Number of jobs currently running",
		},
	)

	m.JobsCompleted = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_jobs_completed_total",
			Help: "Total number of jobs completed successfully",
		},
		[]string{"scheduler", "partition"},
	)

	m.JobsFailed = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_jobs_failed_total",
			Help: "Total number of jobs failed",
		},
		[]string{"scheduler", "reason"},
	)

	m.JobsCancelled = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_jobs_cancelled_total",
			Help: "Total number of jobs cancelled",
		},
		[]string{"scheduler"},
	)

	m.JobsByState = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantumlink_jobs_by_state",
			Help: "Number of jobs by state",
		},
		[]string{"state", "scheduler"},
	)

	m.JobsByScheduler = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantumlink_jobs_by_scheduler",
			Help: "Number of jobs by scheduler",
		},
		[]string{"scheduler"},
	)

	// API metrics
	m.APILatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumlink_api_latency_seconds",
			Help:    "API request latency",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "endpoint"},
	)

	m.APIRequests = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_api_requests_total",
			Help: "Total number of API requests",
		},
		[]string{"method", "endpoint", "status"},
	)

	m.APIErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_api_errors_total",
			Help: "Total number of API errors",
		},
		[]string{"method", "endpoint", "error_type"},
	)

	// Admission metrics
	m.AdmissionLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumlink_admission_latency_seconds",
			Help:    "Admission request latency",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		},
		[]string{"operation"},
	)

	m.AdmissionDecisions = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_admission_decisions_total",
			Help: "Total number of admission decisions",
		},
		[]string{"decision", "reason"},
	)

	m.ValidationErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_validation_errors_total",
			Help: "Total number of validation errors",
		},
		[]string{"validator", "error_type"},
	)

	// Scheduler metrics
	m.SchedulerLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumlink_scheduler_latency_seconds",
			Help:    "Scheduler operation latency",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"scheduler", "operation"},
	)

	m.SchedulerDecisions = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_scheduler_decisions_total",
			Help: "Total number of scheduler decisions",
		},
		[]string{"scheduler", "decision"},
	)

	m.SchedulerErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_scheduler_errors_total",
			Help: "Total number of scheduler errors",
		},
		[]string{"scheduler", "operation", "error_type"},
	)

	// State sync metrics
	m.SyncLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumlink_sync_latency_seconds",
			Help:    "State sync operation latency",
			Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 2, 5, 10},
		},
		[]string{"operation", "source"},
	)

	m.SyncErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_sync_errors_total",
			Help: "Total number of state sync errors",
		},
		[]string{"operation", "source", "error_type"},
	)

	m.SyncConflicts = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumlink_sync_conflicts_total",
			Help: "Total number of state sync conflicts",
		},
		[]string{"conflict_type", "resolution"},
	)

	// Topology metrics
	m.TopologyDiscoveryDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumlink_topology_discovery_duration_seconds",
			Help:    "Topology discovery duration",
			Buckets: []float64{1, 5, 10, 30, 60, 120, 300},
		},
		[]string{"node"},
	)

	m.NVLinkDomains = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_nvlink_domains",
			Help: "Number of NVLink domains in the cluster",
		},
	)

	m.NVSwitches = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_nvswitches",
			Help: "Number of NVSwitches in the cluster",
		},
	)

	m.NUMANodes = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_numa_nodes",
			Help: "Number of NUMA nodes in the cluster",
		},
	)

	// Resource metrics
	m.NodeGPUsTotal = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_node_gpus_total",
			Help: "Total number of GPUs across all nodes",
		},
	)

	m.NodeGPUsAvailable = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_node_gpus_available",
			Help: "Number of GPUs currently available",
		},
	)

	m.NodeCPUsTotal = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_node_cpus_total",
			Help: "Total number of CPUs across all nodes",
		},
	)

	m.NodeCPUsAvailable = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_node_cpus_available",
			Help: "Number of CPUs currently available",
		},
	)

	// Queue metrics
	m.QueueDepth = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantumlink_queue_depth",
			Help: "Current queue depth by scheduler",
		},
		[]string{"scheduler"},
	)

	m.QueueWaitTime = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumlink_queue_wait_time_seconds",
			Help:    "Time jobs spend waiting in queue",
			Buckets: []float64{1, 10, 30, 60, 300, 600, 1800, 3600},
		},
		[]string{"scheduler"},
	)

	// System metrics
	m.ControllerUptime = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "quantumlink_controller_uptime_seconds",
			Help: "Controller uptime in seconds",
		},
	)

	m.LeaderElection = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_leader_election",
			Help: "Whether this instance is the leader (1) or not (0)",
		},
	)

	// Health metrics
	m.HealthStatus = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_health_status",
			Help: "Health status (1=healthy, 0=unhealthy)",
		},
	)

	m.ReadinessStatus = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantumlink_readiness_status",
			Help: "Readiness status (1=ready, 0=not ready)",
		},
	)

	return m
}

// registerMetrics registers all metrics with the registry
func (e *Exporter) registerMetrics() error {
	metrics := []prometheus.Collector{
		// Job metrics
		e.metrics.JobsSubmitted,
		e.metrics.JobsRunning,
		e.metrics.JobsCompleted,
		e.metrics.JobsFailed,
		e.metrics.JobsCancelled,
		e.metrics.JobsByState,
		e.metrics.JobsByScheduler,

		// API metrics
		e.metrics.APILatency,
		e.metrics.APIRequests,
		e.metrics.APIErrors,

		// Admission metrics
		e.metrics.AdmissionLatency,
		e.metrics.AdmissionDecisions,
		e.metrics.ValidationErrors,

		// Scheduler metrics
		e.metrics.SchedulerLatency,
		e.metrics.SchedulerDecisions,
		e.metrics.SchedulerErrors,

		// State sync metrics
		e.metrics.SyncLatency,
		e.metrics.SyncErrors,
		e.metrics.SyncConflicts,

		// Topology metrics
		e.metrics.TopologyDiscoveryDuration,
		e.metrics.NVLinkDomains,
		e.metrics.NVSwitches,
		e.metrics.NUMANodes,

		// Resource metrics
		e.metrics.NodeGPUsTotal,
		e.metrics.NodeGPUsAvailable,
		e.metrics.NodeCPUsTotal,
		e.metrics.NodeCPUsAvailable,

		// Queue metrics
		e.metrics.QueueDepth,
		e.metrics.QueueWaitTime,

		// System metrics
		e.metrics.ControllerUptime,
		e.metrics.LeaderElection,

		// Health metrics
		e.metrics.HealthStatus,
		e.metrics.ReadinessStatus,
	}

	for _, metric := range metrics {
		if err := e.registry.Register(metric); err != nil {
			return fmt.Errorf("failed to register metric: %w", err)
		}
	}

	e.logger.Info("Registered Prometheus metrics", zap.Int("count", len(metrics)))
	return nil
}

// Start starts the metrics HTTP server
func (e *Exporter) Start(ctx context.Context, addr string) error {
	mux := http.NewServeMux()

	// /metrics endpoint for Prometheus scraping
	mux.Handle("/metrics", promhttp.HandlerFor(
		e.registry,
		promhttp.HandlerOpts{
			EnableOpenMetrics: true,
		},
	))

	// /healthz endpoint
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if e.metrics.HealthStatus != nil && e.metrics.HealthStatus.Desc() != nil {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("OK"))
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("Unhealthy"))
		}
	})

	// /readyz endpoint
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if e.metrics.ReadinessStatus != nil && e.metrics.ReadinessStatus.Desc() != nil {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("Ready"))
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("Not Ready"))
		}
	})

	e.server = &http.Server{
		Addr:           addr,
		Handler:        mux,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	go func() {
		e.logger.Info("Starting metrics server", zap.String("addr", addr))
		if err := e.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			e.logger.Error("Metrics server failed", zap.Error(err))
		}
	}()

	// Start uptime counter
	go e.updateUptime(ctx)

	return nil
}

// Shutdown stops the metrics server
func (e *Exporter) Shutdown(ctx context.Context) error {
	e.logger.Info("Shutting down metrics server")

	if e.server != nil {
		return e.server.Shutdown(ctx)
	}

	return nil
}

// updateUptime periodically updates the uptime counter
func (e *Exporter) updateUptime(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	uptime := 0.0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			uptime += 1.0
			if e.metrics.ControllerUptime != nil {
				e.metrics.ControllerUptime.Add(uptime)
			}
		}
	}
}

// RecordJobSubmitted records a job submission
func (e *Exporter) RecordJobSubmitted(scheduler, partition string) {
	if e.metrics.JobsSubmitted != nil {
		e.metrics.JobsSubmitted.WithLabelValues(scheduler, partition).Inc()
	}
	if e.metrics.JobsRunning != nil {
		e.metrics.JobsRunning.Inc()
	}
}

// RecordJobCompleted records a job completion
func (e *Exporter) RecordJobCompleted(scheduler, partition string) {
	if e.metrics.JobsCompleted != nil {
		e.metrics.JobsCompleted.WithLabelValues(scheduler, partition).Inc()
	}
	if e.metrics.JobsRunning != nil {
		e.metrics.JobsRunning.Dec()
	}
}

// RecordJobFailed records a job failure
func (e *Exporter) RecordJobFailed(scheduler, reason string) {
	if e.metrics.JobsFailed != nil {
		e.metrics.JobsFailed.WithLabelValues(scheduler, reason).Inc()
	}
	if e.metrics.JobsRunning != nil {
		e.metrics.JobsRunning.Dec()
	}
}

// RecordAPILatency records API request latency
func (e *Exporter) RecordAPILatency(method, endpoint string, duration time.Duration, statusCode int) {
	if e.metrics.APILatency != nil {
		e.metrics.APILatency.WithLabelValues(method, endpoint).Observe(duration.Seconds())
	}
	if e.metrics.APIRequests != nil {
		e.metrics.APIRequests.WithLabelValues(method, endpoint, fmt.Sprintf("%d", statusCode)).Inc()
	}
	if statusCode >= 400 && e.metrics.APIErrors != nil {
		e.metrics.APIErrors.WithLabelValues(method, endpoint, fmt.Sprintf("%d", statusCode)).Inc()
	}
}

// RecordAdmissionLatency records admission request latency
func (e *Exporter) RecordAdmissionLatency(operation string, duration time.Duration) {
	if e.metrics.AdmissionLatency != nil {
		e.metrics.AdmissionLatency.WithLabelValues(operation).Observe(duration.Seconds())
	}
}

// RecordAdmissionDecision records an admission decision
func (e *Exporter) RecordAdmissionDecision(decision, reason string) {
	if e.metrics.AdmissionDecisions != nil {
		e.metrics.AdmissionDecisions.WithLabelValues(decision, reason).Inc()
	}
}

// RecordValidationError records a validation error
func (e *Exporter) RecordValidationError(validator, errorType string) {
	if e.metrics.ValidationErrors != nil {
		e.metrics.ValidationErrors.WithLabelValues(validator, errorType).Inc()
	}
}

// SetHealthStatus sets the health status
func (e *Exporter) SetHealthStatus(healthy bool) {
	if e.metrics.HealthStatus != nil {
		if healthy {
			e.metrics.HealthStatus.Set(1)
		} else {
			e.metrics.HealthStatus.Set(0)
		}
	}
}

// SetReadinessStatus sets the readiness status
func (e *Exporter) SetReadinessStatus(ready bool) {
	if e.metrics.ReadinessStatus != nil {
		if ready {
			e.metrics.ReadinessStatus.Set(1)
		} else {
			e.metrics.ReadinessStatus.Set(0)
		}
	}
}

// SetLeaderStatus sets whether this instance is the leader
func (e *Exporter) SetLeaderStatus(isLeader bool) {
	if e.metrics.LeaderElection != nil {
		if isLeader {
			e.metrics.LeaderElection.Set(1)
		} else {
			e.metrics.LeaderElection.Set(0)
		}
	}
}

// UpdateNodeResources updates node resource metrics
func (e *Exporter) UpdateNodeResources(totalGPUs, availableGPUs, totalCPUs, availableCPUs int) {
	if e.metrics.NodeGPUsTotal != nil {
		e.metrics.NodeGPUsTotal.Set(float64(totalGPUs))
	}
	if e.metrics.NodeGPUsAvailable != nil {
		e.metrics.NodeGPUsAvailable.Set(float64(availableGPUs))
	}
	if e.metrics.NodeCPUsTotal != nil {
		e.metrics.NodeCPUsTotal.Set(float64(totalCPUs))
	}
	if e.metrics.NodeCPUsAvailable != nil {
		e.metrics.NodeCPUsAvailable.Set(float64(availableCPUs))
	}
}

// UpdateTopologyMetrics updates topology-related metrics
func (e *Exporter) UpdateTopologyMetrics(nvlinkDomains, nvswitches, numaNodes int) {
	if e.metrics.NVLinkDomains != nil {
		e.metrics.NVLinkDomains.Set(float64(nvlinkDomains))
	}
	if e.metrics.NVSwitches != nil {
		e.metrics.NVSwitches.Set(float64(nvswitches))
	}
	if e.metrics.NUMANodes != nil {
		e.metrics.NUMANodes.Set(float64(numaNodes))
	}
}

// UpdateQueueDepth updates queue depth metrics
func (e *Exporter) UpdateQueueDepth(scheduler string, depth int) {
	if e.metrics.QueueDepth != nil {
		e.metrics.QueueDepth.WithLabelValues(scheduler).Set(float64(depth))
	}
}

// GetRegistry returns the Prometheus registry
func (e *Exporter) GetRegistry() *prometheus.Registry {
	return e.registry
}

// GetMetrics returns the metrics object
func (e *Exporter) GetMetrics() *QuantumLinkMetrics {
	return e.metrics
}

// IncrementQueueDepth increments the queue depth metric
func (e *Exporter) IncrementQueueDepth(scheduler string) {
	if e.metrics.QueueDepth != nil {
		e.metrics.QueueDepth.WithLabelValues(scheduler).Inc()
	}
}

// DecrementQueueDepth decrements the queue depth metric
func (e *Exporter) DecrementQueueDepth(scheduler string) {
	if e.metrics.QueueDepth != nil {
		e.metrics.QueueDepth.WithLabelValues(scheduler).Dec()
	}
}

// AdmissionSucceeded records a successful admission
func (e *Exporter) AdmissionSucceeded() {
	if e.metrics.AdmissionDecisions != nil {
		e.metrics.AdmissionDecisions.WithLabelValues("admit", "success").Inc()
	}
}

// AdmissionFailed records a failed admission
func (e *Exporter) AdmissionFailed() {
	if e.metrics.AdmissionDecisions != nil {
		e.metrics.AdmissionDecisions.WithLabelValues("reject", "error").Inc()
	}
}

// CollectMetrics collects and reports metrics from various components
func (e *Exporter) CollectMetrics(controller interface{}) error {
	// This is a stub - in production would query actual components
	e.logger.Debug("Collecting metrics from controller")
	return nil
}

// Refresh refreshes metrics data sources
func (e *Exporter) Refresh() error {
	// Stub implementation
	return nil
}
