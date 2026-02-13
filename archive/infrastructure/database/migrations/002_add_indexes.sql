-- Migration 002: Add Performance Indexes
-- Creates optimized indexes for common query patterns

BEGIN;

-- ============================================================================
-- USER INDEXES
-- ============================================================================

CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_status ON users(status);
CREATE INDEX idx_users_tier ON users(tier);

CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX idx_api_keys_hash ON api_keys(key_hash);
CREATE INDEX idx_api_keys_expires ON api_keys(expires_at) WHERE revoked_at IS NULL;

-- ============================================================================
-- JOB INDEXES
-- ============================================================================

-- Primary access patterns
CREATE INDEX idx_jobs_user_id ON jobs(user_id, submitted_at DESC);
CREATE INDEX idx_jobs_status ON jobs(status) WHERE status IN ('submitted', 'queued', 'running');
CREATE INDEX idx_jobs_submitted_at ON jobs(submitted_at DESC);
CREATE INDEX idx_jobs_completed_at ON jobs(completed_at DESC) WHERE completed_at IS NOT NULL;

-- Composite indexes for common queries
CREATE INDEX idx_jobs_user_status ON jobs(user_id, status, submitted_at DESC);
CREATE INDEX idx_jobs_user_status_time ON jobs(user_id, status, submitted_at DESC);

-- Cloud and resource filters
CREATE INDEX idx_jobs_cloud_provider ON jobs(cloud_provider, region);
CREATE INDEX idx_jobs_framework ON jobs(framework, submitted_at DESC);
CREATE INDEX idx_jobs_gpu_type ON jobs(gpu_type) WHERE gpu_type IS NOT NULL;

-- Queue management
CREATE INDEX idx_jobs_queue ON jobs(queue_name, priority DESC, submitted_at ASC)
    WHERE status IN ('submitted', 'queued');

-- Job arrays
CREATE INDEX idx_jobs_array ON jobs(array_job_id, array_task_id)
    WHERE array_job_id IS NOT NULL;

-- JSONB and array indexes
CREATE INDEX idx_jobs_labels ON jobs USING GIN (labels);
CREATE INDEX idx_jobs_tags ON jobs USING GIN (tags);

-- ============================================================================
-- JOB EVENT INDEXES
-- ============================================================================

CREATE INDEX idx_job_events_job_id ON job_events(job_id, timestamp DESC);
CREATE INDEX idx_job_events_type ON job_events(event_type, timestamp DESC);
CREATE INDEX idx_job_events_timestamp ON job_events(timestamp DESC);
CREATE INDEX idx_job_events_category ON job_events(event_category, timestamp DESC)
    WHERE event_category IN ('error', 'warning');

-- ============================================================================
-- PRICING INDEXES
-- ============================================================================

CREATE INDEX idx_cloud_pricing_provider ON cloud_pricing(cloud_provider, region, instance_type);
CREATE INDEX idx_cloud_pricing_gpu ON cloud_pricing(gpu_type, price_per_hour)
    WHERE gpu_type IS NOT NULL;
CREATE INDEX idx_cloud_pricing_spot ON cloud_pricing(cloud_provider, spot_price)
    WHERE spot_price IS NOT NULL;
CREATE INDEX idx_cloud_pricing_valid ON cloud_pricing(valid_from, valid_to);

-- ============================================================================
-- COST TRACKING INDEXES
-- ============================================================================

CREATE INDEX idx_job_costs_job_id ON job_costs(job_id);
CREATE INDEX idx_job_costs_user_id ON job_costs(user_id, billing_end DESC);
CREATE INDEX idx_job_costs_billing ON job_costs(billing_end DESC);

-- ============================================================================
-- CLUSTER INDEXES
-- ============================================================================

CREATE INDEX idx_clusters_provider ON clusters(cloud_provider, region);
CREATE INDEX idx_clusters_status ON clusters(status);

-- ============================================================================
-- VIEWS
-- ============================================================================

-- Active jobs view
CREATE VIEW active_jobs AS
SELECT
    j.*,
    u.email AS user_email,
    u.name AS user_name
FROM jobs j
JOIN users u ON j.user_id = u.id
WHERE j.status IN ('submitted', 'queued', 'running');

-- Job summary view
CREATE VIEW job_summary AS
SELECT
    j.id,
    j.user_id,
    u.email AS user_email,
    j.name,
    j.status,
    j.framework,
    j.cloud_provider,
    j.region,
    j.gpu_count,
    j.gpu_type,
    j.submitted_at,
    j.started_at,
    j.completed_at,
    j.duration_seconds,
    j.actual_cost_usd,
    j.savings_percent,
    CASE
        WHEN j.status = 'running' THEN EXTRACT(EPOCH FROM (NOW() - j.started_at))
        ELSE j.duration_seconds
    END AS runtime_seconds,
    CASE
        WHEN j.status IN ('submitted', 'queued') THEN EXTRACT(EPOCH FROM (NOW() - j.submitted_at))
        ELSE j.queue_time_seconds
    END AS current_queue_time
FROM jobs j
JOIN users u ON j.user_id = u.id;

-- User usage view
CREATE VIEW user_usage AS
SELECT
    u.id AS user_id,
    u.email,
    u.name,
    COUNT(CASE WHEN j.status IN ('submitted', 'queued', 'running') THEN 1 END) AS active_jobs,
    SUM(CASE WHEN j.status IN ('running') THEN j.gpu_count ELSE 0 END) AS active_gpus,
    COUNT(j.id) AS total_jobs,
    SUM(j.actual_cost_usd) AS total_cost,
    AVG(j.duration_seconds) AS avg_duration_seconds,
    MAX(j.submitted_at) AS last_job_submitted
FROM users u
LEFT JOIN jobs j ON u.id = j.user_id
GROUP BY u.id, u.email, u.name;

-- Update migration record
INSERT INTO schema_migrations (version, name) VALUES (2, 'add_indexes');

COMMIT;
