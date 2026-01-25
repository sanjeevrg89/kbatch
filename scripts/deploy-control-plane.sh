#!/bin/bash
# QuantumHPC Control Plane Deployment Script
# Deploys the complete control plane to GKE

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Configuration
PROJECT_ID=${GCP_PROJECT_ID:-""}
REGION=${GCP_REGION:-"us-central1"}
CLUSTER_NAME="quantumhpc-control"

# Functions
print_header() {
    echo -e "${GREEN}===================================${NC}"
    echo -e "${GREEN}$1${NC}"
    echo -e "${GREEN}===================================${NC}"
}

print_info() {
    echo -e "${YELLOW}ℹ️  $1${NC}"
}

print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

check_prerequisites() {
    print_header "Checking Prerequisites"

    # Check gcloud
    if ! command -v gcloud &> /dev/null; then
        print_error "gcloud CLI not found. Please install: https://cloud.google.com/sdk/docs/install"
        exit 1
    fi
    print_success "gcloud CLI found"

    # Check terraform
    if ! command -v terraform &> /dev/null; then
        print_error "Terraform not found. Please install: https://www.terraform.io/downloads"
        exit 1
    fi
    print_success "Terraform found"

    # Check kubectl
    if ! command -v kubectl &> /dev/null; then
        print_error "kubectl not found. Please install: https://kubernetes.io/docs/tasks/tools/"
        exit 1
    fi
    print_success "kubectl found"

    # Check project ID
    if [ -z "$PROJECT_ID" ]; then
        print_error "GCP_PROJECT_ID not set. Export GCP_PROJECT_ID or pass as argument."
        exit 1
    fi
    print_success "GCP Project ID: $PROJECT_ID"
}

authenticate_gcp() {
    print_header "Authenticating with GCP"

    gcloud config set project "$PROJECT_ID"
    print_success "Set GCP project to $PROJECT_ID"

    # Enable required APIs
    print_info "Enabling required GCP APIs..."
    gcloud services enable \
        container.googleapis.com \
        sqladmin.googleapis.com \
        redis.googleapis.com \
        secretmanager.googleapis.com \
        compute.googleapis.com \
        servicenetworking.googleapis.com

    print_success "GCP APIs enabled"
}

deploy_infrastructure() {
    print_header "Deploying Infrastructure with Terraform"

    cd infrastructure/control-plane-gke

    # Initialize Terraform
    print_info "Initializing Terraform..."
    terraform init

    # Validate configuration
    print_info "Validating Terraform configuration..."
    terraform validate

    # Create terraform.tfvars if it doesn't exist
    if [ ! -f terraform.tfvars ]; then
        print_info "Creating terraform.tfvars..."
        cat > terraform.tfvars <<EOF
project_id = "$PROJECT_ID"
region     = "$REGION"
environment = "prod"
EOF
    fi

    # Plan
    print_info "Creating Terraform plan..."
    terraform plan -out=tfplan

    # Apply
    print_info "Applying Terraform configuration..."
    terraform apply tfplan

    # Save outputs
    terraform output -json > outputs.json
    print_success "Infrastructure deployed successfully"

    cd ../..
}

configure_kubectl() {
    print_header "Configuring kubectl"

    print_info "Getting GKE credentials..."
    gcloud container clusters get-credentials "$CLUSTER_NAME" \
        --region "$REGION" \
        --project "$PROJECT_ID"

    print_success "kubectl configured"

    # Verify connection
    kubectl cluster-info
}

upload_secrets() {
    print_header "Uploading Secrets"

    # Get database password from Secret Manager
    print_info "Fetching database password from Secret Manager..."
    DB_PASSWORD=$(gcloud secrets versions access latest --secret="quantum-db-password")

    # Create Kubernetes secret
    print_info "Creating Kubernetes secrets..."
    kubectl create secret generic quantum-db-credentials \
        --from-literal=password="$DB_PASSWORD" \
        --dry-run=client -o yaml | kubectl apply -f -

    print_success "Secrets uploaded"
}

update_manifests() {
    print_header "Updating Kubernetes Manifests"

    # Get infrastructure outputs
    cd infrastructure/control-plane-gke
    REDIS_HOST=$(terraform output -raw redis_host)
    DB_INSTANCE=$(terraform output -raw database_connection_name)
    cd ../..

    # Update ConfigMap
    print_info "Updating ConfigMap with infrastructure details..."
    sed -i.bak "s/REDIS_HOST/$REDIS_HOST/g" k8s/configmap.yaml
    sed -i.bak "s/PROJECT_ID/$PROJECT_ID/g" k8s/configmap.yaml
    sed -i.bak "s/PROJECT_ID/$PROJECT_ID/g" k8s/serviceaccounts.yaml
    sed -i.bak "s/PROJECT_ID/$PROJECT_ID/g" k8s/api-server.yaml
    sed -i.bak "s/PROJECT_ID/$PROJECT_ID/g" k8s/orchestration-controller.yaml
    sed -i.bak "s/PROJECT_ID/$PROJECT_ID/g" k8s/status-sync.yaml
    sed -i.bak "s/PROJECT_ID:REGION:INSTANCE_NAME/$DB_INSTANCE/g" k8s/api-server.yaml
    sed -i.bak "s/PROJECT_ID:REGION:INSTANCE_NAME/$DB_INSTANCE/g" k8s/orchestration-controller.yaml
    sed -i.bak "s/PROJECT_ID:REGION:INSTANCE_NAME/$DB_INSTANCE/g" k8s/status-sync.yaml

    # Clean up backup files
    find k8s -name "*.bak" -delete

    print_success "Manifests updated"
}

build_images() {
    print_header "Building Docker Images"

    # Configure Docker for GCR
    print_info "Configuring Docker for GCR..."
    gcloud auth configure-docker gcr.io

    # Build and push images
    for service in api controller status-sync; do
        print_info "Building quantum-$service..."
        docker build \
            -t "gcr.io/$PROJECT_ID/quantum-$service:latest" \
            -f "Dockerfile.$service" \
            .

        print_info "Pushing quantum-$service..."
        docker push "gcr.io/$PROJECT_ID/quantum-$service:latest"
    done

    print_success "Docker images built and pushed"
}

deploy_kubernetes() {
    print_header "Deploying to Kubernetes"

    # Deploy in order
    print_info "Deploying namespace..."
    kubectl apply -f k8s/namespace.yaml

    print_info "Deploying ConfigMap..."
    kubectl apply -f k8s/configmap.yaml

    print_info "Deploying ServiceAccounts..."
    kubectl apply -f k8s/serviceaccounts.yaml

    print_info "Deploying API Server..."
    kubectl apply -f k8s/api-server.yaml

    print_info "Deploying Orchestration Controller..."
    kubectl apply -f k8s/orchestration-controller.yaml

    print_info "Deploying Status Sync..."
    kubectl apply -f k8s/status-sync.yaml

    print_success "Kubernetes resources deployed"
}

wait_for_rollout() {
    print_header "Waiting for Rollout"

    print_info "Waiting for API Server..."
    kubectl rollout status deployment/quantum-api --timeout=5m

    print_info "Waiting for Controller..."
    kubectl rollout status deployment/quantum-controller --timeout=5m

    print_info "Waiting for Status Sync..."
    kubectl rollout status deployment/quantum-status-sync --timeout=5m

    print_success "All deployments rolled out successfully"
}

deploy_monitoring() {
    print_header "Deploying Monitoring Stack"

    print_info "Deploying Prometheus..."
    kubectl apply -f k8s/monitoring/prometheus.yaml

    print_info "Deploying Grafana..."
    kubectl apply -f k8s/monitoring/grafana.yaml

    print_success "Monitoring stack deployed"
}

verify_deployment() {
    print_header "Verifying Deployment"

    echo ""
    echo "=== Pods ==="
    kubectl get pods

    echo ""
    echo "=== Services ==="
    kubectl get svc

    echo ""
    echo "=== API Server Details ==="
    API_IP=$(kubectl get svc quantum-api -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
    echo "API Server IP: $API_IP"

    echo ""
    echo "=== Grafana Details ==="
    GRAFANA_IP=$(kubectl get svc grafana -o jsonpath='{.status.loadBalancer.ingress[0].ip}')
    echo "Grafana IP: $GRAFANA_IP"

    print_success "Deployment verification complete"
}

print_summary() {
    print_header "Deployment Summary"

    API_IP=$(kubectl get svc quantum-api -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null || echo "pending...")
    GRAFANA_IP=$(kubectl get svc grafana -o jsonpath='{.status.loadBalancer.ingress[0].ip}' 2>/dev/null || echo "pending...")

    cat << EOF

🎉 QuantumHPC Control Plane Deployed Successfully!

📍 Endpoints:
   API Server:  http://$API_IP
   Grafana UI:  http://$GRAFANA_IP

📝 Next Steps:
   1. Upload kubeconfigs to Secret Manager:
      - coreweave-kubeconfig
      - oracle-kubeconfig
      - gke-autopilot-kubeconfig

   2. Configure Grafana:
      - Login with admin credentials
      - Import dashboards from k8s/monitoring/dashboards/

   3. Test the API:
      curl http://$API_IP/health

   4. Monitor logs:
      kubectl logs -f deployment/quantum-api
      kubectl logs -f deployment/quantum-controller
      kubectl logs -f deployment/quantum-status-sync

🔍 View resources:
   kubectl get all
   kubectl get pods -w

📊 Access Grafana:
   Default credentials: admin / (check k8s/monitoring/grafana.yaml)

EOF
}

# Main execution
main() {
    echo ""
    print_header "QuantumHPC Control Plane Deployment"
    echo ""

    check_prerequisites
    authenticate_gcp
    deploy_infrastructure
    configure_kubectl
    upload_secrets
    update_manifests
    build_images
    deploy_kubernetes
    wait_for_rollout
    deploy_monitoring
    verify_deployment
    print_summary

    print_success "🚀 Deployment complete!"
}

# Parse arguments
if [ $# -gt 0 ]; then
    PROJECT_ID=$1
fi

# Run main function
main
