#!/bin/bash
# DR Verification Script - Verifies disaster recovery setup and procedures

set -e

# Configuration
PROJECT_ID="${PROJECT_ID:-quantumhpc-prod}"
PRIMARY_REGION="${PRIMARY_REGION:-us-east-1}"
DR_REGION="${DR_REGION:-us-west-2}"
CLUSTER_NAME="${CLUSTER_NAME:-quantumhpc-prod}"
DR_CLUSTER_NAME="${DR_CLUSTER_NAME:-quantumhpc-dr}"
BACKUP_BUCKET="${BACKUP_BUCKET:-s3://quantumhpc-backups}"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Logging functions
log_info() { echo -e "${GREEN}[INFO]${NC} $@"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $@"; }
log_error() { echo -e "${RED}[ERROR]${NC} $@"; }
log_test() { echo -e "${BLUE}[TEST]${NC} $@"; }

# Test result tracking
PASSED=0
FAILED=0
WARNINGS=0

test_pass() {
    log_info "✓ PASS: $1"
    PASSED=$((PASSED + 1))
}

test_fail() {
    log_error "✗ FAIL: $1"
    FAILED=$((FAILED + 1))
}

test_warn() {
    log_warn "⚠ WARN: $1"
    WARNINGS=$((WARNINGS + 1))
}

# Test 1: Verify backup accessibility
test_backup_accessibility() {
    log_test "Testing backup accessibility..."

    # Test S3/GCS access
    if aws s3 ls ${BACKUP_BUCKET} &> /dev/null; then
        test_pass "Backup bucket is accessible"
    else
        test_fail "Cannot access backup bucket"
        return
    fi

    # Check for recent backups
    local recent_etcd=$(aws s3 ls ${BACKUP_BUCKET}/etcd/ | tail -1 | awk '{print $1, $2}')
    local recent_postgres=$(aws s3 ls ${BACKUP_BUCKET}/postgres-full/ | tail -1 | awk '{print $1, $2}')
    local recent_redis=$(aws s3 ls ${BACKUP_BUCKET}/redis/ | tail -1 | awk '{print $1, $2}')

    if [ -n "${recent_etcd}" ]; then
        test_pass "Recent etcd backup found: ${recent_etcd}"
    else
        test_warn "No recent etcd backup found"
    fi

    if [ -n "${recent_postgres}" ]; then
        test_pass "Recent PostgreSQL backup found: ${recent_postgres}"
    else
        test_warn "No recent PostgreSQL backup found"
    fi

    if [ -n "${recent_redis}" ]; then
        test_pass "Recent Redis backup found: ${recent_redis}"
    else
        test_warn "No recent Redis backup found"
    fi
}

# Test 2: Verify DR cluster health
test_dr_cluster_health() {
    log_test "Testing DR cluster health..."

    # Switch to DR context
    if kubectl config get-contexts | grep -q "${DR_CLUSTER_NAME}"; then
        kubectl config use-context ${DR_CLUSTER_NAME} &> /dev/null
        test_pass "DR cluster context exists"
    else
        test_fail "DR cluster context not found"
        return
    fi

    # Check cluster connectivity
    if kubectl cluster-info &> /dev/null; then
        test_pass "DR cluster is accessible"
    else
        test_fail "Cannot access DR cluster"
        return
    fi

    # Check node status
    local ready_nodes=$(kubectl get nodes | grep -c "Ready" || true)
    if [ ${ready_nodes} -gt 0 ]; then
        test_pass "DR cluster has ${ready_nodes} ready nodes"
    else
        test_fail "No ready nodes in DR cluster"
    fi

    # Check system pods
    local system_pods=$(kubectl get pods -n kube-system | grep -c "Running" || true)
    if [ ${system_pods} -gt 0 ]; then
        test_pass "DR cluster has ${system_pods} running system pods"
    else
        test_warn "No running system pods in DR cluster"
    fi

    # Switch back to primary context
    kubectl config use-context ${CLUSTER_NAME} &> /dev/null
}

# Test 3: Verify backup restore capability
test_backup_restore() {
    log_test "Testing backup restore capability..."

    # Download latest etcd backup
    local latest_etcd=$(aws s3 ls ${BACKUP_BUCKET}/etcd/ | tail -1 | awk '{print $4}')
    if [ -n "${latest_etcd}" ]; then
        aws s3 cp ${BACKUP_BUCKET}/etcd/${latest_etcd} /tmp/test-etcd.db
        if [ -f /tmp/test-etcd.db ]; then
            # Verify backup file
            if etcdctl snapshot status /tmp/test-etcd.db -w table &> /dev/null; then
                test_pass "etcd backup is restorable"
            else
                test_fail "etcd backup file is corrupted"
            fi
            rm -f /tmp/test-etcd.db
        else
            test_fail "Failed to download etcd backup"
        fi
    else
        test_warn "No etcd backup to test"
    fi

    # Test PostgreSQL backup
    local latest_postgres=$(aws s3 ls ${BACKUP_BUCKET}/postgres-full/ | tail -1 | awk '{print $4}')
    if [ -n "${latest_postgres}" ]; then
        test_pass "PostgreSQL backup exists: ${latest_postgres}"
    else
        test_warn "No PostgreSQL backup to test"
    fi
}

# Test 4: Verify DNS failover configuration
test_dns_failover() {
    log_test "Testing DNS failover configuration..."

    # Check primary DNS record
    local primary_ip=$(dig +short api.quantumhpc.io)
    if [ -n "${primary_ip}" ]; then
        test_pass "Primary DNS resolves: ${primary_ip}"
    else
        test_fail "Primary DNS does not resolve"
    fi

    # Check DR DNS record
    local dr_ip=$(dig +short api-dr.quantumhpc.io)
    if [ -n "${dr_ip}" ]; then
        test_pass "DR DNS resolves: ${dr_ip}"
    else
        test_warn "DR DNS does not resolve (may not be configured)"
    fi

    # Check health check endpoint
    if curl -f -s -o /dev/null --max-time 5 https://api.quantumhpc.io/health; then
        test_pass "Primary health check endpoint is accessible"
    else
        test_warn "Primary health check endpoint is not accessible"
    fi
}

# Test 5: Verify database replication
test_database_replication() {
    log_test "Testing database replication..."

    # Check primary database
    if kubectl exec -n quantumhpc deployment/quantum-api -- \
        pg_isready -h ${DB_HOST} &> /dev/null; then
        test_pass "Primary database is accessible"
    else
        test_fail "Cannot access primary database"
    fi

    # Check replication status
    local replication_lag=$(kubectl exec -n quantumhpc deployment/quantum-api -- \
        psql -h ${DB_HOST} -U quantum -d quantum -t -c \
        "SELECT EXTRACT(EPOCH FROM (now() - pg_last_xact_replay_timestamp()))::int;" 2>/dev/null || echo "999")

    if [ "${replication_lag}" -lt 60 ]; then
        test_pass "Database replication lag: ${replication_lag}s"
    else
        test_warn "Database replication lag high: ${replication_lag}s"
    fi
}

# Test 6: Verify storage replication
test_storage_replication() {
    log_test "Testing storage replication..."

    # Check if cross-region replication is configured
    if aws s3api get-bucket-replication --bucket ${BACKUP_BUCKET#s3://} &> /dev/null; then
        test_pass "S3 cross-region replication is configured"
    else
        test_warn "S3 cross-region replication may not be configured"
    fi

    # Check for DR storage
    if aws s3 ls s3://quantumhpc-dr-${PROJECT_ID} &> /dev/null; then
        test_pass "DR storage bucket exists"
    else
        test_warn "DR storage bucket may not exist"
    fi
}

# Test 7: Verify monitoring and alerting
test_monitoring() {
    log_test "Testing monitoring and alerting..."

    # Check Prometheus
    if kubectl get svc prometheus -n monitoring &> /dev/null; then
        test_pass "Prometheus service exists"
    else
        test_warn "Prometheus service not found"
    fi

    # Check Grafana
    if kubectl get svc grafana -n monitoring &> /dev/null; then
        test_pass "Grafana service exists"
    else
        test_warn "Grafana service not found"
    fi

    # Check alert manager
    if kubectl get svc alertmanager -n monitoring &> /dev/null; then
        test_pass "AlertManager service exists"
    else
        test_warn "AlertManager service not found"
    fi
}

# Test 8: Verify documentation
test_documentation() {
    log_test "Testing documentation..."

    local docs_ok=true

    # Check for required documentation
    if [ -f "docs/DISASTER-RECOVERY.md" ]; then
        test_pass "DISASTER-RECOVERY.md exists"
    else
        test_fail "DISASTER-RECOVERY.md not found"
        docs_ok=false
    fi

    if [ -f "docs/INCIDENT-RESPONSE.md" ]; then
        test_pass "INCIDENT-RESPONSE.md exists"
    else
        test_fail "INCIDENT-RESPONSE.md not found"
        docs_ok=false
    fi

    if [ -d "docs/RUNBOOKS" ]; then
        local runbook_count=$(ls -1 docs/RUNBOOKS/*.md 2>/dev/null | wc -l)
        if [ ${runbook_count} -ge 5 ]; then
            test_pass "Runbooks directory exists with ${runbook_count} runbooks"
        else
            test_warn "Insufficient runbooks (${runbook_count} found)"
        fi
    else
        test_fail "RUNBOOKS directory not found"
        docs_ok=false
    fi
}

# Test 9: Verify failover procedures
test_failover_procedures() {
    log_test "Testing failover procedures..."

    # Check failover script
    if [ -x "scripts/dr/failover-dns.sh" ]; then
        test_pass "DNS failover script exists and is executable"
    else
        test_fail "DNS failover script not found or not executable"
    fi

    # Check restore script
    if [ -x "scripts/dr/restore-etcd.sh" ]; then
        test_pass "etcd restore script exists and is executable"
    else
        test_fail "etcd restore script not found or not executable"
    fi

    # Check backup script
    if [ -x "scripts/dr/backup-all.sh" ]; then
        test_pass "Backup script exists and is executable"
    else
        test_fail "Backup script not found or not executable"
    fi
}

# Test 10: Verify resource quotas
test_resource_quotas() {
    log_test "Testing resource quotas..."

    # Check primary cluster quotas
    kubectl config use-context ${CLUSTER_NAME} &> /dev/null
    if kubectl get resourcequota -n quantumhpc &> /dev/null; then
        test_pass "Resource quotas configured in primary cluster"
    else
        test_warn "No resource quotas in primary cluster"
    fi

    # Check DR cluster quotas
    if kubectl config get-contexts | grep -q "${DR_CLUSTER_NAME}"; then
        kubectl config use-context ${DR_CLUSTER_NAME} &> /dev/null
        if kubectl get resourcequota -n quantumhpc &> /dev/null; then
            test_pass "Resource quotas configured in DR cluster"
        else
            test_warn "No resource quotas in DR cluster"
        fi
        kubectl config use-context ${CLUSTER_NAME} &> /dev/null
    fi
}

# Generate report
generate_report() {
    log_info "==========================================="
    log_info "DR Verification Report"
    log_info "==========================================="
    log_info "Total tests: $((PASSED + FAILED + WARNINGS))"
    log_info "Passed: ${PASSED}"
    log_info "Failed: ${FAILED}"
    log_info "Warnings: ${WARNINGS}"
    log_info "==========================================="

    if [ ${FAILED} -eq 0 ]; then
        log_info "✓ All critical tests passed"
        return 0
    else
        log_error "✗ Some tests failed - please review"
        return 1
    fi
}

# Main execution
main() {
    log_info "==========================================="
    log_info "QuantumHPC DR Verification"
    log_info "==========================================="
    log_info "Primary region: ${PRIMARY_REGION}"
    log_info "DR region: ${DR_REGION}"
    log_info "Cluster: ${CLUSTER_NAME}"
    log_info "==========================================="

    # Run all tests
    test_backup_accessibility
    test_dr_cluster_health
    test_backup_restore
    test_dns_failover
    test_database_replication
    test_storage_replication
    test_monitoring
    test_documentation
    test_failover_procedures
    test_resource_quotas

    # Generate report
    generate_report
}

# Main execution
main "$@"
