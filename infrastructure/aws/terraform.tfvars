# QuantumHPC Test Deployment Configuration

region              = "us-west-2"  # Match your AWS region
environment         = "dev"
cluster_name        = "quantumhpc-test"
kubernetes_version  = "1.32"       # Latest available version (as of Oct 2025)

# Cost optimization - smaller instances for testing
cpu_instance_types  = ["t3.xlarge", "t3.2xlarge"]
cpu_min_nodes       = 1
cpu_max_nodes       = 5
cpu_desired_nodes   = 2

# GPU nodes - start with 0 to save costs, scale up when needed
gpu_instance_types  = ["g5.xlarge"]  # Cheaper than p4d for testing
gpu_min_nodes       = 0
gpu_max_nodes       = 3
gpu_desired_nodes   = 0

# Disable expensive features for initial testing
enable_fsx_lustre   = false  # Save $200+/month, enable later if needed
enable_efa          = false  # Not needed for g5 instances
enable_spot         = true   # Use spot instances to save cost

cost_center         = "quantumhpc-testing"
