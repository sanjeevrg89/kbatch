# Quantum HPC Database Layer

Production-grade PostgreSQL database schema and client for the Quantum HPC platform.

## Overview

This database layer is designed to handle:
- **100K+ concurrent jobs**
- **10K+ writes/second**
- **Sub-100ms read latency (p95)**
- **Millions of jobs** over time
- **High availability** with replication support

## Architecture

```
┌─────────────────────────────────────────┐
│  Application Layer (Go)                  │
│  - JobRepository                         │
│  - EventRepository                       │
│  - MetricsRepository                     │
│  - UserRepository                        │
└─────────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────────┐
│  Database Client (pgx/pgxpool)          │
│  - Connection pooling (100 conns)       │
│  - Transaction support                  │
│  - Automatic retries                    │
│  - Health checks                        │
└─────────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────────┐
│  PostgreSQL 15+ with TimescaleDB        │
│  - Tables: jobs, job_events, users      │
│  - Hypertables: job_metrics (TSdb)      │
│  - Indexes: 20+ optimized indexes       │
│  - Partitioning: Monthly for events     │
└─────────────────────────────────────────┘
```

## Quick Start

### 1. Deploy PostgreSQL

```bash
# Using Docker (for development)
docker run -d \
  --name quantum-postgres \
  -e POSTGRES_DB=quantum \
  -e POSTGRES_USER=quantum \
  -e POSTGRES_PASSWORD=quantum \
  -p 5432:5432 \
  timescale/timescaledb:latest-pg15

# Production: Use managed service (RDS, Cloud SQL, Azure Database)
```

### 2. Initialize Database

```bash
# Run migrations in order
psql -h localhost -U quantum -d quantum -f infrastructure/database/migrations/001_initial_schema.sql
psql -h localhost -U quantum -d quantum -f infrastructure/database/migrations/002_add_indexes.sql
psql -h localhost -U quantum -d quantum -f infrastructure/database/migrations/003_add_timescaledb.sql
psql -h localhost -U quantum -d quantum -f infrastructure/database/migrations/004_add_partitions.sql
```

### 3. Use in Go Application

```go
package main

import (
    "context"
    "github.com/quantumhpc/quantum/pkg/db"
)

func main() {
    ctx := context.Background()

    // Create database client
    cfg := db.DefaultConfig()
    cfg.Host = "localhost"
    cfg.Database = "quantum"
    cfg.User = "quantum"
    cfg.Password = "quantum"

    client, err := db.NewClient(ctx, cfg)
    if err != nil {
        panic(err)
    }
    defer client.Close()

    // Create repositories
    jobRepo := db.NewJobRepository(client)
    eventRepo := db.NewEventRepository(client)
    metricsRepo := db.NewMetricsRepository(client)

    // Example: Create a job
    job := &db.Job{
        UserID:   userID,
        Name:     "training-job-1",
        Status:   "submitted",
        GPUCount: 8,
        GPUType:  sql.NullString{String: "a100", Valid: true},
    }

    if err := jobRepo.CreateJob(ctx, job); err != nil {
        panic(err)
    }

    // Example: Record an event
    event := &db.JobEvent{
        JobID:     job.ID,
        EventType: "submitted",
        Message:   "Job submitted successfully",
    }

    if err := eventRepo.RecordEvent(ctx, event); err != nil {
        panic(err)
    }

    // Example: Record metrics
    metric := &db.JobMetric{
        Time:        time.Now(),
        JobID:       job.ID,
        MetricName:  "gpu_utilization",
        MetricValue: 95.5,
        Unit:        "percent",
    }

    if err := metricsRepo.RecordJobMetric(ctx, metric); err != nil {
        panic(err)
    }
}
```

## Database Schema

### Core Tables

#### `users` - User accounts and quotas
- Primary key: `id` (UUID)
- Unique: `email`
- Tracks: quotas, usage, billing tier

#### `jobs` - Job metadata and state
- Primary key: `id` (UUID)
- Auto-incrementing: `job_number` (for user-friendly IDs)
- Indexed on: `user_id`, `status`, `cloud_provider`, `submitted_at`
- Stores: resources, timing, cost, labels

#### `job_events` - State changes and logs
- Primary key: `id` (BIGSERIAL)
- Partitioned by: `timestamp` (monthly)
- Indexed on: `job_id`, `event_type`, `timestamp`

#### `job_metrics` - Time-series metrics (TimescaleDB)
- Hypertable partitioned by: `time` (daily chunks)
- Compression: After 7 days
- Retention: 90 days
- Indexed on: `job_id`, `metric_name`, `time`

#### `cloud_pricing` - Historical pricing data
- Stores: on-demand and spot prices
- Tracks: availability, interruption rates
- Indexed on: `cloud_provider`, `gpu_type`, `price_per_hour`

### Continuous Aggregates (TimescaleDB)

- `job_metrics_hourly` - 1-hour rollups
- `job_metrics_daily` - 1-day rollups with percentiles
- `cloud_utilization_hourly` - Cloud usage by hour

## Performance Optimizations

### Indexes

20+ strategically placed indexes for common query patterns:

```sql
-- User queries
CREATE INDEX idx_jobs_user_status_time ON jobs(user_id, status, submitted_at DESC);

-- Queue queries
CREATE INDEX idx_jobs_queue ON jobs(queue_name, priority DESC, submitted_at ASC)
    WHERE status IN ('submitted', 'queued');

-- Cloud queries
CREATE INDEX idx_jobs_cloud_provider ON jobs(cloud_provider, region);

-- JSONB queries
CREATE INDEX idx_jobs_labels ON jobs USING GIN (labels);
```

### Connection Pooling

```go
// Optimized for high concurrency
cfg := &db.Config{
    MaxConns:          100,  // Max connections
    MinConns:          10,   // Min idle connections
    MaxConnLifetime:   time.Hour,
    MaxConnIdleTime:   30 * time.Minute,
    HealthCheckPeriod: time.Minute,
}
```

### Batch Operations

```go
// Efficient bulk inserts (use for 1000+ rows)
metrics := []*db.JobMetric{ /* ... */ }
err := metricsRepo.RecordJobMetricsCopy(ctx, metrics)
```

### Prepared Statements

All common queries use prepared statements for better performance.

## Migration Management

Migrations are numbered and applied sequentially:

```
001_initial_schema.sql    - Core tables
002_add_indexes.sql       - Performance indexes
003_add_timescaledb.sql   - Time-series tables
004_add_partitions.sql    - Table partitioning
```

### Apply Migration

```bash
psql -h localhost -U quantum -d quantum -f migrations/001_initial_schema.sql
```

### Check Applied Migrations

```sql
SELECT * FROM schema_migrations ORDER BY version;
```

## Common Queries

See `queries.sql` for 40+ optimized queries including:

### Job Queries
- Get job by ID
- List user's jobs (paginated)
- Get active jobs
- Search by tags/labels

### Analytics Queries
- Calculate costs by user/project/timeframe
- Average job duration by framework
- GPU utilization by type
- Spot interruption rates
- Queue time statistics

### Metrics Queries
- Get job metrics over time
- Aggregate metrics (hourly/daily)
- Compare metrics across jobs
- Calculate percentiles

### Example: Get User's Jobs

```go
filter := &db.JobFilter{
    UserID: &userID,
    Status: stringPtr("running"),
    Limit:  50,
    Offset: 0,
}

jobs, err := jobRepo.ListJobs(ctx, filter)
```

### Example: Get Job Metrics

```go
startTime := time.Now().Add(-1 * time.Hour)
endTime := time.Now()

metrics, err := metricsRepo.GetJobMetrics(ctx, jobID, startTime, endTime)
```

## Production Deployment

### Hardware Recommendations

**Minimum (1K jobs/day):**
- 4 vCPU
- 16 GB RAM
- 100 GB SSD

**Recommended (10K jobs/day):**
- 8 vCPU
- 32 GB RAM
- 500 GB SSD (NVMe)

**High Scale (100K+ jobs/day):**
- 16+ vCPU
- 64+ GB RAM
- 1 TB+ SSD (NVMe)
- Read replicas for analytics

### PostgreSQL Configuration

```
# postgresql.conf
max_connections = 200
shared_buffers = 8GB
effective_cache_size = 24GB
maintenance_work_mem = 2GB
work_mem = 64MB
random_page_cost = 1.1  # For SSD

# Logging
log_min_duration_statement = 1000  # Log slow queries (>1s)
```

### TimescaleDB Configuration

```
# postgresql.conf
timescaledb.max_background_workers = 8
```

### Connection Pooling (PgBouncer)

For very high scale, use PgBouncer:

```ini
[databases]
quantum = host=postgres-primary port=5432 dbname=quantum

[pgbouncer]
pool_mode = transaction
max_client_conn = 1000
default_pool_size = 25
```

## Monitoring

### Key Metrics

```sql
-- Connection pool usage
SELECT * FROM pg_stat_activity WHERE datname = 'quantum';

-- Slow queries
SELECT * FROM pg_stat_statements ORDER BY mean_exec_time DESC LIMIT 10;

-- Table sizes
SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;

-- Index usage
SELECT
    schemaname,
    tablename,
    indexname,
    idx_scan,
    pg_size_pretty(pg_relation_size(indexrelid)) AS size
FROM pg_stat_user_indexes
ORDER BY idx_scan ASC;
```

### Health Checks

```go
// Application health check
if err := client.HealthCheck(ctx); err != nil {
    log.Errorf("Database unhealthy: %v", err)
}

// Get pool metrics
metrics := client.Metrics()
log.Infof("Pool stats: %+v", metrics)
```

## Backup & Recovery

### Automated Backups

```bash
# Daily backup (cron job)
pg_dump -h localhost -U quantum -Fc quantum > quantum_$(date +%Y%m%d).dump

# Restore
pg_restore -h localhost -U quantum -d quantum quantum_20250129.dump
```

### Point-in-Time Recovery (PITR)

Enable WAL archiving:

```
# postgresql.conf
wal_level = replica
archive_mode = on
archive_command = 'aws s3 cp %p s3://quantum-backups/wal/%f'
```

## Troubleshooting

### Slow Queries

```sql
-- Enable slow query logging
ALTER SYSTEM SET log_min_duration_statement = 1000;
SELECT pg_reload_conf();

-- Analyze query plan
EXPLAIN ANALYZE SELECT * FROM jobs WHERE user_id = '...';
```

### Connection Pool Exhausted

```go
// Increase max connections
cfg.MaxConns = 200

// Or add read replicas for analytics queries
```

### Disk Space Issues

```sql
-- Find largest tables
SELECT * FROM partition_sizes ORDER BY size_bytes DESC;

-- Drop old partitions
SELECT drop_old_event_partitions();
```

## Support

For issues or questions:
- GitHub Issues: https://github.com/quantumhpc/quantum/issues
- Docs: https://docs.quantumhpc.io
- Email: support@quantumhpc.io

## License

Apache 2.0
