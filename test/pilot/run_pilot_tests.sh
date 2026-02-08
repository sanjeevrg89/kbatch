#!/bin/bash
# QuantumHPC Pilot Test Execution Script
# This script runs all pilot validation tests

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
OUTPUT_DIR="${PROJECT_ROOT}/test/pilot/output"
LOG_DIR="${OUTPUT_DIR}/logs"
METRICS_DIR="${OUTPUT_DIR}/metrics"
REPORT_DIR="${OUTPUT_DIR}/reports"

# Test configuration
CLUSTER_NAME="${CLUSTER_NAME:-quantumhpc-pilot}"
NAMESPACE="${NAMESPACE:-quantumhpc-test}"
CONCURRENT_TESTS="${CONCURRENT_TESTS:-5}"
TEST_TIMEOUT="${TEST_TIMEOUT:-30m}"

# Create output directories
mkdir -p "$OUTPUT_DIR" "$LOG_DIR" "$METRICS_DIR" "$REPORT_DIR"

# Logging functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Test result tracking
TESTS_PASSED=0
TESTS_FAILED=0
TESTS_SKIPPED=0

# Record test result
record_result() {
    local test_name="$1"
    local status="$2"
    local duration="$3"
    local details="$4"

    echo "$test_name,$status,$duration,$details" >> "$REPORT_DIR/test_results.csv"

    case "$status" in
        PASSED)
            ((TESTS_PASSED++))
            log_success "$test_name passed (${duration}s)"
            ;;
        FAILED)
            ((TESTS_FAILED++))
            log_error "$test_name failed: $details"
            ;;
        SKIPPED)
            ((TESTS_SKIPPED++))
            log_warning "$test_name skipped: $details"
            ;;
    esac
}

# Check cluster readiness
check_cluster() {
    log_info "Checking cluster readiness..."

    if ! kubectl cluster-info &>/dev/null; then
        log_error "Cannot connect to cluster"
        return 1
    fi

    if ! kubectl get namespace "$NAMESPACE" &>/dev/null; then
        kubectl create namespace "$NAMESPACE"
    fi

    log_success "Cluster is ready"
    return 0
}

# Test 1: Cluster Setup Validation
test_cluster_setup() {
    log_info "Running test: Cluster Setup Validation"
    local start_time=$(date +%s)

    # Check nodes are ready
    if ! kubectl wait --for=condition=ready nodes --all --timeout=5m > "$LOG_DIR/cluster_setup.log" 2>&1; then
        record_result "cluster_setup" "FAILED" "$(($(date +%s) - start_time))" "Nodes not ready"
        return 1
    fi

    # Check GPU nodes if present
    if kubectl get nodes -l nvidia.com/gpu.present=true &>/dev/null; then
        local gpu_nodes=$(kubectl get nodes -l nvidia.com/gpu.present=true --no-headers | wc -l)
        log_info "Found $gpu_nodes GPU nodes"

        if [ "$gpu_nodes" -eq 0 ]; then
            record_result "cluster_setup" "FAILED" "$(($(date +%s) - start_time))" "No GPU nodes found"
            return 1
        fi
    fi

    record_result "cluster_setup" "PASSED" "$(($(date +%s) - start_time))" ""
    return 0
}

# Test 2: Small Batch Jobs
test_batch_jobs() {
    log_info "Running test: Small Batch Jobs"
    local start_time=$(date +%s)

    # Create batch job test
    cat > "$OUTPUT_DIR/batch_job_test.yaml" <<EOF
apiVersion: batch/v1
kind: Job
metadata:
  name: batch-test
  namespace: $NAMESPACE
spec:
  completions: 100
  parallelism: 10
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: test
        image: busybox
        command: ["/bin/sh", "-c"]
        args:
        - |
          echo "Job started at \$(date)"
          sleep \$((RANDOM % 60 + 10))
          echo "Job completed at \$(date)"
        resources:
          requests:
            cpu: "100m"
            memory: "128Mi"
          limits:
            cpu: "500m"
            memory: "512Mi"
EOF

    if ! kubectl apply -f "$OUTPUT_DIR/batch_job_test.yaml" > "$LOG_DIR/batch_jobs.log" 2>&1; then
        record_result "batch_jobs" "FAILED" "$(($(date +%s) - start_time))" "Failed to create job"
        return 1
    fi

    # Wait for completion
    if ! kubectl wait --for=condition=complete job/batch-test -n "$NAMESPACE" --timeout=30m >> "$LOG_DIR/batch_jobs.log" 2>&1; then
        record_result "batch_jobs" "FAILED" "$(($(date +%s) - start_time))" "Jobs did not complete in time"
        kubectl delete job batch-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    # Check job status
    local succeeded=$(kubectl get job batch-test -n "$NAMESPACE" -o jsonpath='{.status.succeeded}')
    if [ "$succeeded" -ne 100 ]; then
        record_result "batch_jobs" "FAILED" "$(($(date +%s) - start_time))" "Only $succeeded/100 jobs succeeded"
        kubectl delete job batch-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    kubectl delete job batch-test -n "$NAMESPACE" &>/dev/null || true
    record_result "batch_jobs" "PASSED" "$(($(date +%s) - start_time))" "All 100 jobs completed successfully"
    return 0
}

# Test 3: GPU Training Jobs
test_gpu_training() {
    log_info "Running test: GPU Training Jobs"

    # Check if GPU nodes are available
    if ! kubectl get nodes -l nvidia.com/gpu.present=true &>/dev/null; then
        record_result "gpu_training" "SKIPPED" "0" "No GPU nodes available"
        return 0
    fi

    local start_time=$(date +%s)

    # Create GPU test job
    cat > "$OUTPUT_DIR/gpu_test.yaml" <<EOF
apiVersion: batch/v1
kind: Job
metadata:
  name: gpu-test
  namespace: $NAMESPACE
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: pytorch
        image: pytorch/pytorch:2.0.1-cuda11.7-cudnn8-runtime
        command: ["python", "-c"]
        args:
        - |
          import torch
          print(f"CUDA available: {torch.cuda.is_available()}")
          print(f"GPU count: {torch.cuda.device_count()}")
          if torch.cuda.is_available():
              print(f"GPU name: {torch.cuda.get_device_name(0)}")
              # Simple tensor operation
              x = torch.randn(1000, 1000).cuda()
              y = torch.randn(1000, 1000).cuda()
              z = torch.matmul(x, y)
              print(f"Matrix multiplication successful: {z.shape}")
          else:
              raise Exception("CUDA not available")
        resources:
          limits:
            nvidia.com/gpu: 1
          requests:
            cpu: "1000m"
            memory: "4Gi"
EOF

    if ! kubectl apply -f "$OUTPUT_DIR/gpu_test.yaml" > "$LOG_DIR/gpu_training.log" 2>&1; then
        record_result "gpu_training" "FAILED" "$(($(date +%s) - start_time))" "Failed to create GPU job"
        return 1
    fi

    # Wait for completion
    if ! kubectl wait --for=condition=complete job/gpu-test -n "$NAMESPACE" --timeout=10m >> "$LOG_DIR/gpu_training.log" 2>&1; then
        record_result "gpu_training" "FAILED" "$(($(date +%s) - start_time))" "GPU job did not complete"
        kubectl delete job gpu-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    # Check logs for success
    if ! kubectl logs job/gpu-test -n "$NAMESPACE" | grep -q "Matrix multiplication successful"; then
        record_result "gpu_training" "FAILED" "$(($(date +%s) - start_time))" "GPU computation failed"
        kubectl delete job gpu-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    kubectl delete job gpu-test -n "$NAMESPACE" &>/dev/null || true
    record_result "gpu_training" "PASSED" "$(($(date +%s) - start_time))" "GPU training job completed successfully"
    return 0
}

# Test 4: Resource Limits
test_resource_limits() {
    log_info "Running test: Resource Limits"
    local start_time=$(date +%s)

    # Create job with resource limits
    cat > "$OUTPUT_DIR/resource_test.yaml" <<EOF
apiVersion: batch/v1
kind: Job
metadata:
  name: resource-test
  namespace: $NAMESPACE
spec:
  template:
    spec:
      restartPolicy: Never
      containers:
      - name: stress
        image: polinux/stress
        command: ["stress"]
        args: ["--vm", "1", "--vm-bytes", "250M", "--timeout", "30s"]
        resources:
          requests:
            memory: "256Mi"
            cpu: "100m"
          limits:
            memory: "512Mi"
            cpu: "500m"
EOF

    if ! kubectl apply -f "$OUTPUT_DIR/resource_test.yaml" > "$LOG_DIR/resource_limits.log" 2>&1; then
        record_result "resource_limits" "FAILED" "$(($(date +%s) - start_time))" "Failed to create resource test job"
        return 1
    fi

    # Wait for completion
    if ! kubectl wait --for=condition=complete job/resource-test -n "$NAMESPACE" --timeout=5m >> "$LOG_DIR/resource_limits.log" 2>&1; then
        record_result "resource_limits" "FAILED" "$(($(date +%s) - start_time))" "Resource test job failed"
        kubectl delete job resource-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    # Check if OOMKilled
    if kubectl get pods -n "$NAMESPACE" -l job-name=resource-test -o jsonpath='{.items[0].status.containerStatuses[0].state.terminated.reason}' | grep -q OOMKilled; then
        record_result "resource_limits" "FAILED" "$(($(date +%s) - start_time))" "Container was OOMKilled"
        kubectl delete job resource-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    kubectl delete job resource-test -n "$NAMESPACE" &>/dev/null || true
    record_result "resource_limits" "PASSED" "$(($(date +%s) - start_time))" "Resource limits enforced correctly"
    return 0
}

# Test 5: Symphony Migration
test_symphony_migration() {
    log_info "Running test: Symphony Migration"

    # Check if symphony2k8s is built
    if ! command -v symphony2k8s &>/dev/null; then
        if [ ! -f "$PROJECT_ROOT/bin/symphony2k8s" ]; then
            record_result "symphony_migration" "SKIPPED" "0" "symphony2k8s not built"
            return 0
        fi
        export PATH="$PROJECT_ROOT/bin:$PATH"
    fi

    local start_time=$(date +%s)

    # Find test profiles
    local profile_dir="$PROJECT_ROOT/test/symphony-profiles"
    if [ ! -d "$profile_dir" ]; then
        record_result "symphony_migration" "SKIPPED" "0" "No test profiles found"
        return 0
    fi

    local profiles=($(find "$profile_dir" -name "*.xml" | head -3))
    if [ ${#profiles[@]} -eq 0 ]; then
        record_result "symphony_migration" "SKIPPED" "0" "No Symphony profiles found"
        return 0
    fi

    local migration_failed=0
    for profile in "${profiles[@]}"; do
        local profile_name=$(basename "$profile" .xml)

        log_info "Testing migration of $profile_name"

        # Validate profile
        if ! symphony2k8s validate "$profile" >> "$LOG_DIR/symphony_migration.log" 2>&1; then
            log_warning "Validation failed for $profile_name"
            ((migration_failed++))
            continue
        fi

        # Generate manifests
        if ! symphony2k8s generate "$profile" -o "$OUTPUT_DIR/${profile_name}.yaml" >> "$LOG_DIR/symphony_migration.log" 2>&1; then
            log_error "Generation failed for $profile_name"
            ((migration_failed++))
            continue
        fi

        # Dry run migration
        if ! symphony2k8s migrate "$profile" --namespace "$NAMESPACE" --dry-run >> "$LOG_DIR/symphony_migration.log" 2>&1; then
            log_error "Dry run failed for $profile_name"
            ((migration_failed++))
            continue
        fi
    done

    if [ $migration_failed -gt 0 ]; then
        record_result "symphony_migration" "FAILED" "$(($(date +%s) - start_time))" "$migration_failed/${#profiles[@]} migrations failed"
        return 1
    fi

    record_result "symphony_migration" "PASSED" "$(($(date +%s) - start_time))" "All ${#profiles[@]} profiles migrated successfully"
    return 0
}

# Test 6: Load Testing
test_load_testing() {
    log_info "Running test: Load Testing"

    local start_time=$(date +%s)
    local num_jobs=1000
    local concurrency=50

    log_info "Submitting $num_jobs jobs with $concurrency concurrent workers"

    # Create load test job
    cat > "$OUTPUT_DIR/load_test.yaml" <<EOF
apiVersion: batch/v1
kind: Job
metadata:
  name: load-test
  namespace: $NAMESPACE
spec:
  completions: $num_jobs
  parallelism: $concurrency
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: test
        image: busybox
        command: ["/bin/sh", "-c"]
        args:
        - |
          echo "Job started at \$(date)"
          sleep \$((RANDOM % 30 + 5))
          echo "Job completed at \$(date)"
        resources:
          requests:
            cpu: "50m"
            memory: "64Mi"
          limits:
            cpu: "200m"
            memory: "256Mi"
EOF

    if ! kubectl apply -f "$OUTPUT_DIR/load_test.yaml" > "$LOG_DIR/load_test.log" 2>&1; then
        record_result "load_testing" "FAILED" "$(($(date +%s) - start_time))" "Failed to create load test job"
        return 1
    fi

    # Monitor progress
    local completed=0
    local timeout=600
    local elapsed=0
    while [ $completed -lt $num_jobs ] && [ $elapsed -lt $timeout ]; do
        sleep 10
        ((elapsed+=10))
        completed=$(kubectl get job load-test -n "$NAMESPACE" -o jsonpath='{.status.succeeded}' 2>/dev/null || echo 0)
        printf "\rProgress: %d/%d jobs completed (%d%%)" "$completed" "$num_jobs" "$((completed * 100 / num_jobs))"
    done
    printf "\n"

    if [ $completed -lt $num_jobs ]; then
        record_result "load_testing" "FAILED" "$(($(date +%s) - start_time))" "Only $completed/$num_jobs jobs completed"
        kubectl delete job load-test -n "$NAMESPACE" &>/dev/null || true
        return 1
    fi

    kubectl delete job load-test -n "$NAMESPACE" &>/dev/null || true
    record_result "load_testing" "PASSED" "$(($(date +%s) - start_time))" "All $num_jobs jobs completed successfully"
    return 0
}

# Test 7: Metrics Collection
test_metrics_collection() {
    log_info "Running test: Metrics Collection"
    local start_time=$(date +%s)

    # Collect cluster metrics
    kubectl top nodes > "$METRICS_DIR/nodes.txt" 2>&1
    kubectl top pods -A > "$METRICS_DIR/pods.txt" 2>&1
    kubectl get nodes -o yaml > "$METRICS_DIR/nodes.yaml"
    kubectl get pods -A -o yaml > "$METRICS_DIR/pods.yaml"

    # Collect resource usage
    kubectl describe nodes > "$METRICS_DIR/nodes_describe.txt" 2>&1

    # Collect events
    kubectl get events -A --sort-by='.lastTimestamp' > "$METRICS_DIR/events.txt" 2>&1

    # Check if metrics were collected
    if [ ! -s "$METRICS_DIR/nodes.txt" ]; then
        record_result "metrics_collection" "FAILED" "$(($(date +%s) - start_time))" "Failed to collect metrics"
        return 1
    fi

    record_result "metrics_collection" "PASSED" "$(($(date +%s) - start_time))" "Metrics collected successfully"
    return 0
}

# Generate test report
generate_report() {
    log_info "Generating test report..."

    local report_file="$REPORT_DIR/pilot_test_report.md"

    cat > "$report_file" <<EOF
# QuantumHPC Pilot Test Report

**Generated:** $(date)
**Cluster:** $CLUSTER_NAME
**Namespace:** $NAMESPACE

## Test Summary

| Metric | Count |
|--------|-------|
| Total Tests | $((TESTS_PASSED + TESTS_FAILED + TESTS_SKIPPED)) |
| Passed | $TESTS_PASSED |
| Failed | $TESTS_FAILED |
| Skipped | $TESTS_SKIPPED |
| Success Rate | $(awk "BEGIN {printf \"%.1f\", $TESTS_PASSED / ($TESTS_PASSED + $TESTS_FAILED) * 100}")% |

## Test Results

EOF

    # Add test results table
    echo "| Test Name | Status | Duration (s) | Details |" >> "$report_file"
    echo "|-----------|--------|--------------|---------|" >> "$report_file"

    while IFS=',' read -r name status duration details; do
        echo "| $name | $status | $duration | $details |" >> "$report_file"
    done < "$REPORT_DIR/test_results.csv"

    # Add cluster information
    cat >> "$report_file" <<EOF

## Cluster Information

\`\`\`
$(kubectl cluster-info)
\`\`\`

### Nodes
\`\`\`
$(kubectl get nodes)
\`\`\`

### Storage Classes
\`\`\`
$(kubectl get storageclass)
\`\`\`

## Artifacts

- Logs: \`$LOG_DIR\`
- Metrics: \`$METRICS_DIR\`
- Test Results: \`$REPORT_DIR/test_results.csv\`

## Recommendations

EOF

    # Add recommendations based on test results
    if [ $TESTS_FAILED -gt 0 ]; then
        echo "- Review and fix failed tests" >> "$report_file"
    fi

    if [ $TESTS_SKIPPED -gt 0 ]; then
        echo "- Address skipped test prerequisites" >> "$report_file"
    fi

    if [ $TESTS_PASSED -eq $((TESTS_PASSED + TESTS_FAILED)) ]; then
        echo "- All tests passed! Ready for production validation." >> "$report_file"
    fi

    log_success "Test report generated: $report_file"
    cat "$report_file"
}

# Cleanup function
cleanup() {
    log_info "Cleaning up test resources..."

    # Delete test namespace if desired
    if [ "${CLEANUP_NAMESPACE:-false}" = "true" ]; then
        kubectl delete namespace "$NAMESPACE" &>/dev/null || true
    fi

    # Delete test jobs
    kubectl delete jobs -l test=pilot -n "$NAMESPACE" &>/dev/null || true
}

# Main execution
main() {
    log_info "Starting QuantumHPC Pilot Test Suite"
    log_info "Output directory: $OUTPUT_DIR"

    # Initialize CSV
    echo "test_name,status,duration,details" > "$REPORT_DIR/test_results.csv"

    # Setup
    if ! check_cluster; then
        log_error "Cluster check failed"
        exit 1
    fi

    # Run tests
    test_cluster_setup
    test_batch_jobs
    test_gpu_training
    test_resource_limits
    test_symphony_migration
    test_load_testing
    test_metrics_collection

    # Generate report
    generate_report

    # Cleanup
    cleanup

    # Exit with appropriate code
    if [ $TESTS_FAILED -gt 0 ]; then
        log_error "Test suite completed with failures"
        exit 1
    else
        log_success "Test suite completed successfully"
        exit 0
    fi
}

# Trap signals
trap cleanup EXIT
trap 'log_error "Test interrupted"; exit 1' INT TERM

# Run main
main "$@"
