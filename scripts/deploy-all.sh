#!/bin/bash
# QuantumHPC - Complete Deployment Script
# Deploys the entire multi-cloud HPC platform

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Phase 1: Deploy Foundation Layer
deploy_foundation() {
    log_info "=== Phase 1: Deploying Foundation Layer ==="

    # AWS Foundation
    log_info "Deploying AWS foundation..."
    cd infrastructure/foundation/aws
    terraform init
    terraform apply -auto-approve
    AWS_VPC_ID=$(terraform output -raw vpc_id)
    AWS_SUBNET_IDS=$(terraform output -json private_subnet_ids | jq -r '.[]' | tr '\n' ',' | sed 's/,$//')
    cd ../../..

    # GCP Foundation
    log_info "Deploying GCP foundation..."
    cd infrastructure/foundation/gcp
    terraform init
    terraform apply -auto-approve
    GCP_NETWORK=$(terraform output -raw network_name)
    GCP_SUBNET=$(terraform output -raw subnet_name)
    cd ../../..

    # Azure Foundation
    log_info "Deploying Azure foundation..."
    cd infrastructure/foundation/azure
    terraform init
    terraform apply -auto-approve
    AZURE_VNET=$(terraform output -raw vnet_name)
    AZURE_SUBNET=$(terraform output -raw subnet_name)
    cd ../../..

    log_info "✅ Foundation layer deployed"
}

# Phase 2: Deploy Management Cluster
deploy_management_cluster() {
    log_info "=== Phase 2: Deploying Management Cluster ==="

    cd infrastructure/management/terraform
    terraform init
    terraform apply -auto-approve

    MGMT_CLUSTER_NAME=$(terraform output -raw cluster_name)
    OIDC_PROVIDER_ARN=$(terraform output -raw oidc_provider_arn)
    OIDC_ISSUER_URL=$(terraform output -raw cluster_oidc_issuer_url)

    # Configure kubectl
    log_info "Configuring kubectl for management cluster..."
    aws eks update-kubeconfig --name "$MGMT_CLUSTER_NAME" --region us-east-1

    cd ../../..

    log_info "✅ Management cluster deployed"
}

# Phase 3: Install Cluster API
install_cluster_api() {
    log_info "=== Phase 3: Installing Cluster API ==="

    # Install clusterctl
    if ! command -v clusterctl &> /dev/null; then
        log_info "Installing clusterctl..."
        curl -L https://github.com/kubernetes-sigs/cluster-api/releases/download/v1.7.0/clusterctl-$(uname -s)-$(uname -m) -o /tmp/clusterctl
        chmod +x /tmp/clusterctl
        sudo mv /tmp/clusterctl /usr/local/bin/clusterctl
    fi

    # Initialize Cluster API with all providers
    log_info "Initializing Cluster API providers..."
    export AWS_REGION=us-east-1
    export GCP_PROJECT=quantum-prod
    export AZURE_SUBSCRIPTION_ID=<your-subscription-id>

    clusterctl init \
        --infrastructure aws,gcp,azure \
        --wait-providers

    log_info "✅ Cluster API installed"
}

# Phase 4: Create Worker Clusters
create_worker_clusters() {
    log_info "=== Phase 4: Creating Worker Clusters ==="

    # Update Cluster API manifests with actual values
    log_info "Updating worker cluster manifests..."

    # AWS worker
    sed -i.bak "s/vpc-REPLACE_ME/$AWS_VPC_ID/" infrastructure/clusters/aws-worker-1.yaml

    # Apply manifests
    log_info "Creating AWS worker cluster..."
    kubectl apply -f infrastructure/clusters/aws-worker-1.yaml

    log_info "Creating GCP worker cluster..."
    kubectl apply -f infrastructure/clusters/gcp-worker-1.yaml

    log_info "Creating Azure worker cluster..."
    kubectl apply -f infrastructure/clusters/azure-worker-1.yaml

    log_info "Waiting for clusters to be ready (this takes ~15 minutes)..."
    kubectl wait --for=condition=Ready cluster/aws-worker-1 --timeout=20m
    kubectl wait --for=condition=Ready cluster/gcp-worker-1 --timeout=20m
    kubectl wait --for=condition=Ready cluster/azure-worker-1 --timeout=20m

    log_info "✅ Worker clusters created"
}

# Phase 5: Install Flux
install_flux() {
    log_info "=== Phase 5: Installing Flux GitOps ==="

    # Install Flux CLI
    if ! command -v flux &> /dev/null; then
        log_info "Installing Flux CLI..."
        curl -s https://fluxcd.io/install.sh | sudo bash
    fi

    # Bootstrap Flux
    log_info "Bootstrapping Flux..."
    flux bootstrap github \
        --owner=quantumhpc \
        --repository=fleet \
        --branch=main \
        --path=gitops/clusters/management \
        --personal

    log_info "✅ Flux installed"
}

# Phase 6: Deploy Operators
deploy_operators() {
    log_info "=== Phase 6: Deploying Operators (via Flux) ==="

    # Operators will be deployed automatically by Flux
    log_info "Waiting for operators to be ready..."
    sleep 60  # Give Flux time to sync

    # Verify operators
    log_info "Verifying Kueue..."
    kubectl wait --for=condition=Ready pod -l app.kubernetes.io/name=kueue -n kueue-system --timeout=5m

    log_info "Verifying Training Operator..."
    kubectl wait --for=condition=Ready pod -l app.kubernetes.io/name=training-operator -n kubeflow --timeout=5m

    log_info "✅ Operators deployed"
}

# Phase 7: Setup MultiKueue
setup_multikueue() {
    log_info "=== Phase 7: Setting up MultiKueue Federation ==="

    # Get kubeconfigs for worker clusters
    log_info "Extracting worker cluster kubeconfigs..."
    clusterctl get kubeconfig aws-worker-1 > /tmp/aws-worker-1-kubeconfig
    clusterctl get kubeconfig gcp-worker-1 > /tmp/gcp-worker-1-kubeconfig
    clusterctl get kubeconfig azure-worker-1 > /tmp/azure-worker-1-kubeconfig

    # Create secrets
    kubectl create secret generic aws-worker-1-kubeconfig \
        --from-file=kubeconfig=/tmp/aws-worker-1-kubeconfig \
        -n multikueue-system --dry-run=client -o yaml | kubectl apply -f -

    kubectl create secret generic gcp-worker-1-kubeconfig \
        --from-file=kubeconfig=/tmp/gcp-worker-1-kubeconfig \
        -n multikueue-system --dry-run=client -o yaml | kubectl apply -f -

    kubectl create secret generic azure-worker-1-kubeconfig \
        --from-file=kubeconfig=/tmp/azure-worker-1-kubeconfig \
        -n multikueue-system --dry-run=client -o yaml | kubectl apply -f -

    # Apply MultiKueue manager
    kubectl apply -f gitops/multikueue/manager.yaml

    log_info "✅ MultiKueue federation setup complete"
}

# Main deployment flow
main() {
    log_info "🚀 QuantumHPC Multi-Cloud Deployment Starting..."

    deploy_foundation
    deploy_management_cluster
    install_cluster_api
    create_worker_clusters
    install_flux
    deploy_operators
    setup_multikueue

    log_info ""
    log_info "🎉 Deployment Complete!"
    log_info ""
    log_info "Next steps:"
    log_info "1. Test job submission: quantum submit examples/pytorch_train.sh"
    log_info "2. Check cluster status: quantum clusters list"
    log_info "3. View cost tracking: quantum cost --customer <customer-id>"
    log_info ""
    log_info "Dashboard URLs:"
    log_info "  - Grafana: http://grafana.quantum.local"
    log_info "  - Prometheus: http://prometheus.quantum.local"
    log_info ""
}

main "$@"
