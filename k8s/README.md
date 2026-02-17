# QuantumHPC Kubernetes Manifests

This directory contains production-ready Kubernetes manifests for the QuantumHPC control plane.

## Overview

The control plane runs on a dedicated GKE cluster and orchestrates job execution across three clouds:
- CoreWeave (GPU-optimized)
- Oracle Cloud (cost-optimized)
- GCP Autopilot (balance)

## Architecture

```
┌─────────────────────────────────────┐
│     QuantumHPC Control Plane        │
├─────────────────────────────────────┤
│                                     │
│  API Server (3-10 replicas)        │
│  └─ Handles job submissions         │
│  └─ Exposes REST API                │
│                                     │
│  Controller (2 replicas)            │
│  └─ Routes jobs to clouds           │
│  └─ Leader election                 │
│                                     │
│  Status Sync (2-5 replicas)         │
│  └─ Syncs job status                │
│  └─ Updates every 10s               │
│                                     │
└─────────────────────────────────────┘
```

## Files

### Core Services

- **namespace.yaml** - Creates the `quantumhpc` namespace
- **configmap.yaml** - Configuration including cloud routing weights
- **secrets.yaml** - Template for database credentials (DO NOT commit actual secrets)
- **serviceaccounts.yaml** - Service accounts with Workload Identity

### Service Deployments

- **api-server.yaml** - HTTP API server
  - 3 replicas (autoscales to 10)
  - LoadBalancer service on port 80
  - Cloud SQL Proxy sidecar
  - Health/readiness probes

- **orchestration-controller.yaml** - Job routing controller
  - 2 replicas (leader election)
  - Accesses kubeconfigs for all clouds
  - Cloud SQL Proxy sidecar
  - PodDisruptionBudget

- **status-sync.yaml** - Status synchronization
  - 2 replicas (autoscales to 5)
  - Watches remote clusters
  - Cloud SQL Proxy sidecar
  - PodDisruptionBudget

### Monitoring

- **monitoring/prometheus.yaml** - Prometheus server
  - Scrapes all control plane services
  - 30-day retention
  - 100 GB persistent storage

- **monitoring/grafana.yaml** - Grafana dashboards
  - Pre-configured Prometheus datasource
  - LoadBalancer service
  - 10 GB persistent storage

- **monitoring/dashboards/** - Pre-built dashboards
  - Control plane metrics
  - Job statistics
  - Cloud routing decisions

## Deployment Order

Deploy in this order:

```bash
# 1. Namespace
kubectl apply -f namespace.yaml

# 2. Configuration
kubectl apply -f configmap.yaml
kubectl apply -f serviceaccounts.yaml

# 3. Secrets (create manually or via script)
kubectl create secret generic quantum-db-credentials \
    --from-literal=password="$DB_PASSWORD"

# 4. Services
kubectl apply -f api-server.yaml
kubectl apply -f orchestration-controller.yaml
kubectl apply -f status-sync.yaml

# 5. Monitoring
kubectl apply -f monitoring/
```

Or deploy everything at once:

```bash
kubectl apply -f .
```

## Configuration

### Before Deployment

Update these placeholders in the manifests:

1. **PROJECT_ID** - Your GCP project ID
   ```bash
   sed -i "s/PROJECT_ID/$GCP_PROJECT_ID/g" *.yaml
   ```

2. **REGION** - Your GCP region
   ```bash
   sed -i "s/REGION/$GCP_REGION/g" *.yaml
   ```

3. **REDIS_HOST** - Redis instance IP
   ```bash
   REDIS_HOST=$(terraform output -raw redis_host)
   sed -i "s/REDIS_HOST/$REDIS_HOST/g" configmap.yaml
   ```

4. **INSTANCE_NAME** - Cloud SQL connection name
   ```bash
   DB_INSTANCE=$(terraform output -raw database_connection_name)
   sed -i "s/PROJECT_ID:REGION:INSTANCE_NAME/$DB_INSTANCE/g" *.yaml
   ```

### ConfigMap Settings

Edit `configmap.yaml` to adjust:

- **Cloud routing weights** - Percentage of jobs to each cloud
  ```yaml
  coreweave_weight: "40"  # 40% to CoreWeave
  oracle_weight: "30"     # 30% to Oracle
  gcp_weight: "30"        # 30% to GCP
  ```

- **Job settings**
  ```yaml
  max_job_retry_attempts: "3"
  job_timeout_minutes: "1440"  # 24 hours
  status_sync_interval_seconds: "10"
  ```

- **Feature flags**
  ```yaml
  enable_coreweave: "true"
  enable_oracle: "true"
  enable_gcp: "true"
  spot_preference: "true"
  cost_optimization_enabled: "true"
  ```

## Secrets Management

### Database Credentials

**Never commit actual secrets to git!**

Create the database secret:

```bash
# Get password from Secret Manager
DB_PASSWORD=$(gcloud secrets versions access latest \
    --secret="quantum-db-password")

# Create Kubernetes secret
kubectl create secret generic quantum-db-credentials \
    --from-literal=password="$DB_PASSWORD"
```

### Cloud Kubeconfigs

Kubeconfigs are stored in GCP Secret Manager and accessed at runtime:

```bash
# Upload to Secret Manager
gcloud secrets versions add coreweave-kubeconfig \
    --data-file="$HOME/.kube/coreweave-config"

gcloud secrets versions add oracle-kubeconfig \
    --data-file="$HOME/.kube/oracle-config"

gcloud secrets versions add gke-autopilot-kubeconfig \
    --data-file="$HOME/.kube/gcp-autopilot-config"
```

The controller and status-sync pods fetch these automatically using Workload Identity.

## Verification

### Check Pod Status

```bash
kubectl get pods
```

Expected output:
```
NAME                                   READY   STATUS    RESTARTS   AGE
quantum-api-xxx                        2/2     Running   0          5m
quantum-controller-xxx                 2/2     Running   0          5m
quantum-status-sync-xxx                2/2     Running   0          5m
```

### Check Services

```bash
kubectl get svc
```

Expected output:
```
NAME                  TYPE           CLUSTER-IP     EXTERNAL-IP    PORT(S)
quantum-api           LoadBalancer   10.x.x.x       x.x.x.x        80:xxxxx/TCP
quantum-controller    ClusterIP      10.x.x.x       <none>         8081/TCP
quantum-status-sync   ClusterIP      10.x.x.x       <none>         8082/TCP
```

### Test Health Endpoints

```bash
API_IP=$(kubectl get svc quantum-api -o jsonpath='{.status.loadBalancer.ingress[0].ip}')

# Health check
curl http://$API_IP/health

# Ready check
curl http://$API_IP/ready
```

### View Logs

```bash
# API Server
kubectl logs -f deployment/quantum-api -c api

# Controller
kubectl logs -f deployment/quantum-controller -c controller

# Status Sync
kubectl logs -f deployment/quantum-status-sync -c status-sync

# Cloud SQL Proxy (any service)
kubectl logs -f deployment/quantum-api -c cloud-sql-proxy
```

## Monitoring

### Access Grafana

```bash
GRAFANA_IP=$(kubectl get svc grafana -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo "Grafana: http://$GRAFANA_IP"

# Get password
GRAFANA_PASSWORD=$(kubectl get secret grafana-credentials \
    -o jsonpath='{.data.admin-password}' | base64 -d)
echo "Username: admin"
echo "Password: $GRAFANA_PASSWORD"
```

### Key Metrics

- **quantum_jobs_submitted_total** - Total jobs submitted by cloud
- **quantum_jobs_running** - Currently running jobs
- **quantum_jobs_completed_total** - Completed jobs (success/failure)
- **http_requests_total** - API requests
- **http_request_duration_seconds** - API latency
- **quantum_controller_queue_depth** - Controller queue size
- **quantum_status_sync_lag_seconds** - Status sync delay

## Scaling

### Manual Scaling

```bash
# Scale API server
kubectl scale deployment quantum-api --replicas=5

# Scale status sync
kubectl scale deployment quantum-status-sync --replicas=3
```

### Autoscaling

HPA is pre-configured:

```bash
# View HPA status
kubectl get hpa

# Expected output:
# NAME                  REFERENCE                        TARGETS   MINPODS   MAXPODS
# quantum-api           Deployment/quantum-api           45%/70%   3         10
# quantum-status-sync   Deployment/quantum-status-sync   30%/70%   2         5
```

### Vertical Scaling

To increase resources per pod, edit the deployment:

```yaml
resources:
  requests:
    cpu: "2"      # Increase CPU
    memory: "4Gi" # Increase memory
  limits:
    cpu: "4"
    memory: "8Gi"
```

## Troubleshooting

### Pods stuck in Pending

```bash
# Check events
kubectl describe pod <pod-name>

# Common issues:
# - Insufficient resources: Scale up cluster
# - PVC not bound: Check PVC status
# - Image pull errors: Check image name and credentials
```

### Database connection errors

```bash
# Check Cloud SQL Proxy logs
kubectl logs deployment/quantum-api -c cloud-sql-proxy

# Verify credentials
kubectl get secret quantum-db-credentials -o yaml

# Test connection
kubectl run -it --rm psql --image=postgres:15 --restart=Never -- \
    psql -h <PRIVATE_IP> -U quantum -d quantum
```

### API not accessible

```bash
# Check service
kubectl get svc quantum-api

# Check endpoints
kubectl get endpoints quantum-api

# Check pod logs
kubectl logs -f deployment/quantum-api -c api

# Check load balancer
kubectl describe svc quantum-api
```

### High memory usage

```bash
# Check memory usage
kubectl top pods

# View metrics
kubectl describe pod <pod-name>

# Increase limits if needed
kubectl edit deployment <deployment-name>
```

## Maintenance

### Rolling Updates

```bash
# Update image
kubectl set image deployment/quantum-api \
    api=gcr.io/PROJECT/quantum-api:new-tag

# Watch rollout
kubectl rollout status deployment/quantum-api

# Rollback if needed
kubectl rollout undo deployment/quantum-api
```

### Backup Configuration

```bash
# Export all resources
kubectl get all -o yaml > backup-$(date +%Y%m%d).yaml

# Export specific resource
kubectl get deployment quantum-api -o yaml > api-backup.yaml
```

### Database Migrations

```bash
# Run migration job
kubectl run migration --image=gcr.io/PROJECT/quantum-api:latest \
    --restart=Never \
    --command -- /quantum-api migrate

# Watch logs
kubectl logs -f migration
```

## Best Practices

1. **Always use version tags** - Never use `:latest` in production
2. **Set resource limits** - Prevent one pod from consuming all resources
3. **Use readiness probes** - Prevent traffic to unhealthy pods
4. **Monitor metrics** - Set up alerts for critical issues
5. **Regular backups** - Export configurations regularly
6. **Test updates** - Always test in dev before production

## Security

- All pods run as non-root user
- Workload Identity for GCP access (no static credentials)
- Secrets stored in Secret Manager
- Private Cloud SQL connection
- Network policies ready (add as needed)

## Support

For issues:
1. Check pod logs: `kubectl logs -f deployment/<name>`
2. Check events: `kubectl get events --sort-by='.lastTimestamp'`
3. Review [TROUBLESHOOTING.md](../TROUBLESHOOTING.md)
4. Open GitHub issue with logs and configuration
