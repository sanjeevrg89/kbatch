#!/bin/bash
set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}======================================${NC}"
echo -e "${GREEN}Cilium Cluster Mesh Setup${NC}"
echo -e "${GREEN}======================================${NC}"
echo

# Check prerequisites
echo -e "${YELLOW}Checking prerequisites...${NC}"

if ! command -v kubectl &> /dev/null; then
    echo -e "${RED}kubectl not found. Please install kubectl.${NC}"
    exit 1
fi

if ! command -v helm &> /dev/null; then
    echo -e "${RED}helm not found. Please install helm.${NC}"
    exit 1
fi

# Check for required contexts
REQUIRED_CONTEXTS=("management" "aws-worker-1" "gcp-worker-1")
for ctx in "${REQUIRED_CONTEXTS[@]}"; do
    if ! kubectl config get-contexts "$ctx" &> /dev/null; then
        echo -e "${RED}Required context '$ctx' not found in kubeconfig${NC}"
        echo "Available contexts:"
        kubectl config get-contexts -o name
        exit 1
    fi
done

echo -e "${GREEN}✓ All prerequisites met${NC}"
echo

# Function to install Cilium in a cluster
install_cilium() {
    local CONTEXT=$1
    local CLUSTER_NAME=$2
    local CLUSTER_ID=$3
    local POD_CIDR=$4

    echo -e "${YELLOW}Installing Cilium in ${CLUSTER_NAME}...${NC}"

    kubectl config use-context "$CONTEXT"

    # Add Cilium repo
    helm repo add cilium https://helm.cilium.io/ 2>/dev/null || true
    helm repo update

    # Check if Cilium is already installed
    if helm status cilium -n kube-system &> /dev/null; then
        echo -e "${YELLOW}Cilium already installed in ${CLUSTER_NAME}, upgrading...${NC}"
        helm upgrade cilium cilium/cilium --version 1.16.7 \
            --namespace kube-system \
            --reuse-values \
            --set cluster.name="$CLUSTER_NAME" \
            --set cluster.id="$CLUSTER_ID" \
            --set clustermesh.useAPIServer=true \
            --set clustermesh.apiserver.service.type=LoadBalancer
    else
        helm install cilium cilium/cilium --version 1.16.7 \
            --namespace kube-system \
            --set cluster.name="$CLUSTER_NAME" \
            --set cluster.id="$CLUSTER_ID" \
            --set ipam.mode=kubernetes \
            --set ipam.operator.clusterPoolIPv4PodCIDRList="{$POD_CIDR}" \
            --set tunnel=vxlan \
            --set clustermesh.useAPIServer=true \
            --set clustermesh.apiserver.service.type=LoadBalancer \
            --set kubeProxyReplacement=true
    fi

    # Wait for Cilium to be ready
    echo -e "${YELLOW}Waiting for Cilium to be ready...${NC}"
    kubectl wait --for=condition=ready pod -l k8s-app=cilium -n kube-system --timeout=300s

    echo -e "${GREEN}✓ Cilium installed in ${CLUSTER_NAME}${NC}"
    echo
}

# Install Cilium in all clusters
install_cilium "management" "management" "1" "10.0.128.0/17"
install_cilium "aws-worker-1" "aws-worker-1" "2" "10.1.128.0/17"
install_cilium "gcp-worker-1" "gcp-worker-1" "3" "10.2.128.0/17"

# Install Cilium CLI
echo -e "${YELLOW}Installing Cilium CLI...${NC}"
if ! command -v cilium &> /dev/null; then
    CILIUM_CLI_VERSION=$(curl -s https://raw.githubusercontent.com/cilium/cilium-cli/main/stable.txt)
    CLI_ARCH=amd64
    if [[ "$(uname -m)" == "aarch64" || "$(uname -m)" == "arm64" ]]; then
        CLI_ARCH=arm64
    fi

    curl -L --fail --remote-name-all https://github.com/cilium/cilium-cli/releases/download/${CILIUM_CLI_VERSION}/cilium-$(uname -s | tr '[:upper:]' '[:lower:]')-${CLI_ARCH}.tar.gz{,.sha256sum}
    sha256sum --check cilium-$(uname -s | tr '[:upper:]' '[:lower:]')-${CLI_ARCH}.tar.gz.sha256sum
    sudo tar xzvfC cilium-$(uname -s | tr '[:upper:]' '[:lower:]')-${CLI_ARCH}.tar.gz /usr/local/bin
    rm cilium-$(uname -s | tr '[:upper:]' '[:lower:]')-${CLI_ARCH}.tar.gz{,.sha256sum}

    echo -e "${GREEN}✓ Cilium CLI installed${NC}"
else
    echo -e "${GREEN}✓ Cilium CLI already installed${NC}"
fi
echo

# Enable cluster mesh on all clusters
echo -e "${YELLOW}Enabling cluster mesh...${NC}"

for ctx in "${REQUIRED_CONTEXTS[@]}"; do
    kubectl config use-context "$ctx"
    echo -e "${YELLOW}Enabling mesh on $ctx...${NC}"
    cilium clustermesh enable --wait
    echo -e "${GREEN}✓ Mesh enabled on $ctx${NC}"
done

echo

# Connect clusters
echo -e "${YELLOW}Connecting clusters...${NC}"

# Management <-> AWS
echo -e "${YELLOW}Connecting management <-> aws-worker-1...${NC}"
kubectl config use-context management
cilium clustermesh connect --context management --destination-context aws-worker-1 --wait

# Management <-> GCP
echo -e "${YELLOW}Connecting management <-> gcp-worker-1...${NC}"
cilium clustermesh connect --context management --destination-context gcp-worker-1 --wait

# AWS <-> GCP (direct for optimal performance)
echo -e "${YELLOW}Connecting aws-worker-1 <-> gcp-worker-1...${NC}"
kubectl config use-context aws-worker-1
cilium clustermesh connect --context aws-worker-1 --destination-context gcp-worker-1 --wait

echo -e "${GREEN}✓ All clusters connected${NC}"
echo

# Verify cluster mesh
echo -e "${YELLOW}Verifying cluster mesh status...${NC}"
echo

for ctx in "${REQUIRED_CONTEXTS[@]}"; do
    echo -e "${YELLOW}Status for $ctx:${NC}"
    kubectl config use-context "$ctx"
    cilium clustermesh status
    echo
done

# Test connectivity
echo -e "${YELLOW}Testing cross-cluster connectivity...${NC}"
echo

# Deploy test pods
kubectl config use-context aws-worker-1
kubectl run test-aws --image=nicolaka/netshoot --command -- sleep 3600 --restart=Never 2>/dev/null || true

kubectl config use-context gcp-worker-1
kubectl run test-gcp --image=nicolaka/netshoot --command -- sleep 3600 --restart=Never 2>/dev/null || true

# Wait for pods to be ready
echo -e "${YELLOW}Waiting for test pods to be ready...${NC}"
kubectl config use-context aws-worker-1
kubectl wait --for=condition=ready pod test-aws --timeout=120s

kubectl config use-context gcp-worker-1
kubectl wait --for=condition=ready pod test-gcp --timeout=120s

# Get IPs
AWS_POD_IP=$(kubectl config use-context aws-worker-1 && kubectl get pod test-aws -o jsonpath='{.status.podIP}')
GCP_POD_IP=$(kubectl config use-context gcp-worker-1 && kubectl get pod test-gcp -o jsonpath='{.status.podIP}')

echo -e "${GREEN}Test pod IPs:${NC}"
echo "  AWS: $AWS_POD_IP"
echo "  GCP: $GCP_POD_IP"
echo

# Test ping from AWS to GCP
echo -e "${YELLOW}Testing ping from AWS to GCP...${NC}"
kubectl config use-context aws-worker-1
if kubectl exec test-aws -- ping -c 3 "$GCP_POD_IP" &> /dev/null; then
    echo -e "${GREEN}✓ AWS -> GCP connectivity works!${NC}"
else
    echo -e "${RED}✗ AWS -> GCP connectivity failed${NC}"
fi

# Test ping from GCP to AWS
echo -e "${YELLOW}Testing ping from GCP to AWS...${NC}"
kubectl config use-context gcp-worker-1
if kubectl exec test-gcp -- ping -c 3 "$AWS_POD_IP" &> /dev/null; then
    echo -e "${GREEN}✓ GCP -> AWS connectivity works!${NC}"
else
    echo -e "${RED}✗ GCP -> AWS connectivity failed${NC}"
fi

echo
echo -e "${GREEN}======================================${NC}"
echo -e "${GREEN}Cilium Cluster Mesh Setup Complete!${NC}"
echo -e "${GREEN}======================================${NC}"
echo
echo -e "${YELLOW}Cleanup test pods:${NC}"
echo "  kubectl config use-context aws-worker-1 && kubectl delete pod test-aws"
echo "  kubectl config use-context gcp-worker-1 && kubectl delete pod test-gcp"
echo
echo -e "${YELLOW}Next steps:${NC}"
echo "  1. Deploy workloads with quantum.io/cluster node selectors"
echo "  2. Pods will automatically have cross-cloud connectivity"
echo "  3. Use global services for cross-cluster load balancing"
echo
