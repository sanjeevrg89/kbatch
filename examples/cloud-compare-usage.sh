#!/bin/bash
# Unified Cloud Provider Comparison Example

echo "=== Quantum HPC - Multi-Cloud GPU Pricing Comparison ==="
echo ""
echo "This tool queries 7 cloud providers in parallel and finds the best price for your GPU workload"
echo ""

# Example 1: Find cheapest H100 GPUs for LLM training
echo "Example 1: 8x H100 GPUs for 24 hours (LLM training)"
echo "-----------------------------------------------------"
./cloud-compare H100 8 24

echo ""
echo ""

# Example 2: Find cheapest A100 GPUs for research
echo "Example 2: 4x A100 GPUs for 12 hours (Research workload)"
echo "--------------------------------------------------------"
./cloud-compare A100 4 12

echo ""
echo ""

# Example 3: Cost-effective T4 for inference
echo "Example 3: 1x T4 GPU for 168 hours (1 week inference server)"
echo "--------------------------------------------------------------"
./cloud-compare T4 1 168

echo ""
echo "=== Setting up credentials ==="
echo ""
echo "To enable all providers, set these environment variables:"
echo ""
echo "  # AWS (uses default credentials)"
echo "  aws configure  # or set AWS_PROFILE"
echo ""
echo "  # GCP"
echo "  export GCP_PROJECT=your-project-id"
echo "  gcloud auth application-default login"
echo ""
echo "  # Azure"
echo "  export AZURE_SUBSCRIPTION_ID=your-subscription-id"
echo "  export AZURE_RESOURCE_GROUP=your-resource-group"
echo "  az login"
echo ""
echo "  # Lambda Labs"
echo "  export LAMBDA_API_KEY=your-api-key"
echo ""
echo "  # Oracle Cloud"
echo "  export ORACLE_COMPARTMENT_ID=your-compartment-id"
echo ""
