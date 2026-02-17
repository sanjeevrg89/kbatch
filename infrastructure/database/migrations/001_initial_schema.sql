-- Migration 001: Initial Schema
-- Creates core tables for users, jobs, events, and pricing

BEGIN;

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_stat_statements";

-- ============================================================================
-- USERS & AUTHENTICATION
-- ============================================================================

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(255),
    organization VARCHAR(255),
    password_hash VARCHAR(255),
    email_verified BOOLEAN DEFAULT FALSE,
    max_concurrent_jobs INT DEFAULT 100,
    max_gpus INT DEFAULT 1000,
    max_nodes INT DEFAULT 500,
    monthly_budget_usd DECIMAL(10, 2),
    total_jobs INT DEFAULT 0,
    total_cost_usd DECIMAL(12, 2) DEFAULT 0,
    current_jobs INT DEFAULT 0,
    current_gpus INT DEFAULT 0,
    status VARCHAR(50) DEFAULT 'active',
    tier VARCHAR(50) DEFAULT 'free',
    settings JSONB DEFAULT '{}',
    preferences JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_login_at TIMESTAMPTZ
);

CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key_hash VARCHAR(64) NOT NULL UNIQUE,
    key_prefix VARCHAR(20) NOT NULL,
    name VARCHAR(255),
    scopes TEXT[] DEFAULT ARRAY['jobs:submit', 'jobs:list', 'jobs:cancel', 'jobs:logs'],
    last_used_at TIMESTAMPTZ,
    usage_count BIGINT DEFAULT 0,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================================
-- JOBS & EXECUTION
-- ============================================================================

CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255),
    job_number BIGSERIAL,
    status VARCHAR(50) NOT NULL DEFAULT 'submitted',
    exit_code INT,
    error_message TEXT,
    framework VARCHAR(50),
    workload_type VARCHAR(50),
    script_path TEXT,
    script_hash VARCHAR(64),
    script_content TEXT,
    command TEXT[],
    working_directory VARCHAR(500),
    environment JSONB,
    cpu_count INT,
    memory_gb INT,
    gpu_count INT DEFAULT 0,
    gpu_type VARCHAR(50),
    gpu_memory_gb INT,
    node_count INT DEFAULT 1,
    cloud_provider VARCHAR(50),
    region VARCHAR(50),
    availability_zone VARCHAR(50),
    instance_type VARCHAR(100),
    spot_instance BOOLEAN DEFAULT FALSE,
    queue_name VARCHAR(100),
    priority INT DEFAULT 0,
    qos VARCHAR(100),
    partition VARCHAR(100),
    wall_time_seconds INT,
    queued_at TIMESTAMPTZ,
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    duration_seconds INT,
    queue_time_seconds INT,
    estimated_cost_usd DECIMAL(10, 4),
    actual_cost_usd DECIMAL(10, 4),
    cost_per_gpu_hour DECIMAL(10, 4),
    cost_per_hour DECIMAL(10, 4),
    savings_percent DECIMAL(5, 2),
    baseline_cost_usd DECIMAL(10, 4),
    namespace VARCHAR(100),
    k8s_resource_type VARCHAR(50),
    k8s_resource_name VARCHAR(255),
    cluster_name VARCHAR(100),
    dependency_job_ids UUID[],
    parent_job_id UUID REFERENCES jobs(id) ON DELETE SET NULL,
    array_job_id UUID,
    array_task_id INT,
    labels JSONB DEFAULT '{}',
    annotations JSONB DEFAULT '{}',
    tags TEXT[],
    output_path TEXT,
    error_path TEXT,
    log_path TEXT,
    checkpoint_path TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE job_events (
    id BIGSERIAL PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    event_type VARCHAR(50) NOT NULL,
    event_category VARCHAR(50),
    message TEXT,
    details JSONB,
    source VARCHAR(100),
    node_name VARCHAR(255),
    pod_name VARCHAR(255),
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================================
-- CLOUD & PRICING
-- ============================================================================

CREATE TABLE cloud_pricing (
    id BIGSERIAL PRIMARY KEY,
    cloud_provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    availability_zone VARCHAR(50),
    instance_type VARCHAR(100) NOT NULL,
    instance_family VARCHAR(50),
    cpu_count INT,
    memory_gb INT,
    gpu_count INT,
    gpu_type VARCHAR(50),
    gpu_memory_gb INT,
    price_per_hour DECIMAL(10, 4) NOT NULL,
    spot_price DECIMAL(10, 4),
    preemptible_price DECIMAL(10, 4),
    availability DECIMAL(5, 2),
    interruption_rate DECIMAL(5, 4),
    network_bandwidth_gbps DECIMAL(8, 2),
    storage_bandwidth_gbps DECIMAL(8, 2),
    features JSONB,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    valid_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    valid_to TIMESTAMPTZ
);

-- ============================================================================
-- COST TRACKING
-- ============================================================================

CREATE TABLE job_costs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    compute_cost_usd DECIMAL(10, 4),
    storage_cost_usd DECIMAL(10, 4),
    network_cost_usd DECIMAL(10, 4),
    total_cost_usd DECIMAL(10, 4) NOT NULL,
    baseline_compute_cost_usd DECIMAL(10, 4),
    savings_usd DECIMAL(10, 4),
    savings_percent DECIMAL(5, 2),
    billing_start TIMESTAMPTZ NOT NULL,
    billing_end TIMESTAMPTZ NOT NULL,
    cost_tags JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_quotas (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    current_jobs INT DEFAULT 0,
    current_gpus INT DEFAULT 0,
    current_cpus INT DEFAULT 0,
    current_cost_today_usd DECIMAL(10, 2) DEFAULT 0,
    current_cost_month_usd DECIMAL(10, 2) DEFAULT 0,
    max_concurrent_jobs INT DEFAULT 100,
    max_concurrent_gpus INT DEFAULT 1000,
    max_concurrent_cpus INT DEFAULT 10000,
    daily_budget_usd DECIMAL(10, 2),
    monthly_budget_usd DECIMAL(10, 2),
    last_daily_reset TIMESTAMPTZ,
    last_monthly_reset TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================================
-- CLUSTERS & INFRASTRUCTURE
-- ============================================================================

CREATE TABLE clusters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) UNIQUE NOT NULL,
    cloud_provider VARCHAR(50) NOT NULL,
    region VARCHAR(50) NOT NULL,
    cluster_type VARCHAR(50),
    kubeconfig_encrypted BYTEA,
    api_endpoint VARCHAR(500),
    gpu_types TEXT[],
    max_nodes INT,
    autoscaling_enabled BOOLEAN DEFAULT TRUE,
    status VARCHAR(50) DEFAULT 'active',
    health_status VARCHAR(50),
    last_health_check TIMESTAMPTZ,
    labels JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================================
-- TRIGGERS
-- ============================================================================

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

-- ============================================================================
-- SCHEMA MIGRATIONS TABLE
-- ============================================================================

CREATE TABLE schema_migrations (
    version INT PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    checksum VARCHAR(64)
);

INSERT INTO schema_migrations (version, name) VALUES (1, 'initial_schema');

COMMIT;
