-- Migration 003: Add TimescaleDB for Time-Series Metrics
-- Creates hypertables for job metrics and cloud utilization

BEGIN;

-- Enable TimescaleDB extension
CREATE EXTENSION IF NOT EXISTS timescaledb;

-- ============================================================================
-- JOB METRICS HYPERTABLE
-- ============================================================================

-- Create job_metrics table for time-series metrics
CREATE TABLE job_metrics (
    time TIMESTAMPTZ NOT NULL,
    job_id UUID NOT NULL,
    metric_name VARCHAR(100) NOT NULL,
    metric_value DOUBLE PRECISION NOT NULL,
    labels JSONB,
    unit VARCHAR(50),
    PRIMARY KEY (time, job_id, metric_name, labels)
);

-- Convert to hypertable (1-day chunks)
SELECT create_hypertable('job_metrics', 'time',
    chunk_time_interval => INTERVAL '1 day',
    if_not_exists => TRUE
);

-- Enable compression for older data
ALTER TABLE job_metrics SET (
    timescaledb.compress,
    timescaledb.compress_segmentby = 'job_id, metric_name'
);

-- Add compression policy (compress chunks older than 7 days)
SELECT add_compression_policy('job_metrics', INTERVAL '7 days');

-- Add retention policy (drop data older than 90 days)
SELECT add_retention_policy('job_metrics', INTERVAL '90 days');

-- Indexes for metrics queries
CREATE INDEX idx_job_metrics_job_id ON job_metrics(job_id, time DESC);
CREATE INDEX idx_job_metrics_name ON job_metrics(metric_name, time DESC);
CREATE INDEX idx_job_metrics_labels ON job_metrics USING GIN (labels);

-- ============================================================================
-- CONTINUOUS AGGREGATES
-- ============================================================================

-- 1-hour rollups for fast dashboard queries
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

-- Add refresh policy (refresh every hour)
SELECT add_continuous_aggregate_policy('job_metrics_hourly',
    start_offset => INTERVAL '3 hours',
    end_offset => INTERVAL '1 hour',
    schedule_interval => INTERVAL '1 hour'
);

-- 1-day rollups for long-term analytics
CREATE MATERIALIZED VIEW job_metrics_daily
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('1 day', time) AS bucket,
    job_id,
    metric_name,
    AVG(metric_value) AS avg_value,
    MAX(metric_value) AS max_value,
    MIN(metric_value) AS min_value,
    PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY metric_value) AS p50_value,
    PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY metric_value) AS p95_value,
    PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY metric_value) AS p99_value,
    COUNT(*) AS sample_count
FROM job_metrics
GROUP BY bucket, job_id, metric_name
WITH NO DATA;

SELECT add_continuous_aggregate_policy('job_metrics_daily',
    start_offset => INTERVAL '3 days',
    end_offset => INTERVAL '1 day',
    schedule_interval => INTERVAL '1 day'
);

-- ============================================================================
-- CLOUD UTILIZATION HYPERTABLE
-- ============================================================================

-- Create cloud_utilization table for tracking usage by cloud/region
CREATE TABLE cloud_utilization (
    time TIMESTAMPTZ NOT NULL,
    cloud_provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    instance_type VARCHAR(100),
    active_jobs INT DEFAULT 0,
    active_gpus INT DEFAULT 0,
    active_cpus INT DEFAULT 0,
    total_cost_usd DECIMAL(10, 4) DEFAULT 0,
    PRIMARY KEY (time, cloud_provider, region, instance_type)
);

-- Convert to hypertable
SELECT create_hypertable('cloud_utilization', 'time',
    chunk_time_interval => INTERVAL '1 day',
    if_not_exists => TRUE
);

-- Enable compression
ALTER TABLE cloud_utilization SET (
    timescaledb.compress,
    timescaledb.compress_segmentby = 'cloud_provider, region, instance_type'
);

SELECT add_compression_policy('cloud_utilization', INTERVAL '7 days');
SELECT add_retention_policy('cloud_utilization', INTERVAL '365 days');

-- Continuous aggregate for hourly cloud utilization
CREATE MATERIALIZED VIEW cloud_utilization_hourly
WITH (timescaledb.continuous) AS
SELECT
    time_bucket('1 hour', time) AS bucket,
    cloud_provider,
    region,
    AVG(active_jobs) AS avg_jobs,
    MAX(active_jobs) AS max_jobs,
    AVG(active_gpus) AS avg_gpus,
    MAX(active_gpus) AS max_gpus,
    SUM(total_cost_usd) AS total_cost
FROM cloud_utilization
GROUP BY bucket, cloud_provider, region
WITH NO DATA;

SELECT add_continuous_aggregate_policy('cloud_utilization_hourly',
    start_offset => INTERVAL '3 hours',
    end_offset => INTERVAL '1 hour',
    schedule_interval => INTERVAL '1 hour'
);

-- ============================================================================
-- HELPER FUNCTIONS
-- ============================================================================

-- Function to record job metrics efficiently (batch insert)
CREATE OR REPLACE FUNCTION record_job_metrics(
    p_job_id UUID,
    p_metrics JSONB
) RETURNS VOID AS $$
BEGIN
    INSERT INTO job_metrics (time, job_id, metric_name, metric_value, labels, unit)
    SELECT
        NOW(),
        p_job_id,
        metric->>'name',
        (metric->>'value')::DOUBLE PRECISION,
        metric->'labels',
        metric->>'unit'
    FROM jsonb_array_elements(p_metrics) AS metric;
END;
$$ LANGUAGE plpgsql;

-- Function to get latest metrics for a job
CREATE OR REPLACE FUNCTION get_latest_job_metrics(
    p_job_id UUID,
    p_metric_names TEXT[] DEFAULT NULL
) RETURNS TABLE (
    metric_name VARCHAR(100),
    metric_value DOUBLE PRECISION,
    labels JSONB,
    time TIMESTAMPTZ
) AS $$
BEGIN
    RETURN QUERY
    SELECT DISTINCT ON (m.metric_name)
        m.metric_name,
        m.metric_value,
        m.labels,
        m.time
    FROM job_metrics m
    WHERE m.job_id = p_job_id
        AND (p_metric_names IS NULL OR m.metric_name = ANY(p_metric_names))
    ORDER BY m.metric_name, m.time DESC;
END;
$$ LANGUAGE plpgsql;

-- Update migration record
INSERT INTO schema_migrations (version, name) VALUES (3, 'add_timescaledb');

COMMIT;
