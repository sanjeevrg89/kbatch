# QuantumHPC - Oracle OKE (Oracle Cloud Infrastructure Kubernetes Engine) Infrastructure
# Managed Kubernetes with GPU node pools for ML/HPC workloads

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    oci = {
      source  = "oracle/oci"
      version = "~> 5.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.23"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "~> 2.11"
    }
  }
}

# TODO: Implement Oracle OKE infrastructure
#
# Components to create:
# 1. VCN (Virtual Cloud Network)
#    - Public and private subnets across 3 ADs
#    - Internet Gateway
#    - NAT Gateway
#    - Service Gateway
#    - Security Lists and Route Tables
#
# 2. OKE Cluster
#    - Kubernetes 1.28+
#    - Control plane in Oracle-managed subnet
#    - API endpoint (public or private)
#    - Cluster add-ons (Dashboard, Metrics Server)
#
# 3. Node Pools
#    - System node pool (CPU-only, VM.Standard.E4.Flex)
#      - 2-4 nodes for system workloads
#      - Autoscaling enabled
#    - GPU node pool (VM.GPU.A100.1 or VM.GPU.H100-1-80GB)
#      - 0-10 nodes with autoscaling
#      - NVIDIA GPU drivers pre-installed
#      - NVMe SSD local storage
#      - RDMA networking for multi-node training
#
# 4. Kubernetes Operators (via Helm)
#    - Kueue (v0.14.0) - job queueing and scheduling
#    - Training Operator (latest) - PyTorch, TensorFlow, etc.
#    - KubeRay (latest) - Ray clusters
#    - MPI Operator (latest) - MPI jobs
#    - Spark Operator (latest) - Spark jobs
#
# 5. Storage
#    - OCI Block Volumes (PVs/PVCs)
#    - OCI File Storage (shared NFS for multi-node)
#    - StorageClasses for different performance tiers
#
# 6. Networking
#    - Security lists for pod-to-pod communication
#    - Load balancer for external access
#    - Network security groups
#
# 7. IAM
#    - Dynamic groups for node authentication
#    - Policies for OKE, storage, networking
#    - Service principals for CI/CD
#
# Key differences from AWS/GCP:
# - Use managed node pools (NOT virtual nodes - they don't support GPUs!)
# - GPU shapes: VM.GPU.A100.1, VM.GPU.H100-1-80GB, BM.GPU4.8
# - Networking uses VCN instead of VPC
# - Storage uses Block Volumes and File Storage
# - IAM uses dynamic groups and policies
#
# Reference:
# - https://registry.terraform.io/providers/oracle/oci/latest/docs/resources/containerengine_cluster
# - https://registry.terraform.io/providers/oracle/oci/latest/docs/resources/containerengine_node_pool
# - https://docs.oracle.com/en-us/iaas/Content/ContEng/home.htm

# Provider configuration
provider "oci" {
  # Configuration will come from:
  # - OCI CLI config file (~/.oci/config)
  # - Environment variables (TF_VAR_*)
  # - Terraform variables

  tenancy_ocid     = var.tenancy_ocid
  user_ocid        = var.user_ocid
  fingerprint      = var.fingerprint
  private_key_path = var.private_key_path
  region           = var.region
}

# Kubernetes provider (configured after cluster creation)
provider "kubernetes" {
  # TODO: Configure with OKE cluster endpoint and credentials
  # host = oci_containerengine_cluster.oke_cluster.endpoints[0].kubernetes
  # cluster_ca_certificate = base64decode(oci_containerengine_cluster.oke_cluster.kubernetes_ca_certificate)
  # exec {
  #   command = "oci"
  #   args    = ["ce", "cluster", "generate-token", "--cluster-id", oci_containerengine_cluster.oke_cluster.id]
  # }
}

# Helm provider (configured after cluster creation)
provider "helm" {
  kubernetes {
    # TODO: Same configuration as kubernetes provider
  }
}

# Data sources
# TODO: Add data sources for:
# - oci_identity_availability_domains
# - oci_core_images (for node pool images)
# - oci_containerengine_cluster_option (for K8s versions)

# Local values
locals {
  cluster_name = "${var.cluster_name}-${var.environment}"

  common_tags = {
    Project     = "QuantumHPC"
    Environment = var.environment
    ManagedBy   = "Terraform"
    CostCenter  = var.cost_center
  }
}

# VCN
# TODO: Create VCN with:
# - resource "oci_core_vcn"
# - resource "oci_core_internet_gateway"
# - resource "oci_core_nat_gateway"
# - resource "oci_core_service_gateway"
# - resource "oci_core_route_table" (public and private)
# - resource "oci_core_security_list"
# - resource "oci_core_subnet" (public for load balancers, private for nodes)

# OKE Cluster
# TODO: Create cluster with:
# - resource "oci_containerengine_cluster"
#   - kubernetes_version = "v1.28.2"
#   - vcn_id
#   - endpoint_config (public or private)
#   - options {
#       service_lb_subnet_ids = [public_subnet_id]
#       add_ons {
#         is_kubernetes_dashboard_enabled = true
#         is_tiller_enabled              = false
#       }
#       kubernetes_network_config {
#         pods_cidr     = "10.244.0.0/16"
#         services_cidr = "10.96.0.0/16"
#       }
#     }

# System Node Pool
# TODO: Create CPU node pool with:
# - resource "oci_containerengine_node_pool"
#   - cluster_id
#   - node_shape = "VM.Standard.E4.Flex"
#   - node_config_details {
#       size = 2
#       placement_configs (across ADs)
#     }
#   - initial_node_labels {
#       "quantum.io/node-type" = "system"
#     }

# GPU Node Pool
# TODO: Create GPU node pool with:
# - resource "oci_containerengine_node_pool"
#   - cluster_id
#   - node_shape = var.gpu_node_shape (VM.GPU.A100.1, VM.GPU.H100-1-80GB, or BM.GPU4.8)
#   - node_config_details {
#       size = 0 (autoscale from 0)
#       placement_configs
#     }
#   - initial_node_labels {
#       "quantum.io/node-type" = "gpu"
#       "nvidia.com/gpu" = "true"
#     }
#   - node_source_details {
#       image_id = data.oci_core_images.gpu_image.id
#       source_type = "IMAGE"
#     }

# Kubernetes Operators
# TODO: Install operators using Helm:
# - resource "helm_release" "kueue"
# - resource "helm_release" "training_operator"
# - resource "helm_release" "kuberay_operator"
# - resource "helm_release" "mpi_operator"
# - resource "helm_release" "spark_operator"

# Storage Classes
# TODO: Create StorageClasses for:
# - OCI Block Volumes (different performance tiers)
# - OCI File Storage (NFS)

# Configure Kueue
# TODO: Create Kueue resources:
# - ClusterQueue with GPU quotas
# - LocalQueue for default namespace
# - ResourceFlavor for GPU nodes

# Output kubeconfig
# TODO: Generate kubeconfig using:
# - data "oci_containerengine_cluster_kube_config"
# - local_file resource to write kubeconfig
