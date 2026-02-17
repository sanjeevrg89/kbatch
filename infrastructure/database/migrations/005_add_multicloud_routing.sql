-- Migration 005: Add multi-cloud routing fields
-- Adds support for intelligent cloud routing across CoreWeave, Oracle, and GCP

-- Add new columns to jobs table for cloud routing
ALTER TABLE jobs
ADD COLUMN IF NOT EXISTS preferred_cloud VARCHAR(50),
ADD COLUMN IF NOT EXISTS optimize_for VARCHAR(50) DEFAULT 'performance',  -- 'cost' or 'performance'
ADD COLUMN IF NOT EXISTS compliance_required BOOLEAN DEFAULT FALSE,
ADD COLUMN IF NOT EXISTS routing_reason TEXT,  -- Why this cloud was selected
ADD COLUMN IF NOT EXISTS routing_score DECIMAL(5, 2);  -- Score from routing algorithm (0-100)

-- Add index for cloud routing queries
CREATE INDEX IF NOT EXISTS idx_jobs_preferred_cloud ON jobs(preferred_cloud) WHERE preferred_cloud IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_jobs_optimize_for ON jobs(optimize_for);
CREATE INDEX IF NOT EXISTS idx_jobs_compliance ON jobs(compliance_required) WHERE compliance_required = TRUE;

-- Add comments for documentation
COMMENT ON COLUMN jobs.preferred_cloud IS 'User-specified cloud preference (coreweave, oracle, gcp)';
COMMENT ON COLUMN jobs.optimize_for IS 'Optimization strategy: cost (cheapest) or performance (fastest)';
COMMENT ON COLUMN jobs.compliance_required IS 'Whether job requires enterprise compliance certifications (SOC2, HIPAA, etc)';
COMMENT ON COLUMN jobs.routing_reason IS 'Human-readable explanation of cloud selection decision';
COMMENT ON COLUMN jobs.routing_score IS 'Score from routing algorithm indicating confidence in selection';

-- Create cloud_routing_history table to track routing decisions
CREATE TABLE IF NOT EXISTS cloud_routing_history (
    id BIGSERIAL PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,

    -- Routing decision
    selected_cloud VARCHAR(50) NOT NULL,
    routing_reason TEXT NOT NULL,
    routing_score DECIMAL(5, 2),

    -- Factors considered
    workload_size_score DECIMAL(5, 2),
    cost_score DECIMAL(5, 2),
    performance_score DECIMAL(5, 2),
    compliance_score DECIMAL(5, 2),

    -- Alternative options considered
    alternatives JSONB,  -- [{cloud: "oracle", score: 75, reason: "..."}, ...]

    -- Routing metadata
    routing_algorithm_version VARCHAR(50) DEFAULT 'v1.0',
    routing_time_ms INT,  -- Time taken to make routing decision

    -- Outcomes (filled in after job completes)
    actual_cost_usd DECIMAL(10, 4),
    actual_duration_seconds INT,
    routing_accuracy_score DECIMAL(5, 2),  -- How well did routing decision work out?

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for routing history
CREATE INDEX idx_cloud_routing_history_job_id ON cloud_routing_history(job_id);
CREATE INDEX idx_cloud_routing_history_cloud ON cloud_routing_history(selected_cloud, created_at DESC);
CREATE INDEX idx_cloud_routing_history_created ON cloud_routing_history(created_at DESC);

-- View for routing analytics
CREATE OR REPLACE VIEW cloud_routing_analytics AS
SELECT
    selected_cloud,
    COUNT(*) AS total_jobs,
    AVG(routing_score) AS avg_routing_score,
    AVG(cost_score) AS avg_cost_score,
    AVG(performance_score) AS avg_performance_score,
    AVG(actual_cost_usd) AS avg_actual_cost,
    AVG(actual_duration_seconds) AS avg_duration,
    AVG(routing_accuracy_score) AS avg_accuracy,
    COUNT(CASE WHEN routing_accuracy_score >= 80 THEN 1 END) * 100.0 / COUNT(*) AS accuracy_rate_percent
FROM cloud_routing_history
WHERE actual_cost_usd IS NOT NULL
GROUP BY selected_cloud;

-- Update schema_migrations
INSERT INTO schema_migrations (version, name, checksum) VALUES
(5, '005_add_multicloud_routing', '')
ON CONFLICT (version) DO NOTHING;

-- Add helpful comment
COMMENT ON TABLE cloud_routing_history IS 'Tracks cloud routing decisions for analytics and optimization';
