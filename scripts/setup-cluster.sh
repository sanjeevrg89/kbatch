#!/bin/bash
# QuantumHPC - Multi-Cloud Cluster Setup Script
# Supports: AWS EKS, Azure AKS, Google GKE

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Logo
echo -e "${BLUE}"
cat << 'EOF'
  ___                   _               _   _ ____   ____
 / _ \ _   _  __ _ _ __ | |_ _   _ _ __ | | | |  _ \ / ___|
| | | | | | |/ _` | '_ \| __| | | | '_ \| |_| | |_) | |
| |_| | |_| | (_| | | | | |_| |_| | | | |  _  |  __/| |___
 \__\_\\__,_|\__,_|_| |_|\__|\__,_|_| |_|_| |_|_|    \____|

        Quantum leap in cloud HPC
EOF
echo -e "${NC}"

# Parse arguments
PROVIDER=""
ENVIRONMENT="dev"
CLUSTER_NAME="quantum"
REGION=""
AUTO_APPROVE=false

usage() {
    echo "Usage: $0 --provider <aws|azure|gcp> [options]"
    echo ""
    echo "Options:"
    echo "  --provider       Cloud provider (aws, azure, gcp) [required]"
    echo "  --environment    Environment (dev, staging, prod) [default: dev]"
    echo "  --cluster-name   Cluster name [default: quantum]"
    echo "  --region         Cloud region [default: provider-specific]"
    echo "  --auto-approve   Auto-approve Terraform changes"
    echo "  --help           Show this help message"
    echo ""
    echo "Examples:"
    echo "  $0 --provider aws --region us-east-1"
    echo "  $0 --provider azure --region eastus --environment prod"
    echo "  $0 --provider gcp --region us-central1"
    exit 1
}

while [[ $# -gt 0 ]]; do
    case $1 in
        --provider)
            PROVIDER="$2"
            shift 2
            ;;
        --environment)
            ENVIRONMENT="$2"
            shift 2
            ;;
        --cluster-name)
            CLUSTER_NAME="$2"
            shift 2
            ;;
        --region)
            REGION="$2"
            shift 2
            ;;
        --auto-approve)
            AUTO_APPROVE=true
            shift
            ;;
        --help)
            usage
            ;;
        *)
            echo -e "${RED}Unknown option: $1${NC}"
            usage
            ;;
    esac
done

# Validate provider
if [ -z "$PROVIDER" ]; then
    echo -e "${RED}Error: --provider is required${NC}"
    usage
fi

if [[ ! "$PROVIDER" =~ ^(aws|azure|gcp)$ ]]; then
    echo -e "${RED}Error: Provider must be aws, azure, or gcp${NC}"
    usage
fi

# Set default regions
if [ -z "$REGION" ]; then
    case $PROVIDER in
        aws)
            REGION="us-east-1"
            ;;
        azure)
            REGION="eastus"
            ;;
        gcp)
            REGION="us-central1"
            ;;
    esac
fi

echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}QuantumHPC Cluster Setup${NC}"
echo -e "${GREEN}========================================${NC}"
echo -e "Provider:    ${BLUE}$PROVIDER${NC}"
echo -e "Environment: ${BLUE}$ENVIRONMENT${NC}"
echo -e "Cluster:     ${BLUE}$CLUSTER_NAME${NC}"
echo -e "Region:      ${BLUE}$REGION${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""

# Check prerequisites
check_prerequisites() {
    echo -e "${YELLOW}Checking prerequisites...${NC}"

    # Terraform
    if ! command -v terraform &> /dev/null; then
        echo -e "${RED}Error: terraform not found. Install from https://www.terraform.io/${NC}"
        exit 1
    fi
    echo -e "${GREEN}✓${NC} Terraform $(terraform version -json | jq -r '.terraform_version')"

    # kubectl
    if ! command -v kubectl &> /dev/null; then
        echo -e "${RED}Error: kubectl not found. Install from https://kubernetes.io/${NC}"
        exit 1
    fi
    echo -e "${GREEN}✓${NC} kubectl $(kubectl version --client -o json | jq -r '.clientVersion.gitVersion')"

    # Helm
    if ! command -v helm &> /dev/null; then
        echo -e "${RED}Error: helm not found. Install from https://helm.sh/${NC}"
        exit 1
    fi
    echo -e "${GREEN}✓${NC} Helm $(helm version --short)"

    # Provider-specific CLIs
    case $PROVIDER in
        aws)
            if ! command -v aws &> /dev/null; then
                echo -e "${RED}Error: aws CLI not found. Install from https://aws.amazon.com/cli/${NC}"
                exit 1
            fi
            echo -e "${GREEN}✓${NC} AWS CLI $(aws --version | awk '{print $1}')"
            ;;
        azure)
            if ! command -v az &> /dev/null; then
                echo -e "${RED}Error: az CLI not found. Install from https://docs.microsoft.com/cli/azure/${NC}"
                exit 1
            fi
            echo -e "${GREEN}✓${NC} Azure CLI $(az version -o json | jq -r '.\"azure-cli\"')"
            ;;
        gcp)
            if ! command -v gcloud &> /dev/null; then
                echo -e "${RED}Error: gcloud CLI not found. Install from https://cloud.google.com/sdk${NC}"
                exit 1
            fi
            echo -e "${GREEN}✓${NC} gcloud $(gcloud version --format=json | jq -r '.\"Google Cloud SDK\"')"
            ;;
    esac

    echo ""
}

# Initialize Terraform
init_terraform() {
    echo -e "${YELLOW}Initializing Terraform...${NC}"

    cd "../infrastructure/$PROVIDER"

    terraform init -upgrade

    echo -e "${GREEN}✓${NC} Terraform initialized"
    echo ""
}

# Plan infrastructure
plan_infrastructure() {
    echo -e "${YELLOW}Planning infrastructure changes...${NC}"

    terraform plan \
        -var="region=$REGION" \
        -var="environment=$ENVIRONMENT" \
        -var="cluster_name=$CLUSTER_NAME" \
        -out=tfplan

    echo ""
}

# Apply infrastructure
apply_infrastructure() {
    echo -e "${YELLOW}Creating infrastructure...${NC}"
    echo -e "${RED}This will create real cloud resources and incur costs!${NC}"
    echo ""

    if [ "$AUTO_APPROVE" = true ]; then
        terraform apply tfplan
    else
        read -p "Continue? (yes/no): " confirm
        if [ "$confirm" != "yes" ]; then
            echo -e "${YELLOW}Aborted.${NC}"
            exit 0
        fi
        terraform apply tfplan
    fi

    echo -e "${GREEN}✓${NC} Infrastructure created"
    echo ""
}

# Configure kubectl
configure_kubectl() {
    echo -e "${YELLOW}Configuring kubectl...${NC}"

    case $PROVIDER in
        aws)
            aws eks update-kubeconfig \
                --region "$REGION" \
                --name "${CLUSTER_NAME}-${ENVIRONMENT}"
            ;;
        azure)
            az aks get-credentials \
                --resource-group "${CLUSTER_NAME}-${ENVIRONMENT}-rg" \
                --name "${CLUSTER_NAME}-${ENVIRONMENT}" \
                --overwrite-existing
            ;;
        gcp)
            gcloud container clusters get-credentials \
                "${CLUSTER_NAME}-${ENVIRONMENT}" \
                --region "$REGION"
            ;;
    esac

    echo -e "${GREEN}✓${NC} kubectl configured"
    echo ""
}

# Verify cluster
verify_cluster() {
    echo -e "${YELLOW}Verifying cluster...${NC}"

    echo "Nodes:"
    kubectl get nodes

    echo ""
    echo "Operators:"
    kubectl get pods -n kueue-system -l app.kubernetes.io/name=kueue
    kubectl get pods -n kubeflow -l app.kubernetes.io/name=training-operator
    kubectl get pods -n kuberay-system -l app.kubernetes.io/name=kuberay

    echo ""
    echo -e "${GREEN}✓${NC} Cluster verified"
}

# Create sample Kueue configuration
create_kueue_config() {
    echo -e "${YELLOW}Creating Kueue configuration...${NC}"

    cat <<EOF | kubectl apply -f -
apiVersion: kueue.x-k8s.io/v1beta1
kind: ResourceFlavor
metadata:
  name: gpu-a100
spec:
  nodeLabels:
    quantum.io/gpu-type: a100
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
    - name: gpu-a100
      resources:
      - name: "cpu"
        nominalQuota: 1000
      - name: "memory"
        nominalQuota: 4000Gi
      - name: "nvidia.com/gpu"
        nominalQuota: 160
---
apiVersion: kueue.x-k8s.io/v1beta1
kind: LocalQueue
metadata:
  name: gpu-queue
  namespace: default
spec:
  clusterQueue: cluster-queue
EOF

    echo -e "${GREEN}✓${NC} Kueue configured"
    echo ""
}

# Main execution
main() {
    check_prerequisites
    init_terraform
    plan_infrastructure
    apply_infrastructure
    configure_kubectl
    verify_cluster
    create_kueue_config

    echo -e "${GREEN}========================================${NC}"
    echo -e "${GREEN}Cluster setup complete!${NC}"
    echo -e "${GREEN}========================================${NC}"
    echo ""
    echo -e "Next steps:"
    echo -e "  1. Test job submission: ${BLUE}quantum submit test/fixtures/pytorch_train.sh${NC}"
    echo -e "  2. Monitor jobs: ${BLUE}kubectl get pytorchjobs -w${NC}"
    echo -e "  3. View dashboard: ${BLUE}kubectl port-forward -n monitoring svc/prometheus-grafana 3000:80${NC}"
    echo ""
}

main
