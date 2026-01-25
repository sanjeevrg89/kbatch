-- Quantum HPC Platform - Common Database Queries
-- Optimized queries for production use with performance notes

-- ============================================================================
-- JOB QUERIES
-- ============================================================================

-- Get job by ID (single lookup - < 1ms)
-- Name: get_job_by_id
SELECT
    j.*,
    u.email AS user_email,
    u.name AS user_name
FROM jobs j
JOIN users u ON j.user_id = u.id
WHERE j.id = $1;

-- Get job by job number (user-friendly ID)
-- Name: get_job_by_number
SELECT
    j.*,
    u.email AS user_email,
    u.name AS user_name
FROM jobs j
JOIN users u ON j.user_id = u.id
WHERE j.job_number = $1;

-- List user's jobs with pagination (< 50ms for 10K rows)
-- Name: list_user_jobs
SELECT
    j.id,
    j.name,
    j.status,
    j.framework,
    j.gpu_count,
    j.gpu_type,
    j.submitted_at,
    j.started_at,
    j.completed_at,
    j.duration_seconds,
    j.actual_cost_usd,
    j.savings_percent
FROM jobs j
WHERE j.user_id = $1
ORDER BY j.submitted_at DESC
LIMIT $2 OFFSET $3;

-- List jobs with filters (status, framework, cloud provider)
-- Name: list_jobs_filtered
SELECT
    j.id,
    j.user_id,
    j.name,
    j.status,
    j.framework,
    j.cloud_provider,
    j.region,
    j.gpu_count,
    j.gpu_type,
    j.submitted_at,
    j.actual_cost_usd
FROM jobs j
WHERE
    ($1::UUID IS NULL OR j.user_id = $1)
    AND ($2::VARCHAR IS NULL OR j.status = $2)
    AND ($3::VARCHAR IS NULL OR j.framework = $3)
    AND ($4::VARCHAR IS NULL OR j.cloud_provider = $4)
    AND ($5::TIMESTAMPTZ IS NULL OR j.submitted_at >= $5)
    AND ($6::TIMESTAMPTZ IS NULL OR j.submitted_at <= $6)
ORDER BY j.submitted_at DESC
LIMIT $7 OFFSET $8;

-- Get active jobs (queued or running)
-- Name: get_active_jobs
SELECT
    j.id,
    j.user_id,
    j.name,
    j.status,
    j.gpu_count,
    j.gpu_type,
    j.submitted_at,
    j.started_at,
    CASE
        WHEN j.status = 'running' THEN EXTRACT(EPOCH FROM (NOW() - j.started_at))
        ELSE NULL
    END AS runtime_seconds,
    CASE
        WHEN j.status = 'queued' THEN EXTRACT(EPOCH FROM (NOW() - j.submitted_at))
        ELSE NULL
    END AS queue_time_seconds
FROM jobs j
WHERE j.status IN ('queued', 'running')
ORDER BY j.submitted_at ASC;

-- Get jobs in queue (for scheduler)
-- Name: get_queued_jobs
SELECT
    j.id,
    j.user_id,
    j.name,
    j.priority,
    j.queue_name,
    j.gpu_count,
    j.gpu_type,
    j.cpu_count,
    j.memory_gb,
    j.submitted_at,
    j.dependency_job_ids
FROM jobs j
WHERE j.status = 'queued'
ORDER BY j.priority DESC, j.submitted_at ASC
LIMIT $1;

-- Search jobs by tags
-- Name: search_jobs_by_tags
SELECT j.*
FROM jobs j
WHERE j.tags @> $1::TEXT[]
ORDER BY j.submitted_at DESC
LIMIT $2;

-- Search jobs by labels (JSONB)
-- Name: search_jobs_by_labels
SELECT j.*
FROM jobs j
WHERE j.labels @> $1::JSONB
ORDER BY j.submitted_at DESC
LIMIT $2;

-- ============================================================================
-- JOB EVENT QUERIES
-- ============================================================================

-- Get job events chronologically
-- Name: get_job_events
SELECT
    event_type,
    event_category,
    message,
    details,
    source,
    timestamp
FROM job_events
WHERE job_id = $1
ORDER BY timestamp ASC;

-- Get recent error events for a job
-- Name: get_job_errors
SELECT
    event_type,
    message,
    details,
    timestamp
FROM job_events
WHERE job_id = $1
  AND event_category = 'error'
ORDER BY timestamp DESC
LIMIT $2;

-- Get job logs (streaming)
-- Name: get_job_logs
SELECT
    message,
    timestamp
FROM job_events
WHERE job_id = $1
  AND event_category = 'log'
  AND timestamp > $2
ORDER BY timestamp ASC;

-- ============================================================================
-- COST TRACKING QUERIES
-- ============================================================================

-- Calculate total cost by user (with time range)
-- Name: get_user_costs
SELECT
    j.user_id,
    u.email,
    u.name,
    COUNT(j.id) AS total_jobs,
    SUM(j.actual_cost_usd) AS total_cost,
    SUM(j.baseline_cost_usd - j.actual_cost_usd) AS total_savings,
    AVG(j.savings_percent) AS avg_savings_percent
FROM jobs j
JOIN users u ON j.user_id = u.id
WHERE j.completed_at BETWEEN $1 AND $2
  AND j.actual_cost_usd IS NOT NULL
GROUP BY j.user_id, u.email, u.name
ORDER BY total_cost DESC;

-- Calculate cost by project/team (using labels)
-- Name: get_project_costs
SELECT
    j.labels->>'project' AS project,
    j.labels->>'team' AS team,
    COUNT(j.id) AS total_jobs,
    SUM(j.actual_cost_usd) AS total_cost,
    SUM(j.gpu_count * j.duration_seconds / 3600.0) AS total_gpu_hours
FROM jobs j
WHERE j.completed_at BETWEEN $1 AND $2
  AND j.labels ? 'project'
GROUP BY j.labels->>'project', j.labels->>'team'
ORDER BY total_cost DESC;

-- Calculate cost by cloud provider
-- Name: get_cloud_costs
SELECT
    cloud_provider,
    region,
    COUNT(*) AS job_count,
    SUM(actual_cost_usd) AS total_cost,
    AVG(actual_cost_usd) AS avg_cost_per_job,
    SUM(gpu_count * duration_seconds / 3600.0) AS total_gpu_hours
FROM jobs
WHERE completed_at BETWEEN $1 AND $2
  AND actual_cost_usd IS NOT NULL
GROUP BY cloud_provider, region
ORDER BY total_cost DESC;

-- Get daily cost breakdown
-- Name: get_daily_costs
SELECT
    DATE(completed_at) AS date,
    COUNT(*) AS jobs_completed,
    SUM(actual_cost_usd) AS daily_cost,
    SUM(baseline_cost_usd - actual_cost_usd) AS daily_savings
FROM jobs
WHERE completed_at BETWEEN $1 AND $2
  AND actual_cost_usd IS NOT NULL
GROUP BY DATE(completed_at)
ORDER BY date DESC;

-- ============================================================================
-- ANALYTICS QUERIES
-- ============================================================================

-- Get average job duration by framework
-- Name: get_avg_duration_by_framework
SELECT
    framework,
    COUNT(*) AS job_count,
    AVG(duration_seconds) AS avg_duration_seconds,
    PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY duration_seconds) AS median_duration,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY duration_seconds) AS p95_duration
FROM jobs
WHERE status = 'completed'
  AND completed_at > NOW() - INTERVAL '30 days'
  AND duration_seconds IS NOT NULL
GROUP BY framework
ORDER BY job_count DESC;

-- Get GPU utilization by type
-- Name: get_gpu_utilization
SELECT
    gpu_type,
    COUNT(*) AS jobs_run,
    SUM(gpu_count * duration_seconds / 3600.0) AS total_gpu_hours,
    AVG(actual_cost_usd / NULLIF(gpu_count, 0) / NULLIF(duration_seconds / 3600.0, 0)) AS avg_cost_per_gpu_hour
FROM jobs
WHERE status = 'completed'
  AND completed_at > NOW() - INTERVAL '30 days'
  AND gpu_count > 0
GROUP BY gpu_type
ORDER BY total_gpu_hours DESC;

-- Get cloud provider utilization
-- Name: get_cloud_utilization
SELECT
    cloud_provider,
    region,
    COUNT(*) AS total_jobs,
    COUNT(CASE WHEN spot_instance THEN 1 END) AS spot_jobs,
    SUM(duration_seconds / 3600.0) AS total_hours,
    SUM(actual_cost_usd) AS total_cost
FROM jobs
WHERE completed_at > NOW() - INTERVAL '7 days'
  AND status = 'completed'
GROUP BY cloud_provider, region
ORDER BY total_cost DESC;

-- Get spot instance interruption rate
-- Name: get_spot_interruption_rate
SELECT
    cloud_provider,
    gpu_type,
    COUNT(*) AS spot_jobs,
    COUNT(CASE WHEN status = 'preempted' THEN 1 END) AS interrupted_jobs,
    ROUND(100.0 * COUNT(CASE WHEN status = 'preempted' THEN 1 END) / COUNT(*), 2) AS interruption_rate
FROM jobs
WHERE spot_instance = TRUE
  AND submitted_at > NOW() - INTERVAL '30 days'
GROUP BY cloud_provider, gpu_type
HAVING COUNT(*) >= 10  -- Only show if we have enough samples
ORDER BY interruption_rate DESC;

-- Get job failure rate by framework
-- Name: get_failure_rate_by_framework
SELECT
    framework,
    COUNT(*) AS total_jobs,
    COUNT(CASE WHEN status = 'failed' THEN 1 END) AS failed_jobs,
    ROUND(100.0 * COUNT(CASE WHEN status = 'failed' THEN 1 END) / COUNT(*), 2) AS failure_rate,
    COUNT(CASE WHEN status = 'completed' THEN 1 END) AS successful_jobs
FROM jobs
WHERE submitted_at > NOW() - INTERVAL '30 days'
  AND status IN ('completed', 'failed')
GROUP BY framework
ORDER BY total_jobs DESC;

-- Get queue time statistics
-- Name: get_queue_time_stats
SELECT
    queue_name,
    COUNT(*) AS jobs_processed,
    AVG(queue_time_seconds) AS avg_queue_time,
    PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY queue_time_seconds) AS median_queue_time,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY queue_time_seconds) AS p95_queue_time,
    MAX(queue_time_seconds) AS max_queue_time
FROM jobs
WHERE started_at > NOW() - INTERVAL '7 days'
  AND queue_time_seconds IS NOT NULL
GROUP BY queue_name
ORDER BY jobs_processed DESC;

-- ============================================================================
-- JOB METRICS QUERIES (TimescaleDB)
-- ============================================================================

-- Get GPU utilization metrics for a job
-- Name: get_job_gpu_metrics
SELECT
    time,
    metric_value AS gpu_utilization,
    labels->>'gpu' AS gpu_id,
    labels->>'node' AS node_name
FROM job_metrics
WHERE job_id = $1
  AND metric_name = 'gpu_utilization'
  AND time > NOW() - INTERVAL '1 hour'
ORDER BY time DESC;

-- Get average metrics over time (using continuous aggregate)
-- Name: get_job_metrics_hourly
SELECT
    bucket AS time,
    metric_name,
    avg_value,
    max_value,
    min_value
FROM job_metrics_hourly
WHERE job_id = $1
  AND bucket >= $2
  AND bucket <= $3
ORDER BY bucket ASC, metric_name;

-- Get throughput metrics for a job
-- Name: get_job_throughput
SELECT
    time_bucket('5 minutes', time) AS bucket,
    AVG(metric_value) AS avg_throughput,
    MAX(metric_value) AS max_throughput
FROM job_metrics
WHERE job_id = $1
  AND metric_name = 'throughput'
  AND time > NOW() - INTERVAL '1 hour'
GROUP BY bucket
ORDER BY bucket ASC;

-- Compare metrics across jobs (e.g., training loss)
-- Name: compare_job_metrics
SELECT
    j.id AS job_id,
    j.name AS job_name,
    m.time,
    m.metric_value
FROM job_metrics m
JOIN jobs j ON m.job_id = j.id
WHERE j.id = ANY($1::UUID[])
  AND m.metric_name = $2
  AND m.time > $3
ORDER BY m.time ASC;

-- ============================================================================
-- USER & QUOTA QUERIES
-- ============================================================================

-- Get user with current quota usage
-- Name: get_user_with_quotas
SELECT
    u.*,
    q.current_jobs,
    q.current_gpus,
    q.current_cpus,
    q.current_cost_today_usd,
    q.current_cost_month_usd,
    q.max_concurrent_jobs,
    q.max_concurrent_gpus,
    q.daily_budget_usd,
    q.monthly_budget_usd
FROM users u
LEFT JOIN user_quotas q ON u.id = q.user_id
WHERE u.id = $1;

-- Check if user can submit job (quota enforcement)
-- Name: check_user_quota
SELECT
    CASE
        WHEN q.current_jobs >= q.max_concurrent_jobs THEN FALSE
        WHEN q.current_gpus + $2 > q.max_concurrent_gpus THEN FALSE
        WHEN q.current_cpus + $3 > q.max_concurrent_cpus THEN FALSE
        WHEN q.monthly_budget_usd IS NOT NULL
         AND q.current_cost_month_usd >= q.monthly_budget_usd THEN FALSE
        ELSE TRUE
    END AS can_submit,
    q.current_jobs,
    q.max_concurrent_jobs,
    q.current_gpus,
    q.max_concurrent_gpus
FROM user_quotas q
WHERE q.user_id = $1;

-- Get top users by cost
-- Name: get_top_users_by_cost
SELECT
    u.id,
    u.email,
    u.name,
    u.organization,
    COUNT(j.id) AS total_jobs,
    SUM(j.actual_cost_usd) AS total_cost,
    SUM(j.gpu_count * j.duration_seconds / 3600.0) AS total_gpu_hours
FROM users u
JOIN jobs j ON u.id = j.user_id
WHERE j.completed_at BETWEEN $1 AND $2
GROUP BY u.id, u.email, u.name, u.organization
ORDER BY total_cost DESC
LIMIT $3;

-- ============================================================================
-- CLOUD PRICING QUERIES
-- ============================================================================

-- Get cheapest GPU instances for requirements
-- Name: find_cheapest_instances
SELECT
    cloud_provider,
    region,
    instance_type,
    gpu_type,
    gpu_count,
    price_per_hour,
    spot_price,
    COALESCE(spot_price, price_per_hour) AS effective_price
FROM cloud_pricing
WHERE gpu_type = $1
  AND gpu_count >= $2
  AND (availability IS NULL OR availability > 50)
ORDER BY effective_price ASC
LIMIT $3;

-- Compare pricing across clouds
-- Name: compare_cloud_pricing
SELECT
    cloud_provider,
    AVG(price_per_hour) AS avg_on_demand_price,
    AVG(spot_price) AS avg_spot_price,
    AVG((price_per_hour - spot_price) / NULLIF(price_per_hour, 0) * 100) AS avg_spot_discount
FROM cloud_pricing
WHERE gpu_type = $1
  AND spot_price IS NOT NULL
GROUP BY cloud_provider
ORDER BY avg_spot_price ASC;

-- ============================================================================
-- DASHBOARD QUERIES
-- ============================================================================

-- Get dashboard summary (single query for overview)
-- Name: get_dashboard_summary
SELECT
    (SELECT COUNT(*) FROM jobs WHERE status = 'running') AS running_jobs,
    (SELECT COUNT(*) FROM jobs WHERE status = 'queued') AS queued_jobs,
    (SELECT COUNT(*) FROM jobs WHERE submitted_at > NOW() - INTERVAL '24 hours') AS jobs_24h,
    (SELECT SUM(gpu_count) FROM jobs WHERE status = 'running') AS active_gpus,
    (SELECT SUM(actual_cost_usd) FROM jobs WHERE completed_at > NOW() - INTERVAL '24 hours') AS cost_24h,
    (SELECT SUM(actual_cost_usd) FROM jobs WHERE completed_at >= DATE_TRUNC('month', NOW())) AS cost_month,
    (SELECT COUNT(DISTINCT user_id) FROM jobs WHERE submitted_at > NOW() - INTERVAL '24 hours') AS active_users;

-- Get recent job activity (for live feed)
-- Name: get_recent_activity
SELECT
    j.id,
    j.name,
    j.status,
    j.framework,
    j.gpu_count,
    u.email AS user_email,
    j.updated_at
FROM jobs j
JOIN users u ON j.user_id = u.id
ORDER BY j.updated_at DESC
LIMIT $1;

-- ============================================================================
-- PERFORMANCE NOTES
-- ============================================================================

-- All queries are optimized for:
-- - < 100ms p95 latency
-- - Use of appropriate indexes
-- - Minimal joins
-- - Pagination support
-- - TimescaleDB continuous aggregates where applicable

-- For production:
-- 1. Use prepared statements (pgx.Prepare)
-- 2. Use connection pooling (pgxpool)
-- 3. Monitor slow queries with pg_stat_statements
-- 4. Run EXPLAIN ANALYZE on all queries
-- 5. Set appropriate work_mem and shared_buffers
