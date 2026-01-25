package observability

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/prometheus"
	otelmetric "go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// MetricsConfig configures the metrics system
type MetricsConfig struct {
	// Enabled determines if metrics are enabled
	Enabled bool `json:"enabled" yaml:"enabled"`

	// ServiceName identifies this service
	ServiceName string `json:"service_name" yaml:"service_name"`

	// ServiceVersion is the version of this service
	ServiceVersion string `json:"service_version" yaml:"service_version"`

	// Environment (production, staging, development)
	Environment string `json:"environment" yaml:"environment"`

	// PrometheusPath is the path for Prometheus metrics endpoint
	PrometheusPath string `json:"prometheus_path" yaml:"prometheus_path"`
}

// DefaultMetricsConfig returns production-ready defaults
func DefaultMetricsConfig() *MetricsConfig {
	return &MetricsConfig{
		Enabled:        true,
		ServiceName:    ServiceName,
		ServiceVersion: "1.0.0",
		Environment:    "production",
		PrometheusPath: "/metrics",
	}
}

// MetricsProvider provides metrics collection
type MetricsProvider struct {
	provider *sdkmetric.MeterProvider
	meter    otelmetric.Meter
	config   *MetricsConfig
	exporter *prometheus.Exporter

	// Job metrics
	jobsSubmitted    otelmetric.Int64Counter
	jobsCompleted    otelmetric.Int64Counter
	jobsFailed       otelmetric.Int64Counter
	jobsCancelled    otelmetric.Int64Counter
	jobDuration      otelmetric.Float64Histogram
	jobQueueTime     otelmetric.Float64Histogram
	activeJobs       otelmetric.Int64UpDownCounter

	// Cluster metrics
	clusterCapacity  otelmetric.Int64Gauge
	clusterUsed      otelmetric.Int64Gauge
	clusterHealth    otelmetric.Int64Gauge

	// API metrics
	apiRequests      otelmetric.Int64Counter
	apiLatency       otelmetric.Float64Histogram
	apiErrors        otelmetric.Int64Counter

	// Scheduling metrics
	schedulingDecisions  otelmetric.Int64Counter
	schedulingLatency    otelmetric.Float64Histogram
	backendSelections    otelmetric.Int64Counter
}

// InitMetrics initializes the metrics system
func InitMetrics(ctx context.Context, config *MetricsConfig) (*MetricsProvider, error) {
	if config == nil {
		config = DefaultMetricsConfig()
	}

	if !config.Enabled {
		return &MetricsProvider{
			meter:  otel.Meter(TracerName),
			config: config,
		}, nil
	}

	// Create Prometheus exporter
	exporter, err := prometheus.New()
	if err != nil {
		return nil, fmt.Errorf("failed to create prometheus exporter: %w", err)
	}

	// Create resource
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(config.ServiceName),
			semconv.ServiceVersion(config.ServiceVersion),
			semconv.DeploymentEnvironment(config.Environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create meter provider
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(exporter),
		sdkmetric.WithResource(res),
	)

	otel.SetMeterProvider(provider)

	meter := provider.Meter(TracerName)

	mp := &MetricsProvider{
		provider: provider,
		meter:    meter,
		config:   config,
		exporter: exporter,
	}

	// Initialize metrics
	if err := mp.initJobMetrics(); err != nil {
		return nil, err
	}
	if err := mp.initClusterMetrics(); err != nil {
		return nil, err
	}
	if err := mp.initAPIMetrics(); err != nil {
		return nil, err
	}
	if err := mp.initSchedulingMetrics(); err != nil {
		return nil, err
	}

	return mp, nil
}

func (mp *MetricsProvider) initJobMetrics() error {
	var err error

	mp.jobsSubmitted, err = mp.meter.Int64Counter("quantum_jobs_submitted_total",
		otelmetric.WithDescription("Total number of jobs submitted"),
		otelmetric.WithUnit("{job}"),
	)
	if err != nil {
		return err
	}

	mp.jobsCompleted, err = mp.meter.Int64Counter("quantum_jobs_completed_total",
		otelmetric.WithDescription("Total number of jobs completed successfully"),
		otelmetric.WithUnit("{job}"),
	)
	if err != nil {
		return err
	}

	mp.jobsFailed, err = mp.meter.Int64Counter("quantum_jobs_failed_total",
		otelmetric.WithDescription("Total number of jobs failed"),
		otelmetric.WithUnit("{job}"),
	)
	if err != nil {
		return err
	}

	mp.jobsCancelled, err = mp.meter.Int64Counter("quantum_jobs_cancelled_total",
		otelmetric.WithDescription("Total number of jobs cancelled"),
		otelmetric.WithUnit("{job}"),
	)
	if err != nil {
		return err
	}

	mp.jobDuration, err = mp.meter.Float64Histogram("quantum_job_duration_seconds",
		otelmetric.WithDescription("Job execution duration in seconds"),
		otelmetric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	mp.jobQueueTime, err = mp.meter.Float64Histogram("quantum_job_queue_time_seconds",
		otelmetric.WithDescription("Time spent in queue before execution"),
		otelmetric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	mp.activeJobs, err = mp.meter.Int64UpDownCounter("quantum_jobs_active",
		otelmetric.WithDescription("Number of currently active jobs"),
		otelmetric.WithUnit("{job}"),
	)
	if err != nil {
		return err
	}

	return nil
}

func (mp *MetricsProvider) initClusterMetrics() error {
	var err error

	mp.clusterCapacity, err = mp.meter.Int64Gauge("quantum_cluster_capacity_gpus",
		otelmetric.WithDescription("Total GPU capacity in cluster"),
		otelmetric.WithUnit("{gpu}"),
	)
	if err != nil {
		return err
	}

	mp.clusterUsed, err = mp.meter.Int64Gauge("quantum_cluster_used_gpus",
		otelmetric.WithDescription("GPUs currently in use"),
		otelmetric.WithUnit("{gpu}"),
	)
	if err != nil {
		return err
	}

	mp.clusterHealth, err = mp.meter.Int64Gauge("quantum_cluster_health",
		otelmetric.WithDescription("Cluster health status (1=healthy, 0=unhealthy)"),
	)
	if err != nil {
		return err
	}

	return nil
}

func (mp *MetricsProvider) initAPIMetrics() error {
	var err error

	mp.apiRequests, err = mp.meter.Int64Counter("quantum_api_requests_total",
		otelmetric.WithDescription("Total API requests"),
		otelmetric.WithUnit("{request}"),
	)
	if err != nil {
		return err
	}

	mp.apiLatency, err = mp.meter.Float64Histogram("quantum_api_latency_seconds",
		otelmetric.WithDescription("API request latency"),
		otelmetric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	mp.apiErrors, err = mp.meter.Int64Counter("quantum_api_errors_total",
		otelmetric.WithDescription("Total API errors"),
		otelmetric.WithUnit("{error}"),
	)
	if err != nil {
		return err
	}

	return nil
}

func (mp *MetricsProvider) initSchedulingMetrics() error {
	var err error

	mp.schedulingDecisions, err = mp.meter.Int64Counter("quantum_scheduling_decisions_total",
		otelmetric.WithDescription("Total scheduling decisions made"),
		otelmetric.WithUnit("{decision}"),
	)
	if err != nil {
		return err
	}

	mp.schedulingLatency, err = mp.meter.Float64Histogram("quantum_scheduling_latency_seconds",
		otelmetric.WithDescription("Scheduling decision latency"),
		otelmetric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	mp.backendSelections, err = mp.meter.Int64Counter("quantum_backend_selections_total",
		otelmetric.WithDescription("Backend selections by type"),
		otelmetric.WithUnit("{selection}"),
	)
	if err != nil {
		return err
	}

	return nil
}

// RecordJobSubmitted records a job submission
func (mp *MetricsProvider) RecordJobSubmitted(ctx context.Context, workloadType, cluster string, gpus int) {
	if mp.jobsSubmitted == nil {
		return
	}
	mp.jobsSubmitted.Add(ctx, 1,
		otelmetric.WithAttributes(
			attribute.String("workload_type", workloadType),
			attribute.String("cluster", cluster),
			attribute.Int("gpus", gpus),
		),
	)
	mp.activeJobs.Add(ctx, 1)
}

// RecordJobCompleted records a job completion
func (mp *MetricsProvider) RecordJobCompleted(ctx context.Context, workloadType, cluster string, duration time.Duration) {
	if mp.jobsCompleted == nil {
		return
	}
	attrs := otelmetric.WithAttributes(
		attribute.String("workload_type", workloadType),
		attribute.String("cluster", cluster),
	)
	mp.jobsCompleted.Add(ctx, 1, attrs)
	mp.jobDuration.Record(ctx, duration.Seconds(), attrs)
	mp.activeJobs.Add(ctx, -1)
}

// RecordJobFailed records a job failure
func (mp *MetricsProvider) RecordJobFailed(ctx context.Context, workloadType, cluster, reason string) {
	if mp.jobsFailed == nil {
		return
	}
	mp.jobsFailed.Add(ctx, 1,
		otelmetric.WithAttributes(
			attribute.String("workload_type", workloadType),
			attribute.String("cluster", cluster),
			attribute.String("reason", reason),
		),
	)
	mp.activeJobs.Add(ctx, -1)
}

// RecordJobCancelled records a job cancellation
func (mp *MetricsProvider) RecordJobCancelled(ctx context.Context, workloadType, cluster string) {
	if mp.jobsCancelled == nil {
		return
	}
	mp.jobsCancelled.Add(ctx, 1,
		otelmetric.WithAttributes(
			attribute.String("workload_type", workloadType),
			attribute.String("cluster", cluster),
		),
	)
	mp.activeJobs.Add(ctx, -1)
}

// RecordQueueTime records time spent in queue
func (mp *MetricsProvider) RecordQueueTime(ctx context.Context, cluster string, queueTime time.Duration) {
	if mp.jobQueueTime == nil {
		return
	}
	mp.jobQueueTime.Record(ctx, queueTime.Seconds(),
		otelmetric.WithAttributes(attribute.String("cluster", cluster)),
	)
}

// RecordClusterCapacity records cluster GPU capacity
func (mp *MetricsProvider) RecordClusterCapacity(ctx context.Context, cluster string, total, used int) {
	if mp.clusterCapacity == nil {
		return
	}
	attrs := otelmetric.WithAttributes(attribute.String("cluster", cluster))
	mp.clusterCapacity.Record(ctx, int64(total), attrs)
	mp.clusterUsed.Record(ctx, int64(used), attrs)
}

// RecordClusterHealth records cluster health
func (mp *MetricsProvider) RecordClusterHealth(ctx context.Context, cluster string, healthy bool) {
	if mp.clusterHealth == nil {
		return
	}
	val := int64(0)
	if healthy {
		val = 1
	}
	mp.clusterHealth.Record(ctx, val,
		otelmetric.WithAttributes(attribute.String("cluster", cluster)),
	)
}

// RecordAPIRequest records an API request
func (mp *MetricsProvider) RecordAPIRequest(ctx context.Context, method, path string, status int, latency time.Duration) {
	if mp.apiRequests == nil {
		return
	}
	attrs := otelmetric.WithAttributes(
		attribute.String("method", method),
		attribute.String("path", path),
		attribute.Int("status", status),
	)
	mp.apiRequests.Add(ctx, 1, attrs)
	mp.apiLatency.Record(ctx, latency.Seconds(), attrs)

	if status >= 400 {
		mp.apiErrors.Add(ctx, 1, attrs)
	}
}

// RecordSchedulingDecision records a scheduling decision
func (mp *MetricsProvider) RecordSchedulingDecision(ctx context.Context, backend, cluster string, latency time.Duration) {
	if mp.schedulingDecisions == nil {
		return
	}
	attrs := otelmetric.WithAttributes(
		attribute.String("backend", backend),
		attribute.String("cluster", cluster),
	)
	mp.schedulingDecisions.Add(ctx, 1, attrs)
	mp.schedulingLatency.Record(ctx, latency.Seconds(), attrs)
	mp.backendSelections.Add(ctx, 1, otelmetric.WithAttributes(attribute.String("backend", backend)))
}

// Handler returns HTTP handler for Prometheus metrics
func (mp *MetricsProvider) Handler() http.Handler {
	if mp.exporter != nil {
		// OTel prometheus exporter registers with default prometheus registry
		// Use promhttp.Handler() to expose metrics
		return promhttp.Handler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
}

// Shutdown shuts down the metrics provider
func (mp *MetricsProvider) Shutdown(ctx context.Context) error {
	if mp.provider != nil {
		return mp.provider.Shutdown(ctx)
	}
	return nil
}
