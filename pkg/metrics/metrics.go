// Package metrics provides Prometheus metrics instrumentation for Quantum
// Covers API latency, job lifecycle, cluster health, and business metrics
package metrics

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// ============================================================================
// METRIC DEFINITIONS
// ============================================================================

var (
	// API Metrics
	apiRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "api",
			Name:      "requests_total",
			Help:      "Total number of API requests",
		},
		[]string{"method", "endpoint", "status"},
	)

	apiRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "api",
			Name:      "request_duration_seconds",
			Help:      "API request duration in seconds",
			Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		},
		[]string{"method", "endpoint"},
	)

	apiRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "api",
			Name:      "requests_in_flight",
			Help:      "Current number of API requests being processed",
		},
	)

	// Job Metrics
	jobsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "jobs",
			Name:      "total",
			Help:      "Total number of jobs by status",
		},
		[]string{"status", "framework", "cloud"},
	)

	jobsActive = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "jobs",
			Name:      "active",
			Help:      "Current number of active jobs",
		},
		[]string{"status", "cloud"},
	)

	jobDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "jobs",
			Name:      "duration_seconds",
			Help:      "Job duration in seconds",
			Buckets:   []float64{60, 300, 600, 1800, 3600, 7200, 14400, 28800, 86400},
		},
		[]string{"framework", "cloud", "status"},
	)

	jobQueueWaitTime = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "jobs",
			Name:      "queue_wait_seconds",
			Help:      "Time spent in queue before scheduling",
			Buckets:   []float64{1, 5, 10, 30, 60, 120, 300, 600, 1800},
		},
		[]string{"priority", "cloud"},
	)

	jobGPUsRequested = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "jobs",
			Name:      "gpus_requested",
			Help:      "Number of GPUs requested per job",
			Buckets:   []float64{1, 2, 4, 8, 16, 32, 64, 128, 256, 512},
		},
		[]string{"gpu_type", "cloud"},
	)

	// Scheduler Metrics
	schedulerDecisions = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "scheduler",
			Name:      "decisions_total",
			Help:      "Total number of scheduling decisions",
		},
		[]string{"backend", "decision"},
	)

	schedulerLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "scheduler",
			Name:      "latency_seconds",
			Help:      "Scheduling decision latency",
			Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1},
		},
		[]string{"backend"},
	)

	// Cluster Metrics
	clusterCapacity = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "cluster",
			Name:      "capacity",
			Help:      "Total cluster capacity",
		},
		[]string{"cluster", "cloud", "resource"},
	)

	clusterAvailable = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "cluster",
			Name:      "available",
			Help:      "Available cluster resources",
		},
		[]string{"cluster", "cloud", "resource"},
	)

	clusterHealth = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "cluster",
			Name:      "healthy",
			Help:      "Cluster health status (1=healthy, 0=unhealthy)",
		},
		[]string{"cluster", "cloud"},
	)

	// Cost Metrics
	costTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "cost",
			Name:      "total_dollars",
			Help:      "Total cost in dollars",
		},
		[]string{"cloud", "instance_type", "user"},
	)

	costSavings = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "cost",
			Name:      "savings_dollars",
			Help:      "Cost savings from optimization",
		},
		[]string{"optimization_type", "cloud"},
	)

	// Quota Metrics
	quotaUsage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "quota",
			Name:      "usage",
			Help:      "Current quota usage",
		},
		[]string{"scope", "scope_id", "resource"},
	)

	quotaLimit = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "quota",
			Name:      "limit",
			Help:      "Quota limits",
		},
		[]string{"scope", "scope_id", "resource"},
	)

	quotaRejections = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "quota",
			Name:      "rejections_total",
			Help:      "Total quota rejections",
		},
		[]string{"scope", "resource"},
	)

	// Circuit Breaker Metrics
	circuitBreakerState = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "circuit_breaker",
			Name:      "state",
			Help:      "Circuit breaker state (0=closed, 1=open, 2=half-open)",
		},
		[]string{"name"},
	)

	circuitBreakerFailures = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "circuit_breaker",
			Name:      "failures_total",
			Help:      "Total circuit breaker failures",
		},
		[]string{"name"},
	)

	// HA Metrics
	haLeaderStatus = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "ha",
			Name:      "is_leader",
			Help:      "Whether this node is the leader (1=leader, 0=follower)",
		},
	)

	haLeaderChanges = promauto.NewCounter(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "ha",
			Name:      "leader_changes_total",
			Help:      "Total number of leader changes",
		},
	)

	haClusterSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "ha",
			Name:      "cluster_size",
			Help:      "Number of nodes in the HA cluster",
		},
	)

	haHealthyNodes = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "ha",
			Name:      "healthy_nodes",
			Help:      "Number of healthy nodes in the HA cluster",
		},
	)

	// Audit Metrics
	auditEventsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "audit",
			Name:      "events_total",
			Help:      "Total audit events",
		},
		[]string{"event_type", "outcome"},
	)

	// DLQ Metrics
	dlqSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "dlq",
			Name:      "size",
			Help:      "Current DLQ size",
		},
	)

	dlqProcessed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "dlq",
			Name:      "processed_total",
			Help:      "Total DLQ entries processed",
		},
		[]string{"status"},
	)

	// ============================================================================
	// INFERENCE METRICS (Deployments/Services - NOT Jobs)
	// ============================================================================

	// Inference Deployments (long-running services)
	inferenceDeploymentsActive = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "deployments_active",
			Help:      "Number of active inference deployments",
		},
		[]string{"model", "framework", "cloud"},
	)

	inferenceReplicasDesired = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "replicas_desired",
			Help:      "Desired replica count for inference deployment",
		},
		[]string{"deployment", "model"},
	)

	inferenceReplicasReady = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "replicas_ready",
			Help:      "Ready replica count for inference deployment",
		},
		[]string{"deployment", "model"},
	)

	// Inference Request Metrics (per-request latency, not job duration)
	inferenceRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "requests_total",
			Help:      "Total inference requests",
		},
		[]string{"model", "status", "cloud"},
	)

	inferenceRequestLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "request_latency_seconds",
			Help:      "Inference request latency (end-to-end)",
			Buckets:   []float64{.01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
		},
		[]string{"model", "cloud"},
	)

	// LLM-specific metrics
	inferenceTimeToFirstToken = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "time_to_first_token_seconds",
			Help:      "Time to first token for streaming LLM inference",
			Buckets:   []float64{.01, .025, .05, .1, .25, .5, 1, 2, 5},
		},
		[]string{"model"},
	)

	inferenceTokensPerSecond = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "tokens_per_second",
			Help:      "Token generation throughput",
			Buckets:   []float64{10, 25, 50, 100, 200, 500, 1000, 2000},
		},
		[]string{"model", "phase"}, // phase: prefill, decode
	)

	inferenceTokensTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "tokens_total",
			Help:      "Total tokens processed",
		},
		[]string{"model", "direction"}, // direction: input, output
	)

	// Batch and queue metrics for inference
	inferenceBatchSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "batch_size",
			Help:      "Batch size for inference requests",
			Buckets:   []float64{1, 2, 4, 8, 16, 32, 64, 128, 256},
		},
		[]string{"model"},
	)

	inferenceQueueDepth = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "queue_depth",
			Help:      "Current inference request queue depth",
		},
		[]string{"model", "cloud"},
	)

	inferenceQueueWait = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "queue_wait_seconds",
			Help:      "Time spent in inference queue",
			Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2},
		},
		[]string{"model"},
	)

	// GPU utilization for inference
	inferenceGPUMemoryUsed = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "gpu_memory_used_bytes",
			Help:      "GPU memory used by inference model",
		},
		[]string{"deployment", "model", "gpu_index"},
	)

	inferenceGPUUtilization = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "gpu_utilization_percent",
			Help:      "GPU compute utilization for inference",
		},
		[]string{"deployment", "model", "gpu_index"},
	)

	// Autoscaling events for inference
	inferenceAutoscaleEvents = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "autoscale_events_total",
			Help:      "Autoscaling events for inference deployments",
		},
		[]string{"deployment", "direction"}, // direction: up, down
	)

	// Model loading metrics
	inferenceModelLoadTime = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "model_load_seconds",
			Help:      "Time to load model into GPU memory",
			Buckets:   []float64{1, 5, 10, 30, 60, 120, 300, 600},
		},
		[]string{"model", "cloud"},
	)

	inferenceModelLoadsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "model_loads_total",
			Help:      "Total model loads",
		},
		[]string{"model", "status"}, // status: success, failure
	)

	// KV cache metrics (critical for LLM inference)
	inferenceKVCacheUsage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "quantum",
			Subsystem: "inference",
			Name:      "kv_cache_usage_percent",
			Help:      "KV cache utilization (vLLM/TGI)",
		},
		[]string{"deployment", "model"},
	)
)

// ============================================================================
// METRICS COLLECTOR
// ============================================================================

// Collector collects and exposes Quantum metrics
type Collector struct {
	registry *prometheus.Registry
	mu       sync.RWMutex
}

var (
	globalCollector *Collector
	collectorOnce   sync.Once
)

// GetCollector returns the global metrics collector
func GetCollector() *Collector {
	collectorOnce.Do(func() {
		globalCollector = &Collector{
			registry: prometheus.DefaultRegisterer.(*prometheus.Registry),
		}
	})
	return globalCollector
}

// Handler returns the Prometheus HTTP handler
func Handler() http.Handler {
	return promhttp.Handler()
}

// ============================================================================
// API METRICS
// ============================================================================

// RecordAPIRequest records an API request
func RecordAPIRequest(method, endpoint string, status int, duration time.Duration) {
	apiRequestsTotal.WithLabelValues(method, endpoint, strconv.Itoa(status)).Inc()
	apiRequestDuration.WithLabelValues(method, endpoint).Observe(duration.Seconds())
}

// IncrementInFlight increments the in-flight request counter
func IncrementInFlight() {
	apiRequestsInFlight.Inc()
}

// DecrementInFlight decrements the in-flight request counter
func DecrementInFlight() {
	apiRequestsInFlight.Dec()
}

// APIMiddleware returns HTTP middleware for API metrics
func APIMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		IncrementInFlight()
		defer DecrementInFlight()

		start := time.Now()
		wrapped := &responseWriter{ResponseWriter: w, statusCode: 200}

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start)
		RecordAPIRequest(r.Method, r.URL.Path, wrapped.statusCode, duration)
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *responseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

// ============================================================================
// JOB METRICS
// ============================================================================

// RecordJobSubmitted records a job submission
func RecordJobSubmitted(framework, cloud string, gpus int, gpuType string) {
	jobsTotal.WithLabelValues("submitted", framework, cloud).Inc()
	jobsActive.WithLabelValues("pending", cloud).Inc()
	jobGPUsRequested.WithLabelValues(gpuType, cloud).Observe(float64(gpus))
}

// RecordJobStarted records a job start
func RecordJobStarted(framework, cloud string, queueWaitSeconds float64, priority string) {
	jobsTotal.WithLabelValues("started", framework, cloud).Inc()
	jobsActive.WithLabelValues("pending", cloud).Dec()
	jobsActive.WithLabelValues("running", cloud).Inc()
	jobQueueWaitTime.WithLabelValues(priority, cloud).Observe(queueWaitSeconds)
}

// RecordJobCompleted records a job completion
func RecordJobCompleted(framework, cloud, status string, durationSeconds float64) {
	jobsTotal.WithLabelValues(status, framework, cloud).Inc()
	jobsActive.WithLabelValues("running", cloud).Dec()
	jobDuration.WithLabelValues(framework, cloud, status).Observe(durationSeconds)
}

// RecordJobFailed records a job failure
func RecordJobFailed(framework, cloud string, durationSeconds float64) {
	RecordJobCompleted(framework, cloud, "failed", durationSeconds)
}

// SetActiveJobs sets the number of active jobs
func SetActiveJobs(status, cloud string, count float64) {
	jobsActive.WithLabelValues(status, cloud).Set(count)
}

// ============================================================================
// SCHEDULER METRICS
// ============================================================================

// RecordSchedulingDecision records a scheduling decision
func RecordSchedulingDecision(backend, decision string, latency time.Duration) {
	schedulerDecisions.WithLabelValues(backend, decision).Inc()
	schedulerLatency.WithLabelValues(backend).Observe(latency.Seconds())
}

// ============================================================================
// CLUSTER METRICS
// ============================================================================

// SetClusterCapacity sets cluster capacity metrics
func SetClusterCapacity(cluster, cloud string, cpus, memory, gpus float64) {
	clusterCapacity.WithLabelValues(cluster, cloud, "cpus").Set(cpus)
	clusterCapacity.WithLabelValues(cluster, cloud, "memory_bytes").Set(memory)
	clusterCapacity.WithLabelValues(cluster, cloud, "gpus").Set(gpus)
}

// SetClusterAvailable sets cluster available resources
func SetClusterAvailable(cluster, cloud string, cpus, memory, gpus float64) {
	clusterAvailable.WithLabelValues(cluster, cloud, "cpus").Set(cpus)
	clusterAvailable.WithLabelValues(cluster, cloud, "memory_bytes").Set(memory)
	clusterAvailable.WithLabelValues(cluster, cloud, "gpus").Set(gpus)
}

// SetClusterHealth sets cluster health status
func SetClusterHealth(cluster, cloud string, healthy bool) {
	val := float64(0)
	if healthy {
		val = 1
	}
	clusterHealth.WithLabelValues(cluster, cloud).Set(val)
}

// ============================================================================
// COST METRICS
// ============================================================================

// RecordCost records compute cost
func RecordCost(cloud, instanceType, user string, dollars float64) {
	costTotal.WithLabelValues(cloud, instanceType, user).Add(dollars)
}

// RecordCostSavings records cost savings
func RecordCostSavings(optimizationType, cloud string, dollars float64) {
	costSavings.WithLabelValues(optimizationType, cloud).Add(dollars)
}

// ============================================================================
// QUOTA METRICS
// ============================================================================

// SetQuotaUsage sets quota usage
func SetQuotaUsage(scope, scopeID, resource string, usage float64) {
	quotaUsage.WithLabelValues(scope, scopeID, resource).Set(usage)
}

// SetQuotaLimit sets quota limit
func SetQuotaLimit(scope, scopeID, resource string, limit float64) {
	quotaLimit.WithLabelValues(scope, scopeID, resource).Set(limit)
}

// RecordQuotaRejection records a quota rejection
func RecordQuotaRejection(scope, resource string) {
	quotaRejections.WithLabelValues(scope, resource).Inc()
}

// ============================================================================
// CIRCUIT BREAKER METRICS
// ============================================================================

// SetCircuitBreakerState sets circuit breaker state
// state: 0=closed, 1=open, 2=half-open
func SetCircuitBreakerState(name string, state int) {
	circuitBreakerState.WithLabelValues(name).Set(float64(state))
}

// RecordCircuitBreakerFailure records a circuit breaker failure
func RecordCircuitBreakerFailure(name string) {
	circuitBreakerFailures.WithLabelValues(name).Inc()
}

// ============================================================================
// HA METRICS
// ============================================================================

// SetLeaderStatus sets leader status
func SetLeaderStatus(isLeader bool) {
	val := float64(0)
	if isLeader {
		val = 1
	}
	haLeaderStatus.Set(val)
}

// RecordLeaderChange records a leader change
func RecordLeaderChange() {
	haLeaderChanges.Inc()
}

// SetHAClusterSize sets HA cluster size
func SetHAClusterSize(size int) {
	haClusterSize.Set(float64(size))
}

// SetHAHealthyNodes sets healthy node count
func SetHAHealthyNodes(count int) {
	haHealthyNodes.Set(float64(count))
}

// ============================================================================
// AUDIT METRICS
// ============================================================================

// RecordAuditEvent records an audit event
func RecordAuditEvent(eventType, outcome string) {
	auditEventsTotal.WithLabelValues(eventType, outcome).Inc()
}

// ============================================================================
// DLQ METRICS
// ============================================================================

// SetDLQSize sets DLQ size
func SetDLQSize(size int) {
	dlqSize.Set(float64(size))
}

// RecordDLQProcessed records DLQ processing
func RecordDLQProcessed(status string) {
	dlqProcessed.WithLabelValues(status).Inc()
}

// ============================================================================
// INFERENCE METRICS (Services/Deployments - Continuous workloads)
// ============================================================================

// RecordInferenceDeployment records an inference deployment
func RecordInferenceDeployment(model, framework, cloud string, active bool) {
	val := float64(0)
	if active {
		val = 1
	}
	inferenceDeploymentsActive.WithLabelValues(model, framework, cloud).Set(val)
}

// SetInferenceReplicas sets replica counts for an inference deployment
func SetInferenceReplicas(deployment, model string, desired, ready int) {
	inferenceReplicasDesired.WithLabelValues(deployment, model).Set(float64(desired))
	inferenceReplicasReady.WithLabelValues(deployment, model).Set(float64(ready))
}

// RecordInferenceRequest records an inference request
func RecordInferenceRequest(model, status, cloud string, latency time.Duration) {
	inferenceRequestsTotal.WithLabelValues(model, status, cloud).Inc()
	if status == "success" {
		inferenceRequestLatency.WithLabelValues(model, cloud).Observe(latency.Seconds())
	}
}

// RecordTimeToFirstToken records TTFT for streaming LLM inference
func RecordTimeToFirstToken(model string, ttft time.Duration) {
	inferenceTimeToFirstToken.WithLabelValues(model).Observe(ttft.Seconds())
}

// RecordTokenThroughput records token generation rate
func RecordTokenThroughput(model, phase string, tokensPerSec float64) {
	inferenceTokensPerSecond.WithLabelValues(model, phase).Observe(tokensPerSec)
}

// RecordTokens records token counts
func RecordTokens(model, direction string, count int) {
	inferenceTokensTotal.WithLabelValues(model, direction).Add(float64(count))
}

// RecordInferenceBatch records batch size for inference
func RecordInferenceBatch(model string, batchSize int) {
	inferenceBatchSize.WithLabelValues(model).Observe(float64(batchSize))
}

// SetInferenceQueueDepth sets the current queue depth
func SetInferenceQueueDepth(model, cloud string, depth int) {
	inferenceQueueDepth.WithLabelValues(model, cloud).Set(float64(depth))
}

// RecordInferenceQueueWait records time spent waiting in queue
func RecordInferenceQueueWait(model string, wait time.Duration) {
	inferenceQueueWait.WithLabelValues(model).Observe(wait.Seconds())
}

// SetInferenceGPUMemory sets GPU memory usage for inference
func SetInferenceGPUMemory(deployment, model string, gpuIndex int, usedBytes float64) {
	inferenceGPUMemoryUsed.WithLabelValues(deployment, model, strconv.Itoa(gpuIndex)).Set(usedBytes)
}

// SetInferenceGPUUtilization sets GPU utilization for inference
func SetInferenceGPUUtilization(deployment, model string, gpuIndex int, percent float64) {
	inferenceGPUUtilization.WithLabelValues(deployment, model, strconv.Itoa(gpuIndex)).Set(percent)
}

// RecordInferenceAutoscale records an autoscaling event
func RecordInferenceAutoscale(deployment, direction string) {
	inferenceAutoscaleEvents.WithLabelValues(deployment, direction).Inc()
}

// RecordModelLoad records model loading time
func RecordModelLoad(model, cloud, status string, loadTime time.Duration) {
	inferenceModelLoadsTotal.WithLabelValues(model, status).Inc()
	if status == "success" {
		inferenceModelLoadTime.WithLabelValues(model, cloud).Observe(loadTime.Seconds())
	}
}

// SetKVCacheUsage sets KV cache utilization
func SetKVCacheUsage(deployment, model string, usagePercent float64) {
	inferenceKVCacheUsage.WithLabelValues(deployment, model).Set(usagePercent)
}
