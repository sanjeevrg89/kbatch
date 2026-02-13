-- Quantum HPC Platform - Production Database Schema
-- PostgreSQL 15+ with TimescaleDB extension
-- Designed for 100K+ concurrent jobs, 10K+ writes/sec, sub-100ms reads

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_stat_statements";
CREATE EXTENSION IF NOT EXISTS "timescaledb";

-- ============================================================================
-- USERS & AUTHENTICATION
-- ============================================================================

-- users table (authentication, quotas, billing)
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(255),
    organization VARCHAR(255),

    -- Authentication
    password_hash VARCHAR(255),  -- bcrypt hash
    email_verified BOOLEAN DEFAULT FALSE,

    -- Quotas
    max_concurrent_jobs INT DEFAULT 100,
    max_gpus INT DEFAULT 1000,
    max_nodes INT DEFAULT 500,
    monthly_budget_usd DECIMAL(10, 2),

    -- Usage tracking
    total_jobs INT DEFAULT 0,
    total_cost_usd DECIMAL(12, 2) DEFAULT 0,
    current_jobs INT DEFAULT 0,
    current_gpus INT DEFAULT 0,

    -- Status
    status VARCHAR(50) DEFAULT 'active',  -- active, suspended, deleted
    tier VARCHAR(50) DEFAULT 'free',  -- free, pro, enterprise

    -- Metadata
    settings JSONB DEFAULT '{}',
    preferences JSONB DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_login_at TIMESTAMPTZ
);

CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_status ON users(status);
CREATE INDEX idx_users_tier ON users(tier);

-- api_keys table (JWT tokens for API authentication)
CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    -- Key information
    key_hash VARCHAR(64) NOT NULL UNIQUE,  -- SHA-256 hash of API key
    key_prefix VARCHAR(20) NOT NULL,  -- First few chars for display (qhpc_abc...)
    name VARCHAR(255),  -- Human-readable name

    -- Permissions
    scopes TEXT[] DEFAULT ARRAY['jobs:submit', 'jobs:list', 'jobs:cancel', 'jobs:logs'],

    -- Usage tracking
    last_used_at TIMESTAMPTZ,
    usage_count BIGINT DEFAULT 0,

    -- Expiration
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX idx_api_keys_hash ON api_keys(key_hash);
CREATE INDEX idx_api_keys_expires ON api_keys(expires_at) WHERE revoked_at IS NULL;

-- ============================================================================
-- JOBS & EXECUTION
-- ============================================================================

-- jobs table (main job metadata)
CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    -- Job identification
    name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255),
    job_number BIGSERIAL,  -- Sequential job number (like Slurm job ID)

    -- Status
    status VARCHAR(50) NOT NULL DEFAULT 'submitted',  -- submitted, queued, running, completed, failed, cancelled, preempted
    exit_code INT,
    error_message TEXT,

    -- Workload classification
    framework VARCHAR(50),  -- pytorch, tensorflow, ray, mpi, spark, dask, etc.
    workload_type VARCHAR(50),  -- training, inference, batch, interactive, mpi, etc.

    -- Script information
    script_path TEXT,
    script_hash VARCHAR(64),  -- SHA-256 hash for deduplication
    script_content TEXT,
    command TEXT[],  -- Actual command executed
    working_directory VARCHAR(500),
    environment JSONB,  -- Environment variables

    -- Resource requests
    cpu_count INT,
    memory_gb INT,
    gpu_count INT DEFAULT 0,
    gpu_type VARCHAR(50),  -- a100, h100, v100, etc.
    gpu_memory_gb INT,
    node_count INT DEFAULT 1,

    -- Cloud placement
    cloud_provider VARCHAR(50),  -- aws, gcp, azure, oracle, lambda, coreweave, crusoe
    region VARCHAR(50),
    availability_zone VARCHAR(50),
    instance_type VARCHAR(100),
    spot_instance BOOLEAN DEFAULT FALSE,

    -- Scheduling
    queue_name VARCHAR(100),
    priority INT DEFAULT 0,
    qos VARCHAR(100),  -- Quality of Service class
    partition VARCHAR(100),
    wall_time_seconds INT,  -- Requested wall time
    queued_at TIMESTAMPTZ,

    -- Timing
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    duration_seconds INT,
    queue_time_seconds INT,  -- Time in queue before running

    -- Cost tracking
    estimated_cost_usd DECIMAL(10, 4),
    actual_cost_usd DECIMAL(10, 4),
    cost_per_gpu_hour DECIMAL(10, 4),
    cost_per_hour DECIMAL(10, 4),
    savings_percent DECIMAL(5, 2),  -- vs on-demand baseline
    baseline_cost_usd DECIMAL(10, 4),  -- What it would cost on-demand

    -- Kubernetes resources
    namespace VARCHAR(100),
    k8s_resource_type VARCHAR(50),  -- PyTorchJob, TFJob, RayCluster, MPIJob, etc.
    k8s_resource_name VARCHAR(255),
    cluster_name VARCHAR(100),

    -- Dependencies
    dependency_job_ids UUID[],
    parent_job_id UUID REFERENCES jobs(id) ON DELETE SET NULL,
    array_job_id UUID,  -- For job arrays
    array_task_id INT,  -- Task ID within array

    -- Metadata
    labels JSONB DEFAULT '{}',  -- User-defined labels
    annotations JSONB DEFAULT '{}',  -- System annotations
    tags TEXT[],  -- Simple tags for filtering

    -- Outputs
    output_path TEXT,
    error_path TEXT,
    log_path TEXT,
    checkpoint_path TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for fast queries
CREATE INDEX idx_jobs_user_id ON jobs(user_id, submitted_at DESC);
CREATE INDEX idx_jobs_status ON jobs(status) WHERE status IN ('submitted', 'queued', 'running');
CREATE INDEX idx_jobs_cloud_provider ON jobs(cloud_provider, region);
CREATE INDEX idx_jobs_submitted_at ON jobs(submitted_at DESC);
CREATE INDEX idx_jobs_completed_at ON jobs(completed_at DESC) WHERE completed_at IS NOT NULL;
CREATE INDEX idx_jobs_user_status ON jobs(user_id, status, submitted_at DESC);
CREATE INDEX idx_jobs_framework ON jobs(framework, submitted_at DESC);
CREATE INDEX idx_jobs_gpu_type ON jobs(gpu_type) WHERE gpu_type IS NOT NULL;
CREATE INDEX idx_jobs_queue ON jobs(queue_name, priority DESC, submitted_at ASC) WHERE status IN ('submitted', 'queued');
CREATE INDEX idx_jobs_labels ON jobs USING GIN (labels);
CREATE INDEX idx_jobs_tags ON jobs USING GIN (tags);
CREATE INDEX idx_jobs_array ON jobs(array_job_id, array_task_id) WHERE array_job_id IS NOT NULL;

-- Composite index for common dashboard queries
CREATE INDEX idx_jobs_user_status_time ON jobs(user_id, status, submitted_at DESC);

-- job_events table (state transitions, logs, audit trail)
CREATE TABLE job_events (
    id BIGSERIAL PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,

    -- Event information
    event_type VARCHAR(50) NOT NULL,  -- submitted, queued, scheduled, running, completed, failed, cancelled, preempted, etc.
    event_category VARCHAR(50),  -- state_change, log, error, warning, info

    -- Message
    message TEXT,
    details JSONB,  -- Structured event data

    -- Source
    source VARCHAR(100),  -- scheduler, controller, user, system
    node_name VARCHAR(255),  -- K8s node where event occurred
    pod_name VARCHAR(255),  -- K8s pod where event occurred

    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for event queries
CREATE INDEX idx_job_events_job_id ON job_events(job_id, timestamp DESC);
CREATE INDEX idx_job_events_type ON job_events(event_type, timestamp DESC);
CREATE INDEX idx_job_events_timestamp ON job_events(timestamp DESC);
CREATE INDEX idx_job_events_category ON job_events(event_category, timestamp DESC) WHERE event_category IN ('error', 'warning');

-- Partition by time (monthly partitions for events older than 30 days)
-- This will be handled by migration script 004_add_partitions.sql

-- ============================================================================
-- METRICS & MONITORING
-- ============================================================================

-- job_metrics table (TimescaleDB hypertable for time-series metrics)
CREATE TABLE job_metrics (
    time TIMESTAMPTZ NOT NULL,
    job_id UUID NOT NULL,

    -- Metric identification
    metric_name VARCHAR(100) NOT NULL,  -- gpu_utilization, memory_usage, throughput, loss, etc.
    metric_value DOUBLE PRECISION NOT NULL,

    -- Dimensions
    labels JSONB,  -- {node: "worker-0", gpu: "0", rank: "0", ...}

    -- Metadata
    unit VARCHAR(50),  -- percent, bytes, requests_per_second, etc.

    PRIMARY KEY (time, job_id, metric_name, labels)
);

-- Convert to TimescaleDB hypertable (requires TimescaleDB extension)
SELECT create_hypertable('job_metrics', 'time',
    chunk_time_interval => INTERVAL '1 day',
    if_not_exists => TRUE
);

-- Compression policy (compress chunks older than 7 days)
ALTER TABLE job_metrics SET (
    timescaledb.compress,
    timescaledb.compress_segmentby = 'job_id, metric_name'
);

SELECT add_compression_policy('job_metrics', INTERVAL '7 days');

-- Retention policy (drop data older than 90 days)
SELECT add_retention_policy('job_metrics', INTERVAL '90 days');

-- Indexes for metrics queries
CREATE INDEX idx_job_metrics_job_id ON job_metrics(job_id, time DESC);
CREATE INDEX idx_job_metrics_name ON job_metrics(metric_name, time DESC);
CREATE INDEX idx_job_metrics_labels ON job_metrics USING GIN (labels);

-- Continuous aggregates for fast dashboard queries (1-hour rollups)
CREATE MATERIALIZED VIEW job_metrics_hourly
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('1 hour', time) AS bucket,
    job_id,
    metric_name,
    AVG(metric_value) AS avg_value,
    MAX(metric_value) AS max_value,
    MIN(metric_value) AS min_value,
    COUNT(*) AS sample_count
FROM job_metrics
GROUP BY bucket, job_id, metric_name
WITH NO DATA;

SELECT add_continuous_aggregate_policy('job_metrics_hourly',
    start_offset => INTERVAL '3 hours',
    end_offset => INTERVAL '1 hour',
    schedule_interval => INTERVAL '1 hour'
);

-- ============================================================================
-- CLOUD & PRICING
-- ============================================================================

-- cloud_pricing table (historical pricing data for cost optimization)
CREATE TABLE cloud_pricing (
    id BIGSERIAL PRIMARY KEY,

    -- Cloud provider information
    cloud_provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    availability_zone VARCHAR(50),

    -- Instance information
    instance_type VARCHAR(100) NOT NULL,
    instance_family VARCHAR(50),  -- p4, p5, g5, etc.
    cpu_count INT,
    memory_gb INT,
    gpu_count INT,
    gpu_type VARCHAR(50),
    gpu_memory_gb INT,

    -- Pricing
    price_per_hour DECIMAL(10, 4) NOT NULL,
    spot_price DECIMAL(10, 4),
    preemptible_price DECIMAL(10, 4),  -- GCP term for spot

    -- Availability metrics
    availability DECIMAL(5, 2),  -- 0-100% availability
    interruption_rate DECIMAL(5, 4),  -- 0.0 to 1.0 (spot interruption rate)

    -- Performance metrics
    network_bandwidth_gbps DECIMAL(8, 2),
    storage_bandwidth_gbps DECIMAL(8, 2),

    -- Metadata
    features JSONB,  -- {efa: true, nvlink: true, etc.}

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    valid_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    valid_to TIMESTAMPTZ
);

CREATE INDEX idx_cloud_pricing_provider ON cloud_pricing(cloud_provider, region, instance_type);
CREATE INDEX idx_cloud_pricing_gpu ON cloud_pricing(gpu_type, price_per_hour) WHERE gpu_type IS NOT NULL;
CREATE INDEX idx_cloud_pricing_spot ON cloud_pricing(cloud_provider, spot_price) WHERE spot_price IS NOT NULL;
CREATE INDEX idx_cloud_pricing_valid ON cloud_pricing(valid_from, valid_to);

-- cloud_utilization table (track actual usage by cloud/region)
CREATE TABLE cloud_utilization (
    time TIMESTAMPTZ NOT NULL,

    -- Cloud dimensions
    cloud_provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    instance_type VARCHAR(100),

    -- Utilization metrics
    active_jobs INT DEFAULT 0,
    active_gpus INT DEFAULT 0,
    active_cpus INT DEFAULT 0,
    total_cost_usd DECIMAL(10, 4) DEFAULT 0,

    PRIMARY KEY (time, cloud_provider, region, instance_type)
);

SELECT create_hypertable('cloud_utilization', 'time',
    chunk_time_interval => INTERVAL '1 day',
    if_not_exists => TRUE
);

-- ============================================================================
-- COST TRACKING
-- ============================================================================

-- job_costs table (detailed cost breakdown per job)
CREATE TABLE job_costs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    -- Cost breakdown
    compute_cost_usd DECIMAL(10, 4),
    storage_cost_usd DECIMAL(10, 4),
    network_cost_usd DECIMAL(10, 4),
    total_cost_usd DECIMAL(10, 4) NOT NULL,

    -- Baseline comparison
    baseline_compute_cost_usd DECIMAL(10, 4),  -- On-demand equivalent
    savings_usd DECIMAL(10, 4),
    savings_percent DECIMAL(5, 2),

    -- Billing period
    billing_start TIMESTAMPTZ NOT NULL,
    billing_end TIMESTAMPTZ NOT NULL,

    -- Metadata
    cost_tags JSONB,  -- For cost allocation

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_job_costs_job_id ON job_costs(job_id);
CREATE INDEX idx_job_costs_user_id ON job_costs(user_id, billing_end DESC);
CREATE INDEX idx_job_costs_billing ON job_costs(billing_end DESC);

-- user_quotas table (quota tracking and enforcement)
CREATE TABLE user_quotas (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,

    -- Current usage (real-time)
    current_jobs INT DEFAULT 0,
    current_gpus INT DEFAULT 0,
    current_cpus INT DEFAULT 0,
    current_cost_today_usd DECIMAL(10, 2) DEFAULT 0,
    current_cost_month_usd DECIMAL(10, 2) DEFAULT 0,

    -- Limits
    max_concurrent_jobs INT DEFAULT 100,
    max_concurrent_gpus INT DEFAULT 1000,
    max_concurrent_cpus INT DEFAULT 10000,
    daily_budget_usd DECIMAL(10, 2),
    monthly_budget_usd DECIMAL(10, 2),

    -- Reset tracking
    last_daily_reset TIMESTAMPTZ,
    last_monthly_reset TIMESTAMPTZ,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================================
-- CLUSTERS & INFRASTRUCTURE
-- ============================================================================

-- clusters table (registered K8s clusters)
CREATE TABLE clusters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) UNIQUE NOT NULL,

    -- Cluster information
    cloud_provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    cluster_type VARCHAR(50),  -- eks, gke, aks

    -- Connection info (encrypted)
    kubeconfig_encrypted BYTEA,
    api_endpoint VARCHAR(500),

    -- Capabilities
    gpu_types TEXT[],
    max_nodes INT,
    autoscaling_enabled BOOLEAN DEFAULT TRUE,

    -- Status
    status VARCHAR(50) DEFAULT 'active',  -- active, draining, maintenance, offline
    health_status VARCHAR(50),  -- healthy, degraded, unhealthy
    last_health_check TIMESTAMPTZ,

    -- Metadata
    labels JSONB DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_clusters_provider ON clusters(cloud_provider, region);
CREATE INDEX idx_clusters_status ON clusters(status);

-- ============================================================================
-- SCHEMA MIGRATIONS
-- ============================================================================

-- schema_migrations table (track applied migrations)
CREATE TABLE schema_migrations (
    version INT PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    checksum VARCHAR(64)  -- SHA-256 of migration file
);

-- ============================================================================
-- VIEWS FOR COMMON QUERIES
-- ============================================================================

-- Active jobs view (jobs currently queued or running)
CREATE VIEW active_jobs AS
SELECT
    j.*,
    u.email AS user_email,
    u.name AS user_name
FROM jobs j
JOIN users u ON j.user_id = u.id
WHERE j.status IN ('submitted', 'queued', 'running');

-- Job summary view (with computed fields)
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

-- User usage view (aggregated usage stats)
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

-- ============================================================================
-- TRIGGERS
-- ============================================================================

-- Update updated_at timestamp automatically
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER update_jobs_updated_at BEFORE UPDATE ON jobs
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_clusters_updated_at BEFORE UPDATE ON clusters
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Update user quota when job status changes
CREATE OR REPLACE FUNCTION update_user_quota()
RETURNS TRIGGER AS $$
BEGIN
    -- Job started running
    IF NEW.status = 'running' AND OLD.status != 'running' THEN
        UPDATE user_quotas
        SET current_jobs = current_jobs + 1,
            current_gpus = current_gpus + COALESCE(NEW.gpu_count, 0),
            current_cpus = current_cpus + COALESCE(NEW.cpu_count, 0),
            updated_at = NOW()
        WHERE user_id = NEW.user_id;
    END IF;

    -- Job stopped running
    IF OLD.status = 'running' AND NEW.status IN ('completed', 'failed', 'cancelled') THEN
        UPDATE user_quotas
        SET current_jobs = GREATEST(current_jobs - 1, 0),
            current_gpus = GREATEST(current_gpus - COALESCE(OLD.gpu_count, 0), 0),
            current_cpus = GREATEST(current_cpus - COALESCE(OLD.cpu_count, 0), 0),
            updated_at = NOW()
        WHERE user_id = OLD.user_id;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER update_quota_on_job_change AFTER UPDATE ON jobs
    FOR EACH ROW EXECUTE FUNCTION update_user_quota();

-- ============================================================================
-- INITIAL DATA
-- ============================================================================

-- Insert initial schema migration
INSERT INTO schema_migrations (version, name, checksum) VALUES
(0, 'initial_schema', '');

-- Grant permissions (adjust for your deployment)
-- GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO quantum_app;
-- GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO quantum_app;
