-- Migration 004: Add Table Partitioning
-- Implements range partitioning for job_events table for better performance at scale

BEGIN;

-- ============================================================================
-- PARTITION JOB_EVENTS BY TIMESTAMP
-- ============================================================================

-- Note: This migration requires stopping writes to job_events temporarily
-- In production, use pg_partman for zero-downtime partitioning

-- Rename existing table
ALTER TABLE job_events RENAME TO job_events_old;

-- Create partitioned table
CREATE TABLE job_events (
    id BIGSERIAL,
    job_id UUID NOT NULL,
    event_type VARCHAR(50) NOT NULL,
    event_category VARCHAR(50),
    message TEXT,
    details JSONB,
    source VARCHAR(100),
    node_name VARCHAR(255),
    pod_name VARCHAR(255),
    timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, timestamp)
) PARTITION BY RANGE (timestamp);

-- Add foreign key constraint
ALTER TABLE job_events ADD CONSTRAINT fk_job_events_job_id
    FOREIGN KEY (job_id) REFERENCES jobs(id) ON DELETE CASCADE;

-- Create initial partitions (current month + 6 future months)
DO $$
DECLARE
    start_date DATE := DATE_TRUNC('month', CURRENT_DATE);
    end_date DATE;
    partition_name TEXT;
    i INT;
BEGIN
    FOR i IN 0..6 LOOP
        end_date := start_date + INTERVAL '1 month';
        partition_name := 'job_events_' || TO_CHAR(start_date, 'YYYY_MM');

        EXECUTE format(
            'CREATE TABLE %I PARTITION OF job_events
             FOR VALUES FROM (%L) TO (%L)',
            partition_name,
            start_date,
            end_date
        );

        -- Add indexes to each partition
        EXECUTE format('CREATE INDEX idx_%I_job_id ON %I(job_id, timestamp DESC)',
            partition_name, partition_name);
        EXECUTE format('CREATE INDEX idx_%I_type ON %I(event_type, timestamp DESC)',
            partition_name, partition_name);

        start_date := end_date;
    END LOOP;
END $$;

-- Create default partition for data outside defined ranges
CREATE TABLE job_events_default PARTITION OF job_events DEFAULT;

-- Migrate data from old table (if any exists)
INSERT INTO job_events (id, job_id, event_type, event_category, message, details,
                        source, node_name, pod_name, timestamp)
SELECT id, job_id, event_type, event_category, message, details,
       source, node_name, pod_name, timestamp
FROM job_events_old
ON CONFLICT DO NOTHING;

-- Drop old table
DROP TABLE job_events_old;

-- ============================================================================
-- AUTOMATIC PARTITION MANAGEMENT
-- ============================================================================

-- Function to create next month's partition
CREATE OR REPLACE FUNCTION create_next_month_partition()
RETURNS VOID AS $$
DECLARE
    next_month DATE := DATE_TRUNC('month', CURRENT_DATE + INTERVAL '6 months');
    end_date DATE := next_month + INTERVAL '1 month';
    partition_name TEXT := 'job_events_' || TO_CHAR(next_month, 'YYYY_MM');
BEGIN
    -- Check if partition already exists
    IF NOT EXISTS (
        SELECT 1 FROM pg_class WHERE relname = partition_name
    ) THEN
        EXECUTE format(
            'CREATE TABLE %I PARTITION OF job_events
             FOR VALUES FROM (%L) TO (%L)',
            partition_name,
            next_month,
            end_date
        );

        -- Add indexes
        EXECUTE format('CREATE INDEX idx_%I_job_id ON %I(job_id, timestamp DESC)',
            partition_name, partition_name);
        EXECUTE format('CREATE INDEX idx_%I_type ON %I(event_type, timestamp DESC)',
            partition_name, partition_name);

        RAISE NOTICE 'Created partition: %', partition_name;
    END IF;
END;
$$ LANGUAGE plpgsql;

-- Function to drop old partitions (keep last 12 months)
CREATE OR REPLACE FUNCTION drop_old_event_partitions()
RETURNS VOID AS $$
DECLARE
    cutoff_date DATE := DATE_TRUNC('month', CURRENT_DATE - INTERVAL '12 months');
    partition_record RECORD;
BEGIN
    FOR partition_record IN
        SELECT tablename
        FROM pg_tables
        WHERE schemaname = 'public'
          AND tablename LIKE 'job_events_____\_\_\_\_' -- pattern: job_events_YYYY_MM
          AND tablename < 'job_events_' || TO_CHAR(cutoff_date, 'YYYY_MM')
    LOOP
        EXECUTE format('DROP TABLE IF EXISTS %I', partition_record.tablename);
        RAISE NOTICE 'Dropped old partition: %', partition_record.tablename;
    END LOOP;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- PARTITION MAINTENANCE JOBS (using pg_cron if available)
-- ============================================================================

-- Note: Requires pg_cron extension
-- CREATE EXTENSION IF NOT EXISTS pg_cron;

-- Schedule monthly partition creation (1st of each month at 00:00)
-- SELECT cron.schedule('create-event-partition', '0 0 1 * *', 'SELECT create_next_month_partition()');

-- Schedule monthly partition cleanup (1st of each month at 01:00)
-- SELECT cron.schedule('drop-old-event-partitions', '0 1 1 * *', 'SELECT drop_old_event_partitions()');

-- ============================================================================
-- PARTITION FOR JOB_COSTS (OPTIONAL - ENABLE IF TABLE GROWS LARGE)
-- ============================================================================

-- Similar partitioning strategy for job_costs if needed
-- Uncomment below if job_costs table exceeds 10M rows

/*
ALTER TABLE job_costs RENAME TO job_costs_old;

CREATE TABLE job_costs (
    id UUID DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL,
    user_id UUID NOT NULL,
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
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, billing_end)
) PARTITION BY RANGE (billing_end);

-- Create quarterly partitions
DO $$
DECLARE
    start_date DATE := DATE_TRUNC('quarter', CURRENT_DATE - INTERVAL '1 year');
    end_date DATE;
    partition_name TEXT;
    i INT;
BEGIN
    FOR i IN 0..7 LOOP
        end_date := start_date + INTERVAL '3 months';
        partition_name := 'job_costs_' || TO_CHAR(start_date, 'YYYY_Q"Q"');

        EXECUTE format(
            'CREATE TABLE %I PARTITION OF job_costs
             FOR VALUES FROM (%L) TO (%L)',
            partition_name,
            start_date,
            end_date
        );

        start_date := end_date;
    END LOOP;
END $$;

CREATE TABLE job_costs_default PARTITION OF job_costs DEFAULT;

-- Migrate data
INSERT INTO job_costs SELECT * FROM job_costs_old;
DROP TABLE job_costs_old;
*/

-- ============================================================================
-- MONITORING VIEWS
-- ============================================================================

-- View to monitor partition sizes
CREATE OR REPLACE VIEW partition_sizes AS
SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size,
    pg_total_relation_size(schemaname||'.'||tablename) AS size_bytes
FROM pg_tables
WHERE tablename LIKE 'job_events_%' OR tablename LIKE 'job_costs_%'
ORDER BY size_bytes DESC;

-- View to show partition info
CREATE OR REPLACE VIEW partition_info AS
SELECT
    nmsp_parent.nspname AS parent_schema,
    parent.relname AS parent_table,
    nmsp_child.nspname AS child_schema,
    child.relname AS child_partition,
    pg_get_expr(child.relpartbound, child.oid) AS partition_bounds
FROM pg_inherits
JOIN pg_class parent ON pg_inherits.inhparent = parent.oid
JOIN pg_class child ON pg_inherits.inhrelid = child.oid
JOIN pg_namespace nmsp_parent ON nmsp_parent.oid = parent.relnamespace
JOIN pg_namespace nmsp_child ON nmsp_child.oid = child.relnamespace
WHERE parent.relname IN ('job_events', 'job_costs')
ORDER BY parent.relname, child.relname;

-- Update migration record
INSERT INTO schema_migrations (version, name) VALUES (4, 'add_partitions');

COMMIT;

-- ============================================================================
-- POST-MIGRATION NOTES
-- ============================================================================

-- 1. Run ANALYZE to update statistics
-- ANALYZE job_events;

-- 2. If using pg_cron, enable the extension and schedule maintenance jobs:
-- CREATE EXTENSION pg_cron;
-- SELECT cron.schedule('create-event-partition', '0 0 1 * *', 'SELECT create_next_month_partition()');
-- SELECT cron.schedule('drop-old-event-partitions', '0 1 1 * *', 'SELECT drop_old_event_partitions()');

-- 3. Monitor partition sizes regularly:
-- SELECT * FROM partition_sizes;
-- SELECT * FROM partition_info;
