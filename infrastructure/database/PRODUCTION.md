# Production Database Deployment Guide

Complete guide for deploying PostgreSQL database in production for Quantum HPC.

## Table of Contents

1. [Architecture Overview](#architecture-overview)
2. [Cloud Provider Setup](#cloud-provider-setup)
3. [Database Configuration](#database-configuration)
4. [High Availability](#high-availability)
5. [Backup & Recovery](#backup--recovery)
6. [Monitoring & Alerting](#monitoring--alerting)
7. [Performance Tuning](#performance-tuning)
8. [Security](#security)
9. [Cost Optimization](#cost-optimization)

---

## Architecture Overview

```
┌──────────────────────────────────────────────────────────┐
│                     Application Layer                     │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐               │
│  │ quantum  │  │ quantum  │  │ quantum  │  (N replicas) │
│  │   CLI    │  │   API    │  │ webhook  │               │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘               │
└───────┼─────────────┼─────────────┼────────────────────┘
        │             │             │
        └─────────────┴─────────────┘
                      │
        ┌─────────────▼──────────────┐
        │      PgBouncer (Optional)   │  Connection Pooling
        │    Max 10K connections      │
        └─────────────┬──────────────┘
                      │
        ┌─────────────▼──────────────┐
        │    PostgreSQL Primary       │  Read/Write
        │    - 16 vCPU, 64GB RAM     │
        │    - 1TB NVMe SSD          │
        └─────────────┬──────────────┘
                      │
         ┌────────────┴────────────┐
         │                         │
    ┌────▼─────┐             ┌────▼─────┐
    │ Replica 1│             │ Replica 2│  Read-only
    │ (Analytics)             │ (Backup) │
    └──────────┘             └──────────┘
```

---

## Cloud Provider Setup

### AWS RDS PostgreSQL

**Recommended Configuration:**

```terraform
resource "aws_db_instance" "quantum" {
  identifier = "quantum-postgres"

  # Engine
  engine               = "postgres"
  engine_version       = "15.4"
  instance_class       = "db.r6g.2xlarge"  # 8 vCPU, 64 GB RAM

  # Storage
  allocated_storage     = 1000  # GB
  storage_type         = "gp3"
  iops                 = 12000
  storage_throughput   = 500   # MB/s
  storage_encrypted    = true

  # Database
  db_name  = "quantum"
  username = "quantum"
  password = random_password.db_password.result
  port     = 5432

  # Networking
  db_subnet_group_name   = aws_db_subnet_group.quantum.name
  vpc_security_group_ids = [aws_security_group.db.id]
  publicly_accessible    = false

  # Backup
  backup_retention_period = 30  # days
  backup_window          = "03:00-04:00"
  maintenance_window     = "Mon:04:00-Mon:05:00"

  # High Availability
  multi_az = true

  # Performance Insights
  performance_insights_enabled = true
  performance_insights_retention_period = 7

  # Monitoring
  enabled_cloudwatch_logs_exports = ["postgresql", "upgrade"]
  monitoring_interval = 60
  monitoring_role_arn = aws_iam_role.rds_monitoring.arn

  # Parameters
  parameter_group_name = aws_db_parameter_group.quantum.name

  # Deletion protection
  deletion_protection = true

  tags = {
    Name        = "quantum-postgres"
    Environment = "production"
  }
}

resource "aws_db_parameter_group" "quantum" {
  name   = "quantum-postgres-params"
  family = "postgres15"

  parameter {
    name  = "shared_buffers"
    value = "16384"  # 16GB (25% of RAM)
  }

  parameter {
    name  = "effective_cache_size"
    value = "49152"  # 48GB (75% of RAM)
  }

  parameter {
    name  = "maintenance_work_mem"
    value = "2097152"  # 2GB
  }

  parameter {
    name  = "work_mem"
    value = "65536"  # 64MB
  }

  parameter {
    name  = "max_connections"
    value = "500"
  }

  parameter {
    name  = "random_page_cost"
    value = "1.1"  # For SSD
  }

  parameter {
    name  = "log_min_duration_statement"
    value = "1000"  # Log queries > 1s
  }
}
```

### GCP Cloud SQL PostgreSQL

```terraform
resource "google_sql_database_instance" "quantum" {
  name             = "quantum-postgres"
  database_version = "POSTGRES_15"
  region           = "us-central1"

  settings {
    tier              = "db-custom-8-32768"  # 8 vCPU, 32 GB RAM
    availability_type = "REGIONAL"  # High availability
    disk_type         = "PD_SSD"
    disk_size         = 1000  # GB
    disk_autoresize   = true

    backup_configuration {
      enabled                        = true
      start_time                     = "03:00"
      point_in_time_recovery_enabled = true
      transaction_log_retention_days = 7
    }

    ip_configuration {
      ipv4_enabled    = false
      private_network = google_compute_network.quantum.id
      require_ssl     = true
    }

    database_flags {
      name  = "shared_buffers"
      value = "8192000"  # 8GB
    }

    database_flags {
      name  = "max_connections"
      value = "500"
    }

    insights_config {
      query_insights_enabled  = true
      query_plans_per_minute = 5
    }
  }

  deletion_protection = true
}
```

### Azure Database for PostgreSQL

```terraform
resource "azurerm_postgresql_flexible_server" "quantum" {
  name                = "quantum-postgres"
  resource_group_name = azurerm_resource_group.quantum.name
  location            = azurerm_resource_group.quantum.location

  version             = "15"
  sku_name            = "GP_Standard_D8s_v3"  # 8 vCPU, 32 GB RAM
  storage_mb          = 1048576  # 1 TB

  backup_retention_days = 30
  geo_redundant_backup_enabled = true

  high_availability {
    mode = "ZoneRedundant"
  }

  administrator_login    = "quantum"
  administrator_password = random_password.db_password.result

  zone = "1"
}
```

---

## Database Configuration

### PostgreSQL Settings (postgresql.conf)

```ini
# Connection Settings
max_connections = 500
superuser_reserved_connections = 3

# Memory
shared_buffers = 16GB              # 25% of RAM
effective_cache_size = 48GB        # 75% of RAM
maintenance_work_mem = 2GB
work_mem = 64MB                    # Per operation
max_stack_depth = 7MB

# WAL
wal_buffers = 16MB
checkpoint_completion_target = 0.9
max_wal_size = 8GB
min_wal_size = 2GB
checkpoint_timeout = 15min

# Query Tuning
random_page_cost = 1.1             # For SSD
effective_io_concurrency = 200     # For SSD
default_statistics_target = 100

# Logging
log_destination = 'csvlog'
logging_collector = on
log_directory = 'log'
log_filename = 'postgresql-%Y-%m-%d_%H%M%S.log'
log_rotation_age = 1d
log_rotation_size = 1GB
log_min_duration_statement = 1000  # Log queries > 1s
log_checkpoints = on
log_connections = on
log_disconnections = on
log_lock_waits = on
log_temp_files = 0

# Monitoring
shared_preload_libraries = 'pg_stat_statements,timescaledb'
pg_stat_statements.track = all
track_io_timing = on
track_functions = all

# Autovacuum
autovacuum = on
autovacuum_max_workers = 4
autovacuum_naptime = 30s
autovacuum_vacuum_scale_factor = 0.1
autovacuum_analyze_scale_factor = 0.05

# TimescaleDB
timescaledb.max_background_workers = 8
```

---

## High Availability

### Multi-AZ Deployment (AWS)

```
Primary DB (us-east-1a)
    │
    ├─ Synchronous Replication ──> Standby DB (us-east-1b)
    │
    └─ Asynchronous Replication ──> Read Replica (us-east-1c)
```

**Automatic Failover:**
- RTO (Recovery Time Objective): < 2 minutes
- RPO (Recovery Point Objective): 0 (synchronous replication)

### Read Replicas for Analytics

```terraform
resource "aws_db_instance" "quantum_replica" {
  identifier             = "quantum-postgres-replica-analytics"
  replicate_source_db    = aws_db_instance.quantum.identifier
  instance_class         = "db.r6g.xlarge"
  publicly_accessible    = false
  auto_minor_version_upgrade = false

  tags = {
    Name = "quantum-analytics-replica"
    Purpose = "analytics-queries"
  }
}
```

**Usage in Application:**

```go
// Write operations go to primary
primaryCfg := db.DefaultConfig()
primaryCfg.Host = "quantum-primary.xxxxx.us-east-1.rds.amazonaws.com"
primaryClient, _ := db.NewClient(ctx, primaryCfg)

// Read-heavy analytics go to replica
replicaCfg := db.DefaultConfig()
replicaCfg.Host = "quantum-replica.xxxxx.us-east-1.rds.amazonaws.com"
replicaClient, _ := db.NewClient(ctx, replicaCfg)
```

---

## Backup & Recovery

### Automated Backups

**AWS RDS:**
- Daily snapshots (retained for 30 days)
- Continuous transaction log archiving (PITR)

**Manual Backup:**

```bash
# Create snapshot
aws rds create-db-snapshot \
  --db-instance-identifier quantum-postgres \
  --db-snapshot-identifier quantum-manual-$(date +%Y%m%d)

# List snapshots
aws rds describe-db-snapshots \
  --db-instance-identifier quantum-postgres
```

### Point-in-Time Recovery

```bash
# Restore to specific time
aws rds restore-db-instance-to-point-in-time \
  --source-db-instance-identifier quantum-postgres \
  --target-db-instance-identifier quantum-postgres-restored \
  --restore-time 2025-01-29T10:30:00Z
```

### Logical Backups (pg_dump)

```bash
#!/bin/bash
# backup-database.sh

BACKUP_DIR="/backups/postgres"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="quantum_${TIMESTAMP}.dump"

# Create backup
pg_dump -h quantum-primary.xxxxx.rds.amazonaws.com \
  -U quantum \
  -Fc \
  -f "${BACKUP_DIR}/${BACKUP_FILE}" \
  quantum

# Compress
gzip "${BACKUP_DIR}/${BACKUP_FILE}"

# Upload to S3
aws s3 cp "${BACKUP_DIR}/${BACKUP_FILE}.gz" \
  "s3://quantum-backups/postgres/${BACKUP_FILE}.gz"

# Cleanup old backups (keep last 7 days)
find "${BACKUP_DIR}" -name "quantum_*.dump.gz" -mtime +7 -delete
```

### Disaster Recovery Plan

**RTO: 15 minutes | RPO: 5 minutes**

1. **Multi-AZ Automatic Failover:** 1-2 minutes
2. **Cross-Region Replica:** Promote in 5-10 minutes
3. **Snapshot Restore:** 30-60 minutes

---

## Monitoring & Alerting

### CloudWatch Metrics (AWS)

**Key Metrics to Monitor:**

```yaml
# CloudWatch Alarms
- CPUUtilization > 80% for 5 minutes
- FreeableMemory < 2GB for 5 minutes
- DatabaseConnections > 450 (90% of max)
- ReadLatency > 100ms (P95)
- WriteLatency > 100ms (P95)
- DiskQueueDepth > 10
- FreeStorageSpace < 100GB
```

**Terraform Example:**

```terraform
resource "aws_cloudwatch_metric_alarm" "db_cpu" {
  alarm_name          = "quantum-db-high-cpu"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = "2"
  metric_name         = "CPUUtilization"
  namespace           = "AWS/RDS"
  period              = "300"
  statistic           = "Average"
  threshold           = "80"
  alarm_description   = "Database CPU utilization is too high"

  dimensions = {
    DBInstanceIdentifier = aws_db_instance.quantum.id
  }

  alarm_actions = [aws_sns_topic.alerts.arn]
}
```

### Application-Level Monitoring

```go
// Export Prometheus metrics
func (c *Client) ExportMetrics() {
    stats := c.Stats()

    // Connection pool metrics
    prometheus.NewGauge(prometheus.GaugeOpts{
        Name: "db_connections_total",
        Help: "Total database connections",
    }).Set(float64(stats.TotalConns()))

    prometheus.NewGauge(prometheus.GaugeOpts{
        Name: "db_connections_idle",
        Help: "Idle database connections",
    }).Set(float64(stats.IdleConns()))

    // Query metrics
    prometheus.NewHistogram(prometheus.HistogramOpts{
        Name: "db_query_duration_seconds",
        Help: "Database query duration",
    }).Observe(stats.AcquireDuration().Seconds())
}
```

### pg_stat_statements

```sql
-- Top 10 slowest queries
SELECT
    query,
    calls,
    total_exec_time,
    mean_exec_time,
    max_exec_time
FROM pg_stat_statements
ORDER BY mean_exec_time DESC
LIMIT 10;

-- Most frequently executed queries
SELECT
    query,
    calls,
    total_exec_time / calls AS avg_time
FROM pg_stat_statements
ORDER BY calls DESC
LIMIT 10;
```

---

## Performance Tuning

### Index Optimization

```sql
-- Find missing indexes
SELECT
    schemaname,
    tablename,
    attname,
    n_distinct,
    correlation
FROM pg_stats
WHERE schemaname = 'public'
    AND n_distinct > 100
    AND correlation < 0.1
ORDER BY n_distinct DESC;

-- Find unused indexes
SELECT
    schemaname,
    tablename,
    indexname,
    idx_scan,
    pg_size_pretty(pg_relation_size(indexrelid)) AS size
FROM pg_stat_user_indexes
WHERE idx_scan = 0
    AND indexrelname NOT LIKE '%pkey'
ORDER BY pg_relation_size(indexrelid) DESC;
```

### Connection Pooling (PgBouncer)

**Deploy PgBouncer for connection pooling:**

```ini
# pgbouncer.ini
[databases]
quantum = host=quantum-primary.xxxxx.rds.amazonaws.com port=5432 dbname=quantum

[pgbouncer]
listen_addr = 0.0.0.0
listen_port = 6432
auth_type = md5
auth_file = /etc/pgbouncer/userlist.txt

# Connection pooling
pool_mode = transaction
max_client_conn = 10000
default_pool_size = 25
reserve_pool_size = 5
reserve_pool_timeout = 3

# Logging
log_connections = 1
log_disconnections = 1
log_pooler_errors = 1
```

**Application Configuration:**

```go
cfg := db.DefaultConfig()
cfg.Host = "pgbouncer.internal"  // PgBouncer endpoint
cfg.Port = 6432
cfg.MaxConns = 100  // Per application instance
```

---

## Security

### Network Security

```terraform
# Security group for RDS
resource "aws_security_group" "db" {
  name        = "quantum-db-sg"
  description = "Security group for Quantum database"
  vpc_id      = aws_vpc.quantum.id

  # Allow PostgreSQL from application subnets only
  ingress {
    from_port   = 5432
    to_port     = 5432
    protocol    = "tcp"
    cidr_blocks = [
      "10.0.1.0/24",  # App subnet 1
      "10.0.2.0/24",  # App subnet 2
    ]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}
```

### Encryption

**At Rest:**
- Enable storage encryption (AES-256)
- KMS key for encryption

**In Transit:**
- Enforce SSL/TLS connections
- Certificate verification

```go
cfg := db.DefaultConfig()
cfg.SSLMode = "require"  // or "verify-full"
```

### IAM Authentication (AWS)

```go
import "github.com/aws/aws-sdk-go/service/rds/rdsutils"

// Generate auth token
authToken, err := rdsutils.BuildAuthToken(
    "quantum-primary.xxxxx.us-east-1.rds.amazonaws.com:5432",
    "us-east-1",
    "quantum",
    awsCreds,
)

cfg := db.DefaultConfig()
cfg.Password = authToken
```

---

## Cost Optimization

### Rightsizing

**Monitor and adjust instance size based on metrics:**

```bash
# Check CPU/Memory utilization
aws cloudwatch get-metric-statistics \
  --namespace AWS/RDS \
  --metric-name CPUUtilization \
  --dimensions Name=DBInstanceIdentifier,Value=quantum-postgres \
  --start-time 2025-01-20T00:00:00Z \
  --end-time 2025-01-29T00:00:00Z \
  --period 86400 \
  --statistics Average
```

### Storage Optimization

```sql
-- Find bloated tables
SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename) - pg_relation_size(schemaname||'.'||tablename)) AS external_size
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;

-- Vacuum to reclaim space
VACUUM FULL ANALYZE;
```

### Compression (TimescaleDB)

```sql
-- Enable compression on hypertable
ALTER TABLE job_metrics SET (
    timescaledb.compress,
    timescaledb.compress_segmentby = 'job_id, metric_name'
);

-- Compress chunks older than 7 days
SELECT add_compression_policy('job_metrics', INTERVAL '7 days');

-- Check compression ratio
SELECT
    pg_size_pretty(before_compression_total_bytes) AS before,
    pg_size_pretty(after_compression_total_bytes) AS after,
    round(100 - (100.0 * after_compression_total_bytes / before_compression_total_bytes), 2) AS compression_ratio
FROM chunk_compression_stats('job_metrics');
```

---

## Checklist: Production Deployment

- [ ] Database instance provisioned (16 vCPU, 64 GB RAM minimum)
- [ ] Multi-AZ enabled for high availability
- [ ] Automated backups configured (30-day retention)
- [ ] Point-in-time recovery enabled
- [ ] Read replicas deployed for analytics
- [ ] Storage encrypted with KMS
- [ ] SSL/TLS enforced for connections
- [ ] Security groups configured (private subnets only)
- [ ] Parameter group optimized for workload
- [ ] CloudWatch alarms configured
- [ ] Performance Insights enabled
- [ ] pg_stat_statements enabled
- [ ] TimescaleDB extension installed
- [ ] Connection pooling (PgBouncer) deployed
- [ ] Monitoring dashboard created
- [ ] Backup restore tested
- [ ] Disaster recovery plan documented
- [ ] Cost optimization reviewed

---

## Support

For production deployment support:
- Email: ops@quantumhpc.io
- Slack: #quantum-ops
- On-call: PagerDuty
