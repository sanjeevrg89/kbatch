# Oracle OKE Infrastructure Outputs

# TODO: Define all outputs for Oracle infrastructure

# Cluster Outputs
output "cluster_id" {
  description = "OCID of the OKE cluster"
  value       = "" # TODO: oci_containerengine_cluster.oke_cluster.id
}

output "cluster_name" {
  description = "Name of the OKE cluster"
  value       = "" # TODO: oci_containerengine_cluster.oke_cluster.name
}

output "cluster_kubernetes_version" {
  description = "Kubernetes version of the cluster"
  value       = "" # TODO: oci_containerengine_cluster.oke_cluster.kubernetes_version
}

output "cluster_endpoint" {
  description = "Kubernetes API endpoint"
  value       = "" # TODO: oci_containerengine_cluster.oke_cluster.endpoints[0].kubernetes
  sensitive   = true
}

# Network Outputs
output "vcn_id" {
  description = "OCID of the VCN"
  value       = "" # TODO: oci_core_vcn.vcn.id
}

output "public_subnet_id" {
  description = "OCID of the public subnet"
  value       = "" # TODO: oci_core_subnet.public_subnet.id
}

output "private_subnet_id" {
  description = "OCID of the private subnet"
  value       = "" # TODO: oci_core_subnet.private_subnet.id
}

# Node Pool Outputs
output "system_node_pool_id" {
  description = "OCID of the system node pool"
  value       = "" # TODO: oci_containerengine_node_pool.system_pool.id
}

output "gpu_node_pool_id" {
  description = "OCID of the GPU node pool"
  value       = "" # TODO: oci_containerengine_node_pool.gpu_pool.id
}

output "gpu_node_shape" {
  description = "Shape of GPU nodes"
  value       = var.gpu_node_shape
}

# Kubeconfig
output "kubeconfig" {
  description = "Kubeconfig content for accessing the cluster"
  value       = "" # TODO: Generate kubeconfig content
  sensitive   = true
}

output "kubeconfig_path" {
  description = "Path to the generated kubeconfig file"
  value       = "" # TODO: local_file.kubeconfig.filename
}

# Access Information
output "kubectl_command" {
  description = "Command to configure kubectl"
  value       = "" # TODO: "oci ce cluster create-kubeconfig --cluster-id ${oci_containerengine_cluster.oke_cluster.id}"
}

# Operator Status
output "kueue_installed" {
  description = "Whether Kueue is installed"
  value       = true # TODO: Check helm_release.kueue status
}

output "training_operator_installed" {
  description = "Whether Training Operator is installed"
  value       = true # TODO: Check helm_release.training_operator status
}

output "kuberay_installed" {
  description = "Whether KubeRay is installed"
  value       = true # TODO: Check helm_release.kuberay_operator status
}

# Storage Outputs
output "block_volumes_enabled" {
  description = "Whether Block Volumes are enabled"
  value       = var.enable_block_volumes
}

output "file_storage_enabled" {
  description = "Whether File Storage is enabled"
  value       = var.enable_file_storage
}

# Region Information
output "region" {
  description = "OCI region where resources are created"
  value       = var.region
}

# Usage Instructions
output "usage_instructions" {
  description = "Instructions for using the cluster"
  value       = <<-EOT
    Oracle OKE Cluster Deployed Successfully!

    1. Configure kubectl:
       oci ce cluster create-kubeconfig --cluster-id ${""} --region ${var.region}

    2. Verify cluster access:
       kubectl get nodes

    3. Submit a job using QuantumHPC:
       quantum submit --cluster oracle --kubeconfig ~/.kube/config pytorch_train.sh

    4. Monitor jobs:
       kubectl get pytorchjobs
       quantum queue

    For detailed documentation, see:
    - /Users/sganjiha/quantumhpc/examples/oracle/README.md
    - https://docs.oracle.com/en-us/iaas/Content/ContEng/home.htm
  EOT
}

# Cost Information
output "estimated_monthly_cost" {
  description = "Estimated monthly cost (USD)"
  value       = <<-EOT
    Estimated Monthly Cost (approximate):
    - Control Plane: $0 (OKE control plane is free)
    - System Nodes (${var.system_node_count}x ${var.system_node_shape}): ~$100-200
    - GPU Nodes (max ${var.gpu_node_count_max}x ${var.gpu_node_shape}): ~$2,000-8,000 per node
    - Networking: ~$50-100
    - Storage: ~$50-200

    Note: GPU nodes autoscale from 0, so cost varies with usage
    Oracle pricing: https://www.oracle.com/cloud/price-list.html
  EOT
}

# TODO: Add more outputs as needed:
# - IAM policy information
# - Security list details
# - Monitoring dashboard URLs
# - Logging configuration
