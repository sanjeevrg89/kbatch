#!/bin/bash
# QuantumHPC Performance Baseline Collection Script
# Collects and analyzes performance metrics for pilot validation

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
OUTPUT_DIR="${PROJECT_ROOT}/test/pilot/output/baselines"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

# Create output directory
mkdir -p "$OUTPUT_DIR"

log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

# Collect cluster information
collect_cluster_info() {
    log_info "Collecting cluster information..."

    cat > "${OUTPUT_DIR}/cluster_info_${TIMESTAMP}.txt" <<EOF
# Cluster Information - $(date)

## Cluster Info
$(kubectl cluster-info)

## Version
$(kubectl version --short)

## Nodes
$(kubectl get nodes -o wide)

## Node Details
$(kubectl describe nodes)

## Storage Classes
$(kubectl get storageclass)

## Namespaces
$(kubectl get namespaces)

EOF

    log_success "Cluster information collected"
}

# Collect resource metrics
collect_resource_metrics() {
    log_info "Collecting resource metrics..."

    # Current resource usage
    kubectl top nodes > "${OUTPUT_DIR}/nodes_top_${TIMESTAMP}.txt" 2>&1 || true
    kubectl top pods -A > "${OUTPUT_DIR}/pods_top_${TIMESTAMP}.txt" 2>&1 || true

    # Resource quotas and limits
    kubectl get resourcequota -A > "${OUTPUT_DIR}/resourcequotas_${TIMESTAMP}.txt" 2>&1 || true
    kubectl get limitrange -A > "${OUTPUT_DIR}/limitranges_${TIMESTAMP}.txt" 2>&1 || true

    # Persistent volumes
    kubectl get pv > "${OUTPUT_DIR}/persistentvolumes_${TIMESTAMP}.txt" 2>&1 || true
    kubectl get pvc -A > "${OUTPUT_DIR}/persistentvolumeclaims_${TIMESTAMP}.txt" 2>&1 || true

    log_success "Resource metrics collected"
}

# Collect performance metrics
collect_performance_metrics() {
    log_info "Collecting performance metrics..."

    cat > "${OUTPUT_DIR}/performance_${TIMESTAMP}.json" <<EOF
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "cluster": {
    "nodes": $(kubectl get nodes -o json | jq '.items | length'),
    "pods": $(kubectl get pods -A -o json | jq '.items | length'),
    "namespaces": $(kubectl get ns -o json | jq '.items | length')
  },
  "resources": {
    "nodes": $(kubectl top nodes -o json 2>/dev/null || echo '{}')
  }
}
EOF

    log_success "Performance metrics collected"
}

# Run benchmark tests
run_benchmarks() {
    log_info "Running benchmark tests..."

    # Job scheduling latency test
    log_info "Testing job scheduling latency..."

    START_TIME=$(date +%s)
    cat > /tmp/bench-job.yaml <<EOF
apiVersion: batch/v1
kind: Job
metadata:
  name: bench-job
  namespace: quantumhpc-test
spec:
  template:
    spec:
      restartPolicy: Never
      containers:
      - name: bench
        image: busybox
        command: ["/bin/sh", "-c", "echo 'Benchmark complete'"]
EOF

    kubectl apply -f /tmp/bench-job.yaml >/dev/null 2>&1
    kubectl wait --for=condition=ready pod -l job-name=bench-job -n quantumhpc-test --timeout=5m >/dev/null 2>&1
    END_TIME=$(date +%s)
    SCHEDULING_LATENCY=$((END_TIME - START_TIME))

    kubectl delete job bench-job -n quantumhpc-test >/dev/null 2>&1 || true

    # Pod startup time
    START_TIME=$(date +%s)
    kubectl run bench-pod --image=busybox --restart=Never --command -- sleep 1 >/dev/null 2>&1
    kubectl wait --for=condition=ready pod/bench-pod --timeout=5m >/dev/null 2>&1
    END_TIME=$(date +%s)
    POD_STARTUP_TIME=$((END_TIME - START_TIME))

    kubectl delete pod bench-pod >/dev/null 2>&1 || true

    # Save benchmarks
    cat > "${OUTPUT_DIR}/benchmarks_${TIMESTAMP}.json" <<EOF
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "benchmarks": {
    "job_scheduling_latency_seconds": $SCHEDULING_LATENCY,
    "pod_startup_time_seconds": $POD_STARTUP_TIME
  }
}
EOF

    log_success "Benchmarks completed"
    log_info "Job scheduling latency: ${SCHEDULING_LATENCY}s"
    log_info "Pod startup time: ${POD_STARTUP_TIME}s"
}

# Generate baseline report
generate_baseline_report() {
    log_info "Generating baseline report..."

    cat > "${OUTPUT_DIR}/baseline_report_${TIMESTAMP}.md" <<EOF
# QuantumHPC Performance Baseline Report

**Generated:** $(date)
**Environment:** $(kubectl config current-context)

## Cluster Configuration

### Nodes
$(kubectl get nodes -o wide)

### Resource Capacity
$(kubectl describe nodes | grep -A 3 "Capacity:" | head -20)

## Performance Baselines

### Job Scheduling
- **Target Latency:** < 30s (p50), < 120s (p95), < 300s (p99)
- **Measured:** ${SCHEDULING_LATENCY}s (single sample)

### Pod Startup
- **Target:** < 10s
- **Measured:** ${POD_STARTUP_TIME}s

### Resource Utilization Targets
- CPU Utilization: 70%
- Memory Utilization: 80%
- GPU Utilization: 85%

## Files Generated

- cluster_info_${TIMESTAMP}.txt
- nodes_top_${TIMESTAMP}.txt
- pods_top_${TIMESTAMP}.txt
- performance_${TIMESTAMP}.json
- benchmarks_${TIMESTAMP}.json

## Notes

- Baselines should be collected regularly to track performance over time
- Compare these baselines with post-deployment metrics
- Monitor for regressions in scheduling latency and resource utilization

EOF

    log_success "Baseline report generated: ${OUTPUT_DIR}/baseline_report_${TIMESTAMP}.md"
    cat "${OUTPUT_DIR}/baseline_report_${TIMESTAMP}.md"
}

# Main execution
main() {
    log_info "Starting performance baseline collection..."

    collect_cluster_info
    collect_resource_metrics
    collect_performance_metrics
    run_benchmarks
    generate_baseline_report

    log_success "Baseline collection complete"
}

main "$@"
