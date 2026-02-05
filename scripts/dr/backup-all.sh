#!/bin/bash
# Backup All Script - Comprehensive backup of all QuantumHPC components
# This script performs coordinated backups of all critical systems

set -e

# Configuration
PROJECT_ID="${PROJECT_ID:-quantumhpc-prod}"
CLUSTER_NAME="${CLUSTER_NAME:-quantumhpc-prod}"
REGION="${REGION:-us-central1}"
BACKUP_BUCKET="${BACKUP_BUCKET:-s3://quantumhpc-backups}"
TIMESTAMP=$(date +%Y%m%d-%H%M%S)
LOG_FILE="/var/log/quantumhpc/backup-all-${TIMESTAMP}.log"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Logging function
log() {
    local level=$1
    shift
    local message="$@"
    echo -e "${level}[$(date '+%Y-%m-%d %H:%M:%S')] ${message}${NC}"
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [${level}] ${message}" >> ${LOG_FILE}
}

log_info() { log "${GREEN}[INFO]${NC}" "$@"; }
log_warn() { log "${YELLOW}[WARN]${NC}" "$@"; }
log_error() { log "${RED}[ERROR]${NC}" "$@"; }

# Error handler
error_exit() {
    log_error "$1"
    send_notification "Backup failed: $1"
    exit 1
}

# Send notification (Slack, email, etc.)
send_notification() {
    local message="$1"
    local status="${2:-info}"

    # Slack notification
    if [ -n "${SLACK_WEBHOOK_URL}" ]; then
        local color="good"
        if [ "${status}" = "error" ]; then
            color="danger"
        elif [ "${status}" = "warning" ]; then
            color="warning"
        fi

        curl -X POST -H 'Content-type: application/json' \
            --data "{\"text\": \"QuantumHPC Backup Notification\", \"attachments\": [{\"color\": \"${color}\", \"text\": \"${message}\"}]}" \
            ${SLACK_WEBHOOK_URL}
    fi

    # Email notification (optional)
    if [ -n "${ALERT_EMAIL}" ]; then
        echo "${message}" | mail -s "QuantumHPC Backup ${status}" ${ALERT_EMAIL}
    fi
}

# Pre-backup checks
pre_backup_checks() {
    log_info "Running pre-backup checks..."

    # Check kubectl access
    if ! kubectl cluster-info &> /dev/null; then
        error_exit "Cannot access Kubernetes cluster"
    fi

    # Check AWS/GCP credentials
    if [ "${CLOUD_PROVIDER}" = "aws" ]; then
        if ! aws s3 ls &> /dev/null; then
            error_exit "AWS credentials not configured"
        fi
    elif [ "${CLOUD_PROVIDER}" = "gcp" ]; then
        if ! gsutil ls &> /dev/null; then
            error_exit "GCP credentials not configured"
        fi
    fi

    # Check backup bucket access
    if ! aws s3 ls ${BACKUP_BUCKET} &> /dev/null; then
        error_exit "Cannot access backup bucket"
    fi

    log_info "Pre-backup checks passed"
}

# Backup etcd
backup_etcd() {
    log_info "Starting etcd backup..."

    # Trigger etcd backup job
    kubectl create job etcd-backup-manual-${TIMESTAMP} \
        --from=cronjob/etcd-backup \
        -n kube-system || error_exit "Failed to create etcd backup job"

    # Wait for job completion
    kubectl wait --for=condition=complete \
        job/etcd-backup-manual-${TIMESTAMP} \
        -n kube-system \
        --timeout=300s || error_exit "etcd backup timeout"

    log_info "etcd backup completed"
}

# Backup PostgreSQL
backup_postgres() {
    log_info "Starting PostgreSQL backup..."

    # Trigger postgres backup job
    kubectl create job postgres-backup-manual-${TIMESTAMP} \
        --from=cronjob/postgres-backup \
        -n quantumhpc || error_exit "Failed to create postgres backup job"

    # Wait for job completion
    kubectl wait --for=condition=complete \
        job/postgres-backup-manual-${TIMESTAMP} \
        -n quantumhpc \
        --timeout=600s || error_exit "PostgreSQL backup timeout"

    log_info "PostgreSQL backup completed"
}

# Backup Redis
backup_redis() {
    log_info "Starting Redis backup..."

    # Trigger redis backup job
    kubectl create job redis-backup-manual-${TIMESTAMP} \
        --from=cronjob/redis-backup \
        -n quantumhpc || error_exit "Failed to create redis backup job"

    # Wait for job completion
    kubectl wait --for=condition=complete \
        job/redis-backup-manual-${TIMESTAMP} \
        -n quantumhpc \
        --timeout=300s || error_exit "Redis backup timeout"

    log_info "Redis backup completed"
}

# Backup Kubernetes resources
backup_kubernetes_resources() {
    log_info "Starting Kubernetes resources backup..."

    local backup_dir="/tmp/k8s-backup-${TIMESTAMP}"
    mkdir -p ${backup_dir}

    # Backup all namespaces
    kubectl get namespaces -o yaml > ${backup_dir}/namespaces.yaml

    # Backup all resources in quantumhpc namespace
    kubectl get all -n quantumhpc -o yaml > ${backup_dir}/quantumhpc-resources.yaml
    kubectl get configmaps -n quantumhpc -o yaml > ${backup_dir}/quantumhpc-configmaps.yaml
    kubectl get secrets -n quantumhpc -o yaml > ${backup_dir}/quantumhpc-secrets.yaml

    # Backup monitoring resources
    kubectl get all -n monitoring -o yaml > ${backup_dir}/monitoring-resources.yaml

    # Create tarball
    tar -czf ${backup_dir}.tar.gz -C ${backup_dir} .

    # Upload to S3
    aws s3 cp ${backup_dir}.tar.gz \
        ${BACKUP_BUCKET}/kubernetes-resources/quantumhpc-k8s-${TIMESTAMP}.tar.gz

    # Cleanup
    rm -rf ${backup_dir} ${backup_dir}.tar.gz

    log_info "Kubernetes resources backup completed"
}

# Backup PV data
backup_pv_data() {
    log_info "Starting persistent volume backup..."

    # Use Velero for volume snapshots
    velero backup create pv-backup-${TIMESTAMP} \
        --include-cluster-resources \
        --namespace quantumhpc \
        --selector backup=enabled \
        --snapshot-volumes \
        --ttl 720h0m0s || error_exit "Velero backup failed"

    # Wait for backup completion
    velero backup wait pv-backup-${TIMESTAMP} \
        --timeout 10m || error_exit "Velero backup timeout"

    log_info "Persistent volume backup completed"
}

# Backup Terraform state
backup_terraform_state() {
    log_info "Starting Terraform state backup..."

    # Run terraform state backup script
    ${SCRIPT_DIR}/terraform-state-backup.sh || error_exit "Terraform state backup failed"

    log_info "Terraform state backup completed"
}

# Verify backups
verify_backups() {
    log_info "Verifying backups..."

    local errors=0

    # Check etcd backup
    if ! aws s3 ls ${BACKUP_BUCKET}/etcd/ | tail -1 | grep -q $(date +%Y%m%d); then
        log_error "etcd backup verification failed"
        errors=$((errors + 1))
    fi

    # Check PostgreSQL backup
    if ! aws s3 ls ${BACKUP_BUCKET}/postgres-full/ | tail -1 | grep -q $(date +%Y%m%d); then
        log_error "PostgreSQL backup verification failed"
        errors=$((errors + 1))
    fi

    # Check Redis backup
    if ! aws s3 ls ${BACKUP_BUCKET}/redis/ | tail -1 | grep -q $(date +%Y%m%d); then
        log_error "Redis backup verification failed"
        errors=$((errors + 1))
    fi

    # Check Kubernetes resources backup
    if ! aws s3 ls ${BACKUP_BUCKET}/kubernetes-resources/ | tail -1 | grep -q ${TIMESTAMP}; then
        log_error "Kubernetes resources backup verification failed"
        errors=$((errors + 1))
    fi

    if [ ${errors} -gt 0 ]; then
        error_exit "Backup verification failed with ${errors} errors"
    fi

    log_info "All backups verified successfully"
}

# Generate backup report
generate_report() {
    log_info "Generating backup report..."

    local report_file="/tmp/backup-report-${TIMESTAMP}.txt"

    cat > ${report_file} << EOF
====================================
QuantumHPC Backup Report
====================================
Timestamp: ${TIMESTAMP}
Date: $(date)
Region: ${REGION}
Cluster: ${CLUSTER_NAME}

BACKUP SUMMARY
--------------
etcd: ✓
PostgreSQL: ✓
Redis: ✓
Kubernetes Resources: ✓
Persistent Volumes: ✓
Terraform State: ✓

BACKUP DETAILS
--------------
etcd: ${BACKUP_BUCKET}/etcd/
PostgreSQL: ${BACKUP_BUCKET}/postgres-full/
Redis: ${BACKUP_BUCKET}/redis/
Kubernetes: ${BACKUP_BUCKET}/kubernetes-resources/
PV Snapshots: Check Velero backups
Terraform: ${BACKUP_BUCKET}/terraform-state/

VERIFICATION
------------
All backups verified: ✓

Report generated at: $(date)
====================================
EOF

    # Upload report to S3
    aws s3 cp ${report_file} \
        ${BACKUP_BUCKET}/reports/backup-report-${TIMESTAMP}.txt

    # Display report
    cat ${report_file}

    log_info "Backup report generated and uploaded"
}

# Main execution
main() {
    log_info "Starting comprehensive backup process..."
    log_info "Timestamp: ${TIMESTAMP}"
    log_info "Cluster: ${CLUSTER_NAME}"
    log_info "Region: ${REGION}"

    local start_time=$(date +%s)

    # Pre-checks
    pre_backup_checks

    # Run backups in parallel where possible
    backup_etcd &
    local etcd_pid=$!

    backup_postgres &
    local postgres_pid=$!

    backup_redis &
    local redis_pid=$!

    # Wait for core backups
    wait ${etcd_pid} ${postgres_pid} ${redis_pid}

    # Run additional backups
    backup_kubernetes_resources
    backup_pv_data
    backup_terraform_state

    # Verify all backups
    verify_backups

    # Generate report
    generate_report

    local end_time=$(date +%s)
    local duration=$((end_time - start_time))

    log_info "Backup process completed successfully in ${duration} seconds"
    send_notification "Backup completed successfully in ${duration} seconds"

    # Cleanup old jobs
    kubectl delete job -n kube-system etcd-backup-manual-${TIMESTAMP} --ignore-not-found=true
    kubectl delete job -n quantumhpc postgres-backup-manual-${TIMESTAMP} --ignore-not-found=true
    kubectl delete job -n quantumhpc redis-backup-manual-${TIMESTAMP} --ignore-not-found=true
}

# Trap errors
trap 'error_exit "Backup process interrupted"' INT TERM

# Script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Main execution
main "$@"
