#!/bin/bash
# QuantumHPC Control Plane Teardown Script
# Safely destroys the control plane infrastructure

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

print_info() {
    echo -e "${YELLOW}ℹ️  $1${NC}"
}

print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

print_warning() {
    echo -e "${RED}⚠️  $1${NC}"
}

# Configuration
PROJECT_ID=${GCP_PROJECT_ID:-""}
REGION=${GCP_REGION:-"us-central1"}
CLUSTER_NAME="quantumhpc-control"

if [ -z "$PROJECT_ID" ]; then
    print_error "GCP_PROJECT_ID not set. Export GCP_PROJECT_ID or pass as argument."
    exit 1
fi

echo "==================================="
echo "QuantumHPC Control Plane Teardown"
echo "==================================="
echo ""

print_warning "This will DELETE the entire control plane infrastructure!"
print_warning "Project: $PROJECT_ID"
print_warning "Region: $REGION"
echo ""

read -p "Are you sure you want to continue? (type 'yes' to confirm): " confirm

if [ "$confirm" != "yes" ]; then
    print_info "Teardown cancelled"
    exit 0
fi

echo ""
print_info "Starting teardown..."

# Get GKE credentials
print_info "Configuring kubectl..."
gcloud container clusters get-credentials "$CLUSTER_NAME" \
    --region "$REGION" \
    --project "$PROJECT_ID" 2>/dev/null || true

# Delete Kubernetes resources
print_info "Deleting Kubernetes resources..."
kubectl delete -f k8s/monitoring/ --ignore-not-found=true
kubectl delete -f k8s/ --ignore-not-found=true
print_success "Kubernetes resources deleted"

# Destroy Terraform infrastructure
print_info "Destroying Terraform infrastructure..."
cd infrastructure/control-plane-gke

terraform init

# Create terraform.tfvars if needed
cat > terraform.tfvars <<EOF
project_id = "$PROJECT_ID"
region     = "$REGION"
environment = "prod"
EOF

terraform destroy \
    -var="project_id=$PROJECT_ID" \
    -auto-approve

cd ../..

print_success "Infrastructure destroyed"

# Clean up local files
print_info "Cleaning up local files..."
find infrastructure/control-plane-gke -name "terraform.tfstate*" -delete
find infrastructure/control-plane-gke -name "outputs.json" -delete
find k8s -name "*.bak" -delete

print_success "Local files cleaned"

echo ""
print_success "🗑️  Control plane teardown complete!"
echo ""
echo "Note: Secrets in Secret Manager are retained for safety."
echo "To delete them manually:"
echo "  gcloud secrets delete coreweave-kubeconfig --project=$PROJECT_ID"
echo "  gcloud secrets delete oracle-kubeconfig --project=$PROJECT_ID"
echo "  gcloud secrets delete gke-autopilot-kubeconfig --project=$PROJECT_ID"
echo "  gcloud secrets delete quantum-db-password --project=$PROJECT_ID"
