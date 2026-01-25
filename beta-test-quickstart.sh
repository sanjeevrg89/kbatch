#!/bin/bash
# QuantumHPC Beta Test Quick Start
# Run this script to start beta testing

set -e

echo "=================================================="
echo "🚀 QuantumHPC Beta Test Quick Start"
echo "=================================================="
echo ""

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check prerequisites
echo "📋 Step 1: Checking Prerequisites"
echo "=================================================="

check_command() {
    if command -v $1 &> /dev/null; then
        echo -e "${GREEN}✓${NC} $1 is installed"
        return 0
    else
        echo -e "${RED}✗${NC} $1 is NOT installed"
        return 1
    fi
}

ALL_GOOD=true

check_command kubectl || ALL_GOOD=false
check_command terraform || ALL_GOOD=false
check_command aws || ALL_GOOD=false
check_command go || ALL_GOOD=false
check_command python3 || ALL_GOOD=false
check_command make || ALL_GOOD=false

echo ""

if [ "$ALL_GOOD" = false ]; then
    echo -e "${RED}❌ Missing required tools. Please install them first.${NC}"
    echo ""
    echo "Installation instructions:"
    echo "  kubectl: https://kubernetes.io/docs/tasks/tools/"
    echo "  terraform: https://developer.hashicorp.com/terraform/downloads"
    echo "  aws cli: https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html"
    echo "  go: https://go.dev/doc/install"
    exit 1
fi

# Check AWS credentials
echo "🔑 Step 2: Checking AWS Credentials"
echo "=================================================="

if aws sts get-caller-identity &> /dev/null; then
    ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text)
    AWS_REGION=$(aws configure get region || echo "us-east-1")
    echo -e "${GREEN}✓${NC} AWS credentials configured"
    echo "  Account ID: $ACCOUNT_ID"
    echo "  Region: $AWS_REGION"
else
    echo -e "${RED}✗${NC} AWS credentials not configured"
    echo ""
    echo "Please run: aws configure"
    exit 1
fi

echo ""

# Build CLI
echo "🔨 Step 3: Building quantum CLI"
echo "=================================================="

if [ -f "Makefile" ]; then
    if make build; then
        echo -e "${GREEN}✓${NC} CLI built successfully"
        ./quantum --version
    else
        echo -e "${RED}✗${NC} CLI build failed"
        exit 1
    fi
else
    echo -e "${YELLOW}⚠${NC}  Makefile not found, trying go build directly"
    if go build -o quantum ./cmd/quantum; then
        echo -e "${GREEN}✓${NC} CLI built successfully"
        ./quantum --version
    else
        echo -e "${RED}✗${NC} CLI build failed"
        exit 1
    fi
fi

echo ""

# Install Python SDK
echo "🐍 Step 4: Installing Python SDK"
echo "=================================================="

if [ -d "sdk/python" ]; then
    cd sdk/python
    if pip3 install -e . &> /dev/null; then
        echo -e "${GREEN}✓${NC} Python SDK installed"
        python3 -c "import quantum; print(f'  Version: {quantum.__version__}')"
    else
        echo -e "${RED}✗${NC} Python SDK installation failed"
        exit 1
    fi
    cd ../..
else
    echo -e "${YELLOW}⚠${NC}  Python SDK directory not found"
fi

echo ""

# Decision point
echo "=================================================="
echo "🎯 What would you like to do?"
echo "=================================================="
echo ""
echo "1. Deploy full infrastructure (AWS EKS) - 30-45 minutes"
echo "2. Test locally without cluster (CLI & SDK only)"
echo "3. Connect to existing cluster"
echo "4. Exit"
echo ""
read -p "Enter choice [1-4]: " choice

case $choice in
    1)
        echo ""
        echo "=================================================="
        echo "🚀 Deploying Infrastructure"
        echo "=================================================="
        echo ""
        echo "This will:"
        echo "  - Create EKS cluster in AWS"
        echo "  - Install Kueue, Training Operator, Karpenter"
        echo "  - Configure networking and security"
        echo "  - Cost: ~$2-5/hour while running"
        echo ""
        read -p "Continue? (yes/no): " confirm

        if [ "$confirm" != "yes" ]; then
            echo "Deployment cancelled"
            exit 0
        fi

        cd infrastructure/aws

        echo ""
        echo "Running terraform init..."
        terraform init

        echo ""
        echo "Running terraform plan..."
        terraform plan -out=tfplan

        echo ""
        echo "Running terraform apply..."
        terraform apply tfplan

        # Save outputs
        terraform output > ../../terraform-outputs.txt

        # Configure kubectl
        CLUSTER_NAME=$(terraform output -raw cluster_name)
        REGION=$(terraform output -raw region)

        echo ""
        echo "Configuring kubectl..."
        aws eks update-kubeconfig --name $CLUSTER_NAME --region $REGION

        echo ""
        echo -e "${GREEN}✓${NC} Infrastructure deployed!"
        echo ""
        echo "Cluster: $CLUSTER_NAME"
        echo "Region: $REGION"
        echo ""

        cd ../..

        # Deploy CRDs
        echo "Deploying CRDs..."
        kubectl apply -f deploy/crds/devmode.yaml
        kubectl apply -f deploy/crds/costoptimizer.yaml

        echo ""
        echo -e "${GREEN}✓${NC} Ready to test!"
        echo ""
        echo "Next steps:"
        echo "  ./quantum submit examples/hello-world.sh"
        echo "  ./quantum queue"
        ;;

    2)
        echo ""
        echo "=================================================="
        echo "🧪 Local Testing Mode"
        echo "=================================================="
        echo ""

        # Create simple test script
        cat > test-local.sbatch <<'EOF'
#!/bin/bash
#SBATCH --job-name=local-test
#SBATCH --nodes=1
#SBATCH --cpus-per-task=2
#SBATCH --mem=4G

echo "Testing QuantumHPC locally"
echo "This demonstrates parsing without cluster"
EOF

        echo "Testing CLI parsing..."
        ./quantum submit test-local.sbatch || true

        echo ""
        echo "Testing Python SDK..."
        python3 -c "
import quantum

@quantum.fn
def hello():
    print('Hello from QuantumHPC!')
    return 'Success'

result = hello()
print(f'Result: {result}')
print('✓ SDK works locally')
"

        echo ""
        echo -e "${GREEN}✓${NC} Local testing complete!"
        echo ""
        echo "To test with a real cluster, deploy infrastructure (option 1)"
        ;;

    3)
        echo ""
        echo "=================================================="
        echo "☸️  Connecting to Existing Cluster"
        echo "=================================================="
        echo ""
        read -p "Enter cluster name: " cluster_name
        read -p "Enter region (default: us-east-1): " region
        region=${region:-us-east-1}

        echo "Configuring kubectl..."
        aws eks update-kubeconfig --name $cluster_name --region $region

        echo ""
        echo "Testing connection..."
        kubectl get nodes

        echo ""
        echo "Deploying CRDs..."
        kubectl apply -f deploy/crds/devmode.yaml
        kubectl apply -f deploy/crds/costoptimizer.yaml

        echo ""
        echo -e "${GREEN}✓${NC} Connected!"
        ;;

    4)
        echo "Exiting..."
        exit 0
        ;;

    *)
        echo "Invalid choice"
        exit 1
        ;;
esac

echo ""
echo "=================================================="
echo "🎉 Quick Start Complete!"
echo "=================================================="
echo ""
echo "Next steps:"
echo "  1. Read BETA-TEST-PLAN.md for detailed testing"
echo "  2. Submit a test job: ./quantum submit examples/hello-world.sh"
echo "  3. Check status: ./quantum queue"
echo "  4. View logs: ./quantum logs <job-id>"
echo ""
echo "Documentation:"
echo "  - BETA-TEST-PLAN.md    - Full testing guide"
echo "  - PLATFORM-SUMMARY.md  - Platform overview"
echo "  - PYTHON-SDK.md        - Python SDK reference"
echo ""
echo "Happy testing! 🚀"
