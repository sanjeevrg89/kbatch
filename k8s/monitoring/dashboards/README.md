# QuantumHPC Grafana Dashboards

This directory contains pre-built Grafana dashboards for monitoring the QuantumHPC control plane.

## Dashboards

### 1. Control Plane Dashboard
**File:** `control-plane-dashboard.json`

**Panels:**
- API Request Rate - HTTP requests per second to the API server
- API Response Time (p95) - 95th percentile response times
- Jobs Submitted (rate) - Job submission rate by cloud provider
- Job Success Rate - Percentage of successfully completed jobs
- Cloud Distribution - Pie chart showing job distribution across clouds
- Active Jobs by Cloud - Time series of running jobs per cloud
- Controller Queue Depth - Number of jobs waiting to be processed
- Status Sync Lag - Delay in syncing job status from remote clusters
- Database Connections - Active and idle database connections
- Redis Cache Hit Rate - Percentage of cache hits vs misses
- Pod CPU Usage - CPU utilization of control plane pods
- Pod Memory Usage - Memory consumption of control plane pods

## Key Metrics

### API Server Metrics
- `http_requests_total` - Total HTTP requests
- `http_request_duration_seconds` - Request latency histogram

### Job Metrics
- `quantum_jobs_submitted_total` - Total jobs submitted
- `quantum_jobs_running` - Currently running jobs
- `quantum_jobs_completed_total` - Completed jobs (success/failure)
- `quantum_jobs_pending` - Jobs waiting to be scheduled

### Controller Metrics
- `quantum_controller_queue_depth` - Number of jobs in processing queue
- `quantum_controller_errors_total` - Controller errors

### Status Sync Metrics
- `quantum_status_sync_lag_seconds` - Time since last status update
- `quantum_status_sync_errors_total` - Sync errors by cloud

### Infrastructure Metrics
- `quantum_db_connections_active` - Active database connections
- `quantum_db_connections_idle` - Idle database connections
- `quantum_redis_cache_hits` - Redis cache hits
- `quantum_redis_cache_misses` - Redis cache misses

## Alerts

Recommended alert rules (configure in Prometheus):

```yaml
# High error rate
- alert: HighAPIErrorRate
  expr: rate(http_requests_total{status=~"5.."}[5m]) > 0.05
  for: 5m
  annotations:
    summary: "High API error rate ({{ $value }})"

# Low job success rate
- alert: LowJobSuccessRate
  expr: rate(quantum_jobs_completed_total{status="succeeded"}[5m]) / rate(quantum_jobs_completed_total[5m]) < 0.95
  for: 10m
  annotations:
    summary: "Job success rate below 95% ({{ $value }})"

# High status sync lag
- alert: HighStatusSyncLag
  expr: quantum_status_sync_lag_seconds > 60
  for: 5m
  annotations:
    summary: "Status sync lag over 60 seconds for {{ $labels.cloud }}"

# Database connection exhaustion
- alert: DatabaseConnectionsHigh
  expr: quantum_db_connections_active / quantum_db_connections_max > 0.8
  for: 5m
  annotations:
    summary: "Database connections at {{ $value | humanizePercentage }}"
```

## Usage

Dashboards are automatically loaded into Grafana via the ConfigMap provisioning in `grafana.yaml`.

To manually import:
1. Open Grafana UI
2. Click "+" → "Import"
3. Upload the JSON file
4. Select "Prometheus" as the data source
5. Click "Import"

## Customization

Edit the JSON files to customize dashboards. Key sections:

- `panels` - Individual visualizations
- `targets.expr` - PromQL queries
- `gridPos` - Panel positioning (x, y, width, height)
- `refresh` - Auto-refresh interval

## Best Practices

1. **Set appropriate time ranges** - Default is last 1 hour
2. **Use variables** - Add template variables for filtering
3. **Configure alerts** - Set up Prometheus alerting rules
4. **Export regularly** - Keep dashboard JSON in version control
5. **Test queries** - Validate PromQL in Prometheus UI first
