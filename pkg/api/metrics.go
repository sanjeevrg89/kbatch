package api

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// ============================================
// Prometheus Metrics Registry
// ============================================

var (
	// ============================================
	// Job Metrics
	// ============================================

	// JobSubmissions tracks total job submissions
	JobSubmissions = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_job_submissions_total",
			Help: "Total number of job submissions",
		},
		[]string{"framework", "cloud", "status", "user"},
	)

	// JobDuration tracks job execution duration
	JobDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "quantum_job_duration_seconds",
			Help: "Job execution duration in seconds",
			Buckets: []float64{
				60,     // 1 minute
				300,    // 5 minutes
				900,    // 15 minutes
				1800,   // 30 minutes
				3600,   // 1 hour
				7200,   // 2 hours
				14400,  // 4 hours
				28800,  // 8 hours
				86400,  // 24 hours
			},
		},
		[]string{"framework", "cloud", "status"},
	)

	// JobQueueTime tracks time spent in queue
	JobQueueTime = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "quantum_job_queue_time_seconds",
			Help: "Time job spent in queue before starting",
			Buckets: []float64{1, 5, 10, 30, 60, 120, 300, 600, 1800, 3600},
		},
		[]string{"framework", "cloud"},
	)

	// JobsByState tracks current jobs by state
	JobsByState = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_jobs_by_state",
			Help: "Current number of jobs by state",
		},
		[]string{"state"},
	)

	// JobFailureReasons tracks failure reasons
	JobFailureReasons = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_job_failures_total",
			Help: "Total job failures by reason",
		},
		[]string{"framework", "reason"},
	)

	// ============================================
	// API Metrics
	// ============================================

	// APILatency tracks API endpoint latency
	APILatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "quantum_api_latency_seconds",
			Help: "API endpoint latency in seconds",
			Buckets: []float64{
				.001,  // 1ms
				.005,  // 5ms
				.01,   // 10ms
				.025,  // 25ms
				.05,   // 50ms
				.1,    // 100ms
				.25,   // 250ms
				.5,    // 500ms
				1,     // 1s
				2.5,   // 2.5s
				5,     // 5s
			},
		},
		[]string{"method", "endpoint", "status"},
	)

	// APIRequestsTotal tracks total API requests
	APIRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_api_requests_total",
			Help: "Total number of API requests",
		},
		[]string{"method", "endpoint", "status"},
	)

	// APIErrorsTotal tracks API errors
	APIErrorsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_api_errors_total",
			Help: "Total number of API errors",
		},
		[]string{"method", "endpoint", "error_type"},
	)

	// APIRateLimitHits tracks rate limit hits
	APIRateLimitHits = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_api_rate_limit_hits_total",
			Help: "Total rate limit hits",
		},
		[]string{"endpoint", "user"},
	)

	// ConcurrentConnections tracks concurrent API connections
	ConcurrentConnections = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantum_api_concurrent_connections",
			Help: "Current number of concurrent API connections",
		},
	)

	// ============================================
	// Multi-Cloud Routing Metrics
	// ============================================

	// CloudQueries tracks cloud provider API queries
	CloudQueries = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_cloud_queries_total",
			Help: "Total cloud provider API queries",
		},
		[]string{"provider", "operation", "status"},
	)

	// CloudQueryLatency tracks cloud API latency
	CloudQueryLatency = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "quantum_cloud_query_latency_seconds",
			Help: "Cloud provider API latency",
			Buckets: []float64{.1, .2, .3, .4, .5, .75, 1, 1.5, 2, 3, 5},
		},
		[]string{"provider", "operation"},
	)

	// CloudPricing tracks current GPU pricing
	CloudPricing = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_cloud_price_per_gpu_hour",
			Help: "Current GPU pricing per hour by cloud provider",
		},
		[]string{"provider", "gpu_type", "region"},
	)

	// CloudAvailability tracks GPU availability
	CloudAvailability = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_cloud_gpu_availability",
			Help: "GPU availability by cloud provider (0-1)",
		},
		[]string{"provider", "gpu_type", "region"},
	)

	// RoutingDecisionTime tracks routing decision latency
	RoutingDecisionTime = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name: "quantum_routing_decision_seconds",
			Help: "Time to make cloud routing decision",
			Buckets: []float64{.05, .1, .15, .2, .25, .3, .4, .5, .75, 1},
		},
	)

	// JobsRoutedToCloud tracks routing decisions
	JobsRoutedToCloud = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_jobs_routed_total",
			Help: "Total jobs routed to each cloud",
		},
		[]string{"cloud", "reason"},
	)

	// SpotInterruptions tracks spot instance interruptions
	SpotInterruptions = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_spot_interruptions_total",
			Help: "Total spot instance interruptions",
		},
		[]string{"cloud", "gpu_type"},
	)

	// ============================================
	// Database Metrics
	// ============================================

	// DBConnectionPool tracks database connection pool stats
	DBConnectionPool = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_db_connection_pool",
			Help: "Database connection pool statistics",
		},
		[]string{"state"}, // active, idle, waiting
	)

	// DBQueryDuration tracks database query latency
	DBQueryDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "quantum_db_query_duration_seconds",
			Help: "Database query duration",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2},
		},
		[]string{"operation", "table"},
	)

	// DBQueriesTotal tracks total database queries
	DBQueriesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_db_queries_total",
			Help: "Total database queries",
		},
		[]string{"operation", "table", "status"},
	)

	// DBTransactionsTotal tracks database transactions
	DBTransactionsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_db_transactions_total",
			Help: "Total database transactions",
		},
		[]string{"status"}, // committed, rolled_back
	)

	// DBReplicationLag tracks replication lag
	DBReplicationLag = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantum_db_replication_lag_seconds",
			Help: "Database replication lag in seconds",
		},
	)

	// ============================================
	// Cost Tracking Metrics
	// ============================================

	// TotalCostSavings tracks cumulative cost savings
	TotalCostSavings = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_cost_savings_total_usd",
			Help: "Total cost savings vs on-demand pricing",
		},
		[]string{"cloud"},
	)

	// JobCost tracks cost per job
	JobCost = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "quantum_job_cost_usd",
			Help: "Cost per job in USD",
			Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000},
		},
		[]string{"framework", "cloud", "gpu_type"},
	)

	// HourlyCost tracks hourly spending
	HourlyCost = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_hourly_cost_usd",
			Help: "Current hourly cost in USD",
		},
		[]string{"cloud"},
	)

	// CostByUser tracks spending by user
	CostByUser = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_cost_by_user_usd",
			Help: "Cumulative cost by user",
		},
		[]string{"user", "account"},
	)

	// ============================================
	// Resource Metrics
	// ============================================

	// GPUUtilization tracks GPU utilization
	GPUUtilization = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_gpu_utilization",
			Help: "GPU utilization (0-1)",
		},
		[]string{"job_id", "node", "gpu_index"},
	)

	// GPUMemoryUsage tracks GPU memory usage
	GPUMemoryUsage = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_gpu_memory_bytes",
			Help: "GPU memory usage in bytes",
		},
		[]string{"job_id", "node", "gpu_index"},
	)

	// NodeCount tracks total nodes by type
	NodeCount = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_nodes_total",
			Help: "Total number of nodes",
		},
		[]string{"cloud", "instance_type", "state"},
	)

	// PodCount tracks pod counts
	PodCount = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_pods_total",
			Help: "Total number of pods",
		},
		[]string{"namespace", "state"},
	)

	// ============================================
	// Scheduler Metrics
	// ============================================

	// QueueDepth tracks queue depth
	QueueDepth = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "quantum_queue_depth",
			Help: "Number of jobs in queue",
		},
		[]string{"queue"},
	)

	// SchedulingLatency tracks scheduling latency
	SchedulingLatency = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name: "quantum_scheduling_latency_seconds",
			Help: "Job scheduling latency",
			Buckets: []float64{.1, .25, .5, 1, 2.5, 5, 10, 30, 60},
		},
	)

	// PreemptionEvents tracks job preemptions
	PreemptionEvents = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_preemption_events_total",
			Help: "Total job preemption events",
		},
		[]string{"reason"},
	)

	// ============================================
	// SLA Metrics
	// ============================================

	// Uptime tracks service uptime
	Uptime = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantum_uptime_seconds",
			Help: "Service uptime in seconds",
		},
	)

	// JobSuccessRate tracks job success rate
	JobSuccessRate = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantum_job_success_rate",
			Help: "Job success rate (0-1)",
		},
	)

	// APIAvailability tracks API availability
	APIAvailability = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantum_api_availability",
			Help: "API availability (0-1)",
		},
	)

	// MTTR tracks mean time to recovery
	MTTR = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "quantum_mttr_seconds",
			Help: "Mean time to recovery in seconds",
		},
	)

	// IncidentsTotal tracks total incidents
	IncidentsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantum_incidents_total",
			Help: "Total number of incidents",
		},
		[]string{"severity", "component"},
	)
)

// ============================================
// Metric Recording Helpers
// ============================================

// RecordJobSubmission records a job submission
func RecordJobSubmission(framework, cloud, status, user string) {
	JobSubmissions.WithLabelValues(framework, cloud, status, user).Inc()
}

// RecordJobDuration records a job duration
func RecordJobDuration(framework, cloud, status string, duration time.Duration) {
	JobDuration.WithLabelValues(framework, cloud, status).Observe(duration.Seconds())
}

// RecordJobQueueTime records time spent in queue
func RecordJobQueueTime(framework, cloud string, queueTime time.Duration) {
	JobQueueTime.WithLabelValues(framework, cloud).Observe(queueTime.Seconds())
}

// RecordAPILatency records API request latency
func RecordAPILatency(method, endpoint, status string, duration time.Duration) {
	APILatency.WithLabelValues(method, endpoint, status).Observe(duration.Seconds())
	APIRequestsTotal.WithLabelValues(method, endpoint, status).Inc()
}

// RecordAPIError records an API error
func RecordAPIError(method, endpoint, errorType string) {
	APIErrorsTotal.WithLabelValues(method, endpoint, errorType).Inc()
}

// RecordCloudQuery records a cloud provider query
func RecordCloudQuery(provider, operation, status string, duration time.Duration) {
	CloudQueries.WithLabelValues(provider, operation, status).Inc()
	CloudQueryLatency.WithLabelValues(provider, operation).Observe(duration.Seconds())
}

// UpdateCloudPricing updates GPU pricing
func UpdateCloudPricing(provider, gpuType, region string, pricePerHour float64) {
	CloudPricing.WithLabelValues(provider, gpuType, region).Set(pricePerHour)
}

// UpdateCloudAvailability updates GPU availability
func UpdateCloudAvailability(provider, gpuType, region string, availability float64) {
	CloudAvailability.WithLabelValues(provider, gpuType, region).Set(availability)
}

// RecordRoutingDecision records routing decision time
func RecordRoutingDecision(duration time.Duration) {
	RoutingDecisionTime.Observe(duration.Seconds())
}

// RecordJobRouting records a job routing decision
func RecordJobRouting(cloud, reason string) {
	JobsRoutedToCloud.WithLabelValues(cloud, reason).Inc()
}

// RecordSpotInterruption records a spot interruption
func RecordSpotInterruption(cloud, gpuType string) {
	SpotInterruptions.WithLabelValues(cloud, gpuType).Inc()
}

// UpdateDBConnectionPool updates database connection pool metrics
func UpdateDBConnectionPool(active, idle, waiting int) {
	DBConnectionPool.WithLabelValues("active").Set(float64(active))
	DBConnectionPool.WithLabelValues("idle").Set(float64(idle))
	DBConnectionPool.WithLabelValues("waiting").Set(float64(waiting))
}

// RecordDBQuery records a database query
func RecordDBQuery(operation, table, status string, duration time.Duration) {
	DBQueryDuration.WithLabelValues(operation, table).Observe(duration.Seconds())
	DBQueriesTotal.WithLabelValues(operation, table, status).Inc()
}

// RecordCostSavings records cost savings
func RecordCostSavings(cloud string, savings float64) {
	TotalCostSavings.WithLabelValues(cloud).Add(savings)
}

// RecordJobCost records job cost
func RecordJobCost(framework, cloud, gpuType string, cost float64) {
	JobCost.WithLabelValues(framework, cloud, gpuType).Observe(cost)
}

// UpdateHourlyCost updates current hourly cost
func UpdateHourlyCost(cloud string, cost float64) {
	HourlyCost.WithLabelValues(cloud).Set(cost)
}

// RecordUserCost records user spending
func RecordUserCost(user, account string, cost float64) {
	CostByUser.WithLabelValues(user, account).Add(cost)
}

// UpdateGPUUtilization updates GPU utilization
func UpdateGPUUtilization(jobID, node string, gpuIndex int, utilization float64) {
	GPUUtilization.WithLabelValues(jobID, node, string(rune(gpuIndex))).Set(utilization)
}

// UpdateQueueDepth updates queue depth
func UpdateQueueDepth(queue string, depth int) {
	QueueDepth.WithLabelValues(queue).Set(float64(depth))
}

// RecordSchedulingLatency records scheduling latency
func RecordSchedulingLatency(duration time.Duration) {
	SchedulingLatency.Observe(duration.Seconds())
}

// UpdateJobsByState updates current jobs by state
func UpdateJobsByState(state string, count int) {
	JobsByState.WithLabelValues(state).Set(float64(count))
}

// UpdateUptime updates service uptime
func UpdateUptime(uptime time.Duration) {
	Uptime.Set(uptime.Seconds())
}

// UpdateJobSuccessRate updates job success rate
func UpdateJobSuccessRate(rate float64) {
	JobSuccessRate.Set(rate)
}

// UpdateAPIAvailability updates API availability
func UpdateAPIAvailability(availability float64) {
	APIAvailability.Set(availability)
}

// RecordIncident records an incident
func RecordIncident(severity, component string) {
	IncidentsTotal.WithLabelValues(severity, component).Inc()
}
