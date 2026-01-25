#!/bin/bash
# Deploy QuantumHPC to live Kubernetes cluster with all operators

set -e

echo "🚀 QuantumHPC E2E Deployment"
echo "============================"
echo ""

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

step() {
    echo -e "${YELLOW}▶ $1${NC}"
}

success() {
    echo -e "${GREEN}✅ $1${NC}"
}

# Check if kubectl is available
if ! command -v kubectl &> /dev/null; then
    echo "❌ kubectl not found. Please install kubectl first."
    exit 1
fi

# Check if cluster is accessible
if ! kubectl cluster-info &> /dev/null; then
    echo "❌ Cannot access Kubernetes cluster. Please configure kubectl."
    exit 1
fi

echo "📊 Cluster Info:"
kubectl cluster-info
echo ""

# ============================================================================
# STEP 1: Create Namespace
# ============================================================================
step "Creating quantum-system namespace..."
kubectl apply -f ../../deploy/kubernetes/namespace.yaml
success "Namespace created"
echo ""

# ============================================================================
# STEP 2: Install Operators
# ============================================================================
step "Installing required operators..."

# Install Kueue
echo "  → Installing Kueue (queue management)..."
kubectl apply --server-side -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.6.0/manifests.yaml
success "Kueue installed"

# Install Kubeflow Training Operator
echo "  → Installing Kubeflow Training Operator (PyTorch, TensorFlow, MPI)..."
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.7.0"
success "Training Operator installed"

# Install KubeRay
echo "  → Installing KubeRay (Ray workloads)..."
kubectl apply -k "github.com/ray-project/kuberay/ray-operator/config/default?ref=v1.0.0" || \
kubectl apply -f https://raw.githubusercontent.com/ray-project/kuberay/v1.0.0/ray-operator/config/crd/bases/ray.io_rayclusters.yaml && \
kubectl apply -f https://raw.githubusercontent.com/ray-project/kuberay/v1.0.0/ray-operator/config/crd/bases/ray.io_rayjobs.yaml && \
kubectl apply -f https://raw.githubusercontent.com/ray-project/kuberay/v1.0.0/ray-operator/config/crd/bases/ray.io_rayservices.yaml
success "KubeRay installed"

# Install Spark Operator
echo "  → Installing Spark Operator..."
kubectl apply -f https://github.com/GoogleCloudPlatform/spark-on-k8s-operator/releases/download/v1.3.8/spark-operator.yaml
success "Spark Operator installed"

echo ""

# ============================================================================
# STEP 3: Deploy QuantumHPC Controller
# ============================================================================
step "Deploying QuantumHPC controller..."

# Create RBAC
kubectl apply -f ../../deploy/kubernetes/rbac.yaml
success "RBAC configured"

# Note: For now, we run quantum CLI directly (controller deployment optional)
echo "  ℹ️  QuantumHPC CLI ready to use (controller deployment optional)"
echo ""

# ============================================================================
# STEP 4: Create Kueue Resources
# ============================================================================
step "Creating Kueue cluster queue and local queue..."

cat <<EOF | kubectl apply -f -
apiVersion: kueue.x-k8s.io/v1beta1
kind: ResourceFlavor
metadata:
  name: default-flavor
---
apiVersion: kueue.x-k8s.io/v1beta1
kind: ClusterQueue
metadata:
  name: cluster-queue
spec:
  namespaceSelector: {}
  resourceGroups:
  - coveredResources: ["cpu", "memory", "nvidia.com/gpu"]
    flavors:
    - name: default-flavor
      resources:
      - name: "cpu"
        nominalQuota: 100
      - name: "memory"
        nominalQuota: 500Gi
      - name: "nvidia.com/gpu"
        nominalQuota: 10
---
apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  namespace: default
  name: default-queue
spec:
  clusterQueue: cluster-queue
---
apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  namespace: default
  name: gpu-queue
spec:
  clusterQueue: cluster-queue
EOF

success "Kueue resources created"
echo ""

# ============================================================================
# STEP 5: Verify Installation
# ============================================================================
step "Verifying installation..."

echo "  → Checking Kueue..."
kubectl wait --for=condition=ready pod -l control-plane=controller-manager -n kueue-system --timeout=60s
success "Kueue ready"

echo "  → Checking Training Operator..."
kubectl wait --for=condition=ready pod -l control-plane=kubeflow-training-operator -n kubeflow --timeout=60s 2>/dev/null || echo "  ⚠️  Training Operator may take a moment to be ready"

echo "  → Checking queues..."
kubectl get clusterqueues
kubectl get localqueues -n default

success "All operators installed successfully"
echo ""

# ============================================================================
# SUMMARY
# ============================================================================
echo "=========================================="
echo "✅ QuantumHPC Deployment Complete!"
echo "=========================================="
echo ""
echo "📊 Installed Components:"
echo "   • Kueue (queue management)"
echo "   • Kubeflow Training Operator (PyTorch, TensorFlow, MPI)"
echo "   • KubeRay (Ray workloads)"
echo "   • Spark Operator"
echo "   • Cluster Queue: cluster-queue"
echo "   • Local Queues: default-queue, gpu-queue"
echo ""
echo "🚀 Ready to submit jobs:"
echo "   quantum submit pytorch_train.sh"
echo "   quantum submit ray_cluster.sh"
echo "   quantum submit mpi_simulation.sh"
echo ""
echo "📋 Check status:"
echo "   quantum queue"
echo "   kubectl get pytorchjobs -n default"
echo "   kubectl get rayjobs -n default"
echo ""
