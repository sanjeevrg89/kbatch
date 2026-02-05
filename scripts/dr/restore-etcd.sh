#!/bin/bash
# etcd Restore Script - Restores etcd from backup
# WARNING: This requires cluster downtime. Use with caution.

set -e

# Configuration
BACKUP_PATH="${1}"
ETCD_ENDPOINTS="${ETCD_ENDPOINTS:-https://kubernetes.default.svc:2379}"
ETCD_DATA_DIR="${ETCD_DATA_DIR:-/var/lib/etcd}"
BACKUP_DIR="${BACKUP_DIR:-/tmp/etcd-restore}"
RESTORE_NAME="${RESTORE_NAME:-etcd-restore-$(date +%Y%m%d-%H%M%S)}"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# Logging functions
log_info() { echo -e "${GREEN}[INFO]${NC} $@"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $@"; }
log_error() { echo -e "${RED}[ERROR]${NC} $@"; }

# Confirmation prompt
confirm() {
    read -p "$1 (yes/no): " response
    if [ "$response" != "yes" ]; then
        log_error "Restore cancelled"
        exit 1
    fi
}

# Pre-restore checks
pre_restore_checks() {
    log_info "Running pre-restore checks..."

    # Check if backup file exists
    if [ ! -f "${BACKUP_PATH}" ]; then
        log_error "Backup file not found: ${BACKUP_PATH}"
        exit 1
    fi

    # Verify backup file
    if ! etcdctl snapshot status ${BACKUP_PATH} -w table &> /dev/null; then
        log_error "Invalid backup file"
        exit 1
    fi

    # Check etcdctl is available
    if ! command -v etcdctl &> /dev/null; then
        log_error "etcdctl not found"
        exit 1
    fi

    # Check if we can access etcd
    if ! etcdctl endpoint health --endpoints=${ETCD_ENDPOINTS} &> /dev/null; then
        log_warn "Cannot connect to etcd (this is expected if etcd is down)"
    fi

    log_info "Pre-restore checks passed"
}

# Show backup information
show_backup_info() {
    log_info "Backup information:"
    etcdctl snapshot status ${BACKUP_PATH} -w table
}

# Stop etcd service
stop_etcd() {
    log_info "Stopping etcd service..."

    # This is platform-specific
    if [ -f /etc/systemd/system/etcd.service ]; then
        sudo systemctl stop etcd
    elif [ -f /etc/init.d/etcd ]; then
        sudo service etcd stop
    else
        log_warn "Cannot stop etcd service - you may need to stop it manually"
    fi

    log_info "etcd service stopped"
}

# Restore etcd from backup
restore_etcd() {
    log_info "Restoring etcd from backup..."

    # Create backup directory
    mkdir -p ${BACKUP_DIR}

    # Get etcd configuration
    local initial_cluster=""
    local initial_cluster_token="etcd-cluster"
    local name=""

    if [ -f /etc/etcd/etcd.conf ]; then
        source /etc/etcd/etcd.conf
        initial_cluster="${ETCD_INITIAL_CLUSTER}"
        initial_cluster_token="${ETCD_INITIAL_CLUSTER_TOKEN}"
        name="${ETCD_NAME}"
    elif [ -f /etc/kubernetes/manifests/etcd.yaml ]; then
        # Kubernetes static pod
        log_info "Detected Kubernetes static etcd pod"
        name=$(grep -oP '(?<=--name=)[^[:space:]]+' /etc/kubernetes/manifests/etcd.yaml | head -1)
        initial_cluster=$(grep -oP '(?<=--initial-cluster=)[^[:space:]]+' /etc/kubernetes/manifests/etcd.yaml | head -1)
        initial_cluster_token=$(grep -oP '(?<=--initial-cluster-token=)[^[:space:]]+' /etc/kubernetes/manifests/etcd.yaml | head -1)
    else
        log_error "Cannot find etcd configuration"
        exit 1
    fi

    log_info "etcd name: ${name}"
    log_info "Initial cluster: ${initial_cluster}"
    log_info "Cluster token: ${initial_cluster_token}"

    # Perform restore
    ETCDCTL_API=3 etcdctl snapshot restore ${BACKUP_PATH} \
        --name=${name} \
        --initial-cluster=${initial_cluster} \
        --initial-cluster-token=${initial_cluster_token} \
        --initial-advertise-peer-urls=http://$(hostname -I | awk '{print $1}'):2380 \
        --data-dir=${BACKUP_DIR}

    log_info "etcd snapshot restored"

    # Move old data directory and replace with restored data
    if [ -d "${ETCD_DATA_DIR}" ]; then
        log_info "Backing up old etcd data directory..."
        sudo mv ${ETCD_DATA_DIR} ${ETCD_DATA_DIR}.backup.$(date +%Y%m%d-%H%M%S)
    fi

    log_info "Moving restored data to ${ETCD_DATA_DIR}..."
    sudo mkdir -p $(dirname ${ETCD_DATA_DIR})
    sudo mv ${BACKUP_DIR} ${ETCD_DATA_DIR}

    # Fix permissions
    sudo chown -R etcd:etcd ${ETCD_DATA_DIR}
    sudo chmod -R 700 ${ETCD_DATA_DIR}
}

# Start etcd service
start_etcd() {
    log_info "Starting etcd service..."

    if [ -f /etc/systemd/system/etcd.service ]; then
        sudo systemctl start etcd
        sudo systemctl enable etcd
    elif [ -f /etc/init.d/etcd ]; then
        sudo service etcd start
    else
        log_warn "Cannot start etcd service - you may need to start it manually"
    fi

    # Wait for etcd to be ready
    log_info "Waiting for etcd to be ready..."
    local max_attempts=60
    local attempt=0
    while [ ${attempt} -lt ${max_attempts} ]; do
        if etcdctl endpoint health --endpoints=${ETCD_ENDPOINTS} &> /dev/null; then
            log_info "etcd is ready"
            return 0
        fi
        attempt=$((attempt + 1))
        sleep 2
    done

    log_error "etcd did not become ready"
    return 1
}

# Verify restore
verify_restore() {
    log_info "Verifying restore..."

    # Check etcd health
    if ! etcdctl endpoint health --endpoints=${ETCD_ENDPOINTS}; then
        log_error "etcd health check failed"
        return 1
    fi

    # Check Kubernetes API (if applicable)
    if command -v kubectl &> /dev/null; then
        log_info "Checking Kubernetes API..."
        local max_attempts=30
        local attempt=0
        while [ ${attempt} -lt ${max_attempts} ]; do
            if kubectl get nodes &> /dev/null; then
                log_info "Kubernetes API is responding"
                break
            fi
            attempt=$((attempt + 1))
            sleep 5
        done

        if [ ${attempt} -ge ${max_attempts} ]; then
            log_warn "Kubernetes API not yet responding (this may be normal)"
        fi
    fi

    # List etcd keys
    log_info "Checking etcd keys..."
    local key_count=$(etcdctl get '' --prefix --keys-only --endpoints=${ETCD_ENDPOINTS} | wc -l)
    log_info "Total keys in etcd: ${key_count}"

    if [ ${key_count} -eq 0 ]; then
        log_error "No keys found in etcd"
        return 1
    fi

    log_info "Restore verification successful"
    return 0
}

# Show restore summary
show_summary() {
    log_info "==========================================="
    log_info "etcd Restore Summary"
    log_info "==========================================="
    log_info "Backup file: ${BACKUP_PATH}"
    log_info "Restore location: ${ETCD_DATA_DIR}"
    log_info "Restore time: $(date)"
    log_info "==========================================="
}

# Main execution
main() {
    if [ -z "${BACKUP_PATH}" ]; then
        log_error "Usage: $0 <backup-file.db>"
        exit 1
    fi

    log_info "==========================================="
    log_info "etcd Restore Script"
    log_info "==========================================="
    log_info "WARNING: This will restore etcd from backup"
    log_info "WARNING: This requires cluster downtime"
    log_info "==========================================="

    # Pre-restore checks
    pre_restore_checks
    show_backup_info

    # Confirm restore
    confirm "Do you want to proceed with the restore?"

    # Confirm cluster downtime
    confirm "Have you stopped all Kubernetes components?"

    # Perform restore
    stop_etcd
    restore_etcd
    start_etcd

    # Verify restore
    if verify_restore; then
        show_summary
        log_info "Restore completed successfully"
        log_info "You can now start Kubernetes components"
    else
        log_error "Restore verification failed"
        log_error "Please check etcd logs and try again"
        exit 1
    fi
}

# Trap errors
trap 'log_error "Restore process interrupted"; exit 1' INT TERM

# Main execution
main "$@"
