#!/bin/bash
# Upload kubeconfigs to GCP Secret Manager
# This script securely uploads kubeconfig files for the three clouds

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

# Configuration
PROJECT_ID=${GCP_PROJECT_ID:-""}

if [ -z "$PROJECT_ID" ]; then
    print_error "GCP_PROJECT_ID not set. Export GCP_PROJECT_ID or pass as argument."
    exit 1
fi

echo "==================================="
echo "Upload Kubeconfigs to Secret Manager"
echo "==================================="
echo ""

# CoreWeave
if [ -f "$HOME/.kube/coreweave-config" ]; then
    print_info "Uploading CoreWeave kubeconfig..."
    gcloud secrets versions add coreweave-kubeconfig \
        --data-file="$HOME/.kube/coreweave-config" \
        --project="$PROJECT_ID"
    print_success "CoreWeave kubeconfig uploaded"
else
    print_error "CoreWeave kubeconfig not found at $HOME/.kube/coreweave-config"
fi

# Oracle Cloud
if [ -f "$HOME/.kube/oracle-config" ]; then
    print_info "Uploading Oracle Cloud kubeconfig..."
    gcloud secrets versions add oracle-kubeconfig \
        --data-file="$HOME/.kube/oracle-config" \
        --project="$PROJECT_ID"
    print_success "Oracle Cloud kubeconfig uploaded"
else
    print_error "Oracle Cloud kubeconfig not found at $HOME/.kube/oracle-config"
fi

# GCP Autopilot
if [ -f "$HOME/.kube/gcp-autopilot-config" ]; then
    print_info "Uploading GCP Autopilot kubeconfig..."
    gcloud secrets versions add gke-autopilot-kubeconfig \
        --data-file="$HOME/.kube/gcp-autopilot-config" \
        --project="$PROJECT_ID"
    print_success "GCP Autopilot kubeconfig uploaded"
else
    print_error "GCP Autopilot kubeconfig not found at $HOME/.kube/gcp-autopilot-config"
fi

echo ""
print_success "Kubeconfig upload complete!"
echo ""
echo "To verify:"
echo "  gcloud secrets versions access latest --secret=coreweave-kubeconfig"
echo "  gcloud secrets versions access latest --secret=oracle-kubeconfig"
echo "  gcloud secrets versions access latest --secret=gke-autopilot-kubeconfig"
