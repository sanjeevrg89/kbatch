# QuantumHPC Control Plane Deployment Checklist

Use this checklist to ensure a successful control plane deployment.

## Pre-Deployment Checklist

### 1. Prerequisites
- [ ] GCP account with billing enabled
- [ ] gcloud CLI installed and authenticated
- [ ] Terraform 1.6.0+ installed
- [ ] kubectl installed
- [ ] Docker installed
- [ ] Git repository access

### 2. GCP Setup
- [ ] Created GCP project
- [ ] Enabled required APIs:
  - [ ] container.googleapis.com
  - [ ] sqladmin.googleapis.com
  - [ ] redis.googleapis.com
  - [ ] secretmanager.googleapis.com
  - [ ] compute.googleapis.com
  - [ ] servicenetworking.googleapis.com
- [ ] Created GCS bucket for Terraform state
- [ ] Set environment variables:
  ```bash
  export GCP_PROJECT_ID="your-project-id"
  export GCP_REGION="us-central1"
  ```

### 3. Cloud Credentials
- [ ] Obtained CoreWeave kubeconfig
- [ ] Obtained Oracle Cloud kubeconfig
- [ ] Obtained GCP Autopilot kubeconfig
- [ ] Saved kubeconfigs to:
  - [ ] `~/.kube/coreweave-config`
  - [ ] `~/.kube/oracle-config`
  - [ ] `~/.kube/gcp-autopilot-config`

### 4. Configuration Review
- [ ] Reviewed `infrastructure/control-plane-gke/terraform.tfvars.example`
- [ ] Created `terraform.tfvars` with your settings
- [ ] Reviewed resource sizing (consider dev vs prod)
- [ ] Reviewed cost estimates (~$810/month prod, ~$300/month dev)

## Deployment Checklist

### Method 1: Automated Deployment

- [ ] Ran automated deployment:
  ```bash
  ./scripts/deploy-control-plane.sh
  ```
- [ ] Deployment completed without errors
- [ ] Saved deployment summary output

### Method 2: Manual Deployment

#### Step 1: Infrastructure
- [ ] Navigated to `infrastructure/control-plane-gke/`
- [ ] Ran `terraform init`
- [ ] Ran `terraform plan` and reviewed
- [ ] Ran `terraform apply`
- [ ] Saved outputs: `terraform output -json > outputs.json`

#### Step 2: Kubernetes Setup
- [ ] Configured kubectl:
  ```bash
  gcloud container clusters get-credentials quantumhpc-control \
      --region us-central1 --project $GCP_PROJECT_ID
  ```
- [ ] Verified connection: `kubectl cluster-info`

#### Step 3: Secrets
- [ ] Retrieved database password from Secret Manager
- [ ] Created Kubernetes secret for database credentials
- [ ] Uploaded cloud kubeconfigs to Secret Manager:
  ```bash
  ./scripts/upload-kubeconfigs.sh
  ```

#### Step 4: Update Manifests
- [ ] Replaced PROJECT_ID in all manifests
- [ ] Replaced REGION in all manifests
- [ ] Updated REDIS_HOST in configmap.yaml
- [ ] Updated DB_INSTANCE connection name

#### Step 5: Build Images
- [ ] Configured Docker for GCR:
  ```bash
  gcloud auth configure-docker gcr.io
  ```
- [ ] Built API image
- [ ] Built controller image
- [ ] Built status-sync image
- [ ] Pushed all images to GCR

#### Step 6: Deploy to Kubernetes
- [ ] Applied namespace.yaml
- [ ] Applied configmap.yaml
- [ ] Applied serviceaccounts.yaml
- [ ] Applied api-server.yaml
- [ ] Applied orchestration-controller.yaml
- [ ] Applied status-sync.yaml
- [ ] Waited for rollouts to complete

#### Step 7: Monitoring
- [ ] Deployed Prometheus
- [ ] Deployed Grafana
- [ ] Verified monitoring pods are running

## Post-Deployment Verification

### 1. Pod Health
- [ ] All pods are in "Running" state:
  ```bash
  kubectl get pods
  ```
- [ ] Expected pods:
  - [ ] quantum-api (3 replicas, 2/2 ready)
  - [ ] quantum-controller (2 replicas, 2/2 ready)
  - [ ] quantum-status-sync (2 replicas, 2/2 ready)
  - [ ] prometheus (1 replica, 1/1 ready)
  - [ ] grafana (1 replica, 1/1 ready)

### 2. Services
- [ ] LoadBalancer services have external IPs:
  ```bash
  kubectl get svc
  ```
- [ ] API Server has external IP
- [ ] Grafana has external IP
- [ ] Saved both IPs for reference

### 3. Health Checks
- [ ] API health endpoint responds:
  ```bash
  curl http://$API_IP/health
  # Expected: {"status":"ok"}
  ```
- [ ] API ready endpoint responds:
  ```bash
  curl http://$API_IP/ready
  # Expected: {"status":"ready"}
  ```

### 4. Logs Review
- [ ] Checked API server logs (no errors)
- [ ] Checked controller logs (no errors)
- [ ] Checked status-sync logs (no errors)
- [ ] Checked Cloud SQL Proxy logs (connections working)

### 5. Database Connectivity
- [ ] Controller can connect to database
- [ ] Status-sync can connect to database
- [ ] API server can connect to database
- [ ] Connection pool is working

### 6. Redis Connectivity
- [ ] API server can connect to Redis
- [ ] Controller can connect to Redis
- [ ] Status-sync can connect to Redis
- [ ] Cache operations working

### 7. Cloud Access
- [ ] Controller can access CoreWeave cluster
- [ ] Controller can access Oracle cluster
- [ ] Controller can access GCP Autopilot cluster
- [ ] Kubeconfigs are valid and working

## Post-Deployment Configuration

### 1. Grafana Setup
- [ ] Accessed Grafana at external IP
- [ ] Logged in with admin credentials
- [ ] Changed default admin password
- [ ] Verified Prometheus datasource is connected
- [ ] Imported control plane dashboard
- [ ] Dashboard shows metrics

### 2. Monitoring Configuration
- [ ] Set up Prometheus alert rules
- [ ] Configured alert destinations (email/Slack)
- [ ] Tested alert notifications
- [ ] Set up dashboards for each service

### 3. DNS Configuration (Optional)
- [ ] Created DNS A record for API server
- [ ] Created DNS A record for Grafana
- [ ] Verified DNS resolution

### 4. TLS Configuration (Production)
- [ ] Installed cert-manager
- [ ] Created ClusterIssuer
- [ ] Created Certificate resources
- [ ] Verified TLS certificates

### 5. Backup Configuration
- [ ] Verified Cloud SQL automated backups
- [ ] Verified backup retention (35 days)
- [ ] Tested backup restore process
- [ ] Documented backup locations

## CI/CD Setup (Optional)

### GitHub Actions
- [ ] Created GitHub repository secrets:
  - [ ] GCP_PROJECT_ID
  - [ ] GCP_SA_KEY
  - [ ] SLACK_WEBHOOK (optional)
- [ ] Created service account for CI/CD
- [ ] Granted necessary IAM roles
- [ ] Tested deployment workflow
- [ ] Tested Terraform workflow
- [ ] Verified automatic deployments on push

## Testing

### 1. Smoke Tests
- [ ] Submitted test job via API
- [ ] Job was routed to appropriate cloud
- [ ] Job status was synced back
- [ ] Job completed successfully

### 2. Load Tests (Optional)
- [ ] Tested API under load
- [ ] HPA scaled up as expected
- [ ] Cluster autoscaler added nodes
- [ ] Performance met SLAs

### 3. Failover Tests
- [ ] Killed one API pod (service continued)
- [ ] Killed controller pod (leader election worked)
- [ ] Killed status-sync pod (sync continued)
- [ ] All pods recovered automatically

## Documentation

- [ ] Documented API endpoints
- [ ] Documented environment-specific configuration
- [ ] Created runbook for common operations
- [ ] Documented troubleshooting procedures
- [ ] Shared access credentials with team (securely)

## Security Review

- [ ] Restricted master authorized networks (not 0.0.0.0/0)
- [ ] Rotated default passwords
- [ ] Reviewed service account permissions
- [ ] Enabled audit logging
- [ ] Configured network policies (if needed)
- [ ] Reviewed Secret Manager access logs

## Cost Optimization

- [ ] Reviewed actual resource usage
- [ ] Right-sized pod resources if needed
- [ ] Configured appropriate HPA thresholds
- [ ] Set up cost alerts
- [ ] Reviewed committed use discounts
- [ ] Disabled auto-scaling in dev (if applicable)

## Monitoring Setup

- [ ] Set up alerts for:
  - [ ] High API error rate (>5%)
  - [ ] Low job success rate (<95%)
  - [ ] High status sync lag (>60s)
  - [ ] Database connection exhaustion (>80%)
  - [ ] Pod crashes/restarts
  - [ ] Node resource exhaustion
- [ ] Configured alert routing
- [ ] Tested alert notifications
- [ ] Created on-call rotation (if applicable)

## Disaster Recovery

- [ ] Documented recovery procedures
- [ ] Tested database restore from backup
- [ ] Tested complete infrastructure rebuild
- [ ] Documented RTO/RPO targets
- [ ] Created disaster recovery runbook

## Training

- [ ] Trained team on deployment process
- [ ] Trained team on troubleshooting
- [ ] Trained team on monitoring dashboards
- [ ] Trained team on backup/recovery
- [ ] Created knowledge base articles

## Sign-Off

- [ ] All checklist items completed
- [ ] System running in production
- [ ] No critical issues
- [ ] Team has access and knowledge
- [ ] Documentation complete
- [ ] Monitoring configured
- [ ] Backups verified

**Deployment Date:** _______________

**Deployed By:** _______________

**Sign-Off:** _______________

## Support Contacts

**GCP Support:** support.google.com/cloud
**CoreWeave Support:** support@coreweave.com
**Oracle Support:** support.oracle.com

**Internal Contacts:**
- DevOps Lead: _______________
- On-Call Engineer: _______________
- Platform Owner: _______________

## Quick Reference

### Get Logs
```bash
kubectl logs -f deployment/quantum-api -c api
kubectl logs -f deployment/quantum-controller -c controller
kubectl logs -f deployment/quantum-status-sync -c status-sync
```

### Scale Services
```bash
kubectl scale deployment quantum-api --replicas=5
kubectl scale deployment quantum-status-sync --replicas=3
```

### Update Images
```bash
kubectl set image deployment/quantum-api \
    api=gcr.io/$PROJECT/quantum-api:new-tag
kubectl rollout status deployment/quantum-api
```

### Access Grafana
```bash
GRAFANA_IP=$(kubectl get svc grafana -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
echo "http://$GRAFANA_IP"
```

### Emergency Rollback
```bash
kubectl rollout undo deployment/quantum-api
kubectl rollout undo deployment/quantum-controller
kubectl rollout undo deployment/quantum-status-sync
```

### Teardown (USE WITH CAUTION)
```bash
./scripts/teardown-control-plane.sh
```

---

**Status:** [ ] Not Started | [ ] In Progress | [ ] Complete | [ ] Issues

**Notes:**
_______________________________________________________
_______________________________________________________
_______________________________________________________
