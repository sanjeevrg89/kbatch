#!/bin/bash
# Deploy QuantumHPC Test EKS Cluster

set -e

echo "🚀 QuantumHPC EKS Cluster Deployment"
echo "====================================="
echo ""

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

step() {
    echo -e "${YELLOW}▶ $1${NC}"
}

success() {
    echo -e "${GREEN}✅ $1${NC}"
}

error() {
    echo -e "${RED}❌ $1${NC}"
}

# Check prerequisites
step "Checking prerequisites..."

if ! command -v terraform &> /dev/null; then
    error "Terraform not found. Please install Terraform first."
    exit 1
fi

if ! command -v aws &> /dev/null; then
    error "AWS CLI not found. Please install AWS CLI first."
    exit 1
fi

if ! command -v kubectl &> /dev/null; then
    error "kubectl not found. Please install kubectl first."
    exit 1
fi

# Check AWS credentials
if ! aws sts get-caller-identity &> /dev/null; then
    error "AWS credentials not configured. Please run 'aws configure'."
    exit 1
fi

success "All prerequisites met"
echo ""

# Show configuration
step "Deployment Configuration:"
echo "  Region: us-west-2"
echo "  Cluster Name: quantumhpc-test"
echo "  Kubernetes Version: 1.32"
echo "  CPU Nodes: 2 (t3.xlarge)"
echo "  GPU Nodes: 0 initially (g5.xlarge available)"
echo "  Spot Instances: Enabled"
echo ""

# Check for auto-confirm flag
if [ "$1" != "-y" ]; then
    read -p "Continue with deployment? (yes/no): " confirm
    if [ "$confirm" != "yes" ]; then
        echo "Deployment cancelled."
        exit 0
    fi
fi

echo ""

# ============================================================================
# STEP 1: Initialize Terraform
# ============================================================================
step "Initializing Terraform..."
terraform init
success "Terraform initialized"
echo ""

# ============================================================================
# STEP 2: Plan Deployment
# ============================================================================
step "Creating deployment plan..."
terraform plan -out=tfplan
success "Plan created"
echo ""

# ============================================================================
# STEP 3: Deploy EKS Cluster
# ============================================================================
step "Deploying EKS cluster (this will take 10-15 minutes)..."
terraform apply tfplan
success "EKS cluster deployed"
echo ""

# ============================================================================
# STEP 4: Configure kubectl
# ============================================================================
step "Configuring kubectl..."
CLUSTER_NAME=$(terraform output -raw cluster_name)
aws eks update-kubeconfig --name $CLUSTER_NAME --region us-west-2
success "kubectl configured"
echo ""

# ============================================================================
# STEP 5: Verify Cluster Access
# ============================================================================
step "Verifying cluster access..."
kubectl cluster-info
kubectl get nodes
success "Cluster accessible"
echo ""

# ============================================================================
# STEP 6: Wait for Nodes to be Ready
# ============================================================================
step "Waiting for nodes to be ready..."
kubectl wait --for=condition=Ready nodes --all --timeout=300s
success "All nodes ready"
echo ""

# ============================================================================
# SUMMARY
# ============================================================================
echo "=========================================="
echo -e "${GREEN}✅ EKS Cluster Deployment Complete!${NC}"
echo "=========================================="
echo ""
echo "📊 Cluster Details:"
echo "   Name: $CLUSTER_NAME"
echo "   Region: us-west-2"
echo "   Kubernetes Version: 1.32"
echo ""
echo "🚀 Next Steps:"
echo "   1. Install operators: cd ../../deploy/test-cluster && ./deploy.sh"
echo "   2. Run E2E tests: ./e2e-test.sh"
echo "   3. Submit jobs: ../../quantum submit <job-script>"
echo ""
echo "💡 Cluster Info:"
kubectl get nodes
echo ""
