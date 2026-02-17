#!/bin/bash
set -euo pipefail

# QuantumHPC Production Deployment Script
# Deploys complete multi-region infrastructure with HA

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PRIMARY_REGION="us-east-1"
SECONDARY_REGION="us-west-2"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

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

check_prerequisites() {
    log_info "Checking prerequisites..."

    # Check AWS CLI
    if ! command -v aws &> /dev/null; then
        log_error "AWS CLI not found. Please install it."
        exit 1
    fi

    # Check Terraform
    if ! command -v terraform &> /dev/null; then
        log_error "Terraform not found. Please install it."
        exit 1
    fi

    # Check kubectl
    if ! command -v kubectl &> /dev/null; then
        log_error "kubectl not found. Please install it."
        exit 1
    fi

    # Check Helm
    if ! command -v helm &> /dev/null; then
        log_error "Helm not found. Please install it."
        exit 1
    fi

    # Check AWS credentials
    if ! aws sts get-caller-identity &> /dev/null; then
        log_error "AWS credentials not configured properly."
        exit 1
    fi

    log_success "All prerequisites met!"
}

deploy_global_resources() {
    log_info "Deploying global resources..."

    cd "$SCRIPT_DIR/global"

    # Initialize Terraform (skip backend since we create it first)
    terraform init -backend=false

    # Create S3 bucket and DynamoDB table for state
    log_info "Creating Terraform state backend..."
    terraform apply -auto-approve \
        -target=aws_s3_bucket.terraform_state \
        -target=aws_s3_bucket_versioning.terraform_state \
        -target=aws_dynamodb_table.terraform_locks \
        -target=aws_kms_key.terraform

    # Reinitialize with backend
    terraform init -reconfigure

    # Deploy all global resources
    log_info "Deploying Route53, CloudFront, Global Accelerator..."
    terraform apply -auto-approve

    # Save outputs
    terraform output -json > "$SCRIPT_DIR/global-outputs.json"

    log_success "Global resources deployed!"
}

deploy_primary_region() {
    log_info "Deploying primary region ($PRIMARY_REGION)..."

    cd "$SCRIPT_DIR/us-east-1"

    terraform init
    terraform plan -out=tfplan

    log_warning "Review the plan above. Press Enter to continue or Ctrl+C to abort..."
    read

    terraform apply tfplan

    # Save outputs
    terraform output -json > "$SCRIPT_DIR/primary-outputs.json"

    # Configure kubectl
    local cluster_name=$(terraform output -raw cluster_name)
    aws eks update-kubeconfig --region $PRIMARY_REGION --name $cluster_name

    log_success "Primary region deployed!"
}

deploy_secondary_region() {
    log_info "Deploying secondary region ($SECONDARY_REGION)..."

    cd "$SCRIPT_DIR/us-west-2"

    # Get primary RDS ARN
    cd "$SCRIPT_DIR/us-east-1"
    local primary_rds_arn=$(terraform output -raw rds_endpoint | cut -d':' -f1-6)

    cd "$SCRIPT_DIR/us-west-2"

    # Create terraform.tfvars with primary RDS ARN
    cat > terraform.tfvars <<EOF
primary_rds_arn = "$primary_rds_arn"
EOF

    terraform init
    terraform plan -out=tfplan

    log_warning "Review the plan above. Press Enter to continue or Ctrl+C to abort..."
    read

    terraform apply tfplan

    # Save outputs
    terraform output -json > "$SCRIPT_DIR/secondary-outputs.json"

    log_success "Secondary region deployed!"
}

setup_kubernetes_operators() {
    local region=$1
    local cluster_name=$2

    log_info "Setting up Kubernetes operators in $region..."

    # Configure kubectl
    aws eks update-kubeconfig --region $region --name $cluster_name

    # Install Kueue
    log_info "Installing Kueue..."
    kubectl apply --server-side -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.14.0/manifests.yaml

    # Install Training Operator
    log_info "Installing Training Operator..."
    kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.8.0"

    # Install KubeRay Operator
    log_info "Installing KubeRay..."
    helm repo add kuberay https://ray-project.github.io/kuberay-helm/
    helm repo update
    helm install kuberay-operator kuberay/kuberay-operator --version 1.1.1 \
        --create-namespace --namespace kuberay-system

    # Install Spark Operator
    log_info "Installing Spark Operator..."
    helm repo add spark-operator https://kubeflow.github.io/spark-operator
    helm repo update
    helm install spark-operator spark-operator/spark-operator \
        --create-namespace --namespace spark-operator \
        --set webhook.enable=true

    # Install Dask Operator
    log_info "Installing Dask Operator..."
    helm repo add dask https://helm.dask.org/
    helm repo update
    helm install dask-operator dask/dask-kubernetes-operator \
        --create-namespace --namespace dask-operator

    # Install MPI Operator
    log_info "Installing MPI Operator..."
    kubectl apply -f https://raw.githubusercontent.com/kubeflow/mpi-operator/master/deploy/v2beta1/mpi-operator.yaml

    # Install NVIDIA GPU Operator (if GPU nodes exist)
    log_info "Installing NVIDIA GPU Operator..."
    helm repo add nvidia https://helm.ngc.nvidia.com/nvidia
    helm repo update
    helm install --wait --generate-name \
        -n gpu-operator --create-namespace \
        nvidia/gpu-operator \
        --set driver.enabled=false  # Using Bottlerocket GPU AMI

    log_success "Kubernetes operators installed!"
}

setup_monitoring() {
    local region=$1
    local cluster_name=$2

    log_info "Setting up monitoring in $region..."

    # Configure kubectl
    aws eks update-kubeconfig --region $region --name $cluster_name

    # Create namespaces
    kubectl apply -f "$SCRIPT_DIR/kubernetes/namespace.yaml"

    # Install Prometheus & Grafana
    log_info "Installing Prometheus & Grafana..."
    helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
    helm repo update

    helm install prometheus prometheus-community/kube-prometheus-stack \
        -n monitoring \
        -f "$SCRIPT_DIR/monitoring/prometheus-values.yaml" \
        --wait

    # Install Loki for logs
    log_info "Installing Loki..."
    helm repo add grafana https://grafana.github.io/helm-charts
    helm install loki grafana/loki-stack \
        -n monitoring \
        --set grafana.enabled=false

    # Get Grafana password
    local grafana_password=$(kubectl get secret -n monitoring prometheus-grafana \
        -o jsonpath="{.data.admin-password}" | base64 --decode)

    log_success "Monitoring deployed!"
    log_info "Grafana admin password: $grafana_password"
}

deploy_quantumhpc_app() {
    local region=$1
    local cluster_name=$2

    log_info "Deploying QuantumHPC application in $region..."

    # Configure kubectl
    aws eks update-kubeconfig --region $region --name $cluster_name

    # Get infrastructure outputs
    local outputs_file="$SCRIPT_DIR/primary-outputs.json"
    if [ "$region" == "$SECONDARY_REGION" ]; then
        outputs_file="$SCRIPT_DIR/secondary-outputs.json"
    fi

    local rds_endpoint=$(jq -r '.rds_endpoint.value' $outputs_file)
    local redis_endpoint=$(jq -r '.redis_endpoint.value' $outputs_file)
    local fsx_dns=$(jq -r '.fsx_dns_name.value' $outputs_file)

    # Create ConfigMap with endpoints
    kubectl create configmap quantum-api-config \
        -n quantum-api \
        --from-literal=rds_endpoint=$rds_endpoint \
        --from-literal=redis_endpoint=$redis_endpoint \
        --from-literal=fsx_dns=$fsx_dns \
        --dry-run=client -o yaml | kubectl apply -f -

    # Deploy API
    kubectl apply -f "$SCRIPT_DIR/kubernetes/api-deployment.yaml"

    # Wait for deployment
    kubectl rollout status deployment/quantum-api -n quantum-api --timeout=5m

    log_success "QuantumHPC application deployed!"
}

run_health_checks() {
    log_info "Running health checks..."

    # Check primary cluster
    log_info "Checking primary cluster..."
    aws eks update-kubeconfig --region $PRIMARY_REGION --name quantum-prod-primary
    kubectl get nodes
    kubectl get pods -A

    # Check API health
    local api_pod=$(kubectl get pod -n quantum-api -l app=quantum-api -o jsonpath='{.items[0].metadata.name}')
    kubectl exec -n quantum-api $api_pod -- curl -s http://localhost:8080/health/live

    log_success "Health checks passed!"
}

print_summary() {
    log_success "==================================================================="
    log_success "QuantumHPC Production Infrastructure Deployed Successfully!"
    log_success "==================================================================="

    echo ""
    log_info "Global Resources:"
    echo "  - Route53 Zone: $(jq -r '.route53_zone_id.value' $SCRIPT_DIR/global-outputs.json)"
    echo "  - API Endpoint: $(jq -r '.api_endpoint.value' $SCRIPT_DIR/global-outputs.json)"
    echo "  - CDN Endpoint: $(jq -r '.cdn_endpoint.value' $SCRIPT_DIR/global-outputs.json)"

    echo ""
    log_info "Primary Region ($PRIMARY_REGION):"
    echo "  - Cluster: $(jq -r '.cluster_name.value' $SCRIPT_DIR/primary-outputs.json)"
    echo "  - RDS: $(jq -r '.rds_endpoint.value' $SCRIPT_DIR/primary-outputs.json)"
    echo "  - Redis: $(jq -r '.redis_endpoint.value' $SCRIPT_DIR/primary-outputs.json)"

    echo ""
    log_info "Secondary Region ($SECONDARY_REGION):"
    echo "  - Cluster: $(jq -r '.cluster_name.value' $SCRIPT_DIR/secondary-outputs.json)"
    echo "  - RDS Replica: $(jq -r '.rds_endpoint.value' $SCRIPT_DIR/secondary-outputs.json)"

    echo ""
    log_info "Next Steps:"
    echo "  1. Configure DNS: Point your domain to Route53 nameservers"
    echo "  2. Access Grafana: kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80"
    echo "  3. Submit test job: quantum submit test-job.sh"
    echo "  4. Monitor: https://grafana.quantumhpc.io"

    echo ""
    log_success "Deployment complete! 🚀"
}

# Main execution
main() {
    log_info "Starting QuantumHPC Production Deployment..."
    echo ""

    check_prerequisites

    # Deploy in order
    deploy_global_resources
    deploy_primary_region
    deploy_secondary_region

    # Setup Kubernetes in both regions
    setup_kubernetes_operators "$PRIMARY_REGION" "quantum-prod-primary"
    setup_kubernetes_operators "$SECONDARY_REGION" "quantum-prod-secondary"

    setup_monitoring "$PRIMARY_REGION" "quantum-prod-primary"
    setup_monitoring "$SECONDARY_REGION" "quantum-prod-secondary"

    deploy_quantumhpc_app "$PRIMARY_REGION" "quantum-prod-primary"
    deploy_quantumhpc_app "$SECONDARY_REGION" "quantum-prod-secondary"

    run_health_checks

    print_summary
}

# Run main function
main "$@"
