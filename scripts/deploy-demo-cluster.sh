#!/bin/bash
#
# Deploy QuantumHPC Demo Cluster
# One-command deployment for customer demos
#
# Usage: ./scripts/deploy-demo-cluster.sh [aws|azure|gcp]
#

set -e

CLOUD=${1:-aws}
CLUSTER_NAME="quantum-demo-$(date +%s)"

echo "🚀 Deploying QuantumHPC Demo Cluster"
echo "====================================="
echo ""
echo "Cloud: $CLOUD"
echo "Cluster: $CLUSTER_NAME"
echo "Estimated time: 15-20 minutes"
echo "Estimated cost: ~$50/day"
echo ""
read -p "Continue? (y/n) " -n 1 -r
echo ""
if [[ ! $REPLY =~ ^[Yy]$ ]]
then
    exit 1
fi

case $CLOUD in
  aws)
    echo "Deploying to AWS..."
    cd infrastructure/aws
    
    # Initialize Terraform
    echo "→ Initializing Terraform..."
    terraform init
    
    # Create terraform.tfvars for demo
    cat > terraform.tfvars << TFVARS
cluster_name = "$CLUSTER_NAME"
environment = "demo"
region = "us-east-1"

# Minimal config for demo (save costs)
kubernetes_version = "1.28"

# CPU nodes (for system workloads)
cpu_instance_types = ["m5.large"]
cpu_min_nodes = 1
cpu_max_nodes = 3
cpu_desired_nodes = 1

# GPU nodes (for ML workloads)
gpu_instance_types = ["g5.xlarge"]  # Cheapest GPU instance
gpu_min_nodes = 0  # Start at 0, autoscale up
gpu_max_nodes = 4  # Limit for demo
gpu_desired_nodes = 0

# Enable autoscaling but not EFA (demo doesn't need it)
enable_efa = false
enable_spot = false  # On-demand for demo reliability

# Skip FSx Lustre for demo (saves $$$)
enable_fsx_lustre = false

# Cost tracking
cost_center = "quantum-demo"
TFVARS
    
    # Deploy
    echo "→ Deploying EKS cluster + operators..."
    echo "   This will take 15-20 minutes..."
    terraform apply -auto-approve
    
    # Get kubeconfig
    echo "→ Configuring kubectl..."
    aws eks update-kubeconfig --name $CLUSTER_NAME-demo --region us-east-1
    
    echo ""
    echo "✅ Cluster deployed!"
    echo ""
    echo "Next steps:"
    echo "  1. Test cluster: kubectl get nodes"
    echo "  2. Run demo: ./demo.sh"
    echo "  3. After demo: cd infrastructure/aws && terraform destroy -auto-approve"
    echo ""
    echo "Cluster info:"
    terraform output -json > ../../demo-cluster-info.json
    cat ../../demo-cluster-info.json
    ;;
    
  azure)
    echo "Azure deployment coming soon!"
    echo "For now, use AWS: ./scripts/deploy-demo-cluster.sh aws"
    exit 1
    ;;
    
  gcp)
    echo "GCP deployment coming soon!"
    echo "For now, use AWS: ./scripts/deploy-demo-cluster.sh aws"
    exit 1
    ;;
    
  *)
    echo "Unknown cloud: $CLOUD"
    echo "Usage: $0 [aws|azure|gcp]"
    exit 1
    ;;
esac
