# Quantum HPC Monitoring Stack

## Overview

Complete production-grade monitoring and observability stack for Quantum HPC platform.

**Stack Components:**
- **Prometheus** - Metrics collection and storage
- **Grafana** - Visualization and dashboards
- **Jaeger** - Distributed tracing
- **Elasticsearch** - Log aggregation
- **Fluent Bit** - Log shipping
- **Alertmanager** - Alert routing and deduplication

---

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    Quantum HPC API                      │
│  - Prometheus metrics (/metrics)                        │
│  - OpenTelemetry traces                                 │
│  - Structured JSON logs                                 │
└─────────────────────────────────────────────────────────┘
                          │
                          ├─────────────┬──────────────┐
                          ↓             ↓              ↓
                    ┌──────────┐  ┌──────────┐  ┌──────────┐
                    │Prometheus│  │  Jaeger  │  │Fluent Bit│
                    │(metrics) │  │ (traces) │  │  (logs)  │
                    └──────────┘  └──────────┘  └──────────┘
                          │             │              │
                          ↓             ↓              ↓
                    ┌──────────────────────────────────────┐
                    │           Grafana                    │
                    │  - 7 Production Dashboards           │
                    │  - Unified view of all signals       │
                    └──────────────────────────────────────┘
                          │
                          ↓
                    ┌──────────────────────────────────────┐
                    │       Alertmanager                   │
                    │  - PagerDuty integration             │
                    │  - Slack notifications               │
                    └──────────────────────────────────────┘
```

---

## Quick Start

### Prerequisites

```bash
# Create monitoring namespace
kubectl create namespace monitoring

# Label namespace for monitoring
kubectl label namespace monitoring monitoring=enabled
```

### Deploy Stack

```bash
# 1. Deploy Prometheus + Alertmanager
kubectl apply -f manifests/prometheus-stack.yaml

# 2. Deploy Grafana
kubectl apply -f manifests/grafana-deployment.yaml

# 3. Deploy Jaeger
kubectl apply -f manifests/jaeger-deployment.yaml

# 4. Deploy Elasticsearch
kubectl apply -f manifests/elasticsearch-deployment.yaml

# 5. Deploy Fluent Bit
kubectl apply -f logging/fluent-bit-config.yaml

# 6. Import dashboards
kubectl create configmap grafana-dashboards \
  --from-file=dashboards/ \
  -n monitoring

# 7. Apply alert rules
kubectl apply -f alerts/prometheus-alerts.yaml
```

### Verify Deployment

```bash
# Check all pods are running
kubectl get pods -n monitoring

# Access Grafana
kubectl port-forward -n monitoring svc/grafana 3000:80
# Open http://localhost:3000 (admin/ChangeMe123!)

# Access Prometheus
kubectl port-forward -n monitoring svc/prometheus 9090:9090
# Open http://localhost:9090

# Access Jaeger
kubectl port-forward -n monitoring svc/jaeger-query 16686:16686
# Open http://localhost:16686
```

---

## Dashboards

### 1. Platform Overview
- **Purpose:** High-level platform health
- **Key Metrics:**
  - Total jobs (today, week, month)
  - Job success rate (target: 99.95%)
  - Platform uptime (target: 99.99%)
  - Cost savings
- **Alerts:** Critical system failures

### 2. Job Analytics
- **Purpose:** Job performance and failures
- **Key Metrics:**
  - Job submissions over time
  - Completion rate by framework
  - Job duration distribution
  - Failure reasons
- **Alerts:** High failure rate

### 3. Cloud Provider Comparison
- **Purpose:** Multi-cloud routing efficiency
- **Key Metrics:**
  - Real-time GPU pricing
  - Availability by cloud
  - Routing decisions
  - Spot interruptions
- **Alerts:** Cloud provider outages

### 4. API Performance
- **Purpose:** API health and latency
- **Key Metrics:**
  - Requests per second
  - Latency percentiles (p50, p95, p99)
  - Error rate
  - Rate limit hits
- **Alerts:** High latency, high error rate

### 5. Database Performance
- **Purpose:** Database health
- **Key Metrics:**
  - Connection pool utilization
  - Query latency
  - Slow queries
  - Replication lag
- **Alerts:** Connection pool exhausted, slow queries

### 6. Cost Analytics
- **Purpose:** Cost tracking and optimization
- **Key Metrics:**
  - Daily/weekly/monthly cost
  - Savings vs on-demand
  - Cost by cloud, user, framework
  - Most expensive jobs
- **Alerts:** Cost anomalies

### 7. SLA Tracking
- **Purpose:** SLA compliance monitoring
- **Key Metrics:**
  - Uptime (99.99% target)
  - Job success rate (99.95% target)
  - API availability (99.99% target)
  - MTTR (Mean Time to Recovery)
- **Alerts:** SLA violations

---

## Metrics

### Job Metrics
- `quantum_job_submissions_total` - Total job submissions
- `quantum_job_duration_seconds` - Job execution duration
- `quantum_job_queue_time_seconds` - Time in queue
- `quantum_jobs_by_state` - Jobs by state
- `quantum_job_failures_total` - Job failures

### API Metrics
- `quantum_api_requests_total` - Total API requests
- `quantum_api_latency_seconds` - API latency
- `quantum_api_errors_total` - API errors
- `quantum_api_rate_limit_hits_total` - Rate limit hits

### Cloud Metrics
- `quantum_cloud_queries_total` - Cloud provider queries
- `quantum_cloud_price_per_gpu_hour` - GPU pricing
- `quantum_cloud_gpu_availability` - GPU availability
- `quantum_routing_decision_seconds` - Routing decision time

### Database Metrics
- `quantum_db_connection_pool` - Connection pool stats
- `quantum_db_query_duration_seconds` - Query duration
- `quantum_db_queries_total` - Total queries
- `quantum_db_replication_lag_seconds` - Replication lag

### Cost Metrics
- `quantum_cost_savings_total_usd` - Total savings
- `quantum_job_cost_usd` - Cost per job
- `quantum_hourly_cost_usd` - Hourly cost
- `quantum_cost_by_user_usd` - Cost by user

---

## Alerts

### Critical Alerts (Page On-Call)
- **HighAPIErrorRate** - Error rate > 5%
- **PlatformDown** - API not responding
- **DatabaseConnectionPoolExhausted** - DB connections exhausted
- **CloudProviderDown** - Cloud provider errors
- **SLAViolation** - SLA targets not met

### Warning Alerts (Slack Notification)
- **SlowAPIResponse** - p99 latency > 1s
- **HighJobFailureRate** - Job failure rate > 1%
- **SlowDatabaseQueries** - Query p99 > 500ms
- **HighQueueDepth** - Queue depth > 100 jobs

### Info Alerts (Log Only)
- **LowGPUUtilization** - GPU utilization < 30%
- **HighPreemptionRate** - Frequent preemptions

---

## Performance Targets

### API Performance
- P50 Latency: < 50ms
- P95 Latency: < 200ms
- P99 Latency: < 500ms
- Error Rate: < 0.1%
- Throughput: > 1,000 req/s

### Job Performance
- Queue Time: < 5 minutes (p95)
- Success Rate: > 99.95%
- Scheduling Latency: < 30s (p95)

### Database Performance
- Query Latency: < 100ms (p99)
- Connection Pool: < 80% utilization
- Replication Lag: < 5s

### System Performance
- CPU Utilization: < 70% sustained
- Memory Utilization: < 80%
- Disk Utilization: < 80%

---

## Load Testing

Run comprehensive load tests to validate monitoring:

```bash
# Set API endpoint
export API_ENDPOINT=http://quantum-api.quantum.svc.cluster.local:8080

# Run load tests
./load-test.sh

# Results will show:
# - API latency under load
# - Error rate under stress
# - Database performance
# - Cloud routing performance
# - Metrics collection accuracy
```

**Expected Results:**
- All tests pass without errors
- Metrics collected accurately
- Dashboards update in real-time
- Alerts trigger appropriately
- Traces visible in Jaeger
- Logs ingested in Elasticsearch

---

## Troubleshooting

### Metrics Not Appearing

```bash
# Check Prometheus targets
kubectl port-forward -n monitoring svc/prometheus 9090:9090
# Visit http://localhost:9090/targets

# Check if quantum-api is exposing metrics
kubectl port-forward -n quantum svc/quantum-api 8080:8080
curl http://localhost:8080/metrics

# Check Prometheus logs
kubectl logs -n monitoring prometheus-0 --tail=100
```

### Dashboards Not Loading

```bash
# Check Grafana pod
kubectl get pods -n monitoring -l app=grafana

# Check Grafana logs
kubectl logs -n monitoring -l app=grafana --tail=100

# Verify datasource configuration
kubectl exec -n monitoring <grafana-pod> -- \
  cat /etc/grafana/provisioning/datasources/datasources.yaml

# Reimport dashboards
kubectl create configmap grafana-dashboards \
  --from-file=dashboards/ \
  -n monitoring \
  --dry-run=client -o yaml | kubectl apply -f -
```

### Traces Not Appearing

```bash
# Check Jaeger pods
kubectl get pods -n monitoring -l app=jaeger

# Check Jaeger logs
kubectl logs -n monitoring -l app=jaeger --tail=100

# Verify quantum-api is configured for tracing
kubectl get deployment quantum-api -n quantum -o yaml | grep JAEGER

# Test trace endpoint
kubectl port-forward -n monitoring svc/jaeger-collector 14268:14268
curl http://localhost:14268/api/traces
```

### Logs Not Appearing

```bash
# Check Fluent Bit pods
kubectl get pods -n monitoring -l app=fluent-bit

# Check Fluent Bit logs
kubectl logs -n monitoring -l app=fluent-bit --tail=100

# Check Elasticsearch
kubectl exec -n monitoring elasticsearch-0 -- \
  curl "localhost:9200/_cat/indices?v"

# Query logs manually
kubectl exec -n monitoring elasticsearch-0 -- \
  curl "localhost:9200/quantum-logs-*/_search?size=10&sort=@timestamp:desc"
```

---

## Maintenance

### Regular Tasks

**Daily:**
- Review critical alerts
- Check dashboard health
- Verify backups completed

**Weekly:**
- Review capacity trends
- Update alert thresholds
- Test disaster recovery procedures

**Monthly:**
- Update monitoring stack versions
- Review and optimize dashboards
- Conduct load testing
- Review SLA compliance

### Backup Procedures

```bash
# Backup Prometheus data
kubectl exec -n monitoring prometheus-0 -- \
  tar czf /tmp/prometheus-backup.tar.gz /prometheus

# Backup Grafana
kubectl exec -n monitoring <grafana-pod> -- \
  tar czf /tmp/grafana-backup.tar.gz /var/lib/grafana

# Backup Elasticsearch
kubectl exec -n monitoring elasticsearch-0 -- \
  curl -X POST "localhost:9200/_snapshot/backup/snapshot_$(date +%Y%m%d)"
```

---

## Support

**Documentation:**
- Operations Runbook: `OPERATIONS-RUNBOOK.md`
- Alert Definitions: `alerts/prometheus-alerts.yaml`
- Dashboard Sources: `dashboards/*.json`

**Contact:**
- Slack: #quantum-monitoring
- Email: sre@quantumhpc.io
- PagerDuty: https://quantumhpc.pagerduty.com

---

## License

Copyright 2025 Quantum HPC. All rights reserved.
